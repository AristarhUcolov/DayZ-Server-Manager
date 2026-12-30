// Copyright (c) 2026 Aristarh Ucolov.
package util

import (
	"os"
	"path/filepath"
	"testing"
)

// Two writes of a file within a second: the copy of it as it was before both
// stays.
func TestBackupsOfOneSecond(t *testing.T) {
	p := filepath.Join(t.TempDir(), "types.xml")
	for _, text := range []string{"first", "second", "third"} {
		if err := BackupBeforeWrite(p); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	baks, _ := filepath.Glob(p + ".bak.*")
	if len(baks) != 2 {
		t.Fatalf("%d backups, want 2", len(baks))
	}
	for i, want := range []string{"first", "second"} {
		if data, _ := os.ReadFile(baks[i]); string(data) != want {
			t.Errorf("backup %d holds %q, want %q", i, data, want)
		}
	}
}
