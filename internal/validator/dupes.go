// Copyright (c) 2026 Aristarh Ucolov.
//
// Everything that gets into the server twice — and the repair for each kind.
// Auto-fix never changes what the game ends up using: it removes what is
// exactly the same twice and merges what the game itself merges; a later file
// that redefines an item or an event is an override (Bohemia's way to change
// loot) and is only reported.
//
//   - ce.duplicate        the same file registered twice in cfgeconomycore.xml.
//   - types.copy          a types file that copies another one ("X - Copy.xml").
//   - types.duplicate     an item twice in one types file: merged into the one
//     entry DayZ uses (later elements override earlier ones).
//   - types.crossdup      an item a later file repeats unchanged: removed.
//   - types.override      an item a later file changes: reported (information).
//   - events.*            the same for events; differing repeats in one file
//     are left to the admin.
//   - eventspawns.*       an event entry repeated word for word, a point twice.
//   - presets.duplicate   a preset repeated word for word.
//   - spawnable.duplicate an entry of cfgspawnabletypes.xml repeated word for word.
//   - cfg.duplicateKey    a serverDZ.cfg setting set twice: the last value is
//     the one the game uses, so the earlier lines go.
//
// Every repaired file is backed up first.
package validator

import (
	"crypto/sha256"
	"encoding/xml"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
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

// ceRepeat is a <file> tag of cfgeconomycore.xml that repeats an earlier one
// (same folder and name). conflict names a file registered between the two
// that defines some of the same entries: then which registration stays
// decides which of the two wins, and that is the admin's call. Without one,
// dropping the repeat changes nothing the game uses.
type ceRepeat struct {
	span     [2]int
	file     string // folder/name as written
	conflict string
}

// multiEntry stands for a name a file has several times with different
// contents: it never counts as "the same" as anything.
const multiEntry = "\x00"

// ceEntries are the entries a registered file defines, by the kind it is
// registered as: name -> what it says; false when that cannot be read (then
// any file of the same kind in between counts as a conflict).
func ceEntries(p, kind string) (map[string]string, bool) {
	var res []*regexp.Regexp
	switch strings.ToLower(kind) {
	case "types", "spawnabletypes":
		res = []*regexp.Regexp{reTypeBlock}
	case "events":
		res = []*regexp.Regexp{reEventBlock}
	case "randompresets":
		res = []*regexp.Regexp{rePresetRe["cargo"], rePresetRe["attachments"]}
	default:
		return nil, false
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, false
	}
	entries := map[string]string{}
	for i, re := range res {
		for _, b := range xmlBlocks(string(data), re) {
			k := fmt.Sprint(i, "/", strings.ToLower(b.name))
			if prev, ok := entries[k]; ok && prev != b.norm {
				entries[k] = multiEntry
				continue
			}
			entries[k] = b.norm
		}
	}
	return entries, true
}

func ceRepeats(missionDir, src string) []ceRepeat {
	type reg struct {
		key, rel, file, kind string
		s, e                 int
	}
	var regs []reg
	masked := maskXMLComments(src)
	for _, blk := range reCEBlock.FindAllStringSubmatchIndex(masked, -1) {
		folder := masked[blk[4]:blk[5]]
		innerStart, innerEnd := blk[6], blk[7]
		for _, fl := range reCEFile.FindAllStringIndex(masked[innerStart:innerEnd], -1) {
			s, e := innerStart+fl[0], innerStart+fl[1]
			name, kind := ceFileAttrs(src[s:e])
			if name == "" {
				continue
			}
			rel := path.Clean(strings.ReplaceAll(folder+"/"+name, `\`, "/"))
			regs = append(regs, reg{key: strings.ToLower(rel), rel: rel, file: folder + "/" + name, kind: strings.ToLower(kind), s: s, e: e})
		}
	}
	read := map[string]map[string]string{} // per kind and file
	readable := map[string]bool{}
	entries := func(r reg) (map[string]string, bool) {
		k := r.kind + "|" + r.key
		if _, done := readable[k]; !done {
			read[k], readable[k] = ceEntries(filepath.Join(missionDir, filepath.FromSlash(r.rel)), r.kind)
		}
		return read[k], readable[k]
	}
	// The same file under the same type= (one under two types is not a
	// repeat: one of the two types is wrong, and that is another check).
	first := map[string]int{}
	var out []ceRepeat
	for j, r := range regs {
		i, seen := first[r.kind+"|"+r.key]
		if !seen {
			first[r.kind+"|"+r.key] = j
			continue
		}
		rp := ceRepeat{file: r.file}
		mine, ok := entries(r)
		for _, m := range regs[i+1 : j] {
			if m.key == r.key || m.kind != r.kind || rp.conflict != "" {
				continue
			}
			theirs, ok2 := entries(m)
			if !ok || !ok2 {
				rp.conflict = m.file
				continue
			}
			// An entry both define the same way is no conflict: whichever
			// comes last, it says the same.
			for n, t := range theirs {
				if o, both := mine[n]; both && (o != t || o == multiEntry) {
					rp.conflict = m.file
					break
				}
			}
		}
		// The whole line when the tag is alone on it.
		s, le := r.s, r.e
		ls := strings.LastIndex(src[:s], "\n") + 1
		if strings.TrimSpace(src[ls:s]) == "" {
			s = ls
			for le < len(src) && (src[le] == ' ' || src[le] == '\t' || src[le] == '\r') {
				le++
			}
			if le < len(src) && src[le] == '\n' {
				le++
			}
		}
		rp.span = [2]int{s, le}
		out = append(out, rp)
	}
	return out
}

func checkCEDuplicates(missionDir string) []Issue {
	eco := filepath.Join(missionDir, "cfgeconomycore.xml")
	data, err := os.ReadFile(eco)
	if err != nil {
		return nil
	}
	var out []Issue
	reported := map[string]bool{}
	for _, r := range ceRepeats(missionDir, string(data)) {
		k := strings.ToLower(r.file)
		if reported[k] {
			continue
		}
		reported[k] = true
		if r.conflict != "" {
			out = append(out, Issue{File: eco, Severity: SevError, Code: "ce.duplicate", Key: "ce.dupConflict",
				Message: fmt.Sprintf("%s is registered more than once, and %s, registered between the two, changes some of the same entries — the registration you keep decides which file wins; remove the other one by hand", r.file, r.conflict),
				Args:    A("file", r.file, "other", r.conflict)})
			continue
		}
		out = append(out, Issue{File: eco, Severity: SevError, Code: "ce.duplicate", Fix: "ce.duplicate",
			Message: fmt.Sprintf("%s is registered more than once — DayZ loads it again and every entry in it is doubled", r.file),
			Args:    A("file", r.file)})
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Args["file"] < out[b].Args["file"] })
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
	var drop []ceRepeat
	for _, r := range ceRepeats(md, src) {
		if r.conflict == "" {
			drop = append(drop, r)
		}
	}
	if len(drop) == 0 {
		return nil, nil
	}
	var files []string
	for i := len(drop) - 1; i >= 0; i-- {
		src = src[:drop[i].span[0]] + src[drop[i].span[1]:]
		files = append(files, drop[i].file)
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
// Repeated entries: what DayZ uses, and what can go without changing it.
//
// Bohemia's economy reads the files in order and a later definition of a
// type overrides the earlier one (partially: the elements it gives replace
// the earlier ones, "defining any usage, tag or value overrides all of
// them"). So a later file that defines an item again is an OVERRIDE — the
// way admins and mods change loot — and is reported, never removed; only a
// repeat that is word for word the definition it overrides can go, since
// removing it changes nothing. Inside one types file the repeats are merged
// into the single entry DayZ ends up with. For events, presets and the
// spawnable types, whose merge rules are not documented, only identical
// repeats are removed; differing ones are left to the admin.

// xmlBlock is one <tag name="…">…</tag> entry of a file: where it is and
// what it says with the whitespace folded (comments in it ignored).
type xmlBlock struct {
	name string
	s, e int
	norm string
}

// foldXML is an entry's text as it matters to a reader of the XML: every run
// of whitespace one space, none between tags, before "/>" or ">" or around
// "=" — `<var a="1"/>` and `<var  a = "1" />` are the same entry.
var xmlFolder = strings.NewReplacer(" />", "/>", " >", ">", "> ", ">", " <", "<", " = ", "=", " =", "=", "= ", "=")

func foldXML(s string) string {
	return xmlFolder.Replace(strings.Join(strings.Fields(s), " "))
}

func xmlBlocks(src string, re *regexp.Regexp) []xmlBlock {
	masked := maskXMLComments(src)
	var out []xmlBlock
	for _, m := range re.FindAllStringSubmatchIndex(masked, -1) {
		out = append(out, xmlBlock{name: src[m[2]:m[3]], s: m[0], e: m[1], norm: foldXML(masked[m[0]:m[1]])})
	}
	return out
}

// sameRepeats are the blocks that repeat the block of the same name just
// before them word for word — removing one changes nothing, whichever of the
// entries the game reads (A, B, A: the last A is not removable, it brings A
// back over B). differ are the names repeated with different contents.
func sameRepeats(blocks []xmlBlock) (same []xmlBlock, differ []string) {
	last := map[string]string{}
	differs := map[string]bool{}
	for _, b := range blocks {
		k := strings.ToLower(b.name)
		prev, seen := last[k]
		switch {
		case !seen:
		case prev == b.norm:
			same = append(same, b)
		case !differs[k]:
			differs[k] = true
			differ = append(differ, b.name)
		}
		last[k] = b.norm
	}
	return same, differ
}

// cutBlocks removes the blocks from src (they come from that text).
func cutBlocks(src string, blocks []xmlBlock) string {
	sort.Slice(blocks, func(i, j int) bool { return blocks[i].s > blocks[j].s })
	for _, b := range blocks {
		src = src[:b.s] + src[b.e:]
	}
	return src
}

func blockNames(blocks []xmlBlock) []string {
	var n []string
	for _, b := range blocks {
		n = append(n, b.name)
	}
	return uniqSorted(n)
}

var reTypeBlock = blockRe("type")

// typeKey is a parsed <type> as it matters to the game: its name in lower
// case and nothing of its formatting.
func typeKey(t dztypes.Type) dztypes.Type {
	t.XMLName = xml.Name{}
	t.Name = strings.ToLower(strings.TrimSpace(t.Name))
	return t
}

func sameType(a, b dztypes.Type) bool { return reflect.DeepEqual(typeKey(a), typeKey(b)) }

// mergeType lays a later definition over an earlier one the way the economy
// does: every element the later one gives replaces the earlier's; any usage,
// value or tag replaces all of them.
func mergeType(into *dztypes.Type, t dztypes.Type) {
	for _, p := range []struct {
		dst **int
		src *int
	}{
		{&into.Nominal, t.Nominal}, {&into.Lifetime, t.Lifetime}, {&into.Restock, t.Restock}, {&into.Min, t.Min},
		{&into.QuantMin, t.QuantMin}, {&into.QuantMax, t.QuantMax}, {&into.Cost, t.Cost},
	} {
		if p.src != nil {
			v := *p.src
			*p.dst = &v
		}
	}
	if t.Flags != nil {
		f := *t.Flags
		into.Flags = &f
	}
	if t.Category != nil {
		c := *t.Category
		into.Category = &c
	}
	if len(t.Usages) > 0 {
		into.Usages = append([]dztypes.NamedRef(nil), t.Usages...)
	}
	if len(t.Values) > 0 {
		into.Values = append([]dztypes.NamedRef(nil), t.Values...)
	}
	if len(t.Tags) > 0 {
		into.Tags = append([]dztypes.NamedRef(nil), t.Tags...)
	}
}

// parseTypeBlock reads one <type> block.
func parseTypeBlock(text string) (dztypes.Type, bool) {
	var t dztypes.Type
	dec := xml.NewDecoder(strings.NewReader(text))
	dec.Strict = false
	if err := dec.Decode(&t); err != nil || strings.TrimSpace(t.Name) == "" {
		return t, false
	}
	return t, true
}

// fixTypesInFile puts each types file's repeated items right. An item whose
// entries are all the same keeps one; an item whose entries differ becomes
// the one entry DayZ ends up with — every entry laid over the one before, in
// file order — where the first was. An entry that does not read leaves its
// item as it is.
func fixTypesInFile(p string) ([]Fixed, error) {
	done, _, err := mergeTypesFile(p)
	return done, err
}

// MergeTypesRepeats puts one types file's repeated items right the way
// Auto-fix does and returns how many entries are gone (Mods -> Add mod loot
// installs a mod's file this way: what it gets is what DayZ would read).
func MergeTypesRepeats(p string) (int, error) {
	_, n, err := mergeTypesFile(p)
	return n, err
}

func mergeTypesFile(p string) ([]Fixed, int, error) {
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, 0, nil
	}
	if _, err := dztypes.Load(p); err != nil {
		return nil, 0, nil // a parse failure is reported, not fixed
	}
	src := string(data)
	groups := map[string][]xmlBlock{}
	var order []string
	for _, b := range xmlBlocks(src, reTypeBlock) {
		k := strings.ToLower(b.name)
		if groups[k] == nil {
			order = append(order, k)
		}
		groups[k] = append(groups[k], b)
	}
	var same, cut []xmlBlock
	merged := map[string]dztypes.Type{}
next:
	for _, k := range order {
		g := groups[k]
		if len(g) < 2 {
			continue
		}
		allSame := true
		for _, b := range g[1:] {
			allSame = allSame && b.norm == g[0].norm
		}
		if allSame {
			same = append(same, g[1:]...)
			continue
		}
		var m dztypes.Type
		for i, b := range g {
			t, ok := parseTypeBlock(src[b.s:b.e])
			if !ok {
				continue next
			}
			if i == 0 {
				m = t
			} else {
				mergeType(&m, t)
			}
		}
		merged[k] = m
		cut = append(cut, g[1:]...)
	}
	if len(same) == 0 && len(merged) == 0 {
		return nil, 0, nil
	}
	gone := len(same) + len(cut)
	if err := rewrite(p, cutBlocks(src, append(append([]xmlBlock(nil), same...), cut...))); err != nil {
		return nil, 0, err
	}
	var done []Fixed
	base := filepath.Base(p)
	if len(same) > 0 {
		names := blockNames(same)
		done = append(done, F("typesDedup", fmt.Sprintf("removed %d duplicate <type> %s in %s (%s)",
			len(same), plural(len(same), "entry", "entries"), base, joinFew(names, 12)),
			"n", len(same), "file", base, "names", joinFew(names, 12)))
	}
	if len(merged) > 0 {
		doc, err := dztypes.Load(p)
		if err != nil {
			return done, gone, err
		}
		var names []string
		for _, t := range merged {
			doc.Upsert(t)
			names = append(names, t.Name)
		}
		if err := dztypes.SaveTypes(p, doc); err != nil {
			return done, gone, err
		}
		names = uniqSorted(names)
		done = append(done, F("typesMerged", fmt.Sprintf("merged %d repeated %s in %s into the entries DayZ uses (%s)",
			len(names), plural(len(names), "type", "types"), base, joinFew(names, 12)),
			"n", len(names), "file", base, "names", joinFew(names, 12)))
	}
	return done, gone, nil
}

// typesAcross walks the types files in load order and sorts every item a
// later file defines again into: repeats of the definition in effect (they
// change nothing) and overrides — per later file and the file it overrides.
type crossFinding struct {
	file, other  string // paths
	same, differ []string
}

func typesAcross(files []ecoEntry, copies map[string]string) []crossFinding {
	type eff struct {
		t    dztypes.Type
		file string
	}
	have := map[string]eff{}
	var out []crossFinding
	idx := map[[2]string]int{}
	for _, f := range files {
		if _, isCopy := copies[f.path]; isCopy {
			continue
		}
		doc, err := dztypes.Load(f.path)
		if err != nil {
			continue
		}
		count := map[string]int{}
		for _, t := range doc.Types {
			count[strings.ToLower(t.Name)]++
		}
		here := map[string]bool{}
		for _, t := range doc.Types {
			k := strings.ToLower(t.Name)
			prev, ok := have[k]
			// One finding per item and file; a repeat inside the file is
			// types.duplicate, but it still counts for what is in effect.
			if !here[k] && ok && prev.file != f.path {
				key := [2]string{f.path, prev.file}
				i, seen := idx[key]
				if !seen {
					i = len(out)
					idx[key] = i
					out = append(out, crossFinding{file: f.path, other: prev.file})
				}
				// Only an item the file has once can be judged by itself.
				if count[k] == 1 && sameType(t, prev.t) {
					out[i].same = append(out[i].same, t.Name)
				} else {
					out[i].differ = append(out[i].differ, t.Name)
				}
			}
			here[k] = true
			e := have[k]
			if !ok {
				e.t = t
			} else {
				mergeType(&e.t, t)
			}
			e.file = f.path
			have[k] = e
		}
	}
	return out
}

// checkTypesAcross reports, per pair of files, the unchanged repeats (a
// warning with a fix) and the overrides (information).
func checkTypesAcross(files []ecoEntry, copies map[string]string) []Issue {
	var out []Issue
	for _, c := range typesAcross(files, copies) {
		fb, ob := filepath.Base(c.file), filepath.Base(c.other)
		if n := len(c.same); n > 0 {
			names := joinFew(uniqSorted(c.same), 8)
			out = append(out, Issue{File: c.file, Severity: SevWarning, Code: "types.crossdup", Fix: "types.crossdup", Key: "types.sameAgain",
				Message: fmt.Sprintf("%s repeats %d %s of %s unchanged (%s) — they change nothing, and edits to them in %s have no effect",
					fb, n, plural(n, "item", "items"), ob, names, ob),
				Args: A("file", fb, "other", ob, "n", n, "names", names)})
		}
		if n := len(c.differ); n > 0 {
			names := joinFew(uniqSorted(c.differ), 8)
			out = append(out, Issue{File: c.file, Severity: SevInfo, Code: "types.override", Key: "types.override",
				Message: fmt.Sprintf("%s overrides %d %s of %s (%s) — the file loaded later is the one DayZ uses",
					fb, n, plural(n, "item", "items"), ob, names),
				Args: A("file", fb, "other", ob, "n", n, "names", names)})
		}
	}
	return out
}

// fixTypesCrossdup removes from later files the items that repeat the
// definition in effect word for word. Overrides stay.
func fixTypesCrossdup(o Options) ([]Fixed, error) {
	md := o.missionDir()
	if md == "" {
		return nil, nil
	}
	files := economyFiles(md, "types")
	var done []Fixed
	for _, c := range typesAcross(files, typesCopies(files)) {
		if len(c.same) == 0 {
			continue
		}
		drop := map[string]bool{}
		for _, n := range c.same {
			drop[strings.ToLower(n)] = true
		}
		if err := util.BackupBeforeWrite(c.file); err != nil {
			return done, err
		}
		removed, err := dztypes.RemoveTypesInSet(c.file, drop)
		if err != nil {
			return done, err
		}
		if len(removed) > 0 {
			removed = uniqSorted(removed)
			fb := filepath.Base(c.file)
			done = append(done, F("typesCrossdupEarlier", fmt.Sprintf("removed %d type %s from %s that an earlier loaded file already defines (%s)",
				len(removed), plural(len(removed), "entry", "entries"), fb, joinFew(removed, 12)),
				"n", len(removed), "file", fb, "names", joinFew(removed, 12)))
		}
	}
	return done, nil
}

// ---------------------------------------------------------------------------
// Events: repeats in one file and in two loaded events files.

var reEventBlock = blockRe("event")

type eventsFinding struct {
	file, other  string
	same, differ []string
}

// eventsAcross compares each event a later events file defines again with
// the block in effect (the latest earlier one), word for word.
func eventsAcross(missionDir string) []eventsFinding {
	type eff struct{ norm, file string }
	have := map[string]eff{}
	idx := map[[2]string]int{}
	var out []eventsFinding
	for _, f := range economyFiles(missionDir, "events") {
		data, err := os.ReadFile(f.path)
		if err != nil {
			continue
		}
		blocks := xmlBlocks(string(data), reEventBlock)
		count := map[string]int{}
		for _, b := range blocks {
			count[strings.ToLower(b.name)]++
		}
		here := map[string]bool{}
		for _, b := range blocks {
			k := strings.ToLower(b.name)
			if prev, ok := have[k]; !here[k] && ok && prev.file != f.path {
				key := [2]string{f.path, prev.file}
				i, seen := idx[key]
				if !seen {
					i = len(out)
					idx[key] = i
					out = append(out, eventsFinding{file: f.path, other: prev.file})
				}
				// Only an event the file has once can be judged by itself.
				if count[k] == 1 && prev.norm == b.norm {
					out[i].same = append(out[i].same, b.name)
				} else {
					out[i].differ = append(out[i].differ, b.name)
				}
			}
			here[k] = true
			// The entry read last is the one in effect.
			have[k] = eff{norm: b.norm, file: f.path}
		}
	}
	return out
}

// checkEventsDupes reports events repeated in one file (identical: a fix;
// different: for the admin) and in two files (unchanged repeats: a fix;
// overrides: information).
func checkEventsDupes(missionDir string) []Issue {
	var out []Issue
	for _, f := range economyFiles(missionDir, "events") {
		data, err := os.ReadFile(f.path)
		if err != nil {
			continue
		}
		same, differ := sameRepeats(xmlBlocks(string(data), reEventBlock))
		for _, n := range blockNames(same) {
			out = append(out, Issue{File: f.path, Severity: SevWarning, Code: "events.duplicate", Fix: "events.duplicate",
				Message: fmt.Sprintf("duplicate event %q — DayZ keeps only one of them", n), Args: A("event", n)})
		}
		for _, n := range differ {
			out = append(out, Issue{File: f.path, Severity: SevWarning, Code: "events.duplicate", Key: "events.dupDiffer",
				Message: fmt.Sprintf("event %q is in this file twice with different settings — the later one overrides the earlier; delete the one you do not want", n),
				Args:    A("event", n)})
		}
	}
	for _, c := range eventsAcross(missionDir) {
		fb, ob := filepath.Base(c.file), filepath.Base(c.other)
		if n := len(c.same); n > 0 {
			names := joinFew(uniqSorted(c.same), 8)
			out = append(out, Issue{File: c.file, Severity: SevWarning, Code: "events.crossdup", Fix: "events.crossdup", Key: "events.sameAgain",
				Message: fmt.Sprintf("%s repeats %d %s of %s unchanged (%s)", fb, n, plural(n, "event", "events"), ob, names),
				Args:    A("file", fb, "other", ob, "n", n, "names", names)})
		}
		if n := len(c.differ); n > 0 {
			names := joinFew(uniqSorted(c.differ), 8)
			out = append(out, Issue{File: c.file, Severity: SevInfo, Code: "events.override", Key: "events.override",
				Message: fmt.Sprintf("%s overrides %d %s of %s (%s) — the file loaded later is the one DayZ uses", fb, n, plural(n, "event", "events"), ob, names),
				Args:    A("file", fb, "other", ob, "n", n, "names", names)})
		}
	}
	return out
}

// fixEventsDup removes identical repeats: in one file (inFile) and those a
// later file repeats unchanged (across). Differing ones stay.
func fixEventsDup(o Options, inFile, across bool) ([]Fixed, error) {
	md := o.missionDir()
	if md == "" {
		return nil, nil
	}
	var done []Fixed
	if inFile {
		for _, f := range economyFiles(md, "events") {
			data, err := os.ReadFile(f.path)
			if err != nil {
				continue
			}
			if _, err := dztypes.LoadEvents(f.path); err != nil {
				continue // a parse failure is reported, not fixed
			}
			same, _ := sameRepeats(xmlBlocks(string(data), reEventBlock))
			if len(same) == 0 {
				continue
			}
			names := blockNames(same)
			if err := rewrite(f.path, cutBlocks(string(data), same)); err != nil {
				return done, err
			}
			done = append(done, F("eventsDedup", fmt.Sprintf("removed %d repeated %s from %s, kept the first (%s)",
				len(same), plural(len(same), "event", "events"), filepath.Base(f.path), joinFew(names, 12)),
				"n", len(same), "file", filepath.Base(f.path), "names", joinFew(names, 12)))
		}
	}
	if across {
		for _, c := range eventsAcross(md) {
			if len(c.same) == 0 {
				continue
			}
			data, err := os.ReadFile(c.file)
			if err != nil {
				continue
			}
			drop := map[string]bool{}
			for _, n := range c.same {
				drop[strings.ToLower(n)] = true
			}
			src, removed := dropBlocks(string(data), reEventBlock, func(name string) bool { return drop[strings.ToLower(name)] })
			if len(removed) == 0 {
				continue
			}
			if err := rewrite(c.file, src); err != nil {
				return done, err
			}
			removed = uniqSorted(removed)
			fb := filepath.Base(c.file)
			done = append(done, F("eventsCrossdup", fmt.Sprintf("removed %d %s from %s that an earlier events file already defines (%s)",
				len(removed), plural(len(removed), "event", "events"), fb, joinFew(removed, 12)),
				"n", len(removed), "file", fb, "names", joinFew(removed, 12)))
		}
	}
	return done, nil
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
	data, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	doc, err := dztypes.LoadEventSpawns(p)
	if err != nil {
		return nil
	}
	var out []Issue
	same, differ := sameRepeats(xmlBlocks(string(data), reEventBlock))
	for _, n := range blockNames(same) {
		out = append(out, Issue{File: p, Severity: SevWarning, Code: "eventspawns.duplicate", Fix: "eventspawns.duplicate", Key: "eventspawns.sameTwice",
			Message: fmt.Sprintf("event %q is listed twice with the same points — the copy adds nothing", n), Args: A("event", n)})
	}
	for _, n := range differ {
		out = append(out, Issue{File: p, Severity: SevWarning, Code: "eventspawns.duplicate", Key: "eventspawns.dupDiffer",
			Message: fmt.Sprintf("event %q is listed twice with different points — DayZ may read only one of the lists; put them together by hand", n),
			Args:    A("event", n)})
	}
	for _, ev := range doc.Events {
		pts := map[spawnKey]bool{}
		dup := 0
		for _, ps := range ev.Pos {
			if pts[posKey(ps)] {
				dup++
			}
			pts[posKey(ps)] = true
		}
		if dup > 0 {
			out = append(out, Issue{File: p, Severity: SevInfo, Code: "eventspawns.samePos", Fix: "eventspawns.samePos",
				Message: fmt.Sprintf("event %q has %d repeated %s — the same spot counts twice", ev.Name, dup, plural(dup, "point", "points")),
				Args:    A("event", ev.Name, "n", dup)})
		}
	}
	return out
}

// fixEventSpawnDupes drops a word-for-word repeated event entry, and a point
// listed twice in one entry. Entries of one event with different points are
// left to the admin.
func fixEventSpawnDupes(o Options, blocks, points bool) ([]Fixed, error) {
	md := o.missionDir()
	if md == "" {
		return nil, nil
	}
	p := filepath.Join(md, "cfgeventspawns.xml")
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, nil
	}
	if _, err := dztypes.LoadEventSpawns(p); err != nil {
		return nil, nil
	}
	var done []Fixed
	if blocks {
		if same, _ := sameRepeats(xmlBlocks(string(data), reEventBlock)); len(same) > 0 {
			names := blockNames(same)
			if err := rewrite(p, cutBlocks(string(data), same)); err != nil {
				return done, err
			}
			done = append(done, F("eventsDedup", fmt.Sprintf("removed %d repeated %s from %s, kept the first (%s)",
				len(same), plural(len(same), "event", "events"), filepath.Base(p), joinFew(names, 12)),
				"n", len(same), "file", filepath.Base(p), "names", joinFew(names, 12)))
		}
	}
	if points {
		doc, err := dztypes.LoadEventSpawns(p)
		if err != nil {
			return done, nil
		}
		samePts := 0
		for i := range doc.Events {
			seen := map[spawnKey]bool{}
			kept := doc.Events[i].Pos[:0]
			for _, ps := range doc.Events[i].Pos {
				if seen[posKey(ps)] {
					samePts++
					continue
				}
				seen[posKey(ps)] = true
				kept = append(kept, ps)
			}
			doc.Events[i].Pos = kept
		}
		if samePts > 0 {
			if err := util.BackupBeforeWrite(p); err != nil {
				return done, err
			}
			if err := dztypes.SaveEventSpawns(p, doc); err != nil {
				return done, err
			}
			done = append(done, F("spawnsSamePos", fmt.Sprintf("removed %d repeated %s from cfgeventspawns.xml",
				samePts, plural(samePts, "point", "points")), "n", samePts))
		}
	}
	return done, nil
}

// ---------------------------------------------------------------------------
// presets.duplicate — cfgrandompresets.xml

var rePresetRe = map[string]*regexp.Regexp{"cargo": blockRe("cargo"), "attachments": blockRe("attachments")}

func checkPresetDupes(missionDir string) []Issue {
	p := filepath.Join(missionDir, "cfgrandompresets.xml")
	data, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var out []Issue
	for _, kind := range []string{"cargo", "attachments"} {
		same, differ := sameRepeats(xmlBlocks(string(data), rePresetRe[kind]))
		for _, n := range blockNames(same) {
			out = append(out, Issue{File: p, Severity: SevWarning, Code: "presets.duplicate", Fix: "presets.duplicate",
				Message: fmt.Sprintf("%s preset %q is defined twice — only one of them is used", kind, n), Args: A("kind", kind, "name", n)})
		}
		for _, n := range differ {
			out = append(out, Issue{File: p, Severity: SevWarning, Code: "presets.duplicate", Key: "presets.dupDiffer",
				Message: fmt.Sprintf("%s preset %q is defined twice with different contents — delete the one you do not want", kind, n),
				Args:    A("kind", kind, "name", n)})
		}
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
		same, _ := sameRepeats(xmlBlocks(src, rePresetRe[kind]))
		if len(same) == 0 {
			continue
		}
		all = append(all, blockNames(same)...)
		src = cutBlocks(src, same)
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
// spawnable.duplicate — cfgspawnabletypes.xml

func spawnableDupIssues(path string) []Issue {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []Issue
	same, differ := sameRepeats(xmlBlocks(string(data), reTypeBlock))
	for _, n := range blockNames(same) {
		out = append(out, Issue{File: path, Severity: SevWarning, Code: "spawnable.duplicate", Fix: "spawnable.duplicate",
			Message: fmt.Sprintf("duplicate entry for %q — DayZ keeps only one of them", n), Args: A("name", n)})
	}
	for _, n := range differ {
		out = append(out, Issue{File: path, Severity: SevWarning, Code: "spawnable.duplicate", Key: "spawnable.dupDiffer",
			Message: fmt.Sprintf("%q is in cfgspawnabletypes.xml twice with different contents — delete the one you do not want", n),
			Args:    A("name", n)})
	}
	return out
}

// fixSpawnableDup removes word-for-word repeated entries of
// cfgspawnabletypes.xml; differing ones are left to the admin.
func fixSpawnableDup(o Options) ([]Fixed, error) {
	md := o.missionDir()
	if md == "" {
		return nil, nil
	}
	path := filepath.Join(md, "cfgspawnabletypes.xml")
	if _, err := dztypes.LoadSpawnable(path); err != nil {
		return nil, nil // a parse failure is reported, not fixed
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil
	}
	same, _ := sameRepeats(xmlBlocks(string(data), reTypeBlock))
	if len(same) == 0 {
		return nil, nil
	}
	if err := rewrite(path, cutBlocks(string(data), same)); err != nil {
		return nil, err
	}
	names := joinFew(blockNames(same), 12)
	return []Fixed{F("spawnableDedup", fmt.Sprintf("removed %d duplicate %s from cfgspawnabletypes.xml, kept the first (%s)",
		len(same), plural(len(same), "entry", "entries"), names), "n", len(same), "names", names)}, nil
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
