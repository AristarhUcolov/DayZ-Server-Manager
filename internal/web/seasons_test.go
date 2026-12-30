// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dayzmanager/internal/config"
)

const seasonMissionName = "dayzOffline.chernarusplus"

// seasonServer has a small mission with a Christmas tree and a gift, both
// switched off, as the game ships them.
func seasonServer(t *testing.T) (*handlers, string, map[string]string) {
	t.Helper()
	h, a := profileApp(t)
	return h, a.ServerDir, seasonFiles(t, a.ServerDir)
}

func seasonFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	put(t, filepath.Join(dir, "serverDZ.cfg"), "hostname = \"x\";\nclass Missions\n{\n\tclass DayZ\n\t{\n\t\ttemplate=\""+seasonMissionName+"\";\n\t};\n};\n")
	files := map[string]string{
		"db/events.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<events>
    <event name="StaticChristmasTree">
        <nominal>0</nominal>
        <min>0</min>
        <max>0</max>
        <lifetime>3600</lifetime>
        <restock>0</restock>
        <saferadius>0</saferadius>
        <distanceradius>0</distanceradius>
        <cleanupradius>0</cleanupradius>
        <flags deletable="0" init_random="0" remove_damaged="0"/>
        <position>fixed</position>
        <limit>child</limit>
        <active>0</active>
        <children>
            <child lootmax="15" lootmin="10" max="3" min="1" type="ChristmasTree_Green"/>
        </children>
    </event>
</events>
`,
		"cfgeventspawns.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<eventposdef>
    <event name="StaticChristmasTree">
        <pos x="1000" z="1000" a="0"/>
        <pos x="2000" z="2000" a="0"/>
    </event>
</eventposdef>
`,
		"db/types.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<types>
    <type name="GiftBox_Large_1">
        <nominal>0</nominal>
        <lifetime>7200</lifetime>
        <restock>0</restock>
        <min>0</min>
        <flags count_in_cargo="0" count_in_hoarder="0" count_in_map="1" count_in_player="0" crafted="0" deloot="0"/>
        <category name="containers"/>
        <usage name="SeasonalEvent"/>
    </type>
</types>
`,
		"mapgroupproto.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>
<prototype>
		<group name="ChristmasTree_Green" lootmax="10">
				<usage name="SeasonalEvent" />
				<container name="lootFloor" lootmax="10"/>
		</group>
		<group name="Land_City_Store" lootmax="4">
				<usage name="Town" />
		</group>
</prototype>
`,
		"cfglimitsdefinition.xml": `<?xml version="1.0"?><lists><usageflags><usage name="Town"/><usage name="Village"/><usage name="SeasonalEvent"/></usageflags></lists>`,
	}
	for name, body := range files {
		put(t, filepath.Join(dir, "mpmissions", seasonMissionName, filepath.FromSlash(name)), body)
	}
	return files
}

func sameFiles(t *testing.T, dir string, want map[string]string) (changed []string) {
	t.Helper()
	for name, body := range want {
		data, err := os.ReadFile(filepath.Join(dir, "mpmissions", seasonMissionName, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != body {
			changed = append(changed, name)
		}
	}
	return changed
}

type seasonsReply struct {
	Seasons []seasonOut `json:"seasons"`
	Changes int         `json:"changes"`
	Changed *int        `json:"changed"`
}

func postSeason(t *testing.T, h *handlers, body string) (int, *seasonOut) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.seasons(rec, httptest.NewRequest("POST", "/api/seasons", strings.NewReader(body)))
	if rec.Code != 200 {
		return rec.Code, nil
	}
	return 200, seasonOf(t, rec.Body.Bytes())
}

func seasonOf(t *testing.T, body []byte) *seasonOut {
	t.Helper()
	var out seasonsReply
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	for i := range out.Seasons {
		if out.Seasons[i].ID == "newyear" {
			return &out.Seasons[i]
		}
	}
	t.Fatalf("no New Year in %s", body)
	return nil
}

func TestSeasonOnAndOff(t *testing.T) {
	h, dir, files := seasonServer(t)

	code, s := postSeason(t, h, `{"id":"newyear","mode":"on"}`)
	if code != 200 || !s.On || !s.Wanted || s.From != "12-15" || s.To != "01-10" {
		t.Fatalf("on: %d %+v", code, s)
	}
	if got := sameFiles(t, dir, files); len(got) != 2 { // events.xml and types.xml
		t.Fatalf("changed files: %v", got)
	}
	if _, err := os.Stat(h.seasonsPath()); err != nil {
		t.Fatal("what it was before is not remembered")
	}
	if len(h.app.Cfg().Seasons) != 1 {
		t.Fatalf("config: %+v", h.app.Cfg().Seasons)
	}

	// A part left out goes at once, the rest stays.
	if code, s = postSeason(t, h, `{"id":"newyear","mode":"on","off":["trees"]}`); code != 200 || !s.On {
		t.Fatalf("without trees: %d %+v", code, s)
	}
	if got := sameFiles(t, dir, files); len(got) != 1 || got[0] != "db/types.xml" {
		t.Fatalf("without trees changed: %v", got)
	}

	if code, s = postSeason(t, h, `{"id":"newyear","mode":""}`); code != 200 || s.On || s.Wanted {
		t.Fatalf("off: %d %+v", code, s)
	}
	if got := sameFiles(t, dir, files); len(got) != 0 {
		t.Fatalf("not as before: %v", got)
	}
	// Only what the holiday had set is still known, for old copies of the files.
	if ms := h.seasonState().Missions[strings.ToLower(seasonMissionName)]; ms == nil || len(ms.On) != 0 || len(ms.Changes) != 0 || len(ms.Ended) == 0 {
		t.Fatalf("remembered: %+v", ms)
	}
	if len(h.app.Cfg().Seasons) != 0 {
		t.Fatalf("config: %+v", h.app.Cfg().Seasons)
	}
}

func TestSeasonByDays(t *testing.T) {
	h, dir, files := seasonServer(t)
	day := func(add int) string { return time.Now().AddDate(0, 0, add).Format("01-02") }

	code, s := postSeason(t, h, `{"id":"newyear","mode":"days","from":"`+day(5)+`","to":"`+day(9)+`"}`)
	if code != 200 || s.On || s.Wanted || s.Begins != time.Now().AddDate(0, 0, 5).Format("2006-01-02") {
		t.Fatalf("before its days: %d %+v", code, s)
	}
	if got := sameFiles(t, dir, files); len(got) != 0 {
		t.Fatalf("came too early: %v", got)
	}

	if code, s = postSeason(t, h, `{"id":"newyear","mode":"days","from":"`+day(-1)+`","to":"`+day(1)+`"}`); code != 200 || !s.On || s.Ends == "" {
		t.Fatalf("in its days: %d %+v", code, s)
	}
	if got := sameFiles(t, dir, files); len(got) != 2 {
		t.Fatalf("did not come: %v", got)
	}

	// Its days are over: the next start puts everything back.
	if err := h.app.MutateConfig(func(c *config.Manager) error {
		c.Seasons[0].From, c.Seasons[0].To = day(-9), day(-5)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	h.beforeLaunch()
	if got := sameFiles(t, dir, files); len(got) != 0 {
		t.Fatalf("did not go: %v", got)
	}

	// Its usual days are saved too: "every year" without days would never come.
	if code, _ = postSeason(t, h, `{"id":"newyear","mode":"days","from":"12-15","to":"01-10"}`); code != 200 {
		t.Fatalf("usual days: %d", code)
	}
	if p := h.app.Cfg().Seasons[0]; p.From != "12-15" || p.To != "01-10" {
		t.Fatalf("usual days are lost: %+v", p)
	}
}

func TestSeasonRefuses(t *testing.T) {
	h, dir, files := seasonServer(t)
	for _, body := range []string{
		`{"id":"payday","mode":"on"}`, `{"id":"newyear","mode":"always"}`, `{"id":"easter","mode":"days"}`,
		`{"id":"newyear","mode":"days","from":"02-30","to":"03-02"}`, `{"id":"newyear","mode":"on","amount":-5}`, `nonsense`,
	} {
		if code, _ := postSeason(t, h, body); code != 400 {
			t.Errorf("%s: %d", body, code)
		}
	}
	if got := sameFiles(t, dir, files); len(got) != 0 || len(h.app.Cfg().Seasons) != 0 {
		t.Fatalf("something changed: %v %+v", got, h.app.Cfg().Seasons)
	}
}

// With the files locked while the server runs, the holiday waits for a start.
func TestSeasonWaitsForTheStart(t *testing.T) {
	h, dir, files := seasonServer(t)
	runServer(t, h, h.app)
	if err := h.app.MutateConfig(func(c *config.Manager) error { c.LockWhileRunning = true; return nil }); err != nil {
		t.Fatal(err)
	}
	code, s := postSeason(t, h, `{"id":"newyear","mode":"on"}`)
	if code != 200 || s.On || !s.Wanted {
		t.Fatalf("locked: %d %+v", code, s)
	}
	if got := sameFiles(t, dir, files); len(got) != 0 {
		t.Fatalf("files changed under the running server: %v", got)
	}
	killServer(t, h.app)
	startServer(t, h.app)
	if got := sameFiles(t, dir, files); len(got) != 2 {
		t.Fatalf("the start did not bring it: %v", got)
	}
	// The running server has it; switched off, it stays there until a restart.
	if code, s = postSeason(t, h, `{"id":"newyear","mode":"on"}`); code != 200 || !s.On || !s.Live {
		t.Fatalf("started: %d %+v", code, s)
	}
	if code, s = postSeason(t, h, `{"id":"newyear","mode":""}`); code != 200 || !s.On || !s.Live || s.Wanted {
		t.Fatalf("switched off: %d %+v", code, s)
	}
	killServer(t, h.app)
	startServer(t, h.app)
	if got := sameFiles(t, dir, files); len(got) != 0 || len(h.seasonState().Live) != 0 {
		t.Fatalf("the start did not take it away: %v %+v", got, h.seasonState())
	}
}

// A profile saved during the holiday brings its values in again later: they go
// with the next start, though the holiday is long over.
func TestSeasonInAnOldProfile(t *testing.T) {
	h, dir, files := seasonServer(t)
	if code, _ := postSeason(t, h, `{"id":"newyear","mode":"on"}`); code != 200 {
		t.Fatal(code)
	}
	festive := map[string]string{}
	for name := range files {
		data, err := os.ReadFile(filepath.Join(dir, "mpmissions", seasonMissionName, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		festive[name] = string(data)
	}
	if code, _ := postSeason(t, h, `{"id":"newyear","mode":""}`); code != 200 {
		t.Fatal(code)
	}
	for name, body := range festive {
		put(t, filepath.Join(dir, "mpmissions", seasonMissionName, filepath.FromSlash(name)), body)
	}
	h.filesReplaced()
	h.beforeLaunch()
	if got := sameFiles(t, dir, files); len(got) != 0 {
		t.Fatalf("the holiday came back with the profile: %v", got)
	}
}

func readMission(t *testing.T, dir, mission string, names map[string]string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for name := range names {
		data, err := os.ReadFile(filepath.Join(dir, "mpmissions", mission, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		out[name] = string(data)
	}
	return out
}

// The same goes for one file brought back from the History page and for the
// loot amounts from before a boost, both from the days of the holiday.
func TestSeasonInAnOldFile(t *testing.T) {
	h, dir, files := seasonServer(t)
	if code, _ := postSeason(t, h, `{"id":"newyear","mode":"on"}`); code != 200 {
		t.Fatal(code)
	}
	post := func(fn http.HandlerFunc, body string) {
		t.Helper()
		rec := httptest.NewRecorder()
		fn(rec, httptest.NewRequest("POST", "/", strings.NewReader(body)))
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", body, rec.Code, rec.Body.String())
		}
	}
	post(h.economyTune, `{"factor":2,"nominal":true}`)
	events := "mpmissions/" + seasonMissionName + "/db/events.xml"
	put(t, filepath.Join(dir, filepath.FromSlash(events)+".bak.20261224-120000"), readMission(t, dir, seasonMissionName, files)["db/events.xml"])
	if code, _ := postSeason(t, h, `{"id":"newyear","mode":""}`); code != 200 {
		t.Fatal(code)
	}
	// Only the boosted amounts are left.
	if got := sameFiles(t, dir, files); len(got) != 1 || got[0] != "db/types.xml" {
		t.Fatalf("not as before: %v", got)
	}

	post(h.economyTune, `{"reset":true}`)
	post(h.backupsRestore, `{"path":"`+events+`","backup":"events.xml.bak.20261224-120000"}`)
	if got := sameFiles(t, dir, files); len(got) != 2 {
		t.Fatalf("the old copies did not bring the holiday in: %v", got)
	}
	h.beforeLaunch()
	if got := sameFiles(t, dir, files); len(got) != 0 {
		t.Fatalf("the holiday stayed in %v", got)
	}
}

// A copy of a mission made during the holiday gives its values back too.
func TestSeasonInACopy(t *testing.T) {
	h, dir, files := seasonServer(t)
	if code, _ := postSeason(t, h, `{"id":"newyear","mode":"on"}`); code != 200 {
		t.Fatal(code)
	}
	const copyName = "newyear.chernarusplus"
	rec := httptest.NewRecorder()
	h.missionsDuplicate(rec, httptest.NewRequest("POST", "/", strings.NewReader(`{"source":"`+seasonMissionName+`","target":"`+copyName+`"}`)))
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if code, _ := postSeason(t, h, `{"id":"newyear","mode":""}`); code != 200 {
		t.Fatal(code)
	}
	if err := h.activateMission(copyName); err != nil {
		t.Fatal(err)
	}
	h.beforeLaunch()
	for name, got := range readMission(t, dir, copyName, files) {
		if got != files[name] {
			t.Errorf("the copy keeps the holiday in %s", name)
		}
	}

	// And a mission taken from another server's folder, copied in its holiday.
	if code, _ := postSeason(t, h, `{"id":"newyear","mode":"on"}`); code != 200 {
		t.Fatal(code)
	}
	h2, a2 := profileApp(t)
	put(t, filepath.Join(a2.ServerDir, "serverDZ.cfg"), "class Missions\n{\n\tclass DayZ\n\t{\n\t\ttemplate=\""+copyName+"\";\n\t};\n};\n")
	if did, err := h2.importMission(dir, copyName); err != nil || !did {
		t.Fatal(did, err)
	}
	if got := readMission(t, a2.ServerDir, copyName, files); got["db/types.xml"] == files["db/types.xml"] {
		t.Fatal("the imported mission is not in its holiday")
	}
	h2.beforeLaunch()
	for name, got := range readMission(t, a2.ServerDir, copyName, files) {
		if got != files[name] {
			t.Errorf("the imported mission keeps the holiday in %s", name)
		}
	}
}
