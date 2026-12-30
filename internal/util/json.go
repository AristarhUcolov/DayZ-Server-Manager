// Copyright (c) 2026 Aristarh Ucolov.
package util

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// LenientJSON strips // and /* */ comments and trailing commas — the two
// things people add by hand that DayZ's strict JSON loader rejects.
func LenientJSON(src []byte) []byte {
	var b bytes.Buffer
	inStr, esc := false, false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if inStr {
			b.WriteByte(c)
			switch {
			case esc:
				esc = false
			case c == '\\':
				esc = true
			case c == '"':
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
			b.WriteByte(c)
			continue
		}
		if c == '/' && i+1 < len(src) && src[i+1] == '/' {
			for i < len(src) && src[i] != '\n' {
				i++
			}
			if i < len(src) {
				b.WriteByte('\n')
			}
			continue
		}
		if c == '/' && i+1 < len(src) && src[i+1] == '*' {
			i += 2
			for i+1 < len(src) && !(src[i] == '*' && src[i+1] == '/') {
				if src[i] == '\n' {
					b.WriteByte('\n')
				}
				i++
			}
			i++ // skip '/'
			continue
		}
		if c == ',' {
			j := i + 1
			for j < len(src) && (src[j] == ' ' || src[j] == '\t' || src[j] == '\r' || src[j] == '\n') {
				j++
			}
			if j < len(src) && (src[j] == '}' || src[j] == ']') {
				continue // trailing comma
			}
		}
		b.WriteByte(c)
	}
	return b.Bytes()
}

// LineAt is the 1-based line of a byte offset.
func LineAt(data []byte, offset int64) int {
	if offset > int64(len(data)) {
		offset = int64(len(data))
	}
	return bytes.Count(data[:offset], []byte{'\n'}) + 1
}

// SetJSONStrings writes a list of strings at a path of keys ("WorldsData",
// "objectSpawnersArr") into the text of a JSON file and leaves everything else
// in it as it is: the order of the keys, the numbers as they were typed, the
// indentation. Objects missing on the way are added at the end.
func SetJSONStrings(data []byte, path []string, list []string) ([]byte, error) {
	bom := []byte("\xef\xbb\xbf")
	body := bytes.TrimPrefix(data, bom)
	head := data[:len(data)-len(body)]
	if err := validJSON(body); err != nil {
		return nil, err
	}
	nl := "\n"
	if bytes.Contains(body, []byte("\r\n")) {
		nl = "\r\n"
	}
	obj, from := 0, 0 // the object looked through starts at body[obj]
	for depth, key := range path {
		m, err := jsonMembers(body, obj)
		if err != nil {
			return nil, err
		}
		if at, ok := m.vals[key]; ok {
			if depth == len(path)-1 {
				in := lineIndent(body, at.key)
				out := append([]byte{}, head...)
				out = append(out, body[:at.start]...)
				out = append(out, stringsJSON(list, in, nl)...)
				return append(out, body[at.end:]...), nil
			}
			obj = at.start
			from = depth + 1
			continue
		}
		// Not there: it goes behind the object's last member, with whatever
		// of the path is missing around it.
		in := strings.Repeat("    ", depth+1)
		if m.last > 0 {
			in = lineIndent(body, m.firstKey)
		} else if own := lineIndent(body, obj); depth > 0 {
			in = own + "    "
		}
		var b bytes.Buffer
		b.Write(head)
		if m.last > 0 {
			b.Write(body[:m.last])
			b.WriteByte(',')
		} else {
			b.Write(body[:obj+1])
		}
		b.WriteString(nl + in + memberJSON(path[from:], list, in, nl))
		if m.last > 0 {
			b.Write(body[m.last:])
		} else {
			b.WriteString(nl + strings.TrimSuffix(in, "    "))
			b.Write(body[m.end:])
		}
		return b.Bytes(), nil
	}
	return nil, errors.New("no key given")
}

func validJSON(body []byte) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	var v json.RawMessage
	if err := dec.Decode(&v); err != nil {
		if se := (*json.SyntaxError)(nil); errors.As(err, &se) {
			return fmt.Errorf("line %d: %w", LineAt(body, se.Offset), err)
		}
		return err
	}
	if len(v) == 0 || v[0] != '{' {
		return errors.New("not a JSON object")
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("text after the end of the JSON object")
	}
	return nil
}

type jsonMember struct{ key, start, end int }

type jsonObject struct {
	vals     map[string]jsonMember
	firstKey int // where the first member's key starts
	last     int // the end of the last member, 0: none
	end      int // the closing brace
}

// jsonMembers finds the members of the object that starts at body[at] (or
// after the space there).
func jsonMembers(body []byte, at int) (*jsonObject, error) {
	dec := json.NewDecoder(bytes.NewReader(body[at:]))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, errors.New("a section is not a JSON object")
	}
	out := &jsonObject{vals: map[string]jsonMember{}}
	for dec.More() {
		// The key: behind the last value there is a comma and space.
		from := at + int(dec.InputOffset())
		for from < len(body) && body[from] != '"' {
			from++
		}
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		end := at + int(dec.InputOffset())
		if out.last == 0 {
			out.firstKey = from
		}
		out.last = end
		if k, ok := tok.(string); ok {
			out.vals[k] = jsonMember{key: from, start: end - len(raw), end: end}
		}
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	out.end = at + int(dec.InputOffset()) - 1
	return out, nil
}

// lineIndent is the white space the line of body[at] begins with.
func lineIndent(body []byte, at int) string {
	from := bytes.LastIndexByte(body[:at], '\n') + 1
	to := from
	for to < at && (body[to] == ' ' || body[to] == '\t') {
		to++
	}
	return string(body[from:to])
}

func memberJSON(path []string, list []string, indent, nl string) string {
	name, _ := json.Marshal(path[0])
	if len(path) == 1 {
		return string(name) + ": " + string(stringsJSON(list, indent, nl))
	}
	in := indent + "    "
	return string(name) + ": {" + nl + in + memberJSON(path[1:], list, in, nl) + nl + indent + "}"
}

func stringsJSON(list []string, indent, nl string) []byte {
	if len(list) == 0 {
		return []byte("[]")
	}
	var b bytes.Buffer
	b.WriteString("[" + nl)
	for i, s := range list {
		b.WriteString(indent + "    ")
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(s)
		b.Truncate(b.Len() - 1) // the encoder ends with a line break
		if i < len(list)-1 {
			b.WriteByte(',')
		}
		b.WriteString(nl)
	}
	b.WriteString(indent + "]")
	return b.Bytes()
}
