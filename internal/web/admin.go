// Copyright (c) 2026 Aristarh Ucolov.
//
// The Admin panel page: the players, vehicles, time and weather of the running
// game, and commands for it, through the panel's server-side mod
// (internal/app/admin.go has the link). Everything done — on the page or in
// the game chat — is in the journal, admin-log.jsonl beside the config.
package web

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"dayzmanager/internal/app"
	"dayzmanager/internal/config"
	dztypes "dayzmanager/internal/types"
	"dayzmanager/internal/util"
)

// adminState is per server: when the game was last asked for frequent
// updates, and the journal's lock.
type adminState struct {
	mu      sync.Mutex
	watched time.Time
	logMu   sync.Mutex
}

func (h *handlers) registerAdmin(mux *http.ServeMux) {
	mux.HandleFunc("/api/admin", methods(h.adminGet, http.MethodGet))
	mux.HandleFunc("/api/admin/save", methods(h.adminSave, http.MethodPost))
	mux.HandleFunc("/api/admin/live", methods(h.adminLive, http.MethodGet))
	mux.HandleFunc("/api/admin/cmd", methods(h.adminCmd, http.MethodPost))
	mux.HandleFunc("/api/admin/inventory", methods(h.adminInventory, http.MethodPost))
	mux.HandleFunc("/api/admin/log", methods(h.adminLog, http.MethodGet))
}

func (h *handlers) adminSettings() config.AdminPanel {
	ad := config.AdminPanel{Chat: true}
	if c := h.app.Cfg().Admin; c != nil {
		ad = *c
	}
	if ad.Admins == nil {
		ad.Admins = []config.AdminUser{}
	}
	return ad
}

func (h *handlers) adminGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]interface{}{"admin": h.adminSettings(), "map": h.currentMap(),
		"running": h.app.ServerIsRunning(), "linked": h.app.AdminLinked(), "kits": h.app.AdminKits()})
}

// adminSave stores the settings. The scripts come and go with the switch,
// which takes a restart; the rest reaches the running game at once.
func (h *handlers) adminSave(w http.ResponseWriter, r *http.Request) {
	var ad config.AdminPanel
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&ad); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	for i := range ad.Admins {
		id, err := steam64Of(r.Context(), ad.Admins[i].ID)
		if err != nil {
			steamLinkError(w, err)
			return
		}
		ad.Admins[i].ID = id
	}
	if err := app.NormalizeAdmin(&ad); err != nil {
		authError(w, http.StatusBadRequest, "adm.err.steam", map[string]interface{}{"message": err.Error()})
		return
	}
	wasOn := h.adminSettings().Enabled
	if err := h.app.MutateConfig(func(c *config.Manager) error { c.Admin = &ad; return nil }); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := h.app.WriteAdminFiles(); err != nil {
		h.app.Log.Printf("admin panel settings: %v", err)
	}
	linked := h.app.AdminLinked()
	if linked {
		if rep, err := h.app.AdminSend(r.Context(), []app.AdminCmd{{Op: "reload"}}); err != nil || !rep[0].OK {
			linked = false
		}
	}
	running := h.app.ServerIsRunning()
	writeJSON(w, map[string]interface{}{"status": "saved", "admin": ad,
		"restart": running && ((ad.Enabled && !linked) || (!ad.Enabled && wasOn))})
}

// adminWatch asks the game for an update every two seconds for the next
// minute, at most every 20 seconds.
func (h *handlers) adminWatch() {
	h.adm.mu.Lock()
	due := time.Since(h.adm.watched) > 20*time.Second
	if due {
		h.adm.watched = time.Now()
	}
	h.adm.mu.Unlock()
	if !due {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := h.app.AdminSend(ctx, []app.AdminCmd{{Op: "watch", N: 60}}); err != nil {
			h.app.Log.Printf("admin panel: %v", err)
		}
	}()
}

func (h *handlers) adminLive(w http.ResponseWriter, r *http.Request) {
	on, running := h.adminSettings().Enabled, h.app.ServerIsRunning()
	out := map[string]interface{}{"enabled": on, "running": running, "linked": false}
	if on && running {
		if lv, age, err := h.app.ReadAdminLive(); err == nil && age < app.AdminFresh {
			h.adminWatch()
			out["linked"], out["live"], out["ageSec"] = true, lv, int(age.Seconds())
		}
	}
	writeJSON(w, out)
}

// adminOps are the commands the page may give; true: one per player.
var adminOps = map[string]bool{
	"heal": true, "kill": true, "stat": true, "tp": true, "tpto": true, "back": true, "god": true, "freeze": true,
	"give": true, "kit": true, "strip": true, "repair": true, "free": true, "delitem": true,
	"msg": false, "spawn": false, "vehicle": false, "carfix": false, "carfuel": false, "cartp": false,
	"carflip": false, "cardel": false, "time": false, "weather": false, "clear": false,
}

// adminNeedsLink answers when there is no game to talk to.
func (h *handlers) adminNeedsLink(w http.ResponseWriter) bool {
	if h.adminSettings().Enabled && h.app.AdminLinked() {
		return true
	}
	authError(w, http.StatusConflict, "adm.err.link", nil)
	return false
}

func (h *handlers) adminCmd(w http.ResponseWriter, r *http.Request) {
	var req struct {
		app.AdminCmd
		UIDs  []string          `json:"uids"`
		Names map[string]string `json:"names"` // for the journal
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	each, known := adminOps[req.Op]
	if !known {
		http.Error(w, "unknown command", http.StatusBadRequest)
		return
	}
	if !h.adminNeedsLink(w) {
		return
	}
	if req.Op == "vehicle" {
		req.List, req.N = h.adminVehicleParts(req.S)
	}
	cmds := []app.AdminCmd{}
	if each || (req.Op == "msg" && len(req.UIDs) > 0) {
		for _, uid := range req.UIDs {
			c := req.AdminCmd
			c.UID = uid
			cmds = append(cmds, c)
		}
		if len(cmds) == 0 || len(cmds) > 200 {
			http.Error(w, "no player", http.StatusBadRequest)
			return
		}
	} else {
		cmds = append(cmds, req.AdminCmd)
	}
	replies, err := h.app.AdminSend(r.Context(), cmds)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	by := h.actor(r)
	var lines []adminEntry
	for i, rep := range replies {
		c := cmds[i]
		what := adminWhat(c)
		if what == "" && strings.HasPrefix(c.Op, "car") {
			what = rep.Detail // the vehicle's class
		}
		lines = append(lines, adminEntry{At: time.Now().Unix(), By: by, Op: c.Op, Name: cleanName(req.Names[c.UID]),
			UID: c.UID, What: what, OK: rep.OK, Code: rep.Code, Detail: rep.Detail})
	}
	h.adminJournal(lines)
	writeJSON(w, map[string]interface{}{"replies": replies})
}

func cleanName(s string) string {
	if r := []rune(s); len(r) > 64 {
		s = string(r[:64])
	}
	return s
}

// adminWhat is a command's object in short, for the journal.
func adminWhat(c app.AdminCmd) string {
	at := func() string {
		return strconv.Itoa(int(c.X)) + " " + strconv.Itoa(int(c.Z))
	}
	switch c.Op {
	case "tp":
		return at()
	case "spawn", "vehicle":
		return c.S + " · " + at()
	case "clear":
		return c.S + " · " + at()
	case "stat":
		return c.S + " " + strconv.Itoa(int(c.A*100+0.5)) + "%"
	case "god", "freeze":
		if c.N == 1 {
			return "+"
		}
		return "−"
	case "give":
		n := c.N
		if n < 1 {
			n = 1
		}
		return c.S + " ×" + strconv.Itoa(n)
	case "kit", "msg":
		return c.S
	case "weather":
		if c.S == "" {
			return strings.Join(c.List, ", ")
		}
		return c.S
	}
	return ""
}

// adminVehicleParts: the game completes its own vehicles (n = 1); one of a
// mod gets the parts the mission lists for it, when there are any.
func (h *handlers) adminVehicleParts(class string) ([]string, int) {
	if d, err := h.catalogData(); err == nil {
		for _, v := range d.Localize("en").Vehicles {
			if strings.EqualFold(v.Class, class) && v.Mod == "" {
				return nil, 1
			}
		}
	}
	mission, err := h.missionTemplate()
	if err != nil {
		return nil, 1
	}
	ent, ok := loadMissionSpawnable(dztypes.MissionDir(h.app.ServerDir, mission))[strings.ToLower(class)]
	if !ok || ent.st == nil {
		return nil, 1
	}
	var parts []string
	for _, g := range ent.st.Attachments {
		if len(g.Items) > 0 {
			parts = append(parts, g.Items[0].Name)
		}
	}
	if len(parts) == 0 {
		return nil, 1
	}
	return parts, 0
}

// adminInventory is what a player carries now.
func (h *handlers) adminInventory(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UID string `json:"uid"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil || req.UID == "" {
		http.Error(w, "uid required", http.StatusBadRequest)
		return
	}
	if !h.adminNeedsLink(w) {
		return
	}
	rep, err := h.app.AdminSend(r.Context(), []app.AdminCmd{{Op: "inv", UID: req.UID}})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !rep[0].OK {
		writeJSON(w, map[string]interface{}{"ok": false, "code": rep[0].Code})
		return
	}
	path := filepath.Join(h.app.AdminFiles(), "inv_"+strconv.Itoa(rep[0].ID)+".json")
	defer os.Remove(path)
	var inv struct {
		Items []struct {
			Lo     int     `json:"lo"`
			Hi     int     `json:"hi"`
			Type   string  `json:"type"`
			Depth  int     `json:"depth"`
			Place  string  `json:"place"`
			HP     float64 `json:"hp"`
			Amount float64 `json:"amount"`
			Top    float64 `json:"top"`
		} `json:"items"`
	}
	data, err := util.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), &inv)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, map[string]interface{}{"ok": true, "items": inv.Items})
}

// ---- the journal

// adminEntry is one thing an admin did. Chat: it was typed in the game.
type adminEntry struct {
	At     int64  `json:"at"`
	By     string `json:"by,omitempty"`
	Op     string `json:"op"`
	Name   string `json:"name,omitempty"`
	UID    string `json:"uid,omitempty"`
	What   string `json:"what,omitempty"`
	OK     bool   `json:"ok"`
	Code   string `json:"code,omitempty"`
	Detail string `json:"detail,omitempty"`
	Chat   bool   `json:"chat,omitempty"`
}

const maxAdminLog = 2 << 20

func (h *handlers) adminLogPath() string { return filepath.Join(h.app.ManagerDir, "admin-log.jsonl") }

func (h *handlers) adminJournal(list []adminEntry) {
	var b bytes.Buffer
	for _, e := range list {
		if data, err := json.Marshal(e); err == nil {
			b.Write(append(data, '\n'))
		}
	}
	h.adm.logMu.Lock()
	defer h.adm.logMu.Unlock()
	path := h.adminLogPath()
	// Past 2 MB the older half goes.
	if st, err := os.Stat(path); err == nil && st.Size() > maxAdminLog {
		if keep, err := tailFile(path, maxAdminLog/2); err == nil {
			_ = writeFileAtomic(path, keep)
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		h.app.Log.Printf("admin journal: %v", err)
		return
	}
	defer f.Close()
	_, _ = f.Write(b.Bytes())
}

// adminLog is the journal, newest first: the page's and the game chat's.
func (h *handlers) adminLog(w http.ResponseWriter, r *http.Request) {
	out := []adminEntry{}
	if data, err := tailFile(h.adminLogPath(), 256<<10); err == nil {
		sc := bufio.NewScanner(bytes.NewReader(data))
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			var e adminEntry
			if json.Unmarshal(sc.Bytes(), &e) == nil && e.Op != "" {
				out = append(out, e)
			}
		}
	}
	if data, err := tailFile(filepath.Join(h.app.AdminFiles(), "events.log"), 256<<10); err == nil {
		out = append(out, parseAdminChat(string(data))...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At > out[j].At })
	if len(out) > 300 {
		out = out[:300]
	}
	writeJSON(w, map[string]interface{}{"entries": out})
}

// parseAdminChat reads events.log: time, Steam64, name, text, code, detail.
func parseAdminChat(s string) []adminEntry {
	var out []adminEntry
	for _, line := range strings.Split(s, "\n") {
		f := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(f) < 6 {
			continue
		}
		var at int64
		for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
			if tm, err := time.ParseInLocation(layout, f[0], time.Local); err == nil {
				at = tm.Unix()
				break
			}
		}
		verb, _, _ := strings.Cut(f[3], " ")
		out = append(out, adminEntry{At: at, By: f[2], Op: strings.ToLower(verb), What: f[3], OK: f[4] == "", Code: f[4], Detail: f[5], Chat: true})
	}
	return out
}
