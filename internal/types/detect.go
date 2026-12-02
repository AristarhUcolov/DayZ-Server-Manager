// Copyright (c) 2026 Aristarh Ucolov.
//
// Is this file a loot table? Mods ship their types under every name and
// extension — types.xml, MyMod_Types.txt, "types (copy).json" — and as often
// as not the "types.txt" is a bare list of <type> entries meant to be pasted
// into the mission's types.xml. A file is judged by what it contains, never by
// its name: a <types> list of <type name="…"> items (or bare <type> entries,
// or several <types> lists in one file) is a loot table; JSON, other XML
// (events, spawnabletypes, economycore) and plain text are not, and the reason
// says which.
package types

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"io"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Why a file is not a loot table.
const (
	NotTypesEmpty   = "empty"
	NotTypesBinary  = "binary"
	NotTypesJSON    = "json"
	NotTypesParse   = "parse"   // not readable as XML
	NotTypesText    = "text"    // text without a single element
	NotTypesOther   = "other"   // XML of another kind — Root says which
	NotTypesNoItems = "notypes" // a <types> list without items
)

// TypesDetect is the verdict on one file.
type TypesDetect struct {
	OK     bool   `json:"ok"`
	Reason string `json:"reason,omitempty"` // a NotTypes* code when !OK
	Root   string `json:"root,omitempty"`   // the first element found
	Types  int    `json:"types"`            // <type> items with a name
	Dupes  int    `json:"dupes,omitempty"`  // items repeating a name in the file
	// How the file was put right for moded_types: bare entries wrapped in a
	// <types> list, several lists joined into one, UTF-16 turned into UTF-8.
	Wrapped   bool `json:"wrapped,omitempty"`
	Merged    bool `json:"merged,omitempty"`
	Converted bool `json:"converted,omitempty"`
	// Names of the items, in file order (first of each name).
	Names []string `json:"-"`
	// XML is the document to write: the file itself when it needed nothing,
	// else the repaired one.
	XML []byte `json:"-"`
}

const xmlHeader = `<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>` + "\n"

// DetectTypes judges data by its content.
func DetectTypes(data []byte) TypesDetect {
	var d TypesDetect
	text, converted, ok := toUTF8(data)
	if !ok {
		d.Reason = NotTypesBinary
		return d
	}
	d.Converted = converted
	trimmed := bytes.TrimSpace(text)
	if len(trimmed) == 0 {
		d.Reason = NotTypesEmpty
		return d
	}
	if (trimmed[0] == '{' || trimmed[0] == '[') && json.Valid(trimmed) {
		d.Reason = NotTypesJSON
		return d
	}

	// The top-level elements and where they are in the text.
	type span struct {
		name                       string
		start, inStart, inEnd, end int64
	}
	var roots []span
	dec := xml.NewDecoder(bytes.NewReader(text))
	dec.Strict = false
	dec.AutoClose = xml.HTMLAutoClose
	dec.Entity = xml.HTMLEntity
	depth := 0
	var cur span
	// Anything around the elements that the game would choke on: words
	// before the list ("paste these into types.xml:"), a broken tail.
	stray, broken := false, false
	for {
		before := dec.InputOffset()
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			if len(roots) == 0 && depth == 0 {
				d.Reason = NotTypesParse
				if bytes.IndexByte(trimmed, '<') < 0 {
					d.Reason = NotTypesText
				}
				return d
			}
			broken = true
			break // keep what was read: the broken tail is left out below
		}
		switch t := tok.(type) {
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(t)) > 0 {
				stray = true
			}
		case xml.StartElement:
			if depth == 0 {
				cur = span{name: strings.ToLower(t.Name.Local), start: before, inStart: dec.InputOffset()}
			}
			depth++
		case xml.EndElement:
			if depth == 0 {
				stray = true // a closing tag with nothing open
				continue
			}
			depth--
			if depth == 0 {
				cur.inEnd, cur.end = before, dec.InputOffset()
				roots = append(roots, cur)
			}
		}
	}
	if len(roots) == 0 {
		d.Reason = NotTypesText
		if bytes.IndexByte(trimmed, '<') >= 0 {
			d.Reason = NotTypesParse
		}
		return d
	}
	d.Root = roots[0].name
	nTypes, nType := 0, 0
	for _, r := range roots {
		switch r.name {
		case "types":
			nTypes++
		case "type":
			nType++
		}
	}
	if nTypes+nType == 0 {
		d.Reason = NotTypesOther
		return d
	}

	// One clean <types> list: the file as it is (converted if it had to be).
	doc := text
	if !(nTypes == 1 && nType == 0) || converted || stray || broken {
		var b bytes.Buffer
		b.WriteString(xmlHeader)
		b.WriteString("<types>\n")
		for _, r := range roots {
			switch r.name {
			case "types":
				b.Write(bytes.Trim(text[r.inStart:r.inEnd], "\r\n"))
				b.WriteString("\n")
			case "type":
				b.WriteString("    ")
				b.Write(text[r.start:r.end])
				b.WriteString("\n")
			}
		}
		b.WriteString("</types>\n")
		doc = b.Bytes()
		d.Wrapped = nTypes == 0
		d.Merged = nTypes > 1 || (nTypes > 0 && nType > 0)
	}

	var parsed TypesDoc
	pd := xml.NewDecoder(bytes.NewReader(doc))
	pd.Strict = false
	pd.AutoClose = xml.HTMLAutoClose
	pd.Entity = xml.HTMLEntity
	if err := pd.Decode(&parsed); err != nil && err != io.EOF {
		d.Reason = NotTypesParse
		return d
	}
	seen := map[string]bool{}
	for _, t := range parsed.Types {
		name := strings.TrimSpace(t.Name)
		if name == "" {
			continue
		}
		d.Types++
		if seen[strings.ToLower(name)] {
			d.Dupes++
			continue
		}
		seen[strings.ToLower(name)] = true
		d.Names = append(d.Names, name)
	}
	if d.Types == 0 {
		d.Reason = NotTypesNoItems
		return d
	}
	d.OK, d.XML = true, doc
	return d
}

// toUTF8 returns the text as UTF-8 without a byte-order mark: UTF-16 (with a
// mark) is converted. ok is false for binary data.
func toUTF8(data []byte) (out []byte, converted, ok bool) {
	switch {
	case bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}):
		data = data[3:]
	case len(data) >= 2 && (data[0] == 0xFF && data[1] == 0xFE || data[0] == 0xFE && data[1] == 0xFF):
		var order binary.ByteOrder = binary.LittleEndian
		if data[0] == 0xFE {
			order = binary.BigEndian
		}
		body := data[2:]
		u := make([]uint16, 0, len(body)/2)
		for i := 0; i+1 < len(body); i += 2 {
			u = append(u, order.Uint16(body[i:]))
		}
		s := string(utf16.Decode(u))
		// The declaration said UTF-16; the copy is UTF-8 now.
		s = strings.Replace(s, `encoding="UTF-16"`, `encoding="UTF-8"`, 1)
		s = strings.Replace(s, `encoding="utf-16"`, `encoding="UTF-8"`, 1)
		return []byte(s), true, true
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return nil, false, false
	}
	// Not UTF-8 at all (a Windows-1251 comment, say) is still text the game
	// reads; only control bytes mark a binary file.
	if !utf8.Valid(data) {
		bad := 0
		for _, c := range data {
			if c < 0x09 || (c > 0x0D && c < 0x20) {
				bad++
			}
		}
		if bad > len(data)/100 {
			return nil, false, false
		}
	}
	return data, false, true
}
