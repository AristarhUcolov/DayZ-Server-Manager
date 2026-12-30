// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"dayzmanager/internal/app"
)

// Every sleep since the admin last closed the notice is shown, not only the
// last one.
func TestSleepsAreShownUntilClosed(t *testing.T) {
	h, _, _ := vehicleFixture(t)
	ask := func(method, body string) []app.Sleep {
		t.Helper()
		rec := httptest.NewRecorder()
		h.appLastExit(rec, httptest.NewRequest(method, "/api/app/lastexit", strings.NewReader(body)))
		var out struct {
			Sleeps []app.Sleep `json:"sleeps"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%v: %s", err, rec.Body)
		}
		return out.Sleeps
	}
	if got := ask("GET", ""); got == nil || len(got) != 0 {
		t.Fatalf("before any sleep: %v", got)
	}
	from := time.Date(2026, 12, 29, 22, 12, 0, 0, time.Local)
	app.NoteSleep(app.Sleep{From: from, To: from.Add(95 * time.Minute), Lid: true})
	app.NoteSleep(app.Sleep{From: from.Add(98 * time.Minute), To: from.Add(108 * time.Minute)})
	got := ask("GET", "")
	if len(got) != 2 || !got[0].From.Equal(from) || !got[0].Lid || got[1].Lid {
		t.Fatalf("%+v", got)
	}
	if got := ask("POST", `{"what":"sleep"}`); len(got) != 0 {
		t.Fatalf("closed, still shown: %+v", got)
	}
	app.NoteSleep(app.Sleep{From: from.Add(5 * time.Hour), To: from.Add(6 * time.Hour)})
	if got := ask("GET", ""); len(got) != 1 || !got[0].To.Equal(from.Add(6*time.Hour)) {
		t.Fatalf("the next one: %+v", got)
	}
}
