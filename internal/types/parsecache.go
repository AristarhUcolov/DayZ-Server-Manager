// Copyright (c) 2026 Aristarh Ucolov.
package types

// A parsed file is kept until the file changes (its size or time), so the
// pages that ask for several lists of one mission at once — Attachments,
// Vehicles, Zones, the loadout catalog — do not each parse the same
// types.xml or cfgspawnabletypes.xml again (about a tenth of a second each,
// more when they run side by side). One parse per file at a time: a second
// request waits for the first and takes its result. Every caller gets its own
// copy, free to change it.

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type fileStamp struct {
	size int64
	mod  int64
}

type parseCache[T any] struct {
	mu    sync.Mutex
	locks map[string]*sync.Mutex
	items map[string]parseEntry[T]
}

type parseEntry[T any] struct {
	stamp fileStamp
	val   T
}

func newParseCache[T any]() *parseCache[T] {
	return &parseCache[T]{locks: map[string]*sync.Mutex{}, items: map[string]parseEntry[T]{}}
}

func stampOf(path string) (fileStamp, string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return fileStamp{}, "", err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	return fileStamp{st.Size(), st.ModTime().UnixNano()}, strings.ToLower(abs), nil
}

// get returns a copy of path's parsed value, parsing it when it is new or
// changed.
func (c *parseCache[T]) get(path string, parse func() (T, error), clone func(T) T) (T, error) {
	stamp, key, err := stampOf(path)
	if err != nil {
		return parse() // the parser reports the error the caller expects
	}
	c.mu.Lock()
	l := c.locks[key]
	if l == nil {
		l = &sync.Mutex{}
		c.locks[key] = l
	}
	c.mu.Unlock()
	l.Lock()
	defer l.Unlock()
	c.mu.Lock()
	e, ok := c.items[key]
	c.mu.Unlock()
	if ok && e.stamp == stamp {
		return clone(e.val), nil
	}
	v, err := parse()
	if err != nil {
		return v, err
	}
	// The file may have changed while it was read: keep it only when the
	// stamp still holds.
	if again, _, err := stampOf(path); err == nil && again == stamp {
		c.mu.Lock()
		c.items[key] = parseEntry[T]{stamp, clone(v)}
		c.mu.Unlock()
	}
	return v, nil
}

// forget drops path (after the panel wrote it).
func (c *parseCache[T]) forget(path string) {
	_, key, err := stampOf(path)
	if err != nil {
		abs, _ := filepath.Abs(path)
		key = strings.ToLower(abs)
	}
	c.mu.Lock()
	delete(c.items, key)
	c.mu.Unlock()
}

var (
	typesCache     = newParseCache[*TypesDoc]()
	spawnableCache = newParseCache[[]SpawnableType]()
)

// forgetParsed drops what was parsed from path: the panel just wrote it.
func forgetParsed(path string) {
	typesCache.forget(path)
	spawnableCache.forget(path)
}

func cloneIntPtr(p *int) *int {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func (t Type) clone() Type {
	c := t
	c.Nominal, c.Lifetime, c.Restock, c.Min = cloneIntPtr(t.Nominal), cloneIntPtr(t.Lifetime), cloneIntPtr(t.Restock), cloneIntPtr(t.Min)
	c.QuantMin, c.QuantMax, c.Cost = cloneIntPtr(t.QuantMin), cloneIntPtr(t.QuantMax), cloneIntPtr(t.Cost)
	if t.Flags != nil {
		f := *t.Flags
		c.Flags = &f
	}
	if t.Category != nil {
		x := *t.Category
		c.Category = &x
	}
	c.Usages = append([]NamedRef(nil), t.Usages...)
	c.Values = append([]NamedRef(nil), t.Values...)
	c.Tags = append([]NamedRef(nil), t.Tags...)
	return c
}

func cloneTypesDoc(d *TypesDoc) *TypesDoc {
	if d == nil {
		return nil
	}
	out := &TypesDoc{XMLName: d.XMLName, Types: make([]Type, len(d.Types))}
	for i := range d.Types {
		out.Types[i] = d.Types[i].clone()
	}
	return out
}

func cloneGroups(gs []SpawnGroup) []SpawnGroup {
	if gs == nil {
		return nil
	}
	out := make([]SpawnGroup, len(gs))
	for i, g := range gs {
		out[i] = g
		out[i].Items = append([]SpawnItem(nil), g.Items...)
	}
	return out
}

func cloneSpawnable(list []SpawnableType) []SpawnableType {
	if list == nil {
		return nil
	}
	out := make([]SpawnableType, len(list))
	for i, s := range list {
		out[i] = s
		out[i].Tags = append([]string(nil), s.Tags...)
		out[i].Attachments = cloneGroups(s.Attachments)
		out[i].Cargo = cloneGroups(s.Cargo)
	}
	return out
}
