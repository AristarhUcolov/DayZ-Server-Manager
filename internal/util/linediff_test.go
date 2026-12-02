// Copyright (c) 2026 Aristarh Ucolov.
package util

import (
	"fmt"
	"strings"
	"testing"
)

func render(r DiffResult) string {
	var b strings.Builder
	for _, o := range r.Ops {
		b.WriteString(o.Kind + o.Text + "\n")
	}
	return b.String()
}

func TestDiffLinesFindsASingleEdit(t *testing.T) {
	old := "a\nb\nc\nd\ne\n"
	nw := "a\nb\nCHANGED\nd\ne\n"
	r := DiffLines(old, nw, 1)
	if r.Identical {
		t.Fatal("reported identical")
	}
	if r.Added != 1 || r.Removed != 1 {
		t.Errorf("added=%d removed=%d, want 1/1\n%s", r.Added, r.Removed, render(r))
	}
	out := render(r)
	if !strings.Contains(out, "-c\n") || !strings.Contains(out, "+CHANGED\n") {
		t.Errorf("edit not represented:\n%s", out)
	}
}

func TestDiffLinesIdentical(t *testing.T) {
	r := DiffLines("x\ny\n", "x\ny\n", 2)
	if !r.Identical || len(r.Ops) != 0 {
		t.Errorf("identical files produced a diff: %+v", r)
	}
}

func TestDiffLinesAdditionAndRemoval(t *testing.T) {
	r := DiffLines("a\nb\n", "a\nb\nc\n", 0)
	if r.Added != 1 || r.Removed != 0 {
		t.Errorf("append: added=%d removed=%d", r.Added, r.Removed)
	}
	r2 := DiffLines("a\nb\nc\n", "a\nc\n", 0)
	if r2.Added != 0 || r2.Removed != 1 {
		t.Errorf("delete: added=%d removed=%d", r2.Added, r2.Removed)
	}
}

// The case this exists for: a 30 000-line types.xml with three changed lines
// must diff instantly, not quadratically.
func TestDiffLinesHandlesALargeFileWithASmallEdit(t *testing.T) {
	var a, b strings.Builder
	for i := 0; i < 30000; i++ {
		line := fmt.Sprintf("        <nominal>%d</nominal>\n", i)
		a.WriteString(line)
		if i == 15000 {
			b.WriteString("        <nominal>999</nominal>\n")
		} else {
			b.WriteString(line)
		}
	}
	r := DiffLines(a.String(), b.String(), 2)
	if r.Truncated {
		t.Fatal("a three-line edit was reported as too large to diff")
	}
	if r.Added != 1 || r.Removed != 1 {
		t.Errorf("added=%d removed=%d, want 1/1", r.Added, r.Removed)
	}
	if len(r.Ops) > 20 {
		t.Errorf("ops = %d; the common prefix/suffix was not stripped", len(r.Ops))
	}
}

// A rewrite of a huge file must degrade to counts rather than hang.
func TestDiffLinesTruncatesAnEnormousChange(t *testing.T) {
	var a, b strings.Builder
	for i := 0; i < 6000; i++ {
		fmt.Fprintf(&a, "old %d\n", i)
		fmt.Fprintf(&b, "new %d\n", i)
	}
	r := DiffLines(a.String(), b.String(), 2)
	if !r.Truncated {
		t.Fatal("expected the diff to be truncated")
	}
	if len(r.Ops) != 0 {
		t.Error("truncated diff should carry no ops")
	}
	if r.Added == 0 || r.Removed == 0 {
		t.Errorf("counts should still be reported: +%d -%d", r.Added, r.Removed)
	}
}

// CRLF and LF versions of the same content are not a real change.
func TestDiffLinesIgnoresLineEndingStyle(t *testing.T) {
	r := DiffLines("a\r\nb\r\n", "a\nb\n", 0)
	if r.Added != 0 || r.Removed != 0 {
		t.Errorf("line-ending change reported as content change: +%d -%d", r.Added, r.Removed)
	}
}

// Edits far apart in a big file (an admin's types.xml beside Bohemia's new
// one): the region between them is too big for the LCS table, Myers' diff
// shows them anyway, with the unchanged run between folded.
func TestDiffLinesFindsFarApartEdits(t *testing.T) {
	var a, b strings.Builder
	for i := 0; i < 30000; i++ {
		line := fmt.Sprintf("        <nominal>%d</nominal>\n", i)
		a.WriteString(line)
		switch i {
		case 100:
			b.WriteString("        <nominal>first</nominal>\n")
		case 29000:
			b.WriteString(line)
			b.WriteString("        <type name=\"NewItem\"/>\n")
		default:
			b.WriteString(line)
		}
	}
	r := DiffLines(a.String(), b.String(), 2)
	if r.Truncated {
		t.Fatal("two small edits were reported as too large to diff")
	}
	if r.Added != 2 || r.Removed != 1 {
		t.Errorf("added=%d removed=%d, want 2/1", r.Added, r.Removed)
	}
	if len(r.Ops) > 30 {
		t.Errorf("ops = %d; the unchanged run between the edits was not folded", len(r.Ops))
	}
	var minus, plus []int
	folds := 0
	for _, o := range r.Ops {
		switch {
		case o.Kind == "-":
			minus = append(minus, o.OldLine)
		case o.Kind == "+":
			plus = append(plus, o.NewLine)
		case o.Text == "⋯":
			folds++
		}
	}
	if len(minus) != 1 || minus[0] != 101 || len(plus) != 2 || plus[0] != 101 || plus[1] != 29002 || folds != 1 {
		t.Errorf("- at %v, + at %v, %d folds", minus, plus, folds)
	}
}

// Myers' script is a shortest one: it rebuilds b from a with as many edits as
// the LCS says are needed.
func TestMyersMatchesLCS(t *testing.T) {
	words := []string{"a", "b", "c", "d"}
	seed := uint32(7)
	rnd := func(n int) int { seed = seed*1664525 + 1013904223; return int(seed>>16) % n }
	for round := 0; round < 300; round++ {
		a := make([]string, rnd(12))
		b := make([]string, rnd(12))
		for i := range a {
			a[i] = words[rnd(len(words))]
		}
		for i := range b {
			b[i] = words[rnd(len(words))]
		}
		es, ok := myersDiff(a, b, 100)
		if !ok {
			t.Fatal("small inputs must diff")
		}
		var rebuilt []string
		edits := 0
		for _, e := range es {
			switch e.kind {
			case ' ':
				if a[e.i] != b[e.j] {
					t.Fatalf("round %d: kept lines differ", round)
				}
				rebuilt = append(rebuilt, a[e.i])
			case '+':
				rebuilt = append(rebuilt, b[e.j])
				edits++
			case '-':
				edits++
			}
		}
		if strings.Join(rebuilt, ",") != strings.Join(b, ",") {
			t.Fatalf("round %d: %v → %v rebuilt %v", round, a, b, rebuilt)
		}
		lcs := 0
		for _, o := range lcsDiff(a, b, 0) {
			if o.Kind == " " {
				lcs++
			}
		}
		if want := len(a) + len(b) - 2*lcs; edits != want {
			t.Fatalf("round %d: %d edits, the shortest is %d", round, edits, want)
		}
	}
}
