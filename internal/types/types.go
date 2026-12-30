// Copyright (c) 2026 Aristarh Ucolov.
//
// types.xml parser/editor for DayZ central economy.
//
// Schema (simplified):
//
//	<types>
//	  <type name="AKM">
//	    <nominal>15</nominal>
//	    <lifetime>14400</lifetime>
//	    <restock>1800</restock>
//	    <min>8</min>
//	    <quantmin>-1</quantmin>
//	    <quantmax>-1</quantmax>
//	    <cost>100</cost>
//	    <flags count_in_cargo="0" count_in_hoarder="0" count_in_map="1" count_in_player="0" crafted="0" deloot="0"/>
//	    <category name="weapons"/>
//	    <usage name="Military"/>
//	    <value name="Tier4"/>
//	    <tag name="..."/>
//	  </type>
//	  ...
//	</types>
package types

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"

	"dayzmanager/internal/util"
)

type Flags struct {
	CountInCargo   int `xml:"count_in_cargo,attr"    json:"countInCargo"`
	CountInHoarder int `xml:"count_in_hoarder,attr"  json:"countInHoarder"`
	CountInMap     int `xml:"count_in_map,attr"      json:"countInMap"`
	CountInPlayer  int `xml:"count_in_player,attr"   json:"countInPlayer"`
	Crafted        int `xml:"crafted,attr"           json:"crafted"`
	Deloot         int `xml:"deloot,attr"            json:"deloot"`
}

type NamedRef struct {
	Name string `xml:"name,attr" json:"name"`
}

type Type struct {
	XMLName  xml.Name   `xml:"type"             json:"-"`
	Name     string     `xml:"name,attr"        json:"name"`
	Nominal  *int       `xml:"nominal,omitempty"  json:"nominal,omitempty"`
	Lifetime *int       `xml:"lifetime,omitempty" json:"lifetime,omitempty"`
	Restock  *int       `xml:"restock,omitempty"  json:"restock,omitempty"`
	Min      *int       `xml:"min,omitempty"      json:"min,omitempty"`
	QuantMin *int       `xml:"quantmin,omitempty" json:"quantmin,omitempty"`
	QuantMax *int       `xml:"quantmax,omitempty" json:"quantmax,omitempty"`
	Cost     *int       `xml:"cost,omitempty"     json:"cost,omitempty"`
	Flags    *Flags     `xml:"flags,omitempty"    json:"flags,omitempty"`
	Category *NamedRef  `xml:"category,omitempty" json:"category,omitempty"`
	Usages   []NamedRef `xml:"usage"              json:"usages,omitempty"`
	Values   []NamedRef `xml:"value"              json:"values,omitempty"`
	Tags     []NamedRef `xml:"tag"                json:"tags,omitempty"`
}

type TypesDoc struct {
	XMLName xml.Name `xml:"types"`
	Types   []Type   `xml:"type"`

	// dirty holds the lower-cased names touched since the document was loaded.
	// SaveTypes rewrites only these blocks; everything else in the file stays
	// byte-for-byte, which is how comments survive an edit.
	dirty map[string]bool
}

// markDirty records that an entry needs to be written back.
func (d *TypesDoc) markDirty(name string) {
	if d.dirty == nil {
		d.dirty = map[string]bool{}
	}
	d.dirty[strings.ToLower(name)] = true
}

// Dirty reports how many entries are pending a write. Handlers use it to skip
// a no-op save rather than rewriting the file for nothing.
func (d *TypesDoc) Dirty() int { return len(d.dirty) }

// MarkDirty flags an entry that was modified through the pointer returned by
// Find. SaveTypes only writes flagged entries, so a caller that mutates in
// place MUST call this or the change is silently dropped.
func (d *TypesDoc) MarkDirty(name string) { d.markDirty(name) }

func Load(path string) (*TypesDoc, error) {
	return typesCache.get(path, func() (*TypesDoc, error) { return loadTypes(path) }, cloneTypesDoc)
}

// loadTypes parses path (Load keeps the result until the file changes).
func loadTypes(path string) (*TypesDoc, error) {
	data, err := util.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc TypesDoc
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("parse %s: %w", filepath.Base(path), err)
	}
	return &doc, nil
}

// NOTE: there is deliberately no TypesDoc.Save. Marshalling this struct back
// out cannot represent comments, so it deleted every one of them — including
// the commented-out <type> blocks admins use to disable an item. Writes go
// through SaveTypes in types_write.go, which rewrites only changed entries.

// Find returns the first matching type by name (case-insensitive).
func (d *TypesDoc) Find(name string) *Type {
	for i := range d.Types {
		if strings.EqualFold(d.Types[i].Name, name) {
			return &d.Types[i]
		}
	}
	return nil
}

// Upsert inserts or replaces a type by name.
func (d *TypesDoc) Upsert(t Type) {
	d.markDirty(t.Name)
	for i := range d.Types {
		if strings.EqualFold(d.Types[i].Name, t.Name) {
			d.Types[i] = t
			return
		}
	}
	d.Types = append(d.Types, t)
}

// Remove deletes types by name. Returns how many were removed.
func (d *TypesDoc) Remove(names ...string) int {
	set := map[string]struct{}{}
	for _, n := range names {
		set[strings.ToLower(n)] = struct{}{}
	}
	out := d.Types[:0]
	removed := 0
	for _, t := range d.Types {
		if _, drop := set[strings.ToLower(t.Name)]; drop {
			removed++
			d.markDirty(t.Name)
			continue
		}
		out = append(out, t)
	}
	d.Types = out
	return removed
}

// Sort orders types alphabetically by name (nice for diffs).
func (d *TypesDoc) Sort() {
	sort.Slice(d.Types, func(i, j int) bool {
		return strings.ToLower(d.Types[i].Name) < strings.ToLower(d.Types[j].Name)
	})
}

// BulkPatch applies the non-nil numeric fields of patch to every type named
// in names (case-insensitive). Scalar fields only — Usages/Values/Tags are
// intentionally left out because the meaning of "merge" vs "replace" for
// those is ambiguous at bulk scale and the per-type editor already handles
// them. Returns the count of types actually touched.
type BulkFieldPatch struct {
	Nominal  *int    `json:"nominal,omitempty"`
	Lifetime *int    `json:"lifetime,omitempty"`
	Restock  *int    `json:"restock,omitempty"`
	Min      *int    `json:"min,omitempty"`
	QuantMin *int    `json:"quantmin,omitempty"`
	QuantMax *int    `json:"quantmax,omitempty"`
	Cost     *int    `json:"cost,omitempty"`
	Category *string `json:"category,omitempty"`
}

// SetUsage adds (on) or removes a usage flag of the entry named name and
// reports whether the entry is in this file.
func (d *TypesDoc) SetUsage(name, usage string, on bool) bool {
	for i := range d.Types {
		t := &d.Types[i]
		if !strings.EqualFold(t.Name, name) {
			continue
		}
		has := -1
		for j, u := range t.Usages {
			if strings.EqualFold(u.Name, usage) {
				has = j
			}
		}
		switch {
		case on && has < 0:
			t.Usages = append(t.Usages, NamedRef{Name: usage})
			d.markDirty(t.Name)
		case !on && has >= 0:
			t.Usages = append(t.Usages[:has:has], t.Usages[has+1:]...)
			d.markDirty(t.Name)
		}
		return true
	}
	return false
}

func (d *TypesDoc) BulkPatch(names []string, patch BulkFieldPatch) int {
	want := map[string]struct{}{}
	for _, n := range names {
		want[strings.ToLower(n)] = struct{}{}
	}
	touched := 0
	for i := range d.Types {
		if _, ok := want[strings.ToLower(d.Types[i].Name)]; !ok {
			continue
		}
		t := &d.Types[i]
		d.markDirty(t.Name)
		if patch.Nominal != nil {
			v := *patch.Nominal
			t.Nominal = &v
		}
		if patch.Lifetime != nil {
			v := *patch.Lifetime
			t.Lifetime = &v
		}
		if patch.Restock != nil {
			v := *patch.Restock
			t.Restock = &v
		}
		if patch.Min != nil {
			v := *patch.Min
			t.Min = &v
		}
		if patch.QuantMin != nil {
			v := *patch.QuantMin
			t.QuantMin = &v
		}
		if patch.QuantMax != nil {
			v := *patch.QuantMax
			t.QuantMax = &v
		}
		if patch.Cost != nil {
			v := *patch.Cost
			t.Cost = &v
		}
		if patch.Category != nil {
			if *patch.Category == "" {
				t.Category = nil
			} else {
				t.Category = &NamedRef{Name: *patch.Category}
			}
		}
		touched++
	}
	return touched
}

// ScaleOpts controls a Scale pass over the economy.
type ScaleOpts struct {
	Nominal  bool   // scale <nominal>
	Min      bool   // scale <min>
	Category string // "" = every type; otherwise only this category (case-insensitive)
}

// Scale multiplies the selected numeric fields of every matching type by
// `factor`, rounding to the nearest integer and never going below zero. It is
// the engine behind the "CE tuning presets" (more/less loot). When both nominal
// and min are scaled the ratio is preserved; a rounding overshoot that leaves
// min > nominal is clamped back down. A value that was above zero never rounds
// down to zero: nominal 1 × 0.25 would make a rare item (M4A1, SVD) stop
// spawning for good, and no later ×4 could bring it back. Returns how many
// types were touched and the names held at 1 by that floor.
func (d *TypesDoc) Scale(factor float64, opts ScaleOpts) (int, []string) {
	if factor <= 0 || (!opts.Nominal && !opts.Min) {
		return 0, nil
	}
	floorHit := false
	scale := func(p *int) int {
		v := int(math.Round(float64(*p) * factor))
		if v < 1 && *p > 0 {
			v = 1
			floorHit = true
		}
		if v < 0 {
			v = 0
		}
		return v
	}
	touched := 0
	var floored []string
	for i := range d.Types {
		t := &d.Types[i]
		if opts.Category != "" {
			if t.Category == nil || !strings.EqualFold(t.Category.Name, opts.Category) {
				continue
			}
		}
		changed := false
		if opts.Nominal && t.Nominal != nil {
			floorHit = false
			nv := scale(t.Nominal)
			if floorHit {
				floored = append(floored, t.Name)
			}
			if nv != *t.Nominal {
				t.Nominal = &nv
				changed = true
			}
		}
		if opts.Min && t.Min != nil {
			mv := scale(t.Min)
			if mv != *t.Min {
				t.Min = &mv
				changed = true
			}
		}
		// Keep the CE invariant min <= nominal after rounding.
		if t.Min != nil && t.Nominal != nil && *t.Min > *t.Nominal {
			v := *t.Nominal
			t.Min = &v
			changed = true
		}
		if changed {
			d.markDirty(t.Name)
			touched++
		}
	}
	return touched, floored
}

// RestoreAmounts copies <nominal> and <min> from base into every type of d that
// base also lists (matched by name, case-insensitively). Every other field, and
// every type base does not know, is left as it is — so the ×1 reset undoes the
// scaling without throwing away later edits. Returns how many types changed.
func (d *TypesDoc) RestoreAmounts(base *TypesDoc) int {
	if base == nil {
		return 0
	}
	byName := make(map[string]*Type, len(base.Types))
	for i := range base.Types {
		k := strings.ToLower(base.Types[i].Name)
		if _, dup := byName[k]; !dup {
			byName[k] = &base.Types[i]
		}
	}
	sameInt := func(a, b *int) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }
	cloneInt := func(p *int) *int {
		if p == nil {
			return nil
		}
		v := *p
		return &v
	}
	touched := 0
	for i := range d.Types {
		t := &d.Types[i]
		b := byName[strings.ToLower(t.Name)]
		if b == nil {
			continue
		}
		changed := false
		if !sameInt(t.Nominal, b.Nominal) {
			t.Nominal = cloneInt(b.Nominal)
			changed = true
		}
		if !sameInt(t.Min, b.Min) {
			t.Min = cloneInt(b.Min)
			changed = true
		}
		if changed {
			d.markDirty(t.Name)
			touched++
		}
	}
	return touched
}

// ---------------------------------------------------------------------------
// Spawn presets — quick bulk tag/value/usage assignments the user can apply
// from the UI. Kept as a simple built-in list; the UI can extend it later.

type Preset struct {
	ID       string     `json:"id"`
	Label    string     `json:"label"`
	LabelRU  string     `json:"labelRu"`
	Usages   []NamedRef `json:"usages,omitempty"`
	Values   []NamedRef `json:"values,omitempty"`
	Tags     []NamedRef `json:"tags,omitempty"`
	Category string     `json:"category,omitempty"`
	Nominal  *int       `json:"nominal,omitempty"`
	Min      *int       `json:"min,omitempty"`
	Lifetime *int       `json:"lifetime,omitempty"`
	Restock  *int       `json:"restock,omitempty"`
}

func ip(v int) *int { return &v }

// BuiltinPresets ships with sensible starters covering the most common tiers
// and locations. Applying a preset merges its fields into the selected type(s).
func BuiltinPresets() []Preset {
	return []Preset{
		{ID: "military-tier4", Label: "Military — Tier 4", LabelRU: "Военные — Tier 4",
			Usages: []NamedRef{{Name: "Military"}}, Values: []NamedRef{{Name: "Tier4"}}},
		{ID: "military-tier3", Label: "Military — Tier 3", LabelRU: "Военные — Tier 3",
			Usages: []NamedRef{{Name: "Military"}}, Values: []NamedRef{{Name: "Tier3"}}},
		{ID: "civilian", Label: "Civilian", LabelRU: "Гражданские",
			Usages: []NamedRef{{Name: "Village"}, {Name: "Town"}}, Values: []NamedRef{{Name: "Tier1"}, {Name: "Tier2"}}},
		{ID: "industrial", Label: "Industrial", LabelRU: "Промышленные",
			Usages: []NamedRef{{Name: "Industrial"}}, Values: []NamedRef{{Name: "Tier2"}, {Name: "Tier3"}}},
		{ID: "hunting", Label: "Hunting", LabelRU: "Охотничьи",
			Usages: []NamedRef{{Name: "Hunting"}, {Name: "Farm"}}, Values: []NamedRef{{Name: "Tier1"}, {Name: "Tier2"}}},
		{ID: "rare",
			Label: "Rare (low nominal, long lifetime)", LabelRU: "Редкие (низкий nominal, большой lifetime)",
			Nominal: ip(2), Min: ip(1), Lifetime: ip(28800), Restock: ip(3600)},
	}
}
