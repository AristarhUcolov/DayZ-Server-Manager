// Copyright (c) 2026 Aristarh Ucolov.
package server

import (
	"slices"
	"strings"
	"testing"
	"time"

	"dayzmanager/internal/config"
)

// profileIn is a daily profile whose time is d from now (to the minute).
func profileIn(d time.Duration, slug string) config.ScheduledProfile {
	return config.ScheduledProfile{Enabled: true, Profile: slug, Time: time.Now().Add(d).Format("15:04")}
}

// profiled is a controller with a profile schedule that records what goes in;
// ago: how long the times of the schedule have been open.
func profiled(t *testing.T, cfg *config.Manager, ago time.Duration) (*Controller, *[]string) {
	c := quietController(t, cfg)
	got := &[]string{}
	c.ApplyStaged = func(_ bool, slug string) {
		if slug != "" {
			*got = append(*got, slug)
		}
	}
	open(c, ago)
	return c, got
}

func open(c *Controller, ago time.Duration) {
	c.pendingMu.Lock()
	defer c.pendingMu.Unlock()
	for i := range c.profSeen.from {
		c.profSeen.from[i] = time.Now().Add(-ago)
	}
}

// A profile whose time came while another restart was waiting for an empty
// server, or was postponed, goes in with that restart; of several the last.
func TestProfileGoesInWithARestart(t *testing.T) {
	cfg := &config.Manager{ScheduledProfiles: []config.ScheduledProfile{
		profileIn(-3*time.Hour, "day"), profileIn(-time.Hour, "evening"), profileIn(6*time.Minute, "night"), profileIn(5*time.Hour, "morning")}}
	c, got := profiled(t, cfg, 4*time.Hour)
	c.beforeRestart(false)
	if !slices.Equal(*got, []string{"evening"}) {
		t.Fatalf("went in: %v, want the last one whose time came", *got)
	}
	// The next one is six minutes away: the next restart takes it along…
	c.beforeRestart(true)
	if len(*got) != 1 {
		t.Fatalf("a crash brought %v", *got)
	}
	c.beforeRestart(false)
	if !slices.Equal(*got, []string{"evening", "night"}) {
		t.Fatalf("went in: %v", *got)
	}
	// …and the one after that is hours away, for the schedule too.
	c.beforeRestart(false)
	if len(*got) != 2 {
		t.Fatalf("went in again: %v", *got)
	}
	fakeServer(t, c)
	if p := c.NextRestart(); p == nil || p.Reason != "profile" || time.Until(p.At) < 4*time.Hour {
		t.Fatalf("next restart: %+v", p)
	}

	// The time went by while the server was down for a moment (a crash, a long
	// update): the start brings it.
	c, got = profiled(t, &config.Manager{ScheduledProfiles: []config.ScheduledProfile{profileIn(-time.Minute, "raid")}}, time.Hour)
	if err := c.start(true); err == nil {
		t.Fatal("started a server that is not there")
	}
	if !slices.Equal(*got, []string{"raid"}) {
		t.Fatalf("went in with the start: %v", *got)
	}
}

// With the server down for longer the time is let go; an entry that is new, or
// was changed, is about the future.
func TestProfileTimesLetGo(t *testing.T) {
	raid := profileIn(-10*time.Minute, "raid")
	c, got := profiled(t, &config.Manager{ScheduledProfiles: []config.ScheduledProfile{raid}}, time.Hour)
	c.mu.Lock()
	c.exitedAt = time.Now().Add(-time.Minute)
	c.mu.Unlock()
	c.missedProfiles(time.Now())
	if slug, _, ok := c.openProfile(time.Now()); !ok || slug != "raid" {
		t.Fatal("let go although the server went down only a minute ago")
	}
	c.mu.Lock()
	c.exitedAt = time.Now().Add(-5 * time.Minute)
	c.mu.Unlock()
	c.missedProfiles(time.Now())
	if _, _, ok := c.openProfile(time.Now()); ok {
		t.Fatal("still open with the server down")
	}

	open(c, time.Hour)
	other := raid
	other.Profile = "other"
	c.SetScheduleConfig(&config.Manager{ScheduledProfiles: []config.ScheduledProfile{other, raid}})
	if slug, _, ok := c.openProfile(time.Now()); !ok || slug != "raid" {
		t.Fatalf("open: %q %v, want the entry that was there before", slug, ok)
	}
	c.SetScheduleConfig(&config.Manager{ScheduledProfiles: []config.ScheduledProfile{other}})
	if slug, _, ok := c.openProfile(time.Now()); ok {
		t.Fatalf("a new entry took a time that had gone by: %q", slug)
	}
	c.beforeRestart(false)
	if len(*got) != 0 {
		t.Fatalf("went in: %v", *got)
	}
}

// The loop finds a time that went by while another restart was under way, and
// gives the players the full countdown; called off, it does not come again.
func TestLateProfileGetsACountdown(t *testing.T) {
	c, _ := profiled(t, &config.Manager{RestartWarnMinutes: []int{2}, ScheduledProfiles: []config.ScheduledProfile{profileIn(-5*time.Minute, "raid")}}, time.Hour)
	c.tickOverride = 10 * time.Millisecond
	fakeServer(t, c)
	c.StartAutoRestartLoop()
	defer c.StopAutoRestartLoop()
	waitFor(t, "the countdown", func() bool { p := c.NextRestart(); return p != nil && p.Active })
	if p := c.NextRestart(); p.Reason != "profile" || time.Until(p.At) < 110*time.Second || !c.ProfilePlanned() {
		t.Fatalf("plan = %+v (in %v)", p, time.Until(p.At))
	}
	if err := c.CancelRestart(""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the end of the countdown", func() bool { return !c.restarting.Load() })
	time.Sleep(150 * time.Millisecond)
	if p := c.NextRestart(); c.restarting.Load() || (p != nil && time.Until(p.At) < time.Hour) {
		t.Fatalf("after it was called off: %+v", p)
	}
}

// A restart of the schedule waits for the players to leave; a wipe planned for
// later has its time: the waiting ends for it.
func TestWipeEndsTheWaitOfAPlannedRestart(t *testing.T) {
	soon := time.Now().Add(2 * time.Minute)
	cfg := config.Manager{RestartWarnMinutes: []int{3}, RestartOnlyWhenEmpty: true, ScheduledRestarts: []string{soon.Format("15:04")}}
	c := quietController(t, &cfg)
	c.PlayerCount = func() int { return 9 }
	said := &sayRecorder{}
	c.Broadcast = said
	var f fakeWipes
	f.wire(c)
	c.tickOverride = 10 * time.Millisecond
	fakeServer(t, c)
	c.StartAutoRestartLoop()
	defer c.StopAutoRestartLoop()
	waitFor(t, "the wait for an empty server", func() bool { p := c.NextRestart(); return p != nil && p.WaitingEmpty })
	with := cfg
	with.ScheduledWipes = []config.ScheduledWipe{wipeIn(2*time.Minute, WipeAll)}
	with.WipeWarnMessage = "wipe, {m} min left"
	c.SetScheduleConfig(&with)
	waitFor(t, "the countdown to the wipe", func() bool { p := c.NextRestart(); return p != nil && p.Active && p.Wipe == WipeAll })
	waitFor(t, "the warning", func() bool { return len(said.all()) > 0 })
	if msg := said.all()[0]; !strings.HasPrefix(msg, "wipe, 3 min") {
		t.Fatalf("said %q", msg)
	}
	// The wipe comes with this restart, so that is its time.
	p, w := c.NextRestart(), WipePlan{}
	if w, _ = c.NextWipe(); p == nil || !w.At.Equal(p.At) {
		t.Fatalf("next wipe %v, its restart %+v", w.At, p)
	}
	c.StopAutoRestartLoop() // ends the countdown, and starts no other for the wipe
	waitFor(t, "the end of the countdown", func() bool { return !c.restarting.Load() })
}

// A restart with a wipe that is postponed for hours keeps its wipe.
func TestPostponedWipeIsKept(t *testing.T) {
	entry := wipeIn(-2*time.Hour, WipeAll)
	c := quietController(t, &config.Manager{ScheduledWipes: []config.ScheduledWipe{entry}})
	var f fakeWipes
	f.wire(c)
	since := func(d time.Duration) int64 { return time.Now().Add(-d).UnixNano() }
	seen := func() {
		c.wipeMu.Lock()
		c.wipeSeen = wipeSeen{Schedule: []config.ScheduledWipe{entry}, From: []time.Time{time.Now().Add(-24 * time.Hour)}}
		c.wipeMu.Unlock()
	}
	seen()
	c.flowBegins(time.Now().Add(-130 * time.Minute)) // its countdown began ten minutes before
	if c.wipeWith(time.Now()) != WipeAll {
		t.Fatal("the postponed restart has lost its wipe")
	}
	// "Restart now" ends that countdown and brings the wipe…
	c.flowEnd.Store(since(time.Minute))
	c.beforeRestart(false)
	if !slices.Equal(f.made, []string{WipeAll}) {
		t.Fatalf("made %v", f.made)
	}
	// …long after it the time is too old.
	seen()
	c.flowEnd.Store(since(time.Hour))
	if m := c.wipeWith(time.Now()); m != "" {
		t.Fatalf("still due two hours late: %q", m)
	}
}
