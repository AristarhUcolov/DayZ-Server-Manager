// Copyright (c) 2026 Aristarh Ucolov.
//
// globals.xml parser/writer — DayZ central-economy global variables (cleanup
// lifetimes, spawn distances, login/logout timers, flag refresh, night length,
// etc.). A flat list of typed variables:
//
//	<variables>
//	  <var name="AnimalMaxCount" type="0" value="100"/>
//	  <var name="CleanupAvoidance" type="1" value="0.35"/>
//	</variables>
//
// type 0 = integer, type 1 = float. Values are kept as strings so a float's
// exact written form ("0.35", "1.0") survives an edit untouched.
package types

import (
	"bytes"
	"encoding/xml"
	"os"
	"regexp"
	"strings"
)

type GlobalVar struct {
	XMLName xml.Name `xml:"var" json:"-"`
	Name    string   `xml:"name,attr" json:"name"`
	Type    string   `xml:"type,attr" json:"type"`
	Value   string   `xml:"value,attr" json:"value"`
}

type GlobalsDoc struct {
	XMLName xml.Name    `xml:"variables" json:"-"`
	Vars    []GlobalVar `xml:"var" json:"vars"`
}

func LoadGlobals(path string) (*GlobalsDoc, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc GlobalsDoc
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	return &doc, nil
}

// SetValue updates one variable's value (case-insensitive name match). Returns
// false when the variable is not present — the editor never invents new globals.
func (d *GlobalsDoc) SetValue(name, value string) bool {
	for i := range d.Vars {
		if strings.EqualFold(d.Vars[i].Name, name) {
			d.Vars[i].Value = value
			return true
		}
	}
	return false
}

var (
	globalsVarRe   = regexp.MustCompile(`<var\b[^>]*>`)
	globalsNameRe  = regexp.MustCompile(`\bname\s*=\s*"([^"]*)"`)
	globalsValueRe = regexp.MustCompile(`\bvalue\s*=\s*"([^"]*)"`)
)

// patchGlobals puts doc's values into src, the file as it is: only the
// value="…" of each <var> changes, so comments (and commented-out vars),
// indentation and everything else stay. A name the file repeats is paired by
// order — its first <var> gets the first value of that name, and so on — as
// the editor's model holds them. ok is false when a variable cannot be found
// that way (single quotes, an odd layout).
func patchGlobals(src string, doc *GlobalsDoc) (string, bool) {
	want := map[string][]string{}
	for _, v := range doc.Vars {
		k := strings.ToLower(v.Name)
		want[k] = append(want[k], v.Value)
	}
	used := map[string]int{}
	var b strings.Builder
	last := 0
	for _, l := range globalsVarRe.FindAllStringIndex(maskComments(src), -1) {
		tag := src[l[0]:l[1]]
		nm := globalsNameRe.FindStringSubmatch(tag)
		if nm == nil {
			continue
		}
		key := strings.ToLower(nm[1])
		vals, ok := want[key]
		if !ok {
			continue
		}
		if used[key] >= len(vals) {
			return "", false
		}
		val := vals[used[key]]
		used[key]++
		vm := globalsValueRe.FindStringSubmatchIndex(tag)
		if vm == nil {
			return "", false
		}
		if tag[vm[2]:vm[3]] == val {
			continue
		}
		b.WriteString(src[last:l[0]])
		b.WriteString(tag[:vm[2]] + xmlAttr(val) + tag[vm[3]:])
		last = l[1]
	}
	b.WriteString(src[last:])
	for k, vals := range want {
		if used[k] != len(vals) {
			return "", false
		}
	}
	return b.String(), true
}

// SaveGlobals writes the values into the file as it is (patchGlobals): it
// used to re-encode the whole file, which dropped every comment and
// re-indented it. A file the patch cannot follow is written whole, with an
// XML header, tab indent and self-closing <var/> elements (the game's style).
func SaveGlobals(path string, doc *GlobalsDoc) error {
	if data, err := os.ReadFile(path); err == nil {
		if out, ok := patchGlobals(string(data), doc); ok {
			return writeAtomic(path, []byte(out))
		}
	}
	var buf bytes.Buffer
	buf.WriteString(xml.Header)
	enc := xml.NewEncoder(&buf)
	enc.Indent("", "\t")
	if err := enc.Encode(doc); err != nil {
		return err
	}
	buf.WriteByte('\n')
	out := bytes.ReplaceAll(buf.Bytes(), []byte("></var>"), []byte("/>"))
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
