// Copyright (c) 2026 Aristarh Ucolov.
package players

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// logged writes an admin log and reads it into a fresh store.
func logged(t *testing.T, lines ...string) (*Store, []LiveEvent) {
	t.Helper()
	dir, prof := t.TempDir(), t.TempDir()
	now := time.Now()
	text := "AdminLog started on " + now.Format("2006-01-02") + " at 00:00:01\n\n"
	for _, l := range lines {
		text += l + "\n"
	}
	path := filepath.Join(prof, "DayZServer_x64_test.ADM")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	s := Open(dir, nil)
	var live []LiveEvent
	s.OnLive = func(ev LiveEvent) { live = append(live, ev) }
	s.Ingest(prof)
	return s, live
}

// clock is a time of the log n seconds before now, so the line counts as live.
func clock(n int) string { return time.Now().Add(-time.Duration(n) * time.Second).Format("15:04:05") }

const (
	ann     = `Player "Ann" (id=A= pos=<100.0, 200.0, 30.0>)`
	annDead = `Player "Ann" (DEAD) (id=A= pos=<100.0, 200.0, 30.0>)`
	bob     = `Player "Bob" (id=B= pos=<110.0, 210.0, 31.0>)`
)

// One death makes up to three lines, and a dead player's later lines are none.
func TestADeathCountsOnce(t *testing.T) {
	s, _ := logged(t,
		"10:00:00 | "+`Player "Ann" (id=A=) is connecting`,
		"10:00:02 | "+ann+" is connected",
		"10:10:00 | "+annDead+" bled out",
		"10:10:00 | "+annDead+" died. Stats> Water: 565 Energy: 566 Bleed sources: 2",
		"10:10:20 | "+annDead+" is choosing to respawn",
		"10:15:00 | "+annDead, // the 5-minute list while the respawn screen is open
		"10:20:00 | "+ann+" committed suicide",
		"10:20:01 | "+annDead+" died. Stats> Water: 565 Energy: 566 Bleed sources: 0",
		"10:30:00 | "+annDead+" killed by "+bob+" with Mosin 91/30 from 311.8 meters ",
		"10:40:00 | "+ann+" is disconnecting while being unconscious",
		"10:40:00 | "+ann+" has been disconnected",
	)
	list, kills := s.Snapshot(0)
	var a, b Player
	for _, p := range list {
		switch p.Name {
		case "Ann":
			a = p
		case "Bob":
			b = p
		}
	}
	if a.Sessions != 1 || a.PlayMin != 39 || a.Deaths != 3 || a.CombatLogs != 1 || b.Kills != 1 {
		t.Fatalf("Ann %+v, Bob %+v", a, b)
	}
	got := ""
	for i := len(kills) - 1; i >= 0; i-- {
		got += fmt.Sprintf("%s/%s/%s ", kills[i].Kind, kills[i].Source, kills[i].Weapon)
	}
	if want := "env/BledOut/ suicide// pvp//Mosin 91/30 "; got != want {
		t.Fatalf("kill feed %q, want %q", got, want)
	}
	if pos := s.LivePositions(); len(pos) != 0 {
		t.Fatalf("a dot for someone who died and left: %+v", pos)
	}
}

// "#toadmin" messages and blocked exploits are kept for the admins; a cheat
// that keeps trying makes one entry.
func TestReports(t *testing.T) {
	var lines []string
	lines = append(lines, clock(100)+" | "+ann+" is connected", clock(100)+" | "+bob+" is connected",
		clock(90)+" | PLAYER REPORT: <2026-12-27_18-5-3> <Ann>: Bob is stuck in a wall")
	const tamper = " | [CodeLock] Blocked exploit attempt: Bob (id B=) - (pos <100.0, 30.0, 200.0>) | code submitted while brute-force protection is active"
	for i := 60; i > 40; i-- {
		lines = append(lines, clock(i)+tamper)
	}
	s, live := logged(t, lines...)
	reps := s.Reports()
	if len(reps) != 2 || s.OpenReports() != 2 {
		t.Fatalf("reports: %+v", reps)
	}
	x, r := reps[0], reps[1]
	if x.Kind != "exploit" || x.Player != "Bob" || x.Key != "B=" || x.Count != 20 || x.LastAt == "" || len(x.Pos) != 2 || x.Pos[1] != 200 {
		t.Fatalf("exploit: %+v", x)
	}
	if r.Kind != "report" || r.Key != "A=" || r.Text != "Bob is stuck in a wall" || r.Count != 0 {
		t.Fatalf("report: %+v", r)
	}
	news := map[string]int{}
	for _, ev := range live {
		news[ev.Event.Type]++
	}
	if news["report"] != 1 || news["exploit"] != 1 {
		t.Fatalf("told: %v", news)
	}
	if s.MarkReport(r.ID, true) != 1 || s.OpenReports() != 1 || s.MarkReport("", true) != 1 || s.OpenReports() != 0 {
		t.Fatal("marking as done")
	}
	if s.MarkReport(r.ID, false) != 1 || Open(filepath.Dir(s.path), nil).OpenReports() != 1 {
		t.Fatal("the mark is not saved")
	}
	// The status poll asks for the number while a long log is being read.
	s.mu.Lock()
	defer s.mu.Unlock()
	n := make(chan int)
	go func() { n <- s.OpenReports() }()
	select {
	case got := <-n:
		if got != 1 {
			t.Fatalf("%d open", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the number of open reports waits for the store")
	}
}
