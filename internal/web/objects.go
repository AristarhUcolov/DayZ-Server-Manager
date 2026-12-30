// Copyright (c) 2026 Aristarh Ucolov.
//
// Custom objects: houses, walls and whole places the map does not have. The
// game puts them there itself at every start, from the JSON files that
// cfggameplay.json lists (WorldsData.objectSpawnersArr, paths inside the
// mission) — when enableCfgGameplayFile is on. The page lists those files and
// the ones lying in the mission unused, says which objects the game cannot
// place and why, shows them on the map, and takes in builds in the forms
// people share them (internal/objects).
package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"dayzmanager/internal/objects"
	dztypes "dayzmanager/internal/types"
	"dayzmanager/internal/util"
)

const (
	objectsFolder   = "custom" // of the mission; where new files go
	objectsSection  = "WorldsData"
	objectsKey      = "objectSpawnersArr"
	maxObjectsFile  = 32 << 20
	maxObjectsBatch = 128 << 20
)

func (h *handlers) registerObjects(mux *http.ServeMux) {
	mux.HandleFunc("/api/objects", methods(h.objectsList, http.MethodGet))
	mux.HandleFunc("/api/map/objects", methods(h.mapObjects, http.MethodGet))
	mux.HandleFunc("/api/objects/file", methods(h.objectsFile, http.MethodGet))
	mux.HandleFunc("/api/objects/download", methods(h.objectsDownload, http.MethodGet))
	mux.HandleFunc("/api/objects/toggle", methods(h.objectsToggle, http.MethodPost))
	mux.HandleFunc("/api/objects/enable", methods(h.objectsEnable, http.MethodPost))
	mux.HandleFunc("/api/objects/upload", methods(h.objectsUpload, http.MethodPost))
	mux.HandleFunc("/api/objects/edit", methods(h.objectsEdit, http.MethodPost))
	mux.HandleFunc("/api/objects/delete", methods(h.objectsDelete, http.MethodPost))
	mux.HandleFunc("/api/objects/frominit", methods(h.objectsFromInit, http.MethodPost))
}

// ------------------------------------------------------------------ reading

// parsedObjects is one file, kept until it changes.
type parsedObjects struct {
	mod  time.Time
	size int64
	is   bool // it looks like a list of objects at all
	objs []objects.Object
	err  error // the game cannot read it either
}

type objectsCache struct {
	mu sync.Mutex
	m  map[string]parsedObjects
}

func (h *handlers) readObjects(full string) (parsedObjects, error) {
	st, err := os.Stat(full)
	if err != nil {
		return parsedObjects{}, err
	}
	if st.IsDir() {
		return parsedObjects{}, os.ErrNotExist
	}
	h.objs.mu.Lock()
	p, ok := h.objs.m[full]
	h.objs.mu.Unlock()
	if ok && p.size == st.Size() && p.mod.Equal(st.ModTime()) {
		return p, nil
	}
	p = parsedObjects{mod: st.ModTime(), size: st.Size()}
	data, err := util.ReadFile(full)
	if err != nil {
		return parsedObjects{}, err
	}
	p.is = bytes.Contains(data, []byte(`"Objects"`)) && bytes.Contains(data, []byte(`"name"`))
	p.objs, p.err = objects.Read(data)
	h.objs.mu.Lock()
	if h.objs.m == nil || len(h.objs.m) > 500 {
		h.objs.m = map[string]parsedObjects{}
	}
	h.objs.m[full] = p
	h.objs.mu.Unlock()
	return p, nil
}

type objectFile struct {
	Path  string `json:"path"` // inside the mission
	On    bool   `json:"on"`
	State string `json:"state,omitempty"` // missing, broken, outside, twice (on the list)
	Error string `json:"error,omitempty"`
	Line  int    `json:"line,omitempty"`
	Size  int64  `json:"size,omitempty"`
	MTime int64  `json:"mtime,omitempty"` // Unix milliseconds
	Count int    `json:"count"`
	// Persist: objects the game also saves with the world.
	Persist  int                     `json:"persist,omitempty"`
	Problems map[objects.Problem]int `json:"problems,omitempty"`
	XZ       []float64               `json:"xz,omitempty"`  // x, z, x, z…
	Bad      []int                   `json:"bad,omitempty"` // the numbers of those with a problem

	listed string // as cfggameplay.json spells it
	full   string
	objs   []objects.Object
	probs  []objects.Problem
}

// objectFiles are the files of the active mission: those the game reads, in
// its order, then the ones that lie there unused.
func (h *handlers) objectFiles(md string) ([]*objectFile, error) {
	listed, err := dztypes.GameplayList(filepath.Join(md, "cfggameplay.json"), objectsSection, objectsKey)
	if err != nil {
		return nil, err
	}
	check := func() *objects.Checker {
		c := &objects.Checker{Folders: objects.Folders(h.app.ServerDir)}
		if data, err := h.catalogData(); err == nil {
			c.Known = data.Known
		}
		if m := h.currentMap(); m.sizeKnown {
			c.Size = m.Size
		}
		return c
	}
	var out []*objectFile
	seen := map[string]*objectFile{}
	used := check() // an object may repeat one of another file
	for _, l := range listed {
		f := &objectFile{Path: l, On: true, listed: l}
		rel, ok := missionConfigRel(l)
		there := false
		if ok {
			rel, there = util.FoldPath(md, rel)
			f.Path = rel
		} else {
			f.State = "outside"
		}
		// Listed twice, placed twice: every object repeats.
		if first := seen[strings.ToLower(f.Path)]; first != nil {
			first.State = nonEmpty(first.State, "twice")
			continue
		}
		seen[strings.ToLower(f.Path)] = f
		if there {
			h.loadObjectFile(md, f, used)
		} else if ok {
			f.State = "missing"
		}
		out = append(out, f)
	}
	for _, rel := range h.unusedObjectFiles(md) {
		if seen[strings.ToLower(rel)] == nil {
			f := &objectFile{Path: rel}
			h.loadObjectFile(md, f, check())
			out = append(out, f)
		}
	}
	return out, nil
}

func (h *handlers) loadObjectFile(md string, f *objectFile, c *objects.Checker) {
	f.full = filepath.Join(md, filepath.FromSlash(f.Path))
	p, err := h.readObjects(f.full)
	if err != nil {
		f.State = "missing"
		return
	}
	f.Size, f.MTime = p.size, p.mod.UnixMilli()
	if p.err != nil {
		f.State, f.Error = "broken", p.err.Error()
		if se := (*objects.SyntaxError)(nil); errors.As(p.err, &se) {
			f.Line, f.Error = se.Line, se.Err.Error()
		}
		return
	}
	f.objs, f.Count = p.objs, len(p.objs)
	f.probs = make([]objects.Problem, len(p.objs))
	f.XZ = make([]float64, 0, 2*len(p.objs))
	for i, o := range p.objs {
		f.XZ = append(f.XZ, round1(o.Pos[0]), round1(o.Pos[2]))
		if o.Persist {
			f.Persist++
		}
		if pr := c.Check(o); pr != "" {
			f.probs[i] = pr
			f.Bad = append(f.Bad, i)
			if f.Problems == nil {
				f.Problems = map[objects.Problem]int{}
			}
			f.Problems[pr]++
		}
	}
}

// unusedObjectFiles finds lists of objects in the mission folder.
func (h *handlers) unusedObjectFiles(md string) []string {
	var out []string
	_ = filepath.WalkDir(md, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, rerr := filepath.Rel(md, p)
		if rerr != nil || rel == "." {
			return nil
		}
		if d.IsDir() {
			name := strings.ToLower(d.Name())
			if strings.HasPrefix(name, "storage_") || strings.HasPrefix(name, ".") || strings.Count(rel, string(filepath.Separator)) > 3 {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(p), ".json") {
			return nil
		}
		if info, err := d.Info(); err != nil || info.Size() > maxObjectsFile {
			return nil
		}
		if f, err := h.readObjects(p); err == nil && f.is {
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out
}

// placedObjects is where the files the game reads put something: x, z, x, z…
func (h *handlers) placedObjects(md string) []float64 {
	xz := []float64{}
	listed, _ := dztypes.GameplayList(filepath.Join(md, "cfggameplay.json"), objectsSection, objectsKey)
	for _, l := range listed {
		rel, ok := missionConfigRel(l)
		if !ok {
			continue
		}
		if rel, ok = util.FoldPath(md, rel); !ok {
			continue
		}
		if p, err := h.readObjects(filepath.Join(md, filepath.FromSlash(rel))); err == nil {
			for _, o := range p.objs {
				xz = append(xz, round1(o.Pos[0]), round1(o.Pos[2]))
			}
		}
	}
	return xz
}

// mapObjects is GET /api/map/objects: the custom objects as a layer of every map.
func (h *handlers) mapObjects(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]interface{}{"xz": h.placedObjects(h.activeMissionDir())})
}

func (h *handlers) objectsMission(w http.ResponseWriter) (string, bool) {
	tpl, err := h.missionTemplate()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return "", false
	}
	return dztypes.MissionDir(h.app.ServerDir, tpl), true
}

func objectsError(w http.ResponseWriter, err error) {
	authError(w, http.StatusConflict, "objects.err.gameplay", map[string]interface{}{"message": err.Error()})
}

func (h *handlers) objectsList(w http.ResponseWriter, r *http.Request) {
	md, ok := h.objectsMission(w)
	if !ok {
		return
	}
	out := map[string]interface{}{"map": h.currentMap(), "enabled": h.cfgGameplayEnabled()}
	if dir, err := filepath.Rel(h.app.ServerDir, md); err == nil {
		out["dir"] = filepath.ToSlash(dir)
	}
	files, err := h.objectFiles(md)
	if err != nil {
		out["invalid"] = err.Error() // cfggameplay.json itself
	}
	if files == nil {
		files = []*objectFile{}
	}
	out["files"] = files
	if _, err := h.catalogData(); err != nil {
		out["unchecked"] = true // no configs to look the classes up in
	}
	if data, err := util.ReadFile(filepath.Join(md, "init.c")); err == nil && len(data) < maxObjectsFile {
		if _, objs := objects.TakeCalls(string(data)); len(objs) > 0 {
			out["init"] = len(objs)
		}
	}
	writeJSON(w, out)
}

// findObjectFile is the file of a request, by its path inside the mission.
func (h *handlers) findObjectFile(w http.ResponseWriter, md, rel string) *objectFile {
	files, err := h.objectFiles(md)
	if err != nil {
		objectsError(w, err)
		return nil
	}
	for _, f := range files {
		if strings.EqualFold(f.Path, strings.TrimSpace(rel)) {
			return f
		}
	}
	http.Error(w, "no such file: "+rel, http.StatusNotFound)
	return nil
}

type objectRow struct {
	Name    string          `json:"name"`
	Pos     [3]float64      `json:"pos"`
	YPR     [3]float64      `json:"ypr"`
	Scale   float64         `json:"scale"`
	Persist bool            `json:"persist,omitempty"`
	Custom  string          `json:"custom,omitempty"`
	Problem objects.Problem `json:"problem,omitempty"`
}

func (o objectRow) object() objects.Object {
	return objects.Object{Name: o.Name, Pos: o.Pos, YPR: o.YPR, Scale: o.Scale, Persist: o.Persist, Custom: o.Custom}
}

// objectsFile is GET /api/objects/file?path=: every object of one file.
func (h *handlers) objectsFile(w http.ResponseWriter, r *http.Request) {
	md, ok := h.objectsMission(w)
	if !ok {
		return
	}
	f := h.findObjectFile(w, md, r.URL.Query().Get("path"))
	if f == nil {
		return
	}
	rows := make([]objectRow, len(f.objs))
	for i, o := range f.objs {
		scale := o.Scale
		if scale == 0 {
			scale = 1
		}
		rows[i] = objectRow{o.Name, o.Pos, o.YPR, scale, o.Persist, o.Custom, f.probs[i]}
	}
	writeJSON(w, map[string]interface{}{"path": f.Path, "mtime": f.MTime, "objects": rows})
}

func (h *handlers) objectsDownload(w http.ResponseWriter, r *http.Request) {
	md, ok := h.objectsMission(w)
	if !ok {
		return
	}
	f := h.findObjectFile(w, md, r.URL.Query().Get("path"))
	if f == nil {
		return
	}
	data, err := util.ReadFile(f.full)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(f.full)}))
	_, _ = w.Write(data)
}

// ------------------------------------------------------------------ changing

// listObjectFile puts a file on the game's list or takes it off, and leaves
// the order of the others. on also makes sure the game reads the list at all;
// flagSet: cfggameplay.json was off until now.
func (h *handlers) listObjectFile(md, rel string, on bool) (flagSet bool, err error) {
	gp := filepath.Join(md, "cfggameplay.json")
	if on {
		if err := ensureGameplayFile(gp); err != nil {
			return false, err
		}
	}
	list, err := dztypes.GameplayList(gp, objectsSection, objectsKey)
	if err != nil {
		return false, err
	}
	var kept []string
	found := false
	for _, l := range list {
		clean, ok := missionConfigRel(l)
		if l == rel || (ok && strings.EqualFold(clean, rel)) {
			if !on || found {
				continue // a second line of the same file goes as well
			}
			found = true
		}
		kept = append(kept, l)
	}
	if on && !found {
		kept = append(kept, rel)
	}
	if len(kept) != len(list) || (on && !found) {
		if err := dztypes.SetGameplayList(gp, objectsSection, objectsKey, kept); err != nil {
			return false, err
		}
	}
	if on && !h.cfgGameplayEnabled() {
		flagSet = h.ensureCfgGameplayFlag()
	}
	return flagSet, nil
}

func (h *handlers) objectsToggle(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
		On   bool   `json:"on"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	unlock, ok := h.acquireEdit(w)
	if !ok {
		return
	}
	defer unlock()
	md, ok := h.objectsMission(w)
	if !ok {
		return
	}
	f := h.findObjectFile(w, md, req.Path)
	if f == nil {
		return
	}
	rel := f.Path
	if f.State == "outside" {
		rel = f.listed
	}
	flagSet, err := h.listObjectFile(md, rel, req.On)
	if err != nil {
		objectsError(w, err)
		return
	}
	h.app.Log.Printf("custom objects: %s %s (%s)", f.Path, map[bool]string{true: "on", false: "off"}[req.On], nonEmpty(h.actor(r), "panel"))
	writeJSON(w, map[string]interface{}{"ok": true, "flagSet": flagSet})
}

// objectsEnable turns cfggameplay.json on.
func (h *handlers) objectsEnable(w http.ResponseWriter, r *http.Request) {
	unlock, ok := h.acquireEdit(w)
	if !ok {
		return
	}
	defer unlock()
	if !h.ensureCfgGameplayFlag() {
		http.Error(w, "serverDZ.cfg could not be written", http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

type objectsResult struct {
	Name     string                  `json:"name"` // as it was uploaded
	Path     string                  `json:"path,omitempty"`
	Exists   string                  `json:"exists,omitempty"` // a file of that name with other objects: nothing was written
	Format   string                  `json:"format,omitempty"`
	Count    int                     `json:"count,omitempty"`
	Replaced bool                    `json:"replaced,omitempty"`
	Problems map[objects.Problem]int `json:"problems,omitempty"`
	// What the game's list has no place for (objects.Build).
	Removed    int `json:"removed,omitempty"`
	Attached   int `json:"attached,omitempty"`
	EditorOnly int `json:"editorOnly,omitempty"`
	Traders    int `json:"traders,omitempty"`
	Broken     int `json:"broken,omitempty"`
	// Why nothing came of it: a text's key and what goes into it.
	Error string `json:"error,omitempty"`
	Line  int    `json:"line,omitempty"`
	Why   string `json:"message,omitempty"`
}

// objectsUpload is POST /api/objects/upload: any number of files ("files"), or
// a pasted text ("text") with a name. Everything is written as the game's own
// list and switched on. When a file of that name is there with other objects,
// same=replace puts the new one over it, same=keep beside it; without either
// it is left alone and named in the answer.
func (h *handlers) objectsUpload(w http.ResponseWriter, r *http.Request) {
	if !h.requireEdit(w) { // the lock comes after the upload
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxObjectsBatch)
	mr, err := r.MultipartReader()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	type upload struct {
		name string
		data []byte
	}
	var ups []upload
	fields := map[string]string{}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		data, err := io.ReadAll(io.LimitReader(part, maxObjectsFile+1))
		name := part.FormName()
		file := part.FileName()
		part.Close()
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if len(data) > maxObjectsFile || len(ups) >= 200 {
			http.Error(w, file+": too big", http.StatusRequestEntityTooLarge)
			return
		}
		if name == "files" {
			ups = append(ups, upload{file, data})
		} else {
			fields[name] = string(data)
		}
	}
	if t := fields["text"]; strings.TrimSpace(t) != "" {
		ups = append(ups, upload{nonEmpty(strings.TrimSpace(fields["name"]), "objects"), []byte(t)})
	}
	if len(ups) == 0 {
		http.Error(w, "no files", http.StatusBadRequest)
		return
	}
	unlock, ok := h.acquireEdit(w)
	if !ok {
		return
	}
	defer unlock()
	md, ok := h.objectsMission(w)
	if !ok {
		return
	}
	// A cfggameplay.json that cannot be read would take none of them.
	files, err := h.objectFiles(md)
	if err != nil {
		objectsError(w, err)
		return
	}
	flagSet := false
	results := []objectsResult{}
	for _, u := range ups {
		res := objectsResult{Name: u.name}
		b, err := objects.Import(u.data)
		if err != nil {
			res.Error, res.Why = "objects.err.format", err.Error()
			if se := (*objects.SyntaxError)(nil); errors.As(err, &se) {
				res.Error, res.Line, res.Why = "objects.err.syntax", se.Line, se.Err.Error()
			} else if errors.Is(err, objects.ErrEmpty) {
				res.Error = "objects.err.empty"
			}
			results = append(results, res)
			continue
		}
		res.Format, res.Count = b.Format, len(b.Objects)
		res.Removed, res.Attached, res.EditorOnly, res.Traders, res.Broken = b.Removed, b.Attached, b.EditorOnly, b.Traders, b.Broken
		rel, replaced, err := saveObjectFile(md, files, u.name, b.Objects, fields["same"])
		if errors.Is(err, errObjectsExist) {
			res.Exists = rel
			results = append(results, res)
			continue
		}
		if err == nil {
			res.Path, res.Replaced = rel, replaced
			var set bool
			set, err = h.listObjectFile(md, rel, true)
			flagSet = flagSet || set
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		h.app.Log.Printf("custom objects: %s — %d objects from %s (%s)", rel, len(b.Objects), u.name, nonEmpty(h.actor(r), "panel"))
		results = append(results, res)
	}
	if files, err := h.objectFiles(md); err == nil {
		for i := range results {
			for _, f := range files {
				if results[i].Path != "" && f.Path == results[i].Path {
					results[i].Problems = f.Problems
				}
			}
		}
	}
	writeJSON(w, map[string]interface{}{"results": results, "flagSet": flagSet})
}

var errObjectsExist = errors.New("another file of that name is there")

// saveObjectFile writes a list into the mission's folder for them, under the
// name of what was uploaded — or over the file of that name, wherever it lies
// in the mission. The same list once more is no second file.
func saveObjectFile(md string, files []*objectFile, name string, objs []objects.Object, same string) (rel string, replaced bool, err error) {
	base := objectFileBase(name)
	rel = objectsFolder + "/" + base + ".json"
	for _, f := range files {
		if f.full != "" && f.State != "missing" && strings.EqualFold(path.Base(f.Path), base+".json") {
			rel = f.Path
			break
		}
	}
	data := objects.Write(objs)
	full := filepath.Join(md, filepath.FromSlash(rel))
	switch old, err := util.ReadFile(full); {
	case err == nil && sameObjects(old, data):
		return rel, true, nil
	case err == nil && same == "replace":
		_ = util.BackupBeforeWrite(full)
		return rel, true, writeFileAtomic(full, data)
	case err == nil && same != "keep":
		return rel, false, errObjectsExist
	case err != nil && !os.IsNotExist(err):
		return "", false, err
	case err == nil:
		for i := 2; ; i++ {
			rel = objectsFolder + "/" + base + "-" + strconv.Itoa(i) + ".json"
			full = filepath.Join(md, filepath.FromSlash(rel))
			old, err := util.ReadFile(full)
			if err == nil && sameObjects(old, data) {
				return rel, true, nil
			}
			if os.IsNotExist(err) {
				break
			}
			if err != nil {
				return "", false, err
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return "", false, err
	}
	return rel, false, writeFileAtomic(full, data)
}

// sameObjects: a file holds just this list, however it is laid out.
func sameObjects(file, list []byte) bool {
	if bytes.Equal(file, list) {
		return true
	}
	objs, err := objects.Read(file)
	return err == nil && bytes.Equal(objects.Write(objs), list)
}

// objectFileBase makes a file name the game can open on any system: small
// Latin letters and digits, with Cyrillic spelled out.
func objectFileBase(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	if ext := filepath.Ext(name); len(ext) > 1 && len(ext) <= 5 {
		name = strings.TrimSuffix(name, ext)
	}
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-':
			b.WriteRune(r)
		default:
			if s, ok := cyrillic[r]; ok {
				b.WriteString(s)
			} else if !strings.HasSuffix(b.String(), "_") {
				b.WriteByte('_')
			}
		}
	}
	s := strings.Trim(b.String(), "_-")
	if len(s) > 60 {
		s = strings.Trim(s[:60], "_-")
	}
	return nonEmpty(s, "objects")
}

var cyrillic = map[rune]string{'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "e", 'ж': "zh", 'з': "z", 'и': "i",
	'й': "y", 'к': "k", 'л': "l", 'м': "m", 'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ф': "f", 'х': "h",
	'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "sch", 'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya", 'і': "i", 'ї': "yi", 'є': "ye", 'ґ': "g", 'ў': "u"}

// writeObjects puts a changed list over a file, the old one kept as a backup.
func writeObjects(f *objectFile, objs []objects.Object) error {
	_ = util.BackupBeforeWrite(f.full)
	return writeFileAtomic(f.full, objects.Write(objs))
}

// objectsEdit is POST /api/objects/edit: takes objects out of a file, puts
// them back where they were, or takes off the mark that saves them with the
// world (noPersist). mtime is the file the page has seen.
func (h *handlers) objectsEdit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path   string `json:"path"`
		MTime  int64  `json:"mtime"`
		Remove []int  `json:"remove"`
		Insert []struct {
			At     int       `json:"at"`
			Object objectRow `json:"object"`
		} `json:"insert"`
		NoPersist bool `json:"noPersist"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	h.changeObjects(w, req.Path, func(f *objectFile) ([]objects.Object, bool) {
		if f.MTime != req.MTime {
			authError(w, http.StatusConflict, "objects.err.changed", nil)
			return nil, false
		}
		gone := map[int]bool{}
		for _, i := range req.Remove {
			gone[i] = true
		}
		out := []objects.Object{}
		for i, o := range f.objs {
			if !gone[i] {
				o.Persist = o.Persist && !req.NoPersist
				out = append(out, o)
			}
		}
		sort.SliceStable(req.Insert, func(i, j int) bool { return req.Insert[i].At < req.Insert[j].At })
		for _, in := range req.Insert {
			at := min(max(in.At, 0), len(out))
			out = append(out[:at], append([]objects.Object{in.Object.object()}, out[at:]...)...)
		}
		return out, true
	})
}

func (h *handlers) changeObjects(w http.ResponseWriter, rel string, change func(*objectFile) ([]objects.Object, bool)) {
	unlock, ok := h.acquireEdit(w)
	if !ok {
		return
	}
	defer unlock()
	md, ok := h.objectsMission(w)
	if !ok {
		return
	}
	f := h.findObjectFile(w, md, rel)
	if f == nil {
		return
	}
	if f.objs == nil {
		authError(w, http.StatusConflict, "objects.err.changed", nil)
		return
	}
	objs, ok := change(f)
	if !ok {
		return
	}
	if err := writeObjects(f, objs); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	mtime := int64(0)
	if st, err := os.Stat(f.full); err == nil {
		mtime = st.ModTime().UnixMilli()
	}
	writeJSON(w, map[string]interface{}{"ok": true, "count": len(objs), "removed": len(f.objs) - len(objs), "mtime": mtime})
}

// objectsDelete takes a file off the list and out of the mission; Config
// history keeps its last state.
func (h *handlers) objectsDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	unlock, ok := h.acquireEdit(w)
	if !ok {
		return
	}
	defer unlock()
	md, ok := h.objectsMission(w)
	if !ok {
		return
	}
	f := h.findObjectFile(w, md, req.Path)
	if f == nil {
		return
	}
	rel := f.Path
	if f.State == "outside" {
		rel = f.listed
	}
	if f.On {
		if _, err := h.listObjectFile(md, rel, false); err != nil {
			objectsError(w, err)
			return
		}
	}
	if f.full != "" && f.State != "missing" {
		_ = util.BackupBeforeWrite(f.full)
		if err := util.Remove(f.full); err != nil && !os.IsNotExist(err) {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	h.app.Log.Printf("custom objects: %s deleted (%s)", f.Path, nonEmpty(h.actor(r), "panel"))
	writeJSON(w, map[string]bool{"ok": true})
}

// objectsFromInit moves the objects the mission's init.c places into a file of
// their own, where they can be seen and switched off; their lines stay in the
// script as comments.
func (h *handlers) objectsFromInit(w http.ResponseWriter, r *http.Request) {
	unlock, ok := h.acquireEdit(w)
	if !ok {
		return
	}
	defer unlock()
	md, ok := h.objectsMission(w)
	if !ok {
		return
	}
	initc := filepath.Join(md, "init.c")
	data, err := util.ReadFile(initc)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	script, objs := objects.TakeCalls(string(data))
	if len(objs) == 0 {
		authError(w, http.StatusConflict, "objects.err.empty", nil)
		return
	}
	files, err := h.objectFiles(md)
	if err != nil {
		objectsError(w, err)
		return
	}
	rel, _, err := saveObjectFile(md, files, "init_objects", objs, "keep")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	flagSet, err := h.listObjectFile(md, rel, true)
	if err != nil {
		objectsError(w, err) // the script still places them
		return
	}
	_ = util.BackupBeforeWrite(initc)
	if err := writeFileAtomic(initc, []byte(script)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h.app.Log.Printf("custom objects: %d objects of init.c moved to %s (%s)", len(objs), rel, nonEmpty(h.actor(r), "panel"))
	writeJSON(w, map[string]interface{}{"ok": true, "path": rel, "count": len(objs), "flagSet": flagSet})
}
