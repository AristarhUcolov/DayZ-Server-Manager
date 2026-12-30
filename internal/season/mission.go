// Copyright (c) 2026 Aristarh Ucolov.
package season

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"dayzmanager/internal/types"
	"dayzmanager/internal/util"
)

// Mission is the part of a mission's files a holiday can change, in memory
// until Save.
type Mission struct {
	dir   string
	files [2][]string // events, types: what Open was given

	events []*source
	places *source // cfgeventspawns.xml
	proto  *source // mapgroupproto.xml
	types  []*typesFile

	usages   map[string]bool // that some loot group of the map carries
	limits   map[string]bool // that cfglimitsdefinition.xml defines
	infected string          // env files with the infected's zones
}

// source is a file edited as text.
type source struct {
	rel   string
	text  string
	dirty bool
}

type typesFile struct {
	rel string
	doc *types.TypesDoc
	// by lower-case name: Find goes through the whole list
	idx map[string]*types.Type
}

func (f *typesFile) index() {
	f.idx = make(map[string]*types.Type, len(f.doc.Types))
	for i := range f.doc.Types {
		k := strings.ToLower(f.doc.Types[i].Name)
		if f.idx[k] == nil {
			f.idx[k] = &f.doc.Types[i]
		}
	}
}

var (
	reUsage       = regexp.MustCompile(`<usage\s+name="([^"]+)"`)
	reGroupUsages = regexp.MustCompile(`<group\s+name="([^"]+)"|<usage\s+name="([^"]+)"`)
)

// Open reads a mission. events and types are its economy files, relative to
// the mission's folder, the game's own first.
func Open(dir string, events, typesFiles []string) (*Mission, error) {
	m := &Mission{dir: dir, files: [2][]string{events, typesFiles}, limits: map[string]bool{}}
	read := func(rel string) *source {
		s, ok := types.ReadSource(filepath.Join(dir, filepath.FromSlash(rel)))
		if !ok {
			return nil
		}
		return &source{rel: rel, text: s}
	}
	for _, rel := range events {
		if s := read(rel); s != nil {
			m.events = append(m.events, s)
		}
	}
	if len(m.events) == 0 {
		return nil, fmt.Errorf("db/events.xml: %w", os.ErrNotExist)
	}
	for _, rel := range typesFiles {
		doc, err := types.Load(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("%s: %w", rel, err)
		}
		f := &typesFile{rel: rel, doc: doc}
		f.index()
		m.types = append(m.types, f)
	}
	m.places, m.proto = read("cfgeventspawns.xml"), read("mapgroupproto.xml")
	m.readUsages()
	if s := read("cfglimitsdefinition.xml"); s != nil {
		for _, u := range reUsage.FindAllStringSubmatch(s.text, -1) {
			m.limits[u[1]] = true
		}
	}
	for _, p := range util.Match(filepath.Join(dir, "env"), "*.xml") {
		if data, err := util.ReadFile(p); err == nil && strings.Contains(string(data), `name="Infected`) {
			m.infected += string(data)
		}
	}
	return m, nil
}

// readUsages lists the usages of the map's loot places: houses, not the things
// only an event puts on the map.
func (m *Mission) readUsages() {
	m.usages = map[string]bool{}
	if m.proto == nil {
		return
	}
	group := ""
	for _, g := range reGroupUsages.FindAllStringSubmatch(m.proto.text, -1) {
		if g[1] != "" {
			group = g[1]
		} else if !eventGroup(group) {
			m.usages[g[2]] = true
		}
	}
}

func eventGroup(name string) bool {
	return name == sleigh || strings.HasPrefix(name, "ChristmasTree") || name == "Bonfire" || name == "Misc_TirePile_Burning_DE"
}

// Before is the mission without the holidays: what a plan is made on, however
// often it is made while they are on.
func (m *Mission) Before(rec *Record) (*Mission, error) {
	b, err := Open(m.dir, m.files[0], m.files[1])
	if err != nil {
		return nil, err
	}
	for i := len(rec.Changes) - 1; i >= 0; i-- {
		if _, err := b.undo(rec.Changes[i]); err != nil {
			return nil, err
		}
	}
	b.readUsages()
	return b, nil
}

// Save writes the files that changed and names them.
func (m *Mission) Save() ([]string, error) {
	var out []string
	for _, s := range append(append([]*source{}, m.events...), m.places, m.proto) {
		if s == nil || !s.dirty {
			continue
		}
		if err := types.WriteSource(filepath.Join(m.dir, filepath.FromSlash(s.rel)), s.text); err != nil {
			return out, err
		}
		s.dirty = false
		out = append(out, s.rel)
	}
	for _, f := range m.types {
		if f.doc.Dirty() == 0 {
			continue
		}
		if err := types.SaveTypes(filepath.Join(m.dir, filepath.FromSlash(f.rel)), f.doc); err != nil {
			return out, err
		}
		f.index()
		out = append(out, f.rel)
	}
	return out, nil
}

// event is the definition the server goes by: the last file that has it.
func (m *Mission) event(name string) (*types.Event, string) {
	for i := len(m.events) - 1; i >= 0; i-- {
		block, ok := types.EventBlockSrc(m.events[i].text, name)
		if !ok {
			continue
		}
		var e types.Event
		if xml.Unmarshal([]byte(block), &e) == nil {
			return &e, m.events[i].rel
		}
	}
	return nil, ""
}

func (m *Mission) source(kind, rel string) *source {
	list := m.events
	switch kind {
	case kindPlaces:
		list = []*source{m.places}
	case kindGroup:
		list = []*source{m.proto}
	}
	for _, s := range list {
		if s != nil && s.rel == rel {
			return s
		}
	}
	return nil
}

// spawn is where cfgeventspawns.xml lets an event happen.
func (m *Mission) spawn(event string) *types.SpawnEvent {
	if m.places == nil {
		return nil
	}
	block, ok := types.EventBlockSrc(m.places.text, event)
	if !ok {
		return nil
	}
	var e types.SpawnEvent
	if xml.Unmarshal([]byte(block), &e) != nil {
		return nil
	}
	return &e
}

func (m *Mission) typeIn(rel, class string) (*typesFile, *types.Type) {
	for _, f := range m.types {
		if f.rel == rel {
			return f, f.idx[strings.ToLower(class)]
		}
	}
	return nil, nil
}

// ---------------------------------------------------------------- the values

const (
	kindEvent  = "event"  // field: "active", "nominal", "children", "" the whole event
	kindPlaces = "places" // the event's positions in cfgeventspawns.xml
	kindType   = "type"   // field: "nominal", "min", "deloot", "category", "usage:X", "" the whole entry
	kindGroup  = "group"  // field: "usage:X"
)

// target is one value a holiday wants in the mission's files. block is what is
// written when the whole element is new.
type target struct {
	Kind, File, Name, Field string
	Set                     interface{}
	block                   string
}

func (t target) key() string {
	return strings.ToLower(t.Kind + "|" + t.File + "|" + t.Name + "|" + t.Field)
}

type kid struct {
	Type    string `json:"type"`
	Min     int    `json:"min"`
	Max     int    `json:"max"`
	LootMin int    `json:"lootmin,omitempty"`
	LootMax int    `json:"lootmax,omitempty"`
}

func kidsOf(e *types.Event) []kid {
	out := []kid{}
	if e.Children != nil {
		for _, c := range e.Children.Child {
			out = append(out, kid{c.Type, c.Min, c.Max, c.LootMin, c.LootMax})
		}
	}
	return out
}

type spot struct {
	Zone *types.SpawnZone `json:"zone,omitempty"`
	Pos  []types.SpawnPos `json:"pos"`
}

var reBetweenTags = regexp.MustCompile(`>\s+<`)

// flat is a block without its layout: a save by another page may indent it
// anew.
func flat(block string) string {
	return strings.TrimSpace(reBetweenTags.ReplaceAllString(block, "><"))
}

func num(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}

func usageOf(field string) (string, bool) { return strings.CutPrefix(field, "usage:") }

// get reads a value as it stands now; nil and true for an element that could
// be there and is not, false when the file (or the element a field belongs
// to) is missing.
func (m *Mission) get(kind, file, name, field string) (interface{}, bool) {
	switch kind {
	case kindEvent:
		s := m.source(kind, file)
		if s == nil {
			return nil, false
		}
		block, ok := types.EventBlockSrc(s.text, name)
		if field == "" {
			if !ok {
				return nil, true
			}
			return flat(block), true
		}
		var e types.Event
		if !ok || xml.Unmarshal([]byte(block), &e) != nil {
			return nil, false
		}
		switch field {
		case "active":
			if e.Active == nil {
				return 1, true // without the line DayZ takes the event as active
			}
			return *e.Active, true
		case "nominal":
			return num(e.Nominal), true
		case "children":
			return kidsOf(&e), true
		}
	case kindPlaces:
		if m.source(kind, file) == nil {
			return nil, false
		}
		e := m.spawn(name)
		if e == nil {
			return nil, true
		}
		return spot{e.Zone, e.Pos}, true
	case kindGroup:
		s, want := m.source(kind, file), ""
		if s == nil {
			return nil, false
		}
		want, _ = usageOf(field)
		list, ok := types.GroupUsages(s.text, name)
		return ok && hasFold(list, want), ok
	case kindType:
		f, t := m.typeIn(file, name)
		if f == nil {
			return nil, false
		}
		if field == "" {
			if t == nil {
				return nil, true
			}
			return flat(types.RenderType(t)), true
		}
		if t == nil {
			return nil, false
		}
		switch field {
		case "nominal":
			return num(t.Nominal), true
		case "min":
			return num(t.Min), true
		case "deloot":
			if t.Flags == nil {
				return 0, true
			}
			return t.Flags.Deloot, true
		case "category":
			if t.Category == nil {
				return "", true
			}
			return t.Category.Name, true
		}
		if u, ok := usageOf(field); ok {
			for _, r := range t.Usages {
				if strings.EqualFold(r.Name, u) {
					return true, true
				}
			}
			return false, true
		}
	}
	return nil, false
}

// put writes a value; raw is its JSON ("null": the element goes). block is the
// text of a whole element.
func (m *Mission) put(kind, file, name, field string, raw json.RawMessage, block string) error {
	gone := len(raw) == 0 || string(raw) == "null"
	edit := func(s *source, text string, ok bool, err error) error {
		if err != nil {
			return err
		}
		if ok {
			s.text, s.dirty = text, true
		}
		return nil
	}
	switch kind {
	case kindEvent, kindPlaces:
		s := m.source(kind, file)
		if s == nil {
			return os.ErrNotExist
		}
		if kind == kindPlaces || field == "" {
			if gone {
				text, ok := types.SetEventBlockSrc(s.text, name, "")
				return edit(s, text, ok, nil)
			}
			if kind == kindPlaces {
				var v spot
				if err := json.Unmarshal(raw, &v); err != nil {
					return err
				}
				block = renderPlaces(name, v)
			}
			if text, ok := types.SetEventBlockSrc(s.text, name, block); ok {
				return edit(s, text, true, nil)
			}
			root := "events"
			if kind == kindPlaces {
				root = "eventposdef"
			}
			text, err := types.AddBlockSrc(s.text, root, block)
			return edit(s, text, true, err)
		}
		if field == "children" {
			var kids []kid
			if err := json.Unmarshal(raw, &kids); err != nil {
				return err
			}
			list := make([]types.EventChild, 0, len(kids))
			for _, k := range kids {
				list = append(list, types.EventChild{Type: k.Type, Min: k.Min, Max: k.Max, LootMin: k.LootMin, LootMax: k.LootMax})
			}
			text, ok, err := types.EventChildrenSrc(s.text, name, list)
			return edit(s, text, ok, err)
		}
		var v int
		if err := json.Unmarshal(raw, &v); err != nil {
			return err
		}
		text, ok, err := types.PatchEventSrc(s.text, name, map[string]int{field: v})
		return edit(s, text, ok, err)
	case kindGroup:
		s := m.source(kind, file)
		if s == nil {
			return os.ErrNotExist
		}
		u, _ := usageOf(field)
		text, ok := types.SetGroupUsageSrc(s.text, name, u, string(raw) == "true")
		return edit(s, text, ok, nil)
	case kindType:
		f, t := m.typeIn(file, name)
		if f == nil {
			return os.ErrNotExist
		}
		if field == "" {
			if gone {
				f.doc.Remove(name)
			} else {
				var nt types.Type
				if err := xml.Unmarshal([]byte(block), &nt); err != nil {
					return err
				}
				f.doc.Upsert(nt)
			}
			f.index()
			return nil
		}
		if t == nil {
			return nil
		}
		return setTypeField(f.doc, t, field, raw)
	}
	return fmt.Errorf("unknown change %q", kind)
}

func setTypeField(doc *types.TypesDoc, t *types.Type, field string, raw json.RawMessage) error {
	defer doc.MarkDirty(t.Name)
	if u, ok := usageOf(field); ok {
		on := string(raw) == "true"
		kept := make([]types.NamedRef, 0, len(t.Usages)+1)
		for _, r := range t.Usages {
			if !strings.EqualFold(r.Name, u) {
				kept = append(kept, r)
			}
		}
		if on {
			kept = append(kept, types.NamedRef{Name: u})
		}
		t.Usages = kept
		return nil
	}
	if field == "category" {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return err
		}
		t.Category = nil
		if s != "" {
			t.Category = &types.NamedRef{Name: s}
		}
		return nil
	}
	var v int
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	switch field {
	case "nominal":
		t.Nominal = &v
	case "min":
		t.Min = &v
	case "deloot":
		if t.Flags == nil {
			t.Flags = &types.Flags{CountInMap: 1}
		}
		fl := *t.Flags
		fl.Deloot = v
		t.Flags = &fl
	default:
		return fmt.Errorf("unknown field %q", field)
	}
	return nil
}

// renderPlaces writes an event of cfgeventspawns.xml the way the game does.
func renderPlaces(event string, v spot) string {
	var b strings.Builder
	esc := func(s string) string {
		return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
	}
	fmt.Fprintf(&b, "    <event name=\"%s\">\n", esc(event))
	if z := v.Zone; z != nil {
		b.WriteString("        <zone")
		for _, a := range []struct {
			k string
			v *int
		}{{"smin", z.Smin}, {"smax", z.Smax}, {"dmin", z.Dmin}, {"dmax", z.Dmax}, {"r", z.R}} {
			if a.v != nil {
				fmt.Fprintf(&b, " %s=\"%d\"", a.k, *a.v)
			}
		}
		b.WriteString("/>\n")
	}
	for _, p := range v.Pos {
		fmt.Fprintf(&b, "        <pos x=\"%f\" z=\"%f\" a=\"%f\"", p.X, p.Z, p.A)
		if p.Y != nil {
			fmt.Fprintf(&b, " y=\"%f\"", *p.Y)
		}
		if p.Group != "" {
			fmt.Fprintf(&b, " group=\"%s\"", esc(p.Group))
		}
		for _, a := range p.Extra {
			fmt.Fprintf(&b, " %s=\"%s\"", a.Name.Local, esc(a.Value))
		}
		b.WriteString("/>\n")
	}
	b.WriteString("    </event>\n")
	return b.String()
}
