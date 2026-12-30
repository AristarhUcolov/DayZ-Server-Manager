// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"dayzmanager/internal/app"
	"dayzmanager/internal/config"
	"dayzmanager/internal/util"
)

// TestMain also plays the programs the panel runs, when the test copies itself
// under their names: the DayZ server (a process that stays up until it is
// killed) and SteamCMD (workshop_running_test.go).
func TestMain(m *testing.M) {
	self, _ := os.Executable()
	switch base := strings.ToLower(filepath.Base(self)); {
	case strings.HasPrefix(base, "dayzserver"):
		time.Sleep(3 * time.Minute)
		os.Exit(0)
	case strings.HasPrefix(base, "steamcmd"):
		os.Exit(fakeSteamCMD(filepath.Dir(self), os.Args[1:]))
	}
	os.Exit(m.Run())
}

// copySelf puts a copy of the test program at path.
func copySelf(t *testing.T, path string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Skip(err)
	}
	in, err := os.Open(self)
	if err != nil {
		t.Skip(err)
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

// runServer starts a stand-in as this app's DayZ server, with the hooks the
// panel wires up.
func runServer(t *testing.T, h *handlers, a *app.App) {
	t.Helper()
	exe := filepath.Join(a.ServerDir, "DayZServer_x64.exe")
	if runtime.GOOS != "windows" {
		exe = filepath.Join(a.ServerDir, "DayZServer")
	}
	copySelf(t, exe)
	h.wireServer()
	a.Supervise()
	t.Cleanup(func() { killServer(t, a) })
	startServer(t, a)
}

func startServer(t *testing.T, a *app.App) {
	t.Helper()
	a.WriteMu.Lock()
	err := a.Server.Start()
	a.WriteMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if !a.ServerIsRunning() {
		t.Fatal("the stand-in server did not stay up")
	}
}

// killServer ends the stand-in and waits until its files are free.
func killServer(t *testing.T, a *app.App) {
	t.Helper()
	pid := a.Server.PID()
	if pid <= 0 {
		return
	}
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Kill()
	}
	for i := 0; i < 100 && (a.ServerIsRunning() || util.ProcessAlive(pid)); i++ {
		time.Sleep(50 * time.Millisecond)
	}
	if a.ServerIsRunning() {
		t.Fatal("the stand-in server is still there")
	}
	// The panel still writes down why the server ended; the folder must be
	// quiet before the test removes it.
	state := filepath.Join(a.ServerDir, ".dayz-manager")
	for quiet, i := 0, 0; quiet < 6 && i < 100; i++ {
		before := dirStamp(state)
		time.Sleep(50 * time.Millisecond)
		if quiet++; dirStamp(state) != before {
			quiet = 0
		}
	}
}

// dirStamp changes when a file below dir appears, goes or is written.
func dirStamp(dir string) string {
	var b strings.Builder
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil {
			if fi, err := d.Info(); err == nil {
				b.WriteString(p + fi.ModTime().String())
			}
		}
		return nil
	})
	return b.String()
}

func post(fn http.HandlerFunc, body string) (int, map[string]interface{}) {
	rec := httptest.NewRecorder()
	fn(rec, httptest.NewRequest("POST", "/x", strings.NewReader(body)))
	out := map[string]interface{}{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out) == 0 {
		out["body"] = rec.Body.String()
	}
	return rec.Code, out
}

func fresh(h *handlers) *pendingRestart {
	h.run.mu.Lock()
	h.run.at = time.Time{}
	h.run.mu.Unlock()
	return h.pendingRestart()
}

// Every open page asks for the status. While one request compares the files the
// others get the answer that is there, but never one from before a save.
func TestPendingIsWorkedOutOnce(t *testing.T) {
	h, a := twoMaps(t)
	runServer(t, h, a)
	was := fresh(h)
	set := func(busy bool, at time.Time) {
		h.run.mu.Lock()
		h.run.busy, h.run.at = busy, at
		h.run.mu.Unlock()
	}
	set(true, time.Now().Add(-time.Minute))
	if p := h.pendingRestart(); p != was {
		t.Error("worked out a second time while another request is at it")
	}
	set(false, time.Now().Add(-time.Minute))
	if p := h.pendingRestart(); p == was {
		t.Error("an old answer")
	}
	was = h.pendingRestart()
	set(true, time.Now())
	h.pendingChanged()
	if p := h.pendingRestart(); p == was {
		t.Error("an answer from before a save")
	}
	// The save comes while the files are being compared: that answer counts
	// for this request only.
	set(false, time.Time{})
	h.run.mu.Lock()
	gen := h.run.gen
	h.run.mu.Unlock()
	h.pendingChanged()
	h.run.mu.Lock()
	defer h.run.mu.Unlock()
	if h.run.gen == gen {
		t.Error("a save is not counted")
	}
}

// Files may be edited while the server runs; the panel knows which ones the
// running server has not read yet — by content, not by time.
func TestEditingWhileTheServerRuns(t *testing.T) {
	h, a := twoMaps(t)
	mission := filepath.Join(a.ServerDir, "mpmissions", "dayzOffline.chernarusplus")
	if p := h.pendingRestart(); p != nil {
		t.Fatalf("pending with the server down: %+v", p)
	}
	runServer(t, h, a)
	if p := fresh(h); p.count() != 0 {
		t.Fatalf("right after the start: %+v", p)
	}
	if n, ok := h.serverState()["pending"]; ok {
		t.Fatalf("status says %v pending", n)
	}

	write := func(rel, content string) (int, map[string]interface{}) {
		b, _ := json.Marshal(map[string]string{"path": rel, "content": content})
		return post(h.filesWrite, string(b))
	}
	types := "mpmissions/dayzOffline.chernarusplus/db/types.xml"
	was := read(t, a.ServerDir, types)
	if code, out := write(types, "<types><!-- new --></types>"); code != 200 {
		t.Fatalf("edit while running: %d %v", code, out)
	}
	if p := h.pendingRestart(); !reflect.DeepEqual(p.Files, []string{"mission/db/types.xml"}) {
		t.Fatalf("files = %v", p.Files)
	}
	if n := h.serverState()["pending"]; n != 1 {
		t.Fatalf("status pending = %v", n)
	}
	// Changed back: nothing waits any more, whatever the file's time says.
	time.Sleep(20 * time.Millisecond)
	write(types, was)
	if p := h.pendingRestart(); p.count() != 0 {
		t.Fatalf("after changing it back: %+v", p)
	}
	// Same size, other content.
	write(types, strings.Replace(was, "cherno", "CHERNO", 1))
	if p := h.pendingRestart(); len(p.Files) != 1 {
		t.Fatalf("same size, other content: %+v", p)
	}
	write(types, was)
	// A new file the mission registers, and one that is gone.
	put(t, filepath.Join(mission, "moded_types", "extra.xml"), "<types/>")
	if err := os.Remove(filepath.Join(mission, "env", "bear_territories.xml")); err != nil {
		t.Fatal(err)
	}
	if p := fresh(h); !reflect.DeepEqual(p.Files, []string{"mission/env/bear_territories.xml", "mission/moded_types/extra.xml"}) {
		t.Fatalf("new and gone: %v", p.Files)
	}
	// The world the server has open is not to be written.
	if code, _ := write("mpmissions/dayzOffline.chernarusplus/storage_1/data/types.xml", "x"); code != http.StatusConflict {
		t.Fatalf("the open world was written: %d", code)
	}
	// Launch settings and the panel's server mod.
	if err := a.MutateConfig(func(c *config.Manager) error {
		food := 900.0
		c.CPUCount, c.ServerPort, c.RConPassword = 7, 2402, "s3cretPw"
		c.SpawnStats = &config.SpawnStats{Food: &food}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if p := fresh(h); len(p.Launch) != 2 || p.Launch[0].Key != "cpuCount" || p.Launch[1].Key != "serverPort" || !reflect.DeepEqual(p.Game, []string{"spawnStats"}) {
		t.Fatalf("launch = %+v, game = %v", p.Launch, p.Game)
	}

	// The manager was restarted meanwhile: the same process, the same answer.
	h2 := &handlers{app: a}
	if ri := h2.runningWith(); ri == nil || ri.Mission != "dayzOffline.chernarusplus" {
		t.Fatalf("after a manager restart: %+v", ri)
	}
	if p := h2.pendingRestart(); p.count() != 5 {
		t.Fatalf("after a manager restart: %+v", p)
	}

	// The old rule, when the admin wants it.
	if err := a.MutateConfig(func(c *config.Manager) error { c.LockWhileRunning = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if code, _ := write(types, "<types/>"); code != http.StatusConflict {
		t.Fatalf("locked, yet written: %d", code)
	}
	if h.serverState()["locked"] != true {
		t.Fatal("the status does not say it is locked")
	}

	killServer(t, a)
	if p := fresh(h); p != nil {
		t.Fatalf("pending with the server down: %+v", p)
	}
	if code, out := write(types, "<types/>"); code != 200 {
		t.Fatalf("stopped, yet refused: %d %v", code, out)
	}
	startServer(t, a)
	if p := fresh(h); p.count() != 0 {
		t.Fatalf("after the next start: %+v", p)
	}
	if s := read(t, h.runInfoPath()); strings.Contains(s, "s3cretPw") {
		t.Fatal("server-run.json holds the RCon password")
	}
}

// The running server keeps its map: another one chosen meanwhile is switched
// to at the restart, and its own files cannot be taken away.
func TestMissionChosenWhileTheServerRuns(t *testing.T) {
	h, a := twoMaps(t)
	runServer(t, h, a)
	active := func() string { m, _ := h.missionTemplate(); return m }

	if code, out := post(h.missionsActivate, `{"name":"dayzOffline.enoch"}`); code != 200 || out["status"] != "staged" {
		t.Fatalf("activate: %d %v", code, out)
	}
	if active() != "dayzOffline.chernarusplus" {
		t.Fatalf("the mission changed under the running server: %s", active())
	}
	// Back to the one it runs: nothing waits.
	if _, out := post(h.serverCfgMission, `{"template":"dayzOffline.chernarusplus"}`); out["staged"] != false {
		t.Fatalf("back: %v", out)
	}
	if ch := h.stagedChange(); ch != nil {
		t.Fatalf("still staged: %+v", ch)
	}
	if _, out := post(h.serverCfgMission, `{"template":"dayzOffline.enoch"}`); out["staged"] != true {
		t.Fatalf("server page: %v", out)
	}
	if code, out := post(h.missionsDelete, `{"name":"dayzOffline.chernarusplus"}`); code != http.StatusConflict {
		t.Fatalf("deleted the running mission: %d %v", code, out)
	}
	// A copy of the running mission starts with a fresh world.
	if code, out := post(h.missionsDuplicate, `{"source":"dayzOffline.chernarusplus","target":"copy.chernarusplus"}`); code != 200 || out["freshWorld"] != true {
		t.Fatalf("duplicate: %d %v", code, out)
	}
	if dirExists(filepath.Join(a.ServerDir, "mpmissions", "copy.chernarusplus", "storage_1")) {
		t.Fatal("the world of the running server was copied")
	}
	killServer(t, a)
	startServer(t, a)
	if active() != "dayzOffline.enoch" {
		t.Fatalf("after the restart: %s", active())
	}
	if ri := h.runningWith(); ri == nil || ri.Mission != "dayzOffline.enoch" {
		t.Fatalf("running with %+v", ri)
	}
	// Now the other one is free, and this one is not.
	if code, _ := post(h.missionsDelete, `{"name":"copy.chernarusplus"}`); code != 200 {
		t.Fatal("a mission nobody uses was not deleted")
	}
	// Deleting a mission that was chosen for the restart drops the choice.
	post(h.missionsActivate, `{"name":"dayzOffline.chernarusplus"}`)
	if code, out := post(h.missionsDelete, `{"name":"dayzOffline.chernarusplus"}`); code != 200 {
		t.Fatalf("delete: %d %v", code, out)
	}
	if ch := h.stagedChange(); ch != nil {
		t.Fatalf("a deleted mission still waits: %+v", ch)
	}
}

// A mod the running server has loaded is replaced at its restart; the others
// at once.
func TestModsWhileTheServerRuns(t *testing.T) {
	h, a := twoMaps(t)
	src := t.TempDir()
	mod := func(root, name, body string, at time.Time) {
		p := filepath.Join(root, name, "addons", "a.pbo")
		put(t, p, body)
		put(t, filepath.Join(root, name, "keys", name[1:]+".bikey"), "key")
		_ = os.Chtimes(p, at, at)
		_ = os.Chtimes(filepath.Join(root, name, "keys", name[1:]+".bikey"), at, at)
	}
	old, now := time.Now().Add(-48*time.Hour), time.Now().Add(-time.Hour)
	for _, m := range []string{"@CF", "@Tools", "@Idle"} {
		mod(a.ServerDir, m, "old", old)
		mod(src, m, "new", now)
	}
	mod(src, "@Fresh", "new", now)
	if err := a.MutateConfig(func(c *config.Manager) error {
		c.ModSource, c.ModsFolderPath = config.ModSourceFolder, src
		c.Mods, c.ServerMods = []string{"@CF"}, []string{"@Tools"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	runServer(t, h, a)
	body := func(m string) string { return read(t, a.ServerDir, m, "addons", "a.pbo") }

	if code, out := post(h.modsInstall, `{"mod":"@Fresh"}`); code != 200 || out["status"] != "installed" || body("@Fresh") != "new" {
		t.Fatalf("a new mod: %d %v", code, out)
	}
	if code, out := post(h.modsUpdate, `{"mod":"@CF"}`); code != 200 || out["status"] != "staged" || body("@CF") != "old" {
		t.Fatalf("a loaded mod: %d %v (%s)", code, out, body("@CF"))
	}
	if code, out := post(h.modsUninstall, `{"mod":"@CF"}`); code != http.StatusConflict || out["error"] != "mods.err.loaded" {
		t.Fatalf("uninstalling a loaded mod: %d %v", code, out)
	}
	// Switched off, it stays loaded until the restart.
	if code, _ := post(h.modsEnable, `{"mod":"@CF","enabled":false}`); code != 200 {
		t.Fatal("switching a mod off was refused")
	}
	if code, _ := post(h.modsUninstall, `{"mod":"@CF"}`); code != http.StatusConflict {
		t.Fatal("a mod the server has open was uninstalled")
	}
	if p := fresh(h); len(p.Launch) != 1 || p.Launch[0].Key != "mods" {
		t.Fatalf("launch = %+v", p.Launch)
	}
	code, out := post(h.modsUpdateAll, `{}`)
	if code != 200 || out["count"] != float64(1) || !reflect.DeepEqual(out["later"], []interface{}{"@CF", "@Tools"}) || body("@Idle") != "new" {
		t.Fatalf("update all: %d %v", code, out)
	}
	if ch := h.stagedChange(); ch == nil || !reflect.DeepEqual(ch.Mods, []string{"@CF", "@Tools"}) {
		t.Fatalf("staged = %+v", ch)
	}
	mod(src, "@Extra", "new", now)
	if _, out := post(h.modsSyncAll, `{}`); !reflect.DeepEqual(out["later"], []interface{}{"@CF", "@Tools"}) || body("@Extra") != "new" {
		t.Fatalf("sync all: %v", out)
	}
	killServer(t, a)
	startServer(t, a)
	if body("@CF") != "new" || body("@Tools") != "new" {
		t.Fatalf("after the restart: %s %s", body("@CF"), body("@Tools"))
	}
	if ch := h.stagedChange(); ch != nil {
		t.Fatalf("still staged: %+v", ch)
	}
	// @CF was switched off before this start: free to go now.
	if code, out := post(h.modsUninstall, `{"mod":"@CF"}`); code != 200 {
		t.Fatalf("uninstall: %d %v", code, out)
	}
}

// Choosing another profile while the server runs: the files change at the
// restart, and what was edited meanwhile stays in the profile it belongs to.
func TestProfileChosenWhileTheServerRuns(t *testing.T) {
	h, a := twoMaps(t)
	types := filepath.Join(a.ServerDir, "mpmissions", "dayzOffline.chernarusplus", "db", "types.xml")
	put(t, types, "<types>one</types>")
	one := saveProfile(t, h, `{"name":"One"}`)
	put(t, types, "<types>two</types>")
	two := saveProfile(t, h, `{"name":"Two"}`)
	runServer(t, h, a)

	if code, out := post(h.cfgProfileApply, `{"slug":"`+one.Slug+`","keepEdits":true}`); code != http.StatusConflict {
		t.Fatalf("applied under the running server: %d %v", code, out)
	}
	if code, out := post(h.cfgProfileApply, `{"slug":"`+one.Slug+`","when":"restart","keepEdits":true}`); code != 200 || out["status"] != "staged" {
		t.Fatalf("staged: %d %v", code, out)
	}
	put(t, types, "<types>two, edited</types>")
	killServer(t, a)
	startServer(t, a)
	if s := read(t, types); s != "<types>one</types>" {
		t.Fatalf("live = %s", s)
	}
	if st := h.profileState(); st.Active != one.Slug {
		t.Fatalf("active = %+v", st)
	}
	killServer(t, a)
	if _, _, err := h.switchProfile(two.Slug, true); err != nil {
		t.Fatal(err)
	}
	if s := read(t, types); s != "<types>two, edited</types>" {
		t.Fatalf("the edit was lost: %s", s)
	}
}

// A switch "with warnings" that is cancelled takes its countdown along; one of
// several things a restart was started for does not.
func TestCancelledSwitchCallsTheRestartOff(t *testing.T) {
	h, a := twoMaps(t)
	p := saveProfile(t, h, `{"name":"Weekend"}`)
	runServer(t, h, a)
	if code, out := post(h.config, `{"restartWarnMinutes":[10]}`); code != 200 {
		t.Fatalf("config: %d %v", code, out)
	}
	counting := func(want bool) bool {
		for i := 0; i < 100; i++ {
			n := a.Server.NextRestart()
			if (n != nil && n.Active) == want {
				return true
			}
			time.Sleep(50 * time.Millisecond)
		}
		return false
	}
	choose := func() {
		t.Helper()
		if code, out := post(h.cfgProfileApply, `{"slug":"`+p.Slug+`","when":"countdown"}`); code != 200 || out["status"] != "staged" {
			t.Fatalf("switch: %d %v", code, out)
		}
		if !counting(true) {
			t.Fatal("no countdown")
		}
	}
	choose()
	// Another part of what waits is dropped: the restart goes on.
	if err := h.stageMods("@X"); err != nil {
		t.Fatal(err)
	}
	post(h.stagedCancel, `{"what":"mods"}`)
	time.Sleep(1200 * time.Millisecond)
	if !counting(true) {
		t.Fatal("the restart was called off with the mods")
	}
	post(h.stagedCancel, `{"what":"profile"}`)
	if !counting(false) {
		t.Fatal("the restart goes on without its profile")
	}
	if !a.ServerIsRunning() || h.stagedChange() != nil {
		t.Fatalf("running %v, waiting %+v", a.ServerIsRunning(), h.stagedChange())
	}
}
