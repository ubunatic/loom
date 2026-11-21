// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import "testing"

func TestSanitizePasteMultiLine(t *testing.T) {
	cases := map[string]string{
		"a\r\nb\rc":       "a\nb\nc",
		"x\x1b[31my\x07z": "x[31myz",
		"tab\there\n":     "tab\there\n",
		"é\u009bz":        "éz",
		"bad\xffbyte":     "bad�byte",
		"\x7fdel":         "del",
		"nel\u0085line":   "nel\nline",
		"\x03\x1b":        "",
	}
	for in, want := range cases {
		if got := sanitizePasteMultiLine(in); got != want {
			t.Fatalf("sanitizePasteMultiLine(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSanitizePasteSingleLine(t *testing.T) {
	cases := map[string]string{
		"b\nc\r\nd":   "b c d",
		"a\tb":        "a b",
		"x\x03y\x1bz": "xyz",
		"\u0085":      " ",
		"tail\r":      "tail ",
		"plain":       "plain",
	}
	for in, want := range cases {
		if got := sanitizePasteSingleLine(in); got != want {
			t.Fatalf("sanitizePasteSingleLine(%q) = %q, want %q", in, got, want)
		}
	}
}

// The payload from ticket 458 batch 4 carries Ctrl+C, CR, ESC, Tab, CRLF and NEL.
func TestSanitizePastePayloadBatchFour(t *testing.T) {
	const payload = "a\x03b\rc\x1bd\te\r\nf\u0085g"
	if got, want := sanitizePasteMultiLine(payload), "ab\ncd\te\nf\ng"; got != want {
		t.Fatalf("multi-line = %q, want %q", got, want)
	}
	if got, want := sanitizePasteSingleLine(payload), "ab cd e f g"; got != want {
		t.Fatalf("single-line = %q, want %q", got, want)
	}
}
