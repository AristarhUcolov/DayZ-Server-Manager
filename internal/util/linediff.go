// Copyright (c) 2026 Aristarh Ucolov.
//
// A line diff sized for config files.
//
// The panel keeps a .bak next to every file it overwrites, but restoring one
// was blind: you picked a timestamp and hoped. Showing what actually differs
// turns "I broke types.xml an hour ago" into a ten-second decision.
//
// types.xml is ~30 000 lines, so a plain O(n·m) LCS is not an option. Real
// edits touch a handful of lines, so we strip the common prefix and suffix
// first — which is nearly the whole file — and run the quadratic part only on
// what is left, with a ceiling beyond which we report a summary instead of
// pretending to produce a readable diff.
package util

import "strings"

// DiffOp is one line in a rendered diff.
type DiffOp struct {
	// Kind is " " (context), "-" (only in the old file) or "+" (only in the new).
	Kind string `json:"kind"`
	// OldLine / NewLine are 1-based line numbers, 0 when the line does not
	// exist on that side.
	OldLine int    `json:"oldLine,omitempty"`
	NewLine int    `json:"newLine,omitempty"`
	Text    string `json:"text"`
}

// DiffResult is what the UI renders.
type DiffResult struct {
	Ops []DiffOp `json:"ops"`
	// Added / Removed count changed lines even when Ops is empty.
	Added   int `json:"added"`
	Removed int `json:"removed"`
	// Truncated is set when the changed region was too large to diff line by
	// line; Ops is then empty and only the counts are meaningful.
	Truncated bool `json:"truncated"`
	Identical bool `json:"identical"`
}

// maxDiffRegion caps the quadratic step. 4000×4000 is ~16M cells, which is
// fast enough, and a change bigger than that is not something anyone reads
// line by line anyway.
const maxDiffRegion = 4000

// DiffLines compares two texts and returns a unified-style op list with
// `context` unchanged lines kept around each change.
func DiffLines(oldText, newText string, context int) DiffResult {
	if oldText == newText {
		return DiffResult{Identical: true}
	}
	a := splitLines(oldText)
	b := splitLines(newText)

	// Common prefix / suffix — on a config file this is almost everything.
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	midA := a[pre : len(a)-suf]
	midB := b[pre : len(b)-suf]

	var ops []DiffOp
	if len(midA) > maxDiffRegion || len(midB) > maxDiffRegion {
		// A big file with changes far apart (an edited types.xml beside
		// Bohemia's new one): Myers' diff costs only as much as the files
		// differ, so a few scattered edits in 30 000 lines are cheap — the
		// unchanged lines between them are folded away.
		edits, ok := myersDiff(midA, midB, maxMyersEdits)
		if !ok {
			return DiffResult{Added: len(midB), Removed: len(midA), Truncated: true}
		}
		ops = foldContext(editOps(edits, midA, midB, pre), context)
	} else {
		ops = lcsDiff(midA, midB, pre)
	}
	added, removed := 0, 0
	for _, o := range ops {
		switch o.Kind {
		case "+":
			added++
		case "-":
			removed++
		}
	}

	// Re-attach a little unchanged context so a change is readable in place.
	full := make([]DiffOp, 0, len(ops)+2*context)
	for i := 0; i < context && pre-context+i >= 0; i++ {
		idx := pre - context + i
		full = append(full, DiffOp{Kind: " ", OldLine: idx + 1, NewLine: idx + 1, Text: a[idx]})
	}
	full = append(full, ops...)
	for i := 0; i < context && len(a)-suf+i < len(a); i++ {
		idx := len(a) - suf + i
		full = append(full, DiffOp{Kind: " ", OldLine: idx + 1, NewLine: len(b) - suf + i + 1, Text: a[idx]})
	}

	return DiffResult{Ops: full, Added: added, Removed: removed}
}

// lcsDiff produces ops for the differing middle. offset is how many identical
// lines were stripped from the front, so line numbers stay absolute.
func lcsDiff(a, b []string, offset int) []DiffOp {
	n, m := len(a), len(b)
	// table[i][j] = LCS length of a[i:] and b[j:]
	table := make([][]int, n+1)
	for i := range table {
		table[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				table[i][j] = table[i+1][j+1] + 1
			} else if table[i+1][j] >= table[i][j+1] {
				table[i][j] = table[i+1][j]
			} else {
				table[i][j] = table[i][j+1]
			}
		}
	}

	var ops []DiffOp
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			ops = append(ops, DiffOp{Kind: " ", OldLine: offset + i + 1, NewLine: offset + j + 1, Text: a[i]})
			i++
			j++
		case table[i+1][j] >= table[i][j+1]:
			ops = append(ops, DiffOp{Kind: "-", OldLine: offset + i + 1, Text: a[i]})
			i++
		default:
			ops = append(ops, DiffOp{Kind: "+", NewLine: offset + j + 1, Text: b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		ops = append(ops, DiffOp{Kind: "-", OldLine: offset + i + 1, Text: a[i]})
	}
	for ; j < m; j++ {
		ops = append(ops, DiffOp{Kind: "+", NewLine: offset + j + 1, Text: b[j]})
	}
	return ops
}

// maxMyersEdits caps Myers' diff: more changed lines than this is a rewrite,
// not an edit, and gets the summary.
const maxMyersEdits = 2000

// edit is one step of an edit script: ' ' both files' line, '-' only a's,
// '+' only b's (i, j: the line in a and b).
type edit struct {
	kind byte
	i, j int
}

// myersDiff is Myers' O((N+M)·D) diff ("An O(ND) Difference Algorithm and Its
// Variations", 1986): the shortest edit script from a to b, or false when it
// needs more than maxD insertions and deletions. Each step keeps only the
// diagonals it can reach, so the memory is O(D²).
func myersDiff(a, b []string, maxD int) ([]edit, bool) {
	n, m := len(a), len(b)
	limit := n + m
	if maxD < limit {
		limit = maxD
	}
	off := limit + 1
	v := make([]int, 2*limit+3)
	var trace [][]int // trace[d]: v at the start of step d, over k = -(d+1)..d+1
	for d := 0; d <= limit; d++ {
		snap := make([]int, 2*d+3)
		copy(snap, v[off-d-1:off+d+2])
		trace = append(trace, snap)
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				x = v[off+k+1] // down: an insertion
			} else {
				x = v[off+k-1] + 1 // right: a deletion
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[off+k] = x
			if x >= n && y >= m {
				return myersBacktrack(trace, n, m), true
			}
		}
	}
	return nil, false
}

func myersBacktrack(trace [][]int, n, m int) []edit {
	var rev []edit
	x, y := n, m
	for d := len(trace) - 1; d >= 0; d-- {
		v := trace[d]
		at := func(k int) int { return v[k+d+1] }
		k := x - y
		var pk int
		if k == -d || (k != d && at(k-1) < at(k+1)) {
			pk = k + 1
		} else {
			pk = k - 1
		}
		px := at(pk)
		py := px - pk
		for x > px && y > py {
			x--
			y--
			rev = append(rev, edit{' ', x, y})
		}
		if d > 0 {
			if x == px {
				rev = append(rev, edit{'+', x, py})
			} else {
				rev = append(rev, edit{'-', px, y})
			}
		}
		x, y = px, py
	}
	out := make([]edit, len(rev))
	for i := range rev {
		out[i] = rev[len(rev)-1-i]
	}
	return out
}

// editOps turns an edit script into diff lines (offset: the lines stripped
// before a and b, so the numbers stay those of the files).
func editOps(es []edit, a, b []string, offset int) []DiffOp {
	ops := make([]DiffOp, 0, len(es))
	for _, e := range es {
		switch e.kind {
		case ' ':
			ops = append(ops, DiffOp{Kind: " ", OldLine: offset + e.i + 1, NewLine: offset + e.j + 1, Text: a[e.i]})
		case '-':
			ops = append(ops, DiffOp{Kind: "-", OldLine: offset + e.i + 1, Text: a[e.i]})
		case '+':
			ops = append(ops, DiffOp{Kind: "+", NewLine: offset + e.j + 1, Text: b[e.j]})
		}
	}
	return ops
}

// foldContext keeps `context` unchanged lines around each change and folds
// each longer unchanged run into one "⋯" line.
func foldContext(ops []DiffOp, context int) []DiffOp {
	keep := make([]bool, len(ops))
	for i, o := range ops {
		if o.Kind == " " {
			continue
		}
		for j := i - context; j <= i+context; j++ {
			if j >= 0 && j < len(ops) {
				keep[j] = true
			}
		}
	}
	var out []DiffOp
	folded := false
	for i, o := range ops {
		if keep[i] {
			out = append(out, o)
			folded = false
			continue
		}
		if !folded {
			out = append(out, DiffOp{Kind: " ", Text: "⋯"})
			folded = true
		}
	}
	return out
}

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
