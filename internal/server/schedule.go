// Copyright (c) 2026 Aristarh Ucolov.
//
// Restart scheduling. Every automatic restart — interval, daily HH:MM, memory,
// mod update, scheduled profile or wipe — goes through restartAt(target): a
// countdown against one absolute deadline. Announcements fire at target-N
// minutes, the optional kick/lock window opens at target-K seconds, and the
// restart happens at target. The dashboard reads the same target (NextRestart),
// so the panel and the players always see the same time. The admin can move
// that deadline or call the restart off (countdown.go).
//
// Before v1.0.0 the countdown was a chain of relative sleeps started from a
// long, pre-computed wait. A manual restart (or crash-watchdog restart) during
// that wait left the stale timer armed, so the server restarted on the OLD
// schedule while the dashboard — computing from the new uptime — still showed
// minutes to go: players were told "3 minutes" while the panel said 8.
package server

import (
	"fmt"
	"strings"
	"time"

	"dayzmanager/internal/config"
	"dayzmanager/internal/types"
	"dayzmanager/internal/util"
)

// RestartPlan describes the next automatic restart.
type RestartPlan struct {
	At           time.Time `json:"at"`
	Reason       string    `json:"reason"`       // interval | scheduled | messages | memory | modupdate | profile | wipe | …
	Active       bool      `json:"active"`       // countdown in progress (players are being warned)
	WaitingEmpty bool      `json:"waitingEmpty"` // deferred until the server is empty
	Kicking      bool      `json:"kicking"`      // inside the kick/lock window
	Postponed    bool      `json:"postponed"`    // moved by the admin
	Wipe         string    `json:"wipe"`         // the wipe that goes in with it (WipeAll, WipeWorld), "" none
}

// processStats is swappable for tests.
var processStats = func(pid int) (float64, uint64, error) { return util.ProcessStats(uint32(pid)) }

// tickEvery is the supervisor resolution. Five seconds keeps restarts on time
// without busy-looping.
const tickEvery = 5 * time.Second

// tick is the supervisor resolution for this controller (tests shorten it
// before starting the loops).
func (c *Controller) tick() time.Duration {
	if c.tickOverride > 0 {
		return c.tickOverride
	}
	return tickEvery
}

// defaultWarnMessage is the countdown text when none is configured.
const defaultWarnMessage = "Server restart in {m} min"

// defaultKickMessage is the kick reason when none is configured.
const defaultKickMessage = "Server restart - please reconnect in a few minutes"

// leadTime is how long before the restart moment the countdown must start: the
// earliest warning or the kick window, whichever is longer.
func leadTime(s scheduleConfig) time.Duration {
	lead := time.Duration(maxWarnMinutes(s.restartWarnMinutes)) * time.Minute
	if k := time.Duration(s.restartKickSeconds) * time.Second; k > lead {
		lead = k
	}
	return lead
}

// formatWarn renders the countdown message for m minutes left.
func formatWarn(tpl string, m int) string {
	if strings.TrimSpace(tpl) == "" {
		tpl = defaultWarnMessage
	}
	if strings.Contains(tpl, "{m}") {
		return strings.ReplaceAll(tpl, "{m}", fmt.Sprint(m))
	}
	return fmt.Sprintf("%s (%d)", tpl, m)
}

// NextRestart returns the next automatic restart the supervisor will perform,
// or nil when none is scheduled (or the server is down). An active countdown
// always wins, so the dashboard shows exactly what players were told.
func (c *Controller) NextRestart() *RestartPlan {
	if p := c.plan.Load(); p != nil {
		cp := *p
		cp.Wipe = c.wipeWith(cp.At)
		return &cp
	}
	if !c.IsRunning() || c.loopPaused.Load() {
		return nil
	}
	s := c.schedSnapshot()
	now := time.Now()
	var best *RestartPlan
	// At the same moment the later one is what the restart is about: a wipe
	// before a profile before a plain restart.
	consider := func(at time.Time, reason string) {
		if best == nil || !at.After(best.At) {
			best = &RestartPlan{At: at, Reason: reason}
		}
	}
	if at, reason, ok := c.intervalPlan(s); ok {
		if min := now.Add(leadTime(c.scheduleFor(s, reason))); at.Before(min) {
			at = min // overdue: the loop will count down from now
		}
		consider(at, reason)
	} else if p := c.current(); p != nil && p.countdown > 0 && c.missionMessages() == nil {
		// DayZ's own countdown (messages.xml) shuts the server down then.
		if at := p.startedAt.Add(time.Duration(p.countdown) * time.Minute); at.After(now) {
			consider(at, "messages")
		}
	}
	from := c.scheduleFrom(now)
	for _, hhmm := range s.scheduledRestarts {
		if at, ok := nextOccurrence(hhmm, s.scheduledRestartDays[strings.TrimSpace(hhmm)], from); ok {
			consider(at, "scheduled")
		}
	}
	if at, ok := c.nextProfile(now); ok {
		consider(at, "profile")
	}
	if w, ok := c.NextWipe(); ok && c.StageWipe != nil {
		if min := now.Add(leadTime(s)); w.At.Before(now) {
			w.At = min // its time went by a moment ago: counted down from now
		}
		consider(w.At, "wipe")
	}
	if best != nil {
		best.Wipe = c.wipeWith(best.At)
	}
	return best
}

// nextOccurrence returns the first moment at or after `after` whose wall clock
// reads hh:mm (local time) on one of the given weekdays (0 = Sunday … 6 =
// Saturday; none = every day).
func nextOccurrence(hhmm string, days []int, after time.Time) (time.Time, bool) {
	t, err := time.Parse("15:04", strings.TrimSpace(hhmm))
	if err != nil {
		return time.Time{}, false
	}
	for i := 0; i <= 7; i++ {
		at := time.Date(after.Year(), after.Month(), after.Day()+i, t.Hour(), t.Minute(), 0, 0, after.Location())
		if !at.Before(after) && onDay(days, at.Weekday()) {
			return at, true
		}
	}
	return time.Time{}, false
}

// onDay reports whether a weekday is one of days (none = every day).
func onDay(days []int, d time.Weekday) bool {
	if len(days) == 0 {
		return true
	}
	for _, x := range days {
		if time.Weekday(x) == d {
			return true
		}
	}
	return false
}

// sameRun reports whether the server is still the same run the countdown was
// armed for — not stopped, not restarted by hand in the meantime.
func (c *Controller) sameRun(gen int64) bool {
	return c.IsRunning() && !c.IsStopping() && c.runGen.Load() == gen
}

// sleepUntil waits until t, waking every second to notice a stop, a manual
// restart, the admin's order to postpone it or call it off, or manager
// shutdown. Returns false when the countdown must abort.
func (c *Controller) sleepUntil(t time.Time, gen int64, stop <-chan struct{}) bool {
	for {
		if !c.sameRun(gen) || c.order.Load() != nil {
			return false
		}
		d := time.Until(t)
		if d <= 0 {
			return true
		}
		if d > time.Second {
			d = time.Second
		}
		select {
		case <-stop:
			return false
		case <-time.After(d):
		}
	}
}

func (c *Controller) loopStop() <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.restartStop == nil {
		return make(chan struct{}) // never closes: loops not started (tests)
	}
	return c.restartStop
}

// say broadcasts to everyone, logging the outcome.
func (c *Controller) say(msg string) {
	if c.Broadcast == nil {
		return
	}
	if err := c.Broadcast.Say(msg); err != nil {
		c.log.Printf("rcon broadcast %q: %v", msg, err)
		return
	}
	c.log.Printf("rcon broadcast: %s", msg)
}

// lockAndKick opens the pre-restart window: lock the server so nobody new can
// join, then kick everyone — repeating every few seconds so anyone who slips in
// (or reconnects) is kicked again until the restart. Returns false if the
// countdown was cancelled meanwhile (the lock is then lifted again).
func (c *Controller) lockAndKick(target time.Time, gen int64, stop <-chan struct{}, s scheduleConfig) bool {
	msg := s.restartKickMessage
	if strings.TrimSpace(msg) == "" {
		msg = defaultKickMessage
	}
	locked := false
	if s.restartLock && c.LockServer != nil {
		if err := c.LockServer(true); err != nil {
			c.log.Printf("pre-restart lock: %v (continuing with kicks)", err)
		} else {
			locked = true
			c.log.Printf("server locked for the restart")
		}
	}
	for {
		if c.KickAll != nil {
			if n, err := c.KickAll(msg); err != nil {
				c.log.Printf("pre-restart kick: %v", err)
			} else if n > 0 {
				c.log.Printf("pre-restart kick: %d player(s) disconnected", n)
			}
		}
		next := time.Now().Add(10 * time.Second)
		if next.After(target) {
			next = target
		}
		if !c.sleepUntil(next, gen, stop) {
			if locked && c.IsRunning() && c.LockServer != nil {
				_ = c.LockServer(false)
			}
			c.log.Printf("restart countdown cancelled during the kick window")
			return false
		}
		if !time.Now().Before(target) {
			return true
		}
	}
}

// waitForEmpty blocks until the server has no players online, returning true.
// Returns false when maxWaitMin (>0) elapses with players still connected, or
// when the count is unknown (RCon down) — then we can't confirm empty, so the
// caller counts down instead of deferring forever.
func (c *Controller) waitForEmpty(maxWaitMin int, gen int64, stop <-chan struct{}) bool {
	if c.PlayerCount == nil {
		return true
	}
	start := time.Now()
	for {
		if !c.sameRun(gen) || c.loopPaused.Load() {
			return true // already down / paused — nothing to wait for
		}
		if c.order.Load() != nil {
			return false
		}
		switch n := c.PlayerCount(); {
		case n == 0:
			return true
		case n < 0:
			return false
		}
		if maxWaitMin > 0 && time.Since(start) >= time.Duration(maxWaitMin)*time.Minute {
			return false
		}
		for i := 0; i < 30; i++ {
			select {
			case <-stop:
				return false
			case <-time.After(time.Second):
			}
			// A restart waits for hours maybe; a wipe has its time: this
			// restart stops waiting and takes it along.
			if c.wipeCalls() {
				c.dontWait.Store(true)
			}
			if c.dontWait.Load() || c.order.Load() != nil {
				return false
			}
		}
	}
}

// restartSoon starts a countdown that ends one lead-time from now (memory
// threshold, mod update): players still get every configured warning.
func (c *Controller) restartSoon(reason string) {
	if c.restarting.Load() {
		return
	}
	target := time.Now().Add(leadTime(c.schedSnapshot()))
	if err := c.restartAt(target, reason); err != nil {
		c.log.Printf("%s restart failed: %v", reason, err)
	}
}

// StartAutoRestartLoop starts the supervisor goroutines (once, at boot). Each
// loop gates on IsRunning() and its own config flags, so they idle harmlessly
// until the server is up and something is configured.
func (c *Controller) StartAutoRestartLoop() {
	c.mu.Lock()
	if c.restartStop != nil {
		c.mu.Unlock()
		return
	}
	stop := make(chan struct{})
	c.restartStop = stop
	c.mu.Unlock()

	// SafeLoop: a bug in one loop must not take the manager (and with it
	// every other schedule and the crash watchdog) down.
	go util.SafeLoop(c.log, "interval restart loop", func() { c.intervalRestartLoop(stop) })
	go util.SafeLoop(c.log, "scheduled restart loop", func() { c.scheduledRestartLoop(stop) })
	go util.SafeLoop(c.log, "announcement loop", func() { c.scheduledAnnounceLoop(stop) })
	go util.SafeLoop(c.log, "interval announcement loop", func() { c.intervalAnnounceLoop(stop) })
	go util.SafeLoop(c.log, "join message loop", func() { c.joinMessagesLoop(stop) })
	go util.SafeLoop(c.log, "messages.xml loop", func() { c.missionMessagesLoop(stop) })
	go util.SafeLoop(c.log, "mod update check loop", func() { c.modUpdateCheckLoop(stop) })
	go util.SafeLoop(c.log, "server update check loop", func() { c.serverUpdateCheckLoop(stop) })
	go util.SafeLoop(c.log, "memory restart loop", func() { c.memRestartLoop(stop) })
}

func (c *Controller) StopAutoRestartLoop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.restartStop != nil {
		close(c.restartStop)
		c.restartStop = nil
	}
}

// intervalPlan is the restart that comes a while after the server's start: the
// panel's interval, or the countdown of messages.xml where the panel runs it.
func (c *Controller) intervalPlan(s scheduleConfig) (at time.Time, reason string, ok bool) {
	every := 0
	if s.autoRestartEnabled && s.autoRestartSeconds > 0 {
		every, reason = s.autoRestartSeconds, "interval"
	} else if m, has := c.missionCountdown(s); has {
		every, reason = m.Deadline*60, "messages"
	} else {
		return time.Time{}, "", false
	}
	from := c.countedFrom(reason)
	if from.IsZero() {
		return time.Time{}, "", false
	}
	return from.Add(time.Duration(every) * time.Second), reason, true
}

// scheduleFor is the schedule as a restart for this reason uses it. The
// countdown of messages.xml has its own text and warnings, and its time stands:
// the players have been told it an hour ahead.
func (c *Controller) scheduleFor(s scheduleConfig, reason string) scheduleConfig {
	if reason != "messages" {
		return s
	}
	if m, ok := c.missionCountdown(s); ok {
		s.restartWarnMinutes = nil
		for _, step := range missionSteps {
			if step <= missionLead && step <= m.Deadline {
				s.restartWarnMinutes = append(s.restartWarnMinutes, step)
			}
		}
		s.restartWarnMessage = types.CountdownTemplate(m.Text)
		s.restartOnlyWhenEmpty = false
	}
	return s
}

// intervalRestartLoop cycles the server every AutoRestartSeconds of uptime
// (the classic .bat `timeout 14390 && taskkill && goto start`). The deadline is
// re-derived from the CURRENT process's start time on every tick, so a manual
// or watchdog restart moves it — no stale timer can fire on an old schedule.
func (c *Controller) intervalRestartLoop(stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		case <-time.After(c.tick()):
		}
		if !c.IsRunning() || c.loopPaused.Load() || c.restarting.Load() {
			continue
		}
		s := c.schedSnapshot()
		target, reason, ok := c.intervalPlan(s)
		if !ok {
			continue
		}
		s = c.scheduleFor(s, reason)
		if time.Until(target) > leadTime(s) {
			continue
		}
		// Overdue (the interval was just enabled on a long-running or adopted
		// server): give players the full countdown instead of restarting now.
		if min := time.Now().Add(leadTime(s)); target.Before(min) {
			target = min
		}
		if err := c.restartAt(target, reason); err != nil {
			c.log.Printf("restart (%s) failed: %v", reason, err)
		}
	}
}

// scheduledRestartLoop restarts the server exactly at each configured daily
// HH:MM (server local time), starting the countdown one lead-time early so
// every warning lands on time. Scheduled config profiles and wipes use the
// same path: they go in inside that restart's down-window.
func (c *Controller) scheduledRestartLoop(stop <-chan struct{}) {
	fired := map[string]bool{} // target instant (RFC3339) → handled
	for {
		select {
		case <-stop:
			return
		case <-time.After(c.tick()):
		}
		s := c.schedSnapshot()
		lead := leadTime(s)
		now := time.Now()
		if !c.restarting.Load() && !c.cycling.Load() {
			if !c.IsRunning() {
				c.wipeWhileDown()
			}
			c.missedProfiles(now)
		}
		if !c.IsRunning() || c.loopPaused.Load() || c.restarting.Load() {
			continue
		}
		// Look 30s back so a tick that lands just after hh:mm still fires, but
		// not to before this start of the server: one that has just come up is
		// not taken down again for a time that went by while it was off.
		from := now.Add(-30 * time.Second)
		if up := c.StartedAt(); up.After(from) {
			from = up
		}
		from = c.scheduleFrom(from)

		type trigger struct {
			at      time.Time
			reason  string
			profile string
		}
		var due *trigger
		for _, hhmm := range s.scheduledRestarts {
			if at, ok := nextOccurrence(hhmm, s.scheduledRestartDays[strings.TrimSpace(hhmm)], from); ok && at.Sub(now) <= lead && !fired[at.Format(time.RFC3339)] {
				if due == nil || at.Before(due.at) {
					due = &trigger{at: at, reason: "scheduled"}
				}
			}
		}
		// A profile and a wipe are not in fired: they stay open until they went
		// in (profiles.go, wipe.go). One at the time of another restart goes in
		// with it (beforeRestart). One that is found late — its time went by,
		// the server came up just now — still gets the full countdown: nobody
		// is thrown out, or loses a world, unwarned.
		if c.ApplyStaged != nil {
			if slug, at, ok := c.openProfile(now.Add(lead)); ok {
				if at.Before(now.Add(-30*time.Second)) || at.Before(c.StartedAt()) {
					at = now.Add(lead)
				}
				if due == nil || !at.After(due.at) {
					due = &trigger{at: at, reason: "profile", profile: slug}
				}
			}
		}
		if c.StageWipe != nil {
			if w, ok := c.openWipe(s, now.Add(lead)); ok {
				if w.At.Before(now) || w.At.Sub(now) < lead-time.Minute {
					w.At = now.Add(lead)
				}
				if due == nil || !w.At.After(due.at) {
					if due == nil {
						due = &trigger{}
					}
					due.at, due.reason = w.At, "wipe"
				}
			}
		}
		if due == nil {
			continue
		}
		fired[due.at.Format(time.RFC3339)] = true
		if due.profile != "" {
			c.log.Printf("scheduled profile %q at %s — restarting to apply", due.profile, due.at.Format("15:04"))
		}
		// Forget old entries so the map can't grow forever.
		for k := range fired {
			if t, err := time.Parse(time.RFC3339, k); err == nil && now.Sub(t) > 48*time.Hour {
				delete(fired, k)
			}
		}
		if err := c.restartWithProfile(due.at, due.reason, due.profile); err != nil {
			c.log.Printf("scheduled restart failed: %v", err)
		}
	}
}

// memRestartLoop cycles the server when the DayZServer process RSS crosses the
// configured threshold (memory creep on long uptimes).
func (c *Controller) memRestartLoop(stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		case <-time.After(time.Minute):
		}
		s := c.schedSnapshot()
		if !s.restartOnHighMem || s.restartMemThreshMB <= 0 || !c.IsRunning() || c.loopPaused.Load() || c.restarting.Load() || c.quiet("memory") {
			continue
		}
		pid := c.PID()
		if pid <= 0 {
			continue
		}
		_, memBytes, err := processStats(pid)
		if err != nil || memBytes == 0 {
			continue
		}
		if memBytes >= uint64(s.restartMemThreshMB)*1024*1024 {
			c.log.Printf("smart restart: memory %d MB >= threshold %d MB — restarting",
				memBytes/1024/1024, s.restartMemThreshMB)
			c.restartSoon("memory")
		}
	}
}

// serverUpdateCheckLoop asks Steam for a new DayZ server build on the
// configured cadence (notify and auto modes; the hook tells the admin about a
// new one). In auto mode a running server then restarts with the usual
// countdown and the update runs in its down-window (beforeRestart). A stopped
// server is only told about: the admin stopped it, the admin starts it.
func (c *Controller) serverUpdateCheckLoop(stop <-chan struct{}) {
	var lastCheck time.Time
	first := true
	for {
		wait := time.Minute
		if first {
			wait = 2 * time.Minute // the panel has just started: let it settle
		}
		select {
		case <-stop:
			return
		case <-time.After(wait):
		}
		first = false
		s := c.schedSnapshot()
		if s.serverUpdateMode == config.ServerUpdateOff || c.ServerUpdateAvailable == nil {
			continue
		}
		every := s.serverUpdateEvery
		if every < 10 {
			every = 10
		}
		if time.Since(lastCheck) < time.Duration(every)*time.Minute {
			continue
		}
		lastCheck = time.Now()
		avail, err := c.ServerUpdateAvailable()
		if err != nil {
			c.log.Printf("server update check: %v", err)
			continue
		}
		if !avail || s.serverUpdateMode != config.ServerUpdateAuto {
			continue
		}
		if !c.IsRunning() || c.restarting.Load() {
			continue
		}
		if c.loopPaused.Load() {
			c.log.Printf("DayZ server update available — waiting: %s", modWaitText[ModWaitCrashLoop])
			continue
		}
		if c.quiet("serverupdate") {
			c.log.Printf("DayZ server update available — the admin called its restart off a while ago; asked again at the next check")
			continue
		}
		c.log.Printf("DayZ server update available — updating in a restart")
		c.forceServerUpdate.Store(true)
		go util.SafeGo(c.log, "server update restart", func() { c.restartSoon("serverupdate") })
	}
}

// maxWarnMinutes returns the largest entry in the warning list (0 if empty).
func maxWarnMinutes(warn []int) int {
	m := 0
	for _, w := range warn {
		if w > m {
			m = w
		}
	}
	return m
}

// shiftHHMM parses an "HH:MM" string, shifts it by deltaMinutes (may be
// negative), and re-formats as "HH:MM", wrapping across midnight. Returns the
// input unchanged if it isn't a valid time.
func shiftHHMM(hhmm string, deltaMinutes int) string {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return hhmm
	}
	return t.Add(time.Duration(deltaMinutes) * time.Minute).Format("15:04")
}
