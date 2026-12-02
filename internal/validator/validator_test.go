// Copyright (c) 2026 Aristarh Ucolov.
package validator

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"

	dztypes "dayzmanager/internal/types"
)

func TestWhitelistLimitsInsertsAndStaysValid(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cfglimitsdefinition.xml")
	original := `<?xml version="1.0" encoding="UTF-8"?>
<lists>
	<categories>
		<category name="weapons"/>
	</categories>
	<tags>
		<tag name="floor"/>
	</tags>
	<usageflags>
		<usage name="Military"/>
	</usageflags>
	<valueflags>
		<value name="Tier1"/>
	</valueflags>
</lists>
`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}

	miss := map[string]map[string]string{
		"category": {"food": "Food"},
		"usage":    {"custom": "Custom"},
		"value":    {},
		"tag":      {"shelf": "Shelf"},
	}
	written, err := whitelistLimits(path, miss)
	if err != nil {
		t.Fatal(err)
	}
	// AutoFix reports from this map, so it must describe what really landed.
	if len(written["category"]) != 1 || len(written["usage"]) != 1 || len(written["tag"]) != 1 {
		t.Errorf("written set does not match the insertions: %#v", written)
	}
	if len(written["value"]) != 0 {
		t.Errorf("reported a value insertion that was never requested: %#v", written["value"])
	}

	data, _ := os.ReadFile(path)
	s := string(data)
	for _, want := range []string{`name="Food"`, `name="Custom"`, `name="Shelf"`} {
		if !strings.Contains(s, want) {
			t.Errorf("missing inserted %s\n%s", want, s)
		}
	}
	// Must still be well-formed XML.
	if err := xml.Unmarshal(data, new(struct {
		XMLName xml.Name `xml:"lists"`
	})); err != nil {
		t.Fatalf("result is not valid XML: %v", err)
	}
	// A .bak of the original must exist.
	if _, err := os.Stat(path + ".bak"); err != nil {
		// util.BackupBeforeWrite may name it differently; just ensure the
		// original content is recoverable somewhere in the dir.
		entries, _ := os.ReadDir(dir)
		found := false
		for _, e := range entries {
			if strings.Contains(e.Name(), "cfglimitsdefinition") && strings.Contains(e.Name(), "bak") {
				found = true
			}
		}
		if !found {
			t.Error("no backup file written before edit")
		}
	}
}

// AutoFix must register a moded_types file that is present on disk but missing
// from cfgeconomycore.xml — the #1 "my custom loot doesn't spawn" cause — while
// leaving the already-registered one alone. This runs even when there is no
// cfglimitsdefinition.xml (the two fixes are independent).
func TestAutoFixRegistersUnregisteredModedFile(t *testing.T) {
	dir := t.TempDir()
	mission := "dayzOffline.test"
	missionDir := filepath.Join(dir, "mpmissions", mission)
	moded := filepath.Join(missionDir, "moded_types")
	if err := os.MkdirAll(moded, 0o755); err != nil {
		t.Fatal(err)
	}
	eco := filepath.Join(missionDir, "cfgeconomycore.xml")
	os.WriteFile(eco, []byte(`<?xml version="1.0" encoding="UTF-8"?>
<economycore>
    <ce folder="moded_types">
        <file name="registered.xml" type="types" />
    </ce>
</economycore>
`), 0o644)
	typesXML := `<?xml version="1.0"?><types><type name="X"><nominal>1</nominal></type></types>`
	os.WriteFile(filepath.Join(moded, "registered.xml"), []byte(typesXML), 0o644)
	// Its own items: a copy of registered.xml would be set aside instead.
	os.WriteFile(filepath.Join(moded, "custom.xml"), []byte(strings.Replace(typesXML, `"X"`, `"Y"`, 1)), 0o644)

	fixed, err := AutoFix(dir, mission)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(Texts(fixed), "\n"), "custom.xml") {
		t.Errorf("custom.xml was not reported as registered: %v", fixed)
	}
	reg, err := dztypes.RegisteredInModed(eco)
	if err != nil {
		t.Fatal(err)
	}
	if !reg["custom.xml"] {
		t.Error("custom.xml is still not registered in cfgeconomycore.xml")
	}
	if !reg["registered.xml"] {
		t.Error("the already-registered file was lost")
	}
	// A second run is a no-op: nothing left to register.
	again, err := AutoFix(dir, mission)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range Texts(again) {
		if strings.Contains(s, "cfgeconomycore") {
			t.Errorf("second AutoFix re-registered something: %q", s)
		}
	}
}

// AutoFix strips moded_types entries that repeat a types.xml item unchanged
// (types.xml untouched), keeps the ones that change it (an override is how
// a mod changes loot) and drops cfgeventspawns positions for events that
// events.xml no longer defines.
func TestAutoFixRemovesCrossFileDupesAndOrphanSpawns(t *testing.T) {
	dir := t.TempDir()
	mission := "dayzOffline.test"
	missionDir := filepath.Join(dir, "mpmissions", mission)
	moded := filepath.Join(missionDir, "moded_types")
	db := filepath.Join(missionDir, "db")
	for _, d := range []string{moded, db} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(missionDir, "cfgeconomycore.xml"), []byte(`<?xml version="1.0"?>
<economycore><ce folder="moded_types"><file name="mod.xml" type="types" /></ce></economycore>`), 0o644)
	os.WriteFile(filepath.Join(db, "types.xml"), []byte(
		`<?xml version="1.0"?><types><type name="carp"><nominal>3</nominal></type><type name="pike"><nominal>3</nominal></type></types>`), 0o644)
	// The mod repeats vanilla "carp" unchanged, changes "pike" and adds "ModItem".
	os.WriteFile(filepath.Join(moded, "mod.xml"), []byte(
		`<?xml version="1.0"?><types><type name="carp">
	<nominal>3</nominal>
</type><type name="pike"><nominal>9</nominal></type><type name="ModItem"><nominal>1</nominal></type></types>`), 0o644)
	os.WriteFile(filepath.Join(db, "events.xml"), []byte(
		`<events><event name="Good"><nominal>1</nominal></event></events>`), 0o644)
	os.WriteFile(filepath.Join(missionDir, "cfgeventspawns.xml"), []byte(
		`<?xml version="1.0"?><eventposdef><event name="Good"><pos x="1" z="2"/></event><event name="Ghost"><pos x="3" z="4"/></event></eventposdef>`), 0o644)

	if _, err := AutoFix(dir, mission); err != nil {
		t.Fatal(err)
	}

	modDoc, err := dztypes.Load(filepath.Join(moded, "mod.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if modDoc.Find("carp") != nil {
		t.Error("the unchanged repeat of \"carp\" was not removed from the moded file")
	}
	if p := modDoc.Find("pike"); p == nil || *p.Nominal != 9 {
		t.Error("the mod's override of \"pike\" was removed — it is how the mod changes loot")
	}
	if modDoc.Find("ModItem") == nil {
		t.Error("the mod's own \"ModItem\" was wrongly removed")
	}
	baseDoc, _ := dztypes.Load(filepath.Join(db, "types.xml"))
	if baseDoc.Find("carp") == nil {
		t.Error("types.xml was touched — its \"carp\" must stay")
	}
	spDoc, err := dztypes.LoadEventSpawns(filepath.Join(missionDir, "cfgeventspawns.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if spDoc.Find("Ghost") != nil {
		t.Error("orphan spawn positions for \"Ghost\" were not removed")
	}
	if spDoc.Find("Good") == nil {
		t.Error("valid spawn positions for \"Good\" were wrongly removed")
	}
}

// The shape BI actually ships: <user> nested inside <usageflags>/<valueflags>.
// The old parser looked for <user> at the root and silently merged nothing, so
// every types entry using a group name was about to be reported as unknown.
func TestMergeUserLimitsParsesTheRealSchema(t *testing.T) {
	dir := t.TempDir()
	up := filepath.Join(dir, "cfglimitsdefinitionuser.xml")
	os.WriteFile(up, []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<user_lists>
    <usageflags>
        <user name="TownVillage">
            <usage name="Town" />
            <usage name="Village" />
        </user>
    </usageflags>
    <valueflags>
        <user name="Tier1234">
            <value name="Tier1" />
            <value name="Tier4" />
        </user>
    </valueflags>
</user_lists>`), 0o644)

	l := newLimits()
	mergeUserLimits(l, up)
	if !l.usages["townvillage"] {
		t.Error("usage group TownVillage was not merged")
	}
	if !l.values["tier1234"] {
		t.Error("value group Tier1234 was not merged")
	}
	// A usage group is not a valid <value>; keeping them separate turns a
	// swallowed mistake back into a reported one.
	if l.values["townvillage"] {
		t.Error("usage group leaked into the value set")
	}
}

// The flat hand-written variant must keep working.
func TestMergeUserLimitsAcceptsFlatVariant(t *testing.T) {
	dir := t.TempDir()
	up := filepath.Join(dir, "cfglimitsdefinitionuser.xml")
	os.WriteFile(up, []byte(`<lists><user name="Tier1234"><value name="Tier1"/></user></lists>`), 0o644)
	l := newLimits()
	mergeUserLimits(l, up)
	if !l.usages["tier1234"] || !l.values["tier1234"] {
		t.Fatal("flat user group not merged into usages/values")
	}
}

func ptr(v int) *int { return &v }

func TestCheckTypeSanity(t *testing.T) {
	cases := []struct {
		name  string
		ty    dztypes.Type
		wants string // substring the message must contain; "" = no issue
	}{
		{"min above nominal", dztypes.Type{Name: "AKM", Nominal: ptr(13), Min: ptr(18)}, "greater than nominal"},
		// The guard that keeps this quiet on vanilla: 172 chernarusplus types
		// legitimately read nominal=0 min=1.
		{"nominal zero is fine", dztypes.Type{Name: "Nail", Nominal: ptr(0), Min: ptr(1)}, ""},
		{"lifetime zero with nominal", dztypes.Type{Name: "Rag", Nominal: ptr(5), Lifetime: ptr(0)}, "despawns the instant"},
		{"lifetime zero without nominal is fine", dztypes.Type{Name: "Wreck", Nominal: ptr(0), Lifetime: ptr(0)}, ""},
		{"inverted quant", dztypes.Type{Name: "Can", QuantMin: ptr(80), QuantMax: ptr(20)}, "greater than quantmax"},
		{"quant -1 is fine", dztypes.Type{Name: "Can", QuantMin: ptr(-1), QuantMax: ptr(-1)}, ""},
		{"quant out of range", dztypes.Type{Name: "Mag", QuantMin: ptr(30), QuantMax: ptr(300)}, "percentage"},
		{"empty name", dztypes.Type{Name: "   ", Nominal: ptr(1)}, "empty name attribute"},
		{"negative restock", dztypes.Type{Name: "X", Restock: ptr(-5)}, "negative"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := checkTypeSanity("types.xml", &c.ty)
			if c.wants == "" {
				if len(got) != 0 {
					t.Fatalf("expected no issue, got %v", got)
				}
				return
			}
			if len(got) == 0 {
				t.Fatalf("expected an issue containing %q, got none", c.wants)
			}
			if !strings.Contains(got[0].Message, c.wants) {
				t.Fatalf("message %q does not contain %q", got[0].Message, c.wants)
			}
		})
	}
}

// One misspelled usage shared by many types must produce one line, not one per
// type — otherwise a single mod typo buries every other finding.
func TestUnknownRefsAreAggregated(t *testing.T) {
	l := newLimits()
	l.loaded = true
	l.usages["military"] = true

	agg := newUnknownAgg()
	for _, n := range []string{"AKM", "M4", "Mosin"} {
		agg.collect("types.xml", &dztypes.Type{
			Name:   n,
			Usages: []dztypes.NamedRef{{Name: "Miltary"}},
		}, l)
	}
	got := agg.issues()
	if len(got) != 1 {
		t.Fatalf("expected 1 aggregated issue, got %d: %v", len(got), got)
	}
	if !strings.Contains(got[0].Message, "3 types") {
		t.Errorf("aggregated message should carry the count, got %q", got[0].Message)
	}
}

func TestCheckEvents(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "db"), 0o755)
	ev := filepath.Join(dir, "db", "events.xml")
	os.WriteFile(ev, []byte(`<events>
  <event name="Good"><nominal>5</nominal><min>1</min><max>10</max><active>1</active></event>
  <event name="Ambient"><nominal>5</nominal><min>100</min><max>0</max><active>1</active></event>
  <event name="Bad"><nominal>5</nominal><min>10</min><max>5</max><active>1</active></event>
  <event name="Off"><nominal>7</nominal><active>0</active></event>
  <event name="Good"><nominal>1</nominal><active>1</active></event>
</events>`), 0o644)
	sp := filepath.Join(dir, "cfgeventspawns.xml")
	os.WriteFile(sp, []byte(`<eventposdef>
  <event name="Good"><pos x="1" z="2"/></event>
  <event name="Ghost"><pos x="1" z="2"/></event>
</eventposdef>`), 0o644)

	got := append(checkEvents(dir), checkEventsDupes(dir)...)
	joined := ""
	for _, i := range got {
		joined += i.Message + "\n"
	}
	for _, want := range []string{
		`event "Good" is in this file twice with different settings`,
		`event "Bad": min (10) is greater than max (5)`,
		`spawn positions are defined for event "Ghost"`,
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in:\n%s", want, joined)
		}
	}
	// max="0" means unlimited — vanilla ambient events read min=100 max=0 and
	// must not be flagged.
	if strings.Contains(joined, `event "Ambient"`) {
		t.Errorf("max=0 (unlimited) was wrongly flagged:\n%s", joined)
	}
}

func TestCheckEventSpawnBounds(t *testing.T) {
	dir := t.TempDir()
	sp := filepath.Join(dir, "cfgeventspawns.xml")
	os.WriteFile(sp, []byte(`<eventposdef>
  <event name="OK"><pos x="7500" z="9000"/><pos x="1" z="2"/></event>
  <event name="Typo"><pos x="-5" z="2"/><pos x="99999" z="1"/><pos x="1" z="1"/></event>
</eventposdef>`), 0o644)

	got := checkEventSpawnBounds(sp, 0)
	joined := ""
	for _, i := range got {
		joined += i.Message + "\n"
	}
	if !strings.Contains(joined, `event "Typo" has 2 spawn positions outside the map`) {
		t.Errorf("missing Typo out-of-range report in:\n%s", joined)
	}
	// A within-bounds event (including a large-but-valid 9000) must not fire.
	if strings.Contains(joined, `event "OK"`) {
		t.Errorf("valid coordinates were wrongly flagged:\n%s", joined)
	}
}

// Braces inside a quoted value are data, not structure.
func TestValidateCFGIgnoresBracesInStrings(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "server.cfg")
	os.WriteFile(p, []byte("hostname = \"My { server\";\nclass Missions\n{\n\tclass DayZ\n\t{\n\t};\n};\n"), 0o644)
	if is := validateCFG(p); is != nil {
		t.Fatalf("false positive on braces inside a string: %v", is.Message)
	}
	p2 := filepath.Join(dir, "broken.cfg")
	os.WriteFile(p2, []byte("class Missions\n{\n\tclass DayZ\n\t{\n"), 0o644)
	if is := validateCFG(p2); is == nil {
		t.Fatal("genuinely unbalanced braces were not reported")
	}
}

// Events a mod defines in a file registered in cfgeconomycore.xml are real
// events: their spawn points are neither reported nor removed as orphans.
// (The auto-fix used to delete them — every modded vehicle and heli lost its
// spawns after "Fix everything possible".)
func TestModdedEventSpawnsAreNotOrphans(t *testing.T) {
	dir := t.TempDir()
	mission := "dayzOffline.chernarusplus"
	m := filepath.Join(dir, "mpmissions", mission)
	write := func(rel, body string) {
		p := filepath.Join(m, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("cfgeconomycore.xml", `<economycore>
    <ce folder="expansion_ce">
        <file name="expansion_events.xml" type="events" />
    </ce>
</economycore>`)
	write("db/events.xml", `<events>
    <event name="VehicleCivilianSedan"><nominal>8</nominal><active>1</active></event>
</events>`)
	write("expansion_ce/expansion_events.xml", `<events>
    <event name="ExpansionVehicleHeli"><nominal>2</nominal><active>1</active></event>
</events>`)
	write("cfgeventspawns.xml", `<eventposdef>
	<event name="VehicleCivilianSedan">
		<pos x="1" z="2" a="0"/>
	</event>
	<event name="ExpansionVehicleHeli">
		<pos x="3" z="4" a="0"/>
	</event>
	<event name="Ghost">
		<pos x="5" z="6" a="0"/>
	</event>
</eventposdef>`)

	joined := ""
	for _, i := range checkEvents(m) {
		joined += i.Message + "\n"
	}
	if strings.Contains(joined, "ExpansionVehicleHeli") {
		t.Fatalf("a registered mod event was called an orphan:\n%s", joined)
	}
	if !strings.Contains(joined, `"Ghost"`) {
		t.Fatalf("the real orphan was not reported:\n%s", joined)
	}

	if _, err := AutoFix(dir, mission); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(m, "cfgeventspawns.xml"))
	if !strings.Contains(string(data), "ExpansionVehicleHeli") {
		t.Fatalf("the auto-fix deleted a mod event's spawn points:\n%s", data)
	}
	if strings.Contains(string(data), "Ghost") {
		t.Fatalf("the auto-fix kept the real orphan:\n%s", data)
	}
}

// A registered events file that does not parse may define the events whose
// points look orphaned: nothing is judged or removed then.
func TestOrphanFixWaitsForUnparseableModEvents(t *testing.T) {
	dir := t.TempDir()
	mission := "dayzOffline.chernarusplus"
	m := filepath.Join(dir, "mpmissions", mission)
	write := func(rel, body string) {
		p := filepath.Join(m, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("cfgeconomycore.xml", `<economycore><ce folder="modce"><file name="ev.xml" type="events" /></ce></economycore>`)
	write("db/events.xml", `<events><event name="VehicleCivilianSedan"><nominal>1</nominal></event></events>`)
	write("modce/ev.xml", `<events><event name="ModHeli"><nominal>1</nominal></event`)
	write("cfgeventspawns.xml", `<eventposdef>
	<event name="VehicleCivilianSedan">
		<pos x="1" z="2" a="0"/>
	</event>
	<event name="ModHeli">
		<pos x="3" z="4" a="0"/>
	</event>
</eventposdef>`)
	if _, err := AutoFix(dir, mission); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(m, "cfgeventspawns.xml"))
	if !strings.Contains(string(data), "ModHeli") {
		t.Fatalf("positions of an event in an unparseable mod file were deleted:\n%s", data)
	}
}

// An empty spawn entry (vanilla ships <event name="VehicleTransitBus"/>) is no
// issue; points of an event a mod defines in a file of its own are named as
// such and kept by the fix; only points nothing defines are removed.
func TestEventSpawnsEmptyAndModEvents(t *testing.T) {
	dir := t.TempDir()
	mission := "dayzOffline.chernarusplus"
	m := filepath.Join(dir, "mpmissions", mission)
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(m, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("db/events.xml", `<events><event name="VehicleCivilianSedan"><nominal>1</nominal></event></events>`)
	write("cfgeventspawns.xml", `<eventposdef>
	<event name="VehicleCivilianSedan"><pos x="1" z="2" a="0"/></event>
	<event name="VehicleTransitBus" />
	<event name="MF_Moose"><pos x="3" z="4" a="0"/></event>
	<event name="Ghost"><pos x="5" z="6" a="0"/></event>
</eventposdef>`)
	modFile := filepath.Join(dir, "@MutantFauna", "extras", "events.xml")
	if err := os.MkdirAll(filepath.Dir(modFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(modFile, []byte(`<events><event name="MF_Moose"><nominal>5</nominal></event></events>`), 0o644); err != nil {
		t.Fatal(err)
	}
	o := Options{ServerDir: dir, Mission: mission, Mods: []string{"@MutantFauna"}}
	var warn, info []string
	for _, i := range checkEventsWith(o, m) {
		if i.Severity == SevInfo {
			info = append(info, i.Message)
		} else {
			warn = append(warn, i.Message)
		}
	}
	all := strings.Join(append(append([]string{}, warn...), info...), "\n")
	if strings.Contains(all, "VehicleTransitBus") {
		t.Fatalf("an empty entry was reported:\n%s", all)
	}
	if len(info) != 1 || !strings.Contains(info[0], "MF_Moose") || !strings.Contains(info[0], "@MutantFauna/extras/events.xml") {
		t.Fatalf("mod event: %v", info)
	}
	if len(warn) != 1 || !strings.Contains(warn[0], `"Ghost"`) {
		t.Fatalf("orphans: %v", warn)
	}
	if _, err := AutoFixWith(o, []string{"eventspawns.orphan"}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(m, "cfgeventspawns.xml"))
	s := string(got)
	if strings.Contains(s, "Ghost") || !strings.Contains(s, "MF_Moose") || !strings.Contains(s, "VehicleTransitBus") || !strings.Contains(s, "VehicleCivilianSedan") {
		t.Fatalf("after the fix:\n%s", s)
	}
}
