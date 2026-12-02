// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dayzmanager/internal/app"
)

const arenaLogSample = "2026-12-01 20:00:00\tserver\tffa\n" +
	"2026-12-01 20:00:30\tround_start\t1\tffa\n" +
	"2026-12-01 20:01:00\tkill\t1\tA1\tAnna\tB1\tBoris\tAKM\t42\t1\n" +
	"2026-12-01 20:01:10\tkill\t1\tA1\tAnna\tC1\tCyril\tAKM\t15\t0\n" +
	"2026-12-01 20:01:20\tkill\t1\tB1\tBoris\tA1\tAnna\tM4A1\t60\t0\n" +
	"2026-12-01 20:01:30\tdeath\t1\tC1\tCyril\t\n" +
	"2026-12-01 20:10:30\tround_end\t1\tffa\tA1\tAnna\t2\t0\t0\t0\n" +
	"2026-12-01 20:10:45\tround_start\t2\tffa\n" +
	"2026-12-01 20:11:00\tkill\t2\tB1\tBoris\tA1\tAnna\tM4A1\t33\t0\n"

func TestParseArenaLog(t *testing.T) {
	lg := parseArenaLog(strings.NewReader(arenaLogSample), 10, 10)
	if len(lg.Rounds) != 1 {
		t.Fatalf("rounds: %+v", lg.Rounds)
	}
	r := lg.Rounds[0]
	if r.Round != 1 || r.Winner != "Anna" || r.Score != 2 || r.Kills != 3 || len(r.Top) != 2 || r.Top[0].Name != "Anna" || r.Top[0].Kills != 2 {
		t.Errorf("round 1: %+v", r)
	}
	// Newest first; the death has no killer.
	if len(lg.Recent) != 5 || lg.Recent[0].Killer != "Boris" || lg.Recent[0].Round != 2 || lg.Recent[1].Killer != "" || lg.Recent[1].Victim != "Cyril" {
		t.Errorf("recent: %+v", lg.Recent)
	}
	if !lg.Recent[4].Head || lg.Recent[4].Dist != 42 || lg.Recent[4].Weapon != "AKM" {
		t.Errorf("first kill: %+v", lg.Recent[4])
	}
	if got := parseArenaLog(strings.NewReader(arenaLogSample), 10, 2); len(got.Recent) != 2 {
		t.Errorf("not limited: %d", len(got.Recent))
	}
}

// The page saves the arena; the mod's settings file follows at once (the
// scripts read it at every round), and a bad arena is refused.
func TestArenaSave(t *testing.T) {
	h, a := profileApp(t)
	dir := a.ServerDir
	setMission(t, dir, "dayzOffline.chernarusplus")

	rec := httptest.NewRecorder()
	h.arenaGet(rec, httptest.NewRequest("GET", "/api/arena", nil))
	var got struct {
		Arena struct {
			Mode   string  `json:"mode"`
			Radius float64 `json:"radius"`
		} `json:"arena"`
	}
	if json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Arena.Mode != "ffa" || got.Arena.Radius != 150 {
		t.Fatalf("defaults: %s", rec.Body.String())
	}

	for _, bad := range []string{
		`{"enabled":true,"mode":"ffa","radius":100}`,
		`{"enabled":true,"mode":"bowling","centerX":7000,"centerZ":8000,"radius":100}`,
		`{"enabled":true,"mode":"gungame","centerX":7000,"centerZ":8000,"radius":100,"gunGame":["AKM"]}`,
	} {
		rec = httptest.NewRecorder()
		h.arenaSave(rec, httptest.NewRequest("POST", "/api/arena/save", strings.NewReader(bad)))
		if rec.Code == 200 {
			t.Errorf("accepted: %s", bad)
		}
	}
	rec = httptest.NewRecorder()
	h.arenaSave(rec, httptest.NewRequest("POST", "/api/arena/save", strings.NewReader(
		`{"enabled":true,"mode":"tdm","centerX":7000,"centerZ":8000,"radius":120,"roundMinutes":5,"waitSeconds":20,"instant":true,"protect":3,"boundary":true,
		  "spawns":[{"x":7010,"z":8010,"team":1},{"x":6990,"z":7990,"team":2}]}`)))
	if rec.Code != 200 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	if a := h.app.Cfg().Arena; a == nil || a.Mode != "tdm" || len(a.Spawns) != 2 || a.Spawns[1].Team != 2 {
		t.Fatalf("not saved: %+v", h.app.Cfg().Arena)
	}
	data, err := os.ReadFile(filepath.Join(dir, "profiles", app.ArenaDir, "arena.json"))
	if err != nil || !strings.Contains(string(data), `"mode": "tdm"`) || !strings.Contains(string(data), `"roundSec": 300`) {
		t.Fatalf("arena.json: %v %s", err, data)
	}
}

func TestSafeZonesSave(t *testing.T) {
	h, a := profileApp(t)
	dir := a.ServerDir
	setMission(t, dir, "dayzOffline.chernarusplus")
	rec := httptest.NewRecorder()
	h.safeZonesSave(rec, httptest.NewRequest("POST", "/api/safezones/save", strings.NewReader(
		`{"spawnProtect":15,"notify":true,"zones":[{"name":"Trader","x":7000,"z":8000,"radius":80}]}`)))
	if rec.Code != 200 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	data, err := os.ReadFile(filepath.Join(dir, "profiles", app.ArenaDir, "safezones.json"))
	if err != nil || !strings.Contains(string(data), `"name": "Trader"`) || !strings.Contains(string(data), `"spawnProtect": 15`) {
		t.Fatalf("safezones.json: %v %s", err, data)
	}
	rec = httptest.NewRecorder()
	h.safeZonesSave(rec, httptest.NewRequest("POST", "/api/safezones/save", strings.NewReader(`{"zones":[{"x":-9999,"z":1,"radius":10}]}`)))
	if rec.Code == 200 {
		t.Error("a zone off the map was accepted")
	}
}

// The settings an arena wants: listed with the file's values, applied only
// when ticked — values only, the files' comments stay.
func TestArenaPrep(t *testing.T) {
	h, dir := testHandlers(t)
	setMission(t, dir, "dayzOffline.chernarusplus")
	cfgPath := filepath.Join(dir, "serverDZ.cfg")
	put(t, cfgPath, "hostname = \"x\";\nrespawnTime = 5; // seconds\nclass Missions\n{\n\tclass DayZ\n\t{\n\t\ttemplate=\"dayzOffline.chernarusplus\";\n\t};\n};\n")
	gl := filepath.Join(dir, "mpmissions", "dayzOffline.chernarusplus", "db", "globals.xml")
	put(t, gl, "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\" ?>\n<variables>\n    <!-- timers -->\n    <var name=\"TimeLogin\" type=\"0\" value=\"15\"/>\n    <var name=\"TimeLogout\" type=\"0\" value=\"15\"/>\n    <var name=\"ZombieMaxCount\" type=\"0\" value=\"1000\"/>\n</variables>\n")

	rec := httptest.NewRecorder()
	h.arenaPrepGet(rec, httptest.NewRequest("GET", "/api/arena/prep", nil))
	var got struct {
		Items []arenaPrep `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	byID := map[string]arenaPrep{}
	for _, it := range got.Items {
		byID[it.ID] = it
	}
	if it := byID["respawnTime"]; it.Current != "5" || it.Want != "0" || it.Done {
		t.Errorf("respawnTime: %+v", it)
	}
	if it := byID["respawnDialog"]; it.File != "serverDZ.cfg" {
		t.Errorf("without cfggameplay.json the dialog is serverDZ.cfg's: %+v", it)
	}
	if it := byID["AnimalMaxCount"]; !it.Missing {
		t.Errorf("a variable the file lacks: %+v", it)
	}

	rec = httptest.NewRecorder()
	h.arenaPrepApply(rec, httptest.NewRequest("POST", "/api/arena/prep/apply", strings.NewReader(`{"ids":["respawnTime","TimeLogin","ZombieMaxCount"]}`)))
	if rec.Code != 200 {
		t.Fatalf("apply: %d %s", rec.Code, rec.Body.String())
	}
	cfg, _ := os.ReadFile(cfgPath)
	if !strings.Contains(string(cfg), "respawnTime = 0;") || !strings.Contains(string(cfg), "// seconds") {
		t.Errorf("serverDZ.cfg:\n%s", cfg)
	}
	g, _ := os.ReadFile(gl)
	if !strings.Contains(string(g), `name="TimeLogin" type="0" value="0"`) || !strings.Contains(string(g), `name="TimeLogout" type="0" value="15"`) ||
		!strings.Contains(string(g), `name="ZombieMaxCount" type="0" value="0"`) || !strings.Contains(string(g), "<!-- timers -->") {
		t.Errorf("globals.xml:\n%s", g)
	}
}
