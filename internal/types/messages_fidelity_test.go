// Copyright (c) 2026 Aristarh Ucolov.
package types

import (
	"strings"
	"testing"
)

// Saving the vanilla CRLF file again and again leaves it as it is: no \r
// piles up in the comment, the declaration stays.
func TestMessagesCRLFIsStable(t *testing.T) {
	d, err := ParseMessages([]byte(vanillaMessages))
	if err != nil {
		t.Fatal(err)
	}
	out := d.Marshal()
	for i := 0; i < 3; i++ {
		if d, err = ParseMessages(out); err != nil {
			t.Fatal(err)
		}
		out = d.Marshal()
	}
	if strings.Contains(string(out), "\r\r") || strings.Count(string(out), "\n") != strings.Count(string(out), "\r\n") {
		t.Fatalf("line ends drift:\n%q", out)
	}
	if string(out) != vanillaMessages {
		t.Errorf("the vanilla file changed on a no-op save:\n%q\nwant\n%q", out, vanillaMessages)
	}
}

// The file's comments survive a save from the form: one before <messages>,
// the header, one between two messages, one inside a message (a field
// switched off) and one after the last. Text is escaped with &, < and >
// only — no numeric references DayZ might show as they are.
func TestMessagesKeepComments(t *testing.T) {
	src := `<?xml version="1.0" encoding="UTF-8"?>
<!-- our server -->
<messages>
    <!-- header -->
    <message>
        <delay>2</delay>
        <onconnect>1</onconnect>
        <text>Welcome</text>
    </message>
    <!-- the reminder -->
    <message>
        <!--<repeat>15</repeat>-->
        <repeat>30</repeat>
        <text>Don't forget: x &lt; y &amp; "z"</text>
    </message>
    <!-- end -->
</messages>
`
	d, err := ParseMessages([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	d.Messages[0].Text = "Hello #name"
	out := string(d.Marshal())
	for _, want := range []string{
		"<!-- our server -->\n<messages>",
		"    <!-- header -->\n    <message>",
		"    <!-- the reminder -->\n    <message>",
		"        <!--<repeat>15</repeat>-->",
		"    <!-- end -->\n</messages>",
		"<text>Hello #name</text>",
		`<text>Don't forget: x &lt; y &amp; "z"</text>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("lost %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "&#39;") || strings.Contains(out, "&#34;") {
		t.Errorf("numeric escapes in:\n%s", out)
	}
	back, err := ParseMessages([]byte(out))
	if err != nil || back.Messages[1].Text != `Don't forget: x < y & "z"` || back.Messages[1].Repeat != 30 {
		t.Fatalf("read back: %v %+v", err, back)
	}
	// A second save changes nothing more.
	if again := string(back.Marshal()); again != out {
		t.Errorf("not stable:\n%s\n---\n%s", out, again)
	}
}
