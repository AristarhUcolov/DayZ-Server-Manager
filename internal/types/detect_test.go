// Copyright (c) 2026 Aristarh Ucolov.
package types

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"
)

const twoTypes = `<type name="MyMod_Rifle">
    <nominal>5</nominal>
    <lifetime>14400</lifetime>
    <min>2</min>
    <category name="weapons"/>
</type>
<type name="MyMod_Ammo">
    <nominal>20</nominal>
    <lifetime>3600</lifetime>
    <min>10</min>
</type>`

// A file is judged by its content: every way mods ship loot tables is taken
// (and put right for moded_types), everything else is refused with a reason.
func TestDetectTypes(t *testing.T) {
	proper := "\xEF\xBB\xBF<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<!-- MyMod loot -->\n<types>\n" + twoTypes + "\n</types>\n"
	cases := []struct {
		name                       string
		data                       string
		ok                         bool
		reason, root               string
		types, dupes               int
		wrapped, merged, untouched bool
	}{
		{name: "proper", data: proper, ok: true, root: "types", types: 2, untouched: true},
		{name: "bare entries in a txt with words around", data: "Paste these into your types.xml:\n\n" + twoTypes + "\n\nThanks!", ok: true, root: "type", types: 2, wrapped: true},
		{name: "two lists", data: "<types>" + twoTypes + "</types>\n<types><type name=\"Extra\"><nominal>1</nominal></type></types>", ok: true, root: "types", types: 3, merged: true},
		{name: "duplicates", data: "<types>" + twoTypes + "<type name=\"myMod_rifle\"><nominal>9</nominal></type></types>", ok: true, root: "types", types: 3, dupes: 1, untouched: true},
		{name: "garbage tail", data: "<types>" + twoTypes + "</types>\n</types>oops<", ok: true, root: "types", types: 2},
		{name: "json", data: `{"types":[{"name":"MyMod_Rifle","nominal":5}]}`, reason: NotTypesJSON},
		{name: "events", data: `<events><event name="VehicleCivilianSedan"><nominal>8</nominal></event></events>`, reason: NotTypesOther, root: "events"},
		{name: "spawnabletypes", data: `<spawnabletypes><type name="AKM"><attachments chance="1"/></type></spawnabletypes>`, reason: NotTypesOther, root: "spawnabletypes"},
		{name: "empty list", data: `<types>  <!-- nothing yet --> </types>`, reason: NotTypesNoItems, root: "types"},
		{name: "plain text", data: "just some notes", reason: NotTypesText},
		{name: "empty", data: "  \n", reason: NotTypesEmpty},
		{name: "binary", data: "PK\x03\x04\x00\x00junk", reason: NotTypesBinary},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := DetectTypes([]byte(tc.data))
			if d.OK != tc.ok || d.Reason != tc.reason || d.Root != tc.root || d.Types != tc.types || d.Dupes != tc.dupes ||
				d.Wrapped != tc.wrapped || d.Merged != tc.merged {
				t.Fatalf("got %+v", d)
			}
			if !d.OK {
				if d.XML != nil {
					t.Error("XML for a refused file")
				}
				return
			}
			if tc.untouched && !bytes.Equal(d.XML, []byte(strings.TrimPrefix(tc.data, "\xEF\xBB\xBF"))) {
				t.Errorf("a clean file was rewritten:\n%s", d.XML)
			}
			// Whatever was repaired parses as one clean list with every item.
			again := DetectTypes(d.XML)
			if !again.OK || again.Types != d.Types || again.Wrapped || again.Merged {
				t.Errorf("repaired XML: %+v\n%s", again, d.XML)
			}
			if strings.Contains(string(d.XML), "Paste these") || strings.Contains(string(d.XML), "oops") {
				t.Errorf("stray text kept:\n%s", d.XML)
			}
		})
	}
}

// UTF-16 (Notepad's "Unicode") is converted, declaration included.
func TestDetectTypesUTF16(t *testing.T) {
	src := "<?xml version=\"1.0\" encoding=\"UTF-16\"?>\n<types>\n" + twoTypes + "\n</types>\n"
	u := utf16.Encode([]rune(src))
	b := []byte{0xFF, 0xFE}
	for _, c := range u {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	d := DetectTypes(b)
	if !d.OK || !d.Converted || d.Types != 2 {
		t.Fatalf("got %+v", d)
	}
	if bytes.Contains(d.XML, []byte("UTF-16")) || bytes.IndexByte(d.XML, 0) >= 0 {
		t.Fatalf("not converted:\n%s", d.XML)
	}
}
