// Copyright (c) 2026 Aristarh Ucolov.
package web

// Types: <type> entries pasted or imported into a types file (a mod's page
// lists them; admins used to copy them in by hand), and the file itself as a
// download. Entries with a name already in the file replace it — or are left
// out, when the admin keeps the file's own; new ones are added at the end.
// Everything else in the file stays byte-for-byte (SaveTypes).

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	dztypes "dayzmanager/internal/types"
	"dayzmanager/internal/util"
)

// parsePastedTypes reads <type> entries from text: a whole types.xml, or just
// the entries.
func parsePastedTypes(text string) ([]dztypes.Type, error) {
	src := strings.TrimSpace(text)
	if strings.HasPrefix(src, "<?xml") {
		if i := strings.Index(src, "?>"); i >= 0 {
			src = strings.TrimSpace(src[i+2:])
		}
	}
	if !strings.Contains(strings.ToLower(src), "<types") {
		src = "<types>\n" + src + "\n</types>"
	}
	dec := xml.NewDecoder(strings.NewReader(src))
	dec.Strict = false
	dec.AutoClose = xml.HTMLAutoClose
	dec.Entity = xml.HTMLEntity
	var doc dztypes.TypesDoc
	if err := dec.Decode(&doc); err != nil && err != io.EOF {
		return nil, fmt.Errorf("not types XML: %w", err)
	}
	// One entry per name: a later one wins, as it would in the file.
	seen := map[string]int{}
	var out []dztypes.Type
	for _, t := range doc.Types {
		t.Name = strings.TrimSpace(t.Name)
		if t.Name == "" {
			continue
		}
		if i, ok := seen[strings.ToLower(t.Name)]; ok {
			out[i] = t
			continue
		}
		seen[strings.ToLower(t.Name)] = len(out)
		out = append(out, t)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no <type name=\"…\"> entries found")
	}
	return out, nil
}

// typesMerge: POST {file, xml, keep, dryRun} — keep leaves entries the file
// already has as they are; dryRun only counts.
func (h *handlers) typesMerge(w http.ResponseWriter, r *http.Request) {
	var req struct {
		File   string `json:"file"`
		XML    string `json:"xml"`
		Keep   bool   `json:"keep"`
		DryRun bool   `json:"dryRun"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20)).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	pasted, err := parsePastedTypes(req.XML)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	merge := func(doc *dztypes.TypesDoc) (added, replaced, kept []string) {
		for _, t := range pasted {
			if doc.Find(t.Name) != nil {
				if req.Keep {
					kept = append(kept, t.Name)
					continue
				}
				replaced = append(replaced, t.Name)
			} else {
				added = append(added, t.Name)
			}
			if !req.DryRun {
				doc.Upsert(t)
			}
		}
		return
	}
	reply := func(added, replaced, kept []string) {
		writeJSON(w, map[string]interface{}{"added": nz(added), "replaced": nz(replaced), "kept": nz(kept)})
	}
	if req.DryRun {
		doc, _, err := h.loadTypesFile(req.File)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		reply(merge(doc))
		return
	}
	unlock, ok := h.acquireEdit(w)
	if !ok {
		return
	}
	defer unlock()
	doc, path, err := h.loadTypesFile(req.File)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	added, replaced, kept := merge(doc)
	if len(added)+len(replaced) > 0 {
		_ = util.BackupBeforeWrite(path)
		if err := dztypes.SaveTypes(path, doc); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	reply(added, replaced, kept)
}

func nz(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// typesExport: GET ?file= — the types file as a download.
func (h *handlers) typesExport(w http.ResponseWriter, r *http.Request) {
	_, path, err := h.loadTypesFile(r.URL.Query().Get("file"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	data, err := util.ReadFile(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	name := filepath.Base(path)
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+strings.ReplaceAll(name, `"`, "")+`"`)
	var mod time.Time
	if st, err := os.Stat(path); err == nil {
		mod = st.ModTime()
	}
	http.ServeContent(w, r, name, mod, bytes.NewReader(data))
}
