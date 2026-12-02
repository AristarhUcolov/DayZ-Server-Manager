// Copyright (c) 2026 Aristarh Ucolov.
package types

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The zones' condition is written into the <damage> element of the item's
// block only: a tab-indented file stays tab-indented, comments and cargo stay.
func TestSpawnableDamageInPlace(t *testing.T) {
	src := "<spawnabletypes>\r\n" +
		"\t<type name=\"SCARH\">\r\n" +
		"\t\t<!-- my note -->\r\n" +
		"\t\t<damage min=\"0.1\" max=\"0.4\" />\r\n" +
		"\t\t<attachments chance=\"0.3\">\r\n" +
		"\t\t\t<item name=\"M4_Suppressor\" chance=\"1.00\" />\r\n" +
		"\t\t</attachments>\r\n" +
		"\t</type>\r\n" +
		"\t<type name=\"FAL\">\r\n" +
		"\t\t<attachments chance=\"0.5\">\r\n" +
		"\t\t\t<item name=\"Fal_OeBttstck\" chance=\"1.00\" />\r\n" +
		"\t\t</attachments>\r\n" +
		"\t</type>\r\n" +
		"\t<type name=\"Aug\"/>\r\n" +
		"</spawnabletypes>\r\n"
	p := filepath.Join(t.TempDir(), "cfgspawnabletypes.xml")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	read := func() string { b, _ := os.ReadFile(p); return string(b) }

	// An existing <damage>: only it changes (name matched in any case).
	if err := SetSpawnableDamage(p, "scarh", "0.35", "0.45"); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(src, `<damage min="0.1" max="0.4" />`, `<damage min="0.35" max="0.45"/>`, 1)
	if got := read(); got != want {
		t.Fatalf("existing damage:\n%q\nwant\n%q", got, want)
	}
	// No <damage> yet: one line after the open tag, in the file's indent.
	if err := SetSpawnableDamage(p, "FAL", "0.15", "0.55"); err != nil {
		t.Fatal(err)
	}
	want = strings.Replace(want, "\t<type name=\"FAL\">\r\n", "\t<type name=\"FAL\">\r\n\t\t<damage min=\"0.15\" max=\"0.55\"/>\r\n", 1)
	if got := read(); got != want {
		t.Fatalf("inserted damage:\n%q\nwant\n%q", got, want)
	}
	// A self-closing block is opened.
	if err := SetSpawnableDamage(p, "Aug", "0", "0.1"); err != nil {
		t.Fatal(err)
	}
	want = strings.Replace(want, "\t<type name=\"Aug\"/>\r\n", "\t<type name=\"Aug\">\r\n\t\t<damage min=\"0\" max=\"0.1\"/>\r\n\t</type>\r\n", 1)
	if got := read(); got != want {
		t.Fatalf("self-closing block:\n%q\nwant\n%q", got, want)
	}
	// A new item: its own block before the end, laid out like the others.
	if err := SetSpawnableDamage(p, "Hatchet", "0", "0"); err != nil {
		t.Fatal(err)
	}
	want = strings.Replace(want, "</spawnabletypes>", "\t<type name=\"Hatchet\">\r\n\t\t<damage min=\"0\" max=\"0\"/>\r\n\t</type>\r\n</spawnabletypes>", 1)
	if got := read(); got != want {
		t.Fatalf("new block:\n%q\nwant\n%q", got, want)
	}
	// Clearing: the element goes; a block left empty goes too.
	if err := ClearSpawnableDamage(p, "SCARH"); err != nil {
		t.Fatal(err)
	}
	if err := ClearSpawnableDamage(p, "Hatchet"); err != nil {
		t.Fatal(err)
	}
	got := read()
	if strings.Contains(got, "0.35") || !strings.Contains(got, "<!-- my note -->") || !strings.Contains(got, "M4_Suppressor") || strings.Contains(got, "Hatchet") {
		t.Fatalf("after clearing:\n%s", got)
	}
	if strings.Contains(strings.ReplaceAll(got, "\r\n", ""), "\n") {
		t.Errorf("a bare LF in a CRLF file:\n%q", got)
	}
	if _, err := LoadSpawnable(p); err != nil {
		t.Fatalf("not readable after the edits: %v", err)
	}
}
