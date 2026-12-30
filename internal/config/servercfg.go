// Copyright (c) 2026 Aristarh Ucolov.
//
// Minimal round-trip-friendly parser for DayZ server.cfg.
// server.cfg uses a semicolon-terminated key=value syntax with `class Name { ... };`
// blocks and // line comments. We preserve unknown keys and whole blocks verbatim.
package config

import (
	"bufio"
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"dayzmanager/internal/util"
)

type ServerCfgEntryKind int

const (
	EntryKV      ServerCfgEntryKind = iota
	EntryClass                      // class Foo { ... };
	EntryComment                    // // ...
	EntryBlank
	EntryArray // key[] = {"a", "b"}; — on one line or over several (motd[])
)

type ServerCfgEntry struct {
	Kind    ServerCfgEntryKind
	Key     string
	Value   string // raw value as written (may include surrounding quotes)
	Comment string // trailing // comment
	// Raw is the verbatim line(s) as read. Save writes it back unchanged, so
	// the admin's spacing, comment alignment and tabs survive an edit; a
	// key=value line is only rewritten when its value changes, and then
	// just the value inside it.
	Raw   string
	dirty bool // the value changed since the file was read (or the key is new)
}

type ServerCfg struct {
	Entries []ServerCfgEntry
	crlf    bool // the file uses Windows line endings; Save keeps them
	noFinal bool // the last line has no line ending; Save keeps it that way
}

var (
	// A quoted value may hold a ';' (or a doubled "" quote) — matching up to
	// the first ';' cut `description = "PvE; no raids";` in half.
	reKV = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=\s*("(?:[^"]|"")*"|[^;]*?)\s*;\s*(?://\s*(.*))?\s*$`)
	// The same line split around its value: prefix, value, the rest.
	reKVSplit = regexp.MustCompile(`^(\s*[A-Za-z_][A-Za-z0-9_]*\s*=\s*)("(?:[^"]|"")*"|[^;]*?)(\s*;.*)$`)
	reClass   = regexp.MustCompile(`^\s*class\s+[A-Za-z_][A-Za-z0-9_]*\b`)
	// An array setting: `motd[] = {"Welcome", "Rules on Discord"};`.
	reArrStart = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*)\s*\[\s*\]\s*=`)
	reArrEnd   = regexp.MustCompile(`\}\s*;`)
	reArrItem  = regexp.MustCompile(`"((?:[^"]|"")*)"`)
)

func LoadServerCfg(path string) (*ServerCfg, error) {
	data, err := util.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseServerCfg(data)
}

// ParseServerCfg reads a server.cfg from memory (one inside a backup, say).
func ParseServerCfg(data []byte) (*ServerCfg, error) {
	cfg := &ServerCfg{}
	// Keep the file's own line endings (Windows tools write CRLF)…
	cfg.crlf = bytes.Contains(data[:min(len(data), 4096)], []byte("\r\n"))
	// …and a last line without a line ending (DayZ's own file ends so).
	cfg.noFinal = len(data) > 0 && data[len(data)-1] != '\n'
	scan := bufio.NewScanner(bytes.NewReader(data))
	scan.Buffer(make([]byte, 1<<20), 1<<20)

	// Class collection tracks a multi-line `class Foo { ... };` block.
	// `collecting` flips true on the header line and stays true until the
	// first `{` opens the block and the matching `}` closes it. Using a
	// separate flag (not just brace depth) is required because stock DayZ
	// configs place the opening brace on its own next line, so depth is 0
	// for multiple iterations after the header — we must keep appending
	// until we've actually seen the body close.
	var collecting bool
	var depth int
	var sawOpen bool
	var classBuf strings.Builder
	// An array spread over several lines, until its `};`.
	var arrKey string
	var arrBuf strings.Builder

	for scan.Scan() {
		line := scan.Text()

		if arrKey != "" {
			arrBuf.WriteString(line)
			arrBuf.WriteByte('\n')
			if reArrEnd.MatchString(maskCfg(line, true)) {
				cfg.Entries = append(cfg.Entries, ServerCfgEntry{Kind: EntryArray, Key: arrKey, Raw: arrBuf.String()})
				arrBuf.Reset()
				arrKey = ""
			}
			continue
		}

		if collecting {
			classBuf.WriteString(line)
			classBuf.WriteByte('\n')
			// A brace in a comment opens and closes nothing.
			code := maskCfg(line, true)
			depth += strings.Count(code, "{") - strings.Count(code, "}")
			if strings.Contains(code, "{") {
				sawOpen = true
			}
			if sawOpen && depth <= 0 {
				cfg.Entries = append(cfg.Entries, ServerCfgEntry{Kind: EntryClass, Raw: classBuf.String()})
				classBuf.Reset()
				collecting = false
				sawOpen = false
				depth = 0
			}
			continue
		}

		trim := strings.TrimSpace(line)
		if trim == "" {
			cfg.Entries = append(cfg.Entries, ServerCfgEntry{Kind: EntryBlank, Raw: line})
			continue
		}
		if strings.HasPrefix(trim, "//") {
			cfg.Entries = append(cfg.Entries, ServerCfgEntry{Kind: EntryComment, Raw: line})
			continue
		}
		if reClass.MatchString(line) {
			classBuf.WriteString(line)
			classBuf.WriteByte('\n')
			collecting = true
			code := maskCfg(line, true)
			depth = strings.Count(code, "{") - strings.Count(code, "}")
			if strings.Contains(code, "{") {
				sawOpen = true
			}
			// Rare single-line case: `class Foo { a=1; };`.
			if sawOpen && depth <= 0 {
				cfg.Entries = append(cfg.Entries, ServerCfgEntry{Kind: EntryClass, Raw: classBuf.String()})
				classBuf.Reset()
				collecting = false
				sawOpen = false
				depth = 0
			}
			continue
		}
		if m := reArrStart.FindStringSubmatch(line); m != nil {
			if reArrEnd.MatchString(maskCfg(line, true)) {
				cfg.Entries = append(cfg.Entries, ServerCfgEntry{Kind: EntryArray, Key: m[1], Raw: line})
			} else {
				arrKey = m[1]
				arrBuf.WriteString(line)
				arrBuf.WriteByte('\n')
			}
			continue
		}
		if m := reKV.FindStringSubmatch(line); m != nil {
			cfg.Entries = append(cfg.Entries, ServerCfgEntry{
				Kind: EntryKV, Key: m[1], Value: strings.TrimSpace(m[2]), Comment: m[3], Raw: line,
			})
			continue
		}
		// Unknown / malformed — keep verbatim.
		cfg.Entries = append(cfg.Entries, ServerCfgEntry{Kind: EntryComment, Raw: line})
	}
	if err := scan.Err(); err != nil {
		return nil, err
	}
	// Flush any still-open class block so truncated/malformed files do not
	// silently lose content on round-trip.
	if collecting && classBuf.Len() > 0 {
		cfg.Entries = append(cfg.Entries, ServerCfgEntry{Kind: EntryClass, Raw: classBuf.String()})
	}
	// An array that never closed is kept as it was read.
	if arrKey != "" && arrBuf.Len() > 0 {
		cfg.Entries = append(cfg.Entries, ServerCfgEntry{Kind: EntryComment, Raw: arrBuf.String()})
	}
	return cfg, nil
}

func (c *ServerCfg) Save(path string) error {
	var b strings.Builder
	for _, e := range c.Entries {
		switch e.Kind {
		case EntryKV:
			b.WriteString(e.render())
		case EntryClass, EntryComment, EntryArray:
			b.WriteString(strings.TrimRight(e.Raw, "\n"))
		case EntryBlank:
			b.WriteString(e.Raw)
		}
		b.WriteByte('\n')
	}
	out := b.String()
	if c.noFinal {
		out = strings.TrimSuffix(out, "\n")
	}
	if c.crlf {
		out = strings.ReplaceAll(out, "\n", "\r\n")
	}
	return atomicWrite(path, []byte(out))
}

// render writes a key=value entry: the line as read when nothing changed, the
// same line with only the value swapped when it did, and a fresh line for a
// key the file did not have.
func (e ServerCfgEntry) render() string {
	if e.Raw != "" {
		if !e.dirty {
			return e.Raw
		}
		if m := reKVSplit.FindStringSubmatchIndex(e.Raw); m != nil {
			return e.Raw[:m[4]] + e.Value + e.Raw[m[5]:]
		}
	}
	line := e.Key + " = " + e.Value + ";"
	if e.Comment != "" {
		line += "  // " + e.Comment
	}
	return line
}

// Get returns the value (unquoted if it was quoted) and whether the key was found.
func (c *ServerCfg) Get(key string) (string, bool) {
	// Case-insensitive: serverDZ.cfg keys are, and a config spelling
	// `enablecfggameplayfile` used to read as absent and then get appended a
	// second time by Set.
	for _, e := range c.Entries {
		if e.Kind == EntryKV && strings.EqualFold(e.Key, key) {
			return unquote(e.Value), true
		}
	}
	return "", false
}

// IsQuoted reports whether the existing value for key is a quoted string (e.g.
// password, passwordAdmin, description) as opposed to a bare number/bool. The
// editor uses this so it can CLEAR a string field to "" without clobbering a
// numeric field that was simply left blank.
func (c *ServerCfg) IsQuoted(key string) bool {
	for _, e := range c.Entries {
		if e.Kind == EntryKV && strings.EqualFold(e.Key, key) {
			v := strings.TrimSpace(e.Value)
			return len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"'
		}
	}
	return false
}

// GetArray returns the strings of `key[] = {...};` and whether the file has
// the array.
func (c *ServerCfg) GetArray(key string) ([]string, bool) {
	for _, e := range c.Entries {
		if e.Kind == EntryArray && strings.EqualFold(e.Key, key) {
			return arrayItems(e.Raw), true
		}
	}
	return nil, false
}

// Arrays returns every array of the file by its key.
func (c *ServerCfg) Arrays() map[string][]string {
	out := map[string][]string{}
	for _, e := range c.Entries {
		if e.Kind == EntryArray {
			out[e.Key] = arrayItems(e.Raw)
		}
	}
	return out
}

// maskCfgComments blanks the // and /* */ comments of a config text that are
// outside "strings" (where "" is a quote), keeping its length and line
// breaks: a motd line switched off with // is no item, and a "};" inside a
// string or a comment ends no array.
func maskCfgComments(s string) string { return maskCfg(s, false) }

// maskCfg blanks the comments, and with strs the text inside "strings" too
// (the quotes stay): where an array ends is only looked for in what is left.
func maskCfg(s string, strs bool) string {
	b := []byte(s)
	inStr, line, block := false, false, false
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case line:
			if c == '\n' {
				line = false
			} else if c != '\r' {
				b[i] = ' '
			}
		case block:
			if c == '*' && i+1 < len(b) && b[i+1] == '/' {
				b[i], b[i+1] = ' ', ' '
				i++
				block = false
			} else if c != '\n' && c != '\r' {
				b[i] = ' '
			}
		case inStr:
			if c == '"' {
				if i+1 < len(b) && b[i+1] == '"' {
					if strs {
						b[i], b[i+1] = ' ', ' '
					}
					i++ // "" is a quote inside the string
				} else {
					inStr = false
				}
			} else if strs && c != '\n' && c != '\r' {
				b[i] = ' '
			}
		case c == '"':
			inStr = true
		case c == '/' && i+1 < len(b) && b[i+1] == '/':
			b[i], b[i+1] = ' ', ' '
			i++
			line = true
		case c == '/' && i+1 < len(b) && b[i+1] == '*':
			b[i], b[i+1] = ' ', ' '
			i++
			block = true
		}
	}
	return string(b)
}

func arrayItems(raw string) []string {
	body := maskCfgComments(raw)
	if i := strings.Index(body, "{"); i >= 0 {
		body = body[i+1:]
	}
	if j := strings.LastIndex(body, "}"); j >= 0 {
		body = body[:j]
	}
	out := []string{}
	for _, m := range reArrItem.FindAllStringSubmatch(body, -1) {
		out = append(out, strings.ReplaceAll(m[1], `""`, `"`))
	}
	return out
}

// SetArray writes `key[] = {"a", "b"};` on one line in place of the array
// the file has (any further copy of it goes), or adds it at the end.
func (c *ServerCfg) SetArray(key string, vals []string) {
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = quoteCfg(v)
	}
	line := key + "[] = {" + strings.Join(parts, ", ") + "};"
	out := c.Entries[:0]
	done := false
	for _, e := range c.Entries {
		if e.Kind == EntryArray && strings.EqualFold(e.Key, key) {
			if done {
				continue
			}
			// A comment after the closing "};" stays with the new line.
			raw := strings.TrimRight(e.Raw, "\r\n")
			if loc := reArrEnd.FindAllStringIndex(maskCfg(raw, true), -1); len(loc) > 0 {
				if rest := strings.TrimSpace(raw[loc[len(loc)-1][1]:]); strings.HasPrefix(rest, "//") || strings.HasPrefix(rest, "/*") {
					line += " " + rest
				}
			}
			e.Raw, done = line, true
		}
		out = append(out, e)
	}
	c.Entries = out
	if !done {
		c.Entries = append(c.Entries, ServerCfgEntry{Kind: EntryArray, Key: key, Raw: line})
	}
}

// DeleteArray removes the array key[]; false when there was none.
func (c *ServerCfg) DeleteArray(key string) bool {
	out := c.Entries[:0]
	gone := false
	for _, e := range c.Entries {
		if e.Kind == EntryArray && strings.EqualFold(e.Key, key) {
			gone = true
			continue
		}
		out = append(out, e)
	}
	c.Entries = out
	return gone
}

// Set updates or inserts a key=value pair. When val is a string it is quoted;
// ints/bools are rendered bare.
func (c *ServerCfg) Set(key string, val interface{}) {
	c.setRendered(key, renderValue(val))
}

// Delete removes every key=value line of key (any case); false when there
// was none.
func (c *ServerCfg) Delete(key string) bool {
	out := c.Entries[:0]
	gone := false
	for _, e := range c.Entries {
		if e.Kind == EntryKV && strings.EqualFold(e.Key, key) {
			gone = true
			continue
		}
		out = append(out, e)
	}
	c.Entries = out
	return gone
}

// setRendered updates EVERY entry with this key (a file that defines a key
// twice used to keep the second, stale definition, which is the one the server
// actually reads) and appends only when there is none.
func (c *ServerCfg) setRendered(key, rendered string) {
	found := false
	for i := range c.Entries {
		if c.Entries[i].Kind == EntryKV && strings.EqualFold(c.Entries[i].Key, key) {
			if c.Entries[i].Value != rendered {
				c.Entries[i].Value = rendered
				c.Entries[i].dirty = true
			}
			found = true
		}
	}
	if !found {
		c.Entries = append(c.Entries, ServerCfgEntry{Kind: EntryKV, Key: key, Value: rendered, dirty: true})
	}
}

// SetMissionTemplate rewrites the template="..." line inside class Missions/class DayZ.
// If the block does not exist yet (fresh serverDZ.cfg from a trimmed template),
// we append a standards-shaped block so the server will actually pick up the
// setting on next start. Returns true in all cases except when the class block
// exists but is so malformed we cannot splice into it safely.
func (c *ServerCfg) SetMissionTemplate(tmpl string) bool {
	if i, code := c.missionsBlock(); i >= 0 {
		raw := c.Entries[i].Raw
		if locs := reTemplate.FindAllStringSubmatchIndex(code, -1); len(locs) > 0 {
			// Only the name inside the quotes, and only in the lines the
			// server reads: the ones switched off with // stay as they are.
			for n := len(locs) - 1; n >= 0; n-- {
				raw = raw[:locs[n][2]] + tmpl + raw[locs[n][3]:]
			}
			c.Entries[i].Raw = raw
			return true
		}
		// class Missions exists but has no template line — inject one.
		loc := reDayZClass.FindStringIndex(code)
		if loc == nil {
			return false
		}
		brace := strings.Index(code[loc[1]:], "{")
		if brace < 0 {
			return false
		}
		pos := loc[1] + brace + 1
		injected := fmt.Sprintf("\n\t\ttemplate=\"%s\";", tmpl)
		c.Entries[i].Raw = raw[:pos] + injected + raw[pos:]
		return true
	}
	// No block at all — append a fresh one.
	c.Entries = append(c.Entries, ServerCfgEntry{
		Kind: EntryClass,
		Raw: fmt.Sprintf(
			"class Missions\n{\n\tclass DayZ\n\t{\n\t\ttemplate=\"%s\";\n\t};\n};\n",
			tmpl,
		),
	})
	return true
}

// MissionTemplate extracts the currently configured mission template.
func (c *ServerCfg) MissionTemplate() string {
	if i, code := c.missionsBlock(); i >= 0 {
		if m := reTemplate.FindStringSubmatch(code); m != nil {
			return strings.TrimSpace(m[1])
		}
	}
	return ""
}

var (
	reMissionsClass = regexp.MustCompile(`(?i)\bclass\s+Missions\b`)
	reDayZClass     = regexp.MustCompile(`(?i)\bclass\s+DayZ\b`)
	reTemplate      = regexp.MustCompile(`(?i)\btemplate\s*=\s*"([^"]*)"`)
)

// missionsBlock finds the class Missions block: its entry and its text with
// the comments blanked (of the same length, so positions fit the raw text).
// Admins keep the templates of their other maps in it, switched off with //;
// taking the first one found had the panel edit a mission the server does not
// run.
func (c *ServerCfg) missionsBlock() (int, string) {
	for i, e := range c.Entries {
		if e.Kind != EntryClass {
			continue
		}
		if code := maskCfgComments(e.Raw); reMissionsClass.MatchString(code) {
			return i, code
		}
	}
	return -1, ""
}

// AsMap returns a flat key->unquoted-string map (kv entries only). Handy for the UI.
func (c *ServerCfg) AsMap() map[string]string {
	m := make(map[string]string, len(c.Entries))
	for _, e := range c.Entries {
		if e.Kind == EntryKV {
			m[e.Key] = unquote(e.Value)
		}
	}
	return m
}

// ---------------------------------------------------------------------------

// unquote is a value's text: a quoted one loses its outer quotes and every
// doubled quote ("" — Enfusion's escape) is one again. Without that the
// panel showed "" and, saving, doubled it once more: a password or a server
// name with a quote in it changed with every save.
func unquote(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		return strings.ReplaceAll(v[1:len(v)-1], `""`, `"`)
	}
	return v
}

// quoteCfg wraps a value in quotes for server.cfg. Enfusion escapes an
// embedded quote by DOUBLING it, not with a backslash — a backslash-escaped
// quote is parsed as a literal backslash followed by the end of the string.
// A line break would end the setting's line in the middle of the string: a
// value is one line.
func quoteCfg(v string) string {
	return `"` + strings.ReplaceAll(cfgOneLine.Replace(v), `"`, `""`) + `"`
}

var cfgOneLine = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ")

// SetString writes a value that must stay a quoted string no matter what it
// looks like. renderValue un-quotes anything that parses as a number, which
// turned a numeric password ("1234") into a bare `password = 1234;` and locked
// every player out of the server while the panel reported success.
func (c *ServerCfg) SetString(key, val string) {
	c.setRendered(key, quoteCfg(val))
}

func renderValue(val interface{}) string {
	switch v := val.(type) {
	case string:
		// If caller already quoted it, leave alone; else detect numeric/bool shorthand.
		if _, err := strconv.Atoi(v); err == nil {
			return v
		}
		if v == "true" || v == "false" {
			return v
		}
		if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
			return v
		}
		return quoteCfg(v)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		if v {
			return "1"
		}
		return "0"
	default:
		return fmt.Sprintf("%v", v)
	}
}

func atomicWrite(path string, data []byte) error {
	_ = util.BackupBeforeWrite(path)
	return util.WriteFile(path, data, 0o644)
}
