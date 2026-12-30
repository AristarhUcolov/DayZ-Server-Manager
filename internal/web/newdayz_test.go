// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	dztypes "dayzmanager/internal/types"
	"dayzmanager/internal/vanilla"
)

const chernarus = "dayzOffline.chernarusplus"

// bohemiaSite stands in for Bohemia's repository; down turns it off.
func bohemiaSite(t *testing.T) (files map[string]string, down *bool, asked *int) {
	t.Helper()
	files = map[string]string{
		"db/types.xml": `<types>
    <type name="AKM"><nominal>10</nominal><min>5</min><category name="weapons"/><usage name="Military"/></type>
    <type name="M4A1"><nominal>1</nominal><min>1</min><category name="weapons"/></type>
    <type name="SCARH">
        <nominal>3</nominal>
        <min>1</min>
        <category name="weapons"/>
        <usage name="Military"/>
    </type>
</types>`,
		"db/events.xml": `<events>
    <event name="Loot"/>
    <event name="VehicleMotorbike"><nominal>25</nominal><min>5</min><children><child max="20" min="10" type="Motorbike_01_Blue"/></children></event>
</events>`,
		"cfgspawnabletypes.xml": `<spawnabletypes>
    <type name="SCARH"><attachments preset="scarStocks"/></type>
</spawnabletypes>`,
		"cfgrandompresets.xml": `<randompresets>
    <attachments chance="0.5" name="scarStocks"><item name="SCAR_StockBttstck" chance="1.0"/></attachments>
</randompresets>`,
		"cfgeventspawns.xml": `<eventposdef>
    <event name="VehicleMotorbike"><pos x="398.7" z="5169.2" a="10"/><pos x="1053.3" z="6674.2" a="0"/></event>
</eventposdef>`,
		"cfgeventgroups.xml":      "<eventgroupdef>\n</eventgroupdef>",
		"cfglimitsdefinition.xml": "<lists>\n    <categories>\n        <category name=\"weapons\"/>\n    </categories>\n    <usageflags>\n        <usage name=\"Military\"/>\n    </usageflags>\n</lists>",
	}
	down, asked = new(bool), new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		text, ok := files[strings.TrimPrefix(r.URL.Path, "/"+chernarus+"/")]
		if strings.HasSuffix(r.URL.Path, "/db/types.xml") && !strings.Contains(r.URL.Path, chernarus) {
			text, ok = files[strings.TrimPrefix(r.URL.Path, "/")] // another map's, when a test has it
		}
		if *down || !ok {
			http.Error(w, "no", http.StatusServiceUnavailable)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/db/types.xml") {
			*asked++
		}
		_, _ = io.WriteString(w, text)
	}))
	old := vanilla.Source
	vanilla.Source = srv.URL + "/"
	t.Cleanup(func() { vanilla.Source = old; srv.Close() })
	return files, down, asked
}

func newDayzCall(t *testing.T, fn http.HandlerFunc, method, body string, want int) map[string]interface{} {
	t.Helper()
	rec := httptest.NewRecorder()
	fn(rec, httptest.NewRequest(method, "/api/newdayz", strings.NewReader(body)))
	if rec.Code != want {
		t.Fatalf("%s → %d %s, want %d", body, rec.Code, rec.Body.String(), want)
	}
	var out map[string]interface{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func thingNames(d map[string]interface{}) string {
	var out []string
	for _, x := range d["things"].([]interface{}) {
		out = append(out, x.(map[string]interface{})["name"].(string))
	}
	return strings.Join(out, " ")
}

func readT(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// putMission writes a mission of the tuning test's items and nothing new.
func putMission(t *testing.T, dir, name string) string {
	t.Helper()
	mdir := filepath.Join(dir, "mpmissions", name)
	put(t, filepath.Join(mdir, "db", "types.xml"), tuneTypes)
	put(t, filepath.Join(mdir, "db", "events.xml"), "<events>\n    <event name=\"Loot\"/>\n</events>\n")
	put(t, filepath.Join(mdir, "cfgspawnabletypes.xml"), "<spawnabletypes>\n</spawnabletypes>\n")
	put(t, filepath.Join(mdir, "cfgrandompresets.xml"), "<randompresets>\n</randompresets>\n")
	put(t, filepath.Join(mdir, "cfgeventspawns.xml"), "<eventposdef>\n</eventposdef>\n")
	put(t, filepath.Join(mdir, "cfgeventgroups.xml"), "<eventgroupdef>\n</eventgroupdef>\n")
	put(t, filepath.Join(mdir, "cfglimitsdefinition.xml"), "<lists>\n    <categories>\n        <category name=\"weapons\"/>\n    </categories>\n    <usageflags>\n        <usage name=\"Military\"/>\n    </usageflags>\n</lists>\n")
	return mdir
}

// The names alone tell which version a types.xml is from, without asking
// anybody.
func TestNewDayzByTheNames(t *testing.T) {
	h, dir := testHandlers(t)
	_, _, asked := bohemiaSite(t)
	if d := newDayzCall(t, h.newDayz, "GET", "", 200); d["state"] != "none" {
		t.Errorf("no mission: %v", d)
	}
	setMission(t, dir, chernarus)
	table, err := os.ReadFile(filepath.Join("..", "vanilla", "since.txt"))
	if err != nil {
		t.Fatal(err)
	}
	// A types.xml of 1.28: every name up to the letter of that version.
	last, kind, versions := byte(0), "", 0
	old, all := &strings.Builder{}, &strings.Builder{}
	for _, line := range strings.Split(string(table), "\n") {
		line = strings.TrimSpace(line)
		name, rest, _ := strings.Cut(line, " ")
		switch {
		case line == "" || line[0] == '#':
		case line[0] == '[':
			kind = strings.Trim(line, "[]")
		case kind == "":
			versions++
			if rest == "1.28" {
				last = name[0]
			}
		case kind == "types" && rest[0] != '-':
			entry := "<type name=\"" + name + "\"><nominal>1</nominal></type>\n"
			all.WriteString(entry)
			if strings.ToLower(rest)[0] <= last {
				old.WriteString(entry)
			}
		}
	}
	types := filepath.Join(dir, "mpmissions", chernarus, "db", "types.xml")
	put(t, types, "<types>\n"+old.String()+"</types>\n")
	d := newDayzCall(t, h.newDayz, "GET", "", 200)
	if d["state"] != "new" || d["from"] != "1.28" || d["to"] != vanilla.Newest() || d["types"].(float64) < 20 || d["more"].(float64) < 300 || d["own"] != true {
		t.Errorf("a file of 1.28: %v", d)
	}
	put(t, types, "<types>\n"+all.String()+"</types>\n")
	put(t, filepath.Join(dir, "mpmissions", chernarus, "db", "events.xml"), "<events>\n<event name=\"VehicleMotorbike\"/><event name=\"InfectedSpooky\"/><event name=\"InfectedArmyDesert\"/></events>\n")
	if d = newDayzCall(t, h.newDayz, "GET", "", 200); d["types"].(float64)+d["more"].(float64) != 0 {
		t.Errorf("today's file: %v", d)
	}
	put(t, types, tuneTypes)
	if d = newDayzCall(t, h.newDayz, "GET", "", 200); d["state"] != "own" || d["from"] != "" {
		t.Errorf("somebody's own list: %v", d)
	}
	if *asked != 0 {
		t.Errorf("Bohemia's files were downloaded %d times for a look", *asked)
	}
}

// The list and what it adds: an item with its attachments, vehicles with
// their places; amounts boosted like the rest come back with ×1.
func TestNewDayzListAndAdd(t *testing.T) {
	h, dir := testHandlers(t)
	_, down, asked := bohemiaSite(t)
	setMission(t, dir, chernarus)
	mdir := putMission(t, dir, chernarus)
	types := filepath.Join(mdir, "db", "types.xml")

	d := newDayzCall(t, h.newDayzList, "POST", "", 200)
	if got := thingNames(d); got != "SCARH VehicleMotorbike" || d["source"] != "github" || d["at"] == nil || d["scale"].(float64) != 1 {
		t.Fatalf("list: %s, %v", got, d)
	}
	// The copy is good for a while, and stays when GitHub cannot be reached.
	*down = true
	if newDayzCall(t, h.newDayzList, "POST", "", 200); *asked != 1 {
		t.Errorf("downloaded %d times", *asked)
	}

	tune(t, h, `{"factor":2}`)
	d = newDayzCall(t, h.newDayzAdd, "POST", `{"types":["SCARH"],"events":["VehicleMotorbike"],"scale":2}`, 200)
	if d["types"].(float64) != 1 || d["events"].(float64) != 1 || d["attachments"].(float64) != 1 || d["presets"].(float64) != 1 || d["places"].(float64) != 2 {
		t.Errorf("added: %v", d)
	}
	if ty := loadType(t, types, "SCARH"); ty == nil || *ty.Nominal != 6 {
		t.Errorf("SCARH is not there twice as often: %+v", ty)
	}
	if !strings.Contains(readT(t, types), "<!-- keep me -->") {
		t.Error("the admin's comment is gone")
	}
	if s := readT(t, filepath.Join(mdir, "cfgeventspawns.xml")); strings.Count(s, "<pos ") != 2 {
		t.Errorf("places:\n%s", s)
	}
	if baks, _ := filepath.Glob(types + ".bak.*"); len(baks) != 2 { // the boost and this
		t.Errorf("%d backups", len(baks))
	}
	if got := thingNames(newDayzCall(t, h.newDayzList, "POST", "", 200)); got != "" {
		t.Errorf("still missing: %s", got)
	}
	tune(t, h, `{"reset":true}`)
	if a, s := loadType(t, types, "AKM"), loadType(t, types, "SCARH"); *a.Nominal != 10 || *s.Nominal != 3 {
		t.Errorf("after ×1: AKM %d, SCARH %d; want 10 and 3", *a.Nominal, *s.Nominal)
	}
	newDayzCall(t, h.newDayzAdd, "POST", `{"types":["SCARH"],"scale":21}`, 400)
}

// Without GitHub: the official mission beside a mission of the admin's own,
// or what a server update put aside.
func TestNewDayzWithoutGitHub(t *testing.T) {
	h, dir := testHandlers(t)
	files, down, _ := bohemiaSite(t)
	*down = true
	setMission(t, dir, "mine.chernarusplus")
	putMission(t, dir, "mine.chernarusplus")
	if d := newDayzCall(t, h.newDayzList, "POST", "", 502); d["error"] != "newdz.err.fetch" || !strings.Contains(d["detail"].(string), "503") {
		t.Errorf("nothing to compare with: %v", d)
	}
	newDayzCall(t, h.newDayzAdd, "POST", `{"types":["SCARH"]}`, 409)

	for p, s := range files {
		put(t, filepath.Join(dir, "mpmissions", chernarus, filepath.FromSlash(p)), s)
	}
	d := newDayzCall(t, h.newDayzList, "POST", "", 200)
	if thingNames(d) != "SCARH VehicleMotorbike" || d["source"] != "folder" || !strings.Contains(d["offline"].(string), "503") {
		t.Errorf("the official mission: %v", d)
	}
	if d = newDayzCall(t, h.newDayzAdd, "POST", `{"types":["SCARH"]}`, 200); d["types"].(float64) != 1 {
		t.Errorf("added from it: %v", d)
	}

	// The official mission itself, whose types.xml an update kept.
	setMission(t, dir, chernarus)
	mdir := putMission(t, dir, chernarus)
	const id = "20261229-120000"
	rel := "mpmissions/" + chernarus + "/db/types.xml"
	put(t, filepath.Join(h.app.ServerUpdatesDir(), id, "report.json"), `{"id":"`+id+`","finished":1798500000,"ok":true,"kept":["`+rel+`"]}`)
	put(t, filepath.Join(h.app.ServerUpdatesDir(), id, "new", filepath.FromSlash(rel)), files["db/types.xml"])
	d = newDayzCall(t, h.newDayzList, "POST", "", 200)
	if thingNames(d) != "SCARH" || d["source"] != "update" || d["at"].(float64) != 1798500000 {
		t.Errorf("an update's copies: %v", d)
	}
	newDayzCall(t, h.newDayzAdd, "POST", `{"types":["SCARH"]}`, 200)
	if doc, err := dztypes.Load(filepath.Join(mdir, "db", "types.xml")); err != nil || doc.Find("SCARH") == nil {
		t.Errorf("not added: %v", err)
	}
}

// The items of other maps: from their missions in the server's folder, from
// GitHub when a folder is gone; their amounts survive the ×1 of the loot.
func TestNewDayzAbroad(t *testing.T) {
	h, dir := testHandlers(t)
	files, down, _ := bohemiaSite(t)
	setMission(t, dir, chernarus)
	mdir := putMission(t, dir, chernarus)
	types := filepath.Join(mdir, "db", "types.xml")
	put(t, types, strings.Replace(tuneTypes, "<nominal>1</nominal>", "<nominal>0</nominal>", 1)) // the M4A1
	entry := func(name, nominal string) string {
		return `<type name="` + name + `"><nominal>` + nominal + `</nominal><min>2</min></type>`
	}
	put(t, filepath.Join(dir, "mpmissions", "dayzOffline.nasdara", "db", "types.xml"), "<types>"+entry("M4A1", "6")+entry("AKM", "3")+"</types>")
	files["dayzOffline.sakhal/db/types.xml"] = "<types>" + entry("M4A1", "9") + "</types>"

	d := newDayzCall(t, h.newDayzAbroad, "POST", "", 200)
	list := d["items"].([]interface{})
	if len(list) != 1 || len(d["maps"].(map[string]interface{})) != 2 {
		t.Fatalf("abroad: %v", d)
	}
	x := list[0].(map[string]interface{})
	if there := x["maps"].([]interface{}); x["name"] != "M4A1" || len(there) != 2 || there[0].(map[string]interface{})["world"] != "sakhal" {
		t.Errorf("the M4A1: %v", x)
	}
	*down = true // what was downloaded is enough
	tune(t, h, `{"factor":2}`)
	if d = newDayzCall(t, h.newDayzAdd, "POST", `{"abroad":["M4A1","AKM"],"scale":2}`, 200); d["abroad"].(float64) != 1 || d["types"].(float64) != 0 {
		t.Errorf("added: %v", d)
	}
	if m, a := loadType(t, types, "M4A1"), loadType(t, types, "AKM"); *m.Nominal != 18 || *m.Min != 4 || *a.Nominal != 20 {
		t.Errorf("M4A1 %d/%d, AKM %d; want 18/4 and 20", *m.Nominal, *m.Min, *a.Nominal)
	}
	tune(t, h, `{"reset":true}`)
	if m := loadType(t, types, "M4A1"); *m.Nominal != 9 {
		t.Errorf("after ×1 the M4A1 has %d, want 9", *m.Nominal)
	}
}

func TestUnknownThings(t *testing.T) {
	known := func(c string) bool { return c == "AKM" || c == "Motorbike_01_Blue" }
	for _, x := range []struct {
		t    vanilla.Thing
		want bool
	}{
		{vanilla.Thing{Kind: vanilla.Types, Name: "AKM"}, false},
		{vanilla.Thing{Kind: vanilla.Types, Name: "SCARH"}, true},
		{vanilla.Thing{Kind: vanilla.Events, Name: "VehicleMotorbike", Holds: []string{"Motorbike_09", "Motorbike_01_Blue"}}, false},
		{vanilla.Thing{Kind: vanilla.Events, Name: "VehicleBoat", Holds: []string{"Boat_01"}}, true},
		{vanilla.Thing{Kind: vanilla.Events, Name: "StaticHeliCrash"}, false},
	} {
		if got := unknownThing(x.t, known); got != x.want {
			t.Errorf("%s: unknown %v", x.t.Name, got)
		}
	}
}
