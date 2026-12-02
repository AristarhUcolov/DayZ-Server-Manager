// Copyright (c) 2026 Aristarh Ucolov.
//
// Everything that gets into the server twice — and the repair for each kind.
//
//   - ce.duplicate        the same file registered twice in cfgeconomycore.xml:
//     DayZ loads it twice, so every item in it is doubled.
//   - types.copy          a types file that is a copy of another one ("X - Copy.xml",
//     a copied types.xml in moded_types): every item doubled.
//   - types.crossdup      one item in two types files: the file the economy loads
//     first keeps it (types.xml before any custom file).
//   - events.duplicate /  one event twice in a file, or in two events files: the
//     events.crossdup     first stays.
//   - eventspawns.duplicate / .samePos  one event listed twice in cfgeventspawns.xml
//     (its points are merged into the first), the same point
//     twice in one event (the copy is dropped).
//   - presets.duplicate   one cargo/attachments preset twice in cfgrandompresets.xml.
//   - cfg.duplicateKey    one setting twice in serverDZ.cfg: the last value is
//     the one the game uses, so the earlier lines go.
//
// "First loaded wins" is the same rule the older repairs follow (types.xml over
// a custom copy, the first of two entries in one file): the loot never depends
// on which copy DayZ happens to pick. Every repaired file is backed up first.
package validator

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	dztypes "dayzmanager/internal/types"
	"dayzmanager/internal/util"
)

// ecoEntry is one file of a kind the economy loads, in load order.
type ecoEntry struct {
	path, rel string // absolute; mission-relative with forward slashes
	vanilla   bool   // loaded without a cfgeconomycore.xml entry
	loaded    bool   // false: an unregistered moded_types file (listed last)
}

// vanillaCE are the files of a kind the economy loads on its own.
var vanillaCE = map[string]string{"types": "db/types.xml", "events": "db/events.xml"}

// economyFiles lists the mission's files of one kind in the order the economy
// loads them: the vanilla file, then cfgeconomycore.xml's entries in order (a
// repeated entry once — that is ce.duplicate's business), then, for types, the
// moded_types files nobody registered.
func economyFiles(missionDir, kind string) []ecoEntry {
	var out []ecoEntry
	seen := map[string]bool{}
	add := func(rel string, vanilla, loaded bool) {
		rel = path.Clean(strings.ReplaceAll(rel, `\`, "/"))
		if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") || path.IsAbs(rel) || strings.Contains(rel, ":") {
			return
		}
		k := strings.ToLower(rel)
		if seen[k] {
			return
		}
		seen[k] = true
		out = append(out, ecoEntry{path: filepath.Join(missionDir, filepath.FromSlash(rel)), rel: rel, vanilla: vanilla, loaded: loaded})
	}
	if v := vanillaCE[kind]; v != "" {
		add(v, true, true)
	}
	if refs, err := dztypes.ListEconomyCE(filepath.Join(missionDir, "cfgeconomycore.xml")); err == nil {
		for _, r := range refs {
			if strings.EqualFold(r.Type, kind) {
				add(r.Folder+"/"+r.Name, false, true)
			}
		}
	}
	if kind == "types" {
		if entries, err := os.ReadDir(filepath.Join(missionDir, dztypes.ModedFolder)); err == nil {
			for _, e := range entries {
				if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".xml") {
					add(dztypes.ModedFolder+"/"+e.Name(), false, false)
				}
			}
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Block removal: <tag name="X">…</tag> entries, comments kept as they are.

// blockRe matches one live <tag … name="…" …>…</tag> (or self-closing) entry
// with its indentation and line end; group 1 is the name, which need not be
// the first attribute (vanilla writes <cargo chance="0.16" name="…">).
func blockRe(tag string) *regexp.Regexp {
	attr := `(?:\s+[\w.:-]+\s*=\s*"[^"]*")`
	return regexp.MustCompile(`(?s)[ \t]*<` + tag + attr + `*?\s+name\s*=\s*"([^"]*)"` + attr + `*\s*(?:/>|>.*?</` + tag + `\s*>)[ \t]*\r?\n?`)
}

var (
	reEventBlock = blockRe("event")
	rePresetRe   = map[string]*regexp.Regexp{"cargo": blockRe("cargo"), "attachments": blockRe("attachments")}
)

// dropBlocks removes the entries drop says go (it sees each name in file
// order) and returns the new text and the names removed.
func dropBlocks(src string, re *regexp.Regexp, drop func(name string) bool) (string, []string) {
	masked := maskXMLComments(src)
	locs := re.FindAllStringSubmatchIndex(masked, -1)
	type span struct{ s, e int }
	var rm []span
	var names []string
	for _, m := range locs {
		name := src[m[2]:m[3]]
		if drop(name) {
			rm = append(rm, span{m[0], m[1]})
			names = append(names, name)
		}
	}
	for i := len(rm) - 1; i >= 0; i-- {
		src = src[:rm[i].s] + src[rm[i].e:]
	}
	return src, names
}

// rewrite backs a file up and writes it.
func rewrite(p, src string) error {
	if err := util.BackupBeforeWrite(p); err != nil {
		return err
	}
	return writeAtomic(p, []byte(src))
}

func uniqSorted(names []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range names {
		if !seen[strings.ToLower(n)] {
			seen[strings.ToLower(n)] = true
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

func joinFew(names []string, n int) string {
	if len(names) <= n {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:n], ", ") + fmt.Sprintf(" … (+%d)", len(names)-n)
}

// ---------------------------------------------------------------------------
// ce.duplicate — one file registered twice.

// ceRepeats lists the <file> tags of cfgeconomycore.xml that repeat an earlier
// one (same folder and name): their byte spans and folder/name.
func ceRepeats(src string) (spans [][2]int, files []string) {
	masked := maskXMLComments(src)
	seen := map[string]bool{}
	for _, blk := range reCEBlock.FindAllStringSubmatchIndex(masked, -1) {
		folder := masked[blk[4]:blk[5]]
		innerStart, innerEnd := blk[6], blk[7]
		for _, fl := range reCEFile.FindAllStringIndex(masked[innerStart:innerEnd], -1) {
			s, e := innerStart+fl[0], innerStart+fl[1]
			name, _ := ceFileAttrs(src[s:e])
			if name == "" {
				continue
			}
			key := strings.ToLower(path.Clean(strings.ReplaceAll(folder+"/"+name, `\`, "/")))
			if seen[key] {
				// The whole line when the tag is alone on it.
				ls := strings.LastIndex(src[:s], "\n") + 1
				le := e
				if strings.TrimSpace(src[ls:s]) == "" {
					s = ls
					for le < len(src) && (src[le] == ' ' || src[le] == '\t' || src[le] == '\r') {
						le++
					}
					if le < len(src) && src[le] == '\n' {
						le++
					}
				}
				spans = append(spans, [2]int{s, le})
				files = append(files, folder+"/"+name)
				continue
			}
			seen[key] = true
		}
	}
	return spans, files
}

func checkCEDuplicates(missionDir string) []Issue {
	eco := filepath.Join(missionDir, "cfgeconomycore.xml")
	data, err := os.ReadFile(eco)
	if err != nil {
		return nil
	}
	_, files := ceRepeats(string(data))
	var out []Issue
	for _, f := range uniqSorted(files) {
		out = append(out, Issue{File: eco, Severity: SevError, Code: "ce.duplicate", Fix: "ce.duplicate",
			Message: fmt.Sprintf("%s is registered more than once — DayZ loads it again and every entry in it is doubled", f),
			Args:    A("file", f)})
	}
	return out
}

func fixCEDuplicates(o Options) ([]Fixed, error) {
	md := o.missionDir()
	if md == "" {
		return nil, nil
	}
	eco := filepath.Join(md, "cfgeconomycore.xml")
	data, err := os.ReadFile(eco)
	if err != nil {
		return nil, nil
	}
	src := string(data)
	spans, files := ceRepeats(src)
	if len(spans) == 0 {
		return nil, nil
	}
	for i := len(spans) - 1; i >= 0; i-- {
		src = src[:spans[i][0]] + src[spans[i][1]:]
	}
	if err := rewrite(eco, src); err != nil {
		return nil, err
	}
	var done []Fixed
	for _, f := range uniqSorted(files) {
		done = append(done, F("ceDedup", fmt.Sprintf("removed the repeated registration of %s from cfgeconomycore.xml", f), "file", f))
	}
	return done, nil
}

// ---------------------------------------------------------------------------
// types.copy — a whole file that is a copy of another.

// contentKey is a file's text with the noise taken out: a byte-order mark,
// line ends, indentation and blank lines. Two copies of one file match even
// when an editor re-saved one of them.
func contentKey(p string) (string, bool) {
	st, err := os.Stat(p)
	if err != nil {
		return "", false
	}
	// A types.xml is megabytes: hashed again only when it changed.
	if c, ok := contentKeys.Load(p); ok {
		ck := c.(cachedKey)
		if ck.size == st.Size() && ck.mod.Equal(st.ModTime()) {
			return ck.key, ck.ok
		}
	}
	key, ok := hashContent(p)
	contentKeys.Store(p, cachedKey{size: st.Size(), mod: st.ModTime(), key: key, ok: ok})
	return key, ok
}

var contentKeys sync.Map // path -> cachedKey

type cachedKey struct {
	size int64
	mod  time.Time
	key  string
	ok   bool
}

func hashContent(p string) (string, bool) {
	data, err := os.ReadFile(p)
	if err != nil {
		return "", false
	}
	s := strings.TrimPrefix(string(data), "\uFEFF")
	var b strings.Builder
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			b.WriteString(l)
			b.WriteByte('\n')
		}
	}
	if b.Len() == 0 {
		return "", false
	}
	sum := sha256.Sum256([]byte(b.String()))
	return fmt.Sprintf("%x", sum[:]), true
}

// typesCopies maps each types file that copies an earlier one (load order) to
// that earlier one's mission-relative path.
func typesCopies(files []ecoEntry) map[string]string {
	out := map[string]string{}
	first := map[string]string{}
	for _, f := range files {
		k, ok := contentKey(f.path)
		if !ok {
			continue
		}
		if orig, dup := first[k]; dup {
			out[f.path] = orig
			continue
		}
		first[k] = f.rel
	}
	return out
}

func fixTypesCopies(o Options) ([]Fixed, error) {
	md := o.missionDir()
	if md == "" {
		return nil, nil
	}
	files := economyFiles(md, "types")
	copies := typesCopies(files)
	if len(copies) == 0 {
		return nil, nil
	}
	eco := filepath.Join(md, "cfgeconomycore.xml")
	stamp := time.Now().Format("20060102-150405")
	var done []Fixed
	for _, f := range files {
		orig, ok := copies[f.path]
		if !ok || f.vanilla {
			continue
		}
		// Out of the economy first, then out of the way: renamed beside
		// itself, so nothing is lost and the folder scans skip it.
		if f.loaded {
			if err := unregisterCE(eco, f.rel); err != nil {
				return done, err
			}
		}
		aside := f.path + ".bak." + stamp
		if err := os.Rename(f.path, aside); err != nil {
			return done, err
		}
		done = append(done, F("typesCopyRemoved", fmt.Sprintf("%s was a copy of %s — unregistered and set aside as %s", f.rel, orig, filepath.Base(aside)),
			"file", f.rel, "orig", orig, "aside", filepath.Base(aside)))
	}
	return done, nil
}

// unregisterCE removes every <file> tag of cfgeconomycore.xml that names rel
// (folder/name), backing the file up once.
func unregisterCE(eco, rel string) error {
	data, err := os.ReadFile(eco)
	if err != nil {
		return err
	}
	src := string(data)
	masked := maskXMLComments(src)
	want := strings.ToLower(path.Clean(rel))
	var spans [][2]int
	for _, blk := range reCEBlock.FindAllStringSubmatchIndex(masked, -1) {
		folder := masked[blk[4]:blk[5]]
		innerStart, innerEnd := blk[6], blk[7]
		for _, fl := range reCEFile.FindAllStringIndex(masked[innerStart:innerEnd], -1) {
			s, e := innerStart+fl[0], innerStart+fl[1]
			name, _ := ceFileAttrs(src[s:e])
			if strings.ToLower(path.Clean(strings.ReplaceAll(folder+"/"+name, `\`, "/"))) != want {
				continue
			}
			ls := strings.LastIndex(src[:s], "\n") + 1
			if strings.TrimSpace(src[ls:s]) == "" {
				s = ls
				for e < len(src) && (src[e] == ' ' || src[e] == '\t' || src[e] == '\r') {
					e++
				}
				if e < len(src) && src[e] == '\n' {
					e++
				}
			}
			spans = append(spans, [2]int{s, e})
		}
	}
	if len(spans) == 0 {
		return nil
	}
	for i := len(spans) - 1; i >= 0; i-- {
		src = src[:spans[i][0]] + src[spans[i][1]:]
	}
	return rewrite(eco, src)
}

// ---------------------------------------------------------------------------
// types.crossdup — one item in two loaded types files.

// fixTypesCrossdup removes from every types file the items an earlier loaded
// file already defines (types.xml is first, so it is never touched). Files
// that are whole copies are left to types.copy.
func fixTypesCrossdup(o Options) ([]Fixed, error) {
	md := o.missionDir()
	if md == "" {
		return nil, nil
	}
	files := economyFiles(md, "types")
	copies := typesCopies(files)
	defined := map[string]bool{}
	var done []Fixed
	for _, f := range files {
		doc, err := dztypes.Load(f.path)
		if err != nil {
			continue
		}
		if _, isCopy := copies[f.path]; isCopy {
			continue
		}
		dup := map[string]bool{}
		for i := range doc.Types {
			if k := strings.ToLower(doc.Types[i].Name); defined[k] {
				dup[k] = true
			}
		}
		if len(dup) > 0 && !f.vanilla {
			if err := util.BackupBeforeWrite(f.path); err != nil {
				return done, err
			}
			removed, err := dztypes.RemoveTypesInSet(f.path, dup)
			if err != nil {
				return done, err
			}
			if len(removed) > 0 {
				removed = uniqSorted(removed)
				done = append(done, F("typesCrossdupEarlier", fmt.Sprintf("removed %d type %s from %s that an earlier file already defines (%s)",
					len(removed), plural(len(removed), "entry", "entries"), filepath.Base(f.path), joinFew(removed, 12)),
					"n", len(removed), "file", filepath.Base(f.path), "names", joinFew(removed, 12)))
			}
		}
		// What this file still defines counts for the files after it.
		if doc, err := dztypes.Load(f.path); err == nil {
			for i := range doc.Types {
				defined[strings.ToLower(doc.Types[i].Name)] = true
			}
		}
	}
	return done, nil
}

// ---------------------------------------------------------------------------
// events.duplicate / events.crossdup

func fixEventsDup(o Options, inFile, across bool) ([]Fixed, error) {
	md := o.missionDir()
	if md == "" {
		return nil, nil
	}
	earlier := map[string]bool{}
	var done []Fixed
	for _, f := range economyFiles(md, "events") {
		data, err := os.ReadFile(f.path)
		if err != nil {
			continue
		}
		if _, err := dztypes.LoadEvents(f.path); err != nil {
			continue // a parse failure is reported, not fixed
		}
		here := map[string]bool{}
		var dupIn, dupAcross []string
		src, removed := dropBlocks(string(data), reEventBlock, func(name string) bool {
			k := strings.ToLower(name)
			switch {
			case earlier[k] && across:
				dupAcross = append(dupAcross, name)
				return true
			case here[k] && inFile:
				dupIn = append(dupIn, name)
				return true
			}
			here[k] = true
			return false
		})
		if len(removed) > 0 {
			if err := rewrite(f.path, src); err != nil {
				return done, err
			}
			if n := len(dupIn); n > 0 {
				names := joinFew(uniqSorted(dupIn), 12)
				done = append(done, F("eventsDedup", fmt.Sprintf("removed %d repeated %s from %s, kept the first (%s)",
					n, plural(n, "event", "events"), filepath.Base(f.path), names), "n", n, "file", filepath.Base(f.path), "names", names))
			}
			if n := len(dupAcross); n > 0 {
				names := joinFew(uniqSorted(dupAcross), 12)
				done = append(done, F("eventsCrossdup", fmt.Sprintf("removed %d %s from %s that an earlier events file already defines (%s)",
					n, plural(n, "event", "events"), filepath.Base(f.path), names), "n", n, "file", filepath.Base(f.path), "names", names))
			}
		}
		for k := range here {
			earlier[k] = true
		}
	}
	return done, nil
}

// checkEventsCrossdup flags an event defined in two loaded events files.
func checkEventsCrossdup(missionDir string) []Issue {
	first := map[string]string{}
	var out []Issue
	for _, f := range economyFiles(missionDir, "events") {
		doc, err := dztypes.LoadEvents(f.path)
		if err != nil {
			continue
		}
		here := map[string]bool{}
		for _, e := range doc.Events {
			k := strings.ToLower(e.Name)
			if here[k] {
				continue // a repeat in one file is events.duplicate
			}
			here[k] = true
			if prev, ok := first[k]; ok {
				out = append(out, Issue{File: f.path, Severity: SevWarning, Code: "events.crossdup", Fix: "events.crossdup",
					Message: fmt.Sprintf("event %q is also defined in %s — the file loaded first keeps it", e.Name, prev),
					Args:    A("event", e.Name, "other", prev)})
				continue
			}
			first[k] = f.rel
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// cfgeventspawns.xml: an event listed twice, a point listed twice.

type spawnKey struct {
	x, z, a float64
	y       string
}

func posKey(p dztypes.SpawnPos) spawnKey {
	y := ""
	if p.Y != nil {
		y = fmt.Sprint(*p.Y)
	}
	return spawnKey{p.X, p.Z, p.A, y}
}

func checkEventSpawnDupes(missionDir string) []Issue {
	p := filepath.Join(missionDir, "cfgeventspawns.xml")
	doc, err := dztypes.LoadEventSpawns(p)
	if err != nil {
		return nil
	}
	var out []Issue
	seen := map[string]bool{}
	for _, ev := range doc.Events {
		k := strings.ToLower(ev.Name)
		if seen[k] {
			out = append(out, Issue{File: p, Severity: SevWarning, Code: "eventspawns.duplicate", Fix: "eventspawns.duplicate",
				Message: fmt.Sprintf("event %q is listed twice — its points are split between two entries", ev.Name), Args: A("event", ev.Name)})
		}
		seen[k] = true
		pts := map[spawnKey]bool{}
		same := 0
		for _, ps := range ev.Pos {
			if pts[posKey(ps)] {
				same++
			}
			pts[posKey(ps)] = true
		}
		if same > 0 {
			out = append(out, Issue{File: p, Severity: SevInfo, Code: "eventspawns.samePos", Fix: "eventspawns.samePos",
				Message: fmt.Sprintf("event %q has %d repeated %s — the same spot counts twice", ev.Name, same, plural(same, "point", "points")),
				Args:    A("event", ev.Name, "n", same)})
		}
	}
	return out
}

func fixEventSpawnDupes(o Options) ([]Fixed, error) {
	md := o.missionDir()
	if md == "" {
		return nil, nil
	}
	p := filepath.Join(md, "cfgeventspawns.xml")
	doc, err := dztypes.LoadEventSpawns(p)
	if err != nil {
		return nil, nil
	}
	idx := map[string]int{}
	var kept []dztypes.SpawnEvent
	var merged []string
	samePts := 0
	for _, ev := range doc.Events {
		k := strings.ToLower(ev.Name)
		if i, ok := idx[k]; ok {
			kept[i].Pos = append(kept[i].Pos, ev.Pos...)
			if kept[i].Zone == nil {
				kept[i].Zone = ev.Zone
			}
			merged = append(merged, ev.Name)
			continue
		}
		idx[k] = len(kept)
		kept = append(kept, ev)
	}
	for i := range kept {
		pts := map[spawnKey]bool{}
		out := kept[i].Pos[:0]
		for _, ps := range kept[i].Pos {
			if pts[posKey(ps)] {
				samePts++
				continue
			}
			pts[posKey(ps)] = true
			out = append(out, ps)
		}
		kept[i].Pos = out
	}
	if len(merged) == 0 && samePts == 0 {
		return nil, nil
	}
	doc.Events = kept
	if err := util.BackupBeforeWrite(p); err != nil {
		return nil, err
	}
	if err := dztypes.SaveEventSpawns(p, doc); err != nil {
		return nil, err
	}
	var done []Fixed
	if len(merged) > 0 {
		names := joinFew(uniqSorted(merged), 12)
		done = append(done, F("spawnsMerged", fmt.Sprintf("merged the points of %d %s listed twice in cfgeventspawns.xml (%s)",
			len(merged), plural(len(merged), "event", "events"), names), "n", len(merged), "names", names))
	}
	if samePts > 0 {
		done = append(done, F("spawnsSamePos", fmt.Sprintf("removed %d repeated %s from cfgeventspawns.xml",
			samePts, plural(samePts, "point", "points")), "n", samePts))
	}
	return done, nil
}

// ---------------------------------------------------------------------------
// presets.duplicate — cfgrandompresets.xml

func checkPresetDupes(missionDir string) []Issue {
	p := filepath.Join(missionDir, "cfgrandompresets.xml")
	data, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var out []Issue
	for _, kind := range []string{"cargo", "attachments"} {
		seen := map[string]bool{}
		_, _ = dropBlocks(string(data), rePresetRe[kind], func(name string) bool {
			k := strings.ToLower(name)
			if seen[k] {
				out = append(out, Issue{File: p, Severity: SevWarning, Code: "presets.duplicate", Fix: "presets.duplicate",
					Message: fmt.Sprintf("%s preset %q is defined twice — only one of them is used", kind, name), Args: A("kind", kind, "name", name)})
			}
			seen[k] = true
			return false
		})
	}
	return out
}

func fixPresetDupes(o Options) ([]Fixed, error) {
	md := o.missionDir()
	if md == "" {
		return nil, nil
	}
	p := filepath.Join(md, "cfgrandompresets.xml")
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, nil
	}
	src := string(data)
	var all []string
	for _, kind := range []string{"cargo", "attachments"} {
		seen := map[string]bool{}
		var removed []string
		src, removed = dropBlocks(src, rePresetRe[kind], func(name string) bool {
			k := strings.ToLower(name)
			if seen[k] {
				return true
			}
			seen[k] = true
			return false
		})
		all = append(all, removed...)
	}
	if len(all) == 0 {
		return nil, nil
	}
	if err := rewrite(p, src); err != nil {
		return nil, err
	}
	names := joinFew(uniqSorted(all), 12)
	return []Fixed{F("presetsDedup", fmt.Sprintf("removed %d repeated %s from cfgrandompresets.xml, kept the first (%s)",
		len(all), plural(len(all), "preset", "presets"), names), "n", len(all), "names", names)}, nil
}

// ---------------------------------------------------------------------------
// cfg.duplicateKey — serverDZ.cfg

// cfgDupLines returns the 0-based lines of serverDZ.cfg's top-level settings
// that a later line sets again, when each is a one-line `key = value;` that
// can go on its own (the last value is the one the game uses).
func cfgDupLines(src string) (lines []int, keys []string) {
	type at struct {
		line   int
		single bool
	}
	all := map[string][]at{}
	order := []string{}
	depth := 0
	inArray := false
	for i, line := range strings.Split(src, "\n") {
		code, _ := stripCfgComment(strings.TrimRight(line, "\r"))
		t := strings.TrimSpace(code)
		if inArray {
			if strings.Contains(t, "}") {
				inArray = false
			}
			continue
		}
		if depth == 0 {
			if m := reCfgAssign.FindStringSubmatch(t); m != nil {
				k := strings.ToLower(m[1] + m[2])
				val := strings.TrimSpace(m[3])
				single := strings.HasSuffix(val, ";") && strings.Count(t, ";") == 1
				if strings.HasPrefix(val, "{") && !strings.Contains(val, "}") {
					inArray, single = true, false
				}
				if _, ok := all[k]; !ok {
					order = append(order, k)
				}
				all[k] = append(all[k], at{i, single})
			}
		}
		depth += strings.Count(t, "{") - strings.Count(t, "}")
		if depth < 0 {
			depth = 0
		}
	}
	for _, k := range order {
		list := all[k]
		if len(list) < 2 {
			continue
		}
		ok := true
		for _, a := range list[:len(list)-1] {
			if !a.single {
				ok = false
			}
		}
		if !ok {
			continue
		}
		for _, a := range list[:len(list)-1] {
			lines = append(lines, a.line)
		}
		keys = append(keys, k)
	}
	sort.Ints(lines)
	return lines, keys
}

func fixCfgDuplicateKeys(o Options) ([]Fixed, error) {
	if o.ServerCfg == "" {
		return nil, nil
	}
	p := filepath.Join(o.ServerDir, o.ServerCfg)
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, nil
	}
	lines, keys := cfgDupLines(string(data))
	if len(lines) == 0 {
		return nil, nil
	}
	drop := map[int]bool{}
	for _, l := range lines {
		drop[l] = true
	}
	all := strings.SplitAfter(string(data), "\n")
	var b strings.Builder
	for i, l := range all {
		if !drop[i] {
			b.WriteString(l)
		}
	}
	if err := rewrite(p, b.String()); err != nil {
		return nil, err
	}
	names := strings.Join(keys, ", ")
	return []Fixed{F("cfgDedup", fmt.Sprintf("removed %d earlier %s of settings set twice in %s — the last value stays (%s)",
		len(lines), plural(len(lines), "line", "lines"), filepath.Base(p), names), "n", len(lines), "file", filepath.Base(p), "names", names)}, nil
}
