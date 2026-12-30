// Copyright (c) 2026 Aristarh Ucolov.
package types

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

// spansByRe is what blockSpans replaces.
func spansByRe(masked, tag string) [][4]int {
	var out [][4]int
	for _, m := range BlockRe(tag).FindAllStringSubmatchIndex(masked, -1) {
		out = append(out, [4]int{m[0], m[1], m[2], m[3]})
	}
	return out
}

func maskByRe(src string) string {
	return regexp.MustCompile(`(?s)<!--.*?-->`).ReplaceAllStringFunc(src, func(m string) string {
		return regexp.MustCompile(`[^\r\n]`).ReplaceAllString(m, " ")
	})
}

// Going through the text finds what the pattern finds, on odd files too.
func TestBlockSpans(t *testing.T) {
	odd := []string{
		"", "<types></types>", "<type name=\"A\"/>", "  <type name=\"A\" />  \r\n\t<type name=\"B\">x</type>\t\r\n",
		"<types><type\n name = \"A\"\n>\n<nominal>1</nominal></type ><type name=\"B\"></type\n></types>",
		"<type name='A'></type><type  id=\"1\" name=\"B\" x.y-z:q=\"2\">q</type>", "<type name=\"A\"><type name=\"B\"></type></type>",
		"<type name=\"A\">never closed", "<type name=\"A\"/><type name=\"B\"", "<type name=\"\"/>", "<type nam=\"A\"/><type name=\"B\"name=\"C\"/>",
		"<type name=\"A\" name=\"B\"/>", "<typed name=\"A\"/><type name=\"B\"></typed></type>", "<!-- <type name=\"A\"/> --><type name=\"B\"/><!-- open",
		"a <!-- one --> <type name=\"A\"/> <!-- two\r\n lines --> b", "<!--><type name=\"A\"/>-->", "<type\tname=\"A\"\t/>\n\n<type name=\"B\"/>\r",
	}
	for _, src := range odd {
		masked := maskComments(src)
		if want := maskByRe(src); masked != want {
			t.Errorf("mask of %q: %q, want %q", src, masked, want)
		}
		if got, want := blockSpans(masked, "type"), spansByRe(masked, "type"); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %v, want %v", src, got, want)
		}
	}
	root := os.Getenv("DZM_MISSIONS")
	files, _ := filepath.Glob(filepath.Join(root, "dayzOffline.*", "*.xml"))
	more, _ := filepath.Glob(filepath.Join(root, "dayzOffline.*", "db", "*.xml"))
	var fast, slow time.Duration
	for _, p := range append(files, more...) {
		data, err := os.ReadFile(p)
		if err != nil || len(data) > 3<<20 {
			continue
		}
		src := string(data)
		for _, tag := range []string{"type", "event", "group", "cargo", "attachments"} {
			if !strings.Contains(src, "<"+tag+" ") {
				continue
			}
			start := time.Now()
			masked := maskComments(src)
			got := blockSpans(masked, tag)
			fast += time.Since(start)
			start = time.Now()
			want := spansByRe(maskByRe(src), tag)
			slow += time.Since(start)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s <%s>: %d entries, want %d", p, tag, len(got), len(want))
			}
		}
	}
	if root != "" {
		t.Logf("%d files: %v instead of %v", len(files)+len(more), fast, slow)
	}
}
