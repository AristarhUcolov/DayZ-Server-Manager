// Copyright (c) 2026 Aristarh Ucolov.
package validator

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	dztypes "dayzmanager/internal/types"
)

func TestCustomObjects(t *testing.T) {
	dir := t.TempDir()
	m := filepath.Join(dir, "mpmissions", "dayzOffline.chernarusplus")
	write := func(rel, s string) {
		t.Helper()
		p := filepath.Join(m, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("cfggameplay.json", "{\n  \"version\": 131,\n  \"WorldsData\": {\"objectSpawnersArr\": [\"custom/a.json\", \"gone.json\", \"./custom\\\\A.json\", \"custom/number.json\", \"../x.json\"]}\n}\n")
	if err := os.WriteFile(filepath.Join(dir, "serverDZ.cfg"), []byte("hostname = \"x\";\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	write("custom/a.json", `{"Objects": [{"name": "Land_A", "pos": [1, 2, 3]}, {"name": "Mod_Wall", "pos": [1, 2, 3]}, {"name": "Mod_Wall", "pos": [2, 2, 3]}, {"name": "DZ/houses/b.p3d", "pos": [2, 2, 3]}]}`)
	write("custom/number.json", "{\"Objects\": [\n{\"name\": 5}]}")
	if _, err := os.Stat(filepath.Join(m, "custom", "A.json")); err != nil {
		write("cfggameplay.json", strings.ReplaceAll(`{"WorldsData": {"objectSpawnersArr": ["custom/a.json", "gone.json", "./custom/a.json", "custom/number.json", "../x.json"]}}`, "\t", ""))
	}
	o := Options{ServerDir: dir, Mission: "dayzOffline.chernarusplus", ServerCfg: "serverDZ.cfg",
		Classes: func() func(string) bool { return func(c string) bool { return strings.HasPrefix(c, "Land_") } }}
	find := func() map[string]Issue {
		out := map[string]Issue{}
		for _, is := range checkSpawners(o) {
			out[is.Code] = is
		}
		return out
	}
	got := find()
	var codes []string
	for c := range got {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	if want := []string{"objects.broken", "objects.flagOff", "objects.missing", "objects.twice", "objects.unplaced"}; !reflect.DeepEqual(codes, want) {
		t.Fatalf("%q, want %q", codes, want)
	}
	if a := got["objects.missing"].Args["files"]; a != "gone.json, ../x.json" {
		t.Errorf("missing: %q", a)
	}
	if a := got["objects.unplaced"].Args; a["n"] != "3" || a["total"] != "4" || a["names"] != "Mod_Wall, b.p3d" {
		t.Errorf("unplaced: %v", a)
	}
	if got["objects.broken"].Line != 2 {
		t.Errorf("broken: %+v", got["objects.broken"])
	}
	// Auto-fix cleans the list and nothing else: which objects stand there is
	// the admin's business.
	fixed, err := AutoFixWith(o, []string{"objects.missing", "objects.twice"})
	if err != nil || len(fixed) != 2 {
		t.Fatalf("%v %v", fixed, err)
	}
	list, err := dztypes.GameplayList(filepath.Join(m, "cfggameplay.json"), "WorldsData", "objectSpawnersArr")
	if want := []string{"custom/a.json", "custom/number.json"}; err != nil || !reflect.DeepEqual(list, want) {
		t.Fatalf("%q %v, want %q", list, err, want)
	}
	if got = find(); len(got) != 3 || got["objects.missing"].Code != "" || got["objects.twice"].Code != "" {
		t.Fatalf("%v", got)
	}
}
