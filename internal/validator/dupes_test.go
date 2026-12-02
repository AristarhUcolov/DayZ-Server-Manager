// Copyright (c) 2026 Aristarh Ucolov.
package validator

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	dztypes "dayzmanager/internal/types"
)

// Every way something gets in twice is found; Auto-fix removes what is the
// same twice and merges what DayZ merges itself, and never changes what the
// game ends up using: an item a later file changes is an override and stays.
func TestEveryKindOfDuplicateIsFixed(t *testing.T) {
	dir := t.TempDir()
	mission := "dayzOffline.test"
	md := filepath.Join(dir, "mpmissions", mission)
	ty := func(items ...string) string {
		var b strings.Builder
		b.WriteString("<?xml version=\"1.0\"?>\n<types>\n")
		for _, it := range items {
			b.WriteString("    " + it + "\n")
		}
		b.WriteString("</types>\n")
		return b.String()
	}
	item := func(name string, nominal int) string {
		return `<type name="` + name + `"><nominal>` + itoa(nominal) + `</nominal><lifetime>3600</lifetime></type>`
	}
	write(t, filepath.Join(md, "cfgeconomycore.xml"), `<?xml version="1.0"?>
<economycore>
    <ce folder="moded_types">
        <file name="a.xml" type="types" />
        <file name="b.xml" type="types" />
        <file name="a.xml" type="types" />
    </ce>
    <ce folder="expansion_ce">
        <file name="exp_types.xml" type="types" />
        <file name="exp_events.xml" type="events" />
    </ce>
</economycore>
`)
	base := ty(item("carp", 3), item("AKM", 5),
		// One item twice in types.xml: the second gives only a new nominal.
		`<type name="Apple"><nominal>10</nominal><lifetime>900</lifetime><usage name="Farm"/></type>`,
		`<type name="Apple"><nominal>20</nominal></type>`)
	write(t, filepath.Join(md, "db", "types.xml"), base)
	// a.xml: its own item, an unchanged repeat of AKM, an override of carp.
	write(t, filepath.Join(md, "moded_types", "a.xml"), ty(item("ModA", 1), item("AKM", 5), item("carp", 9)))
	// b.xml: its own item and an unchanged repeat of a.xml's ModA.
	write(t, filepath.Join(md, "moded_types", "b.xml"), ty(item("ModB", 2), item("ModA", 1)))
	// A copy of a.xml saved by Explorer (CRLF): set aside, not deleted.
	write(t, filepath.Join(md, "moded_types", "a - Copy.xml"), strings.ReplaceAll(ty(item("ModA", 1), item("AKM", 5), item("carp", 9)), "\n", "\r\n"))
	// exp_types.xml: an override of b.xml's ModB.
	write(t, filepath.Join(md, "expansion_ce", "exp_types.xml"), ty(item("ExpItem", 1), item("ModB", 7)))
	write(t, filepath.Join(md, "db", "events.xml"), `<events>
    <event name="E1"><nominal>1</nominal></event>
    <event name="E2"><nominal>2</nominal></event>
    <!-- <event name="E1"><nominal>9</nominal></event> stays: a comment -->
    <event name="E1"><nominal>1</nominal></event>
    <event name="E4"><nominal>4</nominal></event>
    <event name="E4"><nominal>5</nominal></event>
</events>
`)
	write(t, filepath.Join(md, "expansion_ce", "exp_events.xml"), `<events>
    <event name="E2"><nominal>2</nominal></event>
    <event name="E3"><nominal>1</nominal></event>
    <event name="E4"><nominal>8</nominal></event>
</events>
`)
	write(t, filepath.Join(md, "cfgeventspawns.xml"), `<?xml version="1.0"?>
<eventposdef>
    <event name="E1"><pos x="1" z="2" a="0"/><pos x="1" z="2" a="0"/></event>
    <event name="E3"><pos x="5" z="5" a="0"/></event>
    <event name="E3"><pos x="5" z="5" a="0"/></event>
    <event name="E2"><pos x="7" z="7" a="0"/></event>
    <event name="E2"><pos x="8" z="8" a="0"/></event>
</eventposdef>
`)
	write(t, filepath.Join(md, "cfgrandompresets.xml"), `<randompresets>
    <cargo chance="0.5" name="food"><item name="Apple" chance="1"/></cargo>
    <attachments chance="0.5" name="food"><item name="Scope" chance="1"/></attachments>
    <cargo chance="0.5" name="food"><item name="Apple" chance="1"/></cargo>
    <cargo chance="0.2" name="tools"><item name="Pliers" chance="1"/></cargo>
    <cargo chance="0.9" name="tools"><item name="Hammer" chance="1"/></cargo>
</randompresets>
`)
	write(t, filepath.Join(md, "cfgspawnabletypes.xml"), `<spawnabletypes>
    <type name="AKM"><attachments chance="0.5"><item name="AK_Suppressor" chance="1"/></attachments></type>
    <type name="AKM"><attachments chance="0.5"><item name="AK_Suppressor" chance="1"/></attachments></type>
    <type name="M4A1"><cargo chance="1"/></type>
    <type name="M4A1"><cargo chance="0.5"/></type>
</spawnabletypes>
`)
	write(t, filepath.Join(dir, "serverDZ.cfg"), "hostname = \"A\";\nmaxPlayers = 10;\npassword = \"\";\nmaxPlayers = 60; // the real one\n")
	o := Options{ServerDir: dir, Mission: mission, ServerCfg: "serverDZ.cfg"}

	is, err := ValidateWith(o)
	if err != nil {
		t.Fatal(err)
	}
	type want struct{ n, fixable int }
	expect := map[string]want{
		"ce.duplicate": {1, 1}, "types.copy": {1, 1}, "types.duplicate": {1, 1},
		// a.xml repeats AKM (types.xml), b.xml repeats ModA (a.xml).
		"types.crossdup": {2, 2},
		// a.xml overrides carp, exp_types.xml overrides ModB.
		"types.override": {2, 0},
		// E1 identical (fixable), E4 differing (the admin's).
		"events.duplicate": {2, 1},
		"events.crossdup":  {1, 1}, // exp_events.xml repeats E2 unchanged
		"events.override":  {1, 0}, // and changes E4
		// E3 identical (fixable), E2 differing (the admin's).
		"eventspawns.duplicate": {2, 1}, "eventspawns.samePos": {1, 1},
		"presets.duplicate": {2, 1}, "spawnable.duplicate": {2, 1},
		"cfg.duplicateKey": {1, 1},
	}
	got := map[string]want{}
	for _, i := range is {
		w := got[i.Code]
		w.n++
		if i.Fix != "" {
			w.fixable++
		}
		got[i.Code] = w
	}
	for code, w := range expect {
		if got[code] != w {
			t.Errorf("%s: %+v, want %+v", code, got[code], w)
		}
	}
	for _, i := range is {
		if (i.Code == "types.override" || i.Code == "events.override") && i.Severity != SevInfo {
			t.Errorf("an override is reported as %s", i.Severity)
		}
	}

	fixed, err := AutoFixWith(o, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(fixed) < 9 {
		t.Errorf("only %d repairs: %v", len(fixed), Texts(fixed))
	}
	is, err = ValidateWith(o)
	if err != nil {
		t.Fatal(err)
	}
	left := map[string]int{}
	for _, i := range is {
		if i.Fix != "" {
			left[i.Code]++
		}
	}
	for code, n := range left {
		if _, ours := expect[code]; ours && n > 0 {
			t.Errorf("%s still fixable after Auto-fix: %d", code, n)
		}
	}
	codes := codes(is)
	for _, c := range []string{"types.override", "events.override", "events.duplicate", "eventspawns.duplicate", "presets.duplicate", "spawnable.duplicate"} {
		if codes[c] != 1 && !(c == "types.override" && codes[c] == 2) {
			t.Errorf("%s: %d left, the differing ones must stay reported", c, codes[c])
		}
	}

	load := func(p string) *dztypes.TypesDoc {
		doc, err := dztypes.Load(p)
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	names := func(doc *dztypes.TypesDoc) string {
		var n []string
		for _, x := range doc.Types {
			n = append(n, x.Name)
		}
		return strings.Join(n, ",")
	}
	// types.xml: Apple merged into the entry DayZ uses (nominal 20 over the
	// first's lifetime and usage); nothing else touched.
	bt := load(filepath.Join(md, "db", "types.xml"))
	if names(bt) != "carp,AKM,Apple" {
		t.Errorf("types.xml has %s", names(bt))
	}
	if ap := bt.Find("Apple"); ap == nil || *ap.Nominal != 20 || ap.Lifetime == nil || *ap.Lifetime != 900 || len(ap.Usages) != 1 {
		t.Errorf("Apple not merged into what DayZ uses: %+v", ap)
	}
	// a.xml keeps its override of carp; the unchanged AKM is gone.
	at := load(filepath.Join(md, "moded_types", "a.xml"))
	if names(at) != "ModA,carp" || *at.Find("carp").Nominal != 9 {
		t.Errorf("a.xml has %s", names(at))
	}
	if n := names(load(filepath.Join(md, "moded_types", "b.xml"))); n != "ModB" {
		t.Errorf("b.xml has %s", n)
	}
	if n := names(load(filepath.Join(md, "expansion_ce", "exp_types.xml"))); n != "ExpItem,ModB" {
		t.Errorf("exp_types.xml has %s (an override must stay)", n)
	}
	if _, err := os.Stat(filepath.Join(md, "moded_types", "a - Copy.xml")); !os.IsNotExist(err) {
		t.Error("the copy is still in moded_types")
	}
	if m, _ := filepath.Glob(filepath.Join(md, "moded_types", "a - Copy.xml.bak.*")); len(m) != 1 {
		t.Errorf("the copy was not set aside: %v", m)
	}
	eco, _ := os.ReadFile(filepath.Join(md, "cfgeconomycore.xml"))
	if strings.Count(string(eco), `name="a.xml"`) != 1 || !strings.Contains(string(eco), `name="b.xml"`) {
		t.Errorf("cfgeconomycore.xml:\n%s", eco)
	}
	ev, _ := os.ReadFile(filepath.Join(md, "db", "events.xml"))
	if strings.Count(string(ev), `<event name="E1"><nominal>1</nominal></event>`) != 1 || strings.Count(string(ev), `name="E4"`) != 2 ||
		!strings.Contains(string(ev), "stays: a comment") {
		t.Errorf("events.xml:\n%s", ev)
	}
	xe, _ := os.ReadFile(filepath.Join(md, "expansion_ce", "exp_events.xml"))
	if strings.Contains(string(xe), `"E2"`) || !strings.Contains(string(xe), `"E3"`) || !strings.Contains(string(xe), `"E4"`) {
		t.Errorf("exp_events.xml:\n%s", xe)
	}
	sp, _ := os.ReadFile(filepath.Join(md, "cfgeventspawns.xml"))
	if strings.Count(string(sp), `name="E3"`) != 1 || strings.Count(string(sp), `name="E2"`) != 2 || strings.Count(string(sp), `x="1" z="2"`) != 1 {
		t.Errorf("cfgeventspawns.xml:\n%s", sp)
	}
	pr, _ := os.ReadFile(filepath.Join(md, "cfgrandompresets.xml"))
	if strings.Count(string(pr), "Apple") != 1 || !strings.Contains(string(pr), "Pliers") || !strings.Contains(string(pr), "Hammer") || !strings.Contains(string(pr), "Scope") {
		t.Errorf("cfgrandompresets.xml:\n%s", pr)
	}
	st, _ := os.ReadFile(filepath.Join(md, "cfgspawnabletypes.xml"))
	if strings.Count(string(st), `name="AKM"`) != 1 || strings.Count(string(st), `name="M4A1"`) != 2 {
		t.Errorf("cfgspawnabletypes.xml:\n%s", st)
	}
	cfg, _ := os.ReadFile(filepath.Join(dir, "serverDZ.cfg"))
	if strings.Contains(string(cfg), "maxPlayers = 10;") || !strings.Contains(string(cfg), "maxPlayers = 60;") {
		t.Errorf("serverDZ.cfg:\n%s", cfg)
	}

	// Nothing left to do: a second run changes nothing.
	if again, err := AutoFixWith(o, nil); err != nil || len(again) != 0 {
		t.Errorf("second run: %v %v", Texts(again), err)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

// A, B, A: the last A brings A back over B, so it is not a removable repeat —
// in one events file, in one types file (merged, in order) and for a file
// registered twice with a file in between that changes the same entries.
func TestRepeatsThatChangeTheOutcomeStay(t *testing.T) {
	blocks := xmlBlocks(`<events>
<event name="E"><nominal>1</nominal></event>
<event name="E"><nominal>2</nominal></event>
<event name="E"><nominal>1</nominal></event>
<event name="F"><nominal>1</nominal></event>
<event name="F"><nominal>1</nominal></event>
<event name="F"><nominal>3</nominal></event>
</events>`, reEventBlock)
	same, differ := sameRepeats(blocks)
	if len(same) != 1 || same[0].name != "F" || strings.Join(differ, ",") != "E,F" {
		t.Fatalf("same %v, differ %v", blockNames(same), differ)
	}

	dir := t.TempDir()
	p := filepath.Join(dir, "types.xml")
	write(t, p, `<types>
    <type name="Apple"><nominal>10</nominal><lifetime>900</lifetime></type>
    <type name="Apple"><nominal>20</nominal><restock>60</restock></type>
    <type name="Apple"><nominal>10</nominal><lifetime>900</lifetime></type>
</types>
`)
	if _, err := fixTypesInFile(p); err != nil {
		t.Fatal(err)
	}
	doc, err := dztypes.Load(p)
	if err != nil || len(doc.Types) != 1 {
		t.Fatalf("%v %+v", err, doc)
	}
	// What DayZ reads: 10/900, then 20 + restock 60, then 10/900 again.
	if a := doc.Types[0]; *a.Nominal != 10 || *a.Lifetime != 900 || a.Restock == nil || *a.Restock != 60 {
		t.Fatalf("merged %+v", a)
	}

	md := filepath.Join(dir, "mpmissions", "m.w")
	write(t, filepath.Join(md, "cfgeconomycore.xml"), `<economycore>
    <ce folder="ce">
        <file name="a.xml" type="types" />
        <file name="b.xml" type="types" />
        <file name="a.xml" type="types" />
        <file name="c.xml" type="types" />
        <file name="d.xml" type="types" />
        <file name="c.xml" type="types" />
    </ce>
</economycore>
`)
	write(t, filepath.Join(md, "db", "types.xml"), `<types></types>`)
	write(t, filepath.Join(md, "ce", "a.xml"), `<types><type name="X"><nominal>1</nominal></type></types>`)
	write(t, filepath.Join(md, "ce", "b.xml"), `<types><type name="X"><nominal>2</nominal></type></types>`)
	write(t, filepath.Join(md, "ce", "c.xml"), `<types><type name="Y"><nominal>1</nominal></type></types>`)
	write(t, filepath.Join(md, "ce", "d.xml"), `<types><type name="Y"><nominal>1</nominal></type><type name="Z"><nominal>1</nominal></type></types>`)
	var conflict, fixable []string
	for _, i := range checkCEDuplicates(md) {
		if i.Fix != "" {
			fixable = append(fixable, i.Args["file"])
		} else if i.Key == "ce.dupConflict" && i.Args["other"] == "ce/b.xml" {
			conflict = append(conflict, i.Args["file"])
		}
	}
	// a.xml: b.xml between the two changes X. c.xml: d.xml says the same Y.
	if strings.Join(conflict, ",") != "ce/a.xml" || strings.Join(fixable, ",") != "ce/c.xml" {
		t.Fatalf("conflict %v, fixable %v", conflict, fixable)
	}
	if _, err := fixCEDuplicates(Options{ServerDir: dir, Mission: "m.w"}); err != nil {
		t.Fatal(err)
	}
	eco, _ := os.ReadFile(filepath.Join(md, "cfgeconomycore.xml"))
	if strings.Count(string(eco), `"a.xml"`) != 2 || strings.Count(string(eco), `"c.xml"`) != 1 {
		t.Fatalf("cfgeconomycore.xml:\n%s", eco)
	}
}

// A setting set twice where one of them spans lines is reported but left to
// the admin: removing half an array would break the file.
func TestCfgDuplicateKeyOnSeveralLinesIsNotAutoFixed(t *testing.T) {
	lines, keys := cfgDupLines("motd[] = {\n  \"a\"\n};\nmotd[] = {\"b\"};\nhostname = \"x;y\";\nhostname = \"z\";\n")
	if len(lines) != 0 || len(keys) != 0 {
		t.Fatalf("lines %v keys %v", lines, keys)
	}
}

// The merge follows the economy's rule: elements given later replace the
// earlier ones, any usage/value/tag replaces all of them.
func TestMergeType(t *testing.T) {
	a := dztypes.Type{Name: "X", Nominal: intp(1), Lifetime: intp(100), Usages: []dztypes.NamedRef{{Name: "Farm"}}, Tags: []dztypes.NamedRef{{Name: "shelves"}}}
	b := dztypes.Type{Name: "X", Nominal: intp(5), Usages: []dztypes.NamedRef{{Name: "Town"}, {Name: "Village"}}}
	mergeType(&a, b)
	if *a.Nominal != 5 || *a.Lifetime != 100 || len(a.Usages) != 2 || a.Usages[0].Name != "Town" || len(a.Tags) != 1 {
		t.Fatalf("merged %+v", a)
	}
	*b.Nominal = 7
	if *a.Nominal != 5 {
		t.Fatal("the merge shares a pointer with the later entry")
	}
}

func intp(v int) *int { return &v }
