// Copyright (c) 2026 Aristarh Ucolov.
package app

import (
	"context"
	"sync"
	"time"

	"dayzmanager/internal/server"
)

// ExitInfo describes a previous run of the manager that did not end with a
// normal exit.
type ExitInfo struct {
	// Kind is "crash" (the manager failed — Crash holds what Go printed) or
	// "killed" (it was ended from outside: the computer slept and lost power,
	// Windows signed out or shut down, a remote session timed out, Task
	// Manager...).
	Kind    string    `json:"kind"`
	Started time.Time `json:"started"`
	// LastSeen is the last heartbeat of that run — about when it ended.
	LastSeen time.Time `json:"lastSeen"`
	Crash    string    `json:"crash,omitempty"`
	// Fault is Windows' own record of the crash (Application Error 1000):
	// the module that failed and the exception code.
	Fault string `json:"fault,omitempty"`
	// AutoRestarted: the guardian started the manager again by itself.
	AutoRestarted bool `json:"autoRestarted,omitempty"`
	// Dismissed hides the notice (the admin closed it).
	Dismissed bool `json:"dismissed,omitempty"`
}

// WorkshopHooks update the server's Workshop mods through the panel's
// SteamCMD (mod source "steamcmd"); the web layer, which owns SteamCMD, sets
// them.
type WorkshopHooks struct {
	// Scan compares the enabled mods with the Workshop.
	Scan func(ctx context.Context, enabled []string) (server.ModScan, error)
	// Fetch downloads the newer versions of these mods into SteamCMD's own
	// folder — the server may be running — and returns the ones ready to be
	// copied, with what went wrong for the rest.
	Fetch func(ctx context.Context, list []server.ModUpdate) ([]server.ModUpdate, error)
	// Sync copies the newer versions into the server (download: fetching what
	// is missing first). The server is stopped and the write lock held.
	Sync func(ctx context.Context, download bool) ([]string, error)
	// After follows every automatic mod update, whatever the mod source: the
	// missions and vehicles the new versions bring. Server stopped, write
	// lock held.
	After func(updated []string)
}

var workshopHooksMu sync.Mutex

// SetWorkshopHooks installs the SteamCMD update hooks.
func (a *App) SetWorkshopHooks(h WorkshopHooks) {
	workshopHooksMu.Lock()
	a.workshop = h
	workshopHooksMu.Unlock()
}

func (a *App) workshopHooks() WorkshopHooks {
	workshopHooksMu.Lock()
	defer workshopHooksMu.Unlock()
	return a.workshop
}

// Sleep is a time the computer slept while the manager ran (its heartbeat
// stopped): the server and the panel were down meanwhile. Lid: the lid or a
// button caused it, which no program can hold off.
type Sleep struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
	Lid  bool      `json:"lid"`
}

// maxSleeps is how many of them are remembered.
const maxSleeps = 5

var sleeps struct {
	mu   sync.Mutex
	list []Sleep
}

// NoteSleep records a sleep that is over.
func NoteSleep(s Sleep) {
	s.From, s.To = s.From.Truncate(time.Second), s.To.Truncate(time.Second)
	sleeps.mu.Lock()
	defer sleeps.mu.Unlock()
	sleeps.list = append(sleeps.list, s)
	if n := len(sleeps.list); n > maxSleeps {
		sleeps.list = append([]Sleep(nil), sleeps.list[n-maxSleeps:]...)
	}
}

// Sleeps are the last times the computer slept, the newest last.
func Sleeps() []Sleep {
	sleeps.mu.Lock()
	defer sleeps.mu.Unlock()
	return append([]Sleep(nil), sleeps.list...)
}
