// Copyright (c) 2026 Aristarh Ucolov.
package types

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A types.xml with the things admins really put in one: section comments and a
// commented-out entry kept for later.
const typesSample = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<types>
    <!-- ===== my mod weapons ===== -->
    <type name="MyGun">
        <nominal>6</nominal>
        <lifetime>7200</lifetime>
        <restock>0</restock>
        <min>3</min>
        <quantmin>-1</quantmin>
        <quantmax>-1</quantmax>
        <cost>100</cost>
        <flags count_in_cargo="0" count_in_hoarder="0" count_in_map="1" count_in_player="0" crafted="0" deloot="0"/>
        <category name="weapons"/>
        <usage name="Military"/>
    </type>
    <!-- disabled until the next wipe
    <type name="OldGun">
        <nominal>2</nominal>
    </type>
    -->
    <type name="Untouched">
        <nominal>1</nominal>
        <lifetime>3600</lifetime>
        <flags count_in_cargo="1" count_in_hoarder="1" count_in_map="1" count_in_player="1" crafted="1" deloot="1"/>
        <weirdFutureElement value="7"/>
    </type>
</types>
`

func writeTypes(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "types.xml")
	if err := os.WriteFile(p, []byte(typesSample), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// DedupTypesFile must keep the first live copy, drop the later ones, and never
// touch a commented-out block that merely shares the name.
func TestDedupTypesFile(t *testing.T) {
	const src = `<?xml version="1.0" encoding="UTF-8"?>
<types>
    <type name="Dup">
        <nominal>5</nominal>
    </type>
    <!-- <type name="Dup"><nominal>99</nominal></type> -->
    <type name="Keep">
        <nominal>1</nominal>
    </type>
    <type name="Dup">
        <nominal>7</nominal>
    </type>
    <type name="dup">
        <nominal>8</nominal>
    </type>
</types>
`
	p := filepath.Join(t.TempDir(), "types.xml")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	removed, err := DedupTypesFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 2 { // the second "Dup" and the case-variant "dup"
		t.Fatalf("removed %d, want 2: %v", len(removed), removed)
	}
	out, _ := os.ReadFile(p)
	s := string(out)
	// First live copy (nominal 5) kept; later ones (7, 8) gone.
	if !strings.Contains(s, "<nominal>5</nominal>") {
		t.Error("first Dup was removed")
	}
	if strings.Contains(s, "<nominal>7</nominal>") || strings.Contains(s, "<nominal>8</nominal>") {
		t.Error("a later duplicate survived")
	}
	// The commented-out block is preserved verbatim.
	if !strings.Contains(s, "<!-- <type name=\"Dup\"><nominal>99</nominal></type> -->") {
		t.Error("the commented-out block was disturbed")
	}
	if !strings.Contains(s, `<type name="Keep">`) {
		t.Error("Keep was lost")
	}
	// Idempotent: a second pass finds nothing.
	again, err := DedupTypesFile(p)
	if err != nil || len(again) != 0 {
		t.Fatalf("second pass changed %d (err %v)", len(again), err)
	}
}

// The regression this file exists for: editing one entry used to re-encode the
// whole document, deleting every comment and every commented-out <type>.
func TestSaveTypesPreservesCommentsAndUntouchedEntries(t *testing.T) {
	p := writeTypes(t)
	doc, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}

	ty := doc.Find("MyGun")
	if ty == nil {
		t.Fatal("MyGun not parsed")
	}
	twelve := 12
	ty.Nominal = &twelve
	doc.Upsert(*ty)

	if err := SaveTypes(p, doc); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(p)
	got := string(out)

	if !strings.Contains(got, "<nominal>12</nominal>") {
		t.Error("the edit was not written")
	}
	for _, want := range []string{
		"<!-- ===== my mod weapons ===== -->",
		"disabled until the next wipe",
		`<type name="OldGun">`, // the commented-out entry, still inside its comment
		// An entry nobody touched must be byte-identical, including an element
		// this struct does not model.
		`<weirdFutureElement value="7"/>`,
		`<flags count_in_cargo="1" count_in_hoarder="1" count_in_map="1" count_in_player="1" crafted="1" deloot="1"/>`,
		`standalone="yes"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("lost %q\n---\n%s", want, got)
		}
	}
	// The commented-out OldGun must not have become a live entry.
	doc2, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if doc2.Find("OldGun") != nil {
		t.Error("a commented-out entry became live")
	}
	if len(doc2.Types) != 2 {
		t.Errorf("types = %d, want 2", len(doc2.Types))
	}
}

func TestSaveTypesRemovesAndAppends(t *testing.T) {
	p := writeTypes(t)
	doc, _ := Load(p)

	if n := doc.Remove("Untouched"); n != 1 {
		t.Fatalf("removed %d, want 1", n)
	}
	five := 5
	doc.Upsert(Type{Name: "BrandNew", Nominal: &five, Category: &NamedRef{Name: "tools"}})
	if err := SaveTypes(p, doc); err != nil {
		t.Fatal(err)
	}

	doc2, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if doc2.Find("Untouched") != nil {
		t.Error("Untouched was not removed")
	}
	if doc2.Find("BrandNew") == nil {
		t.Error("BrandNew was not appended")
	}
	out, _ := os.ReadFile(p)
	if !strings.Contains(string(out), "<!-- ===== my mod weapons ===== -->") {
		t.Error("comments were lost during add/remove")
	}
}

// A save with nothing marked dirty must not touch the file at all — no rewrite,
// no backup churn.
func TestSaveTypesIsANoOpWhenNothingChanged(t *testing.T) {
	p := writeTypes(t)
	doc, _ := Load(p)
	before, _ := os.ReadFile(p)
	if err := SaveTypes(p, doc); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(p)
	if string(before) != string(after) {
		t.Error("an unchanged document rewrote the file")
	}
}

// The whole point of the dirty set: a bulk edit rewrites only its own entries.
func TestBulkPatchOnlyRewritesItsTargets(t *testing.T) {
	p := writeTypes(t)
	doc, _ := Load(p)
	nine := 9
	if n := doc.BulkPatch([]string{"MyGun"}, BulkFieldPatch{Nominal: &nine}); n != 1 {
		t.Fatalf("touched %d, want 1", n)
	}
	if doc.Dirty() != 1 {
		t.Errorf("dirty = %d, want 1", doc.Dirty())
	}
	if err := SaveTypes(p, doc); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(p)
	got := string(out)
	if !strings.Contains(got, "<nominal>9</nominal>") {
		t.Error("bulk patch not written")
	}
	if !strings.Contains(got, `<weirdFutureElement value="7"/>`) {
		t.Error("bulk patch rewrote an entry it was not given")
	}
}

// A caller that mutates through the Find pointer must flag the entry, or
// SaveTypes writes nothing and the feature silently does nothing. This is
// exactly how the "apply spawn preset" action would have broken.
func TestMutationThroughFindNeedsMarkDirty(t *testing.T) {
	p := writeTypes(t)

	doc, _ := Load(p)
	ty := doc.Find("MyGun")
	twenty := 20
	ty.Nominal = &twenty
	if err := SaveTypes(p, doc); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(p)
	if strings.Contains(string(out), "<nominal>20</nominal>") {
		t.Fatal("unflagged change was written — the dirty set is not being honoured")
	}

	doc2, _ := Load(p)
	ty2 := doc2.Find("MyGun")
	ty2.Nominal = &twenty
	doc2.MarkDirty(ty2.Name)
	if err := SaveTypes(p, doc2); err != nil {
		t.Fatal(err)
	}
	out2, _ := os.ReadFile(p)
	if !strings.Contains(string(out2), "<nominal>20</nominal>") {
		t.Error("a flagged change was not written")
	}
}

// An edit that changes only numbers keeps everything else in the block: a
// comment inside it (a commented-out usage line) and an element the struct
// does not model. Changing a usage renders the block anew.
func TestSaveTypesPatchesNumbersInPlace(t *testing.T) {
	p := filepath.Join(t.TempDir(), "types.xml")
	src := `<types>
    <type name="AKM">
        <nominal>10</nominal>
        <lifetime>14400</lifetime>
        <restock>0</restock>
        <min>5</min>
        <quantmin>-1</quantmin>
        <quantmax>-1</quantmax>
        <cost>100</cost>
        <flags count_in_cargo="0" count_in_hoarder="0" count_in_map="1" count_in_player="0" crafted="0" deloot="0"/>
        <category name="weapons"/>
        <!-- <usage name="Police"/> until the next wipe -->
        <usage name="Military"/>
        <weirdFutureElement value="7"/>
    </type>
</types>
`
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	ty := doc.Find("AKM")
	n, m := 20, 8
	ty.Nominal, ty.Min = &n, &m
	doc.Upsert(*ty)
	if err := SaveTypes(p, doc); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(p)
	want := strings.NewReplacer("<nominal>10</nominal>", "<nominal>20</nominal>", "<min>5</min>", "<min>8</min>").Replace(src)
	if string(out) != want {
		t.Errorf("numbers-only edit changed more than the numbers:\n%s", out)
	}

	// A structural edit keeps the block too: the new usage goes after the
	// live one, the commented-out line stays where it was.
	doc, _ = Load(p)
	ty = doc.Find("AKM")
	ty.Usages = append(ty.Usages, NamedRef{Name: "Police"})
	doc.Upsert(*ty)
	if err := SaveTypes(p, doc); err != nil {
		t.Fatal(err)
	}
	out, _ = os.ReadFile(p)
	want = strings.Replace(want, "        <usage name=\"Military\"/>\n", "        <usage name=\"Military\"/>\n        <usage name=\"Police\"/>\n", 1)
	if string(out) != want {
		t.Errorf("usage edit:\n%s", out)
	}
	doc2, err := Load(p)
	if err != nil || doc2.Find("AKM") == nil || len(doc2.Find("AKM").Usages) != 2 {
		t.Errorf("reload after the usage edit: %v", err)
	}
}

// patchTypeBlock keeps everything it does not change and puts what it adds
// where DayZ ships it; a layout it cannot follow is rendered anew, with the
// same content.
func TestPatchTypeBlock(t *testing.T) {
	const block = "    <type name=\"Rag\">\n" +
		"        <nominal>10</nominal>\n" +
		"        <lifetime>3600</lifetime>\n" +
		"        <min>4</min>\n" +
		"        <flags count_in_cargo=\"0\" count_in_hoarder=\"0\" count_in_map=\"1\" count_in_player=\"0\" crafted=\"0\" deloot=\"0\"/>\n" +
		"        <category name=\"tools\"/> <!-- was clothes -->\n" +
		"        <usage name=\"Town\"/>\n" +
		"        <!-- <usage name=\"Village\"/> -->\n" +
		"        <value name=\"Tier1\"/>\n" +
		"        <value name=\"Tier2\"/>\n" +
		"        <weird a=\"1\"/>\n" +
		"    </type>\n"
	parse := func(s string) Type {
		var ty Type
		if err := xmlUnmarshalString(maskComments(s), &ty); err != nil {
			t.Fatal(err)
		}
		return ty
	}
	i := func(v int) *int { return &v }
	cases := []struct {
		name string
		edit func(ty *Type)
		want string // "" = only check the content (rendered anew is fine)
	}{
		{"category renamed in place, its comment kept", func(ty *Type) { ty.Category = &NamedRef{Name: "clothes"} },
			strings.Replace(block, `<category name="tools"/> <!-- was clothes -->`, `<category name="clothes"/> <!-- was clothes -->`, 1)},
		{"a tier removed, another added after its kin", func(ty *Type) { ty.Values = []NamedRef{{Name: "Tier2"}, {Name: "Tier3"}} },
			strings.Replace(block, "        <value name=\"Tier1\"/>\n        <value name=\"Tier2\"/>\n", "        <value name=\"Tier2\"/>\n        <value name=\"Tier3\"/>\n", 1)},
		{"quantity added where DayZ ships it", func(ty *Type) { ty.QuantMin, ty.QuantMax = i(50), i(100) },
			strings.Replace(block, "        <min>4</min>\n", "        <min>4</min>\n        <quantmin>50</quantmin>\n        <quantmax>100</quantmax>\n", 1)},
		{"flags changed in place, restock added after lifetime", func(ty *Type) { ty.Flags.CountInCargo = 1; ty.Restock = i(0) },
			strings.Replace(strings.Replace(block, `count_in_cargo="0"`, `count_in_cargo="1"`, 1), "        <lifetime>3600</lifetime>\n", "        <lifetime>3600</lifetime>\n        <restock>0</restock>\n", 1)},
		{"the only usage removed, a tag added at the end", func(ty *Type) { ty.Usages = nil; ty.Tags = []NamedRef{{Name: "floor"}} },
			strings.Replace(strings.Replace(block, "        <usage name=\"Town\"/>\n", "", 1), "        <value name=\"Tier2\"/>\n", "        <value name=\"Tier2\"/>\n        <tag name=\"floor\"/>\n", 1)},
	}
	for _, c := range cases {
		ty := parse(block)
		ty.Name = "Rag"
		c.edit(&ty)
		got, ok := patchTypeBlock(block, &ty)
		if !ok {
			t.Errorf("%s: not patched", c.name)
			continue
		}
		if got != c.want {
			t.Errorf("%s:\n got:\n%s\nwant:\n%s", c.name, got, c.want)
		}
	}

	// CRLF blocks get CRLF lines.
	crlf := strings.ReplaceAll(block, "\n", "\r\n")
	ty := parse(crlf)
	ty.Tags = []NamedRef{{Name: "shelves"}}
	got, ok := patchTypeBlock(crlf, &ty)
	if !ok || !strings.Contains(got, "        <tag name=\"shelves\"/>\r\n") || strings.Contains(strings.ReplaceAll(got, "\r\n", ""), "\n") {
		t.Errorf("CRLF block: ok=%v\n%q", ok, got)
	}

	// Several elements on one line: not followed, so SaveTypes renders it.
	compact := "<type name=\"Rag\"><nominal>1</nominal><min>1</min></type>\n"
	ty = parse(compact)
	ty.Nominal = i(5)
	if _, ok := patchTypeBlock(compact, &ty); ok {
		t.Error("a one-line block was patched")
	}
	twoOnALine := "    <type name=\"Rag\">\n        <nominal>1</nominal><min>1</min>\n    </type>\n"
	ty = parse(twoOnALine)
	if _, ok := patchTypeBlock(twoOnALine, &ty); ok {
		t.Error("two elements on one line were taken as one")
	}
}

func xmlUnmarshalString(s string, v interface{}) error { return xml.Unmarshal([]byte(s), v) }
