// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Text from the XML tab is written as typed — its comments where they were
// put — with the file's own CRLF line ends (a browser's textarea gives LF).
func TestMessagesXMLKeepsLineEnds(t *testing.T) {
	h, dir := testHandlers(t)
	setMission(t, dir, "dayzOffline.chernarusplus")
	p := filepath.Join(dir, "mpmissions", "dayzOffline.chernarusplus", "db", "messages.xml")
	put(t, p, "<?xml version=\"1.0\"?>\r\n<messages>\r\n    <message>\r\n        <text>Hi</text>\r\n    </message>\r\n</messages>\r\n")

	typed := "<?xml version=\"1.0\"?>\n<messages>\n    <!-- before -->\n    <message>\n        <repeat>30</repeat>\n        <text>Hi</text>\n    </message>\n    <!-- at the end -->\n</messages>\n"
	body, _ := json.Marshal(map[string]string{"xml": typed})
	rec := httptest.NewRecorder()
	h.messagesSave(rec, httptest.NewRequest("POST", "/api/messages/save", strings.NewReader(string(body))))
	if rec.Code != 200 {
		t.Fatalf("save = %d %s", rec.Code, rec.Body.String())
	}
	b, _ := os.ReadFile(p)
	got := string(b)
	if want := strings.ReplaceAll(typed, "\n", "\r\n"); got != want {
		t.Fatalf("written:\n%q\nwant\n%q", got, want)
	}

	// An LF file stays LF.
	put(t, p, "<messages>\n    <message>\n        <text>Hi</text>\n    </message>\n</messages>\n")
	rec = httptest.NewRecorder()
	h.messagesSave(rec, httptest.NewRequest("POST", "/api/messages/save", strings.NewReader(string(body))))
	if b, _ := os.ReadFile(p); rec.Code != 200 || string(b) != typed {
		t.Fatalf("LF file: %d\n%q", rec.Code, b)
	}
}
