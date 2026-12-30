// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"dayzmanager/internal/app"
	"dayzmanager/internal/config"
	srvpkg "dayzmanager/internal/server"
)

// fakeItem is one Workshop item of the stand-in Steam: what its page says
// (Manifest) and what a download brings.
type fakeItem struct {
	Title    string `json:"title"`
	Manifest string `json:"manifest"`
	Body     string `json:"body"`
	Fail     string `json:"fail"` // the reason a download fails with
}

// fakeSteamCMD plays SteamCMD: it "downloads" the items of workshop.json next
// to it into its content folder and keeps Steam's manifest file, as the real
// one does.
func fakeSteamCMD(dir string, args []string) int {
	items := map[string]fakeItem{}
	data, _ := os.ReadFile(filepath.Join(dir, "workshop.json"))
	_ = json.Unmarshal(data, &items)
	fmt.Print("Logging in using cached credentials.\nLogging in user 'bob' [U:1:1] to Steam Public...OK\nWaiting for user info...OK\n")
	ws := filepath.Join(dir, "steamapps", "workshop")
	have := map[string]string{}
	haveFile := filepath.Join(dir, "have.json")
	if b, err := os.ReadFile(haveFile); err == nil {
		_ = json.Unmarshal(b, &have)
	}
	for i := 0; i+2 < len(args); i++ {
		if args[i] != "+workshop_download_item" {
			continue
		}
		id := args[i+2]
		it, ok := items[id]
		if !ok || it.Fail != "" {
			why := it.Fail
			if why == "" {
				why = "File Not Found"
			}
			fmt.Printf("Downloading item %s ...\nERROR! Download item %s failed (%s).\n", id, id, why)
			continue
		}
		dst := filepath.Join(ws, "content", "221100", id)
		_ = os.RemoveAll(dst)
		for rel, body := range map[string]string{
			"meta.cpp":     fmt.Sprintf("protocol = 1;\npublishedid = %s;\nname = \"%s\";\n", id, it.Title),
			"addons/a.pbo": it.Body, "keys/" + it.Title + ".bikey": "key",
		} {
			p := filepath.Join(dst, filepath.FromSlash(rel))
			_ = os.MkdirAll(filepath.Dir(p), 0o755)
			_ = os.WriteFile(p, []byte(body), 0o644)
		}
		have[id] = it.Manifest
		fmt.Printf("Downloading item %s ...\nSuccess. Downloaded item %s to \"%s\" (%d bytes)\n", id, id, dst, len(it.Body))
	}
	b, _ := json.Marshal(have)
	_ = os.WriteFile(haveFile, b, 0o644)
	var acf strings.Builder
	acf.WriteString("\"AppWorkshop\"\n{\n\t\"appid\"\t\t\"221100\"\n\t\"WorkshopItemsInstalled\"\n\t{\n")
	for id, m := range have {
		fmt.Fprintf(&acf, "\t\t\"%s\"\n\t\t{\n\t\t\t\"size\"\t\t\"1\"\n\t\t\t\"timeupdated\"\t\t\"1700000000\"\n\t\t\t\"manifest\"\t\t\"%s\"\n\t\t}\n", id, m)
	}
	acf.WriteString("\t}\n}\n")
	_ = os.WriteFile(filepath.Join(ws, "appworkshop_221100.acf"), []byte(acf.String()), 0o644)
	return 0
}

// fakeSteam answers the Workshop's web API from the same items.
type fakeSteam struct{ file string }

func (f fakeSteam) RoundTrip(r *http.Request) (*http.Response, error) {
	if !strings.Contains(r.URL.Path, "GetPublishedFileDetails") {
		return nil, errors.New("not in this test: " + r.URL.String())
	}
	items := map[string]fakeItem{}
	data, _ := os.ReadFile(f.file)
	_ = json.Unmarshal(data, &items)
	body, _ := io.ReadAll(r.Body)
	form, _ := url.ParseQuery(string(body))
	details := []map[string]interface{}{}
	for k, v := range form {
		if !strings.HasPrefix(k, "publishedfileids") {
			continue
		}
		it, ok := items[v[0]]
		d := map[string]interface{}{"publishedfileid": v[0], "result": 9}
		if ok {
			d = map[string]interface{}{"publishedfileid": v[0], "result": 1, "title": it.Title, "time_updated": 1700000000,
				"file_size": len(it.Body), "consumer_app_id": 221100, "hcontent_file": it.Manifest}
		}
		details = append(details, d)
	}
	out, _ := json.Marshal(map[string]interface{}{"response": map[string]interface{}{"resultcount": len(details), "publishedfiledetails": details}})
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(out))), Request: r}, nil
}

type steamRig struct {
	t *testing.T
	h *handlers
	a *app.App
}

// newSteamRig is a server whose mods come from the Workshop through the
// panel's SteamCMD (both stand-ins).
func newSteamRig(t *testing.T) *steamRig {
	h, a := twoMaps(t)
	h.server = &Server{app: a, h: h}
	r := &steamRig{t, h, a}
	exe := "steamcmd.exe"
	if runtime.GOOS != "windows" {
		exe = "steamcmd.sh"
	}
	copySelf(t, filepath.Join(r.dir(), exe))
	old := http.DefaultClient.Transport
	http.DefaultClient.Transport = fakeSteam{filepath.Join(r.dir(), "workshop.json")}
	t.Cleanup(func() { http.DefaultClient.Transport = old })
	if err := a.MutateConfig(func(c *config.Manager) error {
		c.ModSource, c.SteamUser = config.ModSourceSteamCMD, "bob"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	h.syncSteamCMDSource()
	return r
}

func (r *steamRig) dir() string { return filepath.Join(r.a.ManagerDir, "steamcmd") }

func (r *steamRig) publish(items map[string]fakeItem) {
	r.t.Helper()
	b, _ := json.Marshal(items)
	put(r.t, filepath.Join(r.dir(), "workshop.json"), string(b))
}

func (r *steamRig) body(mod string) string { return read(r.t, r.a.ServerDir, mod, "addons", "a.pbo") }

// run starts a SteamCMD job through its handler and returns how its items end.
func (r *steamRig) run(fn http.HandlerFunc, body string) map[string]string {
	r.t.Helper()
	if code, out := post(fn, body); code != 200 {
		r.t.Fatalf("%s: %d %v", body, code, out)
	}
	st := r.h.ws()
	// Generous: the stand-in is a copy of this whole test program, and a busy
	// computer needs long to start it for the first time.
	for end := time.Now().Add(90 * time.Second); time.Now().Before(end); time.Sleep(30 * time.Millisecond) {
		st.mu.Lock()
		if st.job != nil && st.job.State != "running" {
			out := map[string]string{}
			for _, it := range st.job.Items {
				out[it.Mod] = strings.TrimSpace(it.State + " " + it.Error)
			}
			st.mu.Unlock()
			return out
		}
		st.mu.Unlock()
	}
	r.t.Fatal("SteamCMD did not finish")
	return nil
}

func updates(list []srvpkg.ModUpdate) []string {
	var out []string
	for _, u := range list {
		out = append(out, u.Name)
	}
	sort.Strings(out)
	return out
}

// Workshop mods with the server running: new ones go in at once, the ones it
// has loaded wait for the restart — downloaded, so it only copies them.
func TestWorkshopWhileTheServerRuns(t *testing.T) {
	r := newSteamRig(t)
	r.publish(map[string]fakeItem{"1000001": {Title: "CF", Manifest: "11", Body: "one"}, "1000002": {Title: "Tools", Manifest: "21", Body: "one"},
		"1000003": {Title: "Extra", Manifest: "31", Body: "one"}})
	if got := r.run(r.h.wsDownload, `{"items":[{"id":"1000001"},{"id":"1000002"}]}`); !reflect.DeepEqual(got, map[string]string{"@CF": "done", "@Tools": "done"}) {
		t.Fatalf("first install: %v", got)
	}
	if m := r.a.Cfg().Mods; !reflect.DeepEqual(m, []string{"@CF", "@Tools"}) {
		t.Fatalf("mods = %v", m)
	}
	runServer(t, r.h, r.a)

	if got := r.run(r.h.wsDownload, `{"items":[{"id":"1000003"}]}`); got["@Extra"] != "done" || r.body("@Extra") != "one" {
		t.Fatalf("a new mod: %v", got)
	}
	r.publish(map[string]fakeItem{"1000001": {Title: "CF", Manifest: "12", Body: "two"}, "1000002": {Title: "Tools", Manifest: "21", Body: "one"},
		"1000003": {Title: "Extra", Manifest: "32", Body: "two"}})
	if got := r.run(r.h.wsSync, `{}`); !reflect.DeepEqual(got, map[string]string{"@CF": "waiting", "@Extra": "done"}) {
		t.Fatalf("sync: %v", got)
	}
	if r.body("@CF") != "one" || r.body("@Extra") != "two" {
		t.Fatalf("CF %s, Extra %s", r.body("@CF"), r.body("@Extra"))
	}
	if ch := r.h.stagedChange(); ch == nil || !reflect.DeepEqual(ch.Mods, []string{"@CF"}) {
		t.Fatalf("staged %+v", ch)
	}
	killServer(t, r.a)
	startServer(t, r.a)
	if r.body("@CF") != "two" || r.h.stagedChange() != nil {
		t.Fatalf("after the restart: CF %s, staged %+v", r.body("@CF"), r.h.stagedChange())
	}
	rows, err := r.h.workshopRows(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.Newer || row.Copy {
			t.Errorf("%s still counts as outdated", row.Mod)
		}
	}
}

// The automatic update: found and downloaded while the server runs, copied in
// the restart. A mod Steam does not deliver holds nothing up and says why.
func TestAutomaticWorkshopUpdate(t *testing.T) {
	r := newSteamRig(t)
	v1 := map[string]fakeItem{"1000001": {Title: "CF", Manifest: "11", Body: "one"}, "1000002": {Title: "Tools", Manifest: "21", Body: "one"},
		"1000003": {Title: "Off", Manifest: "31", Body: "one"}}
	r.publish(v1)
	r.run(r.h.wsDownload, `{"items":[{"id":"1000001"},{"id":"1000002"},{"id":"1000003"}]}`)
	on := []string{"@CF", "@Tools"}
	if err := r.a.MutateConfig(func(c *config.Manager) error { c.Mods = on; return nil }); err != nil {
		t.Fatal(err)
	}
	runServer(t, r.h, r.a)
	ctx := context.Background()
	scan, err := r.h.workshopScan(ctx, on)
	if err != nil || scan.Checked != 2 || len(scan.Outdated) != 0 {
		t.Fatalf("up to date: %+v %v", scan, err)
	}
	r.publish(map[string]fakeItem{"1000001": {Title: "CF", Manifest: "12", Body: "two"}, "1000002": {Title: "Tools", Manifest: "22", Fail: "Access Denied"},
		"1000003": {Title: "Off", Manifest: "32", Body: "two"}})
	// The mod that is switched off is no reason to restart.
	scan, err = r.h.workshopScan(ctx, on)
	if err != nil || !reflect.DeepEqual(updates(scan.Outdated), on) {
		t.Fatalf("scan: %+v %v", scan, err)
	}
	ready, err := r.h.workshopFetch(ctx, scan.Outdated)
	if !reflect.DeepEqual(updates(ready), []string{"@CF"}) || err == nil || !strings.Contains(err.Error(), "@Tools: Access Denied") {
		t.Fatalf("fetch: %v, %v", updates(ready), err)
	}
	if r.body("@CF") != "one" {
		t.Fatal("copied under the running server")
	}
	killServer(t, r.a)
	updated, err := r.h.workshopInRestart(ctx, false)
	if err != nil || !reflect.DeepEqual(updated, []string{"@CF"}) || r.body("@CF") != "two" || r.body("@Tools") != "one" {
		t.Fatalf("restart: %v %v, CF %s", updated, err, r.body("@CF"))
	}
	// Nothing left to copy: the next restart has nothing to do for it.
	if updated, err = r.h.workshopInRestart(ctx, false); err != nil || len(updated) != 0 {
		t.Fatalf("again: %v %v", updated, err)
	}
}
