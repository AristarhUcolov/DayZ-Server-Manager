// Copyright (c) 2026 Aristarh Ucolov.
//
// The newest events of a log.
//
// An open page asks for them every few seconds, and the log of a busy day has
// tens of thousands of lines. So the panel keeps where it stopped reading, and
// parses only what the game has written since; the first time it starts near
// the end of the log.
package admlog

import (
	"bufio"
	"bytes"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"

	"dayzmanager/internal/util"
)

// question is what a page asks for.
type question struct {
	path   string
	limit  int
	kind   string // an event's type, "base" or "" (lower case)
	player string // a part of a player's name (lower case)
}

// reading is how far the answer to a question has come.
type reading struct {
	question
	mu    sync.Mutex
	off   int64      // the log is read up to here, the end of a line
	last  []byte     // what lies before off, to know the log again
	ring  []numbered // the last events that match, up to twice the limit
	found int        // how many matched so far
	n     int        // lines with an event
	// Two pairs of lines tell one event (line).
	joining map[string]int    // id → its last "is connecting" line
	joined  map[int]bool      // those lines that led to a join
	died    map[string]string // id → time of the last death
}

type numbered struct {
	Event
	n int
}

// readings are the last questions asked, the newest at the end.
var readings struct {
	sync.Mutex
	list []*reading
}

func readingFor(q question) *reading {
	readings.Lock()
	defer readings.Unlock()
	i := slices.IndexFunc(readings.list, func(r *reading) bool { return r.question == q })
	r := &reading{question: q}
	if i >= 0 {
		r = readings.list[i]
	} else if i = 0; len(readings.list) < 8 {
		i = -1
	}
	if i >= 0 {
		readings.list = slices.Delete(readings.list, i, i+1)
	}
	readings.list = append(readings.list, r)
	return r
}

// Recent returns the last limit events of a log that match the filters. Two
// pairs of lines tell one event and come out as one: "is connecting" with the
// "is connected" after it (alone it is a join that failed), and "bled out" or
// "committed suicide" with the "died." the game adds right after.
func Recent(path string, limit int, typeFilter, playerFilter string) ([]Event, error) {
	if limit <= 0 {
		return nil, nil
	}
	f, err := util.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	r := readingFor(question{path, limit, strings.ToLower(strings.TrimSpace(typeFilter)), strings.ToLower(strings.TrimSpace(playerFilter))})
	r.mu.Lock()
	defer r.mu.Unlock()
	var rest string
	if r.knows(f, st.Size()) {
		rest, err = r.read(f, st.Size())
	} else {
		rest, err = r.begin(f, st.Size())
	}
	if err != nil {
		r.off = 0 // from the start the next time
		return nil, err
	}
	if rest != "" {
		// The end of the log without a line break: the game may still be
		// writing the line, so it is read again the next time.
		return r.with(rest), nil
	}
	return r.events(), nil
}

// knows reports whether the log still is the one read so far.
func (r *reading) knows(f *os.File, size int64) bool {
	if r.off == 0 || size < r.off {
		return false
	}
	b := make([]byte, len(r.last))
	_, err := f.ReadAt(b, r.off-int64(len(b)))
	return err == nil && bytes.Equal(b, r.last)
}

// begin reads a log for the first time, from as near to its end as the answer
// allows: at most the last 8 MB, for a server that has been running for weeks.
func (r *reading) begin(f *os.File, size int64) (rest string, err error) {
	const most = 8 << 20
	for back := int64(256 << 10); ; back *= 4 {
		back = min(back, most)
		r.off = max(size-back, 0)
		r.ring, r.found, r.n = nil, 0, 0
		r.joining, r.joined, r.died = map[string]int{}, map[int]bool{}, map[string]string{}
		if r.off > 0 { // in the middle of a line
			line, err := bufio.NewReader(io.NewSectionReader(f, r.off, size-r.off)).ReadString('\n')
			if err != nil && err != io.EOF {
				return "", err
			}
			r.off += int64(len(line))
		}
		rest, err = r.read(f, size)
		// Some to spare: the first ones may be the second line of a pair that
		// began before.
		if err != nil || back == most || back >= size || r.found >= r.limit+50 && len(r.events()) == r.limit {
			return rest, err
		}
	}
}

// read takes in the lines up to size and returns what follows the last line
// break.
func (r *reading) read(f *os.File, size int64) (rest string, err error) {
	from := r.off
	in := bufio.NewReaderSize(io.NewSectionReader(f, r.off, size-r.off), 64<<10)
	for {
		line, err := in.ReadString('\n')
		if err != nil && err != io.EOF {
			return "", err
		}
		if err == io.EOF {
			rest = line
			break
		}
		r.off += int64(len(line))
		r.line(line)
	}
	if r.off != from || r.last == nil {
		r.last = make([]byte, min(r.off, 128))
		if _, err := f.ReadAt(r.last, r.off-int64(len(r.last))); err != nil {
			return "", err
		}
	}
	return rest, nil
}

func (r *reading) line(s string) {
	ev, ok := ParseLine(s)
	if !ok {
		return
	}
	r.n++
	if ev.ID != "" {
		switch {
		case ev.Type == "other" && strings.HasPrefix(ev.Message, "is connecting"):
			r.joining[ev.ID] = r.n
		case ev.Type == "connect":
			if at, ok := r.joining[ev.ID]; ok {
				r.joined[at] = true
				delete(r.joining, ev.ID)
			}
		case ev.Type == "death":
			at, ok := r.died[ev.ID]
			r.died[ev.ID] = ev.Time
			if ok && secondsApart(at, ev.Time) <= 10 {
				return
			}
		}
	}
	if !r.wants(&ev) {
		return
	}
	r.found++
	if len(r.ring) == 2*r.limit {
		r.ring = append(r.ring[:0], r.ring[r.limit/2+1:]...)
		first := r.ring[0].n
		maps.DeleteFunc(r.joined, func(n int, _ bool) bool { return n < first })
	}
	r.ring = append(r.ring, numbered{ev, r.n})
}

func (q *question) wants(ev *Event) bool {
	switch q.kind {
	case "base":
		if ev.Base == "" {
			return false
		}
	case "", "all":
		// Every player's position, every five minutes, would push the events
		// out of the list: only on request ("position").
		if ev.Type == "position" {
			return false
		}
	default:
		if ev.Type != q.kind {
			return false
		}
	}
	return q.player == "" || strings.Contains(strings.ToLower(ev.Player), q.player) ||
		strings.Contains(strings.ToLower(ev.Target), q.player)
}

func (r *reading) events() []Event {
	out := make([]Event, 0, r.limit)
	for _, e := range r.ring {
		if !r.joined[e.n] {
			out = append(out, e.Event)
		}
	}
	return out[max(len(out)-r.limit, 0):]
}

// with is events with one more line that is not taken in yet.
func (r *reading) with(line string) []Event {
	c := &reading{question: r.question, ring: slices.Clone(r.ring), n: r.n,
		joining: maps.Clone(r.joining), joined: maps.Clone(r.joined), died: maps.Clone(r.died)}
	c.line(line)
	return c.events()
}
