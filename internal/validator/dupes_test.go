// Copyright (c) 2026 Aristarh Ucolov.
package validator

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	dztypes "dayzmanager/internal/types"
)

// Every way something gets in twice is found, each is repairable, and after
// one Auto-fix none is left — with the first loaded copy kept every time and
// types.xml never touched.
func TestEveryKindOfDuplicateIsFixed(t *testing.T) {
	dir := t.TempDir()
	mission := "dayzOffline.test"
	md := filepath.Join(dir, "mpmissions", mission)
	ty := func(names ...string) string {
		var b strings.Builder
		b.WriteString("<?xml version=\"1.0\"?>\n<types>\n")
		for _, n := range names {
			b.WriteString("    <type name=\"" + n + "\">\n        <nominal>1</nominal>\n    </type>\n")
		}
		b.WriteString("</types>\n")
		return b.String()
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
	base := ty("carp", "AKM")
	write(t, filepath.Join(md, "db", "types.xml"), base)
	write(t, filepath.Join(md, "moded_types", "a.xml"), ty("ModA", "AKM"))
	write(t, filepath.Join(md, "moded_types", "b.xml"), ty("ModB", "ModA"))
	// A copy saved by Explorer — CRLF line ends do not hide it.
	write(t, filepath.Join(md, "moded_types", "a - Copy.xml"), strings.ReplaceAll(ty("ModA", "AKM"), "\n", "\r\n"))
	write(t, filepath.Join(md, "expansion_ce", "exp_types.xml"), ty("ExpItem", "ModB"))
	write(t, filepath.Join(md, "db", "events.xml"), `<events>
    <event name="E1"><nominal>1</nominal></event>
    <event name="E2"><nominal>2</nominal></event>
    <!-- <event name="E1"><nominal>9</nominal></event> stays: a comment -->
    <event name="E1"><nominal>3</nominal></event>
</events>
`)
	write(t, filepath.Join(md, "expansion_ce", "exp_events.xml"), `<events>
    <event name="E2"><nominal>5</nominal></event>
    <event name="E3"><nominal>1</nominal></event>
</events>
`)
	write(t, filepath.Join(md, "cfgeventspawns.xml"), `<?xml version="1.0"?>
<eventposdef>
    <event name="E1"><pos x="1" z="2" a="0"/><pos x="1" z="2" a="0"/></event>
    <event name="E3"><pos x="5" z="5" a="0"/></event>
    <event name="E1"><pos x="3" z="4" a="0"/></event>
</eventposdef>
`)
	write(t, filepath.Join(md, "cfgrandompresets.xml"), `<randompresets>
    <cargo chance="0.5" name="food"><item name="Apple" chance="1"/></cargo>
    <attachments chance="0.5" name="food"><item name="Scope" chance="1"/></attachments>
    <cargo chance="0.9" name="FOOD"><item name="Pear" chance="1"/></cargo>
</randompresets>
`)
	write(t, filepath.Join(dir, "serverDZ.cfg"), "hostname = \"A\";\nmaxPlayers = 10;\npassword = \"\";\nmaxPlayers = 60; // the real one\n")
	o := Options{ServerDir: dir, Mission: mission, ServerCfg: "serverDZ.cfg"}

	is, err := ValidateWith(o)
	if err != nil {
		t.Fatal(err)
	}
	c := codes(is)
	want := map[string]int{
		"ce.duplicate": 1, "types.copy": 1, "types.crossdup": 3, "events.duplicate": 1, "events.crossdup": 1,
		"eventspawns.duplicate": 1, "eventspawns.samePos": 1, "presets.duplicate": 1, "cfg.duplicateKey": 1,
	}
	for code, n := range want {
		if c[code] != n {
			t.Errorf("%s: %d issues, want %d (all: %v)", code, c[code], n, c)
		}
	}
	for _, i := range is {
		if _, ok := want[i.Code]; ok && i.Fix == "" {
			t.Errorf("%s has no repair: %s", i.Code, i.Message)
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
	c = codes(is)
	for code := range want {
		if c[code] != 0 {
			t.Errorf("%s left after Auto-fix: %d", code, c[code])
		}
	}
	if c["moded.unregistered"] != 0 {
		t.Errorf("the copy was registered instead of set aside: %v", c)
	}

	names := func(p string) string {
		doc, err := dztypes.Load(p)
		if err != nil {
			t.Fatal(err)
		}
		var n []string
		for _, x := range doc.Types {
			n = append(n, x.Name)
		}
		return strings.Join(n, ",")
	}
	if b, _ := os.ReadFile(filepath.Join(md, "db", "types.xml")); string(b) != base {
		t.Error("types.xml was touched")
	}
	for p, want := range map[string]string{
		filepath.Join(md, "moded_types", "a.xml"):          "ModA",
		filepath.Join(md, "moded_types", "b.xml"):          "ModB",
		filepath.Join(md, "expansion_ce", "exp_types.xml"): "ExpItem",
	} {
		if got := names(p); got != want {
			t.Errorf("%s keeps %q, want %q", filepath.Base(p), got, want)
		}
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
	if strings.Contains(string(ev), "<nominal>3</nominal>") || !strings.Contains(string(ev), "<nominal>1</nominal>") ||
		!strings.Contains(string(ev), "stays: a comment") {
		t.Errorf("events.xml:\n%s", ev)
	}
	xe, _ := os.ReadFile(filepath.Join(md, "expansion_ce", "exp_events.xml"))
	if strings.Contains(string(xe), `"E2"`) || !strings.Contains(string(xe), `"E3"`) {
		t.Errorf("exp_events.xml:\n%s", xe)
	}
	sp, err := dztypes.LoadEventSpawns(filepath.Join(md, "cfgeventspawns.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if e1 := sp.Find("E1"); len(sp.Events) != 2 || e1 == nil || len(e1.Pos) != 2 {
		t.Errorf("event spawns: %+v", sp.Events)
	}
	pr, _ := os.ReadFile(filepath.Join(md, "cfgrandompresets.xml"))
	if strings.Contains(string(pr), "Pear") || !strings.Contains(string(pr), "Apple") || !strings.Contains(string(pr), "Scope") {
		t.Errorf("cfgrandompresets.xml:\n%s", pr)
	}
	cfg, _ := os.ReadFile(filepath.Join(dir, "serverDZ.cfg"))
	if strings.Contains(string(cfg), "maxPlayers = 10;") || !strings.Contains(string(cfg), "maxPlayers = 60;") {
		t.Errorf("serverDZ.cfg:\n%s", cfg)
	}

	// Nothing left: a second run changes nothing.
	if again, err := AutoFixWith(o, nil); err != nil || len(again) != 0 {
		t.Errorf("second run: %v %v", Texts(again), err)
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
