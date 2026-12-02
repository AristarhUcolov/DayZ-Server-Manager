// Copyright (c) 2026 Aristarh Ucolov.
package app

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func updTestApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	md := filepath.Join(dir, ".dayz-manager")
	if err := os.MkdirAll(md, 0o755); err != nil {
		t.Fatal(err)
	}
	return &App{ServerDir: dir, ManagerDir: md, Log: log.New(io.Discard, "", 0)}
}

func writeRel(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readRel(t *testing.T, root, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// steam stands in for SteamCMD: it writes these files over the server.
func steam(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, text := range files {
		writeRel(t, root, rel, text)
	}
}

const (
	typesRel  = "mpmissions/dayzOffline.chernarusplus/db/types.xml"
	eventsRel = "mpmissions/dayzOffline.chernarusplus/db/events.xml"
	initRel   = "mpmissions/dayzOffline.chernarusplus/init.c"
	worldRel  = "mpmissions/dayzOffline.chernarusplus/storage_1/data/vehicles.bin"
	worldJSON = "mpmissions/dayzOffline.chernarusplus/storage_1/players.json"
)

func TestIsAdminFile(t *testing.T) {
	yes := []string{"serverDZ.cfg", "dayzsetting.xml", "ban.txt", "whitelist.txt", "battleye/beserver_x64.cfg",
		typesRel, initRel, "mpmissions/my.chernarusplus/cfggameplay.json", "mpmissions/m/env/zombie_territories.xml"}
	no := []string{"DayZServer_x64.exe", "addons/ai.pbo", "keys/dayz.bikey", "dta/scripts.pbo", worldRel, worldJSON,
		"mpmissions/m/areaflags.map", "serverDZ.cfg.bak.20261028-032454", "battleye/sub/x.cfg", "@CF/mod.cpp",
		"steamapps/appmanifest_223350.acf", "profiles/server.rpt"}
	for _, f := range yes {
		if !IsAdminFile(f) {
			t.Errorf("%s: not the admin's", f)
		}
	}
	for _, f := range no {
		if IsAdminFile(f) {
			t.Errorf("%s: taken for the admin's", f)
		}
	}
}

func TestServerInstallRecordsEveryFile(t *testing.T) {
	a := updTestApp(t)
	p, err := a.PrepareServerUpdate("223350", "", true, true)
	if err != nil {
		t.Fatal(err)
	}
	steam(t, a.ServerDir, map[string]string{"serverDZ.cfg": "vanilla cfg", typesRel: "types v1", "addons/x.pbo": "pbo"})
	r, err := a.FinishServerUpdate(p, true, false, "100", "")
	if err != nil {
		t.Fatal(err)
	}
	if !r.OK || !r.Install || r.First || len(r.Kept) != 0 || !reflect.DeepEqual(r.Added, []string{typesRel, "serverDZ.cfg"}) {
		t.Fatalf("report: %+v", r)
	}
	v := a.loadVanilla("223350")
	if v.Build != "100" || len(v.Files) != 2 {
		t.Fatalf("vanilla record: %+v", v)
	}
}

// The admin edited types.xml and serverDZ.cfg; the new build changes
// types.xml and events.xml (which the admin never touched).
func TestServerUpdateKeepsEditedFiles(t *testing.T) {
	a := updTestApp(t)
	p, _ := a.PrepareServerUpdate("223350", "", true, true)
	steam(t, a.ServerDir, map[string]string{"serverDZ.cfg": "vanilla cfg", typesRel: "types v1", eventsRel: "events v1", initRel: "init v1"})
	if _, err := a.FinishServerUpdate(p, true, false, "100", ""); err != nil {
		t.Fatal(err)
	}
	writeRel(t, a.ServerDir, typesRel, "types v1 + my loot")
	writeRel(t, a.ServerDir, "serverDZ.cfg", "my cfg")
	writeRel(t, a.ServerDir, worldRel, "world")

	p, err := a.PrepareServerUpdate("223350", "100", false, false)
	if err != nil {
		t.Fatal(err)
	}
	if p.report.First {
		t.Fatal("the vanilla files are on record")
	}
	steam(t, a.ServerDir, map[string]string{typesRel: "types v2", eventsRel: "events v2", "mpmissions/dayzOffline.chernarusplus/cfgnew.xml": "new"})
	r, err := a.FinishServerUpdate(p, true, false, "200", "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.Kept, []string{typesRel}) || !reflect.DeepEqual(r.Updated, []string{eventsRel}) ||
		!reflect.DeepEqual(r.Added, []string{"mpmissions/dayzOffline.chernarusplus/cfgnew.xml"}) {
		t.Fatalf("report: %+v", r)
	}
	if got := readRel(t, a.ServerDir, typesRel); got != "types v1 + my loot" {
		t.Errorf("the admin's types.xml: %q", got)
	}
	if got := readRel(t, a.ServerDir, eventsRel); got != "events v2" {
		t.Errorf("events.xml should be the new one: %q", got)
	}
	if got := readRel(t, a.ServerDir, "serverDZ.cfg"); got != "my cfg" {
		t.Errorf("serverDZ.cfg: %q", got)
	}
	if got := readRel(t, a.ServerDir, worldRel); got != "world" {
		t.Errorf("the world save: %q", got)
	}
	newCopy, err := a.UpdateNewCopy(r.ID, typesRel)
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(newCopy); string(data) != "types v2" {
		t.Errorf("Bohemia's new types.xml beside it: %q", data)
	}
	if _, err := os.Stat(filepath.Join(a.ServerUpdatesDir(), r.ID, "before")); !os.IsNotExist(err) {
		t.Errorf("the copies taken aside should be gone: %v", err)
	}
	// The record: types.xml and events.xml are Bohemia's new versions now.
	v := a.loadVanilla("223350")
	if v.Build != "200" || v.Files[typesRel] == v.Files[initRel] || v.Files[eventsRel] == "" {
		t.Fatalf("vanilla record: %+v", v)
	}
	h2, _ := hashFile(newCopy)
	if v.Files[typesRel] != h2 {
		t.Error("types.xml on record should be Bohemia's new one")
	}

	// The admin takes the new types.xml after all.
	if err := a.TakeUpdateFile(r.ID, typesRel); err != nil {
		t.Fatal(err)
	}
	if got := readRel(t, a.ServerDir, typesRel); got != "types v2" {
		t.Errorf("taken: %q", got)
	}
	r2, _ := a.ServerUpdateReport(r.ID)
	if !reflect.DeepEqual(r2.Taken, []string{typesRel}) {
		t.Errorf("taken list: %v", r2.Taken)
	}
	if _, err := a.UpdateNewCopy(r.ID, eventsRel); err == nil {
		t.Error("events.xml was not kept: no copy to offer")
	}
}

// A server the panel never installed: no record of the vanilla files, so
// every file the update changes comes back as it was.
func TestFirstUpdateKeepsEverythingItChanged(t *testing.T) {
	a := updTestApp(t)
	writeRel(t, a.ServerDir, typesRel, "old types (edited?)")
	writeRel(t, a.ServerDir, eventsRel, "old events")
	writeRel(t, a.ServerDir, initRel, "init")
	p, err := a.PrepareServerUpdate("223350", "", true, false)
	if err != nil {
		t.Fatal(err)
	}
	if !p.report.First {
		t.Fatal("no record yet: first")
	}
	steam(t, a.ServerDir, map[string]string{typesRel: "types v2", eventsRel: "events v2"})
	r, err := a.FinishServerUpdate(p, true, false, "200", "")
	if err != nil {
		t.Fatal(err)
	}
	if !r.First || !reflect.DeepEqual(r.Kept, []string{eventsRel, typesRel}) || len(r.Updated) != 0 {
		t.Fatalf("report: %+v", r)
	}
	if readRel(t, a.ServerDir, typesRel) != "old types (edited?)" || readRel(t, a.ServerDir, eventsRel) != "old events" {
		t.Error("the files should be as they were")
	}
	// The full check recorded what Steam ships now, init.c included (it
	// left it alone).
	v := a.loadVanilla("223350")
	if len(v.Files) != 3 {
		t.Fatalf("vanilla record: %+v", v.Files)
	}
	// The next update knows: events.xml is still "edited" (the old one), so
	// it stays kept; init.c is vanilla and gets the new version.
	p, _ = a.PrepareServerUpdate("223350", "200", false, false)
	if p.report.First {
		t.Fatal("on record now")
	}
	steam(t, a.ServerDir, map[string]string{initRel: "init v3"})
	r, _ = a.FinishServerUpdate(p, true, false, "300", "")
	if !reflect.DeepEqual(r.Updated, []string{initRel}) || len(r.Kept) != 0 {
		t.Fatalf("second report: %+v", r)
	}
}

// SteamCMD failed half way: what it wrote over the admin's files comes back.
func TestFailedUpdatePutsFilesBack(t *testing.T) {
	a := updTestApp(t)
	p, _ := a.PrepareServerUpdate("223350", "", true, true)
	steam(t, a.ServerDir, map[string]string{typesRel: "types v1"})
	_, _ = a.FinishServerUpdate(p, true, false, "100", "")
	writeRel(t, a.ServerDir, typesRel, "mine")
	p, _ = a.PrepareServerUpdate("223350", "100", false, false)
	steam(t, a.ServerDir, map[string]string{typesRel: "types v2"})
	r, err := a.FinishServerUpdate(p, false, false, "100", "state: Error! App '223350' state is 0x602")
	if err != nil {
		t.Fatal(err)
	}
	if r.OK || r.Error == "" || readRel(t, a.ServerDir, typesRel) != "mine" {
		t.Fatalf("report %+v, file %q", r, readRel(t, a.ServerDir, typesRel))
	}
	if v := a.loadVanilla("223350"); v.Build != "100" {
		t.Errorf("a failed update keeps the old build on record: %q", v.Build)
	}
}

// Another branch is another set of files: the stable record does not count.
func TestBranchSwitchStartsAnewRecord(t *testing.T) {
	a := updTestApp(t)
	p, _ := a.PrepareServerUpdate("223350", "", true, true)
	steam(t, a.ServerDir, map[string]string{typesRel: "types v1"})
	_, _ = a.FinishServerUpdate(p, true, false, "100", "")
	p, _ = a.PrepareServerUpdate("1042420", "", true, false)
	if !p.report.First {
		t.Fatal("experimental has no record yet")
	}
}

func TestServerUpdatesArePruned(t *testing.T) {
	a := updTestApp(t)
	for i := 0; i < keepUpdates+3; i++ {
		id := "20261201-1200" + string(rune('0'+i/10)) + string(rune('0'+i%10))
		if err := a.saveUpdateReport(ServerUpdateReport{ID: id, App: "223350", OK: true}); err != nil {
			t.Fatal(err)
		}
	}
	a.pruneServerUpdates()
	rs := a.ServerUpdateReports()
	if len(rs) != keepUpdates || rs[0].ID != "20261201-120007" {
		t.Fatalf("%d reports, newest %v", len(rs), rs[0].ID)
	}
	if _, ok := a.ServerUpdateReport("../x"); ok {
		t.Error("a path as an id")
	}
}

func TestRecordServerInstall(t *testing.T) {
	dir := t.TempDir()
	writeRel(t, dir, "serverDZ.cfg", "cfg")
	writeRel(t, dir, typesRel, "types")
	if err := RecordServerInstall(dir, "223350", "555", time.Now()); err != nil {
		t.Fatal(err)
	}
	a := &App{ServerDir: dir, ManagerDir: filepath.Join(dir, ".dayz-manager"), Log: log.New(io.Discard, "", 0)}
	v := a.loadVanilla("223350")
	if v.Build != "555" || len(v.Files) != 2 {
		t.Fatalf("record %+v", v)
	}
	rs := a.ServerUpdateReports()
	if len(rs) != 1 || !rs[0].Install || rs[0].To != "555" {
		t.Fatalf("reports %+v", rs)
	}
}
