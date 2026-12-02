// Copyright (c) 2026 Aristarh Ucolov.
//
// Content checks: value combinations that are syntactically fine but that DayZ
// either clamps, warns about in the CE log, or silently ignores.
//
// Every check here was measured against the three shipped vanilla missions
// before being added. A check that fires on a stock server teaches admins to
// ignore the page, so anything with false positives on vanilla was left out —
// see the guards on `nominal > 0` and `max > 0`, which are the difference
// between 0 hits and hundreds.
package validator

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	dztypes "dayzmanager/internal/types"
)

// ceFileTypes are the values DayZ accepts for <file type="…"> in
// cfgeconomycore.xml. Anything else means the file is loaded as the wrong kind
// or not at all.
var ceFileTypes = map[string]bool{
	"types": true, "spawnabletypes": true, "events": true, "economy": true,
	"globals": true, "messages": true, "randompresets": true,
}

// checkTypeSanity flags numeric combinations that make an entry behave in a way
// the admin did not intend.
func checkTypeSanity(path string, t *dztypes.Type) []Issue {
	var out []Issue
	// args are the message's placeholders besides the type's name.
	add := func(sev Severity, code, fix string, args map[string]string, format string, a ...interface{}) {
		args["name"] = t.Name
		out = append(out, Issue{File: path, Severity: sev, Code: code, Fix: fix, Args: args,
			Message: fmt.Sprintf("type %q: "+format, append([]interface{}{t.Name}, a...)...)})
	}

	if strings.TrimSpace(t.Name) == "" {
		return []Issue{{File: path, Severity: SevError, Code: "types.emptyName",
			Message: "a <type> has an empty name attribute — DayZ ignores the whole entry"}}
	}

	// min > nominal. The `nominal > 0` guard is essential: hundreds of vanilla
	// non-CE entries legitimately carry nominal=0 with min=1.
	if t.Nominal != nil && *t.Nominal > 0 && t.Min != nil && *t.Min > *t.Nominal {
		add(SevWarning, "types.minNominal", "types.minNominal", A("min", *t.Min, "nominal", *t.Nominal),
			"min (%d) is greater than nominal (%d) — DayZ clamps to nominal and logs a CE warning", *t.Min, *t.Nominal)
	}

	// lifetime 0 with a real nominal: the item despawns as it spawns. Without
	// the nominal guard this fires on every static wreck in vanilla.
	if t.Nominal != nil && *t.Nominal > 0 && t.Lifetime != nil && *t.Lifetime <= 0 {
		add(SevError, "types.lifetimeZero", "", A("lifetime", *t.Lifetime, "nominal", *t.Nominal),
			"lifetime = %d with nominal = %d — the item despawns the instant it spawns", *t.Lifetime, *t.Nominal)
	}

	if t.Restock != nil && *t.Restock < 0 {
		add(SevWarning, "types.restockNeg", "types.restockNeg", A("restock", *t.Restock), "restock = %d is negative", *t.Restock)
	}

	// quantmin/quantmax are percentages, or -1 to disable. Writing absolute
	// round counts here is a very common mistake.
	if t.QuantMin != nil && t.QuantMax != nil &&
		*t.QuantMin != -1 && *t.QuantMax != -1 && *t.QuantMin > *t.QuantMax {
		add(SevError, "types.quantOrder", "types.quantOrder", A("min", *t.QuantMin, "max", *t.QuantMax),
			"quantmin (%d) is greater than quantmax (%d) — the item spawns with an undefined fill level", *t.QuantMin, *t.QuantMax)
	}
	for _, q := range []struct {
		name string
		v    *int
	}{{"quantmin", t.QuantMin}, {"quantmax", t.QuantMax}} {
		if q.v != nil && *q.v != -1 && (*q.v < 0 || *q.v > 100) {
			add(SevError, "types.quantRange", "types.quantRange", A("field", q.name, "value", *q.v),
				"%s = %d is out of range — it is a percentage: use -1 (disabled) or 0..100", q.name, *q.v)
		}
	}
	return out
}

// unknownAgg collects unknown category/usage/value/tag references and reports
// each distinct name once. A mod that misspells one usage across 400 types used
// to produce 400 identical warnings, which buries everything else.
type unknownAgg struct {
	// kind -> file -> lowercase name -> {original, count, firstType}
	seen map[string]map[string]map[string]*unknownRef
}

type unknownRef struct {
	orig      string
	count     int
	firstType string
}

func newUnknownAgg() *unknownAgg {
	return &unknownAgg{seen: map[string]map[string]map[string]*unknownRef{}}
}

func (u *unknownAgg) note(kind, file, name, typeName string) {
	byFile := u.seen[kind]
	if byFile == nil {
		byFile = map[string]map[string]*unknownRef{}
		u.seen[kind] = byFile
	}
	byName := byFile[file]
	if byName == nil {
		byName = map[string]*unknownRef{}
		byFile[file] = byName
	}
	key := strings.ToLower(name)
	if r := byName[key]; r != nil {
		r.count++
		return
	}
	byName[key] = &unknownRef{orig: name, count: 1, firstType: typeName}
}

// collect records every reference in t that is not in the whitelist.
func (u *unknownAgg) collect(file string, t *dztypes.Type, l *limits) {
	if l == nil || !l.loaded {
		return
	}
	if t.Category != nil && t.Category.Name != "" && !l.categories[strings.ToLower(t.Category.Name)] {
		u.note("category", file, t.Category.Name, t.Name)
	}
	scan := func(set map[string]bool, kind string, refs []dztypes.NamedRef) {
		for _, r := range refs {
			if r.Name != "" && !set[strings.ToLower(r.Name)] {
				u.note(kind, file, r.Name, t.Name)
			}
		}
	}
	scan(l.usages, "usage", t.Usages)
	scan(l.values, "value", t.Values)
	scan(l.tags, "tag", t.Tags)
}

func (u *unknownAgg) issues() []Issue {
	var out []Issue
	for _, kind := range []string{"category", "usage", "value", "tag"} {
		byFile := u.seen[kind]
		files := make([]string, 0, len(byFile))
		for f := range byFile {
			files = append(files, f)
		}
		sort.Strings(files)
		for _, f := range files {
			byName := byFile[f]
			names := make([]string, 0, len(byName))
			for k := range byName {
				names = append(names, k)
			}
			sort.Strings(names)
			for _, k := range names {
				r := byName[k]
				msg := fmt.Sprintf("unknown %s %q — not in cfglimitsdefinition.xml, so DayZ drops it (used by type %q)",
					kind, r.orig, r.firstType)
				key := ""
				if r.count > 1 {
					msg = fmt.Sprintf("unknown %s %q — not in cfglimitsdefinition.xml, so DayZ drops it (used by %d types, first: %q)",
						kind, r.orig, r.count, r.firstType)
					key = "types.unknownFlagMany"
				}
				out = append(out, Issue{File: f, Severity: SevWarning, Code: "types.unknownFlag", Fix: "types.unknownFlag", Message: msg,
					Key: key, Args: A("kind", kind, "name", r.orig, "type", r.firstType, "n", r.count)})
			}
		}
	}
	return out
}

// missionEventsFiles lists db/events.xml and every events file the mission
// registers in cfgeconomycore.xml (mods keep their events there).
func missionEventsFiles(missionDir string) []string {
	out := []string{filepath.Join(missionDir, "db", "events.xml")}
	refs, err := dztypes.ListEconomyCE(filepath.Join(missionDir, "cfgeconomycore.xml"))
	if err != nil {
		return out
	}
	seen := map[string]bool{strings.ToLower(out[0]): true}
	for _, r := range refs {
		if !strings.EqualFold(r.Type, "events") {
			continue
		}
		p := filepath.Join(missionDir, filepath.FromSlash(r.Folder), r.Name)
		if rel, err := filepath.Rel(missionDir, p); err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		if !seen[strings.ToLower(p)] {
			seen[strings.ToLower(p)] = true
			out = append(out, p)
		}
	}
	return out
}

// missionEventNames is every event the mission defines, in any events file.
// ok is false when db/events.xml itself cannot be read — then nothing may be
// judged an orphan.
func missionEventNames(missionDir string) (map[string]bool, bool) {
	names := map[string]bool{}
	for i, p := range missionEventsFiles(missionDir) {
		doc, err := dztypes.LoadEvents(p)
		if err != nil {
			// A registered file that exists but does not parse may define the
			// events whose points look orphaned — judge nothing then.
			if i == 0 || !os.IsNotExist(err) {
				return nil, false
			}
			continue
		}
		for _, e := range doc.Events {
			names[strings.ToLower(e.Name)] = true
		}
	}
	return names, true
}

// checkEvents validates the mission's events files and the spawn positions
// that reference them.
func checkEvents(missionDir string) []Issue {
	return checkEventsWith(Options{}, missionDir)
}

// checkEventsWith is checkEvents knowing the server's mods: an event a mod
// defines in a file of its own (not registered in cfgeconomycore.xml) is
// named, not taken for a leftover.
func checkEventsWith(o Options, missionDir string) []Issue {
	var out []Issue
	for _, p := range missionEventsFiles(missionDir) {
		out = append(out, checkEventsFile(p)...)
	}
	// Spawn positions for an event that no longer exists are dead config — the
	// classic result of renaming an event and forgetting this file. Only this
	// direction is checked: plenty of events legitimately have no positions.
	// Events of every registered file count (mods define theirs there). An
	// entry without positions (vanilla ships <event name="VehicleTransitBus"/>)
	// is nothing at all.
	if known, ok := missionEventNames(missionDir); ok {
		spawnsPath := filepath.Join(missionDir, "cfgeventspawns.xml")
		var inMods map[string]string
		for _, e := range eventSpawnEntries(spawnsPath) {
			if e.positions == 0 || known[strings.ToLower(e.name)] {
				continue
			}
			if inMods == nil {
				inMods = modEventFiles(o)
			}
			if file := inMods[strings.ToLower(e.name)]; file != "" {
				out = append(out, Issue{File: spawnsPath, Severity: SevInfo, Code: "eventspawns.modEvent",
					Message: fmt.Sprintf("event %q has spawn points; a mod defines it in %s, which cfgeconomycore.xml does not load — register that file for the event to spawn", e.name, file),
					Args:    A("event", e.name, "file", file)})
				continue
			}
			out = append(out, Issue{File: spawnsPath, Severity: SevWarning, Code: "eventspawns.orphan", Fix: "eventspawns.orphan",
				Message: fmt.Sprintf("spawn positions are defined for event %q, which is not in any events file — they are ignored", e.name),
				Args:    A("event", e.name)})
		}
	}
	return out
}

type spawnEntry struct {
	name      string
	positions int
}

// eventSpawnEntries lists cfgeventspawns.xml's events with how many
// positions each has.
func eventSpawnEntries(path string) []spawnEntry {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var doc struct {
		Events []struct {
			Name string     `xml:"name,attr"`
			Pos  []struct{} `xml:"pos"`
		} `xml:"event"`
	}
	if xml.Unmarshal(data, &doc) != nil {
		return nil
	}
	out := make([]spawnEntry, 0, len(doc.Events))
	for _, e := range doc.Events {
		if e.Name != "" {
			out = append(out, spawnEntry{e.Name, len(e.Pos)})
		}
	}
	return out
}

// modEventFiles maps the events the server's mods define in XML files of
// their own (lower-case name → "@Mod/path/file.xml"). Mods ship them for the
// admin to register; only small XML files are read.
func modEventFiles(o Options) map[string]string {
	out := map[string]string{}
	if o.ServerDir == "" {
		return out
	}
	reEv := regexp.MustCompile(`<event\s+name="([^"]+)"`)
	for _, m := range o.activeMods() {
		root := o.modDir(m)
		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if rel, _ := filepath.Rel(root, p); strings.Count(rel, string(filepath.Separator)) >= 4 {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.EqualFold(filepath.Ext(p), ".xml") {
				return nil
			}
			if info, err := d.Info(); err != nil || info.Size() > 4<<20 {
				return nil
			}
			data, err := os.ReadFile(p)
			if err != nil || !strings.Contains(string(data), "<events") {
				return nil
			}
			rel, _ := filepath.Rel(o.ServerDir, p)
			for _, mm := range reEv.FindAllStringSubmatch(string(data), -1) {
				k := strings.ToLower(mm[1])
				if _, ok := out[k]; !ok {
					out[k] = filepath.ToSlash(rel)
				}
			}
			return nil
		})
	}
	return out
}

// checkEventsFile validates one events file.
func checkEventsFile(eventsPath string) []Issue {
	doc, err := dztypes.LoadEvents(eventsPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return []Issue{{File: eventsPath, Severity: SevError, Code: "events.parse",
			Message: fmt.Sprintf("cannot parse %s: %v", filepath.Base(eventsPath), err), Args: A("file", filepath.Base(eventsPath), "err", err)}}
	}

	var out []Issue
	seen := map[string]bool{}
	for i := range doc.Events {
		e := &doc.Events[i]
		key := strings.ToLower(e.Name)
		if seen[key] {
			out = append(out, Issue{File: eventsPath, Severity: SevError, Code: "events.duplicate", Fix: "events.duplicate",
				Message: fmt.Sprintf("duplicate event %q — DayZ keeps only one of them", e.Name), Args: A("event", e.Name)})
		}
		seen[key] = true

		// max="0" means unlimited, which is why vanilla ambient events read
		// min="100" max="0" — comparing without this guard is all noise.
		if e.Min != nil && e.Max != nil && *e.Max > 0 && *e.Min > *e.Max {
			out = append(out, Issue{File: eventsPath, Severity: SevWarning, Code: "events.minMax",
				Message: fmt.Sprintf("event %q: min (%d) is greater than max (%d)", e.Name, *e.Min, *e.Max),
				Args:    A("event", e.Name, "min", *e.Min, "max", *e.Max)})
		}
		// Deliberately NOT checked: active=0 with a nominal set. That fires 8
		// to 16 times on every stock mission — BI keeps seasonal events
		// (Christmas tree, Santa crash, spooky infected) fully configured but
		// switched off, which is exactly how admins use it too.
		if e.Children != nil {
			for _, c := range e.Children.Child {
				if c.Max > 0 && c.Min > c.Max {
					out = append(out, Issue{File: eventsPath, Severity: SevWarning, Code: "events.minMax",
						Message: fmt.Sprintf("event %q child %q: min (%d) is greater than max (%d)", e.Name, c.Type, c.Min, c.Max),
						Key:     "events.minMaxChild", Args: A("event", e.Name, "child", c.Type, "min", c.Min, "max", c.Max)})
				}
			}
		}
	}

	return out
}

// checkEventSpawnBounds flags cfgeventspawns.xml positions whose coordinates
// fall outside any real DayZ map — negative, or far past the largest shipped
// world. Those are almost always a typo: DayZ clamps or ignores them, so the
// event silently never spawns there. The 20000 ceiling clears every official
// world (all ≤ 15360) with headroom, so this never fires on a stock mission.
func checkEventSpawnBounds(spawnsPath string, worldSize float64) []Issue {
	data, err := os.ReadFile(spawnsPath)
	if err != nil {
		return nil
	}
	var doc struct {
		Events []struct {
			Name string `xml:"name,attr"`
			Pos  []struct {
				X float64 `xml:"x,attr"`
				Z float64 `xml:"z,attr"`
			} `xml:"pos"`
		} `xml:"event"`
	}
	if xml.Unmarshal(data, &doc) != nil {
		return nil
	}
	maxCoord := boundsLimit(worldSize)
	var out []Issue
	for _, e := range doc.Events {
		bad := 0
		for _, p := range e.Pos {
			if p.X < 0 || p.Z < 0 || p.X > maxCoord || p.Z > maxCoord {
				bad++
			}
		}
		if bad > 0 {
			suffix := ""
			if bad != 1 {
				suffix = "s"
			}
			out = append(out, Issue{File: spawnsPath, Severity: SevWarning, Code: "eventspawns.bounds", Fix: "eventspawns.bounds",
				Message: fmt.Sprintf("event %q has %d spawn position%s outside the map (x/z beyond 0..%.0f) — likely a typo; DayZ ignores or clamps them", e.Name, bad, suffix, maxCoord),
				Args:    A("event", e.Name, "n", bad, "max", fmt.Sprintf("%.0f", maxCoord))})
		}
	}
	return out
}

// eventSpawnNames lists the event names cfgeventspawns.xml defines positions
// for. Returns nothing if the file is absent or unreadable — a missing file is
// not an error worth two reports.
func eventSpawnNames(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var doc struct {
		Events []struct {
			Name string `xml:"name,attr"`
		} `xml:"event"`
	}
	if xml.Unmarshal(data, &doc) != nil {
		return nil
	}
	out := make([]string, 0, len(doc.Events))
	for _, e := range doc.Events {
		if e.Name != "" {
			out = append(out, e.Name)
		}
	}
	return out
}

// checkSpawnable validates cfgspawnabletypes.xml against cfgrandompresets.xml.
//
// Deliberately NOT checked here: whether the class names exist in types.xml.
// Measured on vanilla, that produces ~17 hits per mission for items that only
// spawn from events, plus every attachment (attachments correctly have no
// types.xml entry). The attachments editor already flags unknown classes
// inline, which is the right place for a hint that needs context.
func checkSpawnable(missionDir string) []Issue {
	path := filepath.Join(missionDir, "cfgspawnabletypes.xml")
	sts, err := dztypes.LoadSpawnable(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return []Issue{{File: path, Severity: SevError, Code: "spawnable.parse",
			Message: fmt.Sprintf("cannot parse cfgspawnabletypes.xml: %v", err), Args: A("err", err)}}
	}

	presets := presetNames(filepath.Join(missionDir, "cfgrandompresets.xml"))
	var out []Issue
	seen := map[string]bool{}
	for i := range sts {
		st := &sts[i]
		key := strings.ToLower(st.Name)
		if seen[key] {
			out = append(out, Issue{File: path, Severity: SevWarning, Code: "spawnable.duplicate", Fix: "spawnable.duplicate",
				Message: fmt.Sprintf("duplicate entry for %q — DayZ keeps only one of them", st.Name), Args: A("name", st.Name)})
		}
		seen[key] = true

		if len(presets) == 0 {
			continue // no presets file: nothing to check against
		}
		for _, g := range append(append([]dztypes.SpawnGroup{}, st.Attachments...), st.Cargo...) {
			if g.Preset != "" && !presets[strings.ToLower(g.Preset)] {
				out = append(out, Issue{File: path, Severity: SevError, Code: "spawnable.preset", Fix: "spawnable.preset",
					Message: fmt.Sprintf("%q references preset %q, which is not defined in cfgrandompresets.xml — the slot spawns nothing", st.Name, g.Preset),
					Args:    A("name", st.Name, "preset", g.Preset)})
			}
		}
	}
	return out
}

func presetNames(path string) map[string]bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var doc struct {
		Cargo []struct {
			Name string `xml:"name,attr"`
		} `xml:"cargo"`
		Attachments []struct {
			Name string `xml:"name,attr"`
		} `xml:"attachments"`
	}
	if xml.Unmarshal(data, &doc) != nil {
		return nil
	}
	out := map[string]bool{}
	for _, c := range doc.Cargo {
		out[strings.ToLower(c.Name)] = true
	}
	for _, a := range doc.Attachments {
		out[strings.ToLower(a.Name)] = true
	}
	return out
}
