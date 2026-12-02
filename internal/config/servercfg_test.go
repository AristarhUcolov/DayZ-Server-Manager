package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The exact block the user pasted in their bug report.
const userMissionsBlock = `hostname = "DayZ Server";

class Missions
{
    class DayZ
    {
        template="dayzOffline.chernarusplus"; // Mission to load on server startup. <MissionName>.<TerrainName>
					      // Vanilla mission: dayzOffline.chernarusplus
					      // DLC mission: dayzOffline.enoch
    };
};

password = "";
`

func TestSetMissionTemplate_ReplacesInPlace(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "serverDZ.cfg")
	if err := os.WriteFile(path, []byte(userMissionsBlock), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadServerCfg(path)
	if err != nil {
		t.Fatalf("LoadServerCfg: %v", err)
	}
	if got := cfg.MissionTemplate(); got != "dayzOffline.chernarusplus" {
		t.Fatalf("MissionTemplate before set: got %q, want chernarusplus", got)
	}
	if !cfg.SetMissionTemplate("dayzOffline.enoch") {
		t.Fatal("SetMissionTemplate returned false")
	}
	if got := cfg.MissionTemplate(); got != "dayzOffline.enoch" {
		t.Fatalf("MissionTemplate after set: got %q, want enoch", got)
	}
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	saved, _ := os.ReadFile(path)
	count := strings.Count(string(saved), "class Missions")
	if count != 1 {
		t.Fatalf("class Missions appears %d times after save; want 1\n%s", count, string(saved))
	}
	if !strings.Contains(string(saved), `template="dayzOffline.enoch"`) {
		t.Fatalf("saved file missing new template:\n%s", string(saved))
	}
}

// A numeric password used to be written bare — `password = 1234;` — which
// BattlEye reads as no password at all. The panel reported "saved" while
// locking every player out.
func TestSetStringAlwaysQuotes(t *testing.T) {
	cfg := &ServerCfg{}
	cfg.SetString("password", "1234")
	cfg.SetString("hostname", "12345")
	cfg.SetString("passwordAdmin", "0000")

	for _, k := range []string{"password", "hostname", "passwordAdmin"} {
		v := ""
		for _, e := range cfg.Entries {
			if e.Key == k {
				v = e.Value
			}
		}
		if len(v) < 2 || v[0] != '"' || v[len(v)-1] != '"' {
			t.Errorf("%s was written as %s — must be a quoted string", k, v)
		}
	}
	// And it must read back as the original text.
	if got, _ := cfg.Get("password"); got != "1234" {
		t.Errorf("password round-tripped as %q", got)
	}
}

// Enfusion escapes an embedded quote by doubling it, not with a backslash;
// reading gives the text back.
func TestSetStringDoublesEmbeddedQuotes(t *testing.T) {
	cfg := &ServerCfg{}
	cfg.SetString("hostname", `My "Best" Server`)
	raw := ""
	for _, e := range cfg.Entries {
		if e.Key == "hostname" {
			raw = e.Value
		}
	}
	if raw != `"My ""Best"" Server"` {
		t.Errorf("embedded quotes were not doubled: %s", raw)
	}
	if v, _ := cfg.Get("hostname"); v != `My "Best" Server` {
		t.Errorf("read back as %s", v)
	}
	// A line break would cut the setting's line: a value is one line.
	cfg.SetString("hostname", "A\r\nB\nC")
	if v, _ := cfg.Get("hostname"); v != "A B C" {
		t.Errorf("line breaks kept: %q", v)
	}
}

// What the panel shows is what it writes back: saving the settings page
// without a change leaves a quote in a name or a password as it was (it
// used to double on every save — the password changed under the players).
func TestQuotedValuesSurviveSaves(t *testing.T) {
	p := filepath.Join(t.TempDir(), "serverDZ.cfg")
	orig := "hostname = \"My \"\"Best\"\" Server\";\npassword = \"a\"\"b\";\nmotd[] = {\"Say \"\"hi\"\"\"};\n"
	if err := os.WriteFile(p, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		cfg, err := LoadServerCfg(p)
		if err != nil {
			t.Fatal(err)
		}
		vals := cfg.AsMap()
		if vals["hostname"] != `My "Best" Server` || vals["password"] != `a"b` {
			t.Fatalf("save %d: the panel would show %q / %q", i, vals["hostname"], vals["password"])
		}
		cfg.SetString("hostname", vals["hostname"])
		cfg.SetString("password", vals["password"])
		motd, _ := cfg.GetArray("motd")
		cfg.SetArray("motd", motd)
		if err := cfg.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := os.ReadFile(p); string(got) != orig {
		t.Fatalf("the file changed by saving it as it was:\n%s", got)
	}
}

// A file that spells a key with different casing must be updated, not
// duplicated — two definitions of the same key is a broken server.cfg.
func TestSetIsCaseInsensitiveAndDoesNotDuplicate(t *testing.T) {
	cfg := &ServerCfg{Entries: []ServerCfgEntry{
		{Kind: EntryKV, Key: "hostName", Value: `"old"`},
	}}
	cfg.SetString("hostname", "new")
	n := 0
	for _, e := range cfg.Entries {
		if e.Kind == EntryKV && strings.EqualFold(e.Key, "hostname") {
			n++
			if e.Value != `"new"` {
				t.Errorf("value = %s, want \"new\"", e.Value)
			}
		}
	}
	if n != 1 {
		t.Errorf("key defined %d times after Set — must stay 1", n)
	}
}

// A save must not reformat the admin's file: untouched lines come back byte
// for byte (spacing, tab-aligned comments, whitespace-only lines), and a
// changed value is swapped inside its own line.
func TestSaveKeepsLinesAsWritten(t *testing.T) {
	const src = "hostname = \"EXAMPLE NAME\";  // Server name\n" +
		"password = \"\";              // Password to connect to the server\n" +
		"description = \"PvE; no raids\";\t\t\t// Description\n" +
		" \n" +
		"thirdPersonView=1;          // 3rd person view\n" +
		"maxPlayers = 60;            // Maximum amount of players\n"
	dir := t.TempDir()
	path := filepath.Join(dir, "serverDZ.cfg")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadServerCfg(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := cfg.Get("description"); got != "PvE; no raids" {
		t.Errorf("description = %q — a ';' inside quotes cut the value", got)
	}
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != src {
		t.Fatalf("an unchanged file was rewritten:\n%s", data)
	}

	// A file whose last line has no line ending keeps it that way.
	trimmed := strings.TrimSuffix(src, "\n")
	os.WriteFile(path, []byte(trimmed), 0o644)
	if c2, err := LoadServerCfg(path); err != nil || c2.Save(path) != nil {
		t.Fatalf("round trip without a final newline: %v", err)
	}
	if data, _ := os.ReadFile(path); string(data) != trimmed {
		t.Fatalf("a final line ending was added: %q", data)
	}
	os.WriteFile(path, []byte(src), 0o644)
	if cfg, err = LoadServerCfg(path); err != nil {
		t.Fatal(err)
	}

	cfg.Set("maxPlayers", 80)
	cfg.Set("thirdPersonView", 1) // same value: the line stays as it was
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(src, "maxPlayers = 60;", "maxPlayers = 80;", 1)
	if data, _ := os.ReadFile(path); string(data) != want {
		t.Fatalf("saving one change touched other lines:\n%s", data)
	}
}

// A Windows file keeps its CRLF line endings, class block included.
func TestSaveKeepsCRLF(t *testing.T) {
	src := "hostname = \"x\";\r\nmaxPlayers = 60;\r\nclass Missions\r\n{\r\n\tclass DayZ\r\n\t{\r\n\t\ttemplate=\"dayzOffline.chernarusplus\";\r\n\t};\r\n};\r\n"
	path := filepath.Join(t.TempDir(), "serverDZ.cfg")
	os.WriteFile(path, []byte(src), 0o644)
	cfg, err := LoadServerCfg(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Set("maxPlayers", 70)
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if want := strings.Replace(src, "60", "70", 1); string(data) != want {
		t.Fatalf("got %q\nwant %q", data, want)
	}
}

func TestDeleteRemovesEveryLineOfTheKey(t *testing.T) {
	src := "hostname = \"x\";\ndisable3rdPerson = 1; // old\nDISABLE3RDPERSON=0;\nthirdPersonView=1;\n"
	p := filepath.Join(t.TempDir(), "serverDZ.cfg")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := LoadServerCfg(p)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Delete("disable3rdPerson") {
		t.Fatal("Delete must report the key it removed")
	}
	if c.Delete("disable3rdPerson") {
		t.Fatal("nothing left to remove")
	}
	if err := c.Save(p); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	if strings.Contains(strings.ToLower(string(got)), "disable3rdperson") || !strings.Contains(string(got), "thirdPersonView=1;") || !strings.Contains(string(got), "hostname = \"x\";") {
		t.Fatalf("after delete:\n%s", got)
	}
}

// motd[] and other array settings are read, rewritten and removed; the rest
// of the file stays as it was, and a multi-line array counts as one.
func TestServerCfgArrays(t *testing.T) {
	path := filepath.Join(t.TempDir(), "serverDZ.cfg")
	src := "hostname = \"X\";\nmotd[] = {\n    \"Welcome\",\n    \"Say \"\"hi\"\"\"\n};\nmotdInterval = 5;\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadServerCfg(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := cfg.GetArray("motd")
	if !ok || len(got) != 2 || got[0] != "Welcome" || got[1] != `Say "hi"` {
		t.Fatalf("motd = %q %v", got, ok)
	}
	if v, _ := cfg.Get("motdInterval"); v != "5" {
		t.Fatalf("motdInterval after the array = %q", v)
	}
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != src {
		t.Fatalf("untouched save changed the file:\n%s", b)
	}
	cfg.SetArray("motd", []string{"One", `Two "2"`})
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), `motd[] = {"One", "Two ""2"""};`) || strings.Contains(string(b), "Welcome") || !strings.Contains(string(b), "motdInterval = 5;") {
		t.Fatalf("SetArray wrote:\n%s", b)
	}
	cfg, _ = LoadServerCfg(path)
	if !cfg.DeleteArray("motd") {
		t.Fatal("DeleteArray found nothing")
	}
	cfg.Save(path)
	if b, _ := os.ReadFile(path); strings.Contains(string(b), "motd[]") {
		t.Fatalf("DeleteArray left:\n%s", b)
	}
}
