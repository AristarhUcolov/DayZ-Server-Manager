// Copyright (c) 2026 Aristarh Ucolov.
//
// cfgspawnabletypes.xml — weapon/item attachment ("обвесы") and cargo presets.
//
// Schema recap:
//
//	<spawnabletypes>
//	  <type name="AKM">
//	    <hoarder/>                                  (optional)
//	    <damage min="0.0" max="0.4"/>               (optional)
//	    <tag name="floor"/>                         (optional, repeatable)
//	    <attachments chance="1.00">                 slot: 100% spawns something
//	      <item name="Mag_AKM_30Rnd" chance="1.00"/>
//	    </attachments>
//	    <attachments chance="0.35">                 slot: 35% chance
//	      <item name="KobraOptic"  chance="0.60"/>  weighted pick — ONE of these
//	      <item name="PSO1Optic"   chance="0.40"/>
//	    </attachments>
//	    <cargo chance="0.30">…</cargo>              (containers)
//	  </type>
//	</spawnabletypes>
//
// Semantics that matter for the UI: the `chance` on a group is the probability
// the slot spawns at all; the `chance` on each item is a RELATIVE WEIGHT among
// that group's items — DayZ picks exactly one. Weights need not sum to 1.
//
// Writing strategy: SURGICAL. Only the edited <type> block is replaced (or
// appended); every other byte of the file — comments, formatting, unmodelled
// elements from future DayZ versions or mods — is preserved exactly. A full
// parse+re-encode would silently drop anything this file doesn't model.
package types

import (
	"encoding/xml"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"dayzmanager/internal/util"
)

// SpawnItem is one candidate inside a group. Chance is kept as the raw string
// so "1.00" round-trips as "1.00" rather than being reformatted to "1".
type SpawnItem struct {
	Name   string `json:"name"`
	Chance string `json:"chance,omitempty"`
}

// SpawnGroup is one <attachments> or <cargo> slot.
type SpawnGroup struct {
	Chance string      `json:"chance,omitempty"`
	Preset string      `json:"preset,omitempty"` // <attachments preset="…"/> from cfgrandompresets.xml
	Items  []SpawnItem `json:"items,omitempty"`
}

// SpawnableType is one <type> entry.
type SpawnableType struct {
	Name        string       `json:"name"`
	Hoarder     bool         `json:"hoarder,omitempty"`
	DamageMin   string       `json:"damageMin,omitempty"`
	DamageMax   string       `json:"damageMax,omitempty"`
	Tags        []string     `json:"tags,omitempty"`
	Attachments []SpawnGroup `json:"attachments,omitempty"`
	Cargo       []SpawnGroup `json:"cargo,omitempty"`
}

// ---- decode-only mirrors -------------------------------------------------

type xmlSpawnItem struct {
	Name   string `xml:"name,attr"`
	Chance string `xml:"chance,attr"`
}

type xmlSpawnGroup struct {
	Chance string         `xml:"chance,attr"`
	Preset string         `xml:"preset,attr"`
	Items  []xmlSpawnItem `xml:"item"`
}

type xmlDamage struct {
	Min string `xml:"min,attr"`
	Max string `xml:"max,attr"`
}

type xmlNamedTag struct {
	Name string `xml:"name,attr"`
}

type xmlSpawnType struct {
	Name        string          `xml:"name,attr"`
	Hoarder     *struct{}       `xml:"hoarder"`
	Damage      *xmlDamage      `xml:"damage"`
	Tags        []xmlNamedTag   `xml:"tag"`
	Attachments []xmlSpawnGroup `xml:"attachments"`
	Cargo       []xmlSpawnGroup `xml:"cargo"`
}

type xmlSpawnDoc struct {
	XMLName xml.Name       `xml:"spawnabletypes"`
	Types   []xmlSpawnType `xml:"type"`
}

// SpawnablePath returns the cfgspawnabletypes.xml path for a mission.
func SpawnablePath(serverDir, missionTemplate string) string {
	return MissionDir(serverDir, missionTemplate) + string(os.PathSeparator) + "cfgspawnabletypes.xml"
}

// maskComments blanks out every comment body while keeping the file's exact
// length, so an index into the result is a valid index into the original.
// Everything in this file works on the masked text: a <type> that an admin
// commented out to disable it is not a live entry, and writing into it (which
// the v0.15.0 regex did) produces a save that silently does nothing.
func maskComments(src string) string {
	var b []byte
	for at := 0; ; {
		i := strings.Index(src[at:], "<!--")
		if i < 0 {
			break
		}
		i += at
		j := strings.Index(src[i+4:], "-->")
		if j < 0 {
			break // never closed: no comment
		}
		at = i + 4 + j + 3
		if b == nil {
			b = []byte(src)
		}
		for k := i; k < at; k++ {
			if b[k] != '\n' && b[k] != '\r' {
				b[k] = ' '
			}
		}
	}
	if b == nil {
		return src
	}
	return string(b)
}

// LoadSpawnable parses every live <type> in cfgspawnabletypes.xml.
func LoadSpawnable(path string) ([]SpawnableType, error) {
	return spawnableCache.get(path, func() ([]SpawnableType, error) { return loadSpawnable(path) }, cloneSpawnable)
}

// loadSpawnable parses path (LoadSpawnable keeps the result until the file
// changes).
func loadSpawnable(path string) ([]SpawnableType, error) {
	data, err := util.ReadFile(path)
	if err != nil {
		return nil, err
	}
	// Vanilla Livonia writes `-------` decorations inside comments, which is
	// illegal XML: Go's decoder rejects the whole file even in non-strict mode,
	// so the attachments editor was completely dead on that map. DayZ's own
	// loader ignores comments, and so do we.
	var doc xmlSpawnDoc
	dec := xml.NewDecoder(strings.NewReader(maskComments(string(data))))
	dec.Strict = false
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("parse cfgspawnabletypes.xml: %w", err)
	}
	out := make([]SpawnableType, 0, len(doc.Types))
	for _, t := range doc.Types {
		st := SpawnableType{Name: t.Name, Hoarder: t.Hoarder != nil}
		if t.Damage != nil {
			st.DamageMin, st.DamageMax = t.Damage.Min, t.Damage.Max
		}
		for _, tag := range t.Tags {
			st.Tags = append(st.Tags, tag.Name)
		}
		st.Attachments = convGroups(t.Attachments)
		st.Cargo = convGroups(t.Cargo)
		out = append(out, st)
	}
	return out, nil
}

func convGroups(in []xmlSpawnGroup) []SpawnGroup {
	var out []SpawnGroup
	for _, g := range in {
		grp := SpawnGroup{Chance: g.Chance, Preset: g.Preset}
		for _, it := range g.Items {
			grp.Items = append(grp.Items, SpawnItem{Name: it.Name, Chance: it.Chance})
		}
		out = append(out, grp)
	}
	return out
}

// ---- rendering + surgical write ------------------------------------------

// Render produces the <type>…</type> block for one entry, indented to match
// the DayZ-shipped file style (4 spaces).
func (s *SpawnableType) Render() string {
	var b strings.Builder
	b.WriteString(`    <type name="` + xmlAttr(s.Name) + `">` + "\n")
	if s.Hoarder {
		b.WriteString("        <hoarder/>\n")
	}
	if s.DamageMin != "" || s.DamageMax != "" {
		b.WriteString(`        <damage min="` + xmlAttr(orZero(s.DamageMin)) +
			`" max="` + xmlAttr(orZero(s.DamageMax)) + `"/>` + "\n")
	}
	for _, tag := range s.Tags {
		if strings.TrimSpace(tag) == "" {
			continue
		}
		b.WriteString(`        <tag name="` + xmlAttr(tag) + `"/>` + "\n")
	}
	renderGroups(&b, "attachments", s.Attachments)
	renderGroups(&b, "cargo", s.Cargo)
	b.WriteString("    </type>")
	return b.String()
}

func renderGroups(b *strings.Builder, tag string, groups []SpawnGroup) {
	for _, g := range groups {
		// A preset group references cfgrandompresets.xml and carries no items.
		if strings.TrimSpace(g.Preset) != "" {
			b.WriteString(`        <` + tag + ` chance="` + xmlAttr(orOne(g.Chance)) +
				`" preset="` + xmlAttr(g.Preset) + `"/>` + "\n")
			continue
		}
		items := make([]SpawnItem, 0, len(g.Items))
		for _, it := range g.Items {
			if strings.TrimSpace(it.Name) != "" {
				items = append(items, it)
			}
		}
		if len(items) == 0 {
			continue // an empty slot would just confuse DayZ — drop it
		}
		b.WriteString(`        <` + tag + ` chance="` + xmlAttr(orOne(g.Chance)) + `">` + "\n")
		for _, it := range items {
			b.WriteString(`            <item name="` + xmlAttr(it.Name) +
				`" chance="` + xmlAttr(orOne(it.Chance)) + `"/>` + "\n")
		}
		b.WriteString(`        </` + tag + ">\n")
	}
}

func orOne(s string) string {
	if strings.TrimSpace(s) == "" {
		return "1.00"
	}
	return strings.TrimSpace(s)
}

func orZero(s string) string {
	if strings.TrimSpace(s) == "" {
		return "0.0"
	}
	return strings.TrimSpace(s)
}

func xmlAttr(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

// ValidChance reports whether s is a parseable, sane probability/weight.
func ValidChance(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return true // defaulted on render
	}
	f, err := strconv.ParseFloat(s, 64)
	return err == nil && f >= 0
}

// typeBlockRe builds a regex matching one <type name="X"> block (or the
// self-closing form). <type> never nests, so a non-greedy match is exact.
func typeBlockRe(name string) *regexp.Regexp {
	return regexp.MustCompile(`(?s)[ \t]*<type\s+name="` + regexp.QuoteMeta(name) + `"\s*(?:/>|>.*?</type>)[ \t]*\r?\n?`)
}

// SaveSpawnableType writes one <type> block into cfgspawnabletypes.xml,
// replacing the existing entry with the same name or appending a new one just
// before </spawnabletypes>. Every other byte of the file is untouched.
func SaveSpawnableType(path string, st *SpawnableType) error {
	data, err := util.ReadFile(path)
	if err != nil {
		return err
	}
	src := string(data)
	block := st.Render() + "\n"

	// Match against the masked text so a commented-out <type name="AKM"> is
	// never mistaken for the live entry. Indices carry over because masking
	// preserves length.
	masked := maskComments(src)
	if loc := typeBlockRe(st.Name).FindStringIndex(masked); loc != nil {
		src = src[:loc[0]] + block + src[loc[1]:]
	} else {
		idx := strings.LastIndex(masked, "</spawnabletypes>")
		if idx < 0 {
			return fmt.Errorf("cfgspawnabletypes.xml: closing </spawnabletypes> not found")
		}
		src = src[:idx] + block + src[idx:]
	}
	return writeAtomic(path, []byte(src))
}

// typeBlockReCI is typeBlockRe with the name matched in any letter case.
func typeBlockReCI(name string) *regexp.Regexp {
	return regexp.MustCompile(`(?s)[ \t]*<type\s+name="(?i:` + regexp.QuoteMeta(name) + `)"\s*(?:/>|>.*?</type>)[ \t]*\r?\n?`)
}

var (
	reDamageEl   = regexp.MustCompile(`<damage\b[^>]*?(?:/>|>\s*</damage\s*>)`)
	reDamageLine = regexp.MustCompile(`[ \t]*<damage\b[^>]*?(?:/>|>\s*</damage\s*>)[ \t]*\r?\n?`)
	reTypeOpen   = regexp.MustCompile(`^[ \t]*<type\b[^>]*?(/?)>`)
	reFirstTag   = regexp.MustCompile(`(?m)^([ \t]*)<type\b`)
	reChildTag   = regexp.MustCompile(`(?m)^([ \t]*)<(?:damage|tag|hoarder|cargo|attachments)\b`)
)

// spawnLayout is how the file indents a <type> and its children, and its
// line end.
func spawnLayout(src string) (outer, inner, eol string) {
	outer, inner, eol = "    ", "        ", "\n"
	if strings.Contains(src, "\r\n") {
		eol = "\r\n"
	}
	m := maskComments(src)
	if f := reFirstTag.FindStringSubmatch(m); f != nil {
		outer = f[1]
	}
	if c := reChildTag.FindStringSubmatch(m); c != nil && len(c[1]) > len(outer) {
		inner = c[1]
	} else {
		inner = outer + strings.Repeat(string(outer[len(outer)-1:]), len(outer))
		if outer == "" {
			inner = "    "
		}
	}
	return
}

// SetSpawnableDamage writes the condition of the first live <type> of a name
// into its own <damage .../> element: everything else in the block — its
// cargo, attachments, comments and the file's indentation — stays. A type the
// file does not have yet gets a block of its own, laid out like the others.
func SetSpawnableDamage(path, name, min, max string) error {
	data, err := util.ReadFile(path)
	if err != nil {
		return err
	}
	src := string(data)
	masked := maskComments(src)
	el := `<damage min="` + xmlAttr(min) + `" max="` + xmlAttr(max) + `"/>`
	outer, inner, eol := spawnLayout(src)
	loc := typeBlockReCI(name).FindStringIndex(masked)
	if loc == nil {
		idx := strings.LastIndex(masked, "</spawnabletypes>")
		if idx < 0 {
			return fmt.Errorf("cfgspawnabletypes.xml: closing </spawnabletypes> not found")
		}
		block := outer + `<type name="` + xmlAttr(name) + `">` + eol + inner + el + eol + outer + "</type>" + eol
		return writeAtomic(path, []byte(src[:idx]+block+src[idx:]))
	}
	block, mb := src[loc[0]:loc[1]], masked[loc[0]:loc[1]]
	if d := reDamageEl.FindStringIndex(mb); d != nil {
		block = block[:d[0]] + el + block[d[1]:]
	} else {
		o := reTypeOpen.FindStringSubmatchIndex(mb)
		if o == nil {
			return fmt.Errorf("cfgspawnabletypes.xml: <type name=%q> not understood", name)
		}
		head := block[:o[1]]
		if o[3] > o[2] { // <type name="X"/>: open it
			head = strings.TrimSuffix(strings.TrimRight(block[:o[2]], " \t"), "/") + ">"
			block = head + eol + inner + el + eol + outer + "</type>" + block[o[1]:]
		} else {
			block = head + eol + inner + el + block[o[1]:]
		}
	}
	return writeAtomic(path, []byte(src[:loc[0]]+block+src[loc[1]:]))
}

// ClearSpawnableDamage removes the <damage .../> of the first live <type> of
// a name; a block left with nothing else in it goes (only that block).
func ClearSpawnableDamage(path, name string) error {
	data, err := util.ReadFile(path)
	if err != nil {
		return err
	}
	src := string(data)
	masked := maskComments(src)
	loc := typeBlockReCI(name).FindStringIndex(masked)
	if loc == nil {
		return nil
	}
	block, mb := src[loc[0]:loc[1]], masked[loc[0]:loc[1]]
	d := reDamageLine.FindStringIndex(mb)
	if d == nil {
		return nil
	}
	block, mb = block[:d[0]]+block[d[1]:], mb[:d[0]]+mb[d[1]:]
	// Nothing left but the <type> tags (and comments): the block goes.
	if strings.Count(mb, "<") <= 2 {
		block = ""
	}
	return writeAtomic(path, []byte(src[:loc[0]]+block+src[loc[1]:]))
}

// DeleteSpawnableType removes every live <type> block with this name and
// returns how many were removed. Commented-out blocks are left alone: an admin
// who disabled an entry by commenting it out did not ask for it to be erased.
func DeleteSpawnableType(path, name string) (int, error) {
	data, err := util.ReadFile(path)
	if err != nil {
		return 0, err
	}
	src := string(data)
	locs := typeBlockRe(name).FindAllStringIndex(maskComments(src), -1)
	if len(locs) == 0 {
		return 0, nil
	}
	// Splice back to front so earlier indices stay valid.
	for i := len(locs) - 1; i >= 0; i-- {
		src = src[:locs[i][0]] + src[locs[i][1]:]
	}
	return len(locs), writeAtomic(path, []byte(src))
}

func writeAtomic(path string, data []byte) error {
	_ = util.BackupBeforeWrite(path)
	defer forgetParsed(path)
	return util.WriteFile(path, data, 0o644)
}
