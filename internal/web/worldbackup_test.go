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

// A world backup holds the storage folder; a restore puts it back and keeps
// the save it replaced beside it.
func TestWorldBackupAndRestore(t *testing.T) {
	h, dir := testHandlers(t)
	setMission(t, dir, "dayzOffline.chernarusplus")
	storage := filepath.Join(dir, "mpmissions", "dayzOffline.chernarusplus", "storage_1")
	put(t, filepath.Join(storage, "data", "dynamic_000.bin"), "world v1")
	put(t, filepath.Join(storage, "players.db"), "players v1")

	rec := httptest.NewRecorder()
	h.worldBackupRun(rec, httptest.NewRequest("POST", "/api/world-backups/run", nil))
	var run struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &run); err != nil || rec.Code != 200 || !strings.HasPrefix(run.Name, "dayzOffline.chernarusplus-storage_1-") {
		t.Fatalf("run = %d %s", rec.Code, rec.Body.String())
	}

	// The world goes on; then the backup is restored.
	put(t, filepath.Join(storage, "players.db"), "players v2")
	put(t, filepath.Join(storage, "data", "new.bin"), "later")
	rec = httptest.NewRecorder()
	h.worldBackupAct(rec, httptest.NewRequest("POST", "/api/world-backups/act", strings.NewReader(`{"name":"`+run.Name+`","action":"restore"}`)))
	if rec.Code != 200 {
		t.Fatalf("restore = %d %s", rec.Code, rec.Body.String())
	}
	if b, _ := os.ReadFile(filepath.Join(storage, "players.db")); string(b) != "players v1" {
		t.Fatalf("players.db after restore = %q", b)
	}
	if _, err := os.Stat(filepath.Join(storage, "data", "new.bin")); err == nil {
		t.Fatal("a file newer than the backup stayed in the restored save")
	}
	aside, _ := filepath.Glob(storage + ".before-restore-*")
	if len(aside) != 1 {
		t.Fatalf("the replaced save was not kept: %v", aside)
	}
	if b, _ := os.ReadFile(filepath.Join(aside[0], "players.db")); string(b) != "players v2" {
		t.Fatalf("kept save = %q", b)
	}

	for _, bad := range []string{`{"name":"../x.zip","action":"restore"}`, `{"name":"x.txt","action":"delete"}`} {
		rec = httptest.NewRecorder()
		h.worldBackupAct(rec, httptest.NewRequest("POST", "/api/world-backups/act", strings.NewReader(bad)))
		if rec.Code == 200 {
			t.Errorf("%s was accepted", bad)
		}
	}
	rec = httptest.NewRecorder()
	h.worldBackupAct(rec, httptest.NewRequest("POST", "/api/world-backups/act", strings.NewReader(`{"name":"`+run.Name+`","action":"delete"}`)))
	if rec.Code != 200 || len(h.app.WorldBackups()) != 0 {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body.String())
	}
}
