// Copyright (c) 2026 Aristarh Ucolov.
package types

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// XML does not care about attribute order, and mod installers write
// type-before-name. Requiring name-first made those entries invisible: the
// validator skipped them and the Moded page flagged a registered file as
// unregistered.
func TestListEconomyCEIgnoresAttributeOrder(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "cfgeconomycore.xml")
	os.WriteFile(p, []byte(`<economycore>
  <ce folder="moded_types">
    <file name="a.xml" type="types" />
    <file type="types" name="b.xml" />
    <file type="types" name="c.xml"></file>
  </ce>
</economycore>`), 0o644)

	refs, err := ListEconomyCE(p)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range refs {
		got[r.Name] = r.Type
	}
	for _, n := range []string{"a.xml", "b.xml", "c.xml"} {
		if got[n] != "types" {
			t.Errorf("%s: type = %q, want \"types\" (refs=%+v)", n, got[n], refs)
		}
	}
}

// Against `<file …></file>` the old pattern matched only the opening tag and
// left an orphan `</file>`, making the file malformed.
func TestUnregisterHandlesBothFormsAndOrders(t *testing.T) {
	for _, entry := range []string{
		`<file name="x.xml" type="types" />`,
		`<file type="types" name="x.xml" />`,
		`<file type="types" name="x.xml"></file>`,
	} {
		dir := t.TempDir()
		p := filepath.Join(dir, "cfgeconomycore.xml")
		src := `<economycore>
  <ce folder="moded_types">
    ` + entry + `
    <file name="keep.xml" type="types" />
  </ce>
</economycore>`
		os.WriteFile(p, []byte(src), 0o644)

		ok, err := UnregisterModedFile(p, "x.xml")
		if err != nil || !ok {
			t.Fatalf("%s: ok=%v err=%v", entry, ok, err)
		}
		out, _ := os.ReadFile(p)
		s := string(out)
		if strings.Contains(s, "x.xml") {
			t.Errorf("%s: entry not removed:\n%s", entry, s)
		}
		if strings.Contains(s, "</file>") {
			t.Errorf("%s: orphan </file> left behind:\n%s", entry, s)
		}
		if !strings.Contains(s, "keep.xml") {
			t.Errorf("%s: removed the wrong entry:\n%s", entry, s)
		}
	}
}

// A commented-out <file> line is not a registration.
func TestRegisterCEFilesIgnoresCommentedEntries(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cfgeconomycore.xml")
	src := `<economycore>
    <ce folder="dzm_vehicles">
        <!-- <file name="events.xml" type="events" /> -->
    </ce>
</economycore>
`
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RegisterCEFiles(p, "dzm_vehicles", [][2]string{{"events.xml", "events"}, {"types.xml", "types"}}); err != nil {
		t.Fatal(err)
	}
	refs, err := ListEconomyCE(p)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, r := range refs {
		got[r.Name+"/"+r.Type] = true
	}
	if !got["events.xml/events"] || !got["types.xml/types"] {
		t.Fatalf("registrations = %v", refs)
	}
}

// A block switched off with <!-- --> is not read by the server: its files are
// not listed, and registering one of them adds a live entry.
func TestCommentedOutBlockIsNotRegistered(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cfgeconomycore.xml")
	src := "<economycore>\r\n    <!-- <ce folder=\"moded_types\">\r\n        <file name=\"guns.xml\" type=\"types\" />\r\n    </ce> -->\r\n" +
		"    <ce folder=\"other\">\r\n        <file name=\"a.xml\" type=\"types\" />\r\n        <!--<file name=\"b.xml\" type=\"types\" />-->\r\n    </ce>\r\n</economycore>\r\n"
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	refs, err := ListEconomyCE(p)
	if err != nil || len(refs) != 1 || refs[0].Name != "a.xml" {
		t.Fatalf("listed %v (%v), want only a.xml", refs, err)
	}
	if err := RegisterModedFile(p, "guns.xml", "types"); err != nil {
		t.Fatal(err)
	}
	if reg, err := RegisteredInModed(p); err != nil || !reg["guns.xml"] {
		t.Fatalf("registered: %v %v", reg, err)
	}
	if done, err := UnregisterModedFile(p, "guns.xml"); err != nil || !done {
		t.Fatalf("unregister: %v %v", done, err)
	}
	out, _ := os.ReadFile(p)
	if reg, _ := RegisteredInModed(p); reg["guns.xml"] || !strings.Contains(string(out), "<!-- <ce folder=\"moded_types\">") {
		t.Fatalf("after unregistering:\n%s", out)
	}
}

// A file name with "&" is written escaped (a raw "&" makes the whole file
// unreadable to a strict XML reader), read back as the file it names, not
// registered twice, and can be unregistered.
func TestRegisterModedFileEscapesTheName(t *testing.T) {
	eco := filepath.Join(t.TempDir(), "cfgeconomycore.xml")
	if err := os.WriteFile(eco, []byte("<economycore>\n</economycore>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := RegisterModedFile(eco, "Guns & Ammo.xml", "types"); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := os.ReadFile(eco)
	if !strings.Contains(string(data), `name="Guns &amp; Ammo.xml"`) || strings.Count(string(data), "<file ") != 1 {
		t.Fatalf("cfgeconomycore.xml:\n%s", data)
	}
	if reg, err := RegisteredInModed(eco); err != nil || !reg["guns & ammo.xml"] {
		t.Fatalf("read back as %v %v", reg, err)
	}
	if done, err := UnregisterModedFile(eco, "Guns & Ammo.xml"); err != nil || !done {
		t.Fatalf("unregister: %v %v", done, err)
	}
	if got := SafeModedName(`C:\mods\@Weapons & "Gear"\types<1>.xml`); got != "types_1_.xml" {
		t.Fatalf("SafeModedName: %q", got)
	}
	if got := SafeModedName("Weapons_&_Gear_types.xml"); got != "Weapons___Gear_types.xml" {
		t.Fatalf("SafeModedName: %q", got)
	}
}
