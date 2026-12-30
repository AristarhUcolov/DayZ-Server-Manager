// Copyright (c) 2026 Aristarh Ucolov.
//
// Edits of the mission's files in memory: the holidays (internal/season) make
// several to one file and write it once. Like every writer here they touch the
// one block that changes and leave the rest of the file as it is.
package types

import (
	"encoding/xml"
	"fmt"
	"regexp"
	"strings"

	"dayzmanager/internal/util"
)

// ParseEvents reads the text of an events file.
func ParseEvents(src string) (*EventsDoc, error) {
	doc := &EventsDoc{}
	if err := xml.Unmarshal([]byte(src), doc); err != nil {
		return nil, err
	}
	return doc, nil
}

// WriteSource puts the text of a file back in one step, with the usual backup
// of what was there.
func WriteSource(path, src string) error { return writeAtomic(path, []byte(src)) }

// ReadSource is the text of a file; "" and false when it cannot be read.
func ReadSource(path string) (string, bool) {
	data, err := util.ReadFile(path)
	return string(data), err == nil
}

// AddBlockSrc puts a block in before the closing tag of the document.
func AddBlockSrc(src, root, block string) (string, error) {
	idx := strings.LastIndex(maskComments(src), "</"+root+">")
	if idx < 0 {
		return src, fmt.Errorf("closing </%s> not found", root)
	}
	if strings.Contains(src, "\r\n") {
		block = strings.ReplaceAll(strings.ReplaceAll(block, "\r\n", "\n"), "\n", "\r\n")
	}
	return src[:idx] + block + src[idx:], nil
}

// EventBlockSrc is the live <event name="X"> block as it stands in the file —
// indentation and line ends included — in an events file as well as in
// cfgeventspawns.xml; false when there is none.
func EventBlockSrc(src, name string) (string, bool) {
	loc := eventBlockRe(name).FindStringIndex(maskComments(src))
	if loc == nil {
		return "", false
	}
	return src[loc[0]:loc[1]], true
}

// SetEventBlockSrc puts another block in the place of the event's; "" takes
// the event out. False when there is no such event.
func SetEventBlockSrc(src, name, block string) (string, bool) {
	loc := eventBlockRe(name).FindStringIndex(maskComments(src))
	if loc == nil {
		return src, false
	}
	return src[:loc[0]] + block + src[loc[1]:], true
}

func groupRe(name string) *regexp.Regexp {
	return regexp.MustCompile(`(?s)<group\s+name="` + regexp.QuoteMeta(name) + `"(?:[^>]*[^/>])?>(.*?)</group>`)
}

var reGroupUsage = regexp.MustCompile(`[ \t]*<usage\s+name="([^"]*)"\s*/>[ \t]*\r?\n?`)

// GroupUsages are the usages of a loot group of mapgroupproto.xml; false when
// the map has no such group.
func GroupUsages(src, group string) ([]string, bool) {
	masked := maskComments(src)
	m := groupRe(group).FindStringSubmatchIndex(masked)
	if m == nil {
		return nil, false
	}
	var out []string
	for _, u := range reGroupUsage.FindAllStringSubmatch(masked[m[2]:m[3]], -1) {
		out = append(out, u[1])
	}
	return out, true
}

// SetGroupUsageSrc gives a loot group a usage or takes it away; false when
// there was nothing to change.
func SetGroupUsageSrc(src, group, usage string, on bool) (string, bool) {
	masked := maskComments(src)
	m := groupRe(group).FindStringSubmatchIndex(masked)
	if m == nil {
		return src, false
	}
	for _, u := range reGroupUsage.FindAllStringSubmatchIndex(masked[m[2]:m[3]], -1) {
		if masked[m[2]+u[2]:m[2]+u[3]] != usage {
			continue
		}
		if on {
			return src, false
		}
		return src[:m[2]+u[0]] + src[m[2]+u[1]:], true
	}
	if !on {
		return src, false
	}
	// A line of its own, first in the group, indented like the one after it.
	body := src[m[2]:]
	eol, indent := "\n", "\t\t\t\t"
	if strings.HasPrefix(body, "\r\n") {
		eol = "\r\n"
	}
	if !strings.HasPrefix(body, eol) {
		return src[:m[2]] + `<usage name="` + xmlAttr(usage) + `" />` + body, true
	}
	line := body[len(eol):]
	if t := strings.TrimLeft(line, " \t"); len(t) < len(line) {
		indent = line[:len(line)-len(t)]
	}
	return src[:m[2]] + eol + indent + `<usage name="` + xmlAttr(usage) + `" />` + body, true
}
