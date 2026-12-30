// Copyright (c) 2026 Aristarh Ucolov.
//
// Heavy work (drawing a map) on the computer a game server runs on.
//
// A low thread priority looks like the answer and is not. On a computer with
// nothing to spare such a thread gets no processor for seconds. Go stops every
// thread of the program for a moment in each garbage collection, and one that
// does not run cannot be stopped: all others wait for it, and the whole panel
// stands still with its pages, RCon and the restart schedule (measured: 21 of
// 45 seconds). So the priority stays the usual one and the work holds back by
// itself: on half of the cores, with rests while the computer is busy.
package util

import (
	"runtime"
	"sync"
	"time"
)

// Workers is how many goroutines of heavy work may run side by side.
func Workers() int { return max(1, runtime.GOMAXPROCS(0)/2) }

// Pace makes heavy work hold back. Each of its goroutines has one of its own
// and calls Rest after every small piece of work.
type Pace struct{ since time.Time }

// Rest leaves the processor to others for as long as this goroutine has used
// it, but only while the computer has nothing to spare.
func (p *Pace) Rest() {
	const piece, longest = 10 * time.Millisecond, 200 * time.Millisecond
	now := time.Now()
	if p.since.IsZero() {
		p.since = now
		return
	}
	worked := now.Sub(p.since)
	if worked < piece {
		return
	}
	if computer.busy(now) {
		time.Sleep(min(worked, longest))
	}
	p.since = time.Now()
}

// computerLoad is the last reading of the whole computer's processor time.
type computerLoad struct {
	mu          sync.Mutex
	at          time.Time
	idle, total uint64
	full        bool
	times       func() (idle, total uint64, ok bool)
	cores       int
}

var computer = &computerLoad{times: processorTimes, cores: runtime.NumCPU()}

// busy reports whether less than half a core was free in the last moments.
// As long as that is not known, it is.
func (c *computerLoad) busy(now time.Time) bool {
	const every, old = 250 * time.Millisecond, 2 * time.Second
	c.mu.Lock()
	defer c.mu.Unlock()
	past := now.Sub(c.at)
	if past < every {
		return c.full
	}
	idle, total, ok := c.times()
	c.full = true
	if ok && past < old && total > c.total && idle >= c.idle {
		free := float64(idle-c.idle) / float64(total-c.total) * float64(c.cores)
		c.full = free < 0.5
	}
	c.at, c.idle, c.total = now, idle, total
	return c.full
}
