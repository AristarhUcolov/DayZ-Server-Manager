// Copyright (c) 2026 Aristarh Ucolov.
package server

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"dayzmanager/internal/config"
	"dayzmanager/internal/types"
)

func names(list []greeting) string {
	var out []string
	for _, g := range list {
		out = append(out, g.player.Name+":"+g.msg.text)
	}
	return strings.Join(out, " ")
}

// A player gets each message once, its minutes after they appeared; who was on
// before the panel looked gets none, a short disconnection is no new visit.
func TestGreeter(t *testing.T) {
	t0 := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	list := []joinMessage{{"a", 0, "hello"}, {"b", 2 * time.Minute, "rules"}}
	ann, bob := OnlinePlayer{No: 1, Key: "ann", Name: "Ann"}, OnlinePlayer{No: 2, Key: "bob", Name: "Bob"}
	g := greeter{late: true}
	at := func(d time.Duration, online ...OnlinePlayer) string {
		due := g.step(t0.Add(d), online, list)
		for _, x := range due {
			g.told(x)
		}
		return names(due)
	}
	for _, c := range []struct {
		d      time.Duration
		online []OnlinePlayer
		want   string
	}{
		{0, []OnlinePlayer{ann}, ""},                                            // on before the panel looked
		{10 * time.Second, []OnlinePlayer{ann, bob}, "Bob:hello"},               // joined just now
		{20 * time.Second, []OnlinePlayer{ann, bob}, ""},                        // told once
		{60 * time.Second, []OnlinePlayer{ann}, ""},                             // Bob's line dropped…
		{100 * time.Second, []OnlinePlayer{ann, bob}, ""},                       // …and is back: the same visit
		{2*time.Minute + 10*time.Second, []OnlinePlayer{ann, bob}, "Bob:rules"}, // two minutes after joining
		{5 * time.Minute, []OnlinePlayer{bob}, ""},                              // Ann has left
		{8 * time.Minute, []OnlinePlayer{ann, bob}, "Ann:hello"},                // a new visit
		{8*time.Minute + 5*time.Second, []OnlinePlayer{ann, bob, {No: 3, Key: "c", Name: "C"}}, "C:hello"},
	} {
		if got := at(c.d, c.online...); got != c.want {
			t.Fatalf("at %v: %q, want %q", c.d, got, c.want)
		}
	}
	// The server came up just now: everybody has joined.
	g = greeter{}
	if got := names(g.step(t0, []OnlinePlayer{ann}, list)); got != "Ann:hello" {
		t.Fatalf("after a start: %q", got)
	}
	// Not sent (no RCon): tried again, but not for ever.
	if got := names(g.step(t0.Add(time.Minute), []OnlinePlayer{ann}, list)); got != "Ann:hello" {
		t.Fatalf("not tried again: %q", got)
	}
	if got := names(g.step(t0.Add(10*time.Minute), []OnlinePlayer{ann}, list)); got != "" {
		t.Fatalf("too late: %q", got)
	}
}

func TestMissionDue(t *testing.T) {
	list := []types.ServerMessage{
		{Repeat: 15, Text: "every 15"},
		{Delay: 10, Repeat: 50, Text: "from 10, every 50"},
		{Delay: 10, Repeat: 50, OnConnect: true, Text: "joining and every 50"},
		{Delay: 5, Text: "once"},
		{Text: "at the start"},
		{Delay: 2, OnConnect: true, Text: "joining"},
		{Deadline: 40, Text: "event in #tmin"},
		{Deadline: 240, Shutdown: true, Text: "restart in #tmin"},
	}
	want := map[int][]string{
		1:   {"at the start"},
		5:   {"once"},
		10:  {"from 10, every 50", "event in 30"},
		15:  {"every 15"},
		20:  {"event in 20"},
		39:  {"event in 1"},
		40:  nil,
		50:  {"joining and every 50"},
		60:  {"every 15", "from 10, every 50"},
		230: nil, // the restart's own warnings
	}
	for minute, w := range want {
		if got := missionDue(list, minute); !reflect.DeepEqual(got, w) {
			t.Errorf("minute %d: %q, want %q", minute, got, w)
		}
	}
}

// The countdown of messages.xml is a restart of the panel where DayZ does not
// show the file: with the message's text, the reminders an hour ahead, and
// without waiting for an empty server. The panel's own restarts come first.
func TestMissionCountdownIsARestart(t *testing.T) {
	rec := &sayRecorder{}
	c := quietController(t, &config.Manager{RestartWarnMinutes: []int{5, 3, 1}, RestartWarnMessage: "panel {m}", RestartOnlyWhenEmpty: true})
	c.Broadcast = rec
	c.PlayerCount = func() int { return 5 }
	list := []types.ServerMessage{{Deadline: 300, Shutdown: true, Text: "Restart in #tmin min"}, {Deadline: 400, Shutdown: true, Text: "later"}}
	c.MissionMessages = func() []types.ServerMessage { return list }
	p := fakeServer(t, c)
	start := func(ago time.Duration) {
		c.mu.Lock()
		p.startedAt = time.Now().Add(-ago)
		c.mu.Unlock()
	}

	start(10 * time.Minute)
	n := c.NextRestart()
	if n == nil || n.Reason != "messages" || time.Until(n.At).Round(time.Minute) != 290*time.Minute {
		t.Fatalf("next restart %+v", n)
	}
	told := map[string]time.Time{}
	c.tellCountdown(told)
	if len(rec.all()) != 0 {
		t.Fatalf("told too early: %q", rec.all())
	}
	start(240*time.Minute + 5*time.Second) // an hour left
	c.tellCountdown(told)
	c.tellCountdown(told)
	if got := rec.all(); !reflect.DeepEqual(got, []string{"Restart in 60 min"}) {
		t.Fatalf("the hour's reminder: %q", got)
	}

	// Its own schedule: ten minutes ahead with the message's text.
	s := c.scheduleFor(c.schedSnapshot(), "messages")
	if leadTime(s) != 10*time.Minute || s.restartOnlyWhenEmpty || formatWarn(s.restartWarnMessage, 5) != "Restart in 5 min" {
		t.Fatalf("schedule of the countdown: %+v", s)
	}
	if s := c.scheduleFor(c.schedSnapshot(), "interval"); leadTime(s) != 5*time.Minute || !s.restartOnlyWhenEmpty {
		t.Fatal("other restarts changed too")
	}

	// It counts down like any other restart, and can be called off.
	start(290*time.Minute + 2*time.Second)
	c.tickOverride = 10 * time.Millisecond
	c.StartAutoRestartLoop()
	defer c.StopAutoRestartLoop()
	waitFor(t, "the countdown", func() bool { p := c.NextRestart(); return p != nil && p.Active && p.Reason == "messages" })
	if err := c.CancelRestart(""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the next one", func() bool {
		p := c.NextRestart()
		return p != nil && !p.Active && time.Until(p.At) > 299*time.Minute
	})

	// The panel has restarts of its own: they are the ones.
	c.SetScheduleConfig(&config.Manager{AutoRestartEnabled: true, AutoRestartSeconds: 24 * 3600})
	if p := c.NextRestart(); p == nil || p.Reason != "interval" {
		t.Fatalf("with an interval: %+v", p)
	}
}

// Where DayZ runs the countdown, the panel knows when it ends.
func TestGameCountdownIsTheNextRestart(t *testing.T) {
	c := quietController(t, &config.Manager{})
	p := fakeServer(t, c)
	c.mu.Lock()
	p.countdown = 240
	c.mu.Unlock()
	n := c.NextRestart()
	if n == nil || n.Reason != "messages" || time.Until(n.At).Round(time.Minute) != 240*time.Minute {
		t.Fatalf("next restart %+v", n)
	}
}

// A message goes to who has joined, with their name in it; without RCon it is
// tried again.
func TestJoinMessagesLoop(t *testing.T) {
	c := quietController(t, &config.Manager{JoinAnnouncements: []config.JoinAnnouncement{
		{Enabled: true, Message: "Welcome, {player}!"}, {Enabled: false, Message: "off"}, {Enabled: true, Message: "Wipe {wipe}"},
	}})
	var mu sync.Mutex
	var sent []string
	fails := 2
	c.PlayersInGame = func() ([]OnlinePlayer, error) { return []OnlinePlayer{{No: 7, Key: "ann", Name: "Ann"}}, nil }
	c.Tell = func(no int, msg string) error {
		mu.Lock()
		defer mu.Unlock()
		if fails > 0 {
			fails--
			return errors.New("no RCon")
		}
		sent = append(sent, fmt.Sprintf("%d %s", no, msg))
		return nil
	}
	c.FillMessage = func(msg, player string) (string, bool) {
		return strings.ReplaceAll(msg, "{player}", player), !strings.Contains(msg, "{wipe}")
	}
	fakeServer(t, c)
	c.tickOverride = 5 * time.Millisecond
	c.StartAutoRestartLoop()
	defer c.StopAutoRestartLoop()
	get := func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), sent...) }
	waitFor(t, "the message", func() bool { return len(get()) > 0 })
	time.Sleep(100 * time.Millisecond)
	if got := get(); !reflect.DeepEqual(got, []string{"7 Welcome, Ann!"}) {
		t.Fatalf("sent %q", got)
	}
}
