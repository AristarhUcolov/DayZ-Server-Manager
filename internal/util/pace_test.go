// Copyright (c) 2026 Aristarh Ucolov.
package util

import (
	"testing"
	"time"
)

// Four cores: less than half a core free is a busy computer; so is one nobody
// has looked at yet or lately.
func TestComputerBusy(t *testing.T) {
	var idle, total uint64
	known := true
	c := &computerLoad{cores: 4, times: func() (uint64, uint64, bool) { return idle, total, known }}
	now := time.Now()
	step := func(after time.Duration, free, all uint64) bool {
		now, idle, total = now.Add(after), idle+free, total+all
		return c.busy(now)
	}
	if !step(time.Hour, 100, 100) {
		t.Error("nothing known yet: hold back")
	}
	if step(300*time.Millisecond, 50, 100) {
		t.Error("two cores are free")
	}
	if step(100*time.Millisecond, 0, 100) {
		t.Error("too early for a new reading")
	}
	if !step(300*time.Millisecond, 5, 100) {
		t.Error("a fifth of a core is free")
	}
	if step(300*time.Millisecond, 20, 100) {
		t.Error("most of a core is free")
	}
	if !step(time.Minute, 100, 100) {
		t.Error("a minute's average says nothing about now")
	}
	if step(300*time.Millisecond, 100, 100) {
		t.Error("everything is free")
	}
	known = false
	if !step(300*time.Millisecond, 100, 100) {
		t.Error("no reading: hold back")
	}
}

func TestPaceRests(t *testing.T) {
	old := computer
	defer func() { computer = old }()
	for _, busy := range []bool{true, false} {
		// A reading that is always new enough.
		computer = &computerLoad{at: time.Now().Add(time.Hour), full: busy}
		var p Pace
		p.Rest() // the work begins
		p.since = time.Now().Add(-50 * time.Millisecond)
		start := time.Now()
		p.Rest()
		if rested := time.Since(start) >= 50*time.Millisecond; rested != busy {
			t.Errorf("busy %v: rested %v", busy, time.Since(start))
		}
	}
	if Workers() < 1 {
		t.Error("no workers")
	}
}

func TestProcessorTimes(t *testing.T) {
	idle, total, ok := processorTimes()
	if !ok {
		t.Skip("not known on this system")
	}
	time.Sleep(100 * time.Millisecond)
	idle2, total2, _ := processorTimes()
	if idle > total || total2 <= total || idle2 < idle || idle2-idle > total2-total {
		t.Errorf("idle %d of %d, then %d of %d", idle, total, idle2, total2)
	}
}
