// Copyright (c) 2026 Aristarh Ucolov.
//
// What a holiday can bring to this mission, and the values that takes.
package season

import (
	"encoding/xml"
	"fmt"
	"strings"

	"dayzmanager/internal/types"
)

// Why a map cannot have a part of a holiday.
const (
	NoEvent  = "event"  // its events file does not know the event
	NoPlaces = "places" // there is nowhere to put it
	NoZones  = "zones"  // no infected of this kind live on the map
	NoThings = "things" // the mission has no types file to put them in
)

// PartPlan is one part of a holiday on this map.
type PartPlan struct {
	ID     string `json:"id"`
	Reason string `json:"reason,omitempty"` // why not; "" – it can be had
	Count  int    `json:"count"`            // places on the map, or things
	Once   int    `json:"once,omitempty"`   // how many of the places are taken at a time
	Kinds  int    `json:"kinds,omitempty"`  // different things
	Event  string `json:"event,omitempty"`
	// Picked: the map had no places and the panel chose them.
	Picked bool `json:"picked,omitempty"`
	// Instead: the event whose places it borrows and which rests meanwhile.
	Instead string `json:"instead,omitempty"`

	targets []target
}

// Plan works out a holiday for this mission. percent is the amount of things.
// Parts the admin left out are in it too, so that the page can say what they
// would bring; Wanted.Add leaves them aside.
func (m *Mission) Plan(s *Season, percent int) []PartPlan {
	out := make([]PartPlan, 0, len(s.Parts))
	for _, p := range s.Parts {
		pp := PartPlan{ID: p.ID, Event: p.Event}
		switch {
		case p.Event != "":
			m.planEvent(p, &pp)
		case p.Deer:
			m.planDeer(&pp)
		case p.Goats:
			m.planGoats(&pp)
		default:
			m.planItems(p.Items, percent, &pp)
		}
		out = append(out, pp)
	}
	return out
}

// Wanted collects the values of all the holidays that are on.
type Wanted struct {
	list []target
	at   map[string]int
}

// Add takes in the chosen parts of a plan. Two holidays can ask for the same
// thing: it gets the larger number.
func (w *Wanted) Add(plan []PartPlan, off []string) {
	if w.at == nil {
		w.at = map[string]int{}
	}
	for _, p := range plan {
		if p.Reason != "" || hasFold(off, p.ID) {
			continue
		}
		for _, t := range p.targets {
			i, ok := w.at[t.key()]
			if !ok {
				w.at[t.key()] = len(w.list)
				w.list = append(w.list, t)
				continue
			}
			a, isA := w.list[i].Set.(int)
			if b, isB := t.Set.(int); isA && isB && b > a {
				w.list[i].Set = b
			}
		}
	}
}

// List is what Sync takes.
func (w *Wanted) List() []target { return w.list }

func (p *PartPlan) add(t target) { p.targets = append(p.targets, t) }

// planEvent switches an event on. A map without its own places gets them: the
// sleighs come down where helicopters crash (those rest meanwhile, as in the
// game's own New Year on Nasdara), the trees go up in the middle of towns.
func (m *Mission) planEvent(p Part, pp *PartPlan) {
	e, file := m.event(p.Event)
	if p.Zones {
		if e == nil {
			pp.Reason = NoEvent
			return
		}
		if pp.Count = strings.Count(m.infected, `name="`+p.Event+`"`); pp.Count == 0 {
			pp.Reason = NoZones
			return
		}
		pp.add(target{Kind: kindEvent, File: file, Name: p.Event, Field: "active", Set: 1})
		return
	}
	if m.places == nil {
		pp.Reason = NoPlaces
		return
	}

	places := 0
	if sp := m.spawn(p.Event); sp != nil {
		places = len(sp.Pos)
	}
	if places == 0 {
		v, instead := m.placesFor(p.Event)
		if places = len(v.Pos); places == 0 {
			if pp.Reason = NoPlaces; e == nil && p.Event != "StaticChristmasTree" && p.Event != "StaticSantaCrash" {
				pp.Reason = NoEvent
			}
			return
		}
		pp.add(target{Kind: kindPlaces, File: m.places.rel, Name: p.Event, Set: v})
		pp.Picked, pp.Instead = instead == "", instead
		if instead != "" {
			if ie, ifile := m.event(instead); ie != nil {
				pp.add(target{Kind: kindEvent, File: ifile, Name: instead, Field: "active", Set: 0})
			}
		}
	}
	pp.Count = places

	class := ""
	if e == nil {
		// The mission does not know the event: it gets a definition.
		block := m.newEvent(p.Event, places)
		if block == "" {
			pp.Reason, pp.targets = NoEvent, nil
			return
		}
		class = m.treeClass()
		if p.Event == "StaticSantaCrash" {
			class, pp.Once = sleigh, min(sleighs, places)
		}
		pp.add(target{Kind: kindEvent, File: m.events[0].rel, Name: p.Event, Set: flat(block), block: block})
	} else {
		if e.Children != nil && len(e.Children.Child) > 0 {
			class = e.Children.Child[0].Type
		}
		if n := num(e.Nominal); n > 0 && n < places && p.Event != "StaticChristmasTree" {
			pp.Once = n
		}
		// Every place gets its tree: some maps ship numbers that would leave
		// most of them empty.
		if p.Event == "StaticChristmasTree" {
			if num(e.Nominal) != places {
				pp.add(target{Kind: kindEvent, File: file, Name: p.Event, Field: "nominal", Set: places})
			}
			if kids := kidsOf(e); len(kids) == 1 && kids[0].Max != places {
				kids[0].Min, kids[0].Max = places, places
				pp.add(target{Kind: kindEvent, File: file, Name: p.Event, Field: "children", Set: kids})
			}
		}
		pp.add(target{Kind: kindEvent, File: file, Name: p.Event, Field: "active", Set: 1})
	}
	for _, w := range p.With {
		if we, wf := m.event(w); we != nil {
			pp.add(target{Kind: kindEvent, File: wf, Name: w, Field: "active", Set: 1})
		}
	}
	m.openGroup(class, pp)
}

const (
	sleigh    = "Wreck_SantasSleigh"
	sleighs   = 3 // at a time, as in the game's own missions
	heliCrash = "StaticHeliCrash"
	seasonal  = "SeasonalEvent" // the usage of the holidays' things
)

// treeClass is the tree the map has loot places for.
func (m *Mission) treeClass() string {
	if m.proto != nil {
		for _, c := range []string{"ChristmasTree", "ChristmasTree_Green"} {
			if _, ok := types.GroupUsages(m.proto.text, c); ok {
				return c
			}
		}
	}
	return "ChristmasTree"
}

// openGroup lets the gifts lie at the tree or the sleigh: some maps leave the
// usage they go by out of its loot group.
func (m *Mission) openGroup(class string, pp *PartPlan) {
	if m.proto == nil || class == "" || !m.limits[seasonal] {
		return
	}
	if class != sleigh && !strings.HasPrefix(class, "ChristmasTree") {
		return
	}
	if list, ok := types.GroupUsages(m.proto.text, class); ok && !hasFold(list, seasonal) {
		pp.add(target{Kind: kindGroup, File: m.proto.rel, Name: class, Field: "usage:" + seasonal, Set: true})
	}
}

// placesFor finds places for an event the map has none for; the second result
// is the event they were borrowed from.
func (m *Mission) placesFor(event string) (spot, string) {
	switch event {
	case "StaticSantaCrash":
		if h := m.spawn(heliCrash); h != nil && len(h.Pos) > 0 {
			return spot{h.Zone, h.Pos}, heliCrash
		}
	case "StaticChristmasTree":
		return spot{Pos: m.townPlaces(12)}, ""
	}
	return spot{}, ""
}

// newEvent defines an event for a mission that has none.
func (m *Mission) newEvent(name string, places int) string {
	one := func(v int) *int { return &v }
	e := types.Event{Name: name, Min: one(0), Max: one(0), Restock: one(0), Active: one(1), Limit: "child"}
	e.Children = &struct {
		Child []types.EventChild `xml:"child"`
	}{}
	switch name {
	case "StaticChristmasTree":
		e.Nominal, e.Lifetime, e.Position = one(places), one(43200), "uniform"
		e.Children.Child = []types.EventChild{{Type: m.treeClass(), Min: places, Max: places, LootMin: 8, LootMax: 12}}
	case "StaticSantaCrash":
		e.Nominal, e.Lifetime, e.Position = one(sleighs), one(2100), "fixed"
		e.Children.Child = []types.EventChild{{Type: sleigh, Min: 1, Max: 3, LootMin: 10, LootMax: 15}}
	default:
		return ""
	}
	return types.RenderEvent(&e)
}

// planItems raises the things that have (almost) nothing on the map. A thing
// whose usages no loot place of this map carries would never be found: it gets
// towns and villages.
func (m *Mission) planItems(items []Item, percent int, pp *PartPlan) {
	if len(m.types) == 0 {
		pp.Reason = NoThings
		return
	}
	pp.Kinds = len(items)
	for _, it := range items {
		n := scaled(it.N, percent)
		m.planItem(it, n, pp)
		pp.Count += n
	}
}

func (m *Mission) planItem(it Item, n int, pp *PartPlan) {
	atLeast := (n*7 + 5) / 10
	if atLeast < 1 {
		atLeast = 1
	}
	var file string
	var t *types.Type
	for i := len(m.types) - 1; i >= 0 && t == nil; i-- { // the last definition counts
		if t = m.types[i].idx[strings.ToLower(it.Class)]; t != nil {
			file = m.types[i].rel
		}
	}
	if t == nil {
		block := m.newType(it, n, atLeast)
		var nt types.Type
		if xml.Unmarshal([]byte(block), &nt) != nil {
			return
		}
		pp.add(target{Kind: kindType, File: m.types[0].rel, Name: it.Class, Set: flat(types.RenderType(&nt)), block: block})
		return
	}
	set := func(field string, v interface{}) {
		pp.add(target{Kind: kindType, File: file, Name: t.Name, Field: field, Set: v})
	}
	if num(t.Nominal) < n {
		set("nominal", n)
		if num(t.Min) < atLeast {
			set("min", atLeast)
		}
	}
	// "Only at events" (deloot) would keep it out of the houses.
	if t.Flags != nil && t.Flags.Deloot != 0 {
		set("deloot", 0)
	}
	if t.Category == nil && it.Cat != "" {
		set("category", it.Cat)
	}
	for _, u := range t.Usages {
		if m.usages[u.Name] {
			return
		}
	}
	for _, u := range m.townUsages() {
		set("usage:"+u, true)
	}
}

// townUsages are the usages of ordinary houses this map knows.
func (m *Mission) townUsages() []string {
	var out []string
	for _, u := range []string{"Town", "Village"} {
		if m.usages[u] && (len(m.limits) == 0 || m.limits[u]) {
			out = append(out, u)
		}
	}
	return out
}

func (m *Mission) newType(it Item, n, atLeast int) string {
	var b strings.Builder
	life := 14400
	if it.N == 0 { // an animal: only the events bring it
		n, atLeast, life = 0, 0, 1800
	}
	fmt.Fprintf(&b, "<type name=\"%s\">\n<nominal>%d</nominal>\n<lifetime>%d</lifetime>\n<restock>0</restock>\n<min>%d</min>\n<quantmin>-1</quantmin>\n<quantmax>-1</quantmax>\n<cost>100</cost>\n", it.Class, n, life, atLeast)
	b.WriteString("<flags count_in_cargo=\"0\" count_in_hoarder=\"0\" count_in_map=\"1\" count_in_player=\"0\" crafted=\"0\" deloot=\"0\"/>\n")
	if it.Cat != "" {
		fmt.Fprintf(&b, "<category name=\"%s\"/>\n", it.Cat)
	}
	if it.N > 0 {
		for _, u := range m.townUsages() {
			fmt.Fprintf(&b, "<usage name=\"%s\"/>\n", u)
		}
	}
	b.WriteString("</type>\n")
	return b.String()
}

// knownAnimal gives an animal an entry in types.xml when the mission has none.
func (m *Mission) knownAnimal(class string, pp *PartPlan) {
	for _, f := range m.types {
		if f.idx[strings.ToLower(class)] != nil {
			return
		}
	}
	if len(m.types) > 0 {
		m.planItem(Item{Class: class}, 0, pp)
	}
}

// swapKids changes who an animal event brings; false when it is not on the
// map or nothing would change.
func (m *Mission) swapKids(event string, pp *PartPlan, change func([]kid) []kid) bool {
	e, file := m.event(event)
	if e == nil || (e.Active != nil && *e.Active == 0) || num(e.Nominal) == 0 {
		return false
	}
	was := kidsOf(e)
	now := change(append([]kid(nil), was...))
	if len(was) == 0 || fmt.Sprint(was) == fmt.Sprint(now) {
		return false
	}
	pp.Count += num(e.Nominal)
	pp.add(target{Kind: kindEvent, File: file, Name: event, Field: "children", Set: now})
	return true
}

func (m *Mission) planDeer(pp *PartPlan) {
	const deer, nose = "Animal_RangiferTarandus", "Animal_RangiferTarandus_Xmas"
	withNose := func(kids []kid) []kid {
		for _, k := range kids {
			if k.Type == nose {
				return kids
			}
		}
		return append(kids, kid{Type: nose, Max: 1})
	}
	any := false
	for _, ev := range []string{"AnimalDeer", "AnimalRoeDeer"} {
		any = m.swapKids(ev, pp, func(kids []kid) []kid {
			for i, k := range kids {
				switch k.Type {
				case "Animal_CervusElaphus", "Animal_CapreolusCapreolus":
					kids[i].Type = deer
				case "Animal_CervusElaphusF", "Animal_CapreolusCapreolusF":
					kids[i].Type = deer + "F"
				}
			}
			return withNose(kids)
		}) || any
	}
	any = m.swapKids("AnimalReindeer", pp, withNose) || any
	if !any {
		pp.Reason = NoEvent
		return
	}
	for _, c := range []string{deer, deer + "F", nose} {
		m.knownAnimal(c, pp)
	}
}

func (m *Mission) planGoats(pp *PartPlan) {
	const black, spooky = "Animal_CapraHircus_Black", "Animal_CapraHircus_Spooky"
	if !m.swapKids("AnimalGoat", pp, func([]kid) []kid {
		return []kid{{Type: black, Min: 1, Max: 3}, {Type: spooky, Max: 1}}
	}) {
		pp.Reason = NoEvent
		return
	}
	m.knownAnimal(black, pp)
	m.knownAnimal(spooky, pp)
}
