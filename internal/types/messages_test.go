// Copyright (c) 2026 Aristarh Ucolov.
package types

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const vanillaMessages = "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\r\n<messages>\r\n<!--\r\nSee https://community.bistudio.com/wiki/DayZ:Server_Messages\r\n    <message>\r\n        <deadline>600</deadline>\r\n    </message>\r\n-->\r\n</messages>\r\n"

func TestMessagesVanillaIsEmptyAndKeepsItsComment(t *testing.T) {
	d, err := ParseMessages([]byte(vanillaMessages))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Messages) != 0 {
		t.Fatalf("the vanilla file's examples are a comment, got %d messages", len(d.Messages))
	}
	out := string(d.Marshal())
	if !strings.Contains(out, "See https://community.bistudio.com/wiki/DayZ:Server_Messages") || !strings.Contains(out, "\r\n") {
		t.Fatalf("comment or CRLF lost:\n%s", out)
	}
}

func TestMessagesRoundTrip(t *testing.T) {
	src := `<?xml version="1.0"?>
<messages>
  <message><deadline>240</deadline><shutdown>1</shutdown><text>#name restarts in #tmin minutes</text></message>
  <message><delay> 2 </delay><onConnect>1</onConnect><text>Welcome & have fun</text></message>
  <message><repeat>60</repeat><text>Join our Discord</text></message>
  <message><deadline>480</deadline><shutdown>true</shutdown><text>later</text></message>
</messages>`
	d, err := ParseMessages([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Messages) != 4 {
		t.Fatalf("got %d messages", len(d.Messages))
	}
	m := d.Messages[1]
	if m.Delay != 2 || !m.OnConnect || m.Text != "Welcome & have fun" {
		t.Fatalf("join message read wrong: %+v", m)
	}
	if d.ShutdownDeadline() != 240 {
		t.Fatalf("the shortest shutdown countdown is 240, got %d", d.ShutdownDeadline())
	}
	path := filepath.Join(t.TempDir(), "messages.xml")
	if err := SaveMessages(path, d); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "<text>Welcome &amp; have fun</text>") || !strings.Contains(string(data), "<onconnect>1</onconnect>") {
		t.Fatalf("written wrong:\n%s", data)
	}
	back, err := LoadMessages(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := range d.Messages {
		if !reflect.DeepEqual(back.Messages[i], d.Messages[i]) {
			t.Fatalf("message %d changed: %+v → %+v", i, d.Messages[i], back.Messages[i])
		}
	}
}

func TestMessagesRefusesWhatDayZCannotUse(t *testing.T) {
	if _, err := ParseMessages([]byte(`<messages><message><repeat>soon</repeat><text>x</text></message></messages>`)); err == nil {
		t.Fatal("a repeat that is not a number was read")
	}
	if _, err := ParseMessages([]byte(`<types></types>`)); err == nil {
		t.Fatal("a file that is not messages.xml was read")
	}
	d := &MessagesDoc{Messages: []ServerMessage{{Shutdown: true, Text: "bye"}}}
	if d.Validate() == nil {
		t.Fatal("a shutdown without a countdown passed")
	}
	d = &MessagesDoc{Messages: []ServerMessage{{Repeat: 5, Text: "  "}}}
	if d.Validate() == nil {
		t.Fatal("an empty message passed")
	}
	if d, err := LoadMessages(filepath.Join(t.TempDir(), "none.xml")); err != nil || len(d.Messages) != 0 {
		t.Fatal("a missing file is an empty document")
	}
}

// A comment from the form, or one that came in broken, is written so the
// file still reads: no "--" inside, no "-" before the "-->".
func TestMessagesCommentsAlwaysRead(t *testing.T) {
	d := &MessagesDoc{Messages: []ServerMessage{{Text: "Hi", Repeat: 5,
		Lead:  []string{"--- Rules ---", "ends with a dash -", "    <!-- broken -- inside -->"},
		Inner: []string{"        <!--<repeat>15</repeat>-->"}}}}
	out := d.Marshal()
	back, err := ParseMessages(out)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	// (Comments before the first message are the file's own.)
	if len(back.Messages) != 1 || len(back.Comments) != 3 || len(back.Messages[0].Inner) != 1 ||
		!strings.Contains(string(out), "<!--<repeat>15</repeat>-->") || !strings.Contains(string(out), "Rules") {
		t.Fatalf("comments lost:\n%s", out)
	}
	// And a file read back is written back the same.
	if again := back.Marshal(); string(again) != string(out) {
		t.Fatalf("second save differs:\n%s\n---\n%s", out, again)
	}
}
