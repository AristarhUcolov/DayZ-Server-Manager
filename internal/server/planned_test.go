// Copyright (c) 2026 Aristarh Ucolov.
package server

import (
	"io"
	"log"
	"testing"

	"dayzmanager/internal/config"
)

// Stop pressed in the 10 s between messages.xml's countdown ending the server
// and the start that follows calls that start off — there is no process to
// stop then, and Stop used to return before looking.
func TestStopCallsOffThePlannedRestart(t *testing.T) {
	c := NewController(t.TempDir(), &config.Manager{}, log.New(io.Discard, "", 0))
	c.plannedPending.Store(true)
	if err := c.Stop(); err != nil {
		t.Fatal(err)
	}
	if c.plannedPending.Load() {
		t.Fatal("the planned restart is still due after Stop")
	}
}

// The countdown is read when the server starts, through the app's hook, and
// kept with the process (not read again under the lock when it exits).
func TestCountdownReadAtStart(t *testing.T) {
	c := NewController(t.TempDir(), &config.Manager{}, log.New(io.Discard, "", 0))
	if c.countdown() != 0 {
		t.Fatal("no hook, no countdown")
	}
	c.ShutdownCountdown = func() int { return 240 }
	if c.countdown() != 240 {
		t.Fatal("the hook's countdown is not used")
	}
}
