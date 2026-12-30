// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"dayzmanager/internal/app"
	"dayzmanager/internal/objects"
)

type objectsAnswer struct {
	Enabled bool          `json:"enabled"`
	Invalid string        `json:"invalid"`
	Init    int           `json:"init"`
	Files   []*objectFile `json:"files"`
}

func objectsNow(t *testing.T, h *handlers) objectsAnswer {
	t.Helper()
	var out objectsAnswer
	if code := call(t, h.objectsList, "GET", "", &out); code != 200 {
		t.Fatalf("list: %d", code)
	}
	return out
}

func uploadObjects(t *testing.T, h *handlers, fields map[string]string, files ...[2]string) (results []objectsResult, flagSet bool) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	for _, f := range files {
		w, err := mw.CreateFormFile("files", f[0])
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(f[1]))
	}
	mw.Close()
	req := httptest.NewRequest("POST", "/api/objects/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.objectsUpload(rec, req)
	if rec.Code != 200 {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Results []objectsResult
		FlagSet bool
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out.Results, out.FlagSet
}

// objectsApp is a server on Chernarus with the vanilla kind of settings:
// cfggameplay.json there, and not switched on.
func objectsApp(t *testing.T) (*handlers, *app.App, string) {
	t.Helper()
	h, a := twoMaps(t)
	md := filepath.Join(a.ServerDir, "mpmissions", "dayzOffline.chernarusplus")
	put(t, filepath.Join(md, "cfggameplay.json"), "{\n    \"version\": 131,\n    \"WorldsData\": {\n        \"lightingConfig\": 1,\n        \"objectSpawnersArr\": []\n    }\n}\n")
	return h, a, md
}

const oneHouse = `SpawnObject("Land_House_1W01", "5000 200 6000", "90 0 0");`

func TestObjectsUploadIsSwitchedOn(t *testing.T) {
	h, _, md := objectsApp(t)
	if objectsNow(t, h).Enabled {
		t.Fatal("cfggameplay.json is on before anything was done")
	}
	res, flagSet := uploadObjects(t, h, nil, [2]string{"Мой Город.c", oneHouse + "\n" + oneHouse}, [2]string{"notes.txt", "nothing"},
		[2]string{"bad.json", "{\"Objects\": [\n{\"name\": 5}]}"}, [2]string{"empty.json", `{"Objects": []}`})
	if len(res) != 4 || !flagSet {
		t.Fatalf("%+v %v", res, flagSet)
	}
	if r := res[0]; r.Path != "custom/moy_gorod.json" || r.Count != 2 || r.Format != objects.Init || r.Problems[objects.Twice] != 1 {
		t.Errorf("the town: %+v", r)
	}
	for i, want := range map[int]string{1: "objects.err.format", 2: "objects.err.syntax", 3: "objects.err.empty"} {
		if res[i].Error != want || res[i].Path != "" {
			t.Errorf("%s: %+v, want %s", res[i].Name, res[i], want)
		}
	}
	got := objectsNow(t, h)
	if !got.Enabled || len(got.Files) != 1 || !got.Files[0].On || got.Files[0].Count != 2 || !reflect.DeepEqual(got.Files[0].XZ, []float64{5000, 6000, 5000, 6000}) {
		t.Fatalf("%+v", got.Files[0])
	}
	var layer struct{ XZ []float64 }
	if code := call(t, h.mapObjects, "GET", "", &layer); code != 200 || len(layer.XZ) != 4 || layer.XZ[1] != 6000 {
		t.Errorf("the layer of the other maps: %d %+v", code, layer)
	}
	// The rest of cfggameplay.json is as it was.
	if s := readString(t, filepath.Join(md, "cfggameplay.json")); !strings.Contains(s, "    \"version\": 131,\n    \"WorldsData\": {\n        \"lightingConfig\": 1,\n") || !strings.Contains(s, `"custom/moy_gorod.json"`) {
		t.Fatalf("%s", s)
	}
	// The same file again changes nothing; about a newer one it asks first, then
	// puts it beside or over the old one.
	if res, _ = uploadObjects(t, h, nil, [2]string{"Мой Город.c", oneHouse + "\n" + oneHouse}); res[0].Path != "custom/moy_gorod.json" {
		t.Errorf("the same again: %+v", res[0])
	}
	if res, _ = uploadObjects(t, h, nil, [2]string{"Мой Город.c", oneHouse}); res[0].Path != "" || res[0].Exists != "custom/moy_gorod.json" || len(objectsNow(t, h).Files) != 1 {
		t.Errorf("not asked: %+v", res[0])
	}
	if res, _ = uploadObjects(t, h, map[string]string{"same": "keep"}, [2]string{"Мой Город.c", oneHouse}); res[0].Path != "custom/moy_gorod-2.json" || res[0].Replaced {
		t.Errorf("beside: %+v", res[0])
	}
	if res, _ = uploadObjects(t, h, map[string]string{"same": "replace"}, [2]string{"Мой Город.c", oneHouse}); res[0].Path != "custom/moy_gorod.json" || !res[0].Replaced {
		t.Errorf("over: %+v", res[0])
	}
	// Pasted lines.
	if res, _ = uploadObjects(t, h, map[string]string{"text": `SpawnObject("Barrel_Blue", "1 2 3", "0 0 0");`, "name": "Barrels"}); res[0].Path != "custom/barrels.json" || res[0].Count != 1 {
		t.Errorf("pasted: %+v", res[0])
	}
}

// A newer build of a file that lies somewhere else in the mission goes over
// that one: beside it, everything would stand there twice.
func TestObjectsReplaceAnywhereInTheMission(t *testing.T) {
	h, _, md := objectsApp(t)
	put(t, filepath.Join(md, "cfggameplay.json"), `{"WorldsData": {"objectSpawnersArr": ["Town.json"]}}`)
	put(t, filepath.Join(md, "Town.json"), `{"Objects": [{"name": "Land_House_1W01", "pos": [5000, 200, 6000], "ypr": [90, 0, 0]}]}`)
	if res, _ := uploadObjects(t, h, nil, [2]string{"town.c", oneHouse}); res[0].Path != "Town.json" {
		t.Errorf("the same objects laid out otherwise: %+v", res[0])
	}
	newer := oneHouse + "\n" + strings.ReplaceAll(oneHouse, "5000", "5100")
	if res, _ := uploadObjects(t, h, nil, [2]string{"town.c", newer}); res[0].Exists != "Town.json" {
		t.Errorf("not asked: %+v", res[0])
	}
	if res, _ := uploadObjects(t, h, map[string]string{"same": "replace"}, [2]string{"town.c", newer}); res[0].Path != "Town.json" || res[0].Count != 2 {
		t.Errorf("replaced: %+v", res[0])
	}
	if got := objectsNow(t, h); len(got.Files) != 1 || got.Files[0].Count != 2 {
		t.Errorf("%+v", got.Files)
	}
}

func TestObjectFilesOfAMission(t *testing.T) {
	h, _, md := objectsApp(t)
	put(t, filepath.Join(md, "cfggameplay.json"), `{"WorldsData": {"objectSpawnersArr": ["./custom/a.json", "custom\\b.json", "gone.json", "../../secret.json", "custom/A.json", "custom/bad.json"]}}`)
	put(t, filepath.Join(md, "custom", "a.json"), `{"Objects": [{"name": "Land_A", "pos": [1, 2, 3], "ypr": [0, 0, 0]}]}`)
	put(t, filepath.Join(md, "custom", "b.json"), `{"Objects": [{"name": "Land_A", "pos": [1, 2, 3], "ypr": [0, 0, 0], "enableCEPersistency": 1}, {"name": "dz/x.p3d", "pos": [99999, 2, 3]}]}`)
	put(t, filepath.Join(md, "custom", "bad.json"), "{\"Objects\": [\n{\"name\": \"x\",}]}")
	put(t, filepath.Join(md, "unused", "c.json"), `{"Objects": [{"name": "Land_C", "pos": [1, 2, 3]}]}`)
	put(t, filepath.Join(md, "storage_1", "d.json"), `{"Objects": [{"name": "Land_D", "pos": [1, 2, 3]}]}`)
	put(t, filepath.Join(md, "loadouts", "kit.json"), `{"name": "kit"}`)
	got := map[string]*objectFile{}
	var order []string
	for _, f := range objectsNow(t, h).Files {
		if got[f.Path] == nil {
			got[f.Path] = f
		}
		order = append(order, f.Path+":"+f.State)
	}
	want := []string{"custom/a.json:twice", "custom/b.json:", "gone.json:missing", "../../secret.json:outside", "custom/bad.json:broken", "unused/c.json:"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("%q\nwant\n%q", order, want)
	}
	if b := got["custom/b.json"]; b.Persist != 1 || !reflect.DeepEqual(b.Bad, []int{0, 1}) || b.Problems[objects.Twice] != 1 || b.Problems[objects.Model] != 1 {
		t.Errorf("b.json: %+v", b)
	}
	if b := got["custom/bad.json"]; b.Line != 2 || b.Error == "" {
		t.Errorf("bad.json: %+v", b)
	}
	if got["unused/c.json"].On {
		t.Error("a file nobody lists is shown as on")
	}

	// Off: every spelling of it goes, the others stay in their order.
	if code := call(t, h.objectsToggle, "POST", `{"path":"custom/a.json","on":false}`, nil); code != 200 {
		t.Fatalf("toggle: %d", code)
	}
	if code := call(t, h.objectsDelete, "POST", `{"path":"gone.json"}`, nil); code != 200 {
		t.Fatalf("delete a missing file: %d", code)
	}
	if code := call(t, h.objectsToggle, "POST", `{"path":"../../secret.json","on":false}`, nil); code != 200 {
		t.Fatalf("toggle an outside file: %d", code)
	}
	if code := call(t, h.objectsToggle, "POST", `{"path":"unused/c.json","on":true}`, nil); code != 200 {
		t.Fatalf("toggle on: %d", code)
	}
	var gp struct {
		WorldsData struct{ ObjectSpawnersArr []string }
	}
	if err := json.Unmarshal([]byte(readString(t, filepath.Join(md, "cfggameplay.json"))), &gp); err != nil {
		t.Fatal(err)
	}
	if want := []string{`custom\b.json`, "custom/bad.json", "unused/c.json"}; !reflect.DeepEqual(gp.WorldsData.ObjectSpawnersArr, want) {
		t.Fatalf("%q, want %q", gp.WorldsData.ObjectSpawnersArr, want)
	}
}

func TestObjectsEditAndClean(t *testing.T) {
	h, _, md := objectsApp(t)
	uploadObjects(t, h, map[string]string{"name": "x", "text": `[{"name":"Land_A","pos":[1,2,3],"enableCEPersistency":1},{"name":"Land_B","pos":[4,5,6],"ypr":[7,8,9],"scale":2},{"name":"Land_A","pos":[1,2,3]},{"name":"DZ/houses/a.p3d","pos":[1,2,3]}]`})
	var list struct {
		MTime   int64
		Objects []objectRow
	}
	read := func() []string {
		t.Helper()
		rec := httptest.NewRecorder()
		h.objectsFile(rec, httptest.NewRequest("GET", "/api/objects/file?path=custom/x.json", nil))
		list.Objects = nil
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
			t.Fatalf("%v %s", err, rec.Body.String())
		}
		var out []string
		for _, o := range list.Objects {
			out = append(out, o.Name+" "+string(o.Problem))
		}
		return out
	}
	if got, want := read(), []string{"Land_A ", "Land_B ", "Land_A twice", "DZ/houses/a.p3d model"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
	b := list.Objects[1]
	body, _ := json.Marshal(map[string]interface{}{"path": "custom/x.json", "mtime": list.MTime, "remove": []int{1}})
	var res struct {
		MTime          int64
		Count, Removed int
	}
	if code := call(t, h.objectsEdit, "POST", string(body), &res); code != 200 || res.Count != 3 || res.Removed != 1 {
		t.Fatalf("remove: %d %+v", code, res)
	}
	// Put back where it was.
	body, _ = json.Marshal(map[string]interface{}{"path": "custom/x.json", "mtime": res.MTime, "insert": []interface{}{map[string]interface{}{"at": 1, "object": b}}})
	if code := call(t, h.objectsEdit, "POST", string(body), &res); code != 200 {
		t.Fatalf("insert: %d", code)
	}
	if got := read(); got[1] != "Land_B " || list.Objects[1].YPR != [3]float64{7, 8, 9} || list.Objects[1].Scale != 2 {
		t.Fatalf("%q %+v", got, list.Objects[1])
	}
	// An older page does not cut into a newer file.
	if code := call(t, h.objectsEdit, "POST", `{"path":"custom/x.json","mtime":1,"remove":[0]}`, nil); code != 409 {
		t.Fatalf("a page that is behind: %d", code)
	}
	if code := call(t, h.objectsEdit, "POST", fmt.Sprintf(`{"path":"custom/x.json","mtime":%d,"remove":[2,3],"noPersist":true}`, list.MTime), &res); code != 200 || res.Removed != 2 {
		t.Fatalf("remove several: %d %+v", code, res)
	}
	if got := read(); !reflect.DeepEqual(got, []string{"Land_A ", "Land_B "}) || list.Objects[0].Persist {
		t.Fatalf("%q %+v", got, list.Objects)
	}
	if baks, _ := filepath.Glob(filepath.Join(md, "custom", "x.json.bak.*")); len(baks) == 0 {
		t.Error("no backup of the file")
	}
	if code := call(t, h.objectsDelete, "POST", `{"path":"custom/x.json"}`, nil); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	if _, err := os.Stat(filepath.Join(md, "custom", "x.json")); !os.IsNotExist(err) || len(objectsNow(t, h).Files) != 0 {
		t.Fatal("still there")
	}
}

func TestObjectsMoveOutOfTheScript(t *testing.T) {
	h, _, md := objectsApp(t)
	script := "void main()\n{\n\t" + oneHouse + "\n}\n"
	put(t, filepath.Join(md, "init.c"), script)
	if got := objectsNow(t, h); got.Init != 1 {
		t.Fatalf("%d objects seen in init.c", got.Init)
	}
	var res struct {
		Path  string
		Count int
	}
	if code := call(t, h.objectsFromInit, "POST", "{}", &res); code != 200 || res.Count != 1 || res.Path != "custom/init_objects.json" {
		t.Fatalf("%d %+v", code, res)
	}
	if s := readString(t, filepath.Join(md, "init.c")); s != strings.Replace(script, "\t"+oneHouse, "// \t"+oneHouse, 1) {
		t.Fatalf("%s", s)
	}
	if got := objectsNow(t, h); got.Init != 0 || len(got.Files) != 1 || got.Files[0].Count != 1 {
		t.Fatalf("%+v", got)
	}
}

// A broken cfggameplay.json is not written over, and says so.
func TestObjectsWithABrokenGameplayFile(t *testing.T) {
	h, _, md := objectsApp(t)
	const broken = "{\n\"version\": 131,\n}"
	put(t, filepath.Join(md, "cfggameplay.json"), broken)
	put(t, filepath.Join(md, "custom", "a.json"), `{"Objects": [{"name": "Land_A", "pos": [1, 2, 3]}]}`)
	if got := objectsNow(t, h); got.Invalid == "" {
		t.Fatalf("%+v", got)
	}
	var e struct{ Error string }
	if code := call(t, h.objectsToggle, "POST", `{"path":"custom/a.json","on":true}`, &e); code != 409 || e.Error != "objects.err.gameplay" {
		t.Fatalf("%d %+v", code, e)
	}
	if s := readString(t, filepath.Join(md, "cfggameplay.json")); s != broken {
		t.Fatalf("%s", s)
	}
}

func TestObjectFileNames(t *testing.T) {
	for in, want := range map[string]string{
		"Balota Airfield.dze": "balota_airfield", `C:\maps\my town.v2.json`: "my_town_v2", "Щит и Ёж.map": "schit_i_ezh", "基地.json": "objects",
		"init.c": "init", "...": "objects", "a__b--.json": "a_b", strings.Repeat("x", 90) + ".json": strings.Repeat("x", 60),
	} {
		if got := objectFileBase(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
