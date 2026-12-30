// Copyright (c) 2026 Aristarh Ucolov.

package vanilla

import (
	"encoding/xml"
	"math"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	dztypes "dayzmanager/internal/types"
	"dayzmanager/internal/util"
)

// Mission is the economy of a server's mission.
type Mission struct {
	Dir string
	// Files are the texts of the files that things are added to.
	Files Files
	// The names defined in all the files of a kind: a mission can have more
	// than one (cfgeconomycore.xml). Lower case.
	Types, Events, Attachments map[string]bool
	items                      []file // its files of items, in the order the game reads them
}

type file struct{ path, text string }

// Open reads the mission in dir; lists gives the paths of its files of a kind
// ("types", "events", "spawnabletypes") in its folder.
func Open(dir string, lists func(kind string) []string) *Mission {
	m := &Mission{Dir: dir, Files: Files{}, Types: map[string]bool{}, Events: map[string]bool{}, Attachments: map[string]bool{}}
	for _, p := range Paths() {
		if data, err := util.ReadFile(filepath.Join(dir, filepath.FromSlash(p))); err == nil {
			m.Files[p] = string(data)
		}
	}
	names := func(kind, tag string, into map[string]bool) {
		for _, rel := range lists(kind) {
			text, ok := m.Files[rel]
			if !ok {
				data, err := util.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
				if err != nil {
					continue
				}
				text = string(data)
			}
			if kind == Types {
				m.items = append(m.items, file{rel, text})
			}
			for _, n := range namesOf(text, tag) {
				into[strings.ToLower(n)] = true
			}
		}
	}
	names(Types, "type", m.Types)
	names(Events, "event", m.Events)
	names("spawnabletypes", "type", m.Attachments)
	return m
}

var reName = map[string]*regexp.Regexp{
	"type":  regexp.MustCompile(`<type\s+name\s*=\s*"([^"]*)"`),
	"event": regexp.MustCompile(`<event\s+name\s*=\s*"([^"]*)"`),
}

var reComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// namesOf is the quick way to the names alone.
func namesOf(text, tag string) []string {
	var out []string
	for _, m := range reName[tag].FindAllStringSubmatch(reComment.ReplaceAllString(text, ""), -1) {
		out = append(out, m[1])
	}
	return out
}

// Summary is what the names alone tell, without a connection.
type Summary struct {
	From string `json:"from"` // the DayZ version the items are from; "" for a list of its own
	To   string `json:"to"`   // the version of the game
	// What came in between and is not there: the items and the events that
	// appear on the map, and the rest — parts, wrecks, things of other maps.
	Types  int `json:"types"`
	Events int `json:"events"`
	More   int `json:"more"`
}

// Look compares the mission's names with those of f, or with the panel's table
// when f is nil. known, unless nil, tells the classes the server's game files
// have: what came after them would be of no use.
func (m *Mission) Look(world string, own bool, f Files, known func(class string) bool) Summary {
	tab, col := sinceTable(), column(world)
	l := Compare(world, Types, m.Types, nil)
	s := Summary{From: l.From, To: l.To}
	game := -1
	if known != nil {
		if game = tab.from(Types, col, known); game >= 0 {
			s.To = tab.versions[game]
		}
	}
	count := func(kind string, spawns bool) {
		switch {
		case !spawns:
			s.More++
		case kind == Types:
			s.Types++
		default:
			s.Events++
		}
	}
	if f != nil {
		for _, t := range m.Missing(world, own, f) {
			if v, _ := tab.since(t.Kind, t.Name, col); t.New && (game < 0 || v <= game) && (game < 0 || t.Kind == Events || known(t.Name)) {
				count(t.Kind, t.Nominal > 0)
			}
		}
		return s
	}
	for _, n := range l.New {
		if v, spawns := tab.since(Types, n, col); game < 0 || v <= game {
			count(Types, spawns)
		}
	}
	if own {
		for _, n := range Compare(world, Events, m.Events, nil).New {
			if v, spawns := tab.since(Events, n, col); game < 0 || v <= game {
				count(Events, spawns)
			}
		}
	}
	return s
}

// Thing is an entry of Bohemia's files the mission does not have.
type Thing struct {
	Kind  string `json:"kind"` // Types or Events
	Name  string `json:"name"`
	Since string `json:"since,omitempty"` // the DayZ version that brought it, when known
	// New: it came to the game after the mission's file was made. The others
	// were there and somebody took them out.
	New      bool     `json:"new"`
	Category string   `json:"category,omitempty"`
	Nominal  int      `json:"nominal"`
	Min      int      `json:"min"`
	Usage    []string `json:"usage,omitempty"`
	Value    []string `json:"value,omitempty"`
	Places   int      `json:"places,omitempty"` // of an event on the map
	Holds    []string `json:"holds,omitempty"`  // the classes an event brings
	Unknown  bool     `json:"unknown,omitempty"`
}

// Missing lists what the mission lacks next to Bohemia's files v, by name.
func (m *Mission) Missing(world string, own bool, v Files) []Thing {
	out := []Thing{}
	list := func(kind, path, tag string, mine map[string]bool, fill func(t *Thing, text string)) {
		blocks := map[string]string{}
		var names []string
		for _, b := range dztypes.Blocks(v[path], tag) {
			if _, twice := blocks[strings.ToLower(b.Name)]; !twice {
				blocks[strings.ToLower(b.Name)] = b.Text
				names = append(names, b.Name)
			}
		}
		l := Compare(world, kind, mine, names)
		for i, set := range [][]string{l.New, l.Dropped} {
			for _, n := range set {
				t := Thing{Kind: kind, Name: n, Since: Since(world, kind, n), New: i == 0}
				fill(&t, blocks[strings.ToLower(n)])
				out = append(out, t)
			}
		}
	}
	list(Types, "db/types.xml", "type", m.Types, func(t *Thing, text string) {
		var x dztypes.Type
		if xml.Unmarshal([]byte(text), &x) != nil {
			return
		}
		t.Nominal, t.Min = num(x.Nominal), num(x.Min)
		if x.Category != nil {
			t.Category = x.Category.Name
		}
		for _, u := range x.Usages {
			t.Usage = append(t.Usage, u.Name)
		}
		for _, u := range x.Values {
			t.Value = append(t.Value, u.Name)
		}
	})
	if !own {
		return out // somebody else's map: Chernarus' places mean nothing there
	}
	places := blocksOf(v["cfgeventspawns.xml"], "event")
	list(Events, "db/events.xml", "event", m.Events, func(t *Thing, text string) {
		if !reOff.MatchString(text) {
			t.Nominal, t.Min = tagNum(text, "nominal"), tagNum(text, "min")
		}
		t.Holds = children(text)
		t.Places = strings.Count(places[strings.ToLower(t.Name)].Text, "<pos")
	})
	return out
}

func num(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

var reNumber = map[string]*regexp.Regexp{
	"nominal": regexp.MustCompile(`<nominal>\s*(-?\d+)\s*</nominal>`),
	"min":     regexp.MustCompile(`<min>\s*(-?\d+)\s*</min>`),
}

func tagNum(text, tag string) int {
	m := reNumber[tag].FindStringSubmatch(text)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

var (
	reOff       = regexp.MustCompile(`<active>\s*0\s*</active>`) // an event switched off
	reChild     = regexp.MustCompile(`<child\b[^>]*\btype\s*=\s*"([^"]+)"`)
	reSecondary = regexp.MustCompile(`<secondary>\s*([^<\s]+)\s*</secondary>`)
	reGroup     = regexp.MustCompile(`<pos\b[^>]*\bgroup\s*=\s*"([^"]+)"`)
	rePreset    = regexp.MustCompile(`<(cargo|attachments)\b[^>]*\bpreset\s*=\s*"([^"]+)"`)
	reLimit     = regexp.MustCompile(`<(category|usage|value|tag)\s+name\s*=\s*"([^"]+)"`)
	reAmount    = regexp.MustCompile(`<(nominal|min)>\s*(\d+)\s*</(?:nominal|min)>`)
)

func children(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range reChild.FindAllStringSubmatch(text, -1) {
		if !seen[strings.ToLower(m[1])] {
			seen[strings.ToLower(m[1])] = true
			out = append(out, m[1])
		}
	}
	return out
}

// blocksOf are the entries of a tag by their lower-case name; the first of a
// name counts.
func blocksOf(src, tag string) map[string]dztypes.Block {
	out := map[string]dztypes.Block{}
	for _, b := range dztypes.Blocks(src, tag) {
		k := strings.ToLower(b.Name)
		if _, twice := out[k]; !twice {
			out[k] = b
		}
	}
	return out
}

// Scale is how much more of its loot the server has than Bohemia's file: the
// middle of what its amounts are times the original ones, 1 when it is close.
func (m *Mission) Scale(v Files) float64 {
	mine, theirs := amounts(m.Files["db/types.xml"]), amounts(v["db/types.xml"])
	var r []float64
	for k, n := range theirs {
		if n > 0 && mine[k] > 0 {
			r = append(r, float64(mine[k])/float64(n))
		}
	}
	if len(r) < 50 {
		return 1
	}
	sort.Float64s(r)
	mid := math.Round(r[len(r)/2]*4) / 4
	if mid < 0.25 {
		return 0.25
	}
	return math.Min(mid, 10)
}

func amounts(src string) map[string]int {
	out := map[string]int{}
	for k, b := range blocksOf(src, "type") {
		out[k] = tagNum(b.Text, "nominal")
	}
	return out
}

// Choice is what to add. The amounts of the items are multiplied by Scale
// (0 is 1: as many as Bohemia has).
type Choice struct {
	Types  []string `json:"types"`
	Events []string `json:"events"`
	// Abroad are items of other maps that are to appear on this one too.
	Abroad []string `json:"abroad"`
	Scale  float64  `json:"scale"`
}

// Report counts what was added.
type Report struct {
	Types       int      `json:"types"`
	Events      int      `json:"events"`
	Attachments int      `json:"attachments"` // what the items and vehicles carry on them
	Presets     int      `json:"presets"`
	Places      int      `json:"places"`
	Groups      int      `json:"groups"`
	Limits      int      `json:"limits"`
	Abroad      int      `json:"abroad"`
	Files       []string `json:"files"`
	// Items are the added ones by name, with the ones an event brought.
	Items []string `json:"-"`
	// Amounts are what the items of other maps have there (lower case).
	Amounts map[string]dztypes.Amount `json:"-"`
}

// Add works out the mission's files with the choice in them, each with all it
// needs: an item with what is attached to it, an event with its places on the
// map, the objects it is made of and the infected around it. Of what the
// mission has, only the amounts of the items of other maps (maps, as in
// Abroad) are changed. Nothing is written yet.
func (m *Mission) Add(v Files, maps map[string]string, c Choice) (Files, Report, error) {
	var r Report
	add := map[string][]string{} // path → blocks
	scale := c.Scale
	if scale <= 0 {
		scale = 1
	}

	// The items.
	types := blocksOf(v["db/types.xml"], "type")
	done := map[string]bool{}
	classes := []string{}
	times := func(n int, k float64) int { return int(math.Ceil(float64(n)*k - 1e-9)) }
	item := func(name string, k float64) {
		n := strings.ToLower(name)
		b, ok := types[n]
		if !ok || done[n] || m.Types[n] {
			return
		}
		done[n] = true
		text := b.Text
		if k != 1 {
			text = reAmount.ReplaceAllStringFunc(text, func(s string) string {
				p := reAmount.FindStringSubmatch(s)
				x, _ := strconv.Atoi(p[2])
				return "<" + p[1] + ">" + strconv.Itoa(times(x, k)) + "</" + p[1] + ">"
			})
		}
		add["db/types.xml"] = append(add["db/types.xml"], text)
		r.Types++
		r.Items = append(r.Items, b.Name)
		for _, l := range reLimit.FindAllStringSubmatch(text, -1) {
			m.needLimit(add, &r, l[1], l[2])
		}
	}
	for _, name := range c.Types {
		item(name, scale)
		classes = append(classes, name)
	}

	// The items of other maps: added when they are not there at all, then
	// given the amount they have where they are at home.
	amounts := map[string]map[string]dztypes.Amount{} // path → the amounts to set in it
	if len(c.Abroad) > 0 {
		foreign := map[string]Foreign{}
		for _, f := range m.Abroad(v, maps) {
			foreign[strings.ToLower(f.Name)] = f
		}
		r.Amounts = map[string]dztypes.Amount{}
		for _, name := range c.Abroad {
			n := strings.ToLower(name)
			f, ok := foreign[n]
			if _, twice := r.Amounts[n]; !ok || twice {
				continue
			}
			path := f.path
			if path == "" {
				item(name, 1)
				path = "db/types.xml"
			}
			a := dztypes.Amount{Nominal: f.Maps[0].Nominal, Min: f.Maps[0].Min}
			r.Amounts[n] = a
			if amounts[path] == nil {
				amounts[path] = map[string]dztypes.Amount{}
			}
			amounts[path][n] = dztypes.Amount{Nominal: times(a.Nominal, scale), Min: times(a.Min, scale)}
			classes = append(classes, name)
			r.Abroad++
		}
	}

	// The events, and the ones they bring along.
	events, places, groups := blocksOf(v["db/events.xml"], "event"), blocksOf(v["cfgeventspawns.xml"], "event"), blocksOf(v["cfgeventgroups.xml"], "group")
	havePlaces, haveGroups := blocksOf(m.Files["cfgeventspawns.xml"], "event"), blocksOf(m.Files["cfgeventgroups.xml"], "group")
	queue, taken := append([]string{}, c.Events...), map[string]bool{}
	for len(queue) > 0 {
		n := strings.ToLower(queue[0])
		queue = queue[1:]
		b, ok := events[n]
		if !ok || taken[n] || m.Events[n] {
			continue
		}
		taken[n] = true
		add["db/events.xml"] = append(add["db/events.xml"], b.Text)
		r.Events++
		bring := children(b.Text)
		for _, s := range reSecondary.FindAllStringSubmatch(b.Text, -1) {
			queue = append(queue, s[1])
		}
		if p, ok := places[n]; ok {
			if _, have := havePlaces[n]; !have {
				add["cfgeventspawns.xml"] = append(add["cfgeventspawns.xml"], p.Text)
				r.Places += strings.Count(p.Text, "<pos")
				for _, g := range reGroup.FindAllStringSubmatch(p.Text, -1) {
					k := strings.ToLower(g[1])
					gb, known := groups[k]
					if _, have := haveGroups[k]; !known || have {
						continue
					}
					haveGroups[k] = gb
					add["cfgeventgroups.xml"] = append(add["cfgeventgroups.xml"], gb.Text)
					r.Groups++
					bring = append(bring, children(gb.Text)...)
				}
			}
		}
		for _, cl := range bring {
			item(cl, 1)
			classes = append(classes, cl)
		}
	}

	// What they carry on them, and the lists that picks from.
	carries := blocksOf(v["cfgspawnabletypes.xml"], "type")
	presets, havePresets := map[string]map[string]dztypes.Block{}, map[string]map[string]dztypes.Block{}
	for _, tag := range []string{"cargo", "attachments"} {
		presets[tag], havePresets[tag] = blocksOf(v["cfgrandompresets.xml"], tag), blocksOf(m.Files["cfgrandompresets.xml"], tag)
	}
	for _, cl := range classes {
		n := strings.ToLower(cl)
		b, ok := carries[n]
		if !ok || m.Attachments[n] {
			continue
		}
		delete(carries, n)
		add["cfgspawnabletypes.xml"] = append(add["cfgspawnabletypes.xml"], b.Text)
		r.Attachments++
		for _, p := range rePreset.FindAllStringSubmatch(b.Text, -1) {
			k := strings.ToLower(p[2])
			pb, known := presets[p[1]][k]
			if _, have := havePresets[p[1]][k]; !known || have {
				continue
			}
			havePresets[p[1]][k] = pb
			add["cfgrandompresets.xml"] = append(add["cfgrandompresets.xml"], pb.Text)
			r.Presets++
		}
	}

	out := Files{}
	for _, p := range Paths() {
		blocks := add[p]
		if len(blocks) == 0 {
			continue
		}
		src, ok := m.Files[p]
		if !ok || strings.TrimSpace(src) == "" {
			src = "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\n<" + roots[p] + ">\n</" + roots[p] + ">\n"
		}
		var err error
		if p == "cfglimitsdefinition.xml" {
			for _, b := range blocks {
				section, line, _ := strings.Cut(b, "\x00")
				if src, err = dztypes.AddBlockSrc(src, section, line); err != nil {
					return nil, r, fileError(p, err)
				}
			}
		} else {
			var all strings.Builder
			for _, b := range blocks {
				all.WriteString(strings.TrimRight(b, " \t\r\n") + "\n")
			}
			if src, err = dztypes.AddBlockSrc(src, roots[p], all.String()); err != nil {
				return nil, r, fileError(p, err)
			}
		}
		out[p] = src
	}
	for path, set := range amounts {
		src, ok := out[path]
		for _, f := range m.items {
			if !ok && f.path == path {
				src = f.text
			}
		}
		out[path], _ = dztypes.SetAmountsSrc(src, set)
	}
	r.Files = out.paths()
	return out, r, nil
}

// paths are the files by the order of Paths, any others after them.
func (f Files) paths() []string {
	var out, more []string
	known := map[string]bool{}
	for _, p := range Paths() {
		known[p] = true
		if _, ok := f[p]; ok {
			out = append(out, p)
		}
	}
	for p := range f {
		if !known[p] {
			more = append(more, p)
		}
	}
	sort.Strings(more)
	return append(out, more...)
}

// The lists of cfglimitsdefinition.xml by the tag that reads them.
var limitLists = map[string]string{"category": "categories", "usage": "usageflags", "value": "valueflags", "tag": "tags"}

// needLimit puts a category, a place or a tier on the mission's list when an
// item needs one that is not there: the economy drops an item with a word it
// does not know.
func (m *Mission) needLimit(add map[string][]string, r *Report, tag, name string) {
	const p = "cfglimitsdefinition.xml"
	src, ok := m.Files[p]
	if !ok {
		return
	}
	is := func(s string) bool {
		for _, l := range reLimit.FindAllStringSubmatch(s, -1) {
			if l[1] == tag && l[2] == name {
				return true
			}
		}
		return false
	}
	if is(reComment.ReplaceAllString(src, "")) {
		return
	}
	for _, b := range add[p] {
		if is(b) {
			return
		}
	}
	add[p] = append(add[p], limitLists[tag]+"\x00        <"+tag+" name=\""+name+"\"/>\n")
	r.Limits++
}

// AddItems puts Bohemia's own entries of the named items into a types file of
// any kind; the ones it has stay as they are.
func AddItems(src string, v Files, names []string) (string, error) {
	have, all := map[string]bool{}, strings.Builder{}
	for _, n := range namesOf(src, "type") {
		have[strings.ToLower(n)] = true
	}
	theirs := blocksOf(v["db/types.xml"], "type")
	for _, n := range names {
		k := strings.ToLower(n)
		if b, ok := theirs[k]; ok && !have[k] {
			have[k] = true
			all.WriteString(strings.TrimRight(b.Text, " \t\r\n") + "\n")
		}
	}
	if all.Len() == 0 {
		return src, nil
	}
	return dztypes.AddBlockSrc(src, "types", all.String())
}

type fileErr struct {
	path string
	err  error
}

func fileError(p string, err error) error { return &fileErr{p, err} }
func (e *fileErr) Error() string          { return e.path + ": " + e.err.Error() }
func (e *fileErr) Unwrap() error          { return e.err }

// Write puts the new texts into the mission, each file backed up first. The
// lists that others read from go first: a write that fails half way leaves
// nothing that asks for what is not there.
func (m *Mission) Write(f Files) error {
	paths := f.paths()
	for i := len(paths) - 1; i >= 0; i-- {
		if err := dztypes.WriteSource(filepath.Join(m.Dir, filepath.FromSlash(paths[i])), f[paths[i]]); err != nil {
			return err
		}
	}
	return nil
}
