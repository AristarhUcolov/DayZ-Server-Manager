// Copyright (c) 2026 Aristarh Ucolov.
package admlog

import (
	"bufio"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"dayzmanager/internal/util"
)

// Clock gives the lines of an admin log their full moment. A line carries the
// time of day only; the date stands at the top of each run, so the midnights
// have to be counted on the way. Show it every line, in order, also the ones
// that are no events. The zero Clock knows no date until it meets a top line.
type Clock struct {
	day     time.Time     // the date of the last line, as midnight UTC
	last    time.Duration // its time of day
	started bool          // last is the start of the run: no line came yet
	// The lines to come were written between these two, as far as it is known.
	from, to time.Time
}

const (
	oneDay = 24 * time.Hour
	// clockSlack is how far a line may be behind the one before it without a
	// midnight in between: the computer corrected its clock.
	clockSlack = 2 * time.Minute
)

// ClockOn is a clock for lines without a top line: the first one is of the
// given day.
func ClockOn(t time.Time) Clock {
	return Clock{day: time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)}
}

// ClockAt is the clock of a log at an offset: it reads the times before it.
func ClockAt(path string, off int64) Clock {
	var c Clock
	if off <= 0 {
		return c
	}
	f, err := util.Open(path)
	if err != nil {
		return c
	}
	defer f.Close()
	sc := bufio.NewScanner(io.LimitReader(f, off))
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		b := sc.Bytes()
		if len(b) > 64 {
			b = b[:64] // the time, or the date, stands at the start
		}
		c.At(string(b))
	}
	return c
}

// Known reports whether the clock has a date to go by.
func (c *Clock) Known() bool { return !c.day.IsZero() }

// Between says when the lines to come were written; a zero time is one that is
// not known. It finds the days the lines themselves do not show: with nobody on
// the server nothing is written, sometimes for longer than a day.
func (c *Clock) Between(from, to time.Time) {
	if !to.IsZero() && from.After(to) {
		from = time.Time{} // the computer's date was put right in between
	}
	c.from, c.to = from, to
}

// At is the moment of the next line. A line without a time, or one before any
// date is known, has none.
func (c *Clock) At(line string) (time.Time, bool) {
	tod, ok := lineTime(line)
	if !ok {
		if day, tod, ok := runStart(line); ok {
			c.day, c.last, c.started = day, tod, true
		}
		return time.Time{}, false
	}
	if !c.Known() {
		return time.Time{}, false
	}
	if back := c.last - tod; back > 0 && c.midnight(back) {
		c.day = c.day.AddDate(0, 0, 1)
	}
	at := c.on(tod)
	if n := c.missing(at); n != 0 {
		c.day = c.day.AddDate(0, 0, n)
		at = c.on(tod)
	}
	c.last, c.started = tod, false
	return at, true
}

// midnight reports whether a clock that shows this much less than before went
// past midnight, or was only set back.
func (c *Clock) midnight(back time.Duration) bool {
	if c.started {
		// The first line of a run against the time at its top, which only
		// tells a start in the evening from a line after midnight.
		return back > oneDay/2
	}
	slack := clockSlack
	_, before := c.on(0).Zone()
	_, after := c.on(oneDay).Zone()
	if before > after { // summer time ends on this day: one hour comes twice
		slack += time.Duration(before-after) * time.Second
	}
	return back > slack
}

// on is a time of the clock's day, as the clock on the wall shows it.
func (c *Clock) on(tod time.Duration) time.Time {
	return time.Date(c.day.Year(), c.day.Month(), c.day.Day(), 0, 0, int(tod/time.Second), 0, time.Local)
}

// missing is how many days have to be added for a line to be written when the
// lines were, to the nearest one: a line may reach the file a little late.
func (c *Clock) missing(at time.Time) int {
	switch {
	case !c.from.IsZero() && at.Before(c.from):
		return int((c.from.Sub(at) + oneDay/2) / oneDay)
	case !c.to.IsZero() && at.After(c.to):
		return -int((at.Sub(c.to) + oneDay/2) / oneDay)
	}
	return 0
}

// lineTime is the time of day a line starts with: "18:05:00 | …".
func lineTime(s string) (time.Duration, bool) {
	if len(s) < 9 || !strings.HasPrefix(strings.TrimLeft(s[8:], " \t"), "|") {
		return 0, false
	}
	return timeOfDay(s[:8])
}

// timeOfDay parses "HH:MM:SS".
func timeOfDay(s string) (time.Duration, bool) {
	t, err := time.Parse("15:04:05", s)
	if err != nil {
		return 0, false
	}
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute + time.Duration(t.Second())*time.Second, true
}

// reRunStart matches what DayZ writes at the top of every run:
//
//	AdminLog started on 2026-07-20 at 18:00:00
//
// A server started again on the same day may go on in the same file.
var reRunStart = regexp.MustCompile(`AdminLog started on (\d{4})-(\d{2})-(\d{2})(?: at (\d{2}:\d{2}:\d{2}))?`)

// runStart reads such a line: the day, as midnight UTC, and the time.
func runStart(line string) (time.Time, time.Duration, bool) {
	m := reRunStart.FindStringSubmatch(line)
	if m == nil {
		return time.Time{}, 0, false
	}
	y, _ := strconv.Atoi(m[1])
	mo, _ := strconv.Atoi(m[2])
	d, _ := strconv.Atoi(m[3])
	if y < 2000 || mo < 1 || mo > 12 || d < 1 || d > 31 {
		return time.Time{}, 0, false
	}
	tod, _ := timeOfDay(m[4])
	return time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.UTC), tod, true
}
