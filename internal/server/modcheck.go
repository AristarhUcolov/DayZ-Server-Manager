// Copyright (c) 2026 Aristarh Ucolov.
//
// The automatic mod check. On the configured cadence, while the server runs,
// the panel asks the mod source whether an enabled mod has a newer version.
// When one does, the new files are fetched first — the server keeps running,
// SteamCMD downloads into a folder of its own — and only then a normal
// countdown restart copies them in its down-window (beforeRestart).
//
// Whatever the check does is logged and kept for the panel (ModCheck): a check
// that waits says for what, a failed one says why. Before v1.3.5 all of that
// was silent, and a paused or failing check looked exactly like "nothing to
// update" (issue #18).
package server

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"dayzmanager/internal/util"
)

// ModUpdate is one enabled mod with a newer version in the mod source.
type ModUpdate struct {
	Name  string `json:"name"`            // "@CF"
	Title string `json:"title,omitempty"` // its name on the Workshop
	// Version names the newer version (Steam's content id, else a time): the
	// panel restarts once per version, not at every check.
	Version string `json:"version,omitempty"`
}

func (u ModUpdate) key() string { return u.Name + "\x1f" + u.Version }

// ModScan is one look at the mod source: how many enabled mods were compared
// (a mod without a Workshop id or a source copy cannot be) and which of them
// have a newer version.
type ModScan struct {
	Checked  int
	Outdated []ModUpdate
}

// States of the automatic mod check.
const (
	ModCheckOff         = "off"         // no cadence set
	ModCheckWait        = "wait"        // cannot check now, see Reason
	ModCheckIdle        = "idle"        // checked, nothing to do; Next is the next time
	ModCheckChecking    = "checking"    // asking the source
	ModCheckDownloading = "downloading" // fetching the new versions, the server runs on
	ModCheckRestart     = "restart"     // the countdown to the update restart runs
	ModCheckError       = "error"       // the last check or update failed, see Err
)

// What the check waits for (ModCheckWait).
const (
	ModWaitStopped   = "stopped"   // the server is not running
	ModWaitCrashLoop = "crashloop" // automatic actions are paused after crashes
	ModWaitRestart   = "restart"   // a restart is counting down or running
	ModWaitNoSource  = "nosource"  // no mod source is set
)

// ModCheck is the automatic mod check as the panel shows it.
type ModCheck struct {
	State   string      `json:"state"`
	Reason  string      `json:"reason,omitempty"`
	Every   int         `json:"every"`             // minutes between checks, 0 = off
	Last    int64       `json:"last,omitempty"`    // when it last asked the source (Unix)
	Next    int64       `json:"next,omitempty"`    // when it asks again
	Checked int         `json:"checked,omitempty"` // mods compared then
	Found   []ModUpdate `json:"found,omitempty"`   // newer versions found then
	Err     string      `json:"error,omitempty"`   // what went wrong
	Stage   string      `json:"stage,omitempty"`   // of Err: "check" (asking) | "update" (fetching, copying)
	Fails   int         `json:"fails,omitempty"`   // failures in a row
	// Updated: the last automatic update that went in — when and which mods.
	Updated     []string `json:"updated,omitempty"`
	UpdatedAt   int64    `json:"updatedAt,omitempty"`
	UpdateFails string   `json:"updateError,omitempty"` // mods the last restart could not update
}

// healthyRun is how long the server must run after a crash loop before the
// automatic actions come back by themselves.
const healthyRun = 30 * time.Minute

// ModCheckStatus is the automatic mod check's state for the panel.
func (c *Controller) ModCheckStatus() ModCheck {
	s := c.schedSnapshot()
	c.modMu.Lock()
	defer c.modMu.Unlock()
	st := c.modStatus
	st.Every = s.autoUpdateCheckMinutes
	st.Found = append([]ModUpdate(nil), st.Found...)
	st.Updated = append([]string(nil), st.Updated...)
	busy := st.State == ModCheckChecking || st.State == ModCheckDownloading
	switch {
	case busy:
	case st.Every <= 0:
		st.State, st.Reason, st.Next = ModCheckOff, "", 0
	default:
		// Said live, not as of the last tick of the loop.
		if why := c.modCheckBlocked(s); why == ModWaitRestart && st.State == ModCheckRestart {
			break
		} else if why != "" {
			st.State, st.Reason = ModCheckWait, why
		} else if st.State == "" || st.State == ModCheckOff || st.State == ModCheckWait || st.State == ModCheckRestart {
			st.State, st.Reason = ModCheckIdle, ""
		}
	}
	return st
}

// CheckModsNow asks for a mod check right away (the panel's "Check now"): the
// same check the cadence runs, restart included. It forgets earlier failures,
// so a version that did not go in gets another try. False: one is running.
func (c *Controller) CheckModsNow() bool {
	c.modMu.Lock()
	busy := c.modStatus.State == ModCheckChecking || c.modStatus.State == ModCheckDownloading
	if !busy {
		c.modNext, c.modTried, c.modStatus.Fails = time.Time{}, nil, 0
	}
	c.modMu.Unlock()
	if busy {
		return false
	}
	select {
	case c.modCheckKick <- struct{}{}:
	default: // one is queued already
	}
	return true
}

// modCheckBlocked says why no check can run now, "" when one can.
func (c *Controller) modCheckBlocked(s scheduleConfig) string {
	switch {
	case s.modSourceDir == "":
		return ModWaitNoSource
	case c.restarting.Load() || c.cycling.Load():
		return ModWaitRestart
	case !c.IsRunning() || c.IsStopping():
		return ModWaitStopped
	case c.loopPaused.Load():
		return ModWaitCrashLoop
	}
	return ""
}

// enabledMods are the mods the server loads, for players and on its own.
func (s scheduleConfig) enabledMods() []string {
	return append(append(make([]string, 0, len(s.mods)+len(s.serverMods)), s.mods...), s.serverMods...)
}

var modWaitText = map[string]string{
	ModWaitStopped:   "the server is not running",
	ModWaitCrashLoop: "automatic actions are paused after repeated crashes (Dashboard → Resume, or start the server again)",
	ModWaitRestart:   "a restart is under way",
	ModWaitNoSource:  "no mod source is set (Settings → Mod source)",
}

func (c *Controller) modUpdateCheckLoop(stop <-chan struct{}) {
	// Cancelled with the loop: a download must not outlive the panel.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-stop
		cancel()
	}()
	every := 15 * time.Second
	if c.tickOverride > 0 {
		every = c.tickOverride
	}
	first := time.Minute // the panel has just started: let it settle
	if c.tickOverride > 0 {
		first = c.tickOverride
	}
	wait := first
	for {
		now := false
		select {
		case <-stop:
			return
		case <-c.modCheckKick:
			now = true
		case <-time.After(wait):
		}
		wait = every
		c.modCheckTick(ctx, now)
	}
}

// modCheckTick runs one round of the loop: nothing until the next check is
// due (now: the admin asked), then the check and what follows from it.
func (c *Controller) modCheckTick(ctx context.Context, now bool) {
	s := c.schedSnapshot()
	c.liftLoopPause()
	if c.ModUpdatesAvailable == nil || (s.autoUpdateCheckMinutes <= 0 && !now) {
		c.modMu.Lock()
		c.modNext, c.modWaitLogged = time.Time{}, ""
		c.modStatus.State, c.modStatus.Reason, c.modStatus.Next = ModCheckOff, "", 0
		c.modMu.Unlock()
		return
	}
	c.modMu.Lock()
	due := now || !time.Now().Before(c.modNext)
	c.modMu.Unlock()
	if !due {
		return
	}
	if why := c.modCheckBlocked(s); why != "" {
		c.modMu.Lock()
		logIt := c.modWaitLogged != why && why != ModWaitRestart
		if logIt {
			c.modWaitLogged = why
		}
		c.modStatus.State, c.modStatus.Reason = ModCheckWait, why
		c.modMu.Unlock()
		if logIt {
			c.log.Printf("automatic mod check: waiting — %s", modWaitText[why])
		}
		return
	}
	c.modCheckRun(ctx, s)
}

// modCheckRun asks the source, fetches what is newer and restarts for it.
func (c *Controller) modCheckRun(ctx context.Context, s scheduleConfig) {
	every := time.Duration(s.autoUpdateCheckMinutes) * time.Minute
	if every <= 0 {
		every = time.Hour // "check now" with the cadence off
	}
	started := time.Now()
	c.setModCheck(func(st *ModCheck) {
		c.modWaitLogged = ""
		st.State, st.Reason, st.Last = ModCheckChecking, "", started.Unix()
	})

	scan, err := c.ModUpdatesAvailable(ctx, s.modSourceDir, s.enabledMods())
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		// Steam did not answer: asked again soon, no alarm.
		c.modCheckFailed(scan, "check", err.Error(), max(every, 5*time.Minute))
		return
	}
	if len(scan.Outdated) == 0 {
		c.modCheckDone(scan, every)
		c.log.Printf("automatic mod check: %d enabled mod(s) compared, all up to date", scan.Checked)
		return
	}
	names := modNames(scan.Outdated)
	c.log.Printf("automatic mod check: %d of %d enabled mod(s) have a newer version: %s", len(scan.Outdated), scan.Checked, names)

	// Fetch first, with the server running: the players wait only for the
	// copy, not for gigabytes from Steam.
	ready := scan.Outdated
	var prepErr error
	if c.PrepareModUpdate != nil {
		c.setModCheck(func(st *ModCheck) {
			st.State, st.Checked, st.Found, st.Err = ModCheckDownloading, scan.Checked, scan.Outdated, ""
		})
		ready, prepErr = c.prepareMods(ctx, s.modSourceDir, scan.Outdated)
		if ctx.Err() != nil {
			return
		}
		if prepErr != nil {
			c.log.Printf("automatic mod update: %v", prepErr)
		}
	}

	// A version the last restart was already made for, and still not in: the
	// restart is not repeated for it (it would go on for ever).
	var fresh, stuck []ModUpdate
	c.modMu.Lock()
	for _, u := range ready {
		if c.modTried[u.key()] {
			stuck = append(stuck, u)
		} else {
			fresh = append(fresh, u)
		}
	}
	lastErr := c.modStatus.UpdateFails
	c.modMu.Unlock()

	if len(fresh) == 0 {
		msg := ""
		switch {
		case prepErr != nil:
			msg = prepErr.Error()
		case len(stuck) > 0 && lastErr != "":
			msg = lastErr
		case len(stuck) > 0:
			msg = "still the old version after the update restart: " + modNames(stuck)
		default:
			msg = "nothing could be downloaded: " + names
		}
		c.modCheckFailed(scan, "update", msg, 0)
		return
	}

	// Whatever restarts the server next — this countdown, the admin, the
	// schedule — copies the new versions.
	c.modMu.Lock()
	c.modPending = append([]ModUpdate(nil), ready...)
	c.modMu.Unlock()
	c.forceModUpdate.Store(true)
	if why := c.modCheckBlocked(c.schedSnapshot()); why != "" {
		// The download took a while: the server was stopped, or is already
		// restarting (which copies them too).
		c.modCheckDone(scan, every)
		c.log.Printf("automatic mod update: %s downloaded; copied at the next restart (%s)", modNames(ready), modWaitText[why])
		return
	}
	if c.quiet("modupdate") {
		c.modCheckDone(scan, every)
		c.log.Printf("automatic mod update: %s downloaded; copied at the next restart (the admin called the update restart off)", modNames(ready))
		return
	}
	c.setModCheck(func(st *ModCheck) {
		st.State, st.Checked, st.Found, st.Fails = ModCheckRestart, scan.Checked, scan.Outdated, 0
		st.Err, st.Stage = "", ""
		if prepErr != nil {
			st.Err, st.Stage = prepErr.Error(), "update"
		}
		c.modNext = time.Now().Add(every)
		st.Next = c.modNext.Unix()
	})
	c.log.Printf("automatic mod update: restarting for %s", modNames(fresh))
	go util.SafeGo(c.log, "mod update restart", func() { c.restartSoon("modupdate") })
}

func (c *Controller) setModCheck(fn func(st *ModCheck)) {
	c.modMu.Lock()
	defer c.modMu.Unlock()
	fn(&c.modStatus)
}

// modCheckDone records a check that ended well.
func (c *Controller) modCheckDone(scan ModScan, every time.Duration) {
	c.setModCheck(func(st *ModCheck) {
		st.State, st.Checked, st.Found, st.Err, st.Stage, st.Fails = ModCheckIdle, scan.Checked, scan.Outdated, "", "", 0
		c.modTold = false
		c.modNext = time.Now().Add(every)
		st.Next = c.modNext.Unix()
	})
}

// modCheckFailed records a failure of a stage ("check" or "update") and when
// to try again: after wait, or with a growing pause when wait is 0. A failed
// update is told to the admin (Discord), once per row of failures.
func (c *Controller) modCheckFailed(scan ModScan, stage, msg string, wait time.Duration) {
	tell := false
	c.setModCheck(func(st *ModCheck) {
		st.Fails++
		if stage == "update" && !c.modTold {
			c.modTold, tell = true, true
		}
		if wait <= 0 {
			wait = modBackoff(c.schedSnapshot().autoUpdateCheckMinutes, st.Fails)
		}
		st.State, st.Err, st.Stage = ModCheckError, msg, stage
		if scan.Checked > 0 {
			st.Checked, st.Found = scan.Checked, scan.Outdated
		}
		c.modNext = time.Now().Add(wait)
		st.Next = c.modNext.Unix()
	})
	c.log.Printf("automatic mod %s failed: %s — next try in %s", stage, msg, wait.Round(time.Minute))
	if tell {
		c.notify("modupdatefail", msg)
	}
}

// prepareMods runs PrepareModUpdate, one fetch at a time.
func (c *Controller) prepareMods(ctx context.Context, src string, list []ModUpdate) ([]ModUpdate, error) {
	done := make(chan struct{})
	for {
		c.modMu.Lock()
		busy := c.modPrep
		if busy == nil {
			c.modPrep = done
			c.modMu.Unlock()
			break
		}
		c.modMu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-busy:
		}
	}
	defer func() {
		c.modMu.Lock()
		c.modPrep = nil
		c.modMu.Unlock()
		close(done)
	}()
	return c.PrepareModUpdate(ctx, src, list)
}

// waitModPrep waits for a running fetch of new mod versions, d at most.
func (c *Controller) waitModPrep(d time.Duration) {
	c.modMu.Lock()
	busy := c.modPrep
	c.modMu.Unlock()
	if busy == nil {
		return
	}
	c.log.Printf("auto-update mods: waiting for the download that is running (%s at most)", d)
	select {
	case <-busy:
	case <-time.After(d):
		c.log.Printf("auto-update mods: the download is still running — starting the server with what is there")
	}
}

// prefetchMods fetches newer mod versions during a restart's countdown, so
// its down-window only copies them. Best effort: whatever is missing then is
// fetched there, as before.
func (c *Controller) prefetchMods(stop <-chan struct{}) {
	s := c.schedSnapshot()
	if c.PrepareModUpdate == nil || c.ModUpdatesAvailable == nil || s.modSourceDir == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	scan, err := c.ModUpdatesAvailable(ctx, s.modSourceDir, s.enabledMods())
	if err != nil {
		c.log.Printf("mod check before the restart: %v", err)
		return
	}
	if len(scan.Outdated) == 0 {
		return
	}
	c.log.Printf("before the restart: fetching the newer version of %s", modNames(scan.Outdated))
	if _, err := c.prepareMods(ctx, s.modSourceDir, scan.Outdated); err != nil {
		c.log.Printf("mod fetch before the restart: %v", err)
	}
}

// modBackoff is the pause after n failures in a row: at least 15 minutes,
// doubled each time, 6 hours at most.
func modBackoff(everyMin, fails int) time.Duration {
	d := time.Duration(everyMin) * time.Minute
	if d < 15*time.Minute {
		d = 15 * time.Minute
	}
	for i := 1; i < fails && d < 6*time.Hour; i++ {
		d *= 2
	}
	if d > 6*time.Hour {
		d = 6 * time.Hour
	}
	return d
}

// modUpdateRan records what a restart's mod update did (beforeRestart).
func (c *Controller) modUpdateRan(updated []string, err error) {
	c.modMu.Lock()
	defer c.modMu.Unlock()
	if len(c.modPending) > 0 {
		if c.modTried == nil {
			c.modTried = map[string]bool{}
		}
		for _, u := range c.modPending {
			c.modTried[u.key()] = true
		}
		c.modPending = nil
	}
	c.modStatus.UpdateFails = ""
	if err != nil {
		c.modStatus.UpdateFails = err.Error()
	}
	if len(updated) > 0 {
		c.modStatus.Updated = append([]string(nil), updated...)
		c.modStatus.UpdatedAt = time.Now().Unix()
		if err == nil {
			c.modTold = false // the next failure is news again
		}
	}
}

// liftLoopPause ends the crash-loop pause once the server has run well for a
// while: the pause stops endless restarts, not the schedule of a healthy
// server.
func (c *Controller) liftLoopPause() {
	if !c.loopPaused.Load() || !c.IsRunning() || c.Uptime() < healthyRun {
		return
	}
	c.ClearLoopPause()
	c.log.Printf("the server has run for %s without a crash — automatic restarts and checks are on again", healthyRun)
}

func modNames(list []ModUpdate) string {
	names := make([]string, 0, len(list))
	for _, u := range list {
		names = append(names, u.Name)
	}
	sort.Strings(names)
	if len(names) > 12 {
		return strings.Join(names[:12], ", ") + fmt.Sprintf(" and %d more", len(names)-12)
	}
	return strings.Join(names, ", ")
}
