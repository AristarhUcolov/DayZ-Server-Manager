// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"fmt"
	"strconv"
	"time"

	"dayzmanager/internal/app"
)

// scene is what the main page's picture shows: the map, the clock in the game
// and the weather over it, as far as the panel knows them.
type scene struct {
	Map   string    `json:"map"`
	Name  string    `json:"name"`           // the map's
	Host  string    `json:"host,omitempty"` // the server's name in the list
	Slots int       `json:"slots,omitempty"`
	Clock string    `json:"clock,omitempty"` // "14:26", the server runs
	Date  string    `json:"date"`            // in the game: how long its day is
	Queue int       `json:"queue,omitempty"`
	Sky   *sceneSky `json:"sky,omitempty"` // with the Admin panel only
}

type sceneSky struct {
	Overcast float64 `json:"overcast"`
	Fog      float64 `json:"fog"`
	Rain     float64 `json:"rain"`
	Snow     float64 `json:"snow"`
	Wind     float64 `json:"wind"`
}

// currentScene gathers it. The game itself knows best (the Admin panel's
// scripts: the weather and the minute); the answer the server browser gets
// carries the clock as well.
func (h *handlers) currentScene() scene {
	m := h.currentMap()
	v := h.serverCfgValues("hostname", "serverTime", "maxPlayers")
	sc := scene{Map: m.Key, Name: m.Name, Host: v[0], Date: gameDate(v[1], time.Now())}
	sc.Slots, _ = strconv.Atoi(v[2])
	if !h.app.ServerIsRunning() {
		return sc
	}
	if q := h.app.Query(); q.OK && q.Info != nil {
		sc.Clock, sc.Queue = q.Info.Clock, q.Info.Queue
		if q.Info.Name != "" {
			sc.Host = q.Info.Name
		}
		if q.Info.MaxPlayers > 0 {
			sc.Slots = q.Info.MaxPlayers
		}
	}
	if h.adminSettings().Enabled {
		if lv, age, err := h.app.ReadAdminLive(); err == nil && age < app.AdminFresh && lv.Year > 0 {
			sc.Clock = fmt.Sprintf("%02d:%02d", lv.Hour, lv.Minute)
			sc.Date = fmt.Sprintf("%04d-%02d-%02d", lv.Year, lv.Month, lv.Day)
			sc.Sky = &sceneSky{Overcast: lv.Overcast, Fog: lv.Fog, Rain: lv.Rain, Snow: lv.Snow, Wind: lv.Wind}
		}
	}
	return sc
}

// gameDate is the date the game starts on: serverTime of serverDZ.cfg
// ("2027/6/15/8/0"), or the computer's own ("SystemTime").
func gameDate(serverTime string, now time.Time) string {
	var y, m, d, hh, mm int
	if n, _ := fmt.Sscanf(serverTime, "%d/%d/%d/%d/%d", &y, &m, &d, &hh, &mm); n >= 3 && y > 0 && m >= 1 && m <= 12 && d >= 1 && d <= 31 {
		return fmt.Sprintf("%04d-%02d-%02d", y, m, d)
	}
	return now.Format("2006-01-02")
}
