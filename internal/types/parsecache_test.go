// Copyright (c) 2026 Aristarh Ucolov.
package types

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A parsed file comes from the cache until it changes; every caller gets its
// own copy to change.
func TestTypesParseCache(t *testing.T) {
	p := filepath.Join(t.TempDir(), "types.xml")
	write := func(nominal string) {
		body := `<types><type name="Apple"><nominal>` + nominal + `</nominal><usage name="Town"/></type></types>`
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("10")
	a, err := Load(p)
	if err != nil || *a.Types[0].Nominal != 10 {
		t.Fatalf("first load: %v", err)
	}
	*a.Types[0].Nominal = 99
	a.Types[0].Usages[0].Name = "Changed"
	b, _ := Load(p)
	if *b.Types[0].Nominal != 10 || b.Types[0].Usages[0].Name != "Town" {
		t.Fatal("a caller's change reached the cache")
	}
	time.Sleep(20 * time.Millisecond)
	write("25") // another size, another time
	c, _ := Load(p)
	if *c.Types[0].Nominal != 25 {
		t.Fatalf("changed file not read again: %d", *c.Types[0].Nominal)
	}
	if _, err := Load(filepath.Join(t.TempDir(), "missing.xml")); err == nil {
		t.Fatal("a missing file loaded")
	}
}
