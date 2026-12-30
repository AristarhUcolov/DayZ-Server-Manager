// Copyright (c) 2026 Aristarh Ucolov.
//
// What the Workshop says about this server's mods, kept between visits of the
// Mods page. Whoever asks Steam — the page, "Check for updates", the automatic
// check — leaves the answer here, so the table shows a mod that is behind as
// behind the moment it opens; it used to say "up to date" (compared with the
// local copy) until somebody pressed the button (issue #18).
package web

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"dayzmanager/internal/mods"
)

// steamFresh is how long an answer of Steam counts as current: the Mods page
// asks again, by itself, when it is older.
const steamFresh = 30 * time.Minute

type steamCache struct {
	mu   sync.Mutex
	at   time.Time // the last full answer
	err  string    // why the last question went unanswered
	meta map[string]mods.WorkshopRemote
}

// workshopMeta asks Steam about Workshop items and remembers the answer.
func (h *handlers) workshopMeta(ctx context.Context, ids []string) (map[string]mods.WorkshopRemote, error) {
	meta, err := mods.FetchWorkshopMeta(ctx, ids)
	h.steam.mu.Lock()
	defer h.steam.mu.Unlock()
	if h.steam.meta == nil {
		h.steam.meta = map[string]mods.WorkshopRemote{}
	}
	for id, m := range meta {
		h.steam.meta[id] = m
	}
	if h.steam.err = errText(err); err == nil {
		h.steam.at = time.Now()
	}
	return meta, err
}

// steamStatus compares the listed mods with what Steam last said: the rows,
// when that was, and whether it is time to ask again.
func (h *handlers) steamStatus(list []mods.Mod) map[string]interface{} {
	h.steam.mu.Lock()
	at, errMsg := h.steam.at, h.steam.err
	meta := make(map[string]mods.WorkshopRemote, len(h.steam.meta))
	for id, m := range h.steam.meta {
		meta[id] = m
	}
	h.steam.mu.Unlock()
	known, ids := map[string]*mods.Mod{}, 0
	for i := range list {
		if m := &list[i]; m.PublishedID != "" {
			ids++
			if _, ok := meta[m.PublishedID]; ok {
				known[m.PublishedID] = m
			}
		}
	}
	out := map[string]interface{}{
		"results": buildCheckResults(known, meta),
		"stale":   ids > 0 && (len(known) < ids || time.Since(at) > steamFresh),
	}
	if !at.IsZero() {
		out["at"] = at.UnixMilli()
	}
	if errMsg != "" {
		out["error"] = errMsg
	}
	return out
}

// modsCheckUpdates asks the Workshop about every mod with a Workshop id
// (POST /api/mods/check-updates). It works without a mod source too
// (server-only hosting): the installed copies are compared with Steam, so the
// admin still learns which mods need a fresh upload.
func (h *handlers) modsCheckUpdates(w http.ResponseWriter, r *http.Request) {
	list, err := mods.List(h.app.ServerDir, h.app.Cfg().ModSourceDir())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var ids []string
	for _, m := range list {
		if m.PublishedID != "" {
			ids = append(ids, m.PublishedID)
		}
	}
	// Partial results are still useful: they come with the error.
	_, _ = h.workshopMeta(r.Context(), ids)
	writeJSON(w, h.steamStatus(list))
}

// buildCheckResults compares each mod with Steam (mods.CompareWithSteam: by
// content id where Steam's or the panel's notes know it, else by time):
// ok | update (the source copy is newer: Update copies it) | outdated (Steam
// has a newer version than was downloaded) | missing | unknown.
func buildCheckResults(idToMod map[string]*mods.Mod, remote map[string]mods.WorkshopRemote) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(idToMod))
	for id, m := range idToMod {
		row := map[string]interface{}{
			"name":        m.Name,
			"publishedId": id,
		}
		r, ok := remote[id]
		if !ok {
			row["status"] = "unknown"
			out = append(out, row)
			continue
		}
		st := mods.CompareWithSteam(*m, r)
		row["title"] = r.Title
		row["remoteUpdated"] = r.TimeUpdated
		row["remoteResult"] = r.Result
		row["size"] = r.FileSize
		row["status"] = st.Status
		row["exact"] = st.Exact
		if !st.Local.IsZero() {
			row["localUpdated"] = st.Local
		}
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool {
		ai, _ := out[i]["name"].(string)
		aj, _ := out[j]["name"].(string)
		return strings.ToLower(ai) < strings.ToLower(aj)
	})
	return out
}

// modsAuto answers GET /api/mods/auto: what the automatic mod check is doing.
func (h *handlers) modsAuto(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, h.app.Server.ModCheckStatus())
}

// modsAutoCheck runs it now (POST /api/mods/auto/check).
func (h *handlers) modsAutoCheck(w http.ResponseWriter, r *http.Request) {
	h.app.Server.CheckModsNow()
	writeJSON(w, h.app.Server.ModCheckStatus())
}
