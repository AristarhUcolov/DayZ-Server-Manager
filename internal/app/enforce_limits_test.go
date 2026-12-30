// Copyright (c) 2026 Aristarh Ucolov.
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"dayzmanager/internal/config"
)

// allModScripts is every script the panel's server-side mod can carry, with
// every feature switched on at once — the combination a server can really
// get (vehicles, the chamber switch, the start stats, the arena and safe zones).
func allModScripts() map[string]string {
	f := func(v float64) *float64 { return &v }
	return map[string]string{
		"DZM_VehicleTweaks.c": TweaksScript([]config.VehicleTweak{
			{Event: "VehicleCivilianSedan", Classes: []string{"CivilianSedan", "CivilianSedan_Black"},
				Fuel: &config.FluidRange{Min: 0.2, Max: 0.6}, Coolant: &config.FluidRange{Min: 0.5, Max: 1}},
			{Event: "VehicleOffroadHatchback", Classes: []string{"OffroadHatchback"}, Fuel: &config.FluidRange{Min: 1, Max: 1}},
		}),
		"DZM_Chamber.c":       ChamberScript([]string{"akm", "m4a1", "mp5k"}),
		"DZM_SpawnStats.c":    SpawnStatsScript(&config.SpawnStats{Food: f(0.8), Water: f(0.7), Warmth: f(0.9)}, true),
		"DZM_Arena.c":         ArenaWorldScript,
		"DZM_ArenaMission.c":  ArenaMissionScript,
		"DZM_PanelAdmin.c":    PanelAdminScript,
		"DZM_PanelMission.c":  PanelMissionScript,
		"config.cpp (config)": tweaksConfig(true, true),
	}
}

// enforceStrip blanks comments and the insides of strings (keeping lengths).
func enforceStrip(src string) string {
	var b strings.Builder
	for i := 0; i < len(src); {
		switch {
		case strings.HasPrefix(src[i:], "//"):
			j := strings.IndexByte(src[i:], '\n')
			if j < 0 {
				j = len(src) - i
			}
			b.WriteString(strings.Repeat(" ", j))
			i += j
		case strings.HasPrefix(src[i:], "/*"):
			j := strings.Index(src[i+2:], "*/")
			end := len(src)
			if j >= 0 {
				end = i + 2 + j + 2
			}
			for _, c := range src[i:end] {
				if c == '\n' {
					b.WriteByte('\n')
				} else {
					b.WriteByte(' ')
				}
			}
			i = end
		case src[i] == '"':
			j := i + 1
			for j < len(src) && src[j] != '"' {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			b.WriteString(`"` + strings.Repeat("S", max(0, j-i-1)) + `"`)
			i = j + 1
		default:
			b.WriteByte(src[i])
			i++
		}
	}
	return b.String()
}

var reEnforceOp = regexp.MustCompile(`^(\+\+|--|\+=|-=|\*=|/=|==|!=|<=|>=|&&|\|\||[+\-*/%<>])`)

// longestChain is the most binary operators one paren level of a statement
// strings together ("a" + b + "c" + … counts each "+").
func longestChain(stmt string) int {
	depth, best := 0, 0
	chains := map[int]int{}
	for i := 0; i < len(stmt); {
		c := stmt[i]
		switch c {
		case '(', '[':
			depth++
			chains[depth] = 0
			i++
			continue
		case ')', ']':
			if chains[depth] > best {
				best = chains[depth]
			}
			depth--
			i++
			continue
		}
		if m := reEnforceOp.FindString(stmt[i:]); m != "" {
			switch m {
			case "+", "*", "/", "%", "&&", "||":
				chains[depth]++
			case "-":
				prev := strings.TrimRight(stmt[:i], " \t\r\n")
				if prev != "" && !strings.ContainsAny(prev[len(prev)-1:], "(,=+-*/<>!&|?:") {
					chains[depth]++
				}
			}
			i += len(m)
			continue
		}
		i++
	}
	for _, v := range chains {
		if v > best {
			best = v
		}
	}
	return best
}

// maxEnforceChain is the most operators one expression of the mod may have.
// The game's own scripts go up to 14; a log line of 17 was refused ("Formula
// too complex") and one of 15 still compiled — 10 keeps a wide margin.
const maxEnforceChain = 10

// The mod's scripts are compiled by the DayZ server at every start; one
// expression too long and the server stops with "Formula too complex". No
// statement may come near that limit, in any of the scripts.
func TestModScriptsStayWithinEnforceLimits(t *testing.T) {
	for name, src := range allModScripts() {
		if strings.HasSuffix(name, "(config)") {
			continue
		}
		for _, p := range enforceProblems(src) {
			t.Errorf("%s:%s", name, p)
		}
	}
}

// enforceProblems is what would stop the game's script compiler in one
// script: an expression too long, a ?: operator, unbalanced braces or
// parentheses, an escape the game's scripts do not use, a local declared
// twice in one method. Each problem starts with its line (":12: …").
func enforceProblems(src string) []string {
	var out []string
	code := enforceStrip(src)
	line := 1
	start := 0
	for i := 0; i < len(code); i++ {
		if code[i] == '\n' {
			line++
		}
		if code[i] != ';' && code[i] != '{' && code[i] != '}' {
			continue
		}
		stmt := code[start:i]
		stmtLine := line - strings.Count(stmt, "\n")
		start = i + 1
		if n := longestChain(stmt); n > maxEnforceChain {
			out = append(out, fmt.Sprintf("%d: %d operators in one expression (at most %d): %s", stmtLine, n, maxEnforceChain,
				strings.Join(strings.Fields(stmt), " ")))
		}
		// Enforce has no ?: operator.
		if strings.Contains(stmt, "?") {
			out = append(out, fmt.Sprintf("%d: a ternary operator: %s", stmtLine, strings.Join(strings.Fields(stmt), " ")))
		}
	}
	if strings.Count(code, "{") != strings.Count(code, "}") || strings.Count(code, "(") != strings.Count(code, ")") {
		out = append(out, "0: unbalanced braces or parentheses")
	}
	for _, m := range regexp.MustCompile(`\\(.)`).FindAllStringSubmatch(src, -1) {
		if m[1] != "t" && m[1] != "n" && m[1] != "\"" && m[1] != "\\" {
			out = append(out, "0: escape \\"+m[1]+" in a script")
		}
	}
	for _, r := range redeclared(src) {
		out = append(out, "0: "+r)
	}
	return out
}

// reEnforceDecl is a local declaration: a type (a primitive, a template or a
// capitalised class name) and a lower-case name; the convention of the mod's
// scripts, so nothing is taken for one that is not.
var reEnforceDecl = regexp.MustCompile(`(?:^|[^\w.])(?:ref\s+)?(int|float|bool|string|vector|auto|typename|(?:array|map|set)<[^;(){}]*>|[A-Z]\w*(?:<[^;(){}]*>)?)\s+([a-z_]\w*)\s*(?:=|;|:|,|\))`)

// redeclared lists, per method of a script, the names declared more than
// once — parameters included.
func redeclared(src string) []string {
	code := enforceStrip(src)
	type open struct {
		at int
		fn bool
	}
	var stack []open
	var out []string
	for i := 0; i < len(code); i++ {
		switch code[i] {
		case '{':
			pre := strings.TrimRight(code[:i], " \t\r\n")
			stack = append(stack, open{i, strings.HasSuffix(pre, ")")})
		case '}':
			if len(stack) == 0 {
				return append(out, "unbalanced braces")
			}
			o := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			// A method: a "(…) {" block right inside a class.
			if !o.fn || len(stack) != 1 {
				continue
			}
			header := code[strings.LastIndexAny(code[:o.at], ";{}")+1 : o.at]
			count := map[string]int{}
			if a, b := strings.Index(header, "("), strings.LastIndex(header, ")"); a >= 0 && b > a {
				for _, p := range strings.Split(header[a+1:b], ",") {
					w := strings.Fields(strings.ReplaceAll(p, "=", " = "))
					for j, x := range w {
						if x == "=" {
							w = w[:j]
							break
						}
					}
					if len(w) >= 2 {
						count[w[len(w)-1]]++
					}
				}
			}
			for _, m := range reEnforceDecl.FindAllStringSubmatch(code[o.at+1:i], -1) {
				count[m[2]]++
			}
			fn := strings.Fields(header[:max(0, strings.Index(header, "("))])
			for n, c := range count {
				if c > 1 && len(fn) > 0 {
					out = append(out, fmt.Sprintf("%s() declares %q %d times", fn[len(fn)-1], n, c))
				}
			}
		}
	}
	return out
}

// No local variable is declared twice in one method: Enforce refuses that
// even in two separate blocks ("Multiple declaration of variable"), and the
// server stops at start like with a formula too complex.
func TestModScriptsDeclareEachLocalOnce(t *testing.T) {
	for name, src := range allModScripts() {
		if strings.HasSuffix(name, "(config)") {
			continue
		}
		for _, r := range redeclared(src) {
			t.Errorf("%s: %s", name, r)
		}
	}
	// The check itself: two blocks of one method, and a parameter.
	bad := "class A\n{\n\tvoid F(int n)\n\t{\n\t\tif (n > 0) { float d = 1; }\n\t\telse { float d = 2; }\n\t\tint n = 3;\n\t}\n}\n"
	if got := redeclared(bad); len(got) != 2 {
		t.Fatalf("redeclarations not caught: %v", got)
	}
	ok := "class A\n{\n\tvoid F(out float lo, out float hi)\n\t{\n\t\tfloat x = lo;\n\t\tforeach (string s : m_List) { Print(s); }\n\t\tPlayerBase p = PlayerBase.Cast(x);\n\t}\n\tvoid G()\n\t{\n\t\tfloat x = 1;\n\t}\n}\n"
	if got := redeclared(ok); len(got) != 0 {
		t.Fatalf("false alarm: %v", got)
	}
	// And it does look inside the real scripts' methods.
	for name, src := range map[string]string{"arena": ArenaWorldScript, "arena mission": ArenaMissionScript} {
		planted := strings.Replace(src, "\t{\n\t\t", "\t{\n\t\tint dzmTwice = 1;\n\t\tint dzmTwice = 2;\n\t\t", 1)
		if planted == src || len(redeclared(planted)) != 1 {
			t.Fatalf("%s: a planted redeclaration was not found: %v", name, redeclared(planted))
		}
	}
}

// The checker itself: the line that broke a server is caught.
func TestLongestChainCatchesTheLineThatBrokeAServer(t *testing.T) {
	bad := enforceStrip(`Log("round_end\t" + s_Round.ToString() + "\t" + s_Cfg.mode + "\t" + Clean(winId) + "\t" + Clean(winName) + "\t" + winScore.ToString() + "\t" + winTeam.ToString() + "\t" + s_Team1.ToString() + "\t" + s_Team2.ToString() + "\t" + Clean(PlaceName()))`)
	if n := longestChain(bad); n != 17 {
		t.Fatalf("counted %d operators, want 17", n)
	}
	if n := longestChain(enforceStrip(`float d = Math.Sqrt(dx * dx + dz * dz)`)); n != 3 {
		t.Fatalf("counted %d, want 3", n)
	}
	if n := longestChain(enforceStrip(`x = -1`)); n != 0 {
		t.Fatalf("a unary minus counted: %d", n)
	}
}

// DumpModScripts writes every script with every feature on into the folder
// in DZM_DUMP_SCRIPTS (for the offline lint against the vanilla scripts).
func TestDumpModScripts(t *testing.T) {
	dir := os.Getenv("DZM_DUMP_SCRIPTS")
	if dir == "" {
		t.Skip("set DZM_DUMP_SCRIPTS to a folder to write the scripts")
	}
	for name, src := range allModScripts() {
		name = strings.TrimSuffix(name, " (config)")
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
