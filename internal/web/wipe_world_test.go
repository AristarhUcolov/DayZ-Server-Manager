// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"dayzmanager/internal/config"
)

// A world-only wipe takes storage_1/data — bases, vehicles, the economy's
// state — and leaves players.db, the characters. Undoing it puts the data
// back; the world the server has made since is set aside, not buried.
func TestWipeWorldOnly(t *testing.T) {
	h, dir := testHandlers(t)
	put(t, filepath.Join(dir, "serverDZ.cfg"), "hostname = \"x\";\nclass Missions\n{\n\tclass DayZ\n\t{\n\t\ttemplate=\"dayzOffline.chernarusplus\";\n\t};\n};\n")
	st := filepath.Join(dir, "mpmissions", "dayzOffline.chernarusplus", "storage_1")
	put(t, filepath.Join(st, "players.db"), "characters")
	put(t, filepath.Join(st, "data", "vehicles.bin"), "cars")

	rec := httptest.NewRecorder()
	h.wipeApply(rec, httptest.NewRequest("POST", "/api/wipe", strings.NewReader(`{"mode":"world"}`)))
	if rec.Code != 200 {
		t.Fatalf("wipe: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(st, "players.db")); err != nil {
		t.Fatal("the characters were wiped too")
	}
	if _, err := os.Stat(filepath.Join(st, "data")); !os.IsNotExist(err) {
		t.Fatal("the world is still there")
	}

	lists := func() []wipeSet {
		t.Helper()
		rec := httptest.NewRecorder()
		h.wipeList(rec, httptest.NewRequest("GET", "/api/wipe/list", nil))
		var out struct {
			Wipes []wipeSet `json:"wipes"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Wipes) != 1 {
			t.Fatalf("list: %s", rec.Body.String())
		}
		return out.Wipes
	}
	set := lists()[0]
	if !set.World || len(set.Folders) != 1 || set.Folders[0] != "storage_1/data" || len(set.Replaces) != 0 || set.Mission != "dayzOffline.chernarusplus" {
		t.Fatalf("set = %+v", set)
	}

	// The server ran since and made a new world: it is set aside.
	put(t, filepath.Join(st, "data", "vehicles.bin"), "new cars")
	if s := lists()[0]; len(s.Replaces) != 1 {
		t.Fatalf("does not say what it replaces: %+v", s)
	}
	restore := func() int {
		rec := httptest.NewRecorder()
		h.wipeRestore(rec, httptest.NewRequest("POST", "/api/wipe/restore", strings.NewReader(`{"id":"`+set.ID+`"}`)))
		return rec.Code
	}
	if code := restore(); code != 200 {
		t.Fatalf("restore: %d", code)
	}
	if data, _ := os.ReadFile(filepath.Join(st, "data", "vehicles.bin")); string(data) != "cars" {
		t.Fatalf("the old world is not back: %q", data)
	}
	if data, _ := os.ReadFile(filepath.Join(st, "players.db")); string(data) != "characters" {
		t.Fatal("the characters changed")
	}
	if _, err := os.Stat(filepath.Join(h.wipesDir(), set.ID)); !os.IsNotExist(err) {
		t.Fatal("the emptied backup stays in the list")
	}
	if s := lists()[0]; !s.Aside || !s.World || s.ID == set.ID {
		t.Fatalf("the newer world was not kept: %+v", s)
	}
	if !h.lastWipeAt().IsZero() {
		t.Fatal("a world set aside counts as a wipe")
	}
}

// A wiped world goes back to the map it is of, whichever is active now.
func TestWipedWorldGoesBackToItsMap(t *testing.T) {
	h, a := twoMaps(t)
	cherno := filepath.Join(a.ServerDir, "mpmissions", "dayzOffline.chernarusplus")
	enoch := filepath.Join(a.ServerDir, "mpmissions", "dayzOffline.enoch")
	put(t, filepath.Join(cherno, "storage_1", "players.db"), "cherno")
	put(t, filepath.Join(enoch, "storage_1", "players.db"), "enoch")
	if code, out := post(h.wipeApply, `{}`); code != 200 || out["wiped"] != 1.0 {
		t.Fatalf("wipe: %d %v", code, out)
	}
	if err := h.activateMission("dayzOffline.enoch"); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(h.wipesDir())
	if len(entries) != 1 {
		t.Fatalf("%d backups", len(entries))
	}
	if code, out := post(h.wipeRestore, `{"id":"`+entries[0].Name()+`"}`); code != 200 {
		t.Fatalf("restore: %d %v", code, out)
	}
	if read(t, cherno, "storage_1/players.db") != "cherno" || read(t, enoch, "storage_1/players.db") != "enoch" {
		t.Fatal("the world went to the wrong map")
	}
	// Older wiped worlds make room when the admin says how many stay.
	if err := a.MutateConfig(func(c *config.Manager) error { c.WipeKeep = 2; return nil }); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(h.wipesDir(), "keep-me", "note.txt"), "not a wipe")
	for i := 0; i < 4; i++ {
		put(t, filepath.Join(enoch, "storage_1", "players.db"), "enoch "+strconv.Itoa(i))
		if code, out := post(h.wipeApply, `{"mode":"all"}`); code != 200 {
			t.Fatalf("wipe %d: %d %v", i, code, out)
		}
	}
	if entries, _ = os.ReadDir(h.wipesDir()); len(entries) != 3 {
		t.Fatalf("%d entries stay, want two wipes and the other folder", len(entries))
	}
	for i, e := range entries[:2] { // the newest two, in order
		if got := read(t, h.wipesDir(), e.Name()+"/storage_1/players.db"); got != "enoch "+strconv.Itoa(i+2) {
			t.Fatalf("%s holds %q", e.Name(), got)
		}
	}
}

// Chosen while the server runs, a wipe waits for the restart — not for one a
// crash causes — and takes the world of the map that starts then.
func TestWipeWhileTheServerRuns(t *testing.T) {
	h, a := twoMaps(t)
	cherno := filepath.Join(a.ServerDir, "mpmissions", "dayzOffline.chernarusplus")
	enoch := filepath.Join(a.ServerDir, "mpmissions", "dayzOffline.enoch")
	put(t, filepath.Join(cherno, "storage_1", "players.db"), "cherno")
	put(t, filepath.Join(enoch, "storage_1", "players.db"), "enoch")
	runServer(t, h, a)

	if code, _ := post(h.wipeApply, `{"mode":"all"}`); code != 409 {
		t.Fatalf("wiped under the running server: %d", code)
	}
	if code, out := post(h.wipeApply, `{"mode":"all","when":"restart"}`); code != 200 || out["status"] != "staged" {
		t.Fatalf("stage: %d %v", code, out)
	}
	post(h.missionsActivate, `{"name":"dayzOffline.enoch"}`)
	if st, _ := h.serverState()["staged"].(map[string]interface{}); st["wipe"] != "all" || st["mission"] != "dayzOffline.enoch" {
		t.Fatalf("status: %v", st)
	}
	// A crash: the map switches, the wipe waits.
	killServer(t, a)
	h.applyStaged(true, "")
	if ch := h.stagedChange(); ch == nil || ch.Wipe != "all" || ch.Mission != "" {
		t.Fatalf("after a crash: %+v", ch)
	}
	if !dirExists(filepath.Join(enoch, "storage_1")) {
		t.Fatal("wiped after a crash")
	}
	startServer(t, a)
	if ch := h.stagedChange(); ch != nil {
		t.Fatalf("still waiting: %+v", ch)
	}
	if dirExists(filepath.Join(enoch, "storage_1")) || !dirExists(filepath.Join(cherno, "storage_1")) {
		t.Fatal("not the world of the map that started")
	}
	// Called off.
	post(h.wipeApply, `{"mode":"world","when":"restart"}`)
	if code, _ := post(h.stagedCancel, `{"what":"wipe"}`); code != 200 || h.stagedWipe() != "" {
		t.Fatal("not called off")
	}
}

// A profile of the schedule can bring another map; a wipe at the same time is
// for the world that starts then.
func TestScheduledProfileBeforeTheWipe(t *testing.T) {
	h, a := twoMaps(t)
	cherno := filepath.Join(a.ServerDir, "mpmissions", "dayzOffline.chernarusplus")
	enoch := filepath.Join(a.ServerDir, "mpmissions", "dayzOffline.enoch")
	home := saveProfile(t, h, `{"name":"Home"}`)
	if err := h.activateMission("dayzOffline.enoch"); err != nil {
		t.Fatal(err)
	}
	away := saveProfile(t, h, `{"name":"Away"}`)
	if got := h.applyStaged(false, home.Slug); got != home.Slug {
		t.Fatalf("applied %q", got)
	}
	put(t, filepath.Join(cherno, "storage_1", "players.db"), "cherno")
	put(t, filepath.Join(enoch, "storage_1", "players.db"), "enoch")
	if err := h.stageWipe("all"); err != nil {
		t.Fatal(err)
	}
	if got := h.applyStaged(false, away.Slug); got != away.Slug {
		t.Fatalf("applied %q", got)
	}
	if m, _ := h.missionTemplate(); m != "dayzOffline.enoch" {
		t.Fatalf("mission = %q", m)
	}
	if dirExists(filepath.Join(enoch, "storage_1")) || !dirExists(filepath.Join(cherno, "storage_1")) {
		t.Fatal("not the world of the map that starts")
	}
	// One that is gone is told, and the wipe is made all the same.
	put(t, filepath.Join(enoch, "storage_1", "players.db"), "enoch")
	if err := h.stageWipe("all"); err != nil {
		t.Fatal(err)
	}
	h.applyStaged(false, "nope")
	out := map[string]interface{}{}
	h.profileStatus(out)
	if s, _ := out["stagedError"].(string); !strings.Contains(s, "nope") || dirExists(filepath.Join(enoch, "storage_1")) {
		t.Fatalf("status = %v", out)
	}
}

func TestWipeScheduleIsChecked(t *testing.T) {
	h, _ := twoMaps(t)
	for body, ok := range map[string]bool{
		`{"scheduledWipes":[{"enabled":true,"mode":"all","repeat":"month","weekday":4,"week":1,"time":"18:00"}]}`: true,
		`{"scheduledWipes":[{"enabled":true,"mode":"world","repeat":"once","date":"2027-01-05","time":"18:00"}]}`: true,
		`{"scheduledWipes":[{"enabled":true,"mode":"","repeat":"week","weekday":4,"time":"18:00"}]}`:              false,
		`{"scheduledWipes":[{"enabled":true,"mode":"all","repeat":"week","weekday":7,"time":"18:00"}]}`:           false,
		`{"scheduledWipes":[{"enabled":true,"mode":"all","repeat":"month","weekday":4,"time":"18:00"}]}`:          false,
		`{"scheduledWipes":[{"enabled":true,"mode":"all","repeat":"once","date":"5 Jan","time":"18:00"}]}`:        false,
		`{"scheduledWipes":[{"enabled":true,"mode":"all","repeat":"week","weekday":4,"time":"six"}]}`:             false,
	} {
		if code, out := post(h.config, body); (code == 200) != ok {
			t.Errorf("%s: %d %v", body, code, out)
		}
	}
	if list := h.app.Cfg().ScheduledWipes; len(list) != 1 {
		t.Fatalf("saved %+v", list)
	}
}
