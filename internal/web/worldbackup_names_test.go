// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Backups carry their mission: two in one second get distinct names, the
// restarts' retention prunes only its own (-auto) backups of this mission,
// and another mission's backup is not restored over this one's world.
func TestWorldBackupNames(t *testing.T) {
	h, dir := testHandlers(t)
	setMission(t, dir, "dayzOffline.chernarusplus")
	storage := filepath.Join(dir, "mpmissions", "dayzOffline.chernarusplus", "storage_1")
	put(t, filepath.Join(storage, "players.db"), "players")

	a, err := h.app.BackupWorld(true)
	if err != nil {
		t.Fatal(err)
	}
	b, err := h.app.BackupWorld(true)
	if err != nil {
		t.Fatal(err)
	}
	if a == b || filepath.Base(a) == filepath.Base(b) {
		t.Fatalf("two backups in one second share a name: %s", a)
	}

	// Retention: automatic backups only, of this mission only.
	bdir := h.app.WorldBackupDir()
	put(t, filepath.Join(bdir, "dayzOffline.enoch-storage_1-20200101-000000-auto.zip"), "x")
	for _, n := range []string{"20200101-000001", "20200101-000002", "20200101-000003"} {
		put(t, filepath.Join(bdir, "dayzOffline.chernarusplus-storage_1-"+n+"-auto.zip"), "x")
	}
	h.app.Config.WorldBackupOnRestart, h.app.Config.WorldBackupKeep, h.app.Config.WorldBackupHours = true, 2, 0
	if _, err := h.app.BackupWorld(false); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(bdir)
	var auto, manual, enoch int
	for _, e := range entries {
		switch n := e.Name(); {
		case strings.HasPrefix(n, "dayzOffline.enoch-"):
			enoch++
		case strings.HasSuffix(n, "-auto.zip"):
			auto++
		case strings.HasSuffix(n, ".zip"):
			manual++
		}
	}
	if auto != 2 || manual != 2 || enoch != 1 {
		t.Errorf("after retention: auto %d (want 2), manual %d (want 2), other mission %d (want 1)", auto, manual, enoch)
	}

	// Another mission's backup is refused.
	rec := httptest.NewRecorder()
	h.worldBackupAct(rec, httptest.NewRequest("POST", "/api/world-backups/act", strings.NewReader(`{"name":"dayzOffline.enoch-storage_1-20200101-000000-auto.zip","action":"restore"}`)))
	if rec.Code == 200 {
		t.Fatalf("another mission's backup was restored: %s", rec.Body.String())
	}
}
