// Copyright (c) 2026 Aristarh Ucolov.
//
// Queue priority: DayZ's own priority.txt in the server folder. When the
// server is full, whoever is listed goes to the front of the login queue; no
// slot is kept free for them. The file is one line of Steam64 IDs separated by
// semicolons — not the player IDs of ban.txt and whitelist.txt — with no room
// for a name or a date. Those the panel keeps beside it
// (.dayz-manager/priority.json), and it takes a player off the list when their
// time is over. Nobody says that a running server reads the file again, so a
// change is taken to apply at the next start.
package web

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"dayzmanager/internal/config"
	"dayzmanager/internal/util"
)

const priorityFileName = "priority.txt"

// priorityNote is what the panel remembers of a player on the list.
type priorityNote struct {
	Note  string `json:"note,omitempty"`
	Until string `json:"until,omitempty"` // the last day, "2006-01-02"; "": for good
	At    int64  `json:"at,omitempty"`    // when they were put on it, Unix seconds
	By    string `json:"by,omitempty"`
}

func (h *handlers) registerPriority(mux *http.ServeMux) {
	mux.HandleFunc("/api/priority", methods(h.priorityList, http.MethodGet))
	mux.HandleFunc("/api/priority/add", methods(h.priorityAdd, http.MethodPost))
	mux.HandleFunc("/api/priority/remove", methods(h.priorityRemove, http.MethodPost))
	mux.HandleFunc("/api/priority/enable", methods(h.priorityEnable, http.MethodPost))
}

func (h *handlers) priorityPath() string { return filepath.Join(h.app.ServerDir, priorityFileName) }

func (h *handlers) priorityNotesPath() string {
	return filepath.Join(h.app.ManagerDir, "priority.json")
}

// parsePriority splits the file into its entries, each once. What is not a
// Steam64 ID means nothing to the server; it is listed all the same, so that
// it can be seen and cleared away.
func parsePriority(data string) []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range strings.FieldsFunc(strings.TrimPrefix(data, "\ufeff"), func(r rune) bool {
		return r == ';' || r == ',' || unicode.IsSpace(r)
	}) {
		if !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	return out
}

// priorityFiles is the list and what the panel remembers of those on it.
type priorityFiles struct {
	ids    []string
	notes  map[string]priorityNote
	unread error // one of them is there and could not be read: both are left alone
}

func (h *handlers) loadPriority() priorityFiles {
	p := priorityFiles{notes: map[string]priorityNote{}}
	data, err := util.ReadIfThere(h.priorityPath())
	if err == nil {
		err = util.LoadJSON(h.priorityNotesPath(), &p.notes, h.app.Log.Printf)
	}
	p.ids, p.unread = parsePriority(string(data)), err
	return p
}

// savePriority writes the list, now of ids, and the notes of those who are on
// it. The caller holds bansMu and loaded p.
func (h *handlers) savePriority(p priorityFiles, ids []string) error {
	if p.unread != nil {
		return p.unread
	}
	path := h.priorityPath()
	if strings.Join(ids, ";") != strings.Join(p.ids, ";") {
		_ = util.BackupBeforeWrite(path)
		if len(ids) == 0 { // a server without a list has no file
			if err := util.Remove(path); err != nil && !os.IsNotExist(err) {
				return err
			}
		} else if err := writeFileAtomic(path, []byte(strings.Join(ids, ";"))); err != nil {
			return err
		}
	}
	kept := map[string]priorityNote{}
	for _, id := range ids {
		if n, ok := p.notes[id]; ok {
			kept[id] = n
		}
	}
	if len(kept) == 0 {
		if err := util.Remove(h.priorityNotesPath()); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return writeJSONFile(h.priorityNotesPath(), kept)
}

// priorityOn: disablePrioritylist in serverDZ.cfg makes the server ignore the
// file; without it the list counts.
func (h *handlers) priorityOn() bool { return !h.cfgSwitchOn("disablePrioritylist") }

// cfgSwitchOn reads a yes-or-no setting of the server's config, which the
// documentation writes as true/false and the stock file as 1/0.
func (h *handlers) cfgSwitchOn(key string) bool {
	v := strings.ToLower(h.serverCfgValue(key))
	return v != "" && v != "0" && v != "false"
}

func (h *handlers) priorityList(w http.ResponseWriter, r *http.Request) {
	type entry struct {
		ID string `json:"id"`
		priorityNote
		Name string `json:"name,omitempty"` // of a player who has been here
		Key  string `json:"key,omitempty"`
		Left *int   `json:"left,omitempty"` // days until the end, 0: today is the last
		Bad  bool   `json:"bad,omitempty"`  // not a Steam64 ID
		// Banned: they cannot join, first in the queue or not.
		Banned bool `json:"banned,omitempty"`
	}
	h.bansMu.Lock()
	p := h.loadPriority()
	h.bansMu.Unlock()
	if p.unread != nil {
		http.Error(w, p.unread.Error(), http.StatusInternalServerError)
		return
	}
	names, banned := h.namesByID(), h.bannedAccounts()
	out := []entry{}
	for _, id := range p.ids {
		if !reSteam64.MatchString(id) {
			out = append(out, entry{ID: id, Bad: true})
			continue
		}
		e := entry{ID: id, priorityNote: p.notes[id]}
		player := dayzIDFromSteam64(id)
		if n, ok := names[player]; ok {
			e.Name, e.Key = n[0], n[1]
		}
		e.Banned = banned[player]
		if last, err := time.ParseInLocation("2006-01-02", e.Until, time.Local); err == nil {
			days := int(last.AddDate(0, 0, 1).Sub(time.Now()).Hours() / 24)
			e.Left = &days
		}
		out = append(out, e)
	}
	res := map[string]interface{}{"enabled": h.priorityOn(), "entries": out, "running": h.app.ServerIsRunning()}
	if p := h.pendingRestart(); p != nil && contains(p.Files, priorityFileName) {
		res["later"] = true // changed since the server started
	}
	writeJSON(w, res)
}

// priorityAdd puts a player on the list, or changes the note and the end of
// one who is there. key: the player of the database it has to be.
func (h *handlers) priorityAdd(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key    string `json:"key"`
		Target string `json:"target"`
		Note   string `json:"note"`
		Until  string `json:"until"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	id, err := steam64Of(r.Context(), req.Target)
	if err != nil {
		steamLinkError(w, err)
		return
	}
	if !reSteam64.MatchString(id) {
		authError(w, http.StatusBadRequest, "prio.err.id", nil)
		return
	}
	name := ""
	if n, ok := h.namesByID()[dayzIDFromSteam64(id)]; ok {
		name = n[0]
	}
	if req.Key != "" {
		p, ok := h.playersDB().Get(req.Key)
		if !ok {
			http.Error(w, "unknown player", http.StatusNotFound)
			return
		}
		if reDayZID.MatchString(p.ID) && dayzIDFromSteam64(id) != p.ID {
			authError(w, http.StatusConflict, "prio.err.other", map[string]interface{}{"name": p.Name})
			return
		}
		name = p.Name
	}
	until := strings.TrimSpace(req.Until)
	if until != "" {
		if _, err := time.Parse("2006-01-02", until); err != nil || until < time.Now().Format("2006-01-02") {
			authError(w, http.StatusBadRequest, "prio.err.until", nil)
			return
		}
	}
	h.bansMu.Lock()
	defer h.bansMu.Unlock()
	p := h.loadPriority()
	ids := p.ids
	added := !contains(ids, id)
	if added {
		ids = append(slices.Clone(ids), id)
	}
	n := p.notes[id]
	n.Note, n.Until = cutRunes(strings.TrimSpace(req.Note), 100), until
	if n.At == 0 {
		n.At, n.By = time.Now().Unix(), h.actor(r)
	}
	p.notes[id] = n
	if err := h.savePriority(p, ids); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if added {
		h.app.Log.Printf("queue priority: %s added (%s)", nonEmpty(name, id), nonEmpty(h.actor(r), "panel"))
	}
	writeJSON(w, map[string]interface{}{"ok": true, "added": added, "id": id, "name": name})
}

func (h *handlers) priorityRemove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.ID) == "" {
		http.Error(w, "id required", http.StatusBadRequest)
		return
	}
	h.bansMu.Lock()
	defer h.bansMu.Unlock()
	p := h.loadPriority()
	ids := removeOnce(slices.Clone(p.ids), strings.TrimSpace(req.ID))
	gone := len(ids) != len(p.ids)
	if gone || p.unread != nil {
		if err := h.savePriority(p, ids); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		h.app.Log.Printf("queue priority: %s removed (%s)", req.ID, nonEmpty(h.actor(r), "panel"))
	}
	writeJSON(w, map[string]interface{}{"ok": true, "removed": gone})
}

// priorityEnable switches the list on or off in serverDZ.cfg (read at the next
// start).
func (h *handlers) priorityEnable(w http.ResponseWriter, r *http.Request) {
	h.cfgSwitch(w, r, "disablePrioritylist", 0, h.priorityOn)
}

// cfgSwitch answers POST {on} for a list of the server that a setting of
// serverDZ.cfg makes it use or ignore; on is the value it is used with, 0 or
// 1. The file is read at the start only, so it may change under a running
// server — the switch applies at the next start.
func (h *handlers) cfgSwitch(w http.ResponseWriter, r *http.Request, key string, on int, isOn func() bool) {
	var req struct {
		On bool `json:"on"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	h.app.WriteMu.Lock()
	defer h.app.WriteMu.Unlock()
	if req.On != isOn() {
		path := h.serverCfgPath()
		sc, err := config.LoadServerCfg(path)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		v := on
		if !req.On {
			v = 1 - on
		}
		sc.Set(key, v)
		if err := sc.Save(path); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		h.pendingChanged()
	}
	writeJSON(w, map[string]interface{}{"ok": true, "enabled": req.On, "restartNeeded": h.app.ServerIsRunning()})
}

// expirePriority takes players off the list whose last day is over.
func (h *handlers) expirePriority(now time.Time) {
	h.bansMu.Lock()
	defer h.bansMu.Unlock()
	p := h.loadPriority()
	today := now.Format("2006-01-02")
	over := map[string]bool{}
	for id, n := range p.notes {
		if n.Until != "" && n.Until < today {
			over[id] = true
		}
	}
	if len(over) == 0 {
		return
	}
	var ids []string
	for _, id := range p.ids {
		if !over[id] {
			ids = append(ids, id)
		}
	}
	if err := h.savePriority(p, ids); err != nil {
		h.app.Log.Printf("queue priority: %v", err)
		return
	}
	for id := range over {
		h.app.Log.Printf("queue priority: the time of %s (%s) is over", id, p.notes[id].Note)
	}
}

// priorityOf is the entry of a player by the ID of the admin log.
func (h *handlers) priorityOf(dayzID string) (id string, n priorityNote, ok bool) {
	h.bansMu.Lock()
	defer h.bansMu.Unlock()
	p := h.loadPriority()
	for _, id := range p.ids {
		if reSteam64.MatchString(id) && dayzIDFromSteam64(id) == dayzID {
			return id, p.notes[id], true
		}
	}
	return "", n, false
}

// cutRunes shortens a text to n characters, never through the middle of one.
func cutRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
