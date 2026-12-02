// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	dztypes "dayzmanager/internal/types"
)

// A mod's files are judged by content: a loot table under any name can be
// installed (bare entries wrapped into a list), JSON and other XML cannot —
// not even when the page asks for it.
func TestModLootScanAndInstall(t *testing.T) {
	h, dir := testHandlers(t)
	put(t, filepath.Join(dir, "serverDZ.cfg"), "class Missions { class DayZ { template=\"dayzOffline.chernarusplus\"; }; };\n")
	mission := filepath.Join(dir, "mpmissions", "dayzOffline.chernarusplus")
	put(t, filepath.Join(mission, "cfgeconomycore.xml"), "<economycore>\n</economycore>\n")
	put(t, filepath.Join(mission, "db", "types.xml"), "<types><type name=\"AKM\"><nominal>5</nominal></type></types>")
	mod := filepath.Join(dir, "@MyMod")
	put(t, filepath.Join(mod, "Extras", "types.txt"), "Paste into types.xml:\n<type name=\"MyMod_Rifle\"><nominal>4</nominal></type>\n<type name=\"AKM\"><nominal>9</nominal></type>\n")
	put(t, filepath.Join(mod, "Extras", "config.json"), `{"Rifle": {"damage": 5}}`)
	put(t, filepath.Join(mod, "Extras", "events.xml"), `<events><event name="X"/></events>`)
	put(t, filepath.Join(mod, "readme.txt"), "Thanks for using MyMod")
	put(t, filepath.Join(mod, "addons", "inside.xml"), "<types><type name=\"Hidden\"/></types>")

	scan := func() map[string]map[string]interface{} {
		w := httptest.NewRecorder()
		h.modsScanTypes(w, httptest.NewRequest(http.MethodGet, "/api/mods/scan-types?mod=@MyMod", nil))
		if w.Code != 200 {
			t.Fatalf("scan: %d %s", w.Code, w.Body)
		}
		var r struct {
			Files []map[string]interface{} `json:"files"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		out := map[string]map[string]interface{}{}
		for _, f := range r.Files {
			out[f["rel"].(string)] = f
		}
		return out
	}
	files := scan()
	if len(files) != 4 {
		t.Fatalf("files %v (addons/ must not be searched)", files)
	}
	tx := files["Extras/types.txt"]
	if tx["kind"] != "types" || tx["types"] != 2.0 || tx["wrapped"] != true || tx["existing"] != 1.0 {
		t.Fatalf("types.txt %v", tx)
	}
	for rel, why := range map[string]string{"Extras/config.json": "json", "Extras/events.xml": "other", "readme.txt": "text"} {
		if f := files[rel]; f["kind"] != "other" || f["reason"] != why {
			t.Errorf("%s: %v, want reason %s", rel, f, why)
		}
	}

	install := func(rel, name string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"mod": "@MyMod", "rel": rel, "fileName": name})
		w := httptest.NewRecorder()
		h.modsInstallTypes(w, httptest.NewRequest(http.MethodPost, "/api/mods/install-types", bytes.NewReader(body)))
		return w
	}
	if w := install("Extras/config.json", "x.xml"); w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "modtypes.refused") {
		t.Fatalf("JSON installed: %d %s", w.Code, w.Body)
	}
	if w := install("../../serverDZ.cfg", "x.xml"); w.Code != http.StatusBadRequest {
		t.Fatalf("path out of the mod: %d %s", w.Code, w.Body)
	}
	w := install("Extras/types.txt", "MyMod_types.txt")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"file":"MyMod_types.xml"`) {
		t.Fatalf("install: %d %s", w.Code, w.Body)
	}
	dst := filepath.Join(mission, "moded_types", "MyMod_types.xml")
	doc, err := dztypes.Load(dst)
	if err != nil || len(doc.Types) != 2 {
		t.Fatalf("installed file: %v %v", doc, err)
	}
	if b, _ := os.ReadFile(dst); strings.Contains(string(b), "Paste into") {
		t.Fatalf("stray text written:\n%s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(mission, "cfgeconomycore.xml")); !strings.Contains(string(b), `<file name="MyMod_types.xml" type="types" />`) {
		t.Fatalf("not registered:\n%s", b)
	}
	// Scanned again: recognised as installed; AKM is still the base file's.
	tx = scan()["Extras/types.txt"]
	if tx["installed"] != "MyMod_types.xml" || tx["existing"] != 1.0 {
		t.Fatalf("rescan %v", tx)
	}
}

func TestModLootTarget(t *testing.T) {
	for in, want := range map[string]string{
		"MyMod_types.txt":  "MyMod_types.xml",
		"loot.json":        "loot.xml",
		"a.xml":            "a.xml",
		"../../evil":       "evil.xml",
		"":                 "My_Mod_types.xml",
		`sub\dir\name.xml`: "name.xml",
	} {
		if got := modLootTarget("@My Mod", in); got != want && !(in == `sub\dir\name.xml` && filepath.Separator == '/') {
			t.Errorf("modLootTarget(%q) = %q, want %q", in, got, want)
		}
	}
}
