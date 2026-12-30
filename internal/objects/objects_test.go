// Copyright (c) 2026 Aristarh Ucolov.
package objects

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
)

func names(objs []Object) []string {
	var out []string
	for _, o := range objs {
		out = append(out, o.Name)
	}
	return out
}

// The list of Bohemia's own example, and the two spellings of yes.
func TestReadAndWriteTheGamesList(t *testing.T) {
	src := "\ufeff" + `{"Objects": [
		{"name": "Land_Wall_Gate_FenR", "pos": [8406.501953, 107.736824, 12782.338867], "ypr": [0.0, 90.5, -0.0], "scale": 1, "enableCEPersistency": 0},
		{"name": "Barrel_Blue", "pos": [1, 2, 3], "ypr": [0, 0, 0], "scale": 0.5, "enableCEPersistency": true, "customString": "a \"b\" <c>"},
		{"name": "WoodenCrate", "pos": [4, 5, 6]}
	]}`
	objs, err := Read([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(objs) != 3 || objs[0].Pos[2] != 12782.338867 || !objs[1].Persist || objs[1].Scale != 0.5 || objs[2].Scale != 0 {
		t.Fatalf("%+v", objs)
	}
	out := Write(objs)
	if !json.Valid(out) || bytes.Contains(out, []byte("e+")) {
		t.Fatalf("%s", out)
	}
	again, err := Read(out)
	if err != nil {
		t.Fatal(err)
	}
	if again[1].Custom != `a "b" <c>` || again[2].Scale != 1 || math.Abs(again[0].Pos[0]-8406.501953) > 0.001 {
		t.Fatalf("%+v", again)
	}
	if got := string(Write(again)); got != string(out) {
		t.Fatalf("written twice, not the same:\n%s\n%s", out, got)
	}
}

func TestReadIsAsStrictAsTheGame(t *testing.T) {
	_, err := Read([]byte("{\"Objects\": [\n{\"name\": \"A\", \"pos\": [1,2,3]},\n]}"))
	var se *SyntaxError
	if !errors.As(err, &se) || se.Line != 3 {
		t.Fatalf("a comma too many: %v", err)
	}
	if _, err = Read([]byte("{\"Objects\": [\n{\"name\": \"A\",\n\"pos\": \"1 2 3\"}]}")); !errors.As(err, &se) || se.Line != 3 {
		t.Fatalf("a position as text: %v", err)
	}
	// Coming from outside, the same mistakes are mended.
	for _, src := range []string{"// my town\n{\"Objects\": [\n{\"name\": \"A\", \"pos\": [1,2,3]},\n]}", "{\"Objects\": [ // my town\n{\"name\": \"A\", \"pos\": [1,2,3]},\n]}"} {
		if b, err := Import([]byte(src)); err != nil || b.Format != Spawner || len(b.Objects) != 1 {
			t.Fatalf("%s: %+v %v", src, b, err)
		}
	}
}

func TestImportInitLines(t *testing.T) {
	src := `void main() {
	// SpawnObject("Land_Gone", "1 2 3", "0 0 0");
	/* SpawnObject("Land_Gone2", "1 2 3", "0 0 0"); */
	SpawnObject("Land_Mil_Barracks1", "7500.000000 210.500000 7612.250000", "-90.000000 0.000000 -0.000000");
	SpawnObject( "Land_Sign", "1 2 3" , "4 5 6", 1.5 ); SpawnObject("StaticObj_Wall", "7, 8, 9", "0, 0, 0", 0.999998);
	GetGame().CreateObject("Barrel_Green", "1 2 3");
	Print("http://x", "a b c", "d e f");
	AddCar("OffroadHatchback", Vector(10, 20, 30), Vector(0, 0, 0));
	SpawnObject("dz\plants\tree\t_BetulaPendula_2w.p3d", "1 2 3", "1.570796 0 0", 1);
}

static Object SpawnObject(string type, vector position, vector orientation, float scale = 1.0) {}
`
	b, err := Import([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Land_Mil_Barracks1", "Land_Sign", "StaticObj_Wall", "OffroadHatchback", "DZ/plants/tree/t_betulapendula_2w.p3d"}; !reflect.DeepEqual(names(b.Objects), want) {
		t.Fatalf("%q", names(b.Objects))
	}
	if b.Format != Init || b.Objects[0].YPR[0] != -90 || b.Objects[0].Pos[1] != 210.5 || b.Objects[1].Scale != 1.5 || b.Objects[2].Scale != 1 || b.Objects[3].Pos[2] != 30 {
		t.Fatalf("%+v", b)
	}
	// A vanilla init.c has the function and no objects.
	if _, err := Import([]byte("void main() {}\nstatic Object SpawnObject(string type) {}")); err != ErrEmpty {
		t.Errorf("no objects: %v", err)
	}
	if _, err := Import([]byte("just a text\nof two lines")); err != ErrFormat {
		t.Errorf("some text: %v", err)
	}
}

func TestTakeCallsLeavesAValidScript(t *testing.T) {
	src := "void main()\r\n{\r\n\tSpawnObject(\"Land_A\", \"1 2 3\", \"0 0 0\"); // gate\r\n" +
		"\tObject o = SpawnObject(\"Land_B\", \"1 2 3\", \"0 0 0\");\r\n" +
		"\tif (x) SpawnObject(\"Land_C\", \"1 2 3\", \"0 0 0\");\r\n" +
		"\t// SpawnObject(\"Land_D\", \"1 2 3\", \"0 0 0\");\r\n" +
		"\tSpawnObject(\"Land_E\", \"4 5 6\", \"7 8 9\", 0.999999);\r\n}\r\n"
	out, objs := TakeCalls(src)
	if want := []string{"Land_A", "Land_E"}; !reflect.DeepEqual(names(objs), want) || objs[1].Scale != 1 {
		t.Fatalf("%+v", objs)
	}
	want := strings.Replace(strings.Replace(src, "\tSpawnObject(\"Land_A", "// \tSpawnObject(\"Land_A", 1), "\tSpawnObject(\"Land_E", "// \tSpawnObject(\"Land_E", 1)
	if out != want {
		t.Fatalf("got\n%s\nwant\n%s", out, want)
	}
	if again, objs := TakeCalls(out); len(objs) != 0 || again != out {
		t.Fatalf("a second time: %+v", objs)
	}
}

func TestImportExpansionMap(t *testing.T) {
	src := "// Town\r\n" +
		"ExpansionATM_1|3684.090820 402.672913 5981.735840|159.101990 0.000000 0.000000\r\n" +
		"-Land_House_1W02|4389.718262 304.723969 6460.789551\r\n" +
		"Fireplace|1 2 3|0 0 0|true\r\n" +
		"M4A1|1 2 3|0 0 0|M4_RISHndgrd,M4_OEBttstck,\r\n" +
		"ExpansionTraderDenis.Weapons|1 2 3|0 0 0|TTSKOPants\r\n" +
		"Broken|1 2|0 0 0\r\n\r\n"
	b, err := Import([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"ExpansionATM_1", "Fireplace", "M4A1"}; !reflect.DeepEqual(names(b.Objects), want) {
		t.Fatalf("%q", names(b.Objects))
	}
	if b.Format != Expansion || b.Removed != 1 || b.Attached != 1 || b.Traders != 1 || b.Broken != 1 || b.Objects[0].Pos[2] != 5981.735840 {
		t.Fatalf("%+v", b)
	}
}

func TestImportEditorAndOfflineJSON(t *testing.T) {
	b, err := Import([]byte(`{"MapName": "ChernarusPlus", "CameraPosition": [1, 2, 3], "EditorObjects": [
		{"Type": "Land_A", "DisplayName": "Land_A", "Position": [1, 2, 3], "Orientation": [90, 0, 0], "Scale": 1, "Flags": 2147483647},
		{"Type": "Helper", "Position": "4 5 6", "Orientation": "0 0 0", "EditorOnly": 1},
		{"Type": "AKM", "Position": [4, 5, 6], "Orientation": [0, 0, 0], "Attachments": ["Mag_AKM_30Rnd"]}],
		"EditorHiddenObjects": [{"Type": "Land_B", "Position": [1, 2, 3], "Flags": 0}, {"Type": "", "Position": [1, 2, 3], "Flags": 0}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names(b.Objects), []string{"Land_A", "AKM"}) || b.Format != Editor || b.Removed != 2 || b.EditorOnly != 1 || b.Attached != 1 || b.Objects[1].Scale != 1 {
		t.Fatalf("%+v", b)
	}
	b, err = Import([]byte(`{"name": "latest", "m_SceneObjects": [{"param1": "Land_A", "param2": [1, 2, 3], "param3": [4, 5, 6]}]}`))
	if err != nil || b.Format != Offline || len(b.Objects) != 1 || b.Objects[0].YPR != [3]float64{4, 5, 6} {
		t.Fatalf("%+v %v", b, err)
	}
	if _, err := Import([]byte(`{"Areas": []}`)); err != ErrFormat {
		t.Errorf("some other JSON: %v", err)
	}
	if _, err := Import([]byte(`{"Objects": []}`)); err != ErrEmpty {
		t.Errorf("an empty list: %v", err)
	}
}

// ---- the editor's binary file

type binWriter struct{ bytes.Buffer }

func (w *binWriter) i(v int)     { _ = binary.Write(w, binary.LittleEndian, int32(v)) }
func (w *binWriter) f(v float32) { _ = binary.Write(w, binary.LittleEndian, v) }
func (w *binWriter) s(v string)  { w.i(len(v)); w.WriteString(v) }
func (w *binWriter) v(a, b, c float32) {
	w.i(3)
	w.f(a)
	w.f(b)
	w.f(c)
}

func editorFile(version int, model bool) []byte {
	w := &binWriter{}
	w.s("EditorBinned")
	w.i(version)
	w.s("ChernarusPlus")
	w.v(1, 2, 3)
	w.i(3)
	for i, name := range []string{"Land_Boat", "Helper", "M4A1"} {
		w.s(name)
		w.s(name)
		w.v(float32(i)+0.25, 100, 200)
		w.v(-90, 0, 0)
		w.f(0.9999788)
		w.i(math.MaxInt32)
		if version >= 2 {
			if name == "M4A1" {
				w.i(1)
				w.s("M4_OEBttstck")
			} else {
				w.i(0)
			}
			w.i(1)
			w.s("ExpansionTraderType")
			w.s("SerializableParam1<string>")
			w.s("Weapons")
		}
		if version >= 3 {
			w.i(map[bool]int{true: 1}[name == "Helper"])
			w.i(1)
			w.i(0)
			w.i(0)
		}
		if model {
			w.s(`dz\` + name + ".p3d")
		}
	}
	w.i(1)
	w.s("Land_Old")
	w.v(7, 8, 9)
	w.i(0)
	return w.Bytes()
}

func TestImportEditorBinary(t *testing.T) {
	for _, tc := range []struct {
		version int
		model   bool
		want    []string
	}{
		{1, false, []string{"Land_Boat", "Helper", "M4A1"}},
		{2, false, []string{"Land_Boat", "Helper", "M4A1"}},
		{3, false, []string{"Land_Boat", "M4A1"}},
		{4, false, []string{"Land_Boat", "M4A1"}},
		{4, true, []string{"Land_Boat", "M4A1"}},
		{5, true, []string{"Land_Boat", "M4A1"}},
	} {
		data := editorFile(tc.version, tc.model)
		b, err := Import(data)
		if err != nil {
			t.Errorf("version %d: %v", tc.version, err)
			continue
		}
		if !reflect.DeepEqual(names(b.Objects), tc.want) || b.Removed != 1 || b.Objects[0].Pos[0] != 0.25 || b.Objects[0].Scale != 1 {
			t.Errorf("version %d: %+v", tc.version, b)
		}
		// Cut short anywhere, it is refused and nothing breaks.
		for n := len(data) - 1; n > 0; n -= 7 {
			if b, err := Import(data[:n]); err == nil {
				t.Fatalf("version %d, %d of %d bytes: %+v", tc.version, n, len(data), b)
			}
		}
	}
	// A length that would ask for gigabytes.
	w := &binWriter{}
	w.s("EditorBinned")
	w.i(5)
	w.s("x")
	w.v(1, 2, 3)
	w.i(math.MaxInt32)
	if _, err := Import(w.Bytes()); err == nil {
		t.Error("a list of two billion objects in 60 bytes")
	}
}

func TestChecker(t *testing.T) {
	c := &Checker{Size: 15360, Known: func(s string) bool { return strings.HasPrefix(s, "Land_") }}
	for _, tc := range []struct {
		o    Object
		want Problem
	}{
		{Object{Name: "Land_A", Pos: [3]float64{1, 2, 3}}, ""},
		{Object{Name: "land_a", Pos: [3]float64{1.001, 2, 3}}, Unknown},
		{Object{Name: "Land_A", Pos: [3]float64{1.001, 2, 3}}, Twice},
		{Object{Name: "Land_A", Pos: [3]float64{1, 2, 3}, YPR: [3]float64{90}}, ""},
		{Object{Name: " "}, NoName},
		{Object{Name: "Land_A", Pos: [3]float64{20000, 0, 5}}, OffMap},
		{Object{Name: "Land_A", Pos: [3]float64{1, 0, -5}}, OffMap},
		{Object{Name: "Mod_Tower", Pos: [3]float64{1, 0, 5}}, Unknown},
		{Object{Name: `DZ\plants\tree\t_a.p3d`, Pos: [3]float64{1, 0, 5}}, ""},
		{Object{Name: "DZ/rocks_bliss/stone.p3d", Pos: [3]float64{1, 0, 5}}, ""},
		{Object{Name: "dz/plants/tree/t_a.p3d", Pos: [3]float64{1, 0, 5}}, Model}, // the game minds the case
		{Object{Name: "DZ/structures/house.p3d", Pos: [3]float64{1, 0, 5}}, Model},
		{Object{Name: "DZ/plants/tree/t_a", Pos: [3]float64{1, 0, 5}}, Model},
	} {
		if got := c.Check(tc.o); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.o, got, tc.want)
		}
	}
	// Without the configs no class is called unknown.
	if got := (&Checker{}).Check(Object{Name: "Mod_Tower", Pos: [3]float64{99999, 0, 0}}); got != "" {
		t.Errorf("nothing known: %q", got)
	}
}

func TestFoldersFromTheScript(t *testing.T) {
	got := parseFolders("class ObjectSpawnerHandler\n{\n\tprotected static const ref TStringArray VALID_PATHS = {\n\t\t\"DZ\\\\plants\",\"DZ\\\\rocks\",\n\t\t\"DZ/plants\", \"DZ/rocks_new\",\n\t};")
	if want := []string{"DZ/plants", "DZ/rocks", "DZ/rocks_new"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
	if got := Folders(t.TempDir()); !reflect.DeepEqual(got, DefaultFolders) {
		t.Fatalf("without the game's files: %q", got)
	}
}
