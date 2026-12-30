// Copyright (c) 2026 Aristarh Ucolov.
//
// Surgical writer for types.xml.
//
// TypesDoc.Save re-encoded the whole document with encoding/xml, which cannot
// represent comments — so editing one item's nominal deleted every comment in
// the file, including the `<!-- <type name="OldGun"> … -->` blocks admins use
// to disable an item without losing its numbers. On a modded server this is
// the most heavily commented file there is. It also expanded every
// self-closing <flags .../> into <flags></flags>, growing the shipped
// chernarusplus types.xml from 868 KB to 920 KB on a no-op save.
//
// This writer touches only the <type> blocks that were actually changed. Every
// other byte — comments, indentation, attribute order, elements this struct
// does not model — survives untouched. Same approach as events_write.go and
// spawnable.go.
package types

import (
	"encoding/xml"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"

	"dayzmanager/internal/util"
)

// RenderType produces one <type> block in the shape DayZ ships: four-space
// indentation, self-closing flags/category/usage/value/tag.
func RenderType(t *Type) string {
	var b strings.Builder
	b.WriteString(`    <type name="` + xmlAttr(t.Name) + `">` + "\n")
	num := func(tag string, v *int) {
		if v != nil {
			fmt.Fprintf(&b, "        <%s>%d</%s>\n", tag, *v, tag)
		}
	}
	// Vanilla order. DayZ's parser does not require it, but a diff against the
	// original file is unreadable if we shuffle it.
	num("nominal", t.Nominal)
	num("lifetime", t.Lifetime)
	num("restock", t.Restock)
	num("min", t.Min)
	num("quantmin", t.QuantMin)
	num("quantmax", t.QuantMax)
	num("cost", t.Cost)
	if t.Flags != nil {
		fmt.Fprintf(&b, "        <flags count_in_cargo=\"%d\" count_in_hoarder=\"%d\" count_in_map=\"%d\" count_in_player=\"%d\" crafted=\"%d\" deloot=\"%d\"/>\n",
			t.Flags.CountInCargo, t.Flags.CountInHoarder, t.Flags.CountInMap,
			t.Flags.CountInPlayer, t.Flags.Crafted, t.Flags.Deloot)
	}
	if t.Category != nil && t.Category.Name != "" {
		b.WriteString(`        <category name="` + xmlAttr(t.Category.Name) + `"/>` + "\n")
	}
	for _, u := range t.Usages {
		if u.Name != "" {
			b.WriteString(`        <usage name="` + xmlAttr(u.Name) + `"/>` + "\n")
		}
	}
	for _, v := range t.Values {
		if v.Name != "" {
			b.WriteString(`        <value name="` + xmlAttr(v.Name) + `"/>` + "\n")
		}
	}
	for _, tg := range t.Tags {
		if tg.Name != "" {
			b.WriteString(`        <tag name="` + xmlAttr(tg.Name) + `"/>` + "\n")
		}
	}
	b.WriteString("    </type>\n")
	return b.String()
}

// SaveTypes writes only the entries the caller marked dirty, leaving the rest
// of the file byte-for-byte identical. A dirty name that is no longer in the
// document is removed; one that is not yet in the file is appended.
//
// One pass over the file: every live block is found once and matched by name
// whatever its letter case (a pasted "apple" replaces the file's "Apple"
// instead of adding a second entry), and the file keeps its own spelling of
// the name. Only the first block of a name is the entry, as DayZ reads it.
// It used to scan the whole file again for every changed entry: the loot
// economy's x2 on a vanilla types.xml took about a minute.
func SaveTypes(path string, doc *TypesDoc) error {
	if doc == nil || len(doc.dirty) == 0 {
		return nil // nothing was changed — do not touch the file at all
	}
	data, err := util.ReadFile(path)
	if err != nil {
		return err
	}
	src := string(data)

	byName := map[string]*Type{}
	for i := range doc.Types {
		k := strings.ToLower(doc.Types[i].Name)
		if _, ok := byName[k]; !ok {
			byName[k] = &doc.Types[i]
		}
	}

	var b strings.Builder
	b.Grow(len(src) + 1024)
	last := 0
	inFile := map[string]bool{}
	for _, m := range dedupBlockRe.FindAllStringSubmatchIndex(maskComments(src), -1) {
		fileName := src[m[2]:m[3]]
		key := strings.ToLower(fileName)
		if inFile[key] || !doc.dirty[key] {
			inFile[key] = true
			continue
		}
		inFile[key] = true
		b.WriteString(src[last:m[0]])
		last = m[1]
		t := byName[key]
		if t == nil {
			continue // deleted: the block goes
		}
		if p, ok := patchTypeBlock(src[m[0]:m[1]], t); ok {
			b.WriteString(p)
			continue
		}
		rt := *t
		rt.Name = fileName
		b.WriteString(RenderType(&rt))
	}
	b.WriteString(src[last:])
	out := b.String()

	// New entries, in the document's order, before the closing </types>.
	var add strings.Builder
	for i := range doc.Types {
		t := &doc.Types[i]
		key := strings.ToLower(t.Name)
		if doc.dirty[key] && !inFile[key] && byName[key] == t {
			add.WriteString(RenderType(t))
			inFile[key] = true
		}
	}
	if add.Len() > 0 {
		idx := strings.LastIndex(maskComments(out), "</types>")
		if idx < 0 {
			return fmt.Errorf("types.xml: closing </types> not found")
		}
		out = out[:idx] + add.String() + out[idx:]
	}

	if err := writeAtomic(path, []byte(out)); err != nil {
		return err
	}
	doc.dirty = nil
	return nil
}

// typeScalarTags are the <type> children that hold one number, in the order
// DayZ ships them.
var typeScalarTags = []string{"nominal", "lifetime", "restock", "min", "quantmin", "quantmax", "cost"}

func typeScalar(t *Type, tag string) *int {
	switch tag {
	case "nominal":
		return t.Nominal
	case "lifetime":
		return t.Lifetime
	case "restock":
		return t.Restock
	case "min":
		return t.Min
	case "quantmin":
		return t.QuantMin
	case "quantmax":
		return t.QuantMax
	case "cost":
		return t.Cost
	}
	return nil
}

func typeRefs(t *Type, kind string) []NamedRef {
	switch kind {
	case "usage":
		return t.Usages
	case "value":
		return t.Values
	case "tag":
		return t.Tags
	}
	return nil
}

// typeRank is where an element goes in a <type> block (vanilla order): a new
// line is put after the last line of the same or an earlier rank.
var typeRank = map[string]int{"open": 0, "nominal": 1, "lifetime": 2, "restock": 3, "min": 4, "quantmin": 5,
	"quantmax": 6, "cost": 7, "flags": 8, "category": 9, "usage": 10, "value": 11, "tag": 12}

var (
	reTLOpen   = regexp.MustCompile(`^\s*<type\s+name="[^"]*"\s*>\s*$`)
	reTLClose  = regexp.MustCompile(`^\s*</type\s*>\s*$`)
	reTLScalar = regexp.MustCompile(`<(nominal|lifetime|restock|min|quantmin|quantmax|cost)\s*>\s*(-?\d+)\s*</(\w+)\s*>`)
	reTLFlags  = regexp.MustCompile(`<flags\b[^>]*/>`)
	reTLRef    = regexp.MustCompile(`<(category|usage|value|tag)\s+name="([^"]*)"\s*/>`)
	// reTLAny counts every element of a kind in a block, wherever it sits.
	reTLAny = map[string]*regexp.Regexp{}
)

func init() {
	for k := range typeRank {
		if k != "open" {
			reTLAny[k] = regexp.MustCompile(`<` + k + `\b`)
		}
	}
}

// typeLine is one line of a <type> block as patchTypeBlock sees it.
type typeLine struct {
	text   string // the line, its line end included
	kind   string // "open", "close", a scalar tag, "flags", "category", "usage", "value", "tag"; "" = kept as it is
	name   string // category/usage/value/tag: the name
	val    int    // a scalar: its number
	lo, hi int    // the element's span in text
	gone   bool
}

// classifyTypeLine: masked is the line with its comments blanked (same
// length). Only a line holding exactly one element is that element's line.
func classifyTypeLine(text, masked string, first bool) typeLine {
	l := typeLine{text: text}
	trim := strings.TrimSpace(masked)
	switch {
	case trim == "":
		return l
	case first:
		l.kind = "?"
		if reTLOpen.MatchString(masked) {
			l.kind = "open"
		}
		return l
	case reTLClose.MatchString(masked):
		l.kind = "close"
		return l
	}
	if m := reTLScalar.FindStringSubmatchIndex(masked); m != nil && masked[m[0]:m[1]] == trim && masked[m[2]:m[3]] == masked[m[6]:m[7]] {
		if v, err := strconv.Atoi(masked[m[4]:m[5]]); err == nil {
			l.kind, l.val, l.lo, l.hi = masked[m[2]:m[3]], v, m[0], m[1]
		}
		return l
	}
	if m := reTLFlags.FindStringIndex(masked); m != nil && masked[m[0]:m[1]] == trim {
		l.kind, l.lo, l.hi = "flags", m[0], m[1]
		return l
	}
	if m := reTLRef.FindStringSubmatchIndex(masked); m != nil && masked[m[0]:m[1]] == trim {
		l.kind, l.name, l.lo, l.hi = masked[m[2]:m[3]], html.UnescapeString(masked[m[4]:m[5]]), m[0], m[1]
	}
	return l
}

func renderFlags(f *Flags) string {
	return fmt.Sprintf(`<flags count_in_cargo="%d" count_in_hoarder="%d" count_in_map="%d" count_in_player="%d" crafted="%d" deloot="%d"/>`,
		f.CountInCargo, f.CountInHoarder, f.CountInMap, f.CountInPlayer, f.Crafted, f.Deloot)
}

// sameTypeContent: the same numbers, flags, category and the same usages,
// tiers and tags (in any order).
func sameTypeContent(a, b *Type) bool {
	for _, tag := range typeScalarTags {
		x, y := typeScalar(a, tag), typeScalar(b, tag)
		if (x == nil) != (y == nil) || (x != nil && *x != *y) {
			return false
		}
	}
	if (a.Flags == nil) != (b.Flags == nil) || (a.Flags != nil && *a.Flags != *b.Flags) {
		return false
	}
	cat := func(t *Type) string {
		if t.Category == nil {
			return ""
		}
		return t.Category.Name
	}
	if cat(a) != cat(b) {
		return false
	}
	for _, kind := range []string{"usage", "value", "tag"} {
		n := map[string]int{}
		for _, r := range typeRefs(a, kind) {
			if r.Name != "" {
				n[r.Name]++
			}
		}
		for _, r := range typeRefs(b, kind) {
			if r.Name != "" {
				n[r.Name]--
			}
		}
		for _, c := range n {
			if c != 0 {
				return false
			}
		}
	}
	return true
}

// patchTypeBlock writes t into its existing <type> block line by line: a
// changed number, flag set or category is replaced inside its element, a
// usage, tier or tag that went is removed, a new one goes after its kin, and
// an element the block lacks goes where DayZ ships it. Every other line — a
// comment (a commented-out usage line, a note), an element the struct does
// not model, the block's own indentation and line ends — stays. The result
// is read back and must equal t; a block laid out in a way this does not
// follow (several elements on one line…) returns false and is rendered anew.
func patchTypeBlock(block string, t *Type) (string, bool) {
	masked := maskComments(block)
	var orig Type
	if err := xml.Unmarshal([]byte(masked), &orig); err != nil {
		return "", false
	}
	texts, masks := strings.SplitAfter(block, "\n"), strings.SplitAfter(masked, "\n")
	if len(texts) != len(masks) {
		return "", false
	}
	var lines []typeLine
	count := map[string]int{}
	for i := range texts {
		if texts[i] == "" {
			continue
		}
		l := classifyTypeLine(texts[i], masks[i], len(lines) == 0)
		if l.kind == "?" {
			return "", false
		}
		count[l.kind]++
		lines = append(lines, l)
	}
	if len(lines) < 2 || lines[0].kind != "open" || count["close"] != 1 {
		return "", false
	}
	// Every element must sit on a line of its own, and a number, the flags
	// and the category may each be there once.
	for kind, re := range reTLAny {
		if len(re.FindAllStringIndex(masked, -1)) != count[kind] {
			return "", false
		}
		if count[kind] > 1 && kind != "usage" && kind != "value" && kind != "tag" {
			return "", false
		}
	}

	eol := "\n"
	if strings.Contains(block, "\r\n") {
		eol = "\r\n"
	}
	lead := func(s string) string { return s[:len(s)-len(strings.TrimLeft(s, " \t"))] }
	indent := ""
	for _, l := range lines {
		if l.kind != "" && l.kind != "open" && l.kind != "close" {
			indent = lead(l.text)
			break
		}
	}
	if indent == "" {
		indent = lead(lines[0].text) + "    "
	}
	find := func(kind string) []int {
		var out []int
		for i, l := range lines {
			if l.kind == kind && !l.gone {
				out = append(out, i)
			}
		}
		return out
	}
	insert := func(kind, element, name string) {
		at := 0
		for i, l := range lines {
			if r, ok := typeRank[l.kind]; ok && !l.gone && r <= typeRank[kind] {
				at = i
			}
		}
		nl := typeLine{text: indent + element + eol, kind: kind, name: name, lo: len(indent), hi: len(indent) + len(element)}
		lines = append(lines[:at+1], append([]typeLine{nl}, lines[at+1:]...)...)
	}
	replace := func(i int, element string) {
		l := &lines[i]
		l.text = l.text[:l.lo] + element + l.text[l.hi:]
		l.hi = l.lo + len(element)
	}

	for _, tag := range typeScalarTags {
		nv, idx := typeScalar(t, tag), find(tag)
		el := ""
		if nv != nil {
			el = "<" + tag + ">" + strconv.Itoa(*nv) + "</" + tag + ">"
		}
		switch {
		case len(idx) == 1 && nv == nil:
			lines[idx[0]].gone = true
		case len(idx) == 1 && lines[idx[0]].val != *nv:
			replace(idx[0], el)
		case len(idx) == 0 && nv != nil:
			insert(tag, el, "")
		}
	}
	if idx := find("flags"); len(idx) == 1 && t.Flags == nil {
		lines[idx[0]].gone = true
	} else if len(idx) == 1 && (orig.Flags == nil || *orig.Flags != *t.Flags) {
		replace(idx[0], renderFlags(t.Flags))
	} else if len(idx) == 0 && t.Flags != nil {
		insert("flags", renderFlags(t.Flags), "")
	}
	nc := ""
	if t.Category != nil {
		nc = t.Category.Name
	}
	if idx := find("category"); len(idx) == 1 && nc == "" {
		lines[idx[0]].gone = true
	} else if len(idx) == 1 && lines[idx[0]].name != nc {
		replace(idx[0], `<category name="`+xmlAttr(nc)+`"/>`)
	} else if len(idx) == 0 && nc != "" {
		insert("category", `<category name="`+xmlAttr(nc)+`"/>`, nc)
	}
	for _, kind := range []string{"usage", "value", "tag"} {
		want := map[string]int{}
		for _, r := range typeRefs(t, kind) {
			if r.Name != "" {
				want[r.Name]++
			}
		}
		for _, i := range find(kind) {
			if want[lines[i].name] > 0 {
				want[lines[i].name]--
			} else {
				lines[i].gone = true
			}
		}
		for _, r := range typeRefs(t, kind) {
			if r.Name != "" && want[r.Name] > 0 {
				want[r.Name]--
				insert(kind, "<"+kind+` name="`+xmlAttr(r.Name)+`"/>`, r.Name)
			}
		}
	}

	var b strings.Builder
	for _, l := range lines {
		if !l.gone {
			b.WriteString(l.text)
		}
	}
	out := b.String()
	var got Type
	if err := xml.Unmarshal([]byte(maskComments(out)), &got); err != nil || !sameTypeContent(&got, t) {
		return "", false
	}
	return out, true
}

// Amount is how many of an item the map holds.
type Amount struct{ Nominal, Min int }

// SetAmountsSrc gives the named items (lower case) of a types.xml their
// amounts, in every live entry of theirs; all else stays as it is. It returns
// how many items it found.
func SetAmountsSrc(src string, amounts map[string]Amount) (string, int) {
	var b strings.Builder
	last, found := 0, map[string]bool{}
	for _, m := range blockSpans(maskComments(src), "type") {
		key := strings.ToLower(src[m[2]:m[3]])
		a, ok := amounts[key]
		if !ok {
			continue
		}
		var t Type
		if err := xml.Unmarshal([]byte(maskComments(src[m[0]:m[1]])), &t); err != nil {
			continue
		}
		t.Nominal, t.Min = ip(a.Nominal), ip(a.Min)
		block, ok := patchTypeBlock(src[m[0]:m[1]], &t)
		if !ok {
			block = RenderType(&t)
		}
		found[key] = true
		b.WriteString(src[last:m[0]])
		b.WriteString(block)
		last = m[1]
	}
	b.WriteString(src[last:])
	return b.String(), len(found)
}

// dedupBlockRe matches one live <type name="X"> block, capturing the name.
// It finds every live block of the file in one scan.
var dedupBlockRe = regexp.MustCompile(`(?s)[ \t]*<type\s+name="([^"]+)"\s*(?:/>|>.*?</type>)[ \t]*\r?\n?`)

// DedupTypesFile removes <type> entries that repeat a name within one file,
// keeping the first occurrence. DayZ lays a later entry over an earlier one,
// so this suits repeats that say the same; the Validator's repair
// (validator.MergeTypesRepeats) merges differing ones the way DayZ does.
// Comments — including commented-out <type> blocks — are ignored and preserved
// byte-for-byte. Returns the removed names (one entry per removed block).
func DedupTypesFile(path string) ([]string, error) {
	data, err := util.ReadFile(path)
	if err != nil {
		return nil, err
	}
	src := string(data)
	masked := maskComments(src) // same length, so indices map 1:1 to src
	locs := dedupBlockRe.FindAllStringSubmatchIndex(masked, -1)

	seen := map[string]bool{}
	type span struct {
		start, end int
		name       string
	}
	var drop []span
	for _, m := range locs {
		name := src[m[2]:m[3]]
		key := strings.ToLower(name)
		if seen[key] {
			drop = append(drop, span{m[0], m[1], name})
		} else {
			seen[key] = true
		}
	}
	if len(drop) == 0 {
		return nil, nil
	}
	// Remove from last to first so earlier offsets stay valid.
	removed := make([]string, 0, len(drop))
	for i := len(drop) - 1; i >= 0; i-- {
		d := drop[i]
		src = src[:d.start] + src[d.end:]
		removed = append(removed, d.name)
	}
	if err := writeAtomic(path, []byte(src)); err != nil {
		return nil, err
	}
	return removed, nil
}

// RemoveTypesInSet removes every <type> whose lower-cased name is in drop,
// keeping comments and everything else byte-for-byte. Used to strip moded_types
// entries that merely duplicate a name already defined in the base types.xml
// (DayZ's behaviour on a cross-file duplicate is undefined, so the base wins).
// Returns the removed names.
func RemoveTypesInSet(path string, drop map[string]bool) ([]string, error) {
	if len(drop) == 0 {
		return nil, nil
	}
	data, err := util.ReadFile(path)
	if err != nil {
		return nil, err
	}
	src := string(data)
	masked := maskComments(src) // same length, indices map 1:1
	locs := dedupBlockRe.FindAllStringSubmatchIndex(masked, -1)
	type span struct {
		start, end int
		name       string
	}
	var rm []span
	for _, m := range locs {
		name := src[m[2]:m[3]]
		if drop[strings.ToLower(name)] {
			rm = append(rm, span{m[0], m[1], name})
		}
	}
	if len(rm) == 0 {
		return nil, nil
	}
	removed := make([]string, 0, len(rm))
	for i := len(rm) - 1; i >= 0; i-- {
		src = src[:rm[i].start] + src[rm[i].end:]
		removed = append(removed, rm[i].name)
	}
	if err := writeAtomic(path, []byte(src)); err != nil {
		return nil, err
	}
	return removed, nil
}
