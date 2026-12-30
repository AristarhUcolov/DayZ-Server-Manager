// Copyright (c) 2026 Aristarh Ucolov.
package web

// The daily summary for Discord: once a day, at the hour set, the last 24
// hours in one message — the most players online at once, how many played
// and how many were new, the kills and who made the most, and how much of the
// day the server was up.

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"dayzmanager/internal/util"
)

// dailySummaryLoop posts the summary at the set hour, once a day (a restart
// of the panel in that hour does not post it twice).
func (h *handlers) dailySummaryLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
		cfg := h.app.Cfg()
		now := time.Now()
		if !cfg.DiscordEnabled || now.Hour() != cfg.DiscordDailyHour || cfg.DiscordEvents["daily"] != true {
			continue
		}
		mark := filepath.Join(h.app.ManagerDir, "discord-daily.txt")
		today := now.Format("2006-01-02")
		if data, err := util.ReadFile(mark); err == nil && strings.TrimSpace(string(data)) == today {
			continue
		}
		_ = util.WriteFile(mark, []byte(today), 0o644)
		h.app.Notify("daily", h.dailySummary(now))
	}
}

// dailySummary is the detail of the "daily" event for the 24 hours before
// now: peak|max|players|new|kills|top killer|their kills|uptime %.
func (h *handlers) dailySummary(now time.Time) string {
	since := now.Add(-24 * time.Hour)
	peak, samples, up := -1, 0, 0
	h.metrics.mu.Lock()
	for _, s := range h.metrics.samples {
		if s.T < since.Unix() {
			continue
		}
		samples++
		if s.Running {
			up++
		}
		if s.Players != nil && *s.Players > peak {
			peak = *s.Players
		}
	}
	h.metrics.mu.Unlock()
	maxPlayers := 0
	if q := h.app.Query(); q.OK && q.Info != nil {
		maxPlayers = q.Info.MaxPlayers
	}
	list, kills := h.playersDB().Snapshot(2000)
	played, fresh := 0, 0
	for _, p := range list {
		if t, err := time.Parse(time.RFC3339, p.LastSeen); err == nil && t.After(since) {
			played++
			if f, err := time.Parse(time.RFC3339, p.FirstSeen); err == nil && f.After(since) {
				fresh++
			}
		}
	}
	nKills := 0
	by := map[string]int{}
	for _, k := range kills {
		if t, err := time.Parse(time.RFC3339, k.At); err != nil || t.Before(since) || k.Killer == "" {
			continue
		}
		nKills++
		by[k.Killer]++
	}
	top, topN := "", 0
	for name, n := range by {
		if n > topN || (n == topN && strings.ToLower(name) < strings.ToLower(top)) {
			top, topN = name, n
		}
	}
	f := []string{"", strconv.Itoa(maxPlayers), strconv.Itoa(played), strconv.Itoa(fresh), strconv.Itoa(nKills), top, "", ""}
	if peak >= 0 {
		f[0] = strconv.Itoa(peak)
	}
	if topN > 0 {
		f[6] = strconv.Itoa(topN)
	}
	if samples > 0 {
		f[7] = strconv.Itoa(up * 100 / samples)
	}
	return strings.Join(f, "\x1f")
}
