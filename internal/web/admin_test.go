// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"net/http/httptest"
	"strings"
	"testing"

	"dayzmanager/internal/app"
	"dayzmanager/internal/config"
	"dayzmanager/internal/players"
)

func TestAdminChatJournal(t *testing.T) {
	got := parseAdminChat("2027-01-02 14:05:09\t76561198000000001\tKestrel\tgive Apple 5\t\t5/0\r\n" +
		"2027-01-02 14:05:20\t76561198000000001\tKestrel\tKill Nobody\tnoplayer\tNobody\r\nhalf a li")
	if len(got) != 2 || got[0].Op != "give" || !got[0].OK || got[0].At == 0 || !got[0].Chat {
		t.Fatalf("%+v", got)
	}
	if got[1].OK || got[1].Op != "kill" || got[1].Code != "noplayer" {
		t.Fatalf("%+v", got[1])
	}
}

// Only the switch waits for a restart, not a change of the admins.
func TestAdminPending(t *testing.T) {
	on := config.Manager{Admin: &config.AdminPanel{Enabled: true}}
	more := config.Manager{Admin: &config.AdminPanel{Enabled: true, Chat: true, Admins: []config.AdminUser{{ID: "76561198000000001"}}}}
	if got := pendingGame(launchSettings(on), more); len(got) != 0 {
		t.Fatalf("waits: %v", got)
	}
	if got := pendingGame(launchSettings(config.Manager{}), on); len(got) != 1 || got[0] != "admin" {
		t.Fatalf("does not wait: %v", got)
	}
	if ad := launchSettings(more).Admin; len(ad.Admins) != 0 {
		t.Fatal("the admins' IDs are in the run file")
	}
}

func TestExactPlots(t *testing.T) {
	old := []livePlot{{LivePos: players.LivePos{Key: "a", X: 1, Z: 2, AgeSec: 200, Trail: [][2]float64{{0, 0}}}}, {LivePos: players.LivePos{Key: "gone"}}}
	got := exactPlots(old, &app.AdminLive{Players: []app.AdminPlayer{{ID: "a", X: 5, Z: 6}, {ID: "b", X: 7}}}, 1)
	if len(got) != 2 || got[0].X != 5 || len(got[0].Trail) != 2 || !got[1].Online {
		t.Fatalf("%+v", got)
	}
}

func TestAdminCmdNeedsGame(t *testing.T) {
	h, _, _ := vehicleFixture(t)
	for body, want := range map[string]int{`{"op":"heal","uids":["x"]}`: 409, `{"op":"reload"}`: 400, `{"op":"format"}`: 400} {
		rec := httptest.NewRecorder()
		h.adminCmd(rec, httptest.NewRequest("POST", "/api/admin/cmd", strings.NewReader(body)))
		if rec.Code != want {
			t.Errorf("%s: %d, want %d", body, rec.Code, want)
		}
	}
	rec := httptest.NewRecorder()
	h.adminSave(rec, httptest.NewRequest("POST", "/api/admin/save", strings.NewReader(`{"enabled":true,"admins":[{"id":"123"}]}`)))
	if rec.Code != 400 || h.app.Cfg().Admin != nil {
		t.Errorf("a bad Steam ID was saved: %d", rec.Code)
	}
}
