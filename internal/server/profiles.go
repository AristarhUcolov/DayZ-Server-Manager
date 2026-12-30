// Copyright (c) 2026 Aristarh Ucolov.
//
// Scheduled config profiles. Like a wipe (wipe.go), a profile can only go in
// while the server is down, so it is always part of a restart. And like a
// wipe's, a time of its schedule stays open until it was dealt with: another
// restart may be waiting for the players to leave just then, may have been
// postponed, or may have the server down at that very minute. Before v1.3.5
// such a profile was skipped without a word — a weekend profile for a week.
package server

import (
	"slices"
	"strings"
	"time"

	"dayzmanager/internal/config"
)

// profSeen is the profile schedule and, for each entry, the moment from which
// on its times are not dealt with. Under pendingMu.
type profSeen struct {
	set      bool
	schedule []config.ScheduledProfile
	from     []time.Time
}

// profilesSeen takes note of the schedule. An entry that was added or changed
// is about the future, not about a time of today that went by. A panel that
// has just started looks back 30 seconds: it may have been away in the middle
// of a countdown.
func (c *Controller) profilesSeen(list []config.ScheduledProfile) {
	c.pendingMu.Lock()
	defer c.pendingMu.Unlock()
	was, now := c.profSeen, time.Now()
	if !was.set {
		now = now.Add(-30 * time.Second)
	}
	c.profSeen = profSeen{set: true, schedule: slices.Clone(list), from: make([]time.Time, len(list))}
	for i, sp := range list {
		c.profSeen.from[i] = now
		if j := slices.IndexFunc(was.schedule, func(old config.ScheduledProfile) bool {
			return old.Enabled == sp.Enabled && old.Time == sp.Time && old.Profile == sp.Profile && slices.Equal(old.Days, sp.Days)
		}); j >= 0 {
			c.profSeen.from[i] = was.from[j]
		}
	}
}

// profilesDone marks the times of the profile schedule before at as dealt with.
func (c *Controller) profilesDone(at time.Time) {
	c.pendingMu.Lock()
	defer c.pendingMu.Unlock()
	for i, from := range c.profSeen.from {
		if at.After(from) {
			c.profSeen.from[i] = at
		}
	}
}

// openProfiles returns the entries of the schedule that are switched on, and
// from when on their times are open (one that was called off is over).
func (c *Controller) openProfiles() ([]config.ScheduledProfile, []time.Time) {
	c.pendingMu.Lock()
	defer c.pendingMu.Unlock()
	var list []config.ScheduledProfile
	var from []time.Time
	for i, sp := range c.profSeen.schedule {
		if sp.Profile = strings.TrimSpace(sp.Profile); sp.Enabled && sp.Profile != "" {
			list, from = append(list, sp), append(from, c.scheduleFrom(c.profSeen.from[i]))
		}
	}
	return list, from
}

// openProfile returns the profile of the schedule that is due by until and was
// not dealt with yet: of those whose time went by the last one, else the next.
func (c *Controller) openProfile(until time.Time) (slug string, at time.Time, ok bool) {
	now := time.Now()
	list, from := c.openProfiles()
	for i, sp := range list {
		t, found := nextOccurrence(sp.Time, sp.Days, from[i])
		for ; found && !t.After(until); t, found = nextOccurrence(sp.Time, sp.Days, t.Add(time.Second)) {
			gone := !t.After(now)
			if !ok || (gone && t.After(at)) || (!gone && at.After(t)) {
				slug, at, ok = sp.Profile, t, true
			}
			if !gone {
				break
			}
		}
	}
	return slug, at, ok
}

// nextProfile returns the next time of the profile schedule.
func (c *Controller) nextProfile(now time.Time) (next time.Time, ok bool) {
	list, from := c.openProfiles()
	for i, sp := range list {
		if from[i].Before(now) {
			from[i] = now
		}
		if at, found := nextOccurrence(sp.Time, sp.Days, from[i]); found && (!ok || at.Before(next)) {
			next, ok = at, true
		}
	}
	return next, ok
}

// takeProfile returns the profile that goes in now, "" for none: the one whose
// time came, else one that is due by until — the server would go down twice in
// a row otherwise.
func (c *Controller) takeProfile(until time.Time) string {
	if c.ApplyStaged == nil {
		return ""
	}
	slug, at, ok := c.openProfile(until)
	if !ok {
		return ""
	}
	c.profilesDone(at.Add(time.Second))
	return slug
}

// missedProfiles lets go of the times nobody could keep: the server was down
// (the admin stopped it; a crashed one is back within two minutes), or the
// automatic restarts were paused for an hour. Called while no restart is under
// way.
func (c *Controller) missedProfiles(now time.Time) {
	keep, why := c.lateFrom(now), "no restart could take it in time"
	if !c.IsRunning() {
		c.mu.Lock()
		since := c.exitedAt
		c.mu.Unlock()
		if !since.IsZero() && now.Sub(since) <= 2*time.Minute {
			return
		}
		keep, why = now, "the server was down"
	}
	if slug, at, ok := c.openProfile(keep); ok && c.ApplyStaged != nil {
		c.log.Printf("scheduled profile %q of %s left out: %s", slug, at.Format("2006-01-02 15:04"), why)
	}
	c.profilesDone(keep)
}

// restartWithProfile runs the countdown of a restart that brings a profile of
// the schedule ("" none). A restart that does not happen — the server was
// stopped or restarted by hand meanwhile — leaves the profile's time open; one
// that was called off, or that failed, does not.
func (c *Controller) restartWithProfile(target time.Time, reason, profile string) error {
	if profile != "" {
		c.pendingMu.Lock()
		c.pendingProf = profile
		c.pendingMu.Unlock()
	}
	err := c.restartAt(target, reason)
	if profile != "" {
		c.pendingMu.Lock()
		left := c.pendingProf == profile
		if left {
			c.pendingProf = ""
		}
		c.pendingMu.Unlock()
		if left {
			c.log.Printf("scheduled profile %q not applied — the restart did not happen", profile)
		}
		if err != nil {
			c.profilesDone(target.Add(time.Second))
		}
	}
	return err
}

// ProfilePlanned reports a restart under way that brings a profile of the
// schedule.
func (c *Controller) ProfilePlanned() bool {
	c.pendingMu.Lock()
	defer c.pendingMu.Unlock()
	return c.pendingProf != ""
}
