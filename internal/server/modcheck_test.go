// Copyright (c) 2026 Aristarh Ucolov.
package server

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"sync"
	"testing"
	"time"

	"dayzmanager/internal/config"
)

// modRig is a controller with a stand-in server and a mod source that the
// test scripts.
type modRig struct {
	*Controller
	mu       sync.Mutex
	outdated []ModUpdate
	checkErr error
	prepare  func() ([]ModUpdate, error)
	calls    []string // what happened, in order
	events   []string
	out      bytes.Buffer
}

func (r *modRig) add(s string) {
	r.mu.Lock()
	r.calls = append(r.calls, s)
	r.mu.Unlock()
}

func (r *modRig) seen(s string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, c := range r.calls {
		if c == s {
			n++
		}
	}
	return n
}

func (r *modRig) event(s string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, c := range r.events {
		if c == s {
			n++
		}
	}
	return n
}

type lockedWriter struct{ r *modRig }

func (w lockedWriter) Write(p []byte) (int, error) {
	w.r.mu.Lock()
	defer w.r.mu.Unlock()
	return w.r.out.Write(p)
}

func (r *modRig) logged(s string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Count(r.out.String(), s)
}

func newModRig(t *testing.T, cfg *config.Manager) *modRig {
	t.Helper()
	cfg.ModSource, cfg.ModsFolderPath = config.ModSourceFolder, t.TempDir()
	r := &modRig{}
	r.Controller = NewController(t.TempDir(), cfg, log.New(lockedWriter{r}, "", 0))
	r.ModUpdatesAvailable = func(_ context.Context, _ string, enabled []string) (ModScan, error) {
		r.add("check")
		r.mu.Lock()
		defer r.mu.Unlock()
		return ModScan{Checked: len(enabled), Outdated: append([]ModUpdate(nil), r.outdated...)}, r.checkErr
	}
	r.PrepareModUpdate = func(_ context.Context, _ string, list []ModUpdate) ([]ModUpdate, error) {
		if r.IsRunning() {
			r.add("fetch while running")
		} else {
			r.add("fetch while down")
		}
		if r.prepare != nil {
			return r.prepare()
		}
		return list, nil
	}
	r.UpdateMods = func(_ string, download bool) ([]string, error) {
		switch {
		case r.IsRunning():
			r.add("copy while running")
		case download:
			r.add("copy")
		default:
			r.add("copy only")
		}
		return []string{"@CF"}, nil
	}
	r.Notify = func(ev, _ string) {
		r.mu.Lock()
		r.events = append(r.events, ev)
		r.mu.Unlock()
	}
	return r
}

// waitFor polls until ok; the limit only ends a test that hangs.
func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

// The new version is fetched while the server runs; the restart only copies
// it — and is made once per version, not again at every check while the old
// one is still in place (a copy that failed).
func TestModCheckFetchesThenRestartsOnce(t *testing.T) {
	r := newModRig(t, &config.Manager{AutoUpdateCheckMinutes: 1, Mods: []string{"@CF"}, ServerMods: []string{"@Tools"}})
	r.outdated = []ModUpdate{{Name: "@CF", Version: "2"}}
	fakeServer(t, r.Controller)

	r.modCheckTick(context.Background(), false)
	waitFor(t, "the restart", func() bool { return r.seen("copy") == 1 && !r.restarting.Load() })
	if got := strings.Join(r.calls, ", "); got != "check, fetch while running, copy" {
		t.Fatalf("order: %s", got)
	}
	st := r.ModCheckStatus()
	if st.Checked != 2 || len(st.Updated) != 1 || st.UpdatedAt == 0 {
		t.Fatalf("status after the update: %+v", st)
	}

	// The server is up again and the check still finds the same version.
	fakeServer(t, r.Controller)
	for i := 0; i < 3; i++ {
		r.modMu.Lock()
		r.modNext = time.Time{} // due again
		r.modMu.Unlock()
		r.modCheckTick(context.Background(), false)
	}
	time.Sleep(100 * time.Millisecond)
	if n := r.seen("copy"); n != 1 {
		t.Fatalf("%d restarts for one version", n)
	}
	if n := r.event("modupdatefail"); n != 1 {
		t.Fatalf("the admin was told %d times, want once", n)
	}
	st = r.ModCheckStatus()
	if st.State != ModCheckError || st.Stage != "update" || !strings.Contains(st.Err, "@CF") || st.Fails != 3 {
		t.Fatalf("status of a stuck version: %+v", st)
	}
	if wait := time.Until(time.Unix(st.Next, 0)); wait < 50*time.Minute {
		t.Fatalf("after 3 failures the next try is in %s", wait)
	}

	// A newer version is news: it restarts again.
	r.mu.Lock()
	r.outdated = []ModUpdate{{Name: "@CF", Version: "3"}}
	r.mu.Unlock()
	if !r.CheckModsNow() {
		t.Fatal("check now refused")
	}
	r.modCheckTick(context.Background(), true)
	waitFor(t, "the second restart", func() bool { return r.seen("copy") == 2 })
}

// A download that fails restarts nothing.
func TestModCheckFailedFetchKeepsServerUp(t *testing.T) {
	r := newModRig(t, &config.Manager{AutoUpdateCheckMinutes: 5, Mods: []string{"@CF"}})
	r.outdated = []ModUpdate{{Name: "@CF", Version: "2"}}
	r.prepare = func() ([]ModUpdate, error) { return nil, errors.New("@CF: Timeout") }
	fakeServer(t, r.Controller)
	r.modCheckTick(context.Background(), false)
	time.Sleep(100 * time.Millisecond)
	if !r.IsRunning() || r.seen("copy") != 0 {
		t.Fatalf("restarted for a failed download: %v", r.calls)
	}
	st := r.ModCheckStatus()
	if st.State != ModCheckError || !strings.Contains(st.Err, "Timeout") || r.event("modupdatefail") != 1 {
		t.Fatalf("status %+v events %v", st, r.events)
	}
	if r.logged("Timeout") == 0 {
		t.Fatal("the failure is not in the log")
	}
}

// Issue #18: after a crash loop the check was off without a word. It says so
// (once), and works again when the pause ends.
func TestModCheckSaysWhyItWaits(t *testing.T) {
	r := newModRig(t, &config.Manager{AutoUpdateCheckMinutes: 1, Mods: []string{"@CF"}})
	fakeServer(t, r.Controller)
	r.loopPaused.Store(true)
	for i := 0; i < 3; i++ {
		r.modCheckTick(context.Background(), false)
	}
	if st := r.ModCheckStatus(); st.State != ModCheckWait || st.Reason != ModWaitCrashLoop {
		t.Fatalf("status %+v", st)
	}
	if n := r.logged("paused after repeated crashes"); n != 1 {
		t.Fatalf("logged %d times, want once:\n%s", n, r.out.String())
	}
	if r.seen("check") != 0 {
		t.Fatal("checked while paused")
	}
	r.ClearLoopPause() // Start or Resume
	r.modCheckTick(context.Background(), false)
	if st := r.ModCheckStatus(); r.seen("check") != 1 || st.State != ModCheckIdle || st.Last == 0 || st.Next <= st.Last {
		t.Fatalf("after the pause: %+v, calls %v", st, r.calls)
	}
	if r.logged("all up to date") != 1 {
		t.Fatalf("a check that finds nothing is not in the log:\n%s", r.out.String())
	}
}

// The pause ends by itself once the server has run well for a while.
func TestLoopPauseLiftsOnHealthyRun(t *testing.T) {
	r := newModRig(t, &config.Manager{})
	p := fakeServer(t, r.Controller)
	r.loopPaused.Store(true)
	r.modCheckTick(context.Background(), false)
	if !r.LoopPaused() {
		t.Fatal("lifted for a server that has just started")
	}
	r.Controller.mu.Lock()
	p.startedAt = time.Now().Add(-healthyRun - time.Minute)
	r.Controller.mu.Unlock()
	r.modCheckTick(context.Background(), false)
	if r.LoopPaused() {
		t.Fatal("still paused after a healthy run")
	}
}

// A crashed server comes back at once: with the automatic check on, nothing is
// downloaded first. A planned restart waits for a fetch that is running.
func TestModUpdateBeforeStart(t *testing.T) {
	r := newModRig(t, &config.Manager{AutoUpdateCheckMinutes: 30, AutoUpdateModsOnRestart: true})
	r.beforeRestart(true)
	if r.seen("copy only") != 1 {
		t.Fatalf("after a crash: %v", r.calls)
	}

	fetching := make(chan struct{})
	r.prepare = func() ([]ModUpdate, error) {
		close(fetching)
		time.Sleep(300 * time.Millisecond)
		r.add("fetched")
		return nil, nil
	}
	go func() { _, _ = r.prepareMods(context.Background(), "", nil) }()
	<-fetching
	r.beforeRestart(false)
	if got := strings.Join(r.calls, ", "); !strings.HasSuffix(got, "fetched, copy") {
		t.Fatalf("a restart did not wait for the fetch: %s", got)
	}
}

func TestModBackoff(t *testing.T) {
	for _, c := range []struct {
		every, fails int
		want         time.Duration
	}{{1, 1, 15 * time.Minute}, {1, 3, time.Hour}, {60, 1, time.Hour}, {60, 9, 6 * time.Hour}, {600, 1, 6 * time.Hour}} {
		if got := modBackoff(c.every, c.fails); got != c.want {
			t.Errorf("every %d, %d failures: %s, want %s", c.every, c.fails, got, c.want)
		}
	}
}

// Versions the check has fetched go in with whatever start comes next: the
// admin stopped the server and starts it by hand.
func TestFetchedModsGoInWithAPlainStart(t *testing.T) {
	r := newModRig(t, &config.Manager{AutoUpdateCheckMinutes: 60, Mods: []string{"@CF"}})
	r.forceModUpdate.Store(true)
	for i := 0; i < 2; i++ {
		if err := r.Start(); err == nil {
			t.Fatal("started a server that is not there")
		}
	}
	if r.seen("copy only") != 1 || r.seen("copy") != 0 {
		t.Fatalf("calls: %v", r.calls)
	}
}
