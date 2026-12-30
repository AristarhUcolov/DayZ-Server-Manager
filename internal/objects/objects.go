// Copyright (c) 2026 Aristarh Ucolov.
//
// Package objects reads the files with extra objects for a DayZ map — houses,
// walls, whole bases the map does not have — and writes the one kind the game
// takes without any mod: the object spawner's JSON (3_Game/ObjectSpawner.c),
// a list of {name, pos, ypr, scale}, switched on in cfggameplay.json.
//
// Builders pass their work around in other forms: the project file of DayZ
// Editor (.dze, binary or JSON), the .map lists of DayZ Expansion, SpawnObject
// lines for init.c, the scene of the offline mode. All of them hold the same
// facts; what the game's own list has no place for — objects of the map that
// were taken away, items attached to an object — is counted, so that the admin
// is told.
package objects

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"dayzmanager/internal/util"
)

// Object is one entry of the list.
type Object struct {
	Name  string     // a class, or the path of a plant or rock model
	Pos   [3]float64 // x, height, z
	YPR   [3]float64 // yaw, pitch, roll
	Scale float64    // 0 counts as 1
	// Persist: the game saves the object with the world and still places it
	// again at every start (enableCEPersistency).
	Persist bool
	Custom  string // customString, for the object's own script
}

// Formats a file can have.
const (
	Spawner   = "spawner"   // the game's own
	Editor    = "editor"    // DayZ Editor, .dze
	Init      = "init"      // SpawnObject("…", "x y z", "y p r"); of an init.c
	Expansion = "expansion" // Class|x y z|y p r
	Offline   = "offline"   // Community Offline Mode
)

// Build is what a file holds.
type Build struct {
	Format  string
	Objects []Object
	// Left out, because the game's list has no place for it:
	Removed    int // objects of the map the build takes away
	Attached   int // objects that carry others (these stay, without them)
	EditorOnly int // helpers the author meant for the editor alone
	Traders    int // traders of Expansion, which reads them from its own files
	Broken     int // lines that name an object and cannot be read
}

// ErrFormat: the file is none of the known kinds. ErrEmpty: it is, and holds
// no objects.
var (
	ErrFormat = errors.New("not a file with objects")
	ErrEmpty  = errors.New("no objects in the file")
)

// SyntaxError is a JSON file the game cannot read either.
type SyntaxError struct {
	Line int
	Err  error
}

func (e *SyntaxError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("line %d: %v", e.Line, e.Err)
	}
	return e.Err.Error()
}

func (e *SyntaxError) Unwrap() error { return e.Err }

var bom = []byte("\xef\xbb\xbf")

// Read reads the game's own list the way the game does: strictly.
func Read(data []byte) ([]Object, error) {
	var doc struct {
		Objects []spawnerObject `json:"Objects"`
	}
	if err := decode(bytes.TrimPrefix(data, bom), &doc); err != nil {
		return nil, err
	}
	out := make([]Object, len(doc.Objects))
	for i, o := range doc.Objects {
		out[i] = o.object()
	}
	return out, nil
}

// Import reads a file of any kind, and forgives what people do to such files
// by hand (comments, a comma too many).
func Import(data []byte) (*Build, error) {
	data = bytes.TrimPrefix(data, bom)
	var b *Build
	var err error
	t := bytes.TrimSpace(data)
	if bytes.HasPrefix(t, []byte("//")) || bytes.HasPrefix(t, []byte("/*")) { // a note above the list
		if c := bytes.TrimSpace(util.LenientJSON(t)); len(c) > 0 && c[0] == '{' {
			t = c
		}
	}
	switch {
	case bytes.HasPrefix(data, editorMark):
		b, err = readEditor(data)
	case len(t) > 0 && (t[0] == '{' || t[0] == '['):
		b, err = readJSON(t)
	case !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0:
		return nil, ErrFormat
	default:
		b, err = readText(string(data))
	}
	if err != nil {
		return nil, err
	}
	for i := range b.Objects {
		tidy(&b.Objects[i])
	}
	if len(b.Objects) == 0 {
		return b, ErrEmpty
	}
	return b, nil
}

// tidy writes an object the way the game wants it: the case of the folders it
// checks model paths against, and a scale that is 1 but for the noise of the
// editor's rounding (the game only leaves a scale of exactly 1 alone).
func tidy(o *Object) {
	o.Name = strings.TrimSpace(o.Name)
	if IsModel(o.Name) {
		low := strings.ReplaceAll(strings.ToLower(o.Name), `\`, "/")
		low = strings.TrimPrefix(low, "/")
		for _, f := range DefaultFolders {
			if strings.HasPrefix(low, strings.ToLower(f)+"/") {
				o.Name = f + low[len(f):]
				break
			}
		}
	}
	if math.Abs(o.Scale-1) < 0.0005 || o.Scale <= 0 {
		o.Scale = 1
	}
}

// Write renders the list for the game, an object to a line.
func Write(objs []Object) []byte {
	var b bytes.Buffer
	b.WriteString("{\n    \"Objects\": [")
	for i, o := range objs {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString("\n        {\"name\": " + quote(o.Name) + ", \"pos\": " + vec(o.Pos) + ", \"ypr\": " + vec(o.YPR))
		scale := o.Scale
		if scale == 0 {
			scale = 1
		}
		persist := "0"
		if o.Persist {
			persist = "1"
		}
		b.WriteString(", \"scale\": " + num(scale) + ", \"enableCEPersistency\": " + persist)
		if o.Custom != "" {
			b.WriteString(", \"customString\": " + quote(o.Custom))
		}
		b.WriteByte('}')
	}
	b.WriteString("\n    ]\n}\n")
	return b.Bytes()
}

func quote(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSpace(b.String())
}

// num writes a number as the game holds it (32 bits) and never with an
// exponent.
func num(v float64) string {
	if v == 0 {
		return "0" // not -0
	}
	return strconv.FormatFloat(v, 'f', -1, 32)
}

func vec(v [3]float64) string { return "[" + num(v[0]) + ", " + num(v[1]) + ", " + num(v[2]) + "]" }

// ------------------------------------------------------------------ JSON

type spawnerObject struct {
	Name    string    `json:"name"`
	Pos     []float64 `json:"pos"`
	YPR     []float64 `json:"ypr"`
	Scale   float64   `json:"scale"`
	Persist flag      `json:"enableCEPersistency"`
	Custom  string    `json:"customString"`
}

func (o spawnerObject) object() Object {
	return Object{Name: o.Name, Pos: three(o.Pos), YPR: three(o.YPR), Scale: o.Scale, Persist: bool(o.Persist), Custom: o.Custom}
}

func three(v []float64) (out [3]float64) {
	copy(out[:], v)
	return out
}

// flag is a yes or no, which the game writes as 1/0 and people as true/false.
type flag bool

func (f *flag) UnmarshalJSON(data []byte) error {
	switch s := strings.Trim(string(data), `"`); s {
	case "1", "true":
		*f = true
	case "0", "false", "null", "":
		*f = false
	default:
		n, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return fmt.Errorf("enableCEPersistency: %s is neither 1 nor 0", s)
		}
		*f = n != 0
	}
	return nil
}

// vector is a position or a rotation: [x, y, z], or the game's "x y z".
type vector [3]float64

func (v *vector) UnmarshalJSON(data []byte) error {
	var list []float64
	if json.Unmarshal(data, &list) == nil {
		*v = three(list)
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	t, ok := triple(s)
	if !ok {
		return fmt.Errorf("%q is not a position", s)
	}
	*v = t
	return nil
}

type editorObject struct {
	Type        string            `json:"Type"`
	Position    vector            `json:"Position"`
	Orientation vector            `json:"Orientation"`
	Scale       float64           `json:"Scale"`
	EditorOnly  flag              `json:"EditorOnly"`
	Attachments []json.RawMessage `json:"Attachments"`
}

func decode(data []byte, v interface{}) error {
	err := json.Unmarshal(data, v)
	if err == nil {
		return nil
	}
	e := &SyntaxError{Err: err}
	if se := (*json.SyntaxError)(nil); errors.As(err, &se) {
		e.Line = util.LineAt(data, se.Offset)
	} else if te := (*json.UnmarshalTypeError)(nil); errors.As(err, &te) {
		e.Line = util.LineAt(data, te.Offset)
	}
	return e
}

func readJSON(data []byte) (*Build, error) {
	if !json.Valid(data) {
		if clean := util.LenientJSON(data); json.Valid(clean) {
			data = clean
		}
	}
	if data[0] == '[' { // the list without the object around it
		data = append(append([]byte(`{"Objects":`), data...), '}')
	}
	var doc struct {
		Objects  []spawnerObject   `json:"Objects"`
		Editor   []editorObject    `json:"EditorObjects"`
		Hidden   []json.RawMessage `json:"EditorHiddenObjects"`
		Deleted  []json.RawMessage `json:"EditorDeletedObjects"`
		Deleted2 []json.RawMessage `json:"DeletedObjects"`
		Scene    []struct {
			Name string `json:"param1"`
			Pos  vector `json:"param2"`
			YPR  vector `json:"param3"`
		} `json:"m_SceneObjects"`
	}
	if err := decode(data, &doc); err != nil {
		return nil, err
	}
	b := &Build{}
	switch {
	case doc.Editor != nil || doc.Hidden != nil || doc.Deleted != nil:
		b.Format, b.Removed = Editor, len(doc.Hidden)+len(doc.Deleted)+len(doc.Deleted2)
		for _, o := range doc.Editor {
			b.add(Object{Name: o.Type, Pos: o.Position, YPR: o.Orientation, Scale: o.Scale}, bool(o.EditorOnly), len(o.Attachments) > 0)
		}
	case doc.Scene != nil:
		b.Format = Offline
		for _, o := range doc.Scene {
			b.add(Object{Name: o.Name, Pos: o.Pos, YPR: o.YPR}, false, false)
		}
	case doc.Objects != nil:
		b.Format = Spawner
		for _, o := range doc.Objects {
			b.add(o.object(), false, false)
		}
	default:
		return nil, ErrFormat
	}
	return b, nil
}

func (b *Build) add(o Object, editorOnly, attached bool) {
	switch {
	case editorOnly:
		b.EditorOnly++
	case strings.TrimSpace(o.Name) == "":
		b.Broken++
	default:
		if attached {
			b.Attached++
		}
		b.Objects = append(b.Objects, o)
	}
}

// ------------------------------------------------------- DayZ Editor, binary

// editorMark is how the editor's own save begins: a string of 12 characters.
var editorMark = append([]byte{12, 0, 0, 0}, "EditorBinned"...)

// readEditor reads the project file: a version, the map, the camera, the
// objects, then the objects of the map the build takes away. Every version
// added fields to an object and none says how long one is, so the newest
// layout is tried first and has to use up the file to the last byte.
func readEditor(data []byte) (*Build, error) {
	var firstErr error
	for _, model := range []bool{true, false} {
		b, left, err := readEditorAs(data, model)
		if err == nil && left == 0 {
			return b, nil
		}
		if err == nil {
			err = fmt.Errorf("%d bytes left over", left)
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	return nil, fmt.Errorf("DayZ Editor file: %w", firstErr)
}

func readEditorAs(data []byte, model bool) (b *Build, left int, err error) {
	r := &binReader{data: data, at: len(editorMark)}
	defer func() {
		if e := recover(); e != nil {
			be, ok := e.(binError)
			if !ok {
				panic(e)
			}
			b, err = nil, be
		}
	}()
	version := r.int()
	if version < 1 || version > 100 {
		r.fail("an unknown version")
	}
	r.str() // the map
	r.vec() // the camera
	b = &Build{Format: Editor}
	for i, n := 0, r.count(40); i < n; i++ {
		o := Object{Name: r.str()}
		r.str() // the name shown in the editor
		o.Pos, o.YPR, o.Scale = r.vec(), r.vec(), r.float()
		r.int() // flags
		attached, editorOnly := false, false
		if version >= 2 {
			for k, m := 0, r.count(4); k < m; k++ {
				r.str()
				attached = true
			}
			for k, m := 0, r.count(8); k < m; k++ {
				r.str()
				r.param(r.str())
			}
		}
		if version >= 3 {
			editorOnly = r.int() != 0
			r.int() // locked
			r.int() // takes damage
			r.int() // simulated
		}
		if model && version >= 4 {
			r.str() // its model file
		}
		b.add(o, editorOnly, attached)
	}
	b.Removed = r.count(24)
	for i := 0; i < b.Removed; i++ {
		r.str()
		r.vec()
		r.int()
	}
	return b, len(data) - r.at, nil
}

type binError string

func (e binError) Error() string { return string(e) }

type binReader struct {
	data []byte
	at   int
}

func (r *binReader) fail(why string) { panic(binError(fmt.Sprintf("%s at byte %d", why, r.at))) }

func (r *binReader) take(n int) []byte {
	if n < 0 || r.at+n > len(r.data) {
		r.fail("the file ends too early")
	}
	r.at += n
	return r.data[r.at-n : r.at]
}

func (r *binReader) int() int       { return int(int32(binary.LittleEndian.Uint32(r.take(4)))) }
func (r *binReader) float() float64 { return float64(math.Float32frombits(uint32(r.int()))) }

func (r *binReader) str() string {
	n := r.int()
	if n < 0 || n > 4096 {
		r.fail("a text that is none")
	}
	return string(r.take(n))
}

func (r *binReader) vec() (out [3]float64) {
	if r.int() != 3 {
		r.fail("a position that is none")
	}
	for i := range out {
		out[i] = r.float()
		if math.IsNaN(out[i]) || math.IsInf(out[i], 0) {
			r.fail("a position that is none")
		}
	}
	return out
}

// count reads the length of a list whose entries take least bytes each.
func (r *binReader) count(least int) int {
	n := r.int()
	if n < 0 || n > (len(r.data)-r.at)/least {
		r.fail("a list that is none")
	}
	return n
}

// param skips a value another mod keeps with an object:
// "SerializableParam1<string>".
func (r *binReader) param(typ string) {
	_, args, ok := strings.Cut(strings.TrimSuffix(strings.TrimSpace(typ), ">"), "<")
	if !ok {
		r.fail("a value of an unknown kind")
	}
	for _, a := range strings.Split(args, ",") {
		switch strings.TrimSpace(a) {
		case "string":
			r.str()
		case "vector":
			r.vec()
		case "int", "float", "bool":
			r.int()
		default:
			r.fail("a value of an unknown kind")
		}
	}
}

// ------------------------------------------------------------------ text

var (
	// SpawnObject("Land_X", "1 2 3", "0 0 0"); — whatever the function is
	// called, as every server has its own: a name and two triples of numbers.
	reCall = regexp.MustCompile(`[A-Za-z_]\w*\s*\(\s*"([^"\n]+)"\s*,\s*(?:"([^"\n]*)"|Vector\s*\(([^)\n]*)\))\s*,\s*(?:"([^"\n]*)"|Vector\s*\(([^)\n]*)\))\s*(?:,\s*([-+\d.]+)f?)?`)
	// ExpansionATM_1|3684.09 402.67 5981.73|159.1 0 0
	reMapLine = regexp.MustCompile(`^(-?)([A-Za-z_][\w./\\ -]*)\|([^|]*)(?:\|([^|]*))?(?:\|(.*))?$`)
)

func readText(src string) (*Build, error) {
	src = strings.ReplaceAll(src, "\r", "")
	exp := &Build{Format: Expansion}
	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		m := reMapLine.FindStringSubmatch(line)
		if m == nil || strings.HasPrefix(line, "//") {
			continue
		}
		pos, ok := triple(m[3])
		if !ok {
			exp.Broken++
			continue
		}
		if m[1] == "-" {
			exp.Removed++
			continue
		}
		ypr, ok := triple(m[4])
		if !ok {
			exp.Broken++
			continue
		}
		if strings.Contains(m[2], ".") && !IsModel(m[2]) {
			exp.Traders++ // Class.TraderFile
			continue
		}
		extra := strings.TrimSpace(m[5])
		exp.add(Object{Name: m[2], Pos: pos, YPR: ypr}, false, extra != "" && !strings.EqualFold(extra, "true") && !strings.EqualFold(extra, "false"))
	}

	code := &Build{Format: Init}
	for _, m := range reCall.FindAllStringSubmatch(withoutComments(src), -1) {
		pos, ok1 := triple(m[2] + m[3])
		ypr, ok2 := triple(m[4] + m[5])
		if !ok1 || !ok2 {
			continue // some other call with three texts
		}
		scale, _ := strconv.ParseFloat(m[6], 64)
		code.add(Object{Name: m[1], Pos: pos, YPR: ypr, Scale: scale}, false, false)
	}
	switch {
	case len(code.Objects) > 0 && len(code.Objects) >= len(exp.Objects):
		return code, nil
	case len(exp.Objects)+exp.Removed+exp.Traders > 0:
		return exp, nil
	case strings.Contains(src, "SpawnObject"):
		return code, nil // an init.c without any
	}
	return nil, ErrFormat
}

// reOwnLine is a call that has a line of a script to itself.
var reOwnLine = regexp.MustCompile(`^\s*(?:[A-Za-z_]\w*\s*=\s*)?` + reCall.String() + `\s*\)\s*;\s*(?://.*)?$`)

// TakeCalls finds the objects a script places with a line of their own each
// and returns them with the script in which those lines are comments. A call
// inside a longer statement stays as it is: the object is used there.
func TakeCalls(src string) (string, []Object) {
	plain := strings.Split(withoutComments(src), "\n")
	lines := strings.Split(src, "\n")
	var out []Object
	for i, line := range plain {
		m := reOwnLine.FindStringSubmatch(strings.TrimRight(line, "\r"))
		if m == nil || strings.Contains(strings.SplitN(line, "\"", 2)[0], "=") {
			continue
		}
		pos, ok1 := triple(m[2] + m[3])
		ypr, ok2 := triple(m[4] + m[5])
		if !ok1 || !ok2 {
			continue
		}
		scale, _ := strconv.ParseFloat(m[6], 64)
		o := Object{Name: m[1], Pos: pos, YPR: ypr, Scale: scale}
		tidy(&o)
		out = append(out, o)
		lines[i] = "// " + lines[i]
	}
	return strings.Join(lines, "\n"), out
}

// triple reads "1 2 3" or "1, 2, 3".
func triple(s string) (out [3]float64, ok bool) {
	f := strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' || r == '<' || r == '>' })
	if len(f) != 3 {
		return out, false
	}
	for i, v := range f {
		n, err := strconv.ParseFloat(strings.TrimSuffix(v, "f"), 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// withoutComments blanks // and /* */ comments of a script, not those inside
// its texts.
func withoutComments(src string) string {
	b := []byte(src)
	for i := 0; i < len(b); i++ {
		switch {
		case b[i] == '"':
			for i++; i < len(b) && b[i] != '"' && b[i] != '\n'; i++ {
			}
		case b[i] == '/' && i+1 < len(b) && b[i+1] == '/':
			for ; i < len(b) && b[i] != '\n'; i++ {
				b[i] = ' '
			}
		case b[i] == '/' && i+1 < len(b) && b[i+1] == '*':
			for ; i < len(b); i++ {
				if b[i] == '*' && i+1 < len(b) && b[i+1] == '/' {
					b[i], b[i+1] = ' ', ' '
					i++
					break
				}
				if b[i] != '\n' {
					b[i] = ' '
				}
			}
		}
	}
	return string(b)
}
