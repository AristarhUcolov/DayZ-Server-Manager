// Copyright (c) 2026 Aristarh Ucolov.
//
// What the panel tells the players over RCon while the server runs: its own
// announcements (at set times, every few minutes, to a player who joins), and
// the mission's messages.xml where DayZ does not show it itself — the Linux
// server of DayZ 1.30 reads the file and stays silent (Bohemia's DZG-1382).
// The countdown of messages.xml that ends the server's run is then a restart of
// the panel (schedule.go) with the message's own text.
package server

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"dayzmanager/internal/types"
	"dayzmanager/internal/util"
)

// OnlinePlayer is a player who is in the world — not in the lobby.
type OnlinePlayer struct {
	No   int    // their number on the server, for RCon
	Key  string // who they are: the BattlEye GUID, or the name without one
	Name string
}

// announce sends one of the panel's messages to everyone, its variables filled
// in. One with a variable that has no value now — the next wipe, and none is
// planned — is not sent.
func (c *Controller) announce(msg string) {
	if text, ok := c.fillMessage(msg, ""); ok {
		c.say(text)
	}
}

func (c *Controller) fillMessage(msg, player string) (string, bool) {
	if strings.TrimSpace(msg) == "" {
		return "", false
	}
	if c.FillMessage == nil {
		return msg, true
	}
	return c.FillMessage(msg, player)
}

// scheduledAnnounceLoop fires once per minute and broadcasts any enabled
// announcement whose Time matches current HH:MM. A dedup map prevents
// firing the same announcement twice within its minute window in case the
// loop gets delayed and wakes up twice inside the same minute.
func (c *Controller) scheduledAnnounceLoop(stop <-chan struct{}) {
	fired := map[string]string{} // key → last yyyy-mm-ddTHH:MM we fired
	for {
		now := time.Now()
		next := now.Truncate(time.Minute).Add(time.Minute)
		select {
		case <-stop:
			return
		case <-time.After(time.Until(next)):
		}
		if c.Broadcast == nil || !c.IsRunning() {
			continue
		}
		hhmm := time.Now().Format("15:04")
		stamp := time.Now().Format("2006-01-02T15:04")
		for i, a := range c.schedSnapshot().announcements {
			if !a.Enabled || strings.TrimSpace(a.Time) != hhmm || !onDay(a.Days, time.Now().Weekday()) {
				continue
			}
			key := fmt.Sprintf("%d:%s", i, a.Time)
			if fired[key] == stamp {
				continue
			}
			fired[key] = stamp
			msg := a.Message
			go util.SafeGo(c.log, "announcement", func() { c.announce(msg) })
		}
	}
}

// intervalAnnounceLoop broadcasts each enabled interval announcement every
// IntervalMinutes while the server is running. The timers start over with the
// server, so "every 30 min" counts uptime, not wall-clock through a
// restart/outage.
func (c *Controller) intervalAnnounceLoop(stop <-chan struct{}) {
	lastFired := map[string]time.Time{} // which one (not its place in the list) → last broadcast
	gen := int64(-1)
	for {
		now := time.Now()
		next := now.Truncate(time.Minute).Add(time.Minute)
		select {
		case <-stop:
			return
		case <-time.After(time.Until(next)):
		}
		if c.Broadcast == nil || !c.IsRunning() {
			gen = -1
			continue
		}
		if g := c.runGen.Load(); g != gen {
			gen, lastFired = g, map[string]time.Time{}
		}
		now = time.Now()
		for _, a := range c.schedSnapshot().intervalAnnounces {
			if !a.Enabled || a.IntervalMinutes <= 0 || strings.TrimSpace(a.Message) == "" {
				continue
			}
			key := strconv.Itoa(a.IntervalMinutes) + "\x1f" + a.Message
			lf, seen := lastFired[key]
			if !seen {
				lastFired[key] = now // baseline: first fire one interval from now
				continue
			}
			if now.Sub(lf) >= time.Duration(a.IntervalMinutes)*time.Minute {
				lastFired[key] = now
				msg := a.Message
				go util.SafeGo(c.log, "interval announcement", func() { c.announce(msg) })
			}
		}
	}
}

// ---------------------------------------------------------- when players join

// joinMessage is a message for a player who has joined.
type joinMessage struct {
	id    string // tells it from the others
	delay time.Duration
	text  string
}

// joinLate: a message that could not be sent for this long after its time — no
// RCon, or it was written meanwhile — is not sent any more.
const joinLate = 3 * time.Minute

// gone: a player missing from the list for this long has left; a connection
// lost for a moment is no new visit.
const joinGone = 90 * time.Second

// visit is one player's stay on the server.
type visit struct {
	since, last time.Time
	old         bool // was there before the panel began to look
	told        map[string]bool
}

// greeter keeps track of who has joined and what they were told.
type greeter struct {
	gen int64 // the run of the server it looks at
	// late: the server had been running for a while when it began to look, so
	// whoever is on the first list joined at some time before.
	late   bool
	visits map[string]*visit // nil: no list seen yet
}

type greeting struct {
	player OnlinePlayer
	msg    joinMessage
}

// step takes the list of players and returns what is due now.
func (g *greeter) step(now time.Time, online []OnlinePlayer, list []joinMessage) []greeting {
	old := g.late && g.visits == nil
	if g.visits == nil {
		g.visits = map[string]*visit{}
	}
	var due []greeting
	for _, p := range online {
		v := g.visits[p.Key]
		if v == nil {
			v = &visit{since: now, old: old, told: map[string]bool{}}
			g.visits[p.Key] = v
		}
		v.last = now
		if v.old {
			continue
		}
		for _, m := range list {
			late := now.Sub(v.since) - m.delay
			if late < 0 || v.told[m.id] {
				continue
			}
			if late > joinLate {
				v.told[m.id] = true
				continue
			}
			due = append(due, greeting{p, m})
		}
	}
	for k, v := range g.visits {
		if now.Sub(v.last) > joinGone {
			delete(g.visits, k)
		}
	}
	return due
}

func (g *greeter) told(d greeting) {
	if v := g.visits[d.player.Key]; v != nil {
		v.told[d.msg.id] = true
	}
}

// joinMessages are the messages a player gets after joining: the panel's own,
// and those of messages.xml when the panel shows them.
func (c *Controller) joinMessages() []joinMessage {
	var out []joinMessage
	add := func(delayMin int, text string) {
		if strings.TrimSpace(text) != "" {
			out = append(out, joinMessage{id: strconv.Itoa(delayMin) + "\x1f" + text, delay: time.Duration(delayMin) * time.Minute, text: text})
		}
	}
	for _, a := range c.schedSnapshot().joinAnnounces {
		if a.Enabled {
			add(a.DelayMinutes, a.Message)
		}
	}
	for _, m := range c.missionMessages() {
		if m.OnConnect && m.Deadline == 0 {
			add(m.Delay, m.Text)
		}
	}
	return out
}

// joinMessagesLoop sends them: to the player alone, the given minutes after
// they appeared in the world.
func (c *Controller) joinMessagesLoop(stop <-chan struct{}) {
	var g greeter
	for {
		select {
		case <-stop:
			return
		case <-time.After(2 * c.tick()):
		}
		if !c.IsRunning() || c.PlayersInGame == nil || c.Tell == nil {
			g = greeter{}
			continue
		}
		list := c.joinMessages()
		if len(list) == 0 {
			g = greeter{} // the day one is written, who is on already has joined long ago
			continue
		}
		if gen := c.runGen.Load(); gen != g.gen {
			g = greeter{gen: gen, late: c.Uptime() > 5*time.Minute}
		}
		online, err := c.PlayersInGame()
		if err != nil {
			continue // no RCon now: nobody has left because of that
		}
		for _, d := range g.step(time.Now(), online, list) {
			text, ok := c.fillMessage(d.msg.text, d.player.Name)
			if ok {
				if err := c.Tell(d.player.No, text); err != nil {
					c.log.Printf("message to %s after joining: %v", d.player.Name, err)
					continue // tried again until it is too late
				}
			}
			g.told(d)
		}
	}
}

// ---------------------------------------------------------------- messages.xml

// missionSteps are the minutes before the end of a countdown at which it is
// told; the last ones, from missionLead on, belong to the restart itself.
var missionSteps = []int{60, 45, 30, 20, 15, 10, 5, 3, 2, 1}

const missionLead = 10

// missionMessages are the messages of the mission's messages.xml when the
// panel has to show them; none when DayZ does.
func (c *Controller) missionMessages() []types.ServerMessage {
	if c.MissionMessages == nil {
		return nil
	}
	return c.MissionMessages()
}

// missionCountdown is the countdown of messages.xml that ends this run of the
// server, when that is the panel's to do: DayZ does not, and the panel has no
// restarts of its own — two schedules for one server would only fight.
func (c *Controller) missionCountdown(s scheduleConfig) (types.ServerMessage, bool) {
	if (s.autoRestartEnabled && s.autoRestartSeconds > 0) || len(s.scheduledRestarts) > 0 {
		return types.ServerMessage{}, false
	}
	return types.EndingCountdown(c.missionMessages())
}

// missionDue are the messages for everyone at this minute of the server's run,
// as DayZ times them: the first one after its delay, then every so many
// minutes. (One that is shown on joining as well: every so many minutes too.)
// A countdown that ends nothing counts down to its deadline.
func missionDue(list []types.ServerMessage, minute int) []string {
	var out []string
	for _, m := range list {
		switch {
		case m.Deadline > 0:
			if left := m.Deadline - minute; !m.Shutdown && left > 0 {
				for _, s := range missionSteps {
					if s == left {
						out = append(out, types.CountdownText(m.Text, left))
					}
				}
			}
		case m.Repeat > 0:
			first := m.Delay
			if m.OnConnect {
				first = 0
			}
			if minute > 0 && minute >= first && (minute-first)%m.Repeat == 0 {
				out = append(out, m.Text)
			}
		case !m.OnConnect:
			if minute == m.Delay || (m.Delay == 0 && minute == 1) {
				out = append(out, m.Text)
			}
		}
	}
	return out
}

// missionMessagesLoop shows the messages of messages.xml that go to everyone,
// and announces its restart countdown early on.
func (c *Controller) missionMessagesLoop(stop <-chan struct{}) {
	gen := int64(-1)
	done := 0                      // the minutes of this run that are dealt with
	told := map[string]time.Time{} // steps of the countdown, by its end
	for {
		select {
		case <-stop:
			return
		case <-time.After(c.tick()):
		}
		if c.Broadcast == nil || c.MissionMessages == nil || !c.IsRunning() {
			gen = -1
			continue
		}
		up := int(c.Uptime() / time.Minute)
		if g := c.runGen.Load(); g != gen {
			gen, done = g, up
			continue
		}
		c.tellCountdown(told)
		if up <= done {
			continue
		}
		from := done
		done = up
		if up-from > 3 {
			from = up - 1 // the computer slept: what was due meanwhile is over
		}
		for m := from + 1; m <= up; m++ {
			for _, text := range missionDue(c.missionMessages(), m) {
				c.announce(text)
			}
		}
	}
}

// tellCountdown gives the reminders of the restart countdown of messages.xml
// that come before the restart's own warnings.
func (c *Controller) tellCountdown(told map[string]time.Time) {
	now := time.Now()
	for k, at := range told {
		if now.Sub(at) > 2*time.Hour {
			delete(told, k)
		}
	}
	m, ok := c.missionCountdown(c.schedSnapshot())
	if !ok {
		return
	}
	plan := c.NextRestart()
	if plan == nil || plan.Reason != "messages" || plan.Active {
		return
	}
	started := c.StartedAt()
	for _, step := range missionSteps {
		at := plan.At.Add(-time.Duration(step) * time.Minute)
		if step <= missionLead || now.Before(at) || now.Sub(at) > 45*time.Second || at.Sub(started) < time.Minute {
			continue
		}
		key := strconv.Itoa(step) + "@" + plan.At.Truncate(time.Minute).Format(time.RFC3339)
		if _, seen := told[key]; seen {
			continue
		}
		told[key] = now
		c.announce(types.CountdownText(m.Text, step))
	}
}
