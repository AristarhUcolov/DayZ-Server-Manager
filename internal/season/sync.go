// Copyright (c) 2026 Aristarh Ucolov.
//
// Switching holidays on and off. Every value that is changed is remembered
// with what it was; when the holiday is over it goes back. What the admin has
// changed by hand meanwhile stays theirs — except that a thing or an event the
// map did not have before is taken off it again, whatever its number.
package season

import (
	"bytes"
	"encoding/json"
	"strings"
)

// Change is a value a holiday set, and what it was before.
type Change struct {
	Kind  string          `json:"kind"`
	File  string          `json:"file"`
	Name  string          `json:"name"`
	Field string          `json:"field,omitempty"`
	Was   json.RawMessage `json:"was"` // null: the element was not there
	Set   json.RawMessage `json:"set"`
}

func (c Change) key() string {
	return target{Kind: c.Kind, File: c.File, Name: c.Name, Field: c.Field}.key()
}

// Record is what the holidays have changed in one mission.
type Record struct {
	Changes []Change `json:"changes,omitempty"`
	// Ended are the changes taken back: an older copy of the files (a config
	// profile saved during the holiday) can bring them in again.
	Ended []Change `json:"ended,omitempty"`
}

// same compares two values; the file they are remembered in lays them out anew.
func same(a, b json.RawMessage) bool { return bytes.Equal(tight(a), tight(b)) }

func tight(v json.RawMessage) []byte {
	var b bytes.Buffer
	if json.Compact(&b, v) != nil {
		return v
	}
	return b.Bytes()
}

// off reports a value that means "not on the map": a thing or an event that
// was like this before the holiday does not outlive it.
func off(field string, was json.RawMessage) bool {
	return string(was) == "0" && (field == "nominal" || field == "min" || field == "active")
}

func (m *Mission) now(kind, file, name, field string) (json.RawMessage, bool) {
	v, ok := m.get(kind, file, name, field)
	if !ok {
		return nil, false
	}
	raw, err := json.Marshal(v)
	return raw, err == nil
}

// undo puts a value back; false when it is not the holiday's any more.
func (m *Mission) undo(c Change) (bool, error) {
	cur, ok := m.now(c.Kind, c.File, c.Name, c.Field)
	if !ok || same(cur, c.Was) {
		return false, nil
	}
	if same(cur, c.Set) || off(c.Field, c.Was) {
		return true, m.put(c.Kind, c.File, c.Name, c.Field, c.Was, "")
	}
	// An event the holiday added and the admin has worked on stays, asleep.
	if c.Kind == kindEvent && c.Field == "" {
		if a, ok := m.get(c.Kind, c.File, c.Name, "active"); ok && a != 0 {
			return true, m.put(c.Kind, c.File, c.Name, "active", json.RawMessage("0"), "")
		}
	}
	return false, nil
}

// Sync brings the mission to the wanted values: takes back what no longer
// belongs, then sets what does. It returns the number of values changed; the
// files are written by Save. clean also takes back what an older copy of the
// files brought in again after the holiday was over.
func (m *Mission) Sync(rec *Record, wanted []target, clean bool) (int, error) {
	n := 0
	want := map[string]bool{}
	for _, t := range wanted {
		want[t.key()] = true
	}
	var kept, ended []Change
	for i := len(rec.Changes) - 1; i >= 0; i-- { // the last one first: fields before their element
		c := rec.Changes[i]
		if want[c.key()] {
			kept = append([]Change{c}, kept...)
			continue
		}
		did, err := m.undo(c)
		if err != nil {
			return n, err
		}
		if did {
			n++
		}
		ended = append(ended, c)
	}
	known := map[string]bool{}
	for _, c := range ended {
		known[c.key()] = true
	}
	for _, c := range rec.Ended {
		if want[c.key()] || known[c.key()] {
			continue
		}
		known[c.key()] = true
		if cur, ok := m.now(c.Kind, c.File, c.Name, c.Field); clean && ok && same(cur, c.Set) {
			if did, err := m.undo(c); err != nil {
				return n, err
			} else if did {
				n++
			}
		}
		ended = append(ended, c)
	}
	rec.Changes, rec.Ended = kept, ended

	at := map[string]int{}
	for i, c := range rec.Changes {
		at[c.key()] = i
	}
	for _, t := range wanted {
		set, err := json.Marshal(t.Set)
		if err != nil {
			return n, err
		}
		cur, ok := m.now(t.Kind, t.File, t.Name, t.Field)
		if !ok {
			continue
		}
		i, have := at[t.key()]
		switch {
		case same(cur, set):
			if have {
				rec.Changes[i].Set = set
			}
			continue
		case !have:
			at[t.key()] = len(rec.Changes)
			rec.Changes = append(rec.Changes, Change{t.Kind, t.File, t.Name, t.Field, cur, set})
		case same(cur, rec.Changes[i].Was) || same(cur, rec.Changes[i].Set):
			rec.Changes[i].Set = set
		default:
			continue // the admin's own value
		}
		if err := m.put(t.Kind, t.File, t.Name, t.Field, set, t.block); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// Union joins two lists of changes; of one value both have, the first counts.
func Union(a, b []Change) []Change {
	out := append([]Change(nil), a...)
	have := map[string]bool{}
	for _, c := range a {
		have[c.key()] = true
	}
	for _, c := range b {
		if !have[c.key()] {
			out = append(out, c)
		}
	}
	return out
}

// Files counts the changes by file, for the page.
func (r *Record) Files() map[string]int {
	out := map[string]int{}
	for _, c := range r.Changes {
		out[strings.TrimPrefix(c.File, "./")]++
	}
	return out
}
