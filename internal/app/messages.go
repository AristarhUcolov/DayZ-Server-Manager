// Copyright (c) 2026 Aristarh Ucolov.
package app

import (
	"path/filepath"
	"time"

	"dayzmanager/internal/config"
	dztypes "dayzmanager/internal/types"
)

// messagesShutdownMinutes is the restart countdown of the mission's
// messages.xml — the minutes after its start at which the server shuts itself
// down — or 0 when there is none.
func (a *App) messagesShutdownMinutes() int {
	sc, err := config.LoadServerCfg(filepath.Join(a.ServerDir, a.Cfg().ServerCfg))
	if err != nil {
		return 0
	}
	tmpl := sc.MissionTemplate()
	if tmpl == "" {
		return 0
	}
	doc, err := dztypes.LoadMessages(filepath.Join(dztypes.MissionDir(a.ServerDir, tmpl), "db", "messages.xml"))
	if err != nil {
		return 0
	}
	return doc.ShutdownDeadline()
}

// plannedExit: the server stopped on its own when the countdown of
// messages.xml was due to end. The countdown starts once the mission has
// loaded — a few minutes after the process — so the window reaches past it.
func plannedExit(uptime time.Duration, deadlineMin int) bool {
	if deadlineMin <= 0 {
		return false
	}
	d := time.Duration(deadlineMin) * time.Minute
	return uptime >= d-time.Minute && uptime <= d+20*time.Minute
}
