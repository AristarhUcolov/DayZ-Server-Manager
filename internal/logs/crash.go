// Copyright (c) 2026 Aristarh Ucolov.
//
// Why did the server crash — and which mod did it?
//
// DayZ leaves three traces of a crash in the profiles folder: crash_<time>.log
// (the engine's own report: the exception and, when scripts were running, the
// script stack), the RPT of that run (the last things the server did) and the
// script log (every script error, each with its stack). A stack frame is a
// script path — "DayZExpansion/Market/Scripts/4_World/…/MarketModule.c:1802" —
// and the start of that path is the PBO prefix of the mod that ships the
// script, so the frame names the mod. The game's own scripts live under
// "scripts/".
//
// Like Diagnose, this is a heuristic over log text: the evidence lines always
// travel with the verdict so the admin can judge it.
package logs

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"dayzmanager/internal/pbo"
)

// Crash causes — stable codes the UI translates.
const (
	CauseScript  = "script"  // a script error brought the server down
	CauseAccess  = "access"  // the engine read or wrote memory it must not
	CauseStack   = "stack"   // a stack overflow: endless recursion
	CauseMemory  = "memory"  // out of memory
	CauseCompile = "compile" // the scripts did not compile: the server never came up
	CauseAddon   = "addon"   // a mod needs an addon that is not loaded
	CauseError   = "error"   // the server showed an error and quit
	CauseClosed  = "closed"  // the window was closed or the process killed
	CauseUnknown = "unknown" // it ended without saying why
)

// Crash is one analysed crash.
type Crash struct {
	Time int64  `json:"time"`           // unix seconds
	File string `json:"file,omitempty"` // crash_*.log in the profiles folder
	RPT  string `json:"rpt,omitempty"`  // the RPT of that run (file name)
	// Cause is one of the Cause* codes; Reason is the engine's own words
	// ("NULL pointer to instance", "Access violation. Illegal read by …").
	Cause    string `json:"cause"`
	Reason   string `json:"reason,omitempty"`
	Code     string `json:"code,omitempty"` // exception / exit code, "C0000005"
	Class    string `json:"class,omitempty"`
	Function string `json:"function,omitempty"`
	// Mod is the folder the evidence points at ("@Expansion-Market"). ModGuess:
	// only the last lines before the crash name it, not a stack.
	Mod      string `json:"mod,omitempty"`
	ModGuess bool   `json:"modGuess,omitempty"`
	// Script is the frame (or file) that names the mod: "path.c:123".
	Script string `json:"script,omitempty"`
	// Vanilla: the whole stack is the game's own scripts — often bad data
	// (a config, the economy files) rather than code.
	Vanilla bool     `json:"vanilla,omitempty"`
	Stack   []string `json:"stack,omitempty"`
	Lines   []string `json:"lines,omitempty"` // the raw evidence
	Exit    string   `json:"exit,omitempty"`  // how the process ended ("exit status 3221225477")
}

// ---------------------------------------------------------------------------
// Which mod owns a script path.

// ModIndex maps script paths to the mod folders that ship them.
type ModIndex struct {
	prefixes []prefixMod // longest first
	folders  []prefixMod // normalised folder names
	archives []prefixMod // normalised .pbo names (an addon is usually named like its archive)
}

type prefixMod struct{ prefix, mod string }

// prefixCache keeps each PBO's prefix by path, size and time, so an index
// rebuilt for every request reads only archives that changed.
var prefixCache sync.Map // string -> cachedPrefix

type cachedPrefix struct {
	size   int64
	mod    time.Time
	prefix string
}

// NewModIndex reads the prefixes of every addons/*.pbo of the given mods
// (folder name → path).
func NewModIndex(modDirs map[string]string) *ModIndex {
	ix := &ModIndex{}
	for name, dir := range modDirs {
		ix.folders = append(ix.folders, prefixMod{prefix: normName(name), mod: name})
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || !strings.EqualFold(e.Name(), "addons") {
				continue
			}
			addons := filepath.Join(dir, e.Name())
			files, err := os.ReadDir(addons)
			if err != nil {
				continue
			}
			for _, f := range files {
				if f.IsDir() || !strings.EqualFold(filepath.Ext(f.Name()), ".pbo") {
					continue
				}
				ix.archives = append(ix.archives, prefixMod{prefix: normName(strings.TrimSuffix(f.Name(), filepath.Ext(f.Name()))), mod: name})
				if p := pboPrefix(filepath.Join(addons, f.Name()), f); p != "" {
					ix.prefixes = append(ix.prefixes, prefixMod{prefix: normPath(p) + "/", mod: name})
				}
			}
		}
	}
	sort.Slice(ix.prefixes, func(i, j int) bool {
		if len(ix.prefixes[i].prefix) != len(ix.prefixes[j].prefix) {
			return len(ix.prefixes[i].prefix) > len(ix.prefixes[j].prefix)
		}
		return ix.prefixes[i].mod < ix.prefixes[j].mod
	})
	sort.Slice(ix.folders, func(i, j int) bool { return ix.folders[i].mod < ix.folders[j].mod })
	sort.Slice(ix.archives, func(i, j int) bool {
		if ix.archives[i].mod != ix.archives[j].mod {
			return ix.archives[i].mod < ix.archives[j].mod
		}
		return ix.archives[i].prefix < ix.archives[j].prefix
	})
	return ix
}

func pboPrefix(path string, e os.DirEntry) string {
	info, err := e.Info()
	if err != nil {
		return ""
	}
	if c, ok := prefixCache.Load(path); ok {
		cp := c.(cachedPrefix)
		if cp.size == info.Size() && cp.mod.Equal(info.ModTime()) {
			return cp.prefix
		}
	}
	p, err := pbo.Prefix(path)
	if err != nil {
		return ""
	}
	prefixCache.Store(path, cachedPrefix{size: info.Size(), mod: info.ModTime(), prefix: p})
	return p
}

// normPath is a script path compared: forward slashes, lower case, no quotes.
func normPath(p string) string {
	p = strings.Trim(strings.TrimSpace(p), `@"'`)
	p = strings.ReplaceAll(p, `\`, "/")
	return strings.Trim(strings.ToLower(p), "/")
}

// normName is a folder or path segment reduced to letters and digits:
// "@DayZ-Expansion-Core" → "dayzexpansioncore".
func normName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// vanillaPrefixes are where the game's own scripts and data live.
var vanillaPrefixes = []string{"scripts/", "dz/"}

// IsVanilla reports whether a script path is the game's own.
func IsVanilla(path string) bool {
	p := normPath(path) + "/"
	for _, v := range vanillaPrefixes {
		if strings.HasPrefix(p, v) {
			return true
		}
	}
	return false
}

// Owner names the mod folder a script path belongs to ("" for the game's own
// scripts or when nothing matches).
func (ix *ModIndex) Owner(path string) string {
	if ix == nil || IsVanilla(path) {
		return ""
	}
	p := normPath(path) + "/"
	for _, pm := range ix.prefixes {
		if strings.HasPrefix(p, pm.prefix) {
			return pm.mod
		}
	}
	// No PBO says so (an unreadable or packed-away archive): the first part
	// of the path against the folder names — exact first, then one folder
	// that contains it ("VPPAdminTools/…" → "@VPPAdminTools").
	seg := normName(strings.SplitN(p, "/", 2)[0])
	if seg == "" {
		return ""
	}
	for _, f := range ix.folders {
		if f.prefix == seg {
			return f.mod
		}
	}
	found := ""
	for _, f := range ix.folders {
		if len(seg) >= 4 && strings.Contains(f.prefix, seg) {
			if found != "" {
				return "" // several candidates: do not guess
			}
			found = f.mod
		}
	}
	return found
}

// ---------------------------------------------------------------------------
// Reading an error block.

var (
	// reTime is the clock a log line starts with ("14:31:22.123 " / " 0:12:34 ").
	reTime = regexp.MustCompile(`^\s*\d{1,2}:\d{2}:\d{2}(?:\.\d+)?\s+`)
	// reFrame is a script frame: a path with at least one folder, ending in
	// .c, then the line number ("a/b/c.c:12", "a/b/c.c(12)", `@"a/b/c.c,12"`).
	reFrame    = regexp.MustCompile(`([\w@\-.]+(?:[/\\][\w@\-. ]*[\w@\-.])+\.c)"?\s*[:(,]\s*(\d+)`)
	reReason   = regexp.MustCompile(`(?i)^\s*reason\s*:\s*(.+)$`)
	reClass    = regexp.MustCompile(`(?i)^\s*class\s*:\s*'([^']*)'`)
	reFunction = regexp.MustCompile(`(?i)^\s*function\s*:\s*'([^']*)'`)
	reExcCode  = regexp.MustCompile(`(?i:exception code)\s*:\s*([0-9a-fA-F]{8})(?:\s+([A-Z][A-Z_]{3,}))?`)
	// reGoesOn is a line that continues a report even with a clock in front.
	reGoesOn   = regexp.MustCompile(`(?i)^\s*(reason\s*:|class\s*:|function\s*:|stack trace|entity id)`)
	reScriptE  = regexp.MustCompile(`(?i)SCRIPT\s*\(E\)\s*:\s*(.*)$`)
	reCompile  = regexp.MustCompile(`(?i)can'?t compile\s*"?([\w ]*)"?\s*script module`)
	reRequires = regexp.MustCompile(`(?i)addon\s+'([^']+)'\s+requires\s+addon\s+'([^']+)'`)
	reErrorMsg = regexp.MustCompile(`(?i)\b(?:ErrorMessage|Error Message)\s*:\s*(.+)$`)
	reMemory   = regexp.MustCompile(`(?i)(out of memory|virtual memory exhausted|not enough memory|bad_alloc|cannot allocate)`)
	reOverflow = regexp.MustCompile(`(?i)stack overflow`)
	reModPath  = regexp.MustCompile(`@[\w\-. ]*[\w\-.]`)
)

// block is one error report pulled out of a log.
type block struct {
	reason, class, function, code string
	compile                       bool
	exc                           bool     // an exception report, not a plain script error
	frames                        []string // "path.c:123"
	paths                         []string // the paths alone
	lines                         []string
}

// readBlock collects an error report that starts at lines[i]: the header and
// the Reason/Class/Function/Stack trace lines after it, up to the next
// ordinary log line. Returns the block and the index after it.
func readBlock(lines []string, i int) (block, int) {
	var b block
	add := func(l string) {
		l = strings.TrimSpace(l)
		if l == "" {
			return
		}
		if len(b.lines) < 40 {
			b.lines = append(b.lines, truncate(l, 300))
		}
		if m := reReason.FindStringSubmatch(l); m != nil && b.reason == "" {
			b.reason = strings.TrimSpace(m[1])
		}
		if m := reClass.FindStringSubmatch(l); m != nil && b.class == "" {
			b.class = m[1]
		}
		if m := reFunction.FindStringSubmatch(l); m != nil && b.function == "" {
			b.function = m[1]
		}
		if m := reExcCode.FindStringSubmatch(l); m != nil && b.code == "" {
			b.code = strings.ToUpper(m[1])
			if b.reason == "" && m[2] != "" {
				b.reason = m[2]
			}
		}
		if reCompile.MatchString(l) {
			b.compile = true
		}
		if m := reFrame.FindStringSubmatch(l); m != nil && len(b.frames) < 30 {
			b.frames = append(b.frames, strings.ReplaceAll(m[1], `\`, "/")+":"+m[2])
			b.paths = append(b.paths, m[1])
		}
	}
	head := lines[i]
	if low := strings.ToLower(head); strings.Contains(low, "exception") {
		b.exc = true
	}
	if m := reScriptE.FindStringSubmatch(head); m != nil {
		msg := strings.TrimSpace(m[1])
		// "SCRIPT (E): NULL pointer to instance" carries the reason itself;
		// "Virtual Machine Exception" leaves it to the Reason: line.
		if msg != "" && !strings.Contains(strings.ToLower(msg), "virtual machine exception") && !reCompile.MatchString(msg) {
			b.reason = strings.TrimSpace(reFrame.ReplaceAllString(strings.TrimPrefix(msg, "@"), ""))
			b.reason = strings.Trim(b.reason, ` :"`)
		}
	}
	add(head)
	j := i + 1
	blank := 0
	for ; j < len(lines) && j-i < 60; j++ {
		l := lines[j]
		t := strings.TrimSpace(l)
		if t == "" {
			blank++
			// Two empty lines end it; one is normal inside a report.
			if blank >= 2 && len(b.frames) > 0 {
				break
			}
			continue
		}
		blank = 0
		// The next timestamped log line ends the report — unless it is the
		// file:line of a compile error, which is written as one.
		if isHeader(l) {
			break
		}
		if reTime.MatchString(l) {
			rest := reTime.ReplaceAllString(l, "")
			goesOn := reGoesOn.MatchString(rest) ||
				(reFrame.MatchString(rest) && !strings.Contains(strings.ToUpper(rest), "SCRIPT")) ||
				(b.compile && reFrame.MatchString(rest) && len(b.frames) == 0)
			if !goesOn {
				break
			}
			l = rest
		}
		add(l)
	}
	if b.reason == "" && b.compile {
		b.reason = strings.TrimSpace(reCompile.FindString(strings.Join(b.lines, " ")))
	}
	return b, j
}

// isHeader reports a line that starts an error report.
func isHeader(l string) bool {
	low := strings.ToLower(l)
	return reScriptE.MatchString(l) || strings.Contains(low, "unhandled exception") ||
		strings.Contains(low, "virtual machine exception") || reExcCode.MatchString(l)
}

// culprit names the mod a block points at: the innermost frame that belongs
// to a mod (a mod calling into the game's scripts is still the mod's crash),
// then the paths a compile error names.
func (b block) culprit(ix *ModIndex) (mod, frame string, vanilla bool) {
	for k, p := range b.paths {
		if m := ix.Owner(p); m != "" {
			return m, b.frames[k], false
		}
	}
	if len(b.paths) > 0 {
		all := true
		for _, p := range b.paths {
			if !IsVanilla(p) {
				all = false
				break
			}
		}
		if all {
			return "", b.frames[0], true
		}
		return "", b.frames[0], false
	}
	return "", "", false
}

// ---------------------------------------------------------------------------
// Exit codes.

// exitCodes are the Windows status codes a crashed process ends with.
var exitCodes = map[uint32]string{
	0xC0000005: CauseAccess,  // ACCESS_VIOLATION
	0xC0000374: CauseAccess,  // heap corruption
	0xC0000409: CauseAccess,  // stack buffer overrun / fail fast
	0xC00000FD: CauseStack,   // STACK_OVERFLOW
	0xC0000017: CauseMemory,  // NO_MEMORY
	0xC000013A: CauseClosed,  // CONTROL_C_EXIT: the window was closed
	0x40010004: CauseClosed,  // DBG_TERMINATE_PROCESS: killed
	0xE06D7363: CauseError,   // an unhandled C++ exception
	0xC000001D: CauseUnknown, // illegal instruction — kept for the code only
}

var reExitStatus = regexp.MustCompile(`exit status (-?\d+)`)

// ExitCode reads "exit status N" (Go's text for a process's exit code) as the
// 8-digit hex code the crash reports use; ok is false without one.
func ExitCode(exit string) (string, bool) {
	m := reExitStatus.FindStringSubmatch(exit)
	if m == nil {
		return "", false
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return "", false
	}
	return strings.ToUpper(strconv.FormatUint(uint64(uint32(n)), 16)), true
}

func causeOfCode(code string) string {
	n, err := strconv.ParseUint(code, 16, 32)
	if err != nil {
		return ""
	}
	return exitCodes[uint32(n)]
}

// causeOf classifies a block.
func causeOf(b block) string {
	text := strings.ToLower(b.reason + " " + strings.Join(b.lines, " "))
	switch {
	case b.compile:
		return CauseCompile
	case reOverflow.MatchString(text):
		return CauseStack
	case reMemory.MatchString(text):
		return CauseMemory
	case len(b.frames) > 0:
		return CauseScript
	}
	if c := causeOfCode(b.code); c != "" && c != CauseUnknown {
		return c
	}
	if strings.Contains(text, "access violation") {
		return CauseAccess
	}
	return ""
}

// ---------------------------------------------------------------------------
// Files of a run.

// crashFiles lists crash_*.log in the profiles folder, newest first.
func crashFiles(dir string) []os.FileInfo { return filesOf(logFiles(dir), ".log", "crash") }

// runFile is the log of the given kind ("rpt" / "script") of the run that was
// going at t: the newest one that started no later than t.
func runFile(dir, kind string, t time.Time) string {
	var files []os.FileInfo
	switch kind {
	case "rpt":
		files = filesOf(logFiles(dir), ".rpt", "")
	case "script":
		files = filesOf(logFiles(dir), ".log", "script")
	}
	best, bestAt := "", int64(0)
	for _, f := range files {
		st := runStarted(f)
		if st <= t.Unix()+5 && st >= bestAt {
			best, bestAt = filepath.Join(dir, f.Name()), st
		}
	}
	if best == "" && len(files) > 0 && kind == "script" {
		// An older DayZ wrote one scripts.log without a time in its name.
		return ""
	}
	return best
}

// fileTime is when a crash log was written: its name's stamp, else its time.
func fileTime(f os.FileInfo) time.Time {
	return time.Unix(runStarted(f), 0)
}

// ---------------------------------------------------------------------------
// Analysis.

// lastBlock is the newest error report in lines (an RPT or script log tail),
// looking at no more than the last n lines.
func lastBlock(lines []string, n int) (block, bool) {
	start := len(lines) - n
	if start < 0 {
		start = 0
	}
	var last block
	found := false
	for i := start; i < len(lines); i++ {
		if !isHeader(lines[i]) {
			continue
		}
		b, next := readBlock(lines, i)
		// A plain script error without a stack says too little to blame.
		if len(b.frames) > 0 || b.code != "" || b.compile || b.exc {
			last, found = b, true
		}
		if next > i+1 {
			i = next - 1
		}
	}
	return last, found
}

// tailOf reads the last lines of a file ("" → none).
func tailOf(path string, n int) []string {
	if path == "" {
		return nil
	}
	lines, err := tailLines(path, n, 4<<20)
	if err != nil {
		return nil
	}
	return lines
}

// apply fills a crash from a block.
func (c *Crash) apply(b block, ix *ModIndex) {
	if c.Reason == "" {
		c.Reason = b.reason
	}
	if c.Code == "" {
		c.Code = b.code
	}
	if c.Class == "" {
		c.Class = b.class
	}
	if c.Function == "" {
		c.Function = b.function
	}
	if cause := causeOf(b); cause != "" && (c.Cause == "" || c.Cause == CauseUnknown || c.Cause == CauseAccess && cause == CauseScript) {
		c.Cause = cause
	}
	if c.Mod == "" {
		mod, frame, vanilla := b.culprit(ix)
		c.Mod, c.Script, c.Vanilla = mod, frame, vanilla && mod == ""
		if c.Script == "" && len(b.frames) > 0 {
			c.Script = b.frames[0]
		}
	}
	if len(c.Stack) == 0 {
		c.Stack = b.frames
	}
	if len(c.Lines) == 0 {
		c.Lines = b.lines
	}
}

// fromTail looks at the end of a run's RPT for what stopped it when there is
// no report with a stack: a fatal error message, memory running out, a
// missing addon, scripts that did not compile — and the mod the last lines
// mention.
func (c *Crash) fromTail(lines []string, ix *ModIndex) {
	if len(lines) == 0 {
		return
	}
	if b, ok := lastBlock(lines, 400); ok {
		c.apply(b, ix)
	}
	from := len(lines) - 200
	if from < 0 {
		from = 0
	}
	for i := len(lines) - 1; i >= from; i-- {
		l := strings.TrimSpace(lines[i])
		if l == "" {
			continue
		}
		switch {
		case reRequires.MatchString(l) && (c.Cause == "" || c.Cause == CauseUnknown):
			m := reRequires.FindStringSubmatch(l)
			c.Cause, c.Reason = CauseAddon, m[0]
			c.Lines = append([]string{truncate(l, 300)}, c.Lines...)
			if mod := ix.ownerOfAddon(m[1]); mod != "" && c.Mod == "" {
				c.Mod = mod
			}
		case reMemory.MatchString(l) && (c.Cause == "" || c.Cause == CauseUnknown || c.Cause == CauseAccess):
			c.Cause = CauseMemory
			if c.Reason == "" {
				c.Reason = truncate(l, 200)
			}
			c.Lines = append([]string{truncate(l, 300)}, c.Lines...)
		case reErrorMsg.MatchString(l) && (c.Cause == "" || c.Cause == CauseUnknown):
			c.Cause = CauseError
			c.Reason = truncate(strings.TrimSpace(reErrorMsg.FindStringSubmatch(l)[1]), 200)
			c.Lines = append([]string{truncate(l, 300)}, c.Lines...)
		}
	}
	// No stack named a mod: the last mod the log mentions is a hint.
	if c.Mod == "" {
		for i := len(lines) - 1; i >= from && c.Mod == ""; i-- {
			l := lines[i]
			if m := reFrame.FindStringSubmatch(l); m != nil {
				if mod := ix.Owner(m[1]); mod != "" {
					c.Mod, c.ModGuess, c.Script = mod, true, strings.ReplaceAll(m[1], `\`, "/")+":"+m[2]
					c.Lines = append(c.Lines, truncate(strings.TrimSpace(l), 300))
				}
				continue
			}
			for _, at := range reModPath.FindAllString(l, -1) {
				if mod := ix.folder(at); mod != "" {
					c.Mod, c.ModGuess = mod, true
					c.Lines = append(c.Lines, truncate(strings.TrimSpace(l), 300))
					break
				}
			}
		}
	}
}

// ownerOfAddon finds the mod whose addons/ holds <addon>.pbo — the usual
// naming of a CfgPatches class.
func (ix *ModIndex) ownerOfAddon(addon string) string {
	want := normName(addon)
	for _, a := range ix.archives {
		if a.prefix == want {
			return a.mod
		}
	}
	for _, pm := range ix.prefixes {
		seg := pm.prefix[strings.LastIndex(strings.TrimSuffix(pm.prefix, "/"), "/")+1:]
		if normName(seg) == want {
			return pm.mod
		}
	}
	return ""
}

// folder matches "@Name" text against the installed mod folders.
func (ix *ModIndex) folder(at string) string {
	if ix == nil {
		return ""
	}
	want := normName(at)
	for _, f := range ix.folders {
		if f.prefix == want {
			return f.mod
		}
	}
	return ""
}

// AnalyzeFile reads one crash_*.log, with the RPT and script log of its run.
func AnalyzeFile(profilesDir string, f os.FileInfo, ix *ModIndex) Crash {
	at := fileTime(f)
	c := Crash{Time: at.Unix(), File: f.Name()}
	if rpt := runFile(profilesDir, "rpt", at); rpt != "" {
		c.RPT = filepath.Base(rpt)
	}
	lines := tailOf(filepath.Join(profilesDir, f.Name()), 3000)
	if b, ok := lastBlock(lines, len(lines)); ok {
		c.apply(b, ix)
	} else if len(lines) > 0 {
		for _, l := range lines {
			if t := strings.TrimSpace(l); t != "" && len(c.Lines) < 12 {
				c.Lines = append(c.Lines, truncate(t, 300))
			}
		}
	}
	c.finish(profilesDir, at, ix)
	return c
}

// finish fills in what the crash report left open from the run's other logs:
// the script error right before the crash, the RPT's last words.
func (c *Crash) finish(profilesDir string, at time.Time, ix *ModIndex) {
	if c.Mod == "" && (c.Cause == "" || c.Cause == CauseAccess || c.Cause == CauseUnknown || c.Cause == CauseScript) {
		// A script error written in the last moments of the run.
		if sl := tailOf(runFile(profilesDir, "script", at), 400); len(sl) > 0 {
			if b, ok := lastBlock(sl, 120); ok && len(b.frames) > 0 {
				if mod, frame, _ := b.culprit(ix); mod != "" {
					c.Mod, c.Script, c.ModGuess = mod, frame, true
					if c.Reason == "" {
						c.Reason = b.reason
					}
					c.Lines = append(c.Lines, b.lines...)
				}
			}
		}
	}
	if c.Mod == "" || c.Cause == "" || c.Cause == CauseUnknown {
		var rpt string
		if c.RPT != "" {
			rpt = filepath.Join(profilesDir, c.RPT)
		} else {
			rpt = runFile(profilesDir, "rpt", at)
			if rpt != "" {
				c.RPT = filepath.Base(rpt)
			}
		}
		c.fromTail(tailOf(rpt, 3000), ix)
	}
	if c.Cause == "" {
		c.Cause = CauseUnknown
	}
	if len(c.Lines) > 40 {
		c.Lines = c.Lines[:40]
	}
}

// AnalyzeExit explains a server that just ended without being asked to: the
// crash report DayZ wrote for it (if one is from the last minutes), else the
// end of the run's logs and the exit code.
func AnalyzeExit(serverDir, profilesDir, exit string, at time.Time, ix *ModIndex) Crash {
	dir := absProfiles(serverDir, profilesDir)
	for _, f := range crashFiles(dir) {
		ft := f.ModTime()
		if d := at.Sub(ft); d >= -time.Minute && d <= 3*time.Minute {
			c := AnalyzeFile(dir, f, ix)
			c.Time, c.Exit = at.Unix(), exit
			c.withExit()
			return c
		}
		break // the newest is too old: the others are older still
	}
	c := Crash{Time: at.Unix(), Exit: exit}
	c.withExit()
	if rpt := filesOf(logFiles(dir), ".rpt", ""); len(rpt) > 0 {
		c.RPT = rpt[0].Name()
	}
	c.finish(dir, at, ix)
	return c
}

// signals are how a process ends on Linux when it crashes: the name Go
// prints, the signal and what it means here.
var signals = []struct{ text, code, cause string }{
	{"segmentation fault", "SIGSEGV", CauseAccess},
	{"bus error", "SIGBUS", CauseAccess},
	{"aborted", "SIGABRT", CauseError},
	{"killed", "SIGKILL", CauseUnknown}, // the out-of-memory killer, or kill -9
	{"terminated", "SIGTERM", CauseClosed},
}

// withExit takes the cause from the exit code when nothing else gave one.
func (c *Crash) withExit() {
	if strings.Contains(c.Exit, "signal: ") {
		for _, sg := range signals {
			if strings.Contains(c.Exit, "signal: "+sg.text) {
				if c.Code == "" {
					c.Code = sg.code
				}
				if c.Cause == "" || c.Cause == CauseUnknown {
					c.Cause = sg.cause
				}
				return
			}
		}
	}
	code, ok := ExitCode(c.Exit)
	if !ok {
		return
	}
	if c.Code == "" && code != "0" && code != "1" {
		c.Code = code
	}
	if cause := causeOfCode(code); cause != "" && (c.Cause == "" || c.Cause == CauseUnknown) {
		c.Cause = cause
	}
}

// Crashes analyses the newest crash_*.log files (at most max).
func Crashes(serverDir, profilesDir string, ix *ModIndex, max int) []Crash {
	dir := absProfiles(serverDir, profilesDir)
	out := []Crash{}
	for _, f := range crashFiles(dir) {
		if len(out) == max {
			break
		}
		out = append(out, AnalyzeFile(dir, f, ix))
	}
	return out
}

// ---------------------------------------------------------------------------
// Script errors by mod.

// ModErrors counts one mod's script errors in a run.
type ModErrors struct {
	Mod     string `json:"mod"`               // folder; "" = the game's own scripts or unknown
	Vanilla bool   `json:"vanilla,omitempty"` // the game's own scripts
	Count   int    `json:"count"`
	Reason  string `json:"reason,omitempty"` // the most recent one
	Script  string `json:"script,omitempty"`
	Class   string `json:"class,omitempty"`
	Func    string `json:"function,omitempty"`
}

// ScriptErrors counts the script errors of the current run by the mod each
// one points at — the mod that floods the log is the one to look at first.
// File is the script log read.
func ScriptErrors(serverDir, profilesDir string, ix *ModIndex) (file string, out []ModErrors) {
	dir := absProfiles(serverDir, profilesDir)
	path := runFile(dir, "script", time.Now())
	if path == "" {
		if s := filepath.Join(dir, "scripts", "scripts.log"); fileExists(s) {
			path = s
		}
	}
	out = []ModErrors{}
	if path == "" {
		return "", out
	}
	lines := tailOf(path, 40000)
	by := map[string]*ModErrors{}
	for i := 0; i < len(lines); i++ {
		if !reScriptE.MatchString(lines[i]) {
			continue
		}
		b, next := readBlock(lines, i)
		if next > i+1 {
			i = next - 1
		}
		if len(b.frames) == 0 && !b.compile {
			continue
		}
		mod, frame, vanilla := b.culprit(ix)
		key := mod
		if key == "" && vanilla {
			key = "\x00vanilla"
		} else if key == "" {
			key = "\x00other"
		}
		e := by[key]
		if e == nil {
			e = &ModErrors{Mod: mod, Vanilla: key == "\x00vanilla"}
			by[key] = e
		}
		e.Count++
		e.Reason, e.Script, e.Class, e.Func = b.reason, frame, b.class, b.function
	}
	for _, e := range by {
		out = append(out, *e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Mod < out[j].Mod
	})
	return filepath.Base(path), out
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}
