// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dayzmanager/internal/app"
	"dayzmanager/internal/config"
)

// twoMaps is a server with a Chernarus and a Livonia mission, Chernarus active.
func twoMaps(t *testing.T) (*handlers, *app.App) {
	t.Helper()
	h, a := profileApp(t)
	for m, who := range map[string]string{"dayzOffline.chernarusplus": "cherno", "dayzOffline.enoch": "livonia"} {
		dir := filepath.Join(a.ServerDir, "mpmissions", m)
		put(t, filepath.Join(dir, "init.c"), "void main() {} // "+who)
		put(t, filepath.Join(dir, "db", "types.xml"), "<types><!-- "+who+" --></types>")
		put(t, filepath.Join(dir, "cfgeconomycore.xml"), "<economycore>\n    <ce folder=\"custom\">\n        <file name=\""+who+".xml\" type=\"types\" />\n    </ce>\n</economycore>\n")
		put(t, filepath.Join(dir, "custom", who+".xml"), "<types/>")
		put(t, filepath.Join(dir, "env", "bear_territories.xml"), "<territory-type/>")
		put(t, filepath.Join(dir, "storage_1", "data", "types.xml"), "world data")
		put(t, filepath.Join(dir, "mapgrouppos.xml"), "<map/>")
	}
	setTemplate(t, a, "dayzOffline.chernarusplus", "cherno")
	return h, a
}

func setTemplate(t *testing.T, a *app.App, mission, host string) {
	t.Helper()
	put(t, filepath.Join(a.ServerDir, a.Cfg().ServerCfg), "hostname = \""+host+"\";\nclass Missions\n{\n\tclass DayZ\n\t{\n\t\ttemplate=\""+mission+"\";\n\t};\n};\n")
}

func read(t *testing.T, p ...string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(p...))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func names(files []configFile) map[string]bool {
	out := map[string]bool{}
	for _, f := range files {
		out[f.Name] = true
	}
	return out
}

// The set holds what makes up the configuration — also what cfgeconomycore.xml
// and cfggameplay.json name — and neither the world nor the map's own files.
func TestConfigSetHoldsTheConfiguration(t *testing.T) {
	h, a := twoMaps(t)
	dir := filepath.Join(a.ServerDir, "mpmissions", "dayzOffline.chernarusplus")
	put(t, filepath.Join(dir, "cfggameplay.json"), `{"version": 131, "PlayerData": {"spawnGearPresetFiles": ["loadouts/kit.json"]},
		"WorldsData": {"objectSpawnersArr": ["./custom/town.json", "../../secret.json", "storage_1/data/x.json"], "playerRestrictedAreaFiles": ["pra/zone.json"]}}`)
	for _, f := range []string{"loadouts/kit.json", "custom/town.json", "pra/zone.json", "dzm_vehicles/events.xml", "dzm_vehicles/sources.json", "moded_types/a.xml", "storage_1/data/x.json"} {
		put(t, filepath.Join(dir, filepath.FromSlash(f)), "{}")
	}
	put(t, filepath.Join(a.ServerDir, "secret.json"), "{}")
	got := names(h.configFiles(h.liveScope()))
	for _, want := range []string{"manager.json", "serverDZ.cfg", "mission/init.c", "mission/db/types.xml", "mission/custom/cherno.xml", "mission/env/bear_territories.xml",
		"mission/loadouts/kit.json", "mission/custom/town.json", "mission/pra/zone.json", "mission/dzm_vehicles/events.xml", "mission/dzm_vehicles/sources.json", "mission/moded_types/a.xml"} {
		if want == "manager.json" {
			continue // written with the first change of a setting
		}
		if !got[want] {
			t.Errorf("%s is missing from the set %v", want, got)
		}
	}
	for n := range got {
		if strings.Contains(n, "storage_") || strings.Contains(n, "mapgroup") || strings.Contains(n, "secret") || strings.Contains(n, "..") {
			t.Errorf("%s does not belong in the set", n)
		}
	}
}

func TestConfigTargetStaysInside(t *testing.T) {
	h, a := twoMaps(t)
	sc := h.liveScope()
	for _, bad := range []string{"mission/../../evil.xml", "mission/storage_1/data/types.xml", "mission/areaflags.map", "mission/mapgroupproto.xml",
		"mission/C:/evil.xml", "mission/run.bat", "mission/x.c", "battleye/bans.txt", "battleye/../x.cfg", "mission/", "x", "mission/a/..\\..\\..\\b.xml"} {
		if p, ok := h.configTarget(sc, bad); ok {
			t.Errorf("%q accepted: %s", bad, p)
		}
	}
	p, ok := h.configTarget(sc, "mission/moded_types/new.xml")
	if want := filepath.Join(a.ServerDir, "mpmissions", "dayzOffline.chernarusplus", "moded_types", "new.xml"); !ok || p != want {
		t.Errorf("a file that is gone from the disk: %q %v, want %q", p, ok, want)
	}
}

// A profile saved on Livonia and applied while Chernarus is active writes
// Livonia's mission and switches the map; Chernarus's files stay.
func TestProfileOfAnotherMap(t *testing.T) {
	h, a := twoMaps(t)
	mpm := filepath.Join(a.ServerDir, "mpmissions")
	setTemplate(t, a, "dayzOffline.enoch", "livonia")
	p := saveProfile(t, h, `{"name":"Livonia"}`)
	if p.Mission != "dayzOffline.enoch" || p.World != "Livonia" {
		t.Fatalf("profile says %q %q", p.Mission, p.World)
	}
	put(t, filepath.Join(mpm, "dayzOffline.enoch", "db", "types.xml"), "<types><!-- changed since --></types>")
	if err := os.Remove(filepath.Join(mpm, "dayzOffline.enoch", "custom", "livonia.xml")); err != nil {
		t.Fatal(err)
	}
	setTemplate(t, a, "dayzOffline.chernarusplus", "cherno")

	d, err := h.diffProfile(p.Slug, true)
	if err != nil || d.Mission == nil || d.Mission.To != "dayzOffline.enoch" {
		t.Fatalf("diff does not tell the map changes: %+v %v", d, err)
	}
	if _, _, err := h.applyProfileBySlug(p.Slug); err != nil {
		t.Fatal(err)
	}
	if s := read(t, mpm, "dayzOffline.chernarusplus", "db", "types.xml"); !strings.Contains(s, "cherno") {
		t.Fatalf("Chernarus was overwritten: %s", s)
	}
	if s := read(t, mpm, "dayzOffline.enoch", "db", "types.xml"); !strings.Contains(s, "livonia") {
		t.Fatalf("Livonia was not restored: %s", s)
	}
	// The registered custom file that was deleted since is back.
	read(t, mpm, "dayzOffline.enoch", "custom", "livonia.xml")
	if m, _ := h.missionTemplate(); m != "dayzOffline.enoch" {
		t.Fatalf("mission = %q", m)
	}

	// Its mission is gone: refused before anything is written.
	setTemplate(t, a, "dayzOffline.chernarusplus", "cherno")
	if err := os.Rename(filepath.Join(mpm, "dayzOffline.enoch"), filepath.Join(a.ServerDir, "gone")); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.cfgProfileApply(rec, httptest.NewRequest("POST", "/api/config-profiles/apply", strings.NewReader(`{"slug":"`+p.Slug+`"}`)))
	if rec.Code != 409 || !strings.Contains(rec.Body.String(), "cfgset.err.noMission") {
		t.Fatalf("missing mission: %d %s", rec.Code, rec.Body)
	}
	if m, _ := h.missionTemplate(); m != "dayzOffline.chernarusplus" {
		t.Fatalf("the refused profile switched the map to %q", m)
	}
}

// An archive made before v1.3.5 names its mission only in its serverDZ.cfg.
func oldArchive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for n, s := range files {
		f, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write([]byte(s))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func importBackup(t *testing.T, h *handlers, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	f, err := mw.CreateFormFile("zip", "backup.zip")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Write(data)
	mw.Close()
	r := httptest.NewRequest("POST", "/api/backup/import", &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.backupImport(rec, r)
	return rec
}

func TestOldBackupGoesToItsMission(t *testing.T) {
	h, a := twoMaps(t)
	mpm := filepath.Join(a.ServerDir, "mpmissions")
	cfg := "class Missions\n{\n\tclass DayZ\n\t{\n\t\ttemplate=\"dayzOffline.enoch\";\n\t};\n};\n"
	rec := importBackup(t, h, oldArchive(t, map[string]string{"serverDZ.cfg": cfg, "mission/db/types.xml": "<types><!-- old livonia --></types>",
		"mission/../../../evil.xml": "x", "manifest.json": `{"app":"DayZ Server Manager","version":"v1.2.0"}`}))
	if rec.Code != 200 {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	if s := read(t, mpm, "dayzOffline.enoch", "db", "types.xml"); !strings.Contains(s, "old livonia") {
		t.Fatalf("Livonia: %s", s)
	}
	if s := read(t, mpm, "dayzOffline.chernarusplus", "db", "types.xml"); !strings.Contains(s, "cherno") {
		t.Fatalf("Chernarus was overwritten: %s", s)
	}
	var out struct{ Skipped []string }
	if _ = json.Unmarshal(rec.Body.Bytes(), &out); len(out.Skipped) != 1 {
		t.Fatalf("skipped %v, want the path that leaves the mission", out.Skipped)
	}

	// The server ran another cfg file: its template is not the archive's.
	setTemplate(t, a, "dayzOffline.chernarusplus", "cherno")
	rec = importBackup(t, h, oldArchive(t, map[string]string{"serverDZ.cfg": cfg, "manager.json": `{"serverCfg":"pvp.cfg"}`, "mission/db/types.xml": "<types><!-- unknown --></types>"}))
	if rec.Code != 200 {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	if s := read(t, mpm, "dayzOffline.chernarusplus", "db", "types.xml"); !strings.Contains(s, "unknown") {
		t.Fatalf("without a hint the live mission is meant: %s", s)
	}

	gone := strings.ReplaceAll(cfg, "dayzOffline.enoch", "my.deerisle")
	if rec = importBackup(t, h, oldArchive(t, map[string]string{"serverDZ.cfg": gone, "mission/db/types.xml": "x"})); rec.Code != 409 {
		t.Fatalf("a backup of a missing mission: %d %s", rec.Code, rec.Body)
	}
}

// A backup of a server with its own cfg name puts that file back, and the
// round trip changes nothing.
func TestBackupRoundTripWithOwnCfgName(t *testing.T) {
	h, a := twoMaps(t)
	if err := a.MutateConfig(func(c *config.Manager) error { c.ServerCfg = "pvp.cfg"; c.Mods = []string{"@A"}; return nil }); err != nil {
		t.Fatal(err)
	}
	setTemplate(t, a, "dayzOffline.enoch", "pvp host")
	var b bytes.Buffer
	if err := h.writeBackupZip(&b); err != nil {
		t.Fatal(err)
	}
	setTemplate(t, a, "dayzOffline.chernarusplus", "other")
	if rec := importBackup(t, h, b.Bytes()); rec.Code != 200 {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	if s := read(t, a.ServerDir, "pvp.cfg"); !strings.Contains(s, "pvp host") {
		t.Fatalf("pvp.cfg: %s", s)
	}
	if s := read(t, a.ServerDir, "serverDZ.cfg"); !strings.Contains(s, "cherno") {
		t.Fatalf("serverDZ.cfg was written although the server does not use it: %s", s)
	}
}

// Switching profiles keeps the edits in the profile they were made in; the
// state before is kept too. Applying the active one puts its saved state back.
func TestSwitchKeepsEditsInTheActiveProfile(t *testing.T) {
	h, a := twoMaps(t)
	types := filepath.Join(a.ServerDir, "mpmissions", "dayzOffline.chernarusplus", "db", "types.xml")
	put(t, types, "<types>pve</types>")
	pve := saveProfile(t, h, `{"name":"PvE"}`)
	put(t, types, "<types>pvp</types>")
	pvp := saveProfile(t, h, `{"name":"PvP"}`)
	if st := h.profileState(); st.Active != pvp.Slug || st.Name != "PvP" {
		t.Fatalf("active = %+v", st)
	}
	if n, err := h.profileChanges(pvp.Slug); err != nil || n != 0 {
		t.Fatalf("just saved, yet %d changes (%v)", n, err)
	}
	put(t, types, "<types>pvp edited</types>")
	if n, _ := h.profileChanges(pvp.Slug); n != 1 {
		t.Fatalf("%d changes, want 1", n)
	}

	if _, _, err := h.switchProfile(pve.Slug, true); err != nil {
		t.Fatal(err)
	}
	if s := read(t, types); s != "<types>pve</types>" {
		t.Fatalf("live = %s", s)
	}
	if st := h.profileState(); st.Active != pve.Slug {
		t.Fatalf("active = %+v", st)
	}
	if _, _, err := h.switchProfile(pvp.Slug, true); err != nil {
		t.Fatal(err)
	}
	if s := read(t, types); s != "<types>pvp edited</types>" {
		t.Fatalf("the edits did not come back: %s", s)
	}
	// Undo the save, then apply the active profile again: its saved state.
	rec := httptest.NewRecorder()
	h.cfgProfileRevert(rec, httptest.NewRequest("POST", "/", strings.NewReader(`{"slug":"`+pvp.Slug+`"}`)))
	if rec.Code != 200 {
		t.Fatalf("revert: %d %s", rec.Code, rec.Body)
	}
	if _, _, err := h.switchProfile(pvp.Slug, true); err != nil {
		t.Fatal(err)
	}
	if s := read(t, types); s != "<types>pvp</types>" {
		t.Fatalf("after the undo: %s", s)
	}
	// Without keepEdits what was changed since is not saved anywhere.
	put(t, types, "<types>lost</types>")
	if _, _, err := h.switchProfile(pve.Slug, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.switchProfile(pvp.Slug, false); err != nil {
		t.Fatal(err)
	}
	if s := read(t, types); s != "<types>pvp</types>" {
		t.Fatalf("kept although told not to: %s", s)
	}
	// The schedule asks for the profile that is active: the edits stay.
	put(t, types, "<types>evening edit</types>")
	if err := h.scheduledProfile(pvp.Slug); err != nil {
		t.Fatal(err)
	}
	if s := read(t, types); s != "<types>evening edit</types>" {
		t.Fatalf("the schedule rolled the edits back: %s", s)
	}
}

// The panel's own server mod belongs to the profile (an arena is a place on
// one map); a profile made before v1.3.5 never touched it and still does not.
func TestProfileCarriesTheArena(t *testing.T) {
	h, a := twoMaps(t)
	arena := func(on bool, x float64) {
		if err := a.MutateConfig(func(c *config.Manager) error {
			c.Arena = &config.Arena{Enabled: on, Mode: config.ArenaFFA, CenterX: x, CenterZ: 1, Radius: 50}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	plain := saveProfile(t, h, `{"name":"plain"}`)
	arena(true, 100)
	pvp := saveProfile(t, h, `{"name":"pvp"}`)
	arena(false, 200)
	d, err := h.diffProfile(pvp.Slug, false)
	if err != nil || len(d.Game) != 1 || d.Game[0] != "arena" {
		t.Fatalf("diff: %+v %v", d, err)
	}
	if _, _, err := h.applyProfileBySlug(pvp.Slug); err != nil {
		t.Fatal(err)
	}
	if ar := a.Cfg().Arena; ar == nil || !ar.Enabled || ar.CenterX != 100 {
		t.Fatalf("arena = %+v", ar)
	}
	if _, _, err := h.applyProfileBySlug(plain.Slug); err != nil {
		t.Fatal(err)
	}
	if ar := a.Cfg().Arena; ar != nil {
		t.Fatalf("the arena stayed in a profile without one: %+v", ar)
	}
	c := config.Manager{Arena: &config.Arena{Enabled: true}}
	if err := mergeProfile(&c, []byte(`{"mods":["@X"],"arena":{"enabled":false}}`), 1); err != nil {
		t.Fatal(err)
	}
	if !c.Arena.Enabled || len(c.Mods) != 1 {
		t.Fatalf("an old profile changed the arena: %+v", c)
	}
}

// Mod vehicles of another profile do not stay behind: the folder is
// registered in the mission before every start.
func TestProfileLeavesNoForeignVehicles(t *testing.T) {
	h, a := twoMaps(t)
	dir := filepath.Join(a.ServerDir, "mpmissions", "dayzOffline.chernarusplus")
	plain := saveProfile(t, h, `{"name":"plain"}`)
	put(t, filepath.Join(dir, dzmFolder, "events.xml"), "<events></events>")
	cars := saveProfile(t, h, `{"name":"cars"}`)
	if _, _, err := h.applyProfileBySlug(plain.Slug); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, dzmFolder, "events.xml")); !os.IsNotExist(err) {
		t.Fatalf("the vehicles stayed: %v", err)
	}
	if _, _, err := h.applyProfileBySlug(cars.Slug); err != nil {
		t.Fatal(err)
	}
	read(t, dir, dzmFolder, "events.xml")
}

// What was chosen while the server ran goes in once, before the next start.
func TestStagedChange(t *testing.T) {
	h, a := twoMaps(t)
	types := filepath.Join(a.ServerDir, "mpmissions", "dayzOffline.chernarusplus", "db", "types.xml")
	put(t, types, "<types>one</types>")
	one := saveProfile(t, h, `{"name":"One"}`)
	put(t, types, "<types>two</types>")
	two := saveProfile(t, h, `{"name":"Two"}`)
	if err := h.setStaged(&stagedChange{Profile: one.Slug, ProfileName: "One", KeepEdits: true, Mission: "dayzOffline.enoch"}); err != nil {
		t.Fatal(err)
	}
	// A new run of the manager still knows it.
	h2 := &handlers{app: a}
	out := map[string]interface{}{}
	h2.profileStatus(out)
	if out["staged"] == nil || out["profile"] == nil {
		t.Fatalf("status = %v", out)
	}
	// (The schedule brings the other one: what was chosen by hand wins.)
	if got := h2.applyStaged(false, two.Slug); got != one.Slug {
		t.Fatalf("applied %q", got)
	}
	if s := read(t, types); s != "<types>one</types>" {
		t.Fatalf("live = %s", s)
	}
	if m, _ := h2.missionTemplate(); m != "dayzOffline.enoch" {
		t.Fatalf("mission = %q", m)
	}
	if got := h2.applyStaged(false, ""); got != "" {
		t.Fatalf("applied twice: %q", got)
	}
	// A profile that is gone meanwhile: dropped and told.
	_ = h2.setStaged(&stagedChange{Profile: "nope", ProfileName: "Nope"})
	h2.applyStaged(false, "")
	out = map[string]interface{}{}
	h2.profileStatus(out)
	if out["staged"] != nil || !strings.Contains(out["stagedError"].(string), "Nope") {
		t.Fatalf("status = %v", out)
	}
}
