// Copyright (c) 2026 Aristarh Ucolov.
package web

// World backups (internal/app/worldbackup.go): the list, a backup now, a
// restore, a delete. Anything that touches the world save needs the server
// stopped.

import (
	"encoding/json"
	"net/http"
	"path/filepath"
)

// worldBackups: GET the backups and where the world save is.
func (h *handlers) worldBackups(w http.ResponseWriter, r *http.Request) {
	storage, err := h.app.StorageDir()
	out := map[string]interface{}{"items": h.app.WorldBackups(), "dir": h.app.WorldBackupDir(), "storage": storage}
	if err != nil {
		out["storageError"] = err.Error()
	} else {
		out["storageExists"] = dirExists(storage)
	}
	writeJSON(w, out)
}

// worldBackupRun: POST — a backup now.
func (h *handlers) worldBackupRun(w http.ResponseWriter, r *http.Request) {
	unlock, ok := h.acquireWrite(w)
	if !ok {
		return
	}
	defer unlock()
	p, err := h.app.BackupWorld(true)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]interface{}{"name": filepath.Base(p), "items": h.app.WorldBackups()})
}

// worldBackupAct: POST {name, action: "restore"|"delete"}.
func (h *handlers) worldBackupAct(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name   string `json:"name"`
		Action string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	switch req.Action {
	case "delete":
		if err := h.app.DeleteWorldBackup(req.Name); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]interface{}{"items": h.app.WorldBackups()})
	case "restore":
		unlock, ok := h.acquireWrite(w)
		if !ok {
			return
		}
		defer unlock()
		aside, err := h.app.RestoreWorld(req.Name)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		h.app.Log.Printf("world save restored from %s (the previous one moved to %s)", req.Name, aside)
		writeJSON(w, map[string]interface{}{"restored": req.Name, "aside": aside})
	default:
		http.Error(w, "unknown action", http.StatusBadRequest)
	}
}
