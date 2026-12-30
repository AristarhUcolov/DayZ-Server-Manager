// Copyright (c) 2026 Aristarh Ucolov.
package types

// The mission's db/messages.xml: the messages DayZ itself shows players — a
// welcome a few minutes after joining, reminders on a timer, and the restart
// countdown that can shut the server down at its end
// (https://community.bistudio.com/wiki/DayZ:Server_Messages). Every time is
// in minutes; the countdown runs from when the server starts.

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"dayzmanager/internal/util"
)

// ServerMessage is one <message>.
type ServerMessage struct {
	Delay     int    `json:"delay"`     // minutes before it first shows (after the start, or after joining with OnConnect)
	Repeat    int    `json:"repeat"`    // minutes between showings, 0 = once
	Deadline  int    `json:"deadline"`  // minutes after the start the countdown ends, 0 = no countdown
	OnConnect bool   `json:"onconnect"` // shown to each player after they join
	Shutdown  bool   `json:"shutdown"`  // the server shuts down when the countdown ends
	Text      string `json:"text"`
	// The file's comments that belong to this message — the ones just
	// before it, and the ones inside it (a field switched off like
	// <!--<repeat>15</repeat>-->) — so a save from the form keeps them.
	Lead  []string `json:"lead,omitempty"`
	Inner []string `json:"inner,omitempty"`
}

// MessagesDoc is the whole file. Everything before <messages> (the XML
// declaration, a comment) and after </messages> is written back as it was;
// the comments at the top of <messages> (the vanilla file explains itself in
// one) and after the last message are kept with their indentation.
type MessagesDoc struct {
	Messages []ServerMessage `json:"messages"`
	Comments []string        `json:"-"` // before the first message
	Tail     []string        `json:"-"` // after the last message
	prolog   string
	epilog   string
	crlf     bool
}

// ParseMessages reads messages.xml, as leniently as DayZ does.
func ParseMessages(data []byte) (*MessagesDoc, error) {
	doc := &MessagesDoc{Messages: []ServerMessage{}, crlf: bytes.Contains(data, []byte("\r\n"))}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.AutoClose = xml.HTMLAutoClose
	dec.Entity = xml.HTMLEntity
	depth := 0
	rootSeen := false
	var cur *ServerMessage
	field := ""
	var text strings.Builder
	n := 0
	// The indentation a comment had: the last line of the white space
	// before it. Comments between two messages wait for the next one.
	indent := ""
	var pending []string
	for {
		before := dec.InputOffset()
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("messages.xml: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			name := strings.ToLower(t.Name.Local)
			switch {
			case depth == 1:
				if name != "messages" {
					return nil, fmt.Errorf("messages.xml: the root is <%s>, not <messages>", t.Name.Local)
				}
				rootSeen = true
				doc.prolog = string(data[:before])
			case depth == 2 && name == "message":
				n++
				doc.Messages = append(doc.Messages, ServerMessage{})
				cur = &doc.Messages[len(doc.Messages)-1]
				if n == 1 {
					doc.Comments = pending
				} else {
					cur.Lead = pending
				}
				pending = nil
			case depth == 3 && cur != nil:
				field = name
				text.Reset()
			}
		case xml.CharData:
			if field != "" {
				text.Write(t)
			}
			if ws := string(t); strings.TrimSpace(ws) == "" {
				if i := strings.LastIndexAny(ws, "\r\n"); i >= 0 {
					indent = ws[i+1:]
				} else {
					indent += ws
				}
			}
		case xml.Comment:
			c := indent + "<!--" + strings.ReplaceAll(string(t), "\r\n", "\n") + "-->"
			switch {
			case depth == 1:
				pending = append(pending, c)
			case depth >= 2 && cur != nil && field == "":
				cur.Inner = append(cur.Inner, c)
			}
			indent = ""
		case xml.EndElement:
			if depth == 3 && cur != nil && field != "" {
				v := strings.TrimSpace(text.String())
				if err := cur.set(field, v); err != nil {
					return nil, fmt.Errorf("messages.xml, message %d: %w", n, err)
				}
				field = ""
			}
			if depth == 2 {
				cur = nil
			}
			if depth == 1 {
				if n == 0 {
					doc.Comments = pending
				} else {
					doc.Tail = pending
				}
				pending = nil
				doc.epilog = string(data[dec.InputOffset():])
			}
			depth--
			indent = ""
		}
	}
	if !rootSeen {
		return nil, fmt.Errorf("messages.xml: no <messages> element")
	}
	return doc, nil
}

func (m *ServerMessage) set(field, v string) error {
	num := func() (int, error) {
		if v == "" {
			return 0, nil
		}
		if i, err := strconv.Atoi(v); err == nil {
			if i < 0 {
				return 0, fmt.Errorf("<%s> is negative: %s", field, v)
			}
			return i, nil
		}
		if f, err := strconv.ParseFloat(v, 64); err == nil && f >= 0 {
			return int(f + 0.5), nil
		}
		return 0, fmt.Errorf("<%s> is not a number: %q", field, v)
	}
	var err error
	switch field {
	case "delay":
		m.Delay, err = num()
	case "repeat":
		m.Repeat, err = num()
	case "deadline":
		m.Deadline, err = num()
	case "onconnect":
		m.OnConnect = xmlTrue(v)
	case "shutdown":
		m.Shutdown = xmlTrue(v)
	case "text":
		m.Text = v
	}
	return err
}

func xmlTrue(v string) bool {
	switch strings.ToLower(v) {
	case "1", "true", "yes":
		return true
	}
	return false
}

// LoadMessages reads the file; a missing one is an empty document.
func LoadMessages(path string) (*MessagesDoc, error) {
	data, err := util.ReadFile(path)
	if os.IsNotExist(err) {
		return &MessagesDoc{Messages: []ServerMessage{}}, nil
	}
	if err != nil {
		return nil, err
	}
	return ParseMessages(data)
}

// Validate refuses what DayZ cannot use: an empty text, a negative time.
func (d *MessagesDoc) Validate() error {
	for i, m := range d.Messages {
		if strings.TrimSpace(m.Text) == "" {
			return fmt.Errorf("message %d has no text", i+1)
		}
		if m.Delay < 0 || m.Repeat < 0 || m.Deadline < 0 {
			return fmt.Errorf("message %d: times cannot be negative", i+1)
		}
		if m.Shutdown && m.Deadline == 0 {
			return fmt.Errorf("message %d shuts the server down but has no countdown (deadline)", i+1)
		}
	}
	return nil
}

// msgComment is one kept comment, on its own line (comments the form adds
// have no "<!--" yet and no indentation). Whatever comes in, what goes out
// is one comment XML can read: no "--" inside and no "-" before the "-->" —
// otherwise the file would no longer load, in the panel or in the game.
func msgComment(b *bytes.Buffer, c, indent string) {
	c = strings.ReplaceAll(strings.ReplaceAll(c, "\r\n", "\n"), "\r", "\n")
	body := c
	trimmed := strings.TrimRight(c, " \t\n")
	if i := strings.Index(c, "<!--"); i >= 0 && strings.TrimSpace(c[:i]) == "" && strings.HasSuffix(trimmed, "-->") && len(trimmed) >= i+7 {
		inner := trimmed[i+4 : len(trimmed)-3]
		if !strings.Contains(inner, "--") && !strings.HasSuffix(inner, "-") {
			b.WriteString(trimmed + "\n") // a comment as the file had it
			return
		}
		body, indent = inner, c[:i]
	}
	for strings.Contains(body, "--") {
		body = strings.ReplaceAll(body, "--", "- -")
	}
	if strings.HasSuffix(body, "-") {
		body += " "
	}
	b.WriteString(indent + "<!--" + body + "-->\n")
}

// msgText escapes a message for element text: &, < and > only — DayZ reads
// the file as it is, and "Don&#39;t" is what a player would see.
var msgText = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\r", "")

// Marshal writes the file the way the vanilla one is laid out, with what
// was around and between the messages kept.
func (d *MessagesDoc) Marshal() []byte {
	var b bytes.Buffer
	prolog := strings.ReplaceAll(d.prolog, "\r\n", "\n")
	if strings.TrimSpace(prolog) == "" {
		prolog = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	}
	b.WriteString(prolog + "<messages>\n")
	for _, c := range d.Comments {
		msgComment(&b, c, "    ")
	}
	for _, m := range d.Messages {
		for _, c := range m.Lead {
			msgComment(&b, c, "    ")
		}
		b.WriteString("    <message>\n")
		for _, c := range m.Inner {
			msgComment(&b, c, "        ")
		}
		num := func(tag string, v int) {
			if v > 0 {
				fmt.Fprintf(&b, "        <%s>%d</%s>\n", tag, v, tag)
			}
		}
		num("delay", m.Delay)
		num("repeat", m.Repeat)
		num("deadline", m.Deadline)
		if m.OnConnect {
			b.WriteString("        <onconnect>1</onconnect>\n")
		}
		if m.Shutdown {
			b.WriteString("        <shutdown>1</shutdown>\n")
		}
		// A line break in a message is kept as the character it is.
		b.WriteString("        <text>" + msgText.Replace(strings.TrimSpace(m.Text)) + "</text>\n")
		b.WriteString("    </message>\n")
	}
	for _, c := range d.Tail {
		msgComment(&b, c, "    ")
	}
	b.WriteString("</messages>")
	epilog := strings.ReplaceAll(d.epilog, "\r\n", "\n")
	if epilog == "" {
		epilog = "\n"
	}
	b.WriteString(epilog)
	out := b.Bytes()
	if d.crlf {
		out = bytes.ReplaceAll(out, []byte("\n"), []byte("\r\n"))
	}
	return out
}

// SaveMessages writes the document (atomically).
func SaveMessages(path string, d *MessagesDoc) error {
	if err := d.Validate(); err != nil {
		return err
	}
	return writeAtomic(path, d.Marshal())
}

// ShutdownDeadline is the countdown that ends the server's run: the shortest
// deadline of a message that shuts it down, 0 when none does.
func (d *MessagesDoc) ShutdownDeadline() int {
	m, _ := EndingCountdown(d.Messages)
	return m.Deadline
}

// EndingCountdown is the message whose countdown ends the server's run: the
// shortest of those that shut it down.
func EndingCountdown(list []ServerMessage) (ServerMessage, bool) {
	var best ServerMessage
	for _, m := range list {
		if m.Shutdown && m.Deadline > 0 && (best.Deadline == 0 || m.Deadline < best.Deadline) {
			best = m
		}
	}
	return best, best.Deadline > 0
}

var reTmin = regexp.MustCompile(`(?i)#tmin`)

// CountdownText is a countdown's text with the minutes left.
func CountdownText(text string, left int) string {
	return reTmin.ReplaceAllLiteralString(text, strconv.Itoa(left))
}

// CountdownTemplate is the text with "{m}" for the minutes, as the panel's own
// restart warnings have it.
func CountdownTemplate(text string) string { return reTmin.ReplaceAllLiteralString(text, "{m}") }

var reServerName = regexp.MustCompile(`(?i)#name`)

// WithServerName puts the server's name in for #name.
func WithServerName(text, name string) string {
	return reServerName.ReplaceAllLiteralString(text, name)
}
