// Copyright (c) 2026 Aristarh Ucolov.
package steamcmd

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseLogin(t *testing.T) {
	cases := []struct {
		name, out string
		ok        bool
		need, why string
		mobile    bool
	}{
		{"ok", "Logging in user 'bob' [U:1:12345] to Steam Public...OK\nWaiting for client config...OK\nWaiting for user info...OK\n", true, "", "", false},
		{"password", "Logging in user 'bob' to Steam Public...FAILED (Invalid Password)\n", false, "", "password", false},
		{"guard", "Logging in user 'bob' to Steam Public...\nThis computer has not been authenticated for your account using Steam Guard.\nPlease check your email for the message from Steam, and enter the Steam Guard\n code from that message.\nSteam Guard code:FAILED (Account Logon Denied)\n", false, "guard", "", false},
		{"2fa", "Logging in user 'bob' to Steam Public...\nEnter the current code from your Steam Guard Mobile Authenticator app\nTwo-factor code:FAILED (Account Login Denied Need Two Factor)\n", false, "2fa", "", false},
		{"bad 2fa code", "Logging in user 'bob' to Steam Public...FAILED (Two-factor code mismatch)\n", false, "2fa", "badcode", false},
		{"bad mail code", "Logging in user 'bob' to Steam Public...FAILED (Invalid Login Auth Code)\n", false, "guard", "badcode", false},
		{"mobile ok", "Logging in user 'bob' [U:1:1] to Steam Public...\nPlease confirm the login in the Steam Mobile app on your phone.\n\nWaiting for confirmation...\nWaiting for confirmation...OK\nWaiting for user info...OK\n", true, "", "", true},
		{"rate limit", "Logging in user 'bob' to Steam Public...FAILED (Rate Limit Exceeded)\n", false, "", "ratelimit", false},
		{"no cache", "Logging in user 'bob' to Steam Public...\nCached credentials not found.\nFAILED (No cached credentials and @NoPromptForPassword is set)\n", false, "", "nocache", false},
		// Debian 13: SteamCMD colours its output even into a pipe, and a
		// working saved login says "cached credentials" — it was taken for
		// a missing one.
		{"linux colours, cached ok", "\x1b[0mLogging in using cached credentials.\r\n\x1b[0mLogging in user 'bob' [U:1:1] to Steam Public...\x1b[0mOK\r\n\x1b[1m\x1b[0mWaiting for client config...\x1b[0mOK\r\nWaiting for user info...\x1b[0mOK\n", true, "", "", false},
		{"cached ok", "Logging in using cached credentials.\nLogging in user 'bob' to Steam Public...OK\nWaiting for user info...OK\n", true, "", "", false},
		// One mod that failed to download is no failed login.
		{"download failure", "Logging in user 'bob' to Steam Public...OK\nWaiting for user info...OK\nERROR! Download item 123 failed (Failure).\n", true, "", "", false},
	}
	for _, c := range cases {
		r := ParseLogin(c.out)
		if r.OK != c.ok || r.Need != c.need || r.Reason != c.why || r.Mobile != c.mobile {
			t.Errorf("%s: got %+v", c.name, r)
		}
	}
}

func TestParseDownloads(t *testing.T) {
	out := `Downloading item 1559212036 ...
Success. Downloaded item 1559212036 to "C:\steamcmd\steamapps\workshop\content\221100\1559212036" (412345678 bytes)
Downloading item 2116151222 ...
ERROR! Download item 2116151222 failed (Access Denied).
ERROR! Timeout downloading item 2545327648
`
	res := ParseDownloads(out, []string{"1559212036", "2116151222", "2545327648", "1"})
	if !res[0].OK || res[0].Bytes != 412345678 || res[0].Path == "" {
		t.Errorf("success: %+v", res[0])
	}
	if res[1].OK || res[1].Error != "Access Denied" {
		t.Errorf("failure: %+v", res[1])
	}
	if res[2].Error != "Timeout" || res[3].Error != "no result" {
		t.Errorf("timeout / missing: %+v %+v", res[2], res[3])
	}
}

// Archive entries cannot escape the install folder.
func TestUnzipStaysInside(t *testing.T) {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, _ := zw.Create("steamcmd.exe")
	w.Write([]byte("MZ"))
	w, _ = zw.Create("../evil.txt")
	w.Write([]byte("x"))
	zw.Close()
	dir := t.TempDir()
	if err := unzip(b.Bytes(), filepath.Join(dir, "steamcmd")); err == nil {
		t.Fatal("an entry outside the folder was accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, "evil.txt")); err == nil {
		t.Fatal("evil.txt was written outside")
	}
}

func TestSavedLogin(t *testing.T) {
	cfg := `"InstallConfigStore"
{
	"Software"
	{
		"valve"
		{
			"Steam"
			{
				"CellID"		"14"
				"Accounts"
				{
					"MyAdmin"
					{
						"SteamID"		"76561190000000000"
					}
				}
				"ConnectCache"
				{
					"2fa3b2c41"		"0200000011aa"
				}
			}
		}
	}
}`
	if !savedLoginIn(cfg, "myadmin", false) {
		t.Fatal("the account with a login token must count as signed in (names match case-insensitively)")
	}
	if savedLoginIn(cfg, "someoneelse", false) {
		t.Fatal("another account has no saved login")
	}
	noToken := strings.Replace(cfg, `"2fa3b2c41"		"0200000011aa"`, "", 1)
	if savedLoginIn(noToken, "myadmin", false) {
		t.Fatal("no login token: the password is needed")
	}
	if !savedLoginIn(noToken, "myadmin", true) {
		t.Fatal("an ssfn sentry file is the older SteamCMD's saved login")
	}

	dir := t.TempDir()
	tool := New(dir)
	if tool.SavedLogin("myadmin") {
		t.Fatal("no SteamCMD, no saved login")
	}
	exe := tool.Exe()
	if err := os.WriteFile(exe, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config", "config.vdf"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if !tool.SavedLogin("MyAdmin") {
		t.Fatal("SavedLogin must read SteamCMD's config.vdf")
	}
}

func TestNeeds32bitPerLine(t *testing.T) {
	// A normal Linux run: the two words on different lines are no failure.
	normal := "Redirecting stderr to '/srv/steamcmd/linux32/steamcmd.log'\n" +
		"dlmopen steamservice.so failed: steamservice.so: cannot open shared object file: No such file or directory\n"
	if needs32bit(normal) {
		t.Fatal("a normal run taken for missing 32-bit libraries")
	}
	if !needs32bit("steamcmd.sh: line 39: /srv/steamcmd/linux32/steamcmd: No such file or directory") {
		t.Fatal("missing loader not seen")
	}
}

func TestCleanOutputAndLibs(t *testing.T) {
	in := "\x1b]0;steamcmd\x07\x1b[1;32mSuccess.\x1b[0m Downloaded item 7 to \"/x/7\" (5 bytes)\rprogress\r\n"
	got := CleanOutput(in)
	if strings.Contains(got, "\x1b") || strings.Contains(got, "\r") {
		t.Fatalf("escapes left: %q", got)
	}
	r := ParseDownloads(in, []string{"7"})
	if !r[0].OK || r[0].Bytes != 5 {
		t.Fatalf("a coloured download line: %+v", r)
	}
	if !needs32bit("/srv/steamcmd/steamcmd.sh: line 39: /srv/steamcmd/linux32/steamcmd: No such file or directory") ||
		!needs32bit("steamcmd: error while loading shared libraries: libstdc++.so.6: cannot open shared object file") ||
		needs32bit("Steam>Loading Steam API...OK") {
		t.Fatal("needs32bit")
	}
}
