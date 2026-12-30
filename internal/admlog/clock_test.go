// Copyright (c) 2026 Aristarh Ucolov.
package admlog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// moments shows a clock the lines of a log and gives the full time of each.
func moments(c Clock, log string) string {
	var out []string
	for _, line := range strings.Split(strings.TrimSpace(log), "\n") {
		if at, ok := c.At(line); ok {
			out = append(out, at.Format("01-02 15:04:05"))
		}
	}
	return strings.Join(out, ", ")
}

// Lines carry the time of day only: the day is counted from the top of the run.
func TestClock(t *testing.T) {
	for _, c := range []struct{ name, log, want string }{
		{"one day", `
AdminLog started on 2026-07-20 at 18:00:00
18:05:00 | Player "Ann" (id=A=) is connected
21:38:00 | Player "Ann" (id=A=) has been disconnected`,
			"07-20 18:05:00, 07-20 21:38:00"},
		{"the turn of the year, on a line that is no event", `
AdminLog started on 2026-12-31 at 22:00:00
23:59:58 | Player "Ann" (id=A=) is connected
00:04:58 | ##### PlayerList log: 1 players
23:00:00 | Player "Ann" (id=A=) has been disconnected`,
			"12-31 23:59:58, 01-01 00:04:58, 01-01 23:00:00"},
		{"started in the evening, the first player after midnight", `
AdminLog started on 2026-07-20 at 23:00:12
00:10:00 | Player "Ann" (id=A=) is connected`,
			"07-21 00:10:00"},
		{"a second run in the same file", `
AdminLog started on 2026-07-20 at 06:00:00
11:59:00 | Player "Ann" (id=A=) is connected

AdminLog started on 2026-07-20 at 12:00:20
12:01:00 | Player "Ann" (id=A=) is connected
AdminLog started on 2026-07-21 at 00:00:20
00:01:00 | Player "Ann" (id=A=) is connected`,
			"07-20 11:59:00, 07-20 12:01:00, 07-21 00:01:00"},
		{"the computer corrected its clock", `
AdminLog started on 2026-07-20 at 18:00:00
18:05:00 | Player "Ann" (id=A=) is connected
18:04:31 | Player "Bob" (id=B=) is connected`,
			"07-20 18:05:00, 07-20 18:04:31"},
		{"a player writes the top line in the chat", `
AdminLog started on 2026-07-20 at 18:00:00
18:05:00 | Chat("Ann"(id=A=)): AdminLog started on 2001-01-01 at 00:00:00
18:06:00 | Player "Ann" (id=A=) has been disconnected`,
			"07-20 18:05:00, 07-20 18:06:00"},
		{"no time at the top", `
AdminLog started on 2026-07-20
18:05:00 | Player "Ann" (id=A=) is connected`,
			"07-20 18:05:00"},
		{"no top line", `18:05:00 | Player "Ann" (id=A=) is connected`, ""},
	} {
		if got := moments(Clock{}, c.log); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
	on := ClockOn(time.Date(2026, 7, 20, 15, 0, 0, 0, time.Local))
	if got := moments(on, "18:05:00 | a\n00:01:00 | b"); got != "07-20 18:05:00, 07-21 00:01:00" {
		t.Errorf("from a given day: %s", got)
	}
}

// On the two days of the year the clock is changed, a line keeps its own time,
// and the hour that comes twice is no midnight.
func TestClockChange(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip(err)
	}
	defer func(l *time.Location) { time.Local = l }(time.Local)
	time.Local = berlin
	if got := moments(Clock{}, `
AdminLog started on 2026-10-25 at 00:00:10
02:59:50 | a
02:00:10 | b
10:00:00 | c
00:00:30 | d`); got != "10-25 02:59:50, 10-25 02:00:10, 10-25 10:00:00, 10-26 00:00:30" {
		t.Errorf("summer time ends: %s", got)
	}
	var c Clock
	c.At("AdminLog started on 2026-03-29 at 00:00:10")
	if at, _ := c.At("10:00:00 | a"); at.UTC().Hour() != 8 {
		t.Errorf("summer time begins: %s", at)
	}
}

// What is known about the time a piece was written finds the days nobody was
// on the server, and never moves a line that is only a little late.
func TestClockBetween(t *testing.T) {
	look := time.Date(2026, 7, 24, 9, 0, 0, 0, time.Local)
	start := func() Clock {
		var c Clock
		c.At("AdminLog started on 2026-07-20 at 18:00:00")
		c.At("20:00:00 | a")
		return c
	}
	for _, x := range []struct {
		name     string
		from, to time.Time
		line     string
		want     string
	}{
		{"not known", time.Time{}, time.Time{}, "21:00:00 | b", "07-20 21:00:00"},
		{"days of silence", look, look.Add(time.Minute), "09:00:40 | b", "07-24 09:00:40"},
		{"written late", look, look.Add(time.Minute), "08:56:00 | b", "07-24 08:56:00"},
		{"not later than now", time.Time{}, time.Date(2026, 7, 20, 20, 1, 0, 0, time.Local), "19:30:00 | b", "07-20 19:30:00"},
		{"the date was put right", look, look.AddDate(0, 0, -4), "09:00:40 | b", "07-20 09:00:40"},
	} {
		c := start()
		c.Between(x.from, x.to)
		if got := moments(c, x.line); got != x.want {
			t.Errorf("%s: got %s, want %s", x.name, got, x.want)
		}
	}
}

// A log read from the middle: the part before says which day it is.
func TestClockAt(t *testing.T) {
	head := "\n*****\nAdminLog started on 2026-07-20 at 18:00:00\n\n" +
		"23:59:00 | Player \"Ann\" (id=A=) is connected\n" +
		"00:30:00 | " + strings.Repeat("x", 300) + "\n"
	path := filepath.Join(t.TempDir(), "a.ADM")
	if err := os.WriteFile(path, []byte(head+"00:31:00 | b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := moments(ClockAt(path, int64(len(head))), "00:31:00 | b"); got != "07-21 00:31:00" {
		t.Errorf("got %s", got)
	}
	if c := ClockAt(path, 0); c.Known() {
		t.Error("a clock at the start of a file knows a date")
	}
}
