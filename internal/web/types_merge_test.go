// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Pasted <type> entries add new ones and replace existing ones (or keep
// them); the rest of the file — its comments too — stays as it was.
func TestTypesMergePasted(t *testing.T) {
	h, dir := testHandlers(t)
	setMission(t, dir, "dayzOffline.chernarusplus")
	p := filepath.Join(dir, "mpmissions", "dayzOffline.chernarusplus", "db", "types.xml")
	put(t, p, "<types>\n    <!-- vanilla -->\n    <type name=\"Apple\"><nominal>10</nominal></type>\n    <type name=\"Pear\"><nominal>5</nominal></type>\n</types>\n")

	paste := `<type name="apple"><nominal>40</nominal><min>20</min></type>
<type name="MyMod_Rifle"><nominal>3</nominal><usage name="Military"/></type>`
	post := func(body map[string]interface{}) (int, map[string][]string) {
		b, _ := json.Marshal(body)
		rec := httptest.NewRecorder()
		h.typesMerge(rec, httptest.NewRequest("POST", "/api/types/merge", strings.NewReader(string(b))))
		var out map[string][]string
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	code, out := post(map[string]interface{}{"xml": paste, "dryRun": true})
	if code != 200 || len(out["added"]) != 1 || len(out["replaced"]) != 1 {
		t.Fatalf("dry run = %d %v", code, out)
	}
	if b, _ := os.ReadFile(p); strings.Contains(string(b), "MyMod_Rifle") {
		t.Fatal("a dry run wrote the file")
	}

	code, out = post(map[string]interface{}{"xml": paste, "keep": true})
	if code != 200 || len(out["added"]) != 1 || len(out["kept"]) != 1 {
		t.Fatalf("keep = %d %v", code, out)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "MyMod_Rifle") || !strings.Contains(string(b), "<nominal>10</nominal>") || !strings.Contains(string(b), "<!-- vanilla -->") {
		t.Fatalf("keep wrote:\n%s", b)
	}

	code, out = post(map[string]interface{}{"xml": "<?xml version=\"1.0\"?>\n<types>" + paste + "</types>"})
	if code != 200 || len(out["replaced"]) != 2 {
		t.Fatalf("replace = %d %v", code, out)
	}
	b, _ = os.ReadFile(p)
	if !strings.Contains(string(b), "<nominal>40</nominal>") || !strings.Contains(string(b), "<nominal>5</nominal>") {
		t.Fatalf("replace wrote:\n%s", b)
	}
	// "apple" replaced the file's "Apple": one entry, the file's spelling,
	// the old number gone (it used to be appended as a second entry).
	if strings.Count(strings.ToLower(string(b)), `<type name="apple"`) != 1 || !strings.Contains(string(b), `<type name="Apple"`) || strings.Contains(string(b), "<nominal>10</nominal>") {
		t.Fatalf("a different letter case made a second entry:\n%s", b)
	}

	if code, _ := post(map[string]interface{}{"xml": "<events><event name=\"x\"/></events>"}); code == 200 {
		t.Fatal("XML without <type> entries was accepted")
	}

	rec := httptest.NewRecorder()
	h.typesExport(rec, httptest.NewRequest("GET", "/api/types/export", nil))
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Disposition"), "types.xml") || !strings.Contains(rec.Body.String(), "MyMod_Rifle") {
		t.Fatalf("export = %d %q", rec.Code, rec.Header().Get("Content-Disposition"))
	}
}
