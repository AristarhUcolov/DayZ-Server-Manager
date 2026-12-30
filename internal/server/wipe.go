// Copyright (c) 2026 Aristarh Ucolov.
//
// Scheduled wipes. The world can only be moved away while the server is down,
// so a wipe is always part of a restart: this file says when, the web layer
// (StageWipe, ApplyStaged) does it.
//
// A time of the schedule stays open until it was dealt with — the wipe went
// in, it was handed over to the next start because the server was down, or it
// is too old. That is remembered on disk: neither a restart of the panel nor
// another restart that happened to count down at that moment makes a wipe come
// twice or not at all.
package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"dayzmanager/internal/config"
	"dayzmanager/internal/util"
)

// What a wipe takes away.
const (
	WipeAll   = "all"   // everything: characters, bases, vehicles, loot
	WipeWorld = "world" // the world; players keep their characters
)

const (
	// wipeNear: a planned restart this long before a scheduled wipe takes it
	// along. The server would go down twice in a row otherwise.
	wipeNear = 10 * time.Minute
	// wipeLate: a wipe that could not come at its time (the panel was closed,
	// automatic restarts were paused) still comes this long after it. While a
	// restart is under way nothing grows too old (lateFrom).
	wipeLate = time.Hour
)

// defaultWipeMessage is the countdown text of a restart with a wipe when none
// is configured.
const defaultWipeMessage = "Server restart and WIPE in {m} min"

// WipePlan is one scheduled wipe.
type WipePlan struct {
	At   time.Time
	Mode string
	upTo time.Time // the last of the times it stands for (openWipe)
}

// strongerWipe returns the wipe that covers both.
func strongerWipe(a, b string) string {
	if a == WipeAll || b == WipeAll {
		return WipeAll
	}
	if a != "" {
		return a
	}
	return b
}

// WipeTimes returns the next n moments of a scheduled wipe after a time.
func WipeTimes(w config.ScheduledWipe, after time.Time, n int) []time.Time {
	var out []time.Time
	for len(out) < n {
		at, ok := wipeAfter(w, after)
		if !ok {
			break
		}
		out = append(out, at)
		after = at
	}
	return out
}

// wipeAfter returns the first moment of a scheduled wipe that is later than
// after.
func wipeAfter(w config.ScheduledWipe, after time.Time) (time.Time, bool) {
	clock, err := time.Parse("15:04", strings.TrimSpace(w.Time))
	if err != nil {
		return time.Time{}, false
	}
	on := func(y int, m time.Month, d int) time.Time {
		return time.Date(y, m, d, clock.Hour(), clock.Minute(), 0, 0, after.Location())
	}
	switch w.Repeat {
	case config.WipeOnce, config.WipeTwoWeeks:
		day, err := time.Parse("2006-01-02", strings.TrimSpace(w.Date))
		if err != nil {
			return time.Time{}, false
		}
		y, m, d := day.Date()
		at := on(y, m, d)
		if w.Repeat == config.WipeOnce {
			return at, at.After(after)
		}
		if gap := after.Sub(at); gap > 0 { // whole periods gone by
			d += 14 * int(gap/(14*24*time.Hour))
		}
		for at = on(y, m, d); !at.After(after); at = on(y, m, d) {
			d += 14
		}
		return at, true
	case config.WipeWeekly:
		for i := 0; i <= 8; i++ {
			at := on(after.Year(), after.Month(), after.Day()+i)
			if at.Weekday() == time.Weekday(w.Weekday) && at.After(after) {
				return at, true
			}
		}
	case config.WipeMonthly, config.WipeMonthDay:
		for i := 0; i <= 2; i++ {
			first := time.Date(after.Year(), after.Month()+time.Month(i), 1, 12, 0, 0, 0, time.UTC)
			at := on(first.Year(), first.Month(), wipeMonthDay(w, first))
			if at.After(after) {
				return at, true
			}
		}
	}
	return time.Time{}, false
}

// wipeMonthDay is the day of the month (first: its first day) a monthly wipe
// falls on: a fixed day — in a shorter month its last one — or the 1st … 4th
// or last such weekday.
func wipeMonthDay(w config.ScheduledWipe, first time.Time) int {
	last := first.AddDate(0, 1, -1).Day()
	if w.Repeat == config.WipeMonthDay {
		return min(max(w.Day, 1), last)
	}
	day := 1 + (w.Weekday-int(first.Weekday())+7)%7 + 7*(min(max(w.Week, 1), 5)-1)
	for day > last {
		day -= 7
	}
	return day
}

// ------------------------------------------------ what was dealt with already

// wipeSeen is wipe-schedule.json: the schedule and, for each entry, the moment
// up to which its times are dealt with. An entry that was added or changed
// starts then: it is about the future, not about a time that went by.
type wipeSeen struct {
	Schedule []config.ScheduledWipe `json:"schedule"`
	From     []time.Time            `json:"from"`
}

func (c *Controller) wipeSeenPath() string {
	return filepath.Join(c.serverDir, ".dayz-manager", "wipe-schedule.json")
}

func sameWipes(a, b []config.ScheduledWipe) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// wipesSeen loads what was dealt with and takes note of a changed schedule.
// The caller holds wipeMu.
func (c *Controller) wipesSeen(list []config.ScheduledWipe) {
	if !c.wipeLoaded {
		c.wipeLoaded = true
		if data, err := util.ReadFile(c.wipeSeenPath()); err == nil {
			_ = json.Unmarshal(data, &c.wipeSeen)
			if len(c.wipeSeen.From) != len(c.wipeSeen.Schedule) {
				c.wipeSeen = wipeSeen{}
			}
			for i, t := range c.wipeSeen.From {
				c.wipeSeen.From[i] = t.Local() // the file's offset is not a time zone: DST
			}
		}
	}
	if sameWipes(c.wipeSeen.Schedule, list) {
		return
	}
	was, now := c.wipeSeen, time.Now()
	c.wipeSeen = wipeSeen{Schedule: append([]config.ScheduledWipe{}, list...), From: make([]time.Time, len(list))}
	for i, w := range list {
		c.wipeSeen.From[i] = now
		if j := slices.Index(was.Schedule, w); j >= 0 {
			c.wipeSeen.From[i] = was.From[j]
		}
	}
	c.saveWipesSeen()
}

// saveWipesSeen writes wipe-schedule.json. The caller holds wipeMu.
func (c *Controller) saveWipesSeen() {
	data, err := json.MarshalIndent(c.wipeSeen, "", "  ")
	if err == nil {
		_ = os.MkdirAll(filepath.Dir(c.wipeSeenPath()), 0o755)
		err = util.WriteFile(c.wipeSeenPath(), data, 0o644)
	}
	if err != nil {
		c.log.Printf("wipe schedule: %v", err)
	}
}

// flowRest is how long what a restart would have taken along is kept after its
// countdown ended without it: the admin pressed "Restart now" or stopped the
// server in the middle, and it goes in with that restart or the next start.
const flowRest = 5 * time.Minute

// flowBegins notes that a restart is under way from now on.
func (c *Controller) flowBegins(now time.Time) {
	if end := c.flowEnd.Load(); end == 0 || now.Sub(time.Unix(0, end)) >= flowRest {
		c.flowSince.Store(now.UnixNano())
	}
	c.flowEnd.Store(0)
}

// lateFrom: times of the schedule before it are too old to be kept. They stay
// good while a restart is under way — it waits for an empty server or the admin
// postponed it, for hours maybe — because it takes them along in the end.
func (c *Controller) lateFrom(now time.Time) time.Time {
	from := now
	if since := c.flowSince.Load(); since != 0 {
		if end := c.flowEnd.Load(); end == 0 || now.Sub(time.Unix(0, end)) < flowRest {
			if t := time.Unix(0, since); t.Before(from) {
				from = t
			}
		}
	}
	return from.Add(-wipeLate)
}

// wipeCalls reports a scheduled wipe whose countdown should begin now.
func (c *Controller) wipeCalls() bool {
	if c.StageWipe == nil {
		return false
	}
	s := c.schedSnapshot()
	if len(s.scheduledWipes) == 0 {
		return false
	}
	_, ok := c.openWipe(s, time.Now().Add(leadTime(s)))
	return ok
}

// openWipe returns the scheduled wipe that is due by until and was not dealt
// with yet. Two at once are one ("all" wins).
func (c *Controller) openWipe(s scheduleConfig, until time.Time) (WipePlan, bool) {
	c.wipeMu.Lock()
	defer c.wipeMu.Unlock()
	c.wipesSeen(s.scheduledWipes)
	var plan WipePlan
	old := c.lateFrom(time.Now())
	missed := time.Time{}
	for i, w := range s.scheduledWipes {
		if !w.Enabled {
			continue
		}
		at, ok := wipeAfter(w, c.wipeSeen.From[i])
		for ok && at.Before(old) {
			missed, c.wipeSeen.From[i] = at, at
			at, ok = wipeAfter(w, at)
		}
		if !ok || at.After(until) {
			continue
		}
		plan.Mode = strongerWipe(plan.Mode, w.Mode)
		if plan.At.IsZero() || at.Before(plan.At) {
			plan.At = at
		}
		for ; ok && !at.After(until); at, ok = wipeAfter(w, at) {
			if at.After(plan.upTo) {
				plan.upTo = at
			}
		}
	}
	if !missed.IsZero() {
		c.log.Printf("the wipe planned for %s was not made: neither the panel nor a restart could do it within an hour", missed.Format("2006-01-02 15:04"))
		c.saveWipesSeen()
	}
	return plan, plan.Mode != ""
}

// wipeDone marks the scheduled wipes up to a time as dealt with.
func (c *Controller) wipeDone(at time.Time) {
	c.wipeMu.Lock()
	defer c.wipeMu.Unlock()
	changed := false
	for i, from := range c.wipeSeen.From {
		if at.After(from) {
			c.wipeSeen.From[i], changed = at, true
		}
	}
	if changed {
		c.saveWipesSeen()
	}
}

// NextWipe returns the next scheduled wipe: its time — that of the restart it
// goes in with, when one is under way — and what it takes.
func (c *Controller) NextWipe() (WipePlan, bool) {
	s := c.schedSnapshot()
	now := time.Now()
	c.wipeMu.Lock()
	c.wipesSeen(s.scheduledWipes)
	open := slices.Clone(c.wipeSeen.From)
	c.wipeMu.Unlock()
	old := c.lateFrom(now)
	var plan WipePlan
	for i, w := range s.scheduledWipes {
		if !w.Enabled {
			continue
		}
		from := open[i]
		if from.Before(old) {
			from = old
		}
		at, ok := wipeAfter(w, from)
		if !ok {
			continue
		}
		switch {
		case plan.At.IsZero() || at.Before(plan.At):
			plan = WipePlan{At: at, Mode: strongerWipe(w.Mode, "")}
		case at.Equal(plan.At):
			plan.Mode = strongerWipe(plan.Mode, w.Mode)
		}
	}
	if p := c.plan.Load(); p != nil && !p.WaitingEmpty && plan.Mode != "" && !plan.At.After(p.At.Add(wipeNear)) {
		plan.At = p.At
	}
	return plan, plan.Mode != ""
}

// wipeWith is what a planned restart at that time wipes: what the admin chose
// for the next restart, and a scheduled wipe that is due then. "" = nothing.
func (c *Controller) wipeWith(at time.Time) string {
	if c.StageWipe == nil {
		return ""
	}
	mode := ""
	if c.StagedWipe != nil {
		mode = c.StagedWipe()
	}
	if plan, ok := c.openWipe(c.schedSnapshot(), at.Add(wipeNear)); ok {
		mode = strongerWipe(mode, plan.Mode)
	}
	return mode
}

// takeWipe hands a scheduled wipe that is due by until over to the web layer,
// which makes it at the next ApplyStaged: right away in a restart, at the next
// start when the server is down.
func (c *Controller) takeWipe(until time.Time) {
	if c.StageWipe == nil {
		return
	}
	plan, ok := c.openWipe(c.schedSnapshot(), until)
	if !ok {
		return
	}
	if err := c.StageWipe(plan.Mode); err != nil {
		c.log.Printf("scheduled wipe: %v", err)
		return // still open: the next look tries again
	}
	c.wipeDone(plan.upTo)
	c.log.Printf("scheduled wipe (%s) of %s: goes in before the server starts", plan.Mode, plan.At.Format("2006-01-02 15:04"))
}

// wipeWhileDown keeps a scheduled wipe whose time came with the server down
// for its next start. Not in the first two minutes: a crashed server is back
// by then, and a running one gets the wipe with a countdown.
func (c *Controller) wipeWhileDown() {
	c.mu.Lock()
	since := c.exitedAt
	c.mu.Unlock()
	if since.IsZero() || time.Since(since) > 2*time.Minute {
		c.takeWipe(time.Now())
	}
}
