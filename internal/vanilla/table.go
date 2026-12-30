// Copyright (c) 2026 Aristarh Ucolov.
//
// Package vanilla finds what DayZ has gained since a server's economy files
// were made, and adds it to them. A types.xml that was edited once keeps its
// contents through every update of the game, and none of the weapons, clothes
// and vehicles that came since ever shows up on that server. Which version
// brought what is in since.txt; the entries themselves come from Bohemia's
// own repository (fetch.go) or from the copies a server update left.
package vanilla

import (
	_ "embed"
	"sort"
	"strings"
	"sync"
)

//go:embed since.txt
var sinceText string

// The kinds of names the table holds.
const (
	Types  = "types"
	Events = "events"
)

type table struct {
	versions []string                     // oldest first; the first stands for everything before it too
	names    map[string]map[string]string // kind → lower-case name → a letter per map
	written  map[string]string            // lower-case name → as the game writes it
}

// worlds are the maps Bohemia publishes files for, in the table's order.
var worlds = []string{"chernarusplus", "enoch", "sakhal", "nasdara"}

var sinceTable = sync.OnceValue(func() *table {
	t := &table{names: map[string]map[string]string{Types: {}, Events: {}}, written: map[string]string{}}
	kind := ""
	for _, line := range strings.Split(sinceText, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		if line[0] == '[' {
			kind = strings.Trim(line, "[]")
			continue
		}
		name, rest, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		if kind == "" {
			t.versions = append(t.versions, rest)
			continue
		}
		if t.names[kind] != nil && len(rest) == len(worlds) {
			k := strings.ToLower(name)
			t.names[kind][k] = rest
			t.written[k] = name
		}
	}
	return t
})

// Newest is the newest DayZ version the panel knows the contents of.
func Newest() string {
	v := sinceTable().versions
	return v[len(v)-1]
}

// Oldest is the version that stands for everything before it too.
func Oldest() string { return sinceTable().versions[0] }

// World is Bohemia's name of a map (by the panel's key or the mission's
// ending). own is false for anybody else's map: Bohemia has no files for it,
// and its items are compared with those of Chernarus.
func World(key string) (world string, own bool) {
	switch strings.ToLower(key) {
	case "chernarus", "chernarusplus":
		return "chernarusplus", true
	case "livonia", "enoch":
		return "enoch", true
	case "sakhal":
		return "sakhal", true
	case "nasdara":
		return "nasdara", true
	}
	return "chernarusplus", false
}

func column(world string) int {
	for i, w := range worlds {
		if w == world {
			return i
		}
	}
	return 0
}

// letter is a map's letter in a row as the index of its version; -1: "-", not
// there. A capital is an entry with an amount above zero.
func letter(c byte) (version int, spawns bool) {
	switch {
	case c >= 'a' && c <= 'z':
		return int(c - 'a'), false
	case c >= 'A' && c <= 'Z':
		return int(c - 'A'), true
	}
	return -1, false
}

// since is the index of the version that brought a name to a map (-1: the
// table does not know it there), and whether it appears there by itself.
func (t *table) since(kind, name string, col int) (version int, spawns bool) {
	row, ok := t.names[kind][strings.ToLower(name)]
	if !ok {
		return -1, false
	}
	return letter(row[col])
}

// Look is what the names in a server's files tell.
type Look struct {
	From string // the DayZ version they are from; "" when it cannot be told
	To   string // the version they are compared with
	New  []string
	// Dropped are names of that version or an older one that are missing all
	// the same: somebody took them out.
	Dropped []string
}

// Compare looks at the names a mission has of one kind (lower case) next to
// Bohemia's: current are the names in Bohemia's file of today, or nil to go by
// the table. A name the table does not know is newer than the table.
func Compare(world, kind string, mine map[string]bool, current []string) Look {
	t, col := sinceTable(), column(world)
	if current == nil {
		for k := range t.names[kind] {
			if v, _ := t.since(kind, k, col); v >= 0 {
				current = append(current, t.written[k])
			}
		}
	}
	from := t.from(kind, col, func(name string) bool { return mine[name] })
	l := Look{To: Newest()}
	if from >= 0 {
		l.From = t.versions[from]
	}
	for _, name := range current {
		if mine[strings.ToLower(name)] {
			continue
		}
		if v, _ := t.since(kind, name, col); v < 0 || v > from {
			l.New = append(l.New, name)
		} else {
			l.Dropped = append(l.Dropped, name)
		}
	}
	sortFold(l.New)
	sortFold(l.Dropped)
	return l
}

// from is the newest version whose things are there, by and large: half of
// them, since some were left out or taken out; -1: not even the oldest ones
// are, the list is somebody's own. has is asked for lower-case names.
func (t *table) from(kind string, col int, has func(name string) bool) int {
	total, have := make([]int, len(t.versions)), make([]int, len(t.versions))
	for name, row := range t.names[kind] {
		v, _ := letter(row[col])
		if v < 0 {
			continue
		}
		total[v]++
		if has(name) {
			have[v]++
		}
	}
	few := 5 // a version that brought next to nothing says nothing
	if kind == Events {
		few = 1
	}
	for v := len(total) - 1; v >= 0; v-- {
		if total[v] >= few && have[v]*2 >= total[v] {
			return v
		}
	}
	return -1
}

// Since is the DayZ version that brought a name to a map, "" when the table
// does not know it.
func Since(world, kind, name string) string {
	t := sinceTable()
	if v, _ := t.since(kind, name, column(world)); v >= 0 {
		return t.versions[v]
	}
	return ""
}

func sortFold(s []string) {
	sort.Slice(s, func(i, j int) bool { return strings.ToLower(s[i]) < strings.ToLower(s[j]) })
}
