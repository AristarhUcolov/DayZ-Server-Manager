// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"reflect"
	"testing"

	"dayzmanager/internal/config"
)

// A settings save carries only what changed: a field left out keeps its value,
// and a list or map that is sent replaces the old one whole. json.Unmarshal
// alone would write the new rows over the old ones and leave the weekdays of a
// removed announcement on the row that took its place.
func TestSettingsSaveReplacesLists(t *testing.T) {
	c := &config.Manager{
		ServerName:           "Kept",
		ScheduledRestarts:    []string{"04:00", "16:00"},
		ScheduledRestartDays: map[string][]int{"04:00": {1, 2}, "16:00": {5}},
		ScheduledAnnouncements: []config.ScheduledAnnouncement{
			{Time: "10:00", Message: "one", Days: []int{1}},
			{Time: "11:00", Message: "two"},
		},
		Mods: []string{"@CF", "@Tools"},
	}
	body := `{"scheduledRestarts":["16:00"],"scheduledRestartDays":{"16:00":[6],"04:00":[1]},"scheduledAnnouncements":[{"time":"11:00","message":"two"}]}`
	if err := decodeOver([]byte(body), c); err != nil {
		t.Fatal(err)
	}
	if err := normalizeConfig(c); err != nil {
		t.Fatal(err)
	}
	if c.ServerName != "Kept" || !reflect.DeepEqual(c.Mods, []string{"@CF", "@Tools"}) {
		t.Fatalf("a field that was not sent changed: %q %v", c.ServerName, c.Mods)
	}
	if len(c.ScheduledAnnouncements) != 1 || c.ScheduledAnnouncements[0].Message != "two" || len(c.ScheduledAnnouncements[0].Days) != 0 {
		t.Fatalf("announcements: %+v", c.ScheduledAnnouncements)
	}
	if want := map[string][]int{"16:00": {6}}; !reflect.DeepEqual(c.ScheduledRestartDays, want) {
		t.Fatalf("weekdays: %v, want %v", c.ScheduledRestartDays, want)
	}
	if err := decodeOver([]byte(`{"mods":null}`), c); err != nil || c.Mods != nil {
		t.Fatalf("an emptied list: %v %v", err, c.Mods)
	}
	if err := decodeOver([]byte(`[]`), c); err == nil {
		t.Fatal("a list is no settings object")
	}
}
