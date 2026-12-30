// Copyright (c) 2026 Aristarh Ucolov.

package types

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"dayzmanager/internal/util"
)

// Raw-block helpers: copy one <event>/<type> definition from a file a mod
// ships into a mission file byte for byte — re-rendering would drop the
// fields the models don't carry (<flags>, <position>, <limit>, …).

// EventBlock returns the live <event name="X"> block of src (comments are
// ignored), or false.
func EventBlock(src, name string) (string, bool) {
	return liveBlock(src, eventBlockRe(name))
}

// TypeBlock returns the live <type name="X"> block of src — the same shape in
// types.xml and cfgspawnabletypes.xml — or false.
func TypeBlock(src, name string) (string, bool) {
	return liveBlock(src, typeBlockRe(name))
}

func liveBlock(src string, re *regexp.Regexp) (string, bool) {
	loc := re.FindStringIndex(maskComments(src))
	if loc == nil {
		return "", false
	}
	block := strings.TrimRight(src[loc[0]:loc[1]], " \t\r\n")
	return strings.TrimLeft(block, " \t") + "\n", true
}

// BlockRe matches one live <tag … name="…" …>…</tag> (or self-closing) entry
// with its indentation and line end; group 1 is the name, which need not be
// the first attribute (vanilla writes <cargo chance="0.16" name="…">).
func BlockRe(tag string) *regexp.Regexp {
	attr := `(?:\s+[\w.:-]+\s*=\s*"[^"]*")`
	return regexp.MustCompile(`(?s)[ \t]*<` + tag + attr + `*?\s+name\s*=\s*"([^"]*)"` + attr + `*\s*(?:/>|>.*?</` + tag + `\s*>)[ \t]*\r?\n?`)
}

// Block is one <tag name="…">…</tag> entry as it stands in its file, with its
// indentation and line end.
type Block struct{ Name, Text string }

// Blocks lists the live entries of a tag, in file order.
func Blocks(src, tag string) []Block {
	var out []Block
	for _, m := range blockSpans(maskComments(src), tag) {
		out = append(out, Block{Name: src[m[2]:m[3]], Text: src[m[0]:m[1]]})
	}
	return out
}

// blockSpans finds what BlockRe matches — the entry's start and end, its
// name's start and end — by going through the text once: a types.xml has two
// and a half thousand entries, and the pattern takes seconds for that on a
// busy machine.
func blockSpans(masked, tag string) [][4]int {
	space := func(p int) int {
		for p < len(masked) && strings.IndexByte(" \t\r\n\f", masked[p]) >= 0 {
			p++
		}
		return p
	}
	is := func(p int, c byte) bool { return p < len(masked) && masked[p] == c }
	open, end := "<"+tag, "</"+tag
	var out [][4]int
	last := 0
	for at := 0; ; {
		i := strings.Index(masked[at:], open)
		if i < 0 {
			return out
		}
		start := at + i
		p := start + len(open)
		at = p
		name, whole, closed := [2]int{-1, -1}, false, false
		for { // the attributes
			q := space(p)
			if is(q, '>') {
				p, whole = q+1, true
				break
			}
			if is(q, '/') && is(q+1, '>') {
				p, whole, closed = q+2, true, true
				break
			}
			e := q
			for e < len(masked) && (masked[e] == '_' || masked[e] == '-' || masked[e] == '.' || masked[e] == ':' ||
				masked[e] >= '0' && masked[e] <= '9' || masked[e] >= 'A' && masked[e] <= 'Z' || masked[e] >= 'a' && masked[e] <= 'z') {
				e++
			}
			if q == p || e == q {
				break // another tag (<types>), or something odd
			}
			eq := space(e)
			if !is(eq, '=') {
				break
			}
			v := space(eq + 1)
			if !is(v, '"') {
				break
			}
			n := strings.IndexByte(masked[v+1:], '"')
			if n < 0 {
				break
			}
			if masked[q:e] == "name" && name[0] < 0 {
				name = [2]int{v + 1, v + 1 + n}
			}
			p = v + 1 + n + 1
		}
		if !whole || name[0] < 0 {
			continue
		}
		for q := p; !closed; {
			j := strings.Index(masked[q:], end)
			if j < 0 {
				break
			}
			q += j + len(end)
			if e := space(q); is(e, '>') {
				p, closed = e+1, true
			}
		}
		if !closed {
			continue
		}
		for start > last && (masked[start-1] == ' ' || masked[start-1] == '\t') {
			start--
		}
		for is(p, ' ') || is(p, '\t') {
			p++
		}
		if is(p, '\r') {
			p++
		}
		if is(p, '\n') {
			p++
		}
		out = append(out, [4]int{start, p, name[0], name[1]})
		at, last = p, p
	}
}

// EnsureXMLFile creates path holding an empty <root></root> document when it
// does not exist yet.
func EnsureXMLFile(path, root string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	body := fmt.Sprintf("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\" ?>\n<%s>\n</%s>\n", root, root)
	return writeAtomic(path, []byte(body))
}

// indentBlocks joins blocks, indented like DayZ's own files.
func indentBlocks(blocks []string) string {
	var b strings.Builder
	for _, bl := range blocks {
		for _, line := range strings.Split(strings.TrimRight(bl, "\r\n"), "\n") {
			line = strings.TrimRight(line, "\r")
			if strings.TrimSpace(line) == "" {
				continue
			}
			if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
				line = "    " + line
			}
			b.WriteString(line + "\n")
		}
	}
	return b.String()
}

// AppendBlocks inserts blocks just before the closing </root> tag of path
// (backing the file up first, like every writer here).
func AppendBlocks(path, root string, blocks []string) error {
	if len(blocks) == 0 {
		return nil
	}
	data, err := util.ReadFile(path)
	if err != nil {
		return err
	}
	src := string(data)
	idx := strings.LastIndex(maskComments(src), "</"+root+">")
	if idx < 0 {
		return fmt.Errorf("%s: closing </%s> not found", filepath.Base(path), root)
	}
	return writeAtomic(path, []byte(src[:idx]+indentBlocks(blocks)+src[idx:]))
}

// CreateXMLFile writes a new <root> document holding blocks in one go — no
// backup of an empty skeleton first. It refuses to overwrite a file.
func CreateXMLFile(path, root string, blocks []string) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists", filepath.Base(path))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	body := fmt.Sprintf("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\" ?>\n<%s>\n%s</%s>\n", root, indentBlocks(blocks), root)
	return util.WriteFile(path, []byte(body), 0o644)
}

var reCEFolder = func(folder string) *regexp.Regexp {
	return regexp.MustCompile(`(?s)<ce\s+folder="` + regexp.QuoteMeta(folder) + `"\s*>(.*?)</ce>`)
}

// RegisterCEFile lists <file name="…" type="…"/> under <ce folder="…"> in
// cfgeconomycore.xml, creating the block when needed. No-op when present.
func RegisterCEFile(ecoPath, folder, fileName, fileType string) error {
	return RegisterCEFiles(ecoPath, folder, [][2]string{{fileName, fileType}})
}

// RegisterCEFiles registers several files of one folder in a single write
// (one backup that still holds the file as it was). Commented-out blocks and
// <file> lines do not count as registered.
func RegisterCEFiles(ecoPath, folder string, files [][2]string) error {
	data, err := util.ReadFile(ecoPath)
	if err != nil {
		return err
	}
	s := string(data)
	changed := false
	for _, f := range files {
		fileName, fileType := f[0], f[1]
		// Escaped: a name with "&" written raw makes the whole file
		// unreadable to a strict XML reader.
		entry := fmt.Sprintf(`<file name="%s" type="%s" />`, xmlAttr(fileName), xmlAttr(fileType))
		masked := maskComments(s)
		if m := reCEFolder(folder).FindStringSubmatchIndex(masked); m != nil {
			present := false
			for _, ft := range reFileTag.FindAllStringSubmatch(masked[m[2]:m[3]], -1) {
				if name, _ := fileAttrs(ft[1]); strings.EqualFold(name, fileName) {
					present = true
				}
			}
			if present {
				continue
			}
			inner := s[m[2]:m[3]]
			newInner := strings.TrimRight(inner, " \t\r\n") + "\n        " + entry + "\n    "
			s = s[:m[2]] + newInner + s[m[3]:]
		} else {
			idx := strings.LastIndex(masked, "</economycore>")
			if idx < 0 {
				return fmt.Errorf("invalid cfgeconomycore.xml: no </economycore> tag")
			}
			block := fmt.Sprintf("    <ce folder=\"%s\">\n        %s\n    </ce>\n", folder, entry)
			s = s[:idx] + block + s[idx:]
		}
		changed = true
	}
	if !changed {
		return nil
	}
	return atomicWriteFile(ecoPath, []byte(s))
}
