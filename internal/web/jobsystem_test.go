// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The pair is read from the <pc> of <jobsystem> and written back in place —
// the rest of dayzsetting.xml untouched — or added where it is missing.
func TestJobSettings(t *testing.T) {
	stock := "<config version=\"1.0\">\n    <video fsaa=\"8\" />\n    <jobsystem globalqueue=\"4096\" threadqueue=\"1024\">\n        <pc maxcores=\"2\" reservedcores=\"1\" />\n        <ps4 threadcount=\"4\" />\n    </jobsystem>\n</config>\n"
	p := filepath.Join(t.TempDir(), "dayzsetting.xml")
	if err := os.WriteFile(p, []byte(stock), 0o644); err != nil {
		t.Fatal(err)
	}
	if m, r, ok := readJobs(p); !ok || m != 2 || r != 1 {
		t.Fatalf("read: %d %d %v", m, r, ok)
	}
	out := writeJobs(stock, 6, 1)
	if !strings.Contains(out, `<pc maxcores="6" reservedcores="1" />`) || !strings.Contains(out, `<video fsaa="8" />`) || !strings.Contains(out, `<ps4 threadcount="4" />`) {
		t.Fatalf("in place:\n%s", out)
	}
	if strings.Count(out, "<pc") != 1 {
		t.Fatal("a second <pc>")
	}
	// No <pc> yet, no <jobsystem> yet, no file at all.
	noPC := "<config>\n <jobsystem globalqueue=\"4096\">\n </jobsystem>\n</config>\n"
	if out := writeJobs(noPC, 4, 1); !strings.Contains(out, `<pc maxcores="4" reservedcores="1" />`) || strings.Index(out, "<pc") > strings.Index(out, "</jobsystem>") {
		t.Fatalf("added pc:\n%s", out)
	}
	if out := writeJobs("<config version=\"1.0\">\n</config>\n", 4, 1); !strings.Contains(out, "<jobsystem") || !strings.Contains(out, `maxcores="4"`) || strings.Index(out, "<jobsystem") > strings.Index(out, "</config>") {
		t.Fatalf("added block:\n%s", out)
	}
	if out := writeJobs("", 3, 1); !strings.Contains(out, `maxcores="3"`) || !strings.HasPrefix(out, "<config") {
		t.Fatalf("new file:\n%s", out)
	}
	// A <pc> with one attribute gets the other.
	if out := writeJobs("<config><jobsystem><pc maxcores=\"2\"/></jobsystem></config>", 5, 2); !strings.Contains(out, `maxcores="5"`) || !strings.Contains(out, `reservedcores="2"`) {
		t.Fatalf("one attribute:\n%s", out)
	}
	for cores, want := range map[int][2]int{1: {1, 0}, 2: {2, 1}, 4: {4, 1}, 16: {8, 1}} {
		if m, r := recommendJobs(cores); m != want[0] || r != want[1] {
			t.Errorf("%d cores: %d/%d", cores, m, r)
		}
	}
}

// A setting set back to "default" (null) leaves the file — DayZ decides again.
func TestServerCfgNullRemovesTheKey(t *testing.T) {
	h, dir := testHandlers(t)
	cfgPath := filepath.Join(dir, "serverDZ.cfg")
	put(t, cfgPath, "hostname = \"x\";\nshotValidation = 0;\nmaxPlayers = 60;\n")
	post := func(body string) {
		t.Helper()
		rec := httptest.NewRecorder()
		h.serverCfg(rec, httptest.NewRequest(http.MethodPost, "/api/servercfg", strings.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("save %s: %d %s", body, rec.Code, rec.Body.String())
		}
	}
	post(`{"shotValidation": null, "respawnTime": 10}`)
	got, _ := os.ReadFile(cfgPath)
	if strings.Contains(string(got), "shotValidation") || !strings.Contains(string(got), "respawnTime = 10;") || !strings.Contains(string(got), "maxPlayers = 60;") {
		t.Fatalf("serverDZ.cfg:\n%s", got)
	}
}
