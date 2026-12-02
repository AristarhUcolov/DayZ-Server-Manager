// Copyright (c) 2026 Aristarh Ucolov.
package types

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const globalsFixture = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<variables>
    <!-- our server: more infected -->
    <var name="ZombieMaxCount" type="0" value="1000"/>
    <var name="LootDamageMax" type="1" value="0.82"/>
    <!-- <var name="ZombieMaxCount" type="0" value="5"/> old value -->
    <var name="TimeLogin" type="0" value="15"/>
</variables>
`

// A save changes only the value attributes: comments (a commented-out var
// too), the 4-space indentation and the header stay as they were.
func TestSaveGlobalsKeepsTheFileLayout(t *testing.T) {
	p := filepath.Join(t.TempDir(), "globals.xml")
	if err := os.WriteFile(p, []byte(globalsFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := LoadGlobals(p)
	if err != nil {
		t.Fatal(err)
	}
	if !doc.SetValue("zombiemaxcount", "1500") || !doc.SetValue("LootDamageMax", "0.9") {
		t.Fatal("SetValue did not find the vars")
	}
	if err := SaveGlobals(p, doc); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(p)
	want := strings.NewReplacer(
		`<var name="ZombieMaxCount" type="0" value="1000"/>`, `<var name="ZombieMaxCount" type="0" value="1500"/>`,
		`value="0.82"`, `value="0.9"`,
	).Replace(globalsFixture)
	if string(out) != want {
		t.Errorf("file changed beyond the two values:\n%s", out)
	}
	// The commented-out var keeps its old value.
	if !strings.Contains(string(out), `<!-- <var name="ZombieMaxCount" type="0" value="5"/> old value -->`) {
		t.Error("the commented-out var was edited")
	}
}

// A layout the patch cannot follow is still saved (written whole).
func TestSaveGlobalsFallsBackOnOddQuotes(t *testing.T) {
	p := filepath.Join(t.TempDir(), "globals.xml")
	src := "<variables>\n\t<var name='TimeLogin' type='0' value='15'/>\n</variables>\n"
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := LoadGlobals(p)
	if err != nil {
		t.Fatal(err)
	}
	doc.SetValue("TimeLogin", "30")
	if err := SaveGlobals(p, doc); err != nil {
		t.Fatal(err)
	}
	doc2, err := LoadGlobals(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc2.Vars) != 1 || doc2.Vars[0].Value != "30" {
		t.Errorf("vars after save = %+v", doc2.Vars)
	}
}

// A variable the file defines twice: the edit lands on the first one (the
// one the editor shows), the second keeps its value.
func TestSaveGlobalsRepeatedName(t *testing.T) {
	p := filepath.Join(t.TempDir(), "globals.xml")
	src := "<variables>\n    <var name=\"ZombieMaxCount\" type=\"0\" value=\"1000\"/>\n    <var name=\"TimeLogin\" type=\"0\" value=\"15\"/>\n    <var name=\"ZombieMaxCount\" type=\"0\" value=\"800\"/>\n</variables>\n"
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := LoadGlobals(p)
	if err != nil {
		t.Fatal(err)
	}
	doc.SetValue("ZombieMaxCount", "1500")
	if err := SaveGlobals(p, doc); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(p)
	if want := strings.Replace(src, `value="1000"`, `value="1500"`, 1); string(out) != want {
		t.Errorf("got:\n%s", out)
	}
}
