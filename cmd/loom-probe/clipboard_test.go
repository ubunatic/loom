// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"errors"
	"strings"
	"testing"
)

func TestDescribeInputNamesMiddleClickAndPaste(t *testing.T) {
	chunk := []byte("\x1b[<1;5;3M\x1b[200~hello q\x1b[201~\x1b[<5;5;3mq")
	got := strings.Join(describeInput(chunk), "\n")
	want := strings.Join([]string{
		"mouse: press middle at 5,3",
		`paste: 7 bytes, starts "hello q"`,
		"mouse: release middle at 5,3 +Shift",
		`key: "q"`,
	}, "\n")
	if got != want {
		t.Fatalf("describeInput =\n%s\nwant\n%s", got, want)
	}
	if rest := string(stripPaste(chunk)); rest != "q" {
		t.Fatalf("stripPaste kept %q, want only the typed q", rest)
	}
}

func TestDescribeOSC52Reply(t *testing.T) {
	for _, tc := range []struct {
		reply string
		err   error
		want  string
	}{
		{"\x1b]52;c;aGVsbG8=\x07", nil, `reply with 5 bytes of text, starts "hello"`},
		{"\x1b]52;p;aGVsbG8=\x1b\\", nil, `reply with 5 bytes of text, starts "hello"`},
		{"\x1b]52;c;@@\x07", nil, "reply with invalid base64 (2 bytes)"},
		{"", errors.New("none within 3s"), "no reply (none within 3s): the terminal does not allow OSC 52 reads"},
	} {
		if got := describeOSC52Reply([]byte(tc.reply), tc.err); got != tc.want {
			t.Errorf("describeOSC52Reply(%q) = %q, want %q", tc.reply, got, tc.want)
		}
	}
}

func TestWriteClipboardEnvListsHelpers(t *testing.T) {
	var b strings.Builder
	writeClipboardEnv(&b, func(name string) (string, error) {
		if name == "wl-copy" || name == "wl-paste" {
			return "/usr/bin/" + name, nil
		}
		return "", errors.New("missing")
	})
	out := b.String()
	if !strings.Contains(out, "helpers found: wl-copy, wl-paste\n") || !strings.Contains(out, "helpers missing: xclip, xsel, pbcopy, pbpaste\n") {
		t.Fatalf("clipboard env output:\n%s", out)
	}
}

func TestOSC52WriteTargetsSelection(t *testing.T) {
	if got := osc52Write("p", "hi"); got != "\x1b]52;p;aGk=\x07" {
		t.Fatalf("osc52Write = %q", got)
	}
}
