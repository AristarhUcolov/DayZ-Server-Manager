// Copyright (c) 2026 Aristarh Ucolov.
package web

// DayZ's worker threads. dayzsetting.xml next to the server holds the job
// system's <pc maxcores="…" reservedcores="…"/>: DayZ runs maxcores −
// reservedcores worker threads (multithreaded replication among them —
// Bohemia's server configuration page). The server ships with 2 and 1, a
// single worker whatever the machine, and the engine gains nothing past 8
// cores. The panel reads the pair, says what fits the cores DayZServer may
// use, and writes it back without touching the rest of the file.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"dayzmanager/internal/util"
)

type jobSettings struct {
	Found    bool   `json:"found"`
	MaxCores int    `json:"maxcores"`
	Reserved int    `json:"reservedcores"`
	Path     string `json:"path"`
	NumCPU   int    `json:"numCPU"`
	Cores    int    `json:"cores"` // the cores DayZServer may use (its affinity)
	RecMax   int    `json:"recMax"`
	RecRes   int    `json:"recReserved"`
	Running  bool   `json:"running"`
}

var (
	reJobBlock = regexp.MustCompile(`(?is)<jobsystem\b[^>]*>`)
	reJobPC    = regexp.MustCompile(`(?is)<pc\b[^>]*?/?>`)
	reCfgEnd   = regexp.MustCompile(`(?i)</config\s*>`)
)

func xmlAttr(tag, name string) (int, bool) {
	m := regexp.MustCompile(`(?i)\b` + name + `\s*=\s*"\s*(\d+)\s*"`).FindStringSubmatch(tag)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

func setXMLAttr(tag, name string, v int) string {
	re := regexp.MustCompile(`(?i)(\b` + name + `\s*=\s*")[^"]*(")`)
	if re.MatchString(tag) {
		return re.ReplaceAllString(tag, "${1}"+strconv.Itoa(v)+"${2}")
	}
	end := strings.LastIndex(tag, "/>")
	if end < 0 {
		end = strings.LastIndex(tag, ">")
	}
	return strings.TrimRight(tag[:end], " ") + ` ` + name + `="` + strconv.Itoa(v) + `" ` + tag[end:]
}

// jobPC finds the <pc …> element of the <jobsystem> block: its position in
// src, or -1s.
func jobPC(src string) (blockEnd, pcStart, pcEnd int) {
	b := reJobBlock.FindStringIndex(src)
	if b == nil {
		return -1, -1, -1
	}
	closeAt := strings.Index(strings.ToLower(src[b[1]:]), "</jobsystem")
	scope := src[b[1]:]
	if closeAt >= 0 {
		scope = scope[:closeAt]
	}
	p := reJobPC.FindStringIndex(scope)
	if p == nil {
		return b[1], -1, -1
	}
	return b[1], b[1] + p[0], b[1] + p[1]
}

// readJobs reads maxcores and reservedcores (DayZ's defaults when absent).
func readJobs(path string) (maxCores, reserved int, found bool) {
	maxCores, reserved = 2, 1
	data, err := util.ReadFile(path)
	if err != nil {
		return
	}
	src := string(data)
	_, ps, pe := jobPC(src)
	if ps < 0 {
		return
	}
	tag := src[ps:pe]
	if n, ok := xmlAttr(tag, "maxcores"); ok {
		maxCores, found = n, true
	}
	if n, ok := xmlAttr(tag, "reservedcores"); ok {
		reserved = n
	}
	return
}

// writeJobs puts the pair into src (adding what is missing) and returns the
// new text.
func writeJobs(src string, maxCores, reserved int) string {
	if strings.TrimSpace(src) == "" {
		return fmt.Sprintf("<config version=\"1.0\">\n    <jobsystem globalqueue=\"4096\" threadqueue=\"1024\">\n        <pc maxcores=\"%d\" reservedcores=\"%d\" />\n    </jobsystem>\n</config>\n", maxCores, reserved)
	}
	blockEnd, ps, pe := jobPC(src)
	switch {
	case ps >= 0:
		tag := setXMLAttr(setXMLAttr(src[ps:pe], "maxcores", maxCores), "reservedcores", reserved)
		return src[:ps] + tag + src[pe:]
	case blockEnd >= 0:
		return src[:blockEnd] + fmt.Sprintf("\n        <pc maxcores=\"%d\" reservedcores=\"%d\" />", maxCores, reserved) + src[blockEnd:]
	}
	block := fmt.Sprintf("    <jobsystem globalqueue=\"4096\" threadqueue=\"1024\">\n        <pc maxcores=\"%d\" reservedcores=\"%d\" />\n    </jobsystem>\n", maxCores, reserved)
	if loc := reCfgEnd.FindStringIndex(src); loc != nil {
		return src[:loc[0]] + block + src[loc[0]:]
	}
	return src + "\n<config version=\"1.0\">\n" + block + "</config>\n"
}

// recommendJobs: as many cores as DayZServer may use, at most 8 (the engine
// uses no more), one of them kept for the main thread.
func recommendJobs(cores int) (int, int) {
	if cores < 1 {
		cores = 1
	}
	if cores > 8 {
		cores = 8
	}
	if cores == 1 {
		return 1, 0
	}
	return cores, 1
}

const jobSettingsFile = "dayzsetting.xml"

func (h *handlers) jobSettingsPath() string { return filepath.Join(h.app.ServerDir, jobSettingsFile) }

// serverJobs: GET the job system settings, POST {maxcores, reservedcores}.
func (h *handlers) serverJobs(w http.ResponseWriter, r *http.Request) {
	path := h.jobSettingsPath()
	if r.Method == http.MethodPost {
		var req struct {
			MaxCores int `json:"maxcores"`
			Reserved int `json:"reservedcores"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if req.MaxCores < 1 || req.MaxCores > 64 || req.Reserved < 0 || req.Reserved >= req.MaxCores {
			authError(w, http.StatusBadRequest, "perf.jobs.bad", nil)
			return
		}
		unlock, ok := h.acquireEdit(w)
		if !ok {
			return
		}
		defer unlock()
		data, err := util.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if err == nil {
			_ = util.BackupBeforeWrite(path)
		}
		if err := writeFileAtomic(path, []byte(writeJobs(string(data), req.MaxCores, req.Reserved))); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		h.app.Log.Printf("dayzsetting.xml: job system maxcores=%d reservedcores=%d", req.MaxCores, req.Reserved)
	}
	out := jobSettings{Path: path, NumCPU: runtime.NumCPU(), Running: h.app.ServerIsRunning()}
	out.MaxCores, out.Reserved, out.Found = readJobs(path)
	out.Cores = out.NumCPU
	if aff := h.app.Cfg().CPUAffinity; len(aff) > 0 && len(aff) < out.NumCPU {
		out.Cores = len(aff)
	}
	out.RecMax, out.RecRes = recommendJobs(out.Cores)
	writeJSON(w, out)
}
