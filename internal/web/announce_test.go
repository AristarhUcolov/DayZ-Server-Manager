// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"testing"
	"time"
)

// How long until a restart or a wipe, as the players read it: from two days on
// the days of the calendar count, over the turn of the year too.
func TestSayIn(t *testing.T) {
	now := time.Date(2026, 12, 30, 1, 30, 0, 0, time.Local) // a Wednesday
	for _, c := range []struct {
		at   time.Time
		want string
	}{
		{now.Add(10 * time.Second), "1 min"},
		{now.Add(45 * time.Minute), "45 min"},
		{now.Add(5 * time.Hour), "5 h"},
		{now.Add(5*time.Hour + 10*time.Minute), "5 h 10 min"},
		{now.Add(47 * time.Hour), "47 h"},
		{time.Date(2027, 1, 1, 18, 0, 0, 0, time.Local), "2 days"},
		{time.Date(2027, 1, 2, 1, 0, 0, 0, time.Local), "3 days"},
	} {
		if got := sayIn("en", c.at, now); got != c.want {
			t.Errorf("until %s: %q, want %q", c.at.Format("2 Jan 15:04"), got, c.want)
		}
	}
}
