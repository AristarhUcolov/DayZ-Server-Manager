// Copyright (c) 2026 Aristarh Ucolov.
//
// One countdown to a restart, and what the admin can do about it while it
// runs: postpone it, or call it off.
package server

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"dayzmanager/internal/util"
)

// countdownOrder is what the admin asked of the countdown that is running.
type countdownOrder struct {
	postpone time.Duration
	now      bool // count down now, not at the time it was postponed to
	// neither: call it off
}

// calledOffFor is how long a restart without a time of its own (memory, an
// update) stays quiet after the admin called one off.
const calledOffFor = time.Hour

var errNoCountdown = errors.New("no restart is counting down")

// restartAt runs one countdown to target and restarts the server there. Only
// one countdown runs at a time; a second trigger while one is pending is
// ignored (the pending one already covers it). The countdown aborts — without
// restarting — if the server is stopped or restarted by hand meanwhile.
func (c *Controller) restartAt(target time.Time, reason string) error {
	if !c.restarting.CompareAndSwap(false, true) {
		return nil
	}
	defer c.restarting.Store(false)
	c.flowBegins(time.Now())
	defer func() { c.flowEnd.Store(time.Now().UnixNano()) }()
	defer c.dontWait.Store(false)
	defer c.order.Store(nil)
	defer c.plan.Store(nil)

	gen := c.runGen.Load()
	stop := c.loopStop()
	first, postponed := target, false
	for {
		ok := c.countDown(target, reason, postponed, gen, stop)
		if o := c.order.Swap(nil); o != nil && c.sameRun(gen) {
			switch {
			case o.now:
				target, postponed = time.Now().Add(leadTime(c.scheduleFor(c.schedSnapshot(), reason))), false
			case o.postpone > 0:
				if p := c.plan.Load(); p != nil {
					target = p.At
				}
				if now := time.Now(); target.Before(now) {
					target = now // it was waiting for an empty server
				}
				target, postponed = target.Add(o.postpone), true
				c.log.Printf("restart (%s) postponed to %s", reason, target.Format("15:04:05"))
			default:
				c.log.Printf("restart (%s) called off by the admin", reason)
				c.callOff(reason, first, target)
				return nil
			}
			continue
		}
		if !ok {
			return nil
		}
		c.restartReason.Store(reason)
		err := c.Restart()
		if err == nil {
			c.leaveOutNext(reason)
		}
		return err
	}
}

// leaveOutNext drops the plain restarts of the schedule in the next few minutes
// after one that had another cause — a mod update, a wipe, memory, the admin:
// the players would be thrown out twice in a row. Not when another profile is
// planned for then (the next one went in with this restart).
func (c *Controller) leaveOutNext(reason string) {
	if reason == "scheduled" || reason == "profile" {
		return
	}
	s := c.schedSnapshot()
	now := time.Now()
	soon := func(hhmm string, days []int) (time.Time, bool) {
		at, ok := nextOccurrence(hhmm, days, now)
		return at, ok && at.Sub(now) <= wipeNear
	}
	if _, _, ok := c.openProfile(now.Add(wipeNear)); ok {
		return
	}
	var last time.Time
	for _, hhmm := range s.scheduledRestarts {
		if at, ok := soon(hhmm, s.scheduledRestartDays[strings.TrimSpace(hhmm)]); ok && at.After(last) {
			last = at
		}
	}
	if last.IsZero() {
		return
	}
	c.calledOffMu.Lock()
	if c.calledOff == nil {
		c.calledOff = map[string]time.Time{}
	}
	if last.After(c.calledOff["schedule"]) {
		c.calledOff["schedule"] = last
	}
	c.calledOffMu.Unlock()
	c.log.Printf("the restart planned for %s is left out: the server has just restarted (%s)", last.Format("15:04"), reason)
}

// countDown waits for the moment of a restart, telling the players. False: it
// does not happen, or not then.
func (c *Controller) countDown(target time.Time, reason string, postponed bool, gen int64, stop <-chan struct{}) bool {
	s := c.scheduleFor(c.schedSnapshot(), reason)
	show := func(p RestartPlan) {
		p.At, p.Reason, p.Postponed = target, reason, postponed
		c.plan.Store(&p)
	}
	cancelled := func() bool {
		if c.order.Load() == nil {
			c.log.Printf("restart (%s) countdown cancelled — the server was stopped or restarted", reason)
		}
		return false
	}
	if postponed {
		show(RestartPlan{})
		if !c.sleepUntil(target.Add(-leadTime(s)), gen, stop) {
			return cancelled()
		}
		s = c.scheduleFor(c.schedSnapshot(), reason) // the settings may have changed since
	}

	// Smart "restart only when empty": defer while players are online. If the
	// server empties, restart immediately (nobody to warn). If the max wait is
	// hit with players still on, count down from now so the restart happens. A
	// wipe has its time: the players wait for it.
	if s.restartOnlyWhenEmpty && c.PlayerCount != nil && !c.dontWait.Load() && c.wipeWith(target) == "" {
		show(RestartPlan{WaitingEmpty: true})
		if n := c.PlayerCount(); n > 0 {
			limit := "without a time limit"
			if s.restartEmptyMaxWait > 0 {
				limit = fmt.Sprintf("%d min at most", s.restartEmptyMaxWait)
			}
			c.log.Printf("smart restart (%s): %d player(s) online — waiting until the server is empty (%s)", reason, n, limit)
		}
		empty := c.waitForEmpty(s.restartEmptyMaxWait, gen, stop)
		if !c.sameRun(gen) || c.order.Load() != nil {
			return false
		}
		if empty {
			c.log.Printf("smart restart (%s): server empty — restarting now", reason)
			return true
		}
		if c.dontWait.Load() {
			c.log.Printf("smart restart (%s): no longer waiting for an empty server — counting down", reason)
		} else {
			c.log.Printf("smart restart (%s): max wait reached with players online — counting down", reason)
		}
		s = c.scheduleFor(c.schedSnapshot(), reason) // it waited for hours maybe
		if min := time.Now().Add(leadTime(s)); target.Before(min) {
			target = min
		}
	}

	show(RestartPlan{Active: true})
	// New mod versions are fetched while the countdown runs, so the restart
	// itself only copies them.
	if s.autoUpdateOnRestart && reason != "modupdate" && time.Until(target) > 30*time.Second {
		go util.SafeGo(c.log, "mod fetch before the restart", func() { c.prefetchMods(stop) })
	}
	c.log.Printf("restart (%s) scheduled for %s — countdown started", reason, target.Format("15:04:05"))
	if mins := int(time.Until(target).Round(time.Minute).Minutes()); mins > 0 {
		why := reason
		if c.wipeWith(target) != "" {
			why = "wipe"
		}
		c.notify("restartplanned", why+"\x1f"+strconv.Itoa(mins))
	}

	warn := append([]int(nil), s.restartWarnMinutes...)
	sort.Sort(sort.Reverse(sort.IntSlice(warn)))
	for _, m := range warn {
		if m <= 0 {
			continue
		}
		at := target.Add(-time.Duration(m) * time.Minute)
		// A warning that is already well past (the countdown started late, e.g.
		// the server came up two minutes before a scheduled time) is skipped
		// rather than announced with a wrong number.
		if time.Until(at) < -45*time.Second {
			continue
		}
		if !c.sleepUntil(at, gen, stop) {
			return cancelled()
		}
		c.say(c.warnText(s, target, m))
	}

	if s.restartKickSeconds > 0 {
		at := target.Add(-time.Duration(s.restartKickSeconds) * time.Second)
		if !c.sleepUntil(at, gen, stop) {
			return cancelled()
		}
		show(RestartPlan{Active: true, Kicking: true})
		if !c.lockAndKick(target, gen, stop, s) {
			return false
		}
	}

	if !c.sleepUntil(target, gen, stop) {
		return cancelled()
	}
	c.log.Printf("restart (%s): cycling server", reason)
	return true
}

// warnText is the warning m minutes before a restart; one that wipes the world
// says so.
func (c *Controller) warnText(s scheduleConfig, target time.Time, m int) string {
	if c.wipeWith(target) == "" {
		return formatWarn(s.restartWarnMessage, m)
	}
	if strings.TrimSpace(s.wipeWarnMessage) == "" {
		return formatWarn(defaultWipeMessage, m)
	}
	return formatWarn(s.wipeWarnMessage, m)
}

// ------------------------------------------------------- the admin's orders

// PostponeRestart moves the restart that is counting down (or waits for an
// empty server) by d; its warnings are given again before the new time.
// message, when not empty, tells the players.
func (c *Controller) PostponeRestart(d time.Duration, message string) error {
	if d <= 0 {
		return errors.New("postpone by how long?")
	}
	return c.giveOrder(&countdownOrder{postpone: d}, message)
}

// CancelRestart calls the restart that is counting down off. The schedule goes
// on with its next time.
func (c *Controller) CancelRestart(message string) error {
	return c.giveOrder(&countdownOrder{}, message)
}

func (c *Controller) giveOrder(o *countdownOrder, message string) error {
	if c.plan.Load() == nil || !c.restarting.Load() || c.cycling.Load() {
		return errNoCountdown
	}
	c.order.Store(o)
	if strings.TrimSpace(message) != "" {
		c.say(message)
	}
	return nil
}

// callOff remembers a restart the admin called off: at was its time, to the one
// it was postponed to.
func (c *Controller) callOff(reason string, at, to time.Time) {
	c.calledOffMu.Lock()
	if c.calledOff == nil {
		c.calledOff = map[string]time.Time{}
	}
	switch reason {
	case "scheduled", "profile", "wipe":
		c.calledOff["schedule"] = at // whatever the schedule had for that time
	default:
		c.calledOff[reason] = time.Now()
	}
	c.calledOffMu.Unlock()
	if reason == "serverupdate" {
		// The update is called off with its restart: another one does not make
		// it unasked (the automatic mode looks for itself).
		c.forceServerUpdate.Store(false)
	}
	// The wipe of that restart is called off with it.
	if plan, ok := c.openWipe(c.schedSnapshot(), to.Add(wipeNear)); ok {
		c.wipeDone(plan.upTo)
		c.log.Printf("scheduled wipe of %s called off", plan.At.Format("2006-01-02 15:04"))
	}
}

func (c *Controller) calledOffAt(key string) time.Time {
	c.calledOffMu.Lock()
	defer c.calledOffMu.Unlock()
	return c.calledOff[key]
}

// countedFrom is the moment a restart that comes a while after the server's
// start (the interval, messages.xml) counts from: that start, or when the admin
// called the last one off.
func (c *Controller) countedFrom(reason string) time.Time {
	started := c.StartedAt()
	if off := c.calledOffAt(reason); !started.IsZero() && off.After(started) {
		return off
	}
	return started
}

// scheduleFrom is where to look for the next time of the schedule from: a time
// that was called off is over.
func (c *Controller) scheduleFrom(from time.Time) time.Time {
	if off := c.calledOffAt("schedule"); !off.Before(from) {
		return off.Add(time.Second)
	}
	return from
}

// quiet reports a restart without a time of its own that the admin called off
// a short while ago.
func (c *Controller) quiet(reason string) bool {
	off := c.calledOffAt(reason)
	return !off.IsZero() && time.Since(off) < calledOffFor
}
