// Copyright (c) 2026 Aristarh Ucolov.
package server

import (
	"os"
	"sync"
	"testing"
	"time"

	"dayzmanager/internal/config"
	"dayzmanager/internal/util"
)

// sayRecorder keeps what was broadcast.
type sayRecorder struct {
	mu   sync.Mutex
	list []string
}

func (s *sayRecorder) Say(msg string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = append(s.list, msg)
	return nil
}

func (s *sayRecorder) all() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.list...)
}

// The admin moves a restart that is counting down; the warnings start again
// before the new time. "Restart with warnings" brings it back to now.
func TestPostponeRestart(t *testing.T) {
	c := quietController(t, &config.Manager{RestartWarnMinutes: []int{1}})
	if err := c.PostponeRestart(time.Minute, ""); err == nil {
		t.Fatal("no error with nothing counting down")
	}
	fakeServer(t, c)
	target := time.Now().Add(time.Minute)
	go func() { _ = c.restartAt(target, "interval") }()
	waitFor(t, "the countdown", func() bool { p := c.NextRestart(); return p != nil && p.Active })
	if err := c.PostponeRestart(30*time.Minute, ""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the new time", func() bool { p := c.NextRestart(); return p != nil && p.Postponed })
	p := c.NextRestart()
	if p.Active || p.Reason != "interval" || !p.At.Equal(target.Add(30*time.Minute)) {
		t.Fatalf("postponed: %+v, want %v", p, target.Add(30*time.Minute))
	}
	if err := c.PostponeRestart(10*time.Minute, ""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the next time", func() bool { p := c.NextRestart(); return p != nil && p.At.Equal(target.Add(40*time.Minute)) })
	if err := c.RestartWithCountdown("changes"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the countdown now", func() bool {
		p := c.NextRestart()
		return p != nil && p.Active && time.Until(p.At) < 61*time.Second
	})
	c.runGen.Add(1)
	waitFor(t, "the end of the countdown", func() bool { return !c.restarting.Load() })
	if c.order.Load() != nil {
		t.Fatal("an order is left for the next countdown")
	}
}

// Called off, a restart does not start counting down again at once: the
// interval counts from now, a time of the schedule is over, a memory restart
// keeps quiet for a while.
func TestCancelRestart(t *testing.T) {
	c := quietController(t, &config.Manager{AutoRestartEnabled: true, AutoRestartSeconds: 3600, RestartWarnMinutes: []int{1}})
	p := fakeServer(t, c)
	c.mu.Lock()
	p.startedAt = time.Now().Add(-2 * time.Hour) // overdue
	c.mu.Unlock()
	c.tickOverride = 10 * time.Millisecond
	c.StartAutoRestartLoop()
	defer c.StopAutoRestartLoop()
	waitFor(t, "the countdown", func() bool { p := c.NextRestart(); return p != nil && p.Active })
	if err := c.CancelRestart(""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the end of the countdown", func() bool { return !c.restarting.Load() })
	time.Sleep(100 * time.Millisecond)
	if p := c.NextRestart(); p == nil || p.Active || time.Until(p.At) < 59*time.Minute {
		t.Fatalf("the interval did not start afresh: %+v", p)
	}

	c.callOff("memory", time.Now(), time.Now())
	if !c.quiet("memory") || c.quiet("modupdate") {
		t.Fatal("quiet is wrong")
	}
	at := time.Now().Add(3 * time.Minute)
	c.callOff("scheduled", at, at)
	if from := c.scheduleFrom(time.Now()); !from.After(at) {
		t.Fatalf("the schedule looks for times from %v", from)
	}
	if from := c.scheduleFrom(at.Add(time.Hour)); !from.Equal(at.Add(time.Hour)) {
		t.Fatalf("later: %v", from)
	}
}

// A restart with another cause a few minutes before a planned one takes its
// place; a profile planned for then keeps its time.
func TestPlannedRestartLeftOut(t *testing.T) {
	near := time.Now().Add(5 * time.Minute).Truncate(time.Minute)
	later := time.Now().Add(25 * time.Minute).Truncate(time.Minute)
	cfg := &config.Manager{ScheduledRestarts: []string{near.Format("15:04"), later.Format("15:04")}}
	next := func(c *Controller) time.Time {
		p := c.NextRestart()
		if p == nil {
			t.Fatal("no restart planned")
		}
		return p.At
	}
	for reason, want := range map[string]time.Time{"modupdate": later, "wipe": later, "changes": later, "scheduled": near, "profile": near} {
		c := quietController(t, cfg)
		fakeServer(t, c)
		if at := next(c); !at.Equal(near) {
			t.Fatalf("before: %v, want %v", at, near)
		}
		c.leaveOutNext(reason)
		if at := next(c); !at.Equal(want) {
			t.Errorf("after a restart (%s): next %v, want %v", reason, at, want)
		}
	}
	c := quietController(t, &config.Manager{ScheduledRestarts: cfg.ScheduledRestarts,
		ScheduledProfiles: []config.ScheduledProfile{{Enabled: true, Profile: "weekend", Time: near.Format("15:04")}}})
	fakeServer(t, c)
	c.leaveOutNext("modupdate")
	if at := next(c); !at.Equal(near) {
		t.Errorf("a planned profile was left out: next %v, want %v", at, near)
	}
}

// "Update at a restart", called off, does not update at some later restart.
func TestCancelServerUpdate(t *testing.T) {
	c := quietController(t, &config.Manager{RestartWarnMinutes: []int{1}})
	fakeServer(t, c)
	if err := c.RestartForServerUpdate(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the countdown", func() bool { p := c.NextRestart(); return p != nil && p.Active && p.Reason == "serverupdate" })
	if err := c.CancelRestart(""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the end of the countdown", func() bool { return !c.restarting.Load() })
	if c.forceServerUpdate.Load() {
		t.Fatal("the update stays ordered for the next restart")
	}
}

// Stop pressed the moment the server went down by itself must not hide the
// next crash: a new run starts without that mark.
func TestStopMarkEndsWithTheRun(t *testing.T) {
	c := quietController(t, &config.Manager{})
	c.stopRequested.Store(true)
	c.mu.Lock()
	c.adoptLocked(util.ProcInfo{PID: os.Getpid(), Started: time.Now()}, 0)
	c.mu.Unlock()
	if c.stopRequested.Load() {
		t.Fatal("the new run counts as asked to stop")
	}
}
