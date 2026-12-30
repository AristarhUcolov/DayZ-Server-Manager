// Copyright (c) 2026 Aristarh Ucolov.
package season

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dayzmanager/internal/types"
)

func day(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02", s, time.Local)
	if err != nil {
		panic(err)
	}
	return t.Add(15 * time.Hour)
}

func TestDays(t *testing.T) {
	for _, c := range []struct {
		day, from, to string
		in            bool
	}{
		{"2026-12-14", "12-15", "01-10", false}, {"2026-12-15", "12-15", "01-10", true}, {"2027-01-01", "12-15", "01-10", true},
		{"2027-01-10", "12-15", "01-10", true}, {"2027-01-11", "12-15", "01-10", false},
		{"2027-10-31", "10-20", "11-05", true}, {"2027-11-06", "10-20", "11-05", false},
		{"2027-02-28", "", "", false}, {"2027-02-28", "02-30", "03-01", false},
		{"2028-02-29", "02-29", "02-29", true},
	} {
		if got := InDays(day(c.day), c.from, c.to); got != c.in {
			t.Errorf("%s in %s…%s = %v", c.day, c.from, c.to, got)
		}
	}
	for _, c := range [][3]string{{"2026-12-27", "12-15", "2027-12-15"}, {"2026-12-15", "12-15", "2026-12-15"}, {"2026-12-27", "02-29", "2028-02-29"}} {
		if got := NextDay(day(c[0]), c[1]).Format("2006-01-02"); got != c[2] {
			t.Errorf("next %s after %s = %s, want %s", c[1], c[0], got, c[2])
		}
	}
	for _, s := range All {
		if (s.From == "") != (s.To == "") || (s.From != "" && (!ValidDay(s.From) || !ValidDay(s.To))) {
			t.Errorf("%s: days %q…%q", s.ID, s.From, s.To)
		}
	}
}

const (
	eventsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<events>
    <!-- a note -->
    <event name="StaticChristmasTree">
        <nominal>10</nominal>
        <min>0</min>
        <max>0</max>
        <lifetime>43200</lifetime>
        <flags deletable="0" init_random="0" remove_damaged="1"/>
        <position>uniform</position>
        <limit>child</limit>
        <active>0</active>
        <children>
            <child lootmax="15" lootmin="10" max="3" min="1" type="ChristmasTree_Green"/>
        </children>
    </event>
    <event name="StaticSantaCrash">
        <nominal>3</nominal>
        <secondary>InfectedSanta</secondary>
        <active>0</active>
        <children>
            <child lootmax="15" lootmin="10" max="3" min="1" type="Wreck_SantasSleigh"/>
        </children>
    </event>
    <event name="StaticHeliCrash">
        <nominal>3</nominal>
        <active>1</active>
        <children>
            <child lootmax="15" lootmin="10" max="3" min="1" type="Wreck_UH1Y"/>
        </children>
    </event>
    <event name="InfectedSanta">
        <nominal>50</nominal>
        <active>1</active>
        <children>
            <child lootmax="5" lootmin="0" max="0" min="100" type="ZmbM_Santa"/>
        </children>
    </event>
    <event name="AnimalDeer">
        <nominal>9</nominal>
        <active>1</active>
        <children>
            <child lootmax="0" lootmin="0" max="1" min="1" type="Animal_CervusElaphus"/>
            <child lootmax="0" lootmin="0" max="3" min="1" type="Animal_CervusElaphusF"/>
        </children>
    </event>
</events>
`
	spawnsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<eventposdef>
    <event name="StaticHeliCrash">
        <zone smin="1" smax="3" dmin="3" dmax="5" r="45"/>
        <pos x="100.5" z="200.25" a="10"/>
        <pos x="300" z="400" a="0"/>
    </event>
    <event name="StaticChristmasTree">
        <pos x="1000" z="1000" a="0"/>
        <pos x="2000" z="2000" a="0"/>
        <pos x="3000" z="3000" a="0"/>
        <pos x="4000" z="4000" a="0"/>
    </event>
</eventposdef>
`
	typesXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<types>
    <type name="GiftBox_Large_1">
        <nominal>0</nominal>
        <lifetime>7200</lifetime>
        <restock>0</restock>
        <min>0</min>
        <flags count_in_cargo="0" count_in_hoarder="0" count_in_map="1" count_in_player="0" crafted="0" deloot="0"/>
        <category name="containers"/>
        <usage name="SeasonalEvent"/>
    </type>
    <!-- fireworks for the funfair -->
    <type name="FireworksLauncher">
        <nominal>4</nominal>
        <lifetime>14400</lifetime>
        <min>2</min>
        <flags count_in_cargo="0" count_in_hoarder="0" count_in_map="1" count_in_player="0" crafted="0" deloot="0"/>
        <category name="tools"/>
        <usage name="Lunapark"/>
    </type>
    <type name="WitchHat">
        <nominal>0</nominal>
        <lifetime>14400</lifetime>
        <min>0</min>
        <flags count_in_cargo="0" count_in_hoarder="0" count_in_map="1" count_in_player="0" crafted="0" deloot="1"/>
        <usage name="SeasonalEvent"/>
    </type>
</types>
`
	protoXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<prototype>
		<group name="Land_City_Store" lootmax="4">
				<usage name="Town" />
				<usage name="Village" />
		</group>
		<group name="ChristmasTree_Green" lootmax="10">
				<usage name="SeasonalEvent" />
				<container name="lootFloor" lootmax="10"/>
		</group>
		<group name="Wreck_SantasSleigh" lootmax="15">
				<usage name="Military" />
				<container name="lootFloor" lootmax="15"/>
		</group>
</prototype>
`
	limitsXML = `<?xml version="1.0"?><lists><usageflags><usage name="Town"/><usage name="Village"/><usage name="SeasonalEvent"/><usage name="Lunapark"/></usageflags></lists>`
)

func newMission(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{
		"db/events.xml": eventsXML, "db/types.xml": typesXML, "cfgeventspawns.xml": spawnsXML,
		"mapgroupproto.xml": protoXML, "cfglimitsdefinition.xml": limitsXML,
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func text(t *testing.T, dir, name string) string {
	t.Helper()
	s, ok := types.ReadSource(filepath.Join(dir, filepath.FromSlash(name)))
	if !ok {
		t.Fatalf("%s: cannot read", name)
	}
	return s
}

func open(t *testing.T, dir string) *Mission {
	t.Helper()
	m, err := Open(dir, []string{"db/events.xml"}, []string{"db/types.xml"})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// run brings a mission to a holiday (nil: none), as the panel does.
func run(t *testing.T, dir string, rec *Record, s *Season, percent int, off []string, clean bool) int {
	t.Helper()
	m := open(t, dir)
	var want Wanted
	if s != nil {
		b, err := m.Before(rec)
		if err != nil {
			t.Fatal(err)
		}
		want.Add(b.Plan(s, percent), off)
	}
	n, err := m.Sync(rec, want.List(), clean)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Save(); err != nil {
		t.Fatal(err)
	}
	// The panel keeps the record in an indented file between two runs.
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	*rec = Record{}
	if err := json.Unmarshal(data, rec); err != nil {
		t.Fatal(err)
	}
	return n
}

func nominal(t *testing.T, dir, class string) int {
	t.Helper()
	doc, err := types.Load(filepath.Join(dir, "db", "types.xml"))
	if err != nil {
		t.Fatal(err)
	}
	ty := doc.Find(class)
	if ty == nil {
		return -1
	}
	return num(ty.Nominal)
}

var missionFiles = []string{"db/events.xml", "db/types.xml", "cfgeventspawns.xml", "mapgroupproto.xml"}

func TestNewYearComesAndGoes(t *testing.T) {
	dir := newMission(t)
	rec := &Record{}
	if n := run(t, dir, rec, Find("newyear"), AmountNormal, nil, false); n == 0 {
		t.Fatal("nothing changed")
	}
	ev := text(t, dir, "db/events.xml")
	for _, want := range []string{"<!-- a note -->", `max="4" min="4" type="ChristmasTree_Green"`, "<nominal>4</nominal>",
		`type="Animal_RangiferTarandus"/>`, `type="Animal_RangiferTarandusF"/>`, `max="1" min="0" type="Animal_RangiferTarandus_Xmas"/>`, "<secondary>InfectedSanta</secondary>"} {
		if !strings.Contains(ev, want) {
			t.Errorf("events.xml has no %q", want)
		}
	}
	m := open(t, dir)
	active := func(name string) int { e, _ := m.event(name); return num(e.Active) }
	// The sleighs took the places of the helicopters, which rest meanwhile.
	if active("StaticChristmasTree") != 1 || active("StaticSantaCrash") != 1 || active("StaticHeliCrash") != 0 {
		t.Errorf("active: tree %d, sleigh %d, helicopter %d", active("StaticChristmasTree"), active("StaticSantaCrash"), active("StaticHeliCrash"))
	}
	if sp := m.spawn("StaticSantaCrash"); sp == nil || len(sp.Pos) != 2 || sp.Pos[0].X != 100.5 || sp.Zone == nil {
		t.Errorf("sleigh places: %+v", sp)
	}
	if u, _ := types.GroupUsages(text(t, dir, "mapgroupproto.xml"), "Wreck_SantasSleigh"); !hasFold(u, "SeasonalEvent") || !hasFold(u, "Military") {
		t.Errorf("sleigh loot usages: %v", u)
	}
	if n := nominal(t, dir, "GiftBox_Large_1"); n != 12 {
		t.Errorf("gift box: %d", n)
	}
	// A thing no loot place takes gets towns; one the file lacks is added.
	ty := text(t, dir, "db/types.xml")
	block, _ := types.TypeBlock(ty, "FireworksLauncher")
	if !strings.Contains(block, `<usage name="Town"/>`) || !strings.Contains(block, "<nominal>18</nominal>") {
		t.Errorf("fireworks:\n%s", block)
	}
	if n := nominal(t, dir, "SantasHat"); n != 20 {
		t.Errorf("Santa's hat, which the mission did not know: %d", n)
	}

	// Asked again: nothing more to do.
	if n := run(t, dir, rec, Find("newyear"), AmountNormal, nil, false); n != 0 {
		t.Errorf("a second run changed %d values", n)
	}
	// More gifts.
	run(t, dir, rec, Find("newyear"), AmountMany, nil, false)
	if n := nominal(t, dir, "GiftBox_Large_1"); n != 24 {
		t.Errorf("gift box at the double amount: %d", n)
	}
	// Without the reindeer.
	run(t, dir, rec, Find("newyear"), AmountMany, []string{"deer"}, false)
	if ev := text(t, dir, "db/events.xml"); strings.Contains(ev, "Rangifer") {
		t.Error("the reindeer stayed")
	}

	run(t, dir, rec, nil, 0, nil, false)
	for name, want := range map[string]string{"db/events.xml": eventsXML, "db/types.xml": typesXML, "cfgeventspawns.xml": spawnsXML, "mapgroupproto.xml": protoXML} {
		if got := text(t, dir, name); got != want {
			t.Errorf("%s is not as it was:\n%s", name, got)
		}
	}
	if len(rec.Changes) != 0 || len(rec.Ended) == 0 {
		t.Errorf("record: %d changes, %d ended", len(rec.Changes), len(rec.Ended))
	}
}

func TestAdminsOwnValuesStay(t *testing.T) {
	dir := newMission(t)
	rec := &Record{}
	run(t, dir, rec, Find("newyear"), AmountNormal, nil, false)

	// During the holiday the admin doubles the loot, moves the deer's numbers
	// and gives the fireworks a number of their own.
	p := filepath.Join(dir, "db", "types.xml")
	doc, _ := types.Load(p)
	doc.Scale(2, types.ScaleOpts{Nominal: true, Min: true})
	if err := types.SaveTypes(p, doc); err != nil {
		t.Fatal(err)
	}
	if _, err := types.PatchEventChildren(filepath.Join(dir, "db", "events.xml"), "AnimalDeer", []types.EventChild{{Type: "Animal_RangiferTarandus", Min: 2, Max: 2}}); err != nil {
		t.Fatal(err)
	}
	if n := run(t, dir, rec, Find("newyear"), AmountNormal, nil, false); n != 0 {
		t.Errorf("the panel changed %d of the admin's values", n)
	}
	run(t, dir, rec, nil, 0, nil, false)
	if n := nominal(t, dir, "GiftBox_Large_1"); n != 0 {
		t.Errorf("gifts stay after the holiday: %d", n)
	}
	if n := nominal(t, dir, "FireworksLauncher"); n != 36 {
		t.Errorf("fireworks: %d, the admin had 36", n)
	}
	if !strings.Contains(text(t, dir, "db/events.xml"), `max="2" min="2" type="Animal_RangiferTarandus"`) {
		t.Error("the admin's deer are gone")
	}
}

func TestOldCopyOfTheFilesIsCleaned(t *testing.T) {
	dir := newMission(t)
	rec := &Record{}
	run(t, dir, rec, Find("newyear"), AmountNormal, nil, false)
	saved := map[string]string{}
	for _, f := range missionFiles {
		saved[f] = text(t, dir, f)
	}
	run(t, dir, rec, nil, 0, nil, false)
	// A profile saved during the holiday is switched to in spring.
	for f, s := range saved {
		if err := types.WriteSource(filepath.Join(dir, filepath.FromSlash(f)), s); err != nil {
			t.Fatal(err)
		}
	}
	if n := run(t, dir, rec, nil, 0, nil, false); n != 0 {
		t.Errorf("without a switch of files %d values were changed", n)
	}
	run(t, dir, rec, nil, 0, nil, true)
	if got := text(t, dir, "db/events.xml"); got != eventsXML {
		t.Errorf("events.xml after cleaning:\n%s", got)
	}
	if n := nominal(t, dir, "GiftBox_Large_1"); n != 0 {
		t.Errorf("gifts are back: %d", n)
	}
	// And the other way round: files from before the holiday, put back in the
	// middle of it, get it again.
	run(t, dir, rec, Find("newyear"), AmountNormal, nil, false)
	if err := types.WriteSource(filepath.Join(dir, "db", "events.xml"), eventsXML); err != nil {
		t.Fatal(err)
	}
	run(t, dir, rec, Find("newyear"), AmountNormal, nil, true)
	if e, _ := open(t, dir).event("StaticChristmasTree"); num(e.Active) != 1 {
		t.Error("the trees did not come back")
	}
}

func TestHalloweenThings(t *testing.T) {
	dir := newMission(t)
	rec := &Record{}
	b := open(t, dir)
	plan := b.Plan(Find("halloween"), AmountNormal)
	if plan[0].Reason != NoEvent || plan[2].Reason != NoEvent {
		t.Errorf("spooky infected and goats on a map without them: %+v", plan)
	}
	run(t, dir, rec, Find("halloween"), AmountFew, nil, false)
	block, _ := types.TypeBlock(text(t, dir, "db/types.xml"), "WitchHat")
	for _, want := range []string{"<nominal>6</nominal>", `deloot="0"`, `<category name="clothes"/>`} {
		if !strings.Contains(block, want) {
			t.Errorf("witch hat has no %s:\n%s", want, block)
		}
	}
	run(t, dir, rec, nil, 0, nil, false)
	if got := text(t, dir, "db/types.xml"); got != typesXML {
		t.Errorf("types.xml is not as it was:\n%s", got)
	}
}

// A map the holiday's events are unknown to: they are added, with trees in the
// middle of its towns, and go with the holiday — unless the admin has worked
// on them, then they only fall asleep.
func TestMapWithoutTheEvents(t *testing.T) {
	dir := newMission(t)
	w := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	events := "<events>\n</events>\n"
	spawns := "<eventposdef>\n</eventposdef>\n"
	w("db/events.xml", events)
	w("cfgeventspawns.xml", spawns)
	var pos strings.Builder
	pos.WriteString("<map>\n")
	for i := 0; i < 5; i++ { // a street of ten houses, 40 m apart
		for _, z := range []string{"5000", "5040"} {
			pos.WriteString(`<group name="Land_City_Store" pos="` + []string{"3000", "3040", "3080", "3120", "3160"}[i] + ` 10 ` + z + `" rpy="0 0 0" a="0" />` + "\n")
		}
	}
	pos.WriteString("</map>\n")
	w("mapgrouppos.xml", pos.String())

	rec := &Record{}
	run(t, dir, rec, Find("newyear"), AmountNormal, nil, false)
	m := open(t, dir)
	sp := m.spawn("StaticChristmasTree")
	if sp == nil || len(sp.Pos) != 1 || sp.Pos[0].X < 3000 || sp.Pos[0].X > 3160 {
		t.Fatalf("trees: %+v", sp)
	}
	e, _ := m.event("StaticChristmasTree")
	if e == nil || num(e.Active) != 1 || kidsOf(e)[0].Type != "ChristmasTree_Green" {
		t.Fatalf("tree event: %+v", e)
	}
	if n := run(t, dir, rec, Find("newyear"), AmountNormal, nil, false); n != 0 {
		t.Errorf("a second run changed %d values", n)
	}
	run(t, dir, rec, nil, 0, nil, false)
	if got := text(t, dir, "db/events.xml"); got != events {
		t.Errorf("events.xml:\n%s", got)
	}
	if got := text(t, dir, "cfgeventspawns.xml"); got != spawns {
		t.Errorf("cfgeventspawns.xml:\n%s", got)
	}

	rec = &Record{}
	run(t, dir, rec, Find("newyear"), AmountNormal, nil, false)
	if _, err := types.PatchEvent(filepath.Join(dir, "db", "events.xml"), "StaticChristmasTree", map[string]int{"lifetime": 7200}); err != nil {
		t.Fatal(err)
	}
	run(t, dir, rec, Find("newyear"), AmountNormal, nil, false)
	if e, _ := open(t, dir).event("StaticChristmasTree"); num(e.Active) != 1 || num(e.Lifetime) != 7200 {
		t.Errorf("tree event the admin edited, during the holiday: %+v", e)
	}
	run(t, dir, rec, nil, 0, nil, false)
	if e, _ := open(t, dir).event("StaticChristmasTree"); e == nil || num(e.Active) != 0 {
		t.Errorf("tree event the admin edited, after the holiday: %+v", e)
	}
}

// The game's own missions: every holiday comes and leaves without a trace.
// DZM_MISSIONS names an mpmissions folder; it is copied, not touched.
func TestRealMissions(t *testing.T) {
	root := os.Getenv("DZM_MISSIONS")
	if root == "" {
		t.Skip("DZM_MISSIONS is not set")
	}
	list, _ := os.ReadDir(root)
	for _, e := range list {
		if !e.IsDir() {
			continue
		}
		t.Run(e.Name(), func(t *testing.T) {
			dir := t.TempDir()
			for _, f := range append([]string{"mapgrouppos.xml", "cfglimitsdefinition.xml", "env/zombie_territories.xml"}, missionFiles...) {
				data, err := os.ReadFile(filepath.Join(root, e.Name(), filepath.FromSlash(f)))
				if err != nil {
					t.Logf("%s: %v", f, err)
					continue
				}
				p := filepath.Join(dir, filepath.FromSlash(f))
				_ = os.MkdirAll(filepath.Dir(p), 0o755)
				_ = os.WriteFile(p, data, 0o644)
			}
			before := map[string]string{}
			for _, f := range missionFiles {
				before[f] = text(t, dir, f)
			}
			rec := &Record{}
			for i := range All {
				s := &All[i]
				start := time.Now()
				plan := open(t, dir).Plan(s, AmountNormal)
				for _, p := range plan {
					t.Logf("%s/%s: %s count %d kinds %d picked %v instead %s changes %d", s.ID, p.ID, p.Reason, p.Count, p.Kinds, p.Picked, p.Instead, len(p.targets))
				}
				run(t, dir, rec, s, AmountNormal, nil, false)
				if n := run(t, dir, rec, s, AmountNormal, nil, false); n != 0 {
					t.Errorf("%s: a second run changed %d values", s.ID, n)
				}
				if s.ID == "newyear" {
					if sp := open(t, dir).spawn("StaticChristmasTree"); sp != nil && e.Name() == "dayzOffline.nasdara" {
						for _, p := range sp.Pos {
							t.Logf("   tree %.0f %.0f", p.X, p.Z)
						}
						if len(sp.Pos) < 8 {
							t.Errorf("only %d places for the trees", len(sp.Pos))
						}
					}
				}
				run(t, dir, rec, nil, 0, nil, false)
				for _, f := range missionFiles {
					if text(t, dir, f) != before[f] {
						t.Errorf("%s: %s is not as it was", s.ID, f)
					}
				}
				t.Logf("%s took %v", s.ID, time.Since(start).Round(time.Millisecond))
			}
		})
	}
}
