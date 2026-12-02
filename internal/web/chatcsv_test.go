// Copyright (c) 2026 Aristarh Ucolov.
package web

import "testing"

// What players typed is not run as a formula when the export is opened in a
// spreadsheet: a cell starting =, +, -, @, a tab or CR is kept as text.
func TestChatCSVText(t *testing.T) {
	for in, want := range map[string]string{
		"=HYPERLINK(\"x\")": "'=HYPERLINK(\"x\")",
		"+7 900":            "'+7 900",
		"-5 hp":             "'-5 hp",
		"@all":              "'@all",
		"\tcmd":             "'\tcmd",
		"\rcmd":             "'\rcmd",
		"hello = world":     "hello = world",
		"Иван":              "Иван",
		"":                  "",
	} {
		if got := csvText(in); got != want {
			t.Errorf("csvText(%q) = %q, want %q", in, got, want)
		}
	}
}
