// Copyright (c) 2026 Aristarh Ucolov.
package util

import (
	"encoding/json"
	"strings"
	"testing"
)

const gameplayText = `{
    "version": 131,
    "GeneralData": {
        "disableBaseDamage": false,
        "note": "a, b: {c}"
    },
    "WorldsData": {
        "lightingConfig": 0,
        "objectSpawnersArr": ["old.json", "x.json"],
        "environmentMinTemps": [-3, -2.0, 1e2]
    },
    "PlayerData": {}
}
`

func TestSetJSONStringsTouchesNothingElse(t *testing.T) {
	path := []string{"WorldsData", "objectSpawnersArr"}
	got, err := SetJSONStrings([]byte(gameplayText), path, []string{"custom/town.json"})
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(gameplayText, `["old.json", "x.json"]`, "[\n            \"custom/town.json\"\n        ]", 1)
	if string(got) != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	// Emptied and filled again.
	if got, err = SetJSONStrings(got, path, nil); err != nil || !strings.Contains(string(got), `"objectSpawnersArr": [],`) {
		t.Fatalf("%v\n%s", err, got)
	}
}

func TestSetJSONStringsAddsWhatIsMissing(t *testing.T) {
	for name, tc := range map[string]struct{ in, want string }{
		"key": {
			"{\n    \"WorldsData\": {\n        \"lightingConfig\": 0\n    }\n}",
			"{\n    \"WorldsData\": {\n        \"lightingConfig\": 0,\n        \"objectSpawnersArr\": [\n            \"a.json\"\n        ]\n    }\n}",
		},
		"section": {
			"{\n  \"version\": 131\n}\n",
			"{\n  \"version\": 131,\n  \"WorldsData\": {\n      \"objectSpawnersArr\": [\n          \"a.json\"\n      ]\n  }\n}\n",
		},
		"in an empty section": {
			"{\n    \"WorldsData\": {}\n}",
			"{\n    \"WorldsData\": {\n        \"objectSpawnersArr\": [\n            \"a.json\"\n        ]\n    }\n}",
		},
		"in an empty file": {
			"{}",
			"{\n    \"WorldsData\": {\n        \"objectSpawnersArr\": [\n            \"a.json\"\n        ]\n    }\n}",
		},
		"windows line ends and a byte order mark": {
			"\ufeff{\r\n    \"version\": 131\r\n}\r\n",
			"\ufeff{\r\n    \"version\": 131,\r\n    \"WorldsData\": {\r\n        \"objectSpawnersArr\": [\r\n            \"a.json\"\r\n        ]\r\n    }\r\n}\r\n",
		},
	} {
		got, err := SetJSONStrings([]byte(tc.in), []string{"WorldsData", "objectSpawnersArr"}, []string{"a.json"})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if string(got) != tc.want {
			t.Errorf("%s: got\n%q\nwant\n%q", name, got, tc.want)
		}
		if !json.Valid([]byte(strings.TrimPrefix(string(got), "\ufeff"))) {
			t.Errorf("%s: not JSON any more:\n%s", name, got)
		}
	}
}

func TestSetJSONStringsRefusesBrokenFiles(t *testing.T) {
	for _, in := range []string{"", "[]", `{"a": 1`, `{"a": 1} trailing`, "{\n\"a\": 1,\n}", `{"WorldsData": 5}`} {
		if out, err := SetJSONStrings([]byte(in), []string{"WorldsData", "objectSpawnersArr"}, []string{"a.json"}); err == nil {
			t.Errorf("%q was rewritten to %q", in, out)
		}
	}
	_, err := SetJSONStrings([]byte("{\n\"a\": 1,\n}"), []string{"b"}, nil)
	if err == nil || !strings.HasPrefix(err.Error(), "line 3:") {
		t.Errorf("the message does not name the line: %v", err)
	}
}

func TestLenientJSON(t *testing.T) {
	in := "{ // note\n \"a\": \"// kept\", /* gone\n */ \"b\": [1, 2,], }"
	got := LenientJSON([]byte(in))
	if !json.Valid(got) || !strings.Contains(string(got), "// kept") || strings.Count(string(got), "\n") != 2 {
		t.Fatalf("%q", got)
	}
}
