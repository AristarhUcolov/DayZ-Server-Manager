// Copyright (c) 2026 Aristarh Ucolov.
package web

// The Workshop mods on this server next to their SteamCMD downloads: the
// SteamCMD card lists them (update, remove), and removing a mod can take its
// download along — or keep it for a quick reinstall. A mod removed in the
// panel also leaves the last download's report, which used to offer to
// "install it again" right after the admin deleted it.

import (
	"net/http"
	"path/filepath"
	"sort"
	"strings"

	"dayzmanager/internal/mods"
	"dayzmanager/internal/steamcmd"
	"dayzmanager/internal/util"
)

type wsInstalledRow struct {
	Mod      string `json:"mod"`
	ID       string `json:"id"`
	Title    string `json:"title,omitempty"`
	Size     int64  `json:"size"`
	Download bool   `json:"download"` // SteamCMD still has its files
	DLSize   int64  `json:"dlSize,omitempty"`
	Enabled  string `json:"enabled,omitempty"` // "mod" | "server" | "both" | ""
}

// wsDownloadOf is the SteamCMD folder of a Workshop item, or "".
func (h *handlers) wsDownloadOf(id string) string {
	st := h.ws()
	if st == nil || id == "" || reWSID.FindString(id) != id {
		return ""
	}
	p := filepath.Join(st.tool.ContentDir(), id)
	if dirExists(p) {
		return p
	}
	return ""
}

// wsInstalled: GET the server's Workshop mods (those with a Workshop id).
func (h *handlers) wsInstalled(w http.ResponseWriter, r *http.Request) {
	list, _ := mods.List(h.app.ServerDir, "")
	cfg := h.app.Cfg()
	on := func(list []string, name string) bool {
		for _, m := range list {
			if strings.EqualFold(m, name) {
				return true
			}
		}
		return false
	}
	out := []wsInstalledRow{}
	for _, m := range list {
		if !m.InstalledInServer || m.PublishedID == "" {
			continue
		}
		row := wsInstalledRow{Mod: m.Name, ID: m.PublishedID, Title: m.DisplayName, Size: m.SizeBytes}
		if p := h.wsDownloadOf(m.PublishedID); p != "" {
			row.Download = true
			row.DLSize = steamcmd.FolderSize(p)
		}
		a, b := on(cfg.Mods, m.Name), on(cfg.ServerMods, m.Name)
		switch {
		case a && b:
			row.Enabled = "both"
		case a:
			row.Enabled = "mod"
		case b:
			row.Enabled = "server"
		}
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Mod) < strings.ToLower(out[j].Mod) })
	writeJSON(w, map[string]interface{}{"mods": out})
}

// wsForgetMod takes a removed mod off the last download's report (the report
// is of what is on the server; a mod deleted in the panel is not "gone").
func (h *handlers) wsForgetMod(name string) {
	st := h.ws()
	if st == nil {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.job == nil || st.job.State == "running" {
		return
	}
	items := st.job.Items[:0:0]
	for _, it := range st.job.Items {
		if !strings.EqualFold(it.Mod, name) {
			items = append(items, it)
		}
	}
	st.job.Items = items
	if len(items) == 0 && (st.job.Kind == "download" || st.job.Kind == "sync") {
		st.job = nil
	}
}

// wsRemoveDownload deletes SteamCMD's copy of a Workshop item (the
// "remove completely" of a mod). Only inside SteamCMD's content folder.
func (h *handlers) wsRemoveDownload(id string) (bool, error) {
	p := h.wsDownloadOf(id)
	if p == "" {
		return false, nil
	}
	st := h.ws()
	rel, err := filepath.Rel(st.tool.ContentDir(), p)
	if err != nil || strings.Contains(rel, "..") || strings.ContainsAny(rel, `/\`) {
		return false, nil
	}
	if h.wsBusy() {
		return false, errWorkshopBusy
	}
	return true, util.RemoveAll(p)
}

// wsBusy: a SteamCMD job (a download, a sign-in) is running.
func (h *handlers) wsBusy() bool {
	st := h.ws()
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.job != nil && st.job.State == "running"
}

var errWorkshopBusy = &wsError{"SteamCMD is working — try again when it has finished"}

// wsItemInfo: GET ?mod=@Name — its Workshop id and whether SteamCMD keeps a
// copy (the uninstall dialog offers to remove that too).
func (h *handlers) wsItemInfo(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("mod"))
	if err := mods.ValidName(name); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	id := mods.PublishedIDOf(filepath.Join(h.app.ServerDir, name))
	out := map[string]interface{}{"mod": name, "id": id}
	if p := h.wsDownloadOf(id); p != "" {
		out["download"] = true
		out["dlSize"] = steamcmd.FolderSize(p)
	}
	writeJSON(w, out)
}
