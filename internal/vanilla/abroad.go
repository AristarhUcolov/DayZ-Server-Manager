// Copyright (c) 2026 Aristarh Ucolov.

package vanilla

import (
	"encoding/xml"
	"sort"
	"strings"

	dztypes "dayzmanager/internal/types"
)

// Foreign is an item of the game that this mission never puts on its map and
// other maps of Bohemia's do. The game has it on every map — with the amount
// 0 where it does not belong.
type Foreign struct {
	Name     string   `json:"name"`
	Category string   `json:"category,omitempty"`
	Usage    []string `json:"usage,omitempty"`
	Value    []string `json:"value,omitempty"`
	Maps     []There  `json:"maps"` // where it appears, the one with the most of it first
	Unknown  bool     `json:"unknown,omitempty"`
	path     string   // the mission's file that has it; "": none has
}

// There is an item's amount on a map.
type There struct {
	World   string `json:"world"`
	Nominal int    `json:"nominal"`
	Min     int    `json:"min"`
}

// Others are Bohemia's maps besides one.
func Others(world string) []string {
	var out []string
	for _, w := range worlds {
		if w != world {
			out = append(out, w)
		}
	}
	return out
}

// Abroad lists them by name. maps are the types.xml of the other maps; v,
// which may be nil, are Bohemia's files of this one: an item the mission lacks
// altogether can be taken from there.
func (m *Mission) Abroad(v Files, maps map[string]string) []Foreign {
	there := map[string][]There{}
	written := map[string]string{}
	for _, w := range worlds {
		for n, b := range blocksOf(maps[w], "type") {
			if nominal := tagNum(b.Text, "nominal"); nominal > 0 {
				there[n] = append(there[n], There{w, nominal, tagNum(b.Text, "min")})
				written[n] = b.Name
			}
		}
	}
	// What the mission has of them. A later file changes what an earlier one
	// says, so the last amount counts.
	type entry struct {
		path, text string
		nominal    int
	}
	mine := map[string]entry{}
	for _, f := range m.items {
		for _, b := range dztypes.Blocks(f.text, "type") {
			n := strings.ToLower(b.Name)
			if there[n] == nil {
				continue
			}
			if _, had := mine[n]; !had || strings.Contains(b.Text, "<nominal") {
				mine[n] = entry{f.path, b.Text, tagNum(b.Text, "nominal")}
			}
		}
	}
	theirs := blocksOf(v["db/types.xml"], "type")
	out := []Foreign{}
	for n, list := range there {
		e, ok := mine[n]
		if !ok {
			b, known := theirs[n]
			if !known || tagNum(b.Text, "nominal") > 0 {
				continue // not of this map, or simply missing: that is Missing's
			}
			e = entry{text: b.Text}
		}
		if e.nominal > 0 {
			continue
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i].Nominal > list[j].Nominal })
		f := Foreign{Name: written[n], Maps: list, path: e.path}
		var x dztypes.Type
		if xml.Unmarshal([]byte(e.text), &x) == nil {
			if x.Category != nil {
				f.Category = x.Category.Name
			}
			for _, u := range x.Usages {
				f.Usage = append(f.Usage, u.Name)
			}
			for _, u := range x.Values {
				f.Value = append(f.Value, u.Name)
			}
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}
