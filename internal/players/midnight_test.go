// Copyright (c) 2026 Aristarh Ucolov.
package players

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// tailed is an admin log that grows piece by piece, as the game writes it.
type tailed struct {
	t         *testing.T
	s         *Store
	f         *os.File
	dir, prof string
	live      []LiveEvent
}

// newTailed is a log that began at a time and had some lines when the manager
// was started.
func newTailed(t *testing.T, start time.Time, lines string) *tailed {
	t.Helper()
	w := &tailed{t: t, dir: t.TempDir(), prof: t.TempDir()}
	f, err := os.Create(filepath.Join(w.prof, "DayZServer_x64.ADM"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() }) // open all the time, like the game's
	w.f = f
	w.restart()
	w.write(start.Format("AdminLog started on 2006-01-02 at 15:04:05") + "\n\n" + lines)
	return w
}

// restart is a start of the manager.
func (w *tailed) restart() {
	w.s = Open(w.dir, nil)
	w.s.OnLive = func(ev LiveEvent) { w.live = append(w.live, ev) }
}

func (w *tailed) write(text string) {
	w.t.Helper()
	if _, err := w.f.WriteString(text); err != nil {
		w.t.Fatal(err)
	}
	w.s.mu.Lock()
	w.s.lastIn = time.Time{}
	w.s.mu.Unlock()
	w.s.Ingest(w.prof)
}

func at(t time.Time) string { return t.Format("15:04:05") + " | " }

func (w *tailed) ann() Player {
	w.t.Helper()
	list, _ := w.s.Snapshot(0)
	for _, p := range list {
		if p.Name == "Ann" {
			return p
		}
	}
	w.t.Fatal("Ann is not there")
	return Player{}
}

// A log that began yesterday: what happens now is news, with today's date. It
// was stamped with the day of the log's start, so from midnight to the next
// restart no message went out and the live map was empty.
func TestNewsOfALogFromYesterday(t *testing.T) {
	now := time.Now()
	w := newTailed(t, now.Add(-26*time.Hour), at(now.Add(-25*time.Hour))+ann+" is connected\n")
	if len(w.live) != 0 {
		t.Fatalf("an event of yesterday is news: %+v", w.live)
	}
	if got, want := w.ann().LastSeen, now.Add(-25*time.Hour).Format(time.RFC3339); got != want {
		t.Errorf("last seen %s, want %s", got, want)
	}

	w.write(at(now) + annDead + " killed by " + bob + " with M4-A1 from 80 meters \n")
	if len(w.live) != 1 || w.live[0].Event.Type != "kill" {
		t.Fatalf("news: %+v", w.live)
	}
	if d := w.live[0].At.Sub(now).Abs(); d > time.Minute {
		t.Errorf("the kill is %s off", d)
	}
	w.write(at(now) + ann + " is connected\n")
	if pos := w.s.LivePositions(); len(pos) != 1 || pos[0].AgeSec > 60 {
		t.Errorf("live map: %+v", pos)
	}
}

// A year of restarts leaves thousands of logs. The one the game keeps open is
// followed among them, and the others are read as well.
func TestLogAmongManyOthers(t *testing.T) {
	now := time.Now()
	w := newTailed(t, now.Add(-time.Hour), at(now.Add(-time.Hour))+ann+" is connected\n")
	const others = 3 * newestLogs
	old := func(i int) string { return now.AddDate(0, 0, -i-1).Format("DayZServer_x64_2006-01-02_15-04-05.ADM") }
	for i := 0; i < others; i++ {
		day := now.AddDate(0, 0, -i-1)
		text := day.Format("AdminLog started on 2006-01-02 at 15:04:05") + "\n\n" + at(day) +
			fmt.Sprintf("Player \"Old %d\" (id=%043d= pos=<1, 2, 3>) is connected\n", i, i)
		p := filepath.Join(w.prof, old(i))
		if err := errors.Join(os.WriteFile(p, []byte(text), 0o644), os.Chtimes(p, day, day)); err != nil {
			t.Fatal(err)
		}
	}
	w.write(at(now) + bob + " is connected\n")
	if list, _ := w.s.Snapshot(0); len(list) != others+2 {
		t.Errorf("%d players, want %d", len(list), others+2)
	}
	w.live = nil
	for i := 1; i <= 3; i++ { // it grows, and nothing else changes in the folder
		w.write(at(now) + annDead + " killed by " + bob + " with M4-A1 from 80 meters \n" + at(now) + ann + " is connected\n")
		if len(w.live) != 2*i {
			t.Fatalf("news after %d kills: %+v", i, w.live)
		}
	}
	if len(w.s.d.Offsets) != others+1 {
		t.Errorf("%d logs are known", len(w.s.d.Offsets))
	}
}

// The manager started again after midnight goes on with the right day.
func TestReadOnAfterARestart(t *testing.T) {
	day := time.Now().AddDate(0, 0, -3)
	next := day.AddDate(0, 0, 1).Format("2006-01-02")
	w := newTailed(t, time.Date(day.Year(), day.Month(), day.Day(), 20, 0, 0, 0, time.Local),
		"23:50:00 | "+ann+" is connected\n00:10:00 | "+ann+" performed EmoteSitA\n")
	if got := w.ann().LastSeen[:10]; got != next {
		t.Fatalf("last seen %s, want %s", got, next)
	}
	w.restart()
	w.write("00:40:00 | " + ann + " has been disconnected\n")
	if got := w.ann().LastSeen[:16]; got != next+"T00:40" {
		t.Errorf("after a start of the manager: last seen %s, want %sT00:40", got, next)
	}
}

// A session read in two pieces, over midnight when the test runs before 1:20.
func TestSessionInTwoPieces(t *testing.T) {
	now := time.Now()
	w := newTailed(t, now.Add(-90*time.Minute), at(now.Add(-80*time.Minute))+ann+" is connected\n")
	w.write(at(now) + ann + " has been disconnected\n")
	if got := w.ann().PlayMin; got < 79 || got > 81 {
		t.Errorf("played %d minutes, want 80", got)
	}
}
