// Copyright (c) 2026 Aristarh Ucolov.
package validator

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// A mod linked into the server's folder (the DayZ Launcher's and many admins'
// way) is read like a copied one.
func TestEventsOfALinkedMod(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "steam", "221100", "123")
	if err := os.MkdirAll(filepath.Join(real, "extras"), 0o755); err != nil {
		t.Fatal(err)
	}
	ev := filepath.Join(real, "extras", "events.xml")
	if err := os.WriteFile(ev, []byte("<events>\n\t<event name=\"StaticModCrash\">\n\t</event>\n</events>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := filepath.Join(dir, "srv")
	if err := os.MkdirAll(srv, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(srv, "@Linked")
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, real).CombinedOutput(); err != nil {
			t.Skipf("mklink: %v %s", err, out)
		}
	} else if err := os.Symlink(real, link); err != nil {
		t.Skip(err)
	}
	got := modEventFiles(Options{ServerDir: srv, Mods: []string{"@Linked"}})
	if got["StaticModCrash"] == "" && got["staticmodcrash"] == "" {
		t.Fatalf("the events of a linked mod are not found: %v", got)
	}
}
