// Copyright (c) 2026 Aristarh Ucolov.
package web

// The Messages page: the mission's db/messages.xml — the welcome players see
// after joining, the reminders on a timer, and DayZ's own restart countdown
// (internal/types/messages.go). The page also gets the panel's own restart
// schedule: the countdown of messages.xml runs from the server's start, and a
// panel restart starts it over, so the two should not both restart it.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"dayzmanager/internal/config"
	dztypes "dayzmanager/internal/types"
	"dayzmanager/internal/util"
)

func (h *handlers) messagesPath() (string, error) {
	mission, err := h.missionTemplate()
	if err != nil {
		return "", err
	}
	return filepath.Join(dztypes.MissionDir(h.app.ServerDir, mission), "db", "messages.xml"), nil
}

// messagesGet: GET the messages, the file as it is, and the panel's schedule.
func (h *handlers) messagesGet(w http.ResponseWriter, r *http.Request) {
	path, err := h.messagesPath()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	cfg := h.app.Cfg()
	every := 0 // seconds between the panel's own restarts, 0 = off
	if cfg.AutoRestartEnabled {
		every = cfg.AutoRestartSeconds
	}
	out := map[string]interface{}{
		"running":  h.app.ServerIsRunning(),
		"by":       cfg.MessagesBy,
		"byPanel":  cfg.MessagesByPanel(),
		"linux":    runtime.GOOS != "windows",
		"rcon":     strings.TrimSpace(cfg.RConPassword) != "",
		"messages": []dztypes.ServerMessage{},
		"panel": map[string]interface{}{
			"every":    every,
			"times":    cfg.ScheduledRestarts,
			"watchdog": cfg.RestartOnCrash,
		},
	}
	if sc, err := config.LoadServerCfg(filepath.Join(h.app.ServerDir, cfg.ServerCfg)); err == nil {
		if v, ok := sc.Get("hostname"); ok {
			out["serverName"] = strings.Trim(strings.TrimSpace(v), `";`)
		}
	}
	data, err := util.ReadFile(path)
	if err == nil {
		out["exists"] = true
		if len(data) <= 512<<10 {
			out["raw"] = string(data)
		}
		doc, perr := dztypes.ParseMessages(data)
		if perr != nil {
			out["invalid"] = perr.Error()
		} else {
			out["messages"] = doc.Messages
		}
	} else if !os.IsNotExist(err) {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, out)
}

// messagesSave: POST {messages} — or {xml}, the file as typed in the XML tab.
func (h *handlers) messagesSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Messages []dztypes.ServerMessage `json:"messages"`
		XML      string                  `json:"xml"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	path, err := h.messagesPath()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var data []byte
	var doc *dztypes.MessagesDoc
	if strings.TrimSpace(req.XML) != "" {
		doc, err = dztypes.ParseMessages([]byte(req.XML))
		if err == nil {
			err = doc.Validate()
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// Written as typed: its comments and layout are the admin's — with
		// the file's own line ends (a browser's textarea gives LF).
		data = []byte(req.XML)
		if old, err := util.ReadFile(path); err == nil && bytes.Contains(old, []byte("\r\n")) {
			data = bytes.ReplaceAll(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), []byte("\n"), []byte("\r\n"))
		}
	} else {
		// The file's own comments (the vanilla one explains itself) and line
		// ends stay.
		doc, err = dztypes.LoadMessages(path)
		if err != nil {
			doc = &dztypes.MessagesDoc{}
		}
		doc.Messages = req.Messages
		if doc.Messages == nil {
			doc.Messages = []dztypes.ServerMessage{}
		}
		for i := range doc.Messages {
			doc.Messages[i].Text = strings.TrimSpace(doc.Messages[i].Text)
		}
		if err := doc.Validate(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		data = doc.Marshal()
	}
	unlock, ok := h.acquireEdit(w)
	if !ok {
		return
	}
	defer unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_ = util.BackupBeforeWrite(path)
	if err := writeFileAtomic(path, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]interface{}{"saved": len(doc.Messages), "messages": doc.Messages})
}
