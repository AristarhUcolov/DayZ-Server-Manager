// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	dztypes "dayzmanager/internal/types"
)

// The Messages page reads db/messages.xml and writes it back keeping the
// file's own comments; a broken message is refused and changes nothing.
func TestMessagesGetAndSave(t *testing.T) {
	h, dir := testHandlers(t)
	setMission(t, dir, "dayzOffline.chernarusplus")
	p := filepath.Join(dir, "mpmissions", "dayzOffline.chernarusplus", "db", "messages.xml")
	orig := "<?xml version=\"1.0\"?>\n<messages>\n<!-- how to -->\n    <message>\n        <repeat>15</repeat>\n        <text>Hi</text>\n    </message>\n</messages>\n"
	put(t, p, orig)

	rec := httptest.NewRecorder()
	h.messagesGet(rec, httptest.NewRequest("GET", "/api/messages", nil))
	var got struct {
		Exists   bool                    `json:"exists"`
		Messages []dztypes.ServerMessage `json:"messages"`
		Raw      string                  `json:"raw"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || !got.Exists || len(got.Messages) != 1 || got.Messages[0].Repeat != 15 || got.Raw != orig {
		t.Fatalf("get = %d %s", rec.Code, rec.Body.String())
	}

	for _, body := range []string{
		`{"messages":[{"text":"   "}]}`,
		`{"messages":[{"shutdown":true,"text":"bye"}]}`,
		`{"xml":"<messages><message><repeat>x</repeat><text>a</text></message></messages>"}`,
	} {
		rec = httptest.NewRecorder()
		h.messagesSave(rec, httptest.NewRequest("POST", "/api/messages/save", strings.NewReader(body)))
		if rec.Code == 200 {
			t.Errorf("save(%s) = 200, want a refusal", body)
		}
	}
	if b, _ := os.ReadFile(p); string(b) != orig {
		t.Fatal("a refused save changed messages.xml")
	}

	rec = httptest.NewRecorder()
	h.messagesSave(rec, httptest.NewRequest("POST", "/api/messages/save", strings.NewReader(
		`{"messages":[{"delay":2,"onconnect":true,"text":"Welcome to #name"},{"deadline":240,"shutdown":true,"text":"Restart in #tmin min"}]}`)))
	if rec.Code != 200 {
		t.Fatalf("valid save = %d %s", rec.Code, rec.Body.String())
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "<!-- how to -->") || !strings.Contains(string(b), "<deadline>240</deadline>") || strings.Contains(string(b), "<text>Hi</text>") {
		t.Fatalf("written:\n%s", b)
	}
	doc, err := dztypes.LoadMessages(p)
	if err != nil || len(doc.Messages) != 2 || doc.ShutdownDeadline() != 240 {
		t.Fatalf("read back %+v %v", doc, err)
	}
}
