// Copyright (c) 2026 Aristarh Ucolov.

package vanilla

import (
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	dztypes "dayzmanager/internal/types"
)

// upTo are the names a map had at a version of the table.
func upTo(t *testing.T, world, kind, version string) map[string]bool {
	t.Helper()
	tb, col, last := sinceTable(), column(world), -1
	for i, v := range tb.versions {
		if v == version {
			last = i
		}
	}
	if last < 0 {
		t.Fatalf("no version %s in the table", version)
	}
	out := map[string]bool{}
	for k := range tb.names[kind] {
		if v, _ := tb.since(kind, k, col); v >= 0 && v <= last {
			out[k] = true
		}
	}
	return out
}

func has(list []string, name string) bool {
	for _, n := range list {
		if n == name {
			return true
		}
	}
	return false
}

func TestTable(t *testing.T) {
	tb := sinceTable()
	if len(tb.versions) < 11 || len(tb.names[Types]) < 2400 || len(tb.names[Events]) < 60 {
		t.Fatalf("table: %d versions, %d types, %d events", len(tb.versions), len(tb.names[Types]), len(tb.names[Events]))
	}
	for kind, names := range tb.names {
		for n, row := range names {
			for _, c := range row {
				if v, _ := letter(byte(c)); c != '-' && (v < 0 || v >= len(tb.versions)) {
					t.Fatalf("%s %s: %q", kind, n, row)
				}
			}
		}
	}
	for name, want := range map[string]string{"AKM": tb.versions[0], "SCARH": "1.29", "motorbike_nothing": ""} {
		if got := Since("chernarusplus", Types, name); got != want {
			t.Errorf("%s since %q, want %q", name, got, want)
		}
	}
	if got := Since("enoch", Events, "VehicleMotorbike"); got != "1.30" {
		t.Errorf("VehicleMotorbike since %q", got)
	}
	// A weapon of the desert is known everywhere and appears there alone.
	for _, w := range worlds {
		if v, spawns := tb.since(Types, "SCARH", column(w)); v < 0 || spawns != (w == "nasdara") {
			t.Errorf("SCARH on %s: %d, %v", w, v, spawns)
		}
	}
}

// A file of 1.28 with two things taken out: what came later is new, the two
// are not; a name nobody has heard of is newer than the panel.
func TestCompareTellsTheFilesAge(t *testing.T) {
	mine := upTo(t, "chernarusplus", Types, "1.28")
	delete(mine, "akm")
	delete(mine, "leafcrown_autumn") // of 1.28 itself
	l := Compare("chernarusplus", Types, mine, nil)
	if l.From != "1.28" || l.To != Newest() {
		t.Fatalf("from %q to %q", l.From, l.To)
	}
	if !has(l.New, "SCARH") || !has(l.New, "DigitalCodeLock") || has(l.New, "AKM") || has(l.New, "LeafCrown_Autumn") {
		t.Errorf("new: %d names, wrong ones among them", len(l.New))
	}
	if !reflect.DeepEqual(l.Dropped, []string{"AKM", "LeafCrown_Autumn"}) {
		t.Errorf("dropped %v", l.Dropped)
	}
	l = Compare("chernarusplus", Types, mine, []string{"AKM", "SCARH", "Of_Tomorrow", "Apple"})
	if !reflect.DeepEqual(l.New, []string{"Of_Tomorrow", "SCARH"}) || !reflect.DeepEqual(l.Dropped, []string{"AKM"}) {
		t.Errorf("next to a file: new %v, dropped %v", l.New, l.Dropped)
	}
	// Everything of today: nothing is missing, by the table.
	if l = Compare("sakhal", Types, upTo(t, "sakhal", Types, Newest()), nil); l.From != Newest() || len(l.New)+len(l.Dropped) != 0 {
		t.Errorf("current file: from %q, %d new, %d dropped", l.From, len(l.New), len(l.Dropped))
	}
	// A list of somebody's own is of no version, and nothing in it was "taken
	// out" of anything.
	if l = Compare("chernarusplus", Types, map[string]bool{"mymod_gun": true, "akm": true}, nil); l.From != "" || len(l.Dropped) != 0 {
		t.Errorf("own list: from %q, %d dropped", l.From, len(l.Dropped))
	}
	// One event is enough to tell a version of them.
	ev := upTo(t, "chernarusplus", Events, "1.29")
	if l = Compare("chernarusplus", Events, ev, nil); l.From != "1.29" || !reflect.DeepEqual(l.New, []string{"VehicleMotorbike"}) {
		t.Errorf("events: from %q, new %v", l.From, l.New)
	}
}

// By the names alone: how many things came since, and no more of them than the
// game on the server has.
func TestLook(t *testing.T) {
	const world = "chernarusplus"
	m := &Mission{Types: upTo(t, world, Types, "1.28"), Events: upTo(t, world, Events, "1.28")}
	since28 := func(version string) Summary {
		s := Summary{From: "1.28", To: version}
		for _, kind := range []string{Types, Events} {
			old := upTo(t, world, kind, "1.28")
			for n := range upTo(t, world, kind, version) {
				_, spawns := sinceTable().since(kind, n, column(world))
				switch {
				case old[n]:
				case !spawns:
					s.More++
				case kind == Types:
					s.Types++
				default:
					s.Events++
				}
			}
		}
		return s
	}
	want := since28(Newest())
	if s := m.Look(world, true, nil, nil); s != want || s.Types < 10 || s.Events != 2 || s.More < 300 {
		t.Errorf("by the table %+v, want %+v", s, want)
	}
	// Game files of 1.29: nothing of 1.30 is of any use yet.
	game := upTo(t, world, Types, "1.29")
	known := func(n string) bool { return game[strings.ToLower(n)] }
	want = since28("1.29")
	if s := m.Look(world, true, nil, known); s != want || s.Types == 0 {
		t.Errorf("for a game of 1.29: %+v, want %+v", s, want)
	}
	// Somebody else's map: its items only.
	if s := m.Look(world, false, nil, nil); s.Events != 0 || s.Types != since28(Newest()).Types {
		t.Errorf("for another map: %+v", s)
	}
	// Next to downloaded files, by the names in them.
	if s := m.Look(world, true, bohemia(), nil); s.Types != 1 || s.Events != 1 || s.More != 2 { // SCARH, the bikes; the wreck, their infected
		t.Errorf("next to files: %+v", s)
	}
	if s := (&Mission{Types: map[string]bool{"mine": true}}).Look(world, true, nil, nil); s.From != "" {
		t.Errorf("own list: %+v", s)
	}
}

func TestAddItems(t *testing.T) {
	src := "<types>\n    <type name=\"akm\"><nominal>1</nominal></type>\n</types>\n"
	out, err := AddItems(src, bohemia(), []string{"AKM", "SCARH", "scarh", "Nothing"})
	if err != nil || strings.Count(out, "<type name=") != 2 || !strings.Contains(out, "<nominal>3</nominal>") || !strings.Contains(out, "<nominal>1</nominal>") {
		t.Errorf("%v\n%s", err, out)
	}
	if out, err := AddItems(src, bohemia(), []string{"AKM"}); err != nil || out != src {
		t.Errorf("nothing to add: %v\n%s", err, out)
	}
}

const (
	bohTypes = `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<types>
    <type name="AKM">
        <nominal>10</nominal>
        <min>5</min>
        <category name="weapons"/>
        <usage name="Military"/>
    </type>
    <type name="SCARH">
        <nominal>3</nominal>
        <lifetime>28800</lifetime>
        <min>1</min>
        <flags count_in_cargo="0" count_in_map="1" deloot="1"/>
        <category name="weapons"/>
        <usage name="Military"/>
        <usage name="Desert"/>
        <value name="Tier4"/>
    </type>
    <!-- <type name="Never"><nominal>9</nominal></type> -->
    <type name="MotoWreck_DE">
        <nominal>0</nominal>
        <min>0</min>
        <flags deloot="1"/>
    </type>
</types>
`
	bohEvents = `<events>
    <event name="VehicleMotorbike">
        <nominal>25</nominal>
        <min>5</min>
        <secondary>InfectedBikers</secondary>
        <children>
            <child lootmax="0" lootmin="0" max="20" min="10" type="Motorbike_01_Blue"/>
            <child lootmax="0" lootmin="0" max="20" min="10" type="Motorbike_02_Red"/>
        </children>
    </event>
    <event name="InfectedBikers">
        <nominal>0</nominal>
        <children><child max="5" min="1" type="ZmbM_MotobikerFat_Black"/></children>
    </event>
    <event name="Loot"/>
</events>
`
	bohCarries = `<spawnabletypes>
    <type name="Motorbike_01_Blue">
        <attachments chance="1.0"><item name="Motorbike_01_Wheel_1" chance="1.0" /></attachments>
        <cargo preset="bikeBag" />
    </type>
    <type name="SCARH">
        <attachments preset="optics" />
        <attachments preset="scarStocks" />
    </type>
</spawnabletypes>
`
	bohPresets = `<randompresets>
    <cargo chance="0.15" name="bikeBag">
        <item name="Rag" chance="1.0" />
    </cargo>
    <attachments chance="0.1" name="optics"><item name="ACOGOptic" chance="1.0" /></attachments>
    <attachments chance="0.5" name="scarStocks">
        <item name="SCAR_StockBttstck" chance="1.0" />
    </attachments>
</randompresets>
`
	bohSpawns = `<eventposdef>
	<event name="VehicleMotorbike">
		<pos x="398.7" z="5169.2" a="10" />
		<pos x="1053.3" z="6674.2" a="0" group="BikerCamp" />
	</event>
    <event name="Loot" />
</eventposdef>
`
	bohGroups = `<eventgroupdef>
    <group name="BikerCamp">
        <child type="MotoWreck_DE" x="0" z="0" a="0" y="0"/>
    </group>
</eventgroupdef>
`
	limits = `<lists>
    <categories>
        <category name="weapons"/>
    </categories>
    <usageflags>
        <usage name="Military"/>
        <!-- <usage name="Desert"/> -->
    </usageflags>
    <valueflags>
        <value name="Tier4"/>
    </valueflags>
</lists>
`
)

func bohemia() Files {
	return Files{"db/types.xml": bohTypes, "db/events.xml": bohEvents, "cfgspawnabletypes.xml": bohCarries, "cfgrandompresets.xml": bohPresets,
		"cfgeventspawns.xml": bohSpawns, "cfgeventgroups.xml": bohGroups, "cfglimitsdefinition.xml": strings.Replace(limits, "<!-- <usage name=\"Desert\"/> -->", "<usage name=\"Desert\"/>", 1)}
}

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for p, s := range files {
		to := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(to, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func lists(more ...string) func(string) []string {
	return func(kind string) []string {
		switch kind {
		case "types":
			return append([]string{"db/types.xml"}, more...)
		case "events":
			return []string{"db/events.xml"}
		}
		return []string{"cfgspawnabletypes.xml"}
	}
}

func TestAddBringsWhatAThingNeeds(t *testing.T) {
	dir := t.TempDir()
	// Windows line ends, the admin's own amounts, a comment, no groups file.
	mine := "<?xml version=\"1.0\"?>\r\n<types>\r\n\t<!-- mine -->\r\n\t<type name=\"AKM\">\r\n\t\t<nominal>99</nominal>\r\n\t</type>\r\n</types>\r\n"
	write(t, dir, map[string]string{
		"db/types.xml": mine, "db/events.xml": "<events>\n    <event name=\"Loot\"/>\n</events>\n",
		"cfgspawnabletypes.xml": "<spawnabletypes>\n</spawnabletypes>\n",
		"cfgrandompresets.xml":  "<randompresets>\n    <attachments chance=\"0.9\" name=\"Optics\"><item name=\"M68Optic\" chance=\"1.0\" /></attachments>\n</randompresets>\n",
		"cfgeventspawns.xml":    "<eventposdef>\n    <event name=\"Loot\" />\n</eventposdef>\n", "cfglimitsdefinition.xml": limits,
	})
	m := Open(dir, lists())
	things := m.Missing("chernarusplus", true, bohemia())
	var names []string
	for _, x := range things {
		names = append(names, x.Kind+" "+x.Name)
	}
	if want := []string{"types MotoWreck_DE", "types SCARH", "events InfectedBikers", "events VehicleMotorbike"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("missing %v, want %v", names, want)
	}
	if s := things[1]; s.Nominal != 3 || s.Min != 1 || s.Category != "weapons" || s.Since != "1.29" || len(s.Usage) != 2 || len(s.Value) != 1 || !s.New {
		t.Errorf("SCARH: %+v", s)
	}
	if e := things[3]; e.Places != 2 || e.Nominal != 25 || !reflect.DeepEqual(e.Holds, []string{"Motorbike_01_Blue", "Motorbike_02_Red"}) {
		t.Errorf("motorbikes: %+v", e)
	}

	out, r, err := m.Add(bohemia(), nil, Choice{Types: []string{"SCARH", "AKM", "NoSuchThing"}, Events: []string{"VehicleMotorbike"}, Scale: 1.5})
	if err != nil {
		t.Fatal(err)
	}
	want := Report{Types: 2, Events: 2, Attachments: 2, Presets: 2, Places: 2, Groups: 1, Limits: 1, Files: []string{
		"db/types.xml", "db/events.xml", "cfgspawnabletypes.xml", "cfgrandompresets.xml", "cfgeventspawns.xml", "cfgeventgroups.xml", "cfglimitsdefinition.xml"},
		Items: []string{"SCARH", "MotoWreck_DE"}}
	if !reflect.DeepEqual(r, want) {
		t.Fatalf("report %+v\nwant   %+v", r, want)
	}
	ty := out["db/types.xml"]
	if !strings.HasPrefix(ty, strings.TrimSuffix(mine, "</types>\r\n")) || strings.Contains(strings.ReplaceAll(ty, "\r\n", ""), "\n") {
		t.Errorf("the admin's own part or its line ends changed:\n%q", ty)
	}
	for _, s := range []string{"<nominal>5</nominal>", "<min>2</min>", "<lifetime>28800</lifetime>", `<type name="MotoWreck_DE">`} { // 3 × 1.5, 1 × 1.5, the camp's wreck
		if !strings.Contains(ty, s) {
			t.Errorf("types.xml lacks %s", s)
		}
	}
	if p := out["cfgrandompresets.xml"]; strings.Count(strings.ToLower(p), `name="optics"`) != 1 || !strings.Contains(p, "bikeBag") || !strings.Contains(p, "scarStocks") {
		t.Errorf("presets:\n%s", p)
	}
	if l := out["cfglimitsdefinition.xml"]; strings.Count(l, `<usage name="Desert"/>`) != 2 || strings.Index(l, "</usageflags>") < strings.LastIndex(l, "Desert") {
		t.Errorf("limits:\n%s", l)
	}
	for p, s := range out {
		var any struct{}
		if err := xml.Unmarshal([]byte(s), &any); err != nil {
			t.Errorf("%s is no XML any more: %v", p, err)
		}
	}

	// Written and read again, nothing chosen is missing, and adding it twice
	// changes nothing.
	if err := m.Write(out); err != nil {
		t.Fatal(err)
	}
	m = Open(dir, lists())
	if left := m.Missing("chernarusplus", true, bohemia()); len(left) != 0 {
		t.Errorf("still missing: %+v", left)
	}
	if out, r, err = m.Add(bohemia(), nil, Choice{Types: []string{"SCARH"}, Events: []string{"VehicleMotorbike"}}); err != nil || len(out) != 0 || r.Types+r.Events != 0 {
		t.Errorf("added twice: %v %+v %v", out, r, err)
	}
	if baks, _ := filepath.Glob(filepath.Join(dir, "db", "types.xml.bak.*")); len(baks) != 1 {
		t.Errorf("%d backups of types.xml", len(baks))
	}
}

// What another of the mission's types files defines is there, and events are
// for Bohemia's own maps.
func TestOtherFilesAndOtherMaps(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"db/types.xml": "<types>\n</types>\n", "custom/more.xml": "<types><type name=\"scarh\"><nominal>1</nominal></type></types>", "db/events.xml": "<events>\n</events>\n"})
	m := Open(dir, lists("custom/more.xml", "gone.xml"))
	things := m.Missing("chernarusplus", false, bohemia())
	if len(things) != 2 || things[0].Name == "SCARH" || things[1].Name == "SCARH" || things[0].Kind != Types || things[1].Kind != Types {
		t.Fatalf("missing: %+v", things)
	}
	if w, own := World("namalsk"); w != "chernarusplus" || own {
		t.Errorf("namalsk is %s, %v", w, own)
	}
	if w, own := World("livonia"); w != "enoch" || !own {
		t.Errorf("livonia is %s, %v", w, own)
	}
}

// What other maps have and this one does not: given an amount where the
// mission has it with 0 — in whichever of its files that is — and taken from
// Bohemia's file of this map where it has it not at all.
func TestAbroad(t *testing.T) {
	dir := t.TempDir()
	zero := func(name string) string {
		return "    <type name=\"" + name + "\">\n        <nominal>0</nominal>\n        <!-- mine -->\n        <min>0</min>\n        <category name=\"tools\"/>\n        <usage name=\"Town\"/>\n    </type>\n"
	}
	write(t, dir, map[string]string{
		"db/types.xml": "<types>\n" + zero("DonerKnife") + zero("Apple") + zero("Pear") + zero("Nut") + "</types>\n",
		// A later file: the apple is there after all, the nut is said again.
		"custom/more.xml":       "<types>\n    <type name=\"apple\"><nominal>4</nominal></type>\n    <type name=\"Nut\"><nominal>0</nominal><min>0</min></type>\n</types>\n",
		"cfgspawnabletypes.xml": "<spawnabletypes>\n</spawnabletypes>\n", "cfglimitsdefinition.xml": limits,
	})
	v := bohemia()
	v["db/types.xml"] = strings.Replace(v["db/types.xml"], "<nominal>3</nominal>", "<nominal>0</nominal>", 1) // SCARH: known here, 0
	entry := func(name, nominal, min string) string {
		return "<type name=\"" + name + "\"><nominal>" + nominal + "</nominal><min>" + min + "</min></type>\n"
	}
	maps := map[string]string{
		"nasdara": "<types>\n" + entry("DonerKnife", "55", "50") + entry("Apple", "9", "8") + entry("SCARH", "2", "1") + entry("Pear", "0", "0") + entry("Camel", "3", "3") + "</types>",
		"sakhal":  "<types>\n" + entry("Donerknife", "5", "4") + entry("Nut", "20", "10") + entry("AKM", "7", "7") + "</types>",
	}
	m := Open(dir, lists("custom/more.xml"))
	var got []string
	for _, f := range m.Abroad(v, maps) {
		s := f.Name + "@" + f.path
		for _, x := range f.Maps {
			s += " " + x.World
		}
		got = append(got, s)
	}
	// Not the apple (4 here), the pear (nowhere), the camel (not this map's),
	// the AKM (simply missing: Missing lists it).
	if want := []string{"DonerKnife@db/types.xml nasdara sakhal", "Nut@custom/more.xml sakhal", "SCARH@ nasdara"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("abroad %q\nwant   %q", got, want)
	}
	if f := m.Abroad(nil, maps); len(f) != 2 || f[0].Category != "tools" || !reflect.DeepEqual(f[0].Usage, []string{"Town"}) {
		t.Errorf("without Bohemia's file: %+v", f)
	}
	out, r, err := m.Add(v, maps, Choice{Abroad: []string{"donerknife", "SCARH", "Nut", "Apple", "Camel"}, Scale: 1.5})
	if err != nil {
		t.Fatal(err)
	}
	if r.Abroad != 3 || r.Types != 1 || r.Attachments != 1 || r.Presets != 2 || !reflect.DeepEqual(r.Files, []string{"db/types.xml", "cfgspawnabletypes.xml", "cfgrandompresets.xml", "cfglimitsdefinition.xml", "custom/more.xml"}) {
		t.Errorf("report %+v", r)
	}
	if want := (map[string]dztypes.Amount{"donerknife": {Nominal: 55, Min: 50}, "scarh": {Nominal: 2, Min: 1}, "nut": {Nominal: 20, Min: 10}}); !reflect.DeepEqual(r.Amounts, want) {
		t.Errorf("amounts %v", r.Amounts)
	}
	ty := out["db/types.xml"]
	if !strings.Contains(ty, "<nominal>83</nominal>\n        <!-- mine -->\n        <min>75</min>") || strings.Count(ty, "<!-- mine -->") != 4 {
		t.Errorf("the knife's entry:\n%s", ty)
	}
	if err := m.Write(out); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]map[string]int{"db/types.xml": {"DonerKnife": 83, "SCARH": 3, "Apple": 0, "Nut": 0}, "custom/more.xml": {"Nut": 30, "apple": 4}} {
		doc, err := dztypes.Load(filepath.Join(dir, filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		for n, k := range want {
			if x := doc.Find(n); x == nil || num(x.Nominal) != k {
				t.Errorf("%s: %s is %+v, want %d", file, n, x, k)
			}
		}
	}
	if left := Open(dir, lists("custom/more.xml")).Abroad(v, maps); len(left) != 0 {
		t.Errorf("still not here: %+v", left)
	}
}

// A broken file stops the whole thing before anything is written.
func TestAddRefusesABrokenFile(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"db/types.xml": "<types>\n", "db/events.xml": "<events>\n</events>\n", "cfgeventspawns.xml": "<eventposdef>\n</eventposdef>\n"})
	out, _, err := Open(dir, lists()).Add(bohemia(), nil, Choice{Types: []string{"SCARH"}})
	if err == nil || out != nil || !strings.Contains(err.Error(), "db/types.xml") {
		t.Errorf("out %v, err %v", out, err)
	}
}

func TestScaleOfTheRestOfTheLoot(t *testing.T) {
	list := func(k int) string {
		var b strings.Builder
		b.WriteString("<types>\n")
		for i := 0; i < 80; i++ {
			b.WriteString("<type name=\"Thing" + string(rune('A'+i/26)) + string(rune('a'+i%26)) + "\"><nominal>" + string(rune('0'+k*2)) + "</nominal></type>\n")
		}
		return b.String() + "</types>\n"
	}
	m := &Mission{Files: Files{"db/types.xml": list(4)}}
	if s := m.Scale(Files{"db/types.xml": list(2)}); s != 2 {
		t.Errorf("scale %v, want 2", s)
	}
	if s := m.Scale(bohemia()); s != 1 {
		t.Errorf("nothing in common: %v, want 1", s)
	}
}

func TestFetchSaveLoad(t *testing.T) {
	files, broken := bohemia(), ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := strings.CutPrefix(r.URL.Path, "/dayzOffline.enoch/")
		if !ok || files[p] == "" {
			http.NotFound(w, r)
			return
		}
		if p == broken {
			_, _ = io.WriteString(w, "<html>please sign in</html>")
			return
		}
		_, _ = io.WriteString(w, files[p])
	}))
	defer srv.Close()
	old := Source
	Source = srv.URL + "/"
	defer func() { Source = old }()
	got, err := Fetch(context.Background(), "enoch")
	if err != nil || !reflect.DeepEqual(got, files) {
		t.Fatalf("fetch: %v, %d files", err, len(got))
	}
	dir := filepath.Join(t.TempDir(), "enoch")
	if Load(dir) != nil {
		t.Error("loaded from nowhere")
	}
	at := time.Unix(1798500000, 0)
	if err := Save(dir, got, at); err != nil {
		t.Fatal(err)
	}
	if c := Load(dir); c == nil || !c.At.Equal(at) || c.Table != Newest() || !reflect.DeepEqual(c.Files, files) {
		t.Errorf("load: %+v", c)
	}
	if err := os.Remove(filepath.Join(dir, "cfgeventgroups.xml")); err != nil || Load(dir) != nil {
		t.Errorf("a copy with a file missing was loaded (%v)", err)
	}
	if _, err := Fetch(context.Background(), "nowhere"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("no such map: %v", err)
	}
	broken = "db/events.xml"
	if _, err := Fetch(context.Background(), "enoch"); err == nil || !strings.Contains(err.Error(), "db/events.xml") {
		t.Errorf("a page instead of a file: %v", err)
	}
}

// With a real server's missions at hand (DZM_MISSIONS=<…/mpmissions>): a
// types.xml of 1.28 made from today's gets everything back, and whatever the
// other maps have besides.
func TestRealMissions(t *testing.T) {
	root := os.Getenv("DZM_MISSIONS")
	if root == "" {
		t.Skip("DZM_MISSIONS is not set")
	}
	all := map[string]Files{}
	for _, world := range worlds {
		if all[world] = Read(filepath.Join(root, "dayzOffline."+world)); all[world] == nil {
			t.Fatalf("%s: not all files are there", world)
		}
	}
	for _, world := range worlds {
		v, maps := all[world], map[string]string{}
		for _, w := range Others(world) {
			maps[w] = all[w]["db/types.xml"]
		}
		at := "1.28"
		if world == "nasdara" {
			at = Newest()
		}
		dir := t.TempDir()
		cut := func(p, tag, kind string, keep map[string]bool) string {
			src := v[p]
			for _, b := range dztypes.Blocks(src, tag) {
				if !keep[strings.ToLower(b.Name)] {
					src = strings.Replace(src, b.Text, "", 1)
				}
			}
			return src
		}
		files := map[string]string{}
		for p, s := range v {
			files[p] = s
		}
		kt, ke := upTo(t, world, Types, at), upTo(t, world, Events, at)
		files["db/types.xml"], files["db/events.xml"] = cut("db/types.xml", "type", Types, kt), cut("db/events.xml", "event", Events, ke)
		files["cfgspawnabletypes.xml"] = cut("cfgspawnabletypes.xml", "type", Types, func() map[string]bool {
			keep := map[string]bool{}
			for _, b := range dztypes.Blocks(v["cfgspawnabletypes.xml"], "type") {
				k := strings.ToLower(b.Name)
				v, _ := sinceTable().since(Types, k, column(world))
				keep[k] = v < 0 || kt[k]
			}
			return keep
		}())
		write(t, dir, files)
		start := time.Now()
		m := Open(dir, lists())
		things := m.Missing(world, true, v)
		look := m.Look(world, true, nil, nil)
		if near := m.Look(world, true, v, nil); at != Newest() && (look != near || look.Types == 0) {
			t.Errorf("%s: the table says %+v, the files %+v", world, look, near)
		}
		c := Choice{Scale: 1}
		for _, x := range things {
			if !x.New {
				t.Errorf("%s: %s %s counts as taken out", world, x.Kind, x.Name)
			}
			if x.Kind == Types {
				c.Types = append(c.Types, x.Name)
			} else {
				c.Events = append(c.Events, x.Name)
			}
		}
		scale := m.Scale(v)
		abroad := m.Abroad(v, maps)
		for _, x := range abroad {
			c.Abroad = append(c.Abroad, x.Name)
		}
		out, r, err := m.Add(v, maps, c)
		if err != nil {
			t.Fatal(err)
		}
		took := time.Since(start)
		if r.Abroad != len(abroad) || len(abroad) < 100 {
			t.Errorf("%s: %d of %d items of other maps", world, r.Abroad, len(abroad))
		}
		if err := m.Write(out); err != nil {
			t.Fatal(err)
		}
		after := Open(dir, lists())
		if left := after.Missing(world, true, v); len(left) != 0 {
			t.Errorf("%s: %d still missing", world, len(left))
		}
		if left := after.Abroad(v, maps); len(left) != 0 {
			t.Errorf("%s: %d items of other maps still have no amount", world, len(left))
		}
		if _, err := dztypes.Load(filepath.Join(dir, "db", "types.xml")); err != nil {
			t.Errorf("%s: %v", world, err)
		}
		r.Items, r.Amounts = nil, nil
		t.Logf("%s from %s: %+v; %d types, %d events, %d of other maps; %+v; loot ×%v; %v", world, at, look, len(c.Types), len(c.Events), len(abroad), r, scale, took.Round(time.Millisecond))
	}
}
