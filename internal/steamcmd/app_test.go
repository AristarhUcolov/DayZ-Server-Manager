// Copyright (c) 2026 Aristarh Ucolov.
package steamcmd

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseAppUpdate(t *testing.T) {
	cases := []struct {
		name, out    string
		ok, upToDate bool
		reason       string
	}{
		{"installed", "Update state (0x61) downloading, progress: 99.91 (2691000000 / 2691417091)\nSuccess! App '223350' fully installed.\n", true, false, ""},
		{"up to date", "Success! App '223350' already up to date.\n", true, true, ""},
		{"no subscription", "ERROR! Failed to install app '223350' (No subscription)\n", false, false, "nosub"},
		{"disk", "ERROR! Failed to install app '223350' (Disk write failure)\n", false, false, "disk"},
		{"state", "Error! App '223350' state is 0x602 after update job.\n", false, false, "state"},
		{"nothing", "Unloading Steam API...OK\n", false, false, "unknown"},
		{"another app", "Success! App '1042420' fully installed.\n", false, false, "unknown"},
		{"coloured", "\x1b[0mSuccess! App '223350' fully installed.\x1b[0m\r\n", true, false, ""},
	}
	for _, c := range cases {
		r := ParseAppUpdate(c.out, "223350")
		if r.OK != c.ok || r.UpToDate != c.upToDate || r.Reason != c.reason {
			t.Errorf("%s: %+v, want ok=%v upToDate=%v reason=%q", c.name, r, c.ok, c.upToDate, c.reason)
		}
	}
}

func TestParseAppProgress(t *testing.T) {
	lines := []string{
		"Update state (0x5) verifying install, progress: 12.50 (125 / 1000)",
		"some other line",
		"Update state (0x61) downloading, progress: 45.67 (456700 / 1000000)",
		"Update state (0x81) verifying update, progress: 3.00 (30 / 1000)",
		"Success! App '223350' fully installed.",
	}
	p, ok := ParseAppProgress(lines)
	if !ok || p.Phase != "verifying update" || p.Percent != 3 || p.Done != 30 || p.Total != 1000 {
		t.Fatalf("got %+v %v", p, ok)
	}
	if _, ok := ParseAppProgress([]string{"Logging in user 'x' to Steam Public...OK"}); ok {
		t.Fatal("a line without progress")
	}
}

// What app_info_print shows: SteamCMD's own lines around the app's block.
const appInfoOut = `Connecting anonymously to Steam Public...OK
Waiting for client config...OK
Waiting for user info...OK
AppID : 223350, change number : 27123456/0, last change : Mon Nov 30 12:00:00 2026
"223350"
{
	"common"
	{
		"name"		"DayZ Server"
		"type"		"Tool"
	}
	"depots"
	{
		"223351"
		{
			"name"		"DayZ Server Content"
		}
		"branches"
		{
			"public"
			{
				"buildid"		"20512345"
				"timeupdated"		"1795000000"
			}
			"internal"
			{
				"buildid"		"20599999"
				"pwdrequired"		"1"
			}
		}
	}
}
Unloading Steam API...OK
`

func TestParseAppInfo(t *testing.T) {
	b, ok := ParseAppInfo(appInfoOut, "223350")
	if !ok || b.Build != "20512345" || b.Time.Unix() != 1795000000 {
		t.Fatalf("got %+v %v", b, ok)
	}
	if _, ok := ParseAppInfo(appInfoOut, "1042420"); ok {
		t.Fatal("another app's block")
	}
	if _, ok := ParseAppInfo("No app info for AppID 223350 found\n", "223350"); ok {
		t.Fatal("no block at all")
	}
}

func TestInstalledApp(t *testing.T) {
	dir := t.TempDir()
	if _, ok := InstalledApp(dir, ServerApp); ok {
		t.Fatal("no manifest yet")
	}
	acf := "\"AppState\"\n{\n\t\"appid\"\t\t\"223350\"\n\t\"StateFlags\"\t\t\"4\"\n\t\"LastUpdated\"\t\t\"1795000100\"\n\t\"buildid\"\t\t\"20512345\"\n}\n"
	if err := os.MkdirAll(filepath.Join(dir, "steamapps"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ManifestPath(dir, ServerApp), []byte(acf), 0o644); err != nil {
		t.Fatal(err)
	}
	b, ok := InstalledApp(dir, ServerApp)
	if !ok || b.Build != "20512345" || !b.Complete || !b.Time.Equal(time.Unix(1795000100, 0)) {
		t.Fatalf("got %+v %v", b, ok)
	}
	// A download cut short: another state.
	acf2 := "\"AppState\"\n{\n\t\"StateFlags\"\t\t\"6\"\n\t\"buildid\"\t\t\"20512345\"\n}\n"
	_ = os.WriteFile(ManifestPath(dir, ServerApp), []byte(acf2), 0o644)
	if b, ok := InstalledApp(dir, ServerApp); !ok || b.Complete {
		t.Fatalf("incomplete: %+v %v", b, ok)
	}
}

func TestValidApp(t *testing.T) {
	for _, a := range []string{"223350", "1042420"} {
		if !ValidApp(a) {
			t.Errorf("%s refused", a)
		}
	}
	for _, a := range []string{"", "22 3350", "+quit", "223350;", "abc"} {
		if ValidApp(a) {
			t.Errorf("%q accepted", a)
		}
	}
}
