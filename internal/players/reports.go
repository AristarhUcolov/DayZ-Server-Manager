// Copyright (c) 2026 Aristarh Ucolov.
package players

import (
	"strconv"
	"strings"
	"time"

	"dayzmanager/internal/admlog"
)

// Report is something for the admins to look at: a message a player sent them
// from the game ("#toadmin <text>" in the chat, a command of the DayZ server
// itself), or a tampering with a code lock that the game blocked. Both are
// only lines of the admin log, where nobody used to see them.
type Report struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"` // "report" | "exploit"
	At     string `json:"at"`   // RFC3339, the first time
	Player string `json:"player,omitempty"`
	Key    string `json:"key,omitempty"` // the player's key when it is certain who it was
	Text   string `json:"text"`
	// The same line again soon after: counted here, with the last time.
	Count  int       `json:"count,omitempty"`
	LastAt string    `json:"lastAt,omitempty"`
	Pos    []float64 `json:"pos,omitempty"` // [x, z] of the lock
	Done   bool      `json:"done,omitempty"`
}

const (
	maxReports = 300
	// A cheat tries a lock many times a minute: one entry, not hundreds.
	reportRepeat = 30 * time.Minute
)

// addReport keeps a report of the admin log. It returns false when it only
// raised the count of one that is there. Caller holds s.mu.
func (s *Store) addReport(ev admlog.Event, key, stamp string, at time.Time) bool {
	for i := len(s.d.Reports) - 1; i >= 0 && i >= len(s.d.Reports)-20; i-- {
		r := &s.d.Reports[i]
		if r.Kind != ev.Type || r.Player != ev.Player || r.Text != ev.Message {
			continue
		}
		last := r.LastAt
		if last == "" {
			last = r.At
		}
		if t, err := time.Parse(time.RFC3339, last); err != nil || at.Sub(t) > reportRepeat {
			break
		}
		if r.Count == 0 {
			r.Count = 1
		}
		r.Count++
		r.LastAt = stamp
		return false
	}
	s.d.ReportSeq++
	s.d.Reports = append(s.d.Reports, Report{ID: strconv.FormatInt(s.d.ReportSeq, 10), Kind: ev.Type, At: stamp,
		Player: ev.Player, Key: key, Text: ev.Message, Pos: xz(ev.Pos)})
	if len(s.d.Reports) > maxReports {
		s.d.Reports = s.d.Reports[len(s.d.Reports)-maxReports:]
	}
	s.countReports()
	return true
}

// keyByName is the one player a bare name belongs to: the only one of that
// name in an open session, else the only one of that name at all. "Survivor"
// is every new character's name, so anything less certain is no answer.
// Caller holds s.mu.
func (s *Store) keyByName(name string) string {
	if name == "" {
		return ""
	}
	var open, all []string
	for key, p := range s.d.Players {
		if p.Name != name {
			continue
		}
		all = append(all, key)
		if _, ok := s.open[key]; ok {
			open = append(open, key)
		}
	}
	switch {
	case len(open) == 1:
		return open[0]
	case len(open) == 0 && len(all) == 1:
		return all[0]
	}
	return ""
}

// Reports returns the kept reports, newest first.
func (s *Store) Reports() []Report {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Report, 0, len(s.d.Reports))
	for i := len(s.d.Reports) - 1; i >= 0; i-- {
		out = append(out, s.d.Reports[i])
	}
	return out
}

// OpenReports counts the ones no admin has marked as done. It does not wait
// for the store: the status poll of every open page asks, and a long admin log
// being read keeps the store locked meanwhile.
func (s *Store) OpenReports() int { return int(s.openReports.Load()) }

// countReports refreshes the answer of OpenReports. Caller holds s.mu.
func (s *Store) countReports() {
	n := 0
	for i := range s.d.Reports {
		if !s.d.Reports[i].Done {
			n++
		}
	}
	s.openReports.Store(int64(n))
}

// MarkReport marks a report as done (or open again); id "" means all of them.
// It returns how many changed.
func (s *Store) MarkReport(id string, done bool) int {
	s.mu.Lock()
	defer s.unlock()
	n := 0
	for i := range s.d.Reports {
		r := &s.d.Reports[i]
		if (id == "" || r.ID == id) && r.Done != done {
			r.Done = done
			n++
		}
	}
	if n > 0 {
		s.countReports()
		s.save()
	}
	return n
}

// sameDeath says whether a line is about a death that is counted already. The
// game writes two for one: "bled out" and then "died. Stats> …", "committed
// suicide" and then "died. …". What the later line knows better is filled in.
// Caller holds s.mu.
func (s *Store) sameDeath(key, victim string, at time.Time, kind, source string) bool {
	last, seen := s.diedAt[key]
	s.diedAt[key] = at
	if d := at.Sub(last); !seen || d < 0 || d > 10*time.Second {
		return false
	}
	for i := len(s.d.Killfeed) - 1; i >= 0 && i >= len(s.d.Killfeed)-20; i-- {
		k := &s.d.Killfeed[i]
		if k.Victim != victim {
			continue
		}
		if k.Kind == "env" && kind == "suicide" {
			k.Kind, k.Suicide, k.Source = "suicide", true, ""
		}
		if k.Kind == "env" && k.Source == "" {
			k.Source = strings.TrimSpace(source)
		}
		break
	}
	return true
}
