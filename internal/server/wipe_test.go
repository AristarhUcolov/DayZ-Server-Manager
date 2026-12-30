// Copyright (c) 2026 Aristarh Ucolov.
package server

import (
	"io"
	"log"
	"strings"
	"testing"
	"time"

	"dayzmanager/internal/config"
)

func day(y int, m time.Month, d, hh, mm int) time.Time {
	return time.Date(y, m, d, hh, mm, 0, 0, time.Local)
}

func TestWipeTimes(t *testing.T) {
	// 2027-01-01 is a Friday.
	from := day(2027, 1, 1, 12, 0)
	for _, c := range []struct {
		name string
		w    config.ScheduledWipe
		want []time.Time
	}{
		{"once", config.ScheduledWipe{Repeat: "once", Date: "2027-01-05", Time: "18:00"}, []time.Time{day(2027, 1, 5, 18, 0)}},
		{"once, gone by", config.ScheduledWipe{Repeat: "once", Date: "2027-01-01", Time: "11:59"}, nil},
		{"weekly", config.ScheduledWipe{Repeat: "week", Weekday: 4, Time: "18:00"},
			[]time.Time{day(2027, 1, 7, 18, 0), day(2027, 1, 14, 18, 0), day(2027, 1, 21, 18, 0)}},
		{"weekly, today still ahead", config.ScheduledWipe{Repeat: "week", Weekday: 5, Time: "12:01"}, []time.Time{day(2027, 1, 1, 12, 1), day(2027, 1, 8, 12, 1)}},
		{"weekly, today gone by", config.ScheduledWipe{Repeat: "week", Weekday: 5, Time: "12:00"}, []time.Time{day(2027, 1, 8, 12, 0)}},
		{"every two weeks", config.ScheduledWipe{Repeat: "2weeks", Date: "2026-11-26", Time: "18:00"},
			[]time.Time{day(2027, 1, 7, 18, 0), day(2027, 1, 21, 18, 0), day(2027, 2, 4, 18, 0)}},
		{"every two weeks, not begun", config.ScheduledWipe{Repeat: "2weeks", Date: "2027-02-04", Time: "18:00"},
			[]time.Time{day(2027, 2, 4, 18, 0), day(2027, 2, 18, 18, 0)}},
		{"first Thursday", config.ScheduledWipe{Repeat: "month", Weekday: 4, Week: 1, Time: "18:00"},
			[]time.Time{day(2027, 1, 7, 18, 0), day(2027, 2, 4, 18, 0), day(2027, 3, 4, 18, 0)}},
		{"last Sunday", config.ScheduledWipe{Repeat: "month", Weekday: 0, Week: 5, Time: "04:30"},
			[]time.Time{day(2027, 1, 31, 4, 30), day(2027, 2, 28, 4, 30), day(2027, 3, 28, 4, 30), day(2027, 4, 25, 4, 30)}},
		{"on the 31st", config.ScheduledWipe{Repeat: "monthday", Day: 31, Time: "06:00"},
			[]time.Time{day(2027, 1, 31, 6, 0), day(2027, 2, 28, 6, 0), day(2027, 3, 31, 6, 0), day(2027, 4, 30, 6, 0)}},
		{"no such time", config.ScheduledWipe{Repeat: "week", Time: "25:00"}, nil},
		{"no date", config.ScheduledWipe{Repeat: "2weeks", Time: "18:00"}, nil},
		{"unknown", config.ScheduledWipe{Repeat: "yearly", Time: "18:00"}, nil},
	} {
		n := len(c.want)
		if n == 0 {
			n = 1
		}
		got := WipeTimes(c.w, from, n)
		if len(got) != len(c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
			continue
		}
		for i := range got {
			if !got[i].Equal(c.want[i]) {
				t.Errorf("%s [%d]: %v, want %v", c.name, i, got[i], c.want[i])
			}
		}
	}
}

// at makes a one-time wipe that comes in d (to the minute).
func wipeIn(d time.Duration, mode string) config.ScheduledWipe {
	at := time.Now().Add(d)
	return config.ScheduledWipe{Enabled: true, Mode: mode, Repeat: config.WipeOnce, Date: at.Format("2006-01-02"), Time: at.Format("15:04")}
}

type fakeWipes struct {
	staged string
	made   []string
}

func (f *fakeWipes) wire(c *Controller) {
	c.StageWipe = func(mode string) error { f.staged = strongerWipe(f.staged, mode); return nil }
	c.StagedWipe = func() string { return f.staged }
	c.ApplyStaged = func(crashed bool, _ string) {
		if f.staged != "" && !crashed {
			f.made = append(f.made, f.staged)
			f.staged = ""
		}
	}
}

// A planned restart takes a wipe that is due within ten minutes along, once;
// a crash restart does not, and what was dealt with stays so after the panel
// itself was restarted.
func TestScheduledWipeGoesInWithARestart(t *testing.T) {
	cfg := &config.Manager{ScheduledWipes: []config.ScheduledWipe{wipeIn(4*time.Minute, WipeWorld), wipeIn(6*time.Minute, WipeAll), wipeIn(3*time.Hour, WipeAll)}}
	c := quietController(t, cfg)
	var f fakeWipes
	f.wire(c)
	if p, ok := c.NextWipe(); !ok || p.Mode != WipeWorld || time.Until(p.At) > 5*time.Minute {
		t.Fatalf("next: %+v %v", p, ok)
	}
	if m := c.wipeWith(time.Now()); m != WipeAll {
		t.Fatalf("a restart now would wipe %q", m)
	}
	c.beforeRestart(true)
	if len(f.made) != 0 || f.staged != "" {
		t.Fatalf("after a crash: %+v", f)
	}
	c.beforeRestart(false)
	if len(f.made) != 1 || f.made[0] != WipeAll {
		t.Fatalf("made %v, want one wipe of everything", f.made)
	}
	c.beforeRestart(false)
	if len(f.made) != 1 {
		t.Fatalf("made again: %v", f.made)
	}
	// Another panel on the same folder.
	c2 := NewController(c.serverDir, cfg, log.New(io.Discard, "", 0))
	var f2 fakeWipes
	f2.wire(c2)
	c2.beforeRestart(false)
	if len(f2.made) != 0 {
		t.Fatalf("made again after a restart of the panel: %v", f2.made)
	}
	if p, ok := c2.NextWipe(); !ok || time.Until(p.At) < 2*time.Hour {
		t.Fatalf("next after it: %+v %v", p, ok)
	}
	// An entry that was changed is about the future; the others stay as they
	// were.
	c2.wipeMu.Lock()
	was := append([]time.Time(nil), c2.wipeSeen.From...)
	c2.wipeMu.Unlock()
	cfg.ScheduledWipes[0].Mode = WipeAll
	c2.SetScheduleConfig(cfg)
	c2.wipeMu.Lock()
	defer c2.wipeMu.Unlock()
	if from := c2.wipeSeen.From; time.Since(from[0]) > time.Minute || time.Until(from[0]) > 0 || !from[1].Equal(was[1]) || !from[2].Equal(was[2]) {
		t.Fatalf("open from %v, before the change %v", from, was)
	}
}

// A wipe that could not come at its time still comes within the hour; an
// older one is let go. With the server down it waits for the start.
func TestLateWipe(t *testing.T) {
	entry := wipeIn(-20*time.Minute, WipeAll)
	c := quietController(t, &config.Manager{ScheduledWipes: []config.ScheduledWipe{entry}})
	var f fakeWipes
	f.wire(c)
	seen := func(at time.Time) {
		c.wipeMu.Lock()
		c.wipeLoaded = true
		c.wipeSeen = wipeSeen{Schedule: []config.ScheduledWipe{entry}, From: []time.Time{at}}
		c.wipeMu.Unlock()
	}
	seen(time.Now().Add(-24 * time.Hour))
	if _, ok := c.openWipe(c.schedSnapshot(), time.Now()); !ok {
		t.Fatal("20 minutes late: not due any more")
	}
	c.mu.Lock()
	c.exitedAt = time.Now() // it crashed just now: the watchdog brings it back
	c.mu.Unlock()
	c.wipeWhileDown()
	if f.staged != "" {
		t.Fatal("handed to the next start at once")
	}
	c.mu.Lock()
	c.exitedAt = time.Now().Add(-time.Hour)
	c.mu.Unlock()
	c.wipeWhileDown()
	if f.staged != WipeAll {
		t.Fatal("not kept for the next start")
	}
	if _, ok := c.openWipe(c.schedSnapshot(), time.Now()); ok {
		t.Fatal("still open after it was handed over")
	}

	entry = wipeIn(-3*time.Hour, WipeAll)
	c.SetScheduleConfig(&config.Manager{ScheduledWipes: []config.ScheduledWipe{entry}})
	seen(time.Now().Add(-24 * time.Hour))
	if p, ok := c.openWipe(c.schedSnapshot(), time.Now()); ok {
		t.Fatalf("three hours late, yet due: %+v", p)
	}
}

// The loop restarts the server for a wipe, with the full countdown even when
// it was found late, and the players are told about the wipe.
func TestWipeRestartWarnsThePlayers(t *testing.T) {
	c := quietController(t, &config.Manager{RestartWarnMinutes: []int{2, 1}, RestartWarnMessage: "Restart in {m}", RestartOnlyWhenEmpty: true,
		ScheduledWipes: []config.ScheduledWipe{wipeIn(time.Minute, WipeAll)}})
	c.PlayerCount = func() int { return 9 }
	said := &sayRecorder{}
	c.Broadcast = said
	var f fakeWipes
	f.wire(c)
	c.tickOverride = 10 * time.Millisecond
	fakeServer(t, c)
	c.StartAutoRestartLoop()
	defer c.StopAutoRestartLoop()
	waitFor(t, "the countdown", func() bool { p := c.NextRestart(); return p != nil && p.Active })
	p := c.NextRestart()
	if p.Reason != "wipe" || p.Wipe != WipeAll || time.Until(p.At) < 110*time.Second {
		t.Fatalf("plan = %+v (in %v)", p, time.Until(p.At))
	}
	waitFor(t, "the first warning", func() bool { return len(said.all()) > 0 })
	if msg := said.all()[0]; !strings.Contains(msg, "WIPE") || !strings.Contains(msg, "2") {
		t.Fatalf("said %q", msg)
	}
	// Called off: it does not come back at the next tick.
	if err := c.CancelRestart("no wipe today"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the end of the countdown", func() bool { return !c.restarting.Load() })
	time.Sleep(150 * time.Millisecond)
	if p := c.NextRestart(); p != nil {
		t.Fatalf("after it was called off: %+v", p)
	}
	if got := said.all(); got[len(got)-1] != "no wipe today" {
		t.Fatalf("said %q", got)
	}
}
