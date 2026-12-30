// Copyright (c) 2026 Aristarh Ucolov.
package launcher

import (
	"testing"
	"time"
)

// A sleep shows as a gap between two heartbeats. It was measured with the time
// the ticker hands over, which is when the beat was due — before the computer
// fell asleep — so no sleep was ever noticed.
func TestASleepIsNoticed(t *testing.T) {
	start := time.Now().Add(-10 * time.Hour)
	lc := &lifecycle{st: runState{LastSeen: start}, clock: time.Hour}
	at := func(d time.Duration) bool {
		s, slept := lc.beat(start.Add(d), time.Hour+d)
		if slept && (!s.From.Equal(start.Add(time.Minute)) || !s.To.Equal(start.Add(d))) {
			t.Errorf("asleep from %v to %v", s.From.Sub(start), s.To.Sub(start))
		}
		return slept
	}
	for _, step := range []struct {
		at    time.Duration
		slept bool
	}{{time.Minute, false}, {96 * time.Minute, true}, {97 * time.Minute, false}} {
		if got := at(step.at); got != step.slept {
			t.Errorf("after %v: slept = %v", step.at, got)
		}
	}
	// Somebody set the date: the clock says one minute went by.
	if _, slept := lc.beat(start.Add(9*time.Hour), time.Hour+98*time.Minute); slept {
		t.Error("a changed date passes for a sleep")
	}
}

func TestSinceBootGoesOn(t *testing.T) {
	a := sinceBoot()
	time.Sleep(120 * time.Millisecond)
	if b := sinceBoot(); a <= 0 || b <= a || b-a > time.Minute {
		t.Fatalf("%v, then %v", a, b)
	}
}
