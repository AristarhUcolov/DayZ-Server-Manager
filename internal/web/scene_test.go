// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGameDate(t *testing.T) {
	now := time.Date(2027, 1, 2, 13, 0, 0, 0, time.UTC)
	for in, want := range map[string]string{
		"2027/6/15/8/0": "2027-06-15",
		"2011/12/1/0/0": "2011-12-01",
		"2027/6/15":     "2027-06-15",
		"SystemTime":    "2027-01-02",
		"":              "2027-01-02",
		"2027/13/1/8/0": "2027-01-02", // no such month
		"2027/6/0/8/0":  "2027-01-02",
		"noon":          "2027-01-02",
	} {
		if got := gameDate(in, now); got != want {
			t.Errorf("gameDate(%q) = %s, want %s", in, got, want)
		}
	}
}

// With the server down the picture still knows the map, the name and the
// season of the game; there is no clock and no weather to show.
func TestSceneOfAStoppedServer(t *testing.T) {
	h, dir := testHandlers(t)
	cfg := "hostname = \"Northern Lights\";\r\nmaxPlayers = 48;\r\nserverTime = \"2027/6/15/8/0\";\r\nclass Missions\r\n{\r\n\tclass DayZ\r\n\t{\r\n\t\ttemplate=\"dayzOffline.enoch\";\r\n\t};\r\n};\r\n"
	if err := os.WriteFile(filepath.Join(dir, "serverDZ.cfg"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	sc := h.currentScene()
	if sc.Map != "livonia" || sc.Name != "Livonia" || sc.Host != "Northern Lights" || sc.Slots != 48 || sc.Date != "2027-06-15" {
		t.Errorf("scene = %+v", sc)
	}
	if sc.Clock != "" || sc.Sky != nil || sc.Queue != 0 {
		t.Errorf("a stopped server has no clock, sky or queue: %+v", sc)
	}
}
