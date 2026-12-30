// Copyright (c) 2026 Aristarh Ucolov.
package util

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMatchInBracketFolder: server folders are often named "[RU] …".
func TestMatchInBracketFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "[RU] Chernarus")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"mapgroupcluster.xml", "mapgroupcluster01.xml", "mapgrouppos.xml"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := Match(dir, "mapgroupcluster*.xml")
	if len(got) != 2 || filepath.Base(got[0]) != "mapgroupcluster.xml" || filepath.Dir(got[1]) != dir {
		t.Fatalf("Match = %v", got)
	}
	if got := Match(filepath.Join(dir, "none"), "*"); got != nil {
		t.Fatalf("a missing folder gave %v", got)
	}
}
