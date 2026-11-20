// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"
)

const clipboardStubEnv = "LOOM_CLIPBOARD_STUB"

// clipboardStubPrefix re-runs this test binary as a fake helper. The helper's
// own arguments follow the "--" separator and are read back with flag.Args.
func clipboardStubPrefix() []string {
	return []string{os.Args[0], "-test.run=^TestClipboardStubHelper$", "--"}
}

// TestClipboardStubHelper is the fake clipboard helper for the backend tests.
// It runs only in the child process that a test starts, selected by the
// LOOM_CLIPBOARD_STUB environment variable.
func TestClipboardStubHelper(t *testing.T) {
	mode := os.Getenv(clipboardStubEnv)
	if mode == "" {
		t.Skip("runs only as a fake clipboard helper")
	}
	switch mode {
	case "record":
		stdin, _ := io.ReadAll(os.Stdin)
		data, _ := json.Marshal(struct {
			Argv  []string
			Stdin string
		}{flag.Args(), string(stdin)})
		_ = os.WriteFile(os.Getenv("LOOM_CLIPBOARD_STUB_RECORD"), data, 0o600)
	case "paste":
		_, _ = os.Stdout.WriteString(os.Getenv("LOOM_CLIPBOARD_STUB_OUT"))
	case "big":
		size, _ := strconv.Atoi(os.Getenv("LOOM_CLIPBOARD_STUB_OUT"))
		_, _ = os.Stdout.Write(bytes.Repeat([]byte("x"), size))
	case "hang":
		// The backend kills the helper when its timeout expires.
		time.Sleep(time.Hour)
	}
	os.Exit(0)
}

// stubBackend returns a backend whose copy and paste run the stub in mode.
// It also returns the file the record mode writes to.
func stubBackend(t *testing.T, mode, out string, timeout time.Duration, maxBytes int) (*systemClipboard, string) {
	t.Helper()
	record := filepath.Join(t.TempDir(), "record.json")
	t.Setenv(clipboardStubEnv, mode)
	t.Setenv("LOOM_CLIPBOARD_STUB_OUT", out)
	t.Setenv("LOOM_CLIPBOARD_STUB_RECORD", record)
	return &systemClipboard{
		copyArgv:  append(clipboardStubPrefix(), "wl-copy"),
		pasteArgv: append(clipboardStubPrefix(), "wl-paste", "--no-newline"),
		timeout:   timeout,
		maxBytes:  maxBytes,
	}, record
}

func TestParseClipboardMode(t *testing.T) {
	for _, name := range []string{"terminal", "system", "both"} {
		mode, err := ParseClipboardMode(name)
		if err != nil {
			t.Fatalf("ParseClipboardMode(%q): %v", name, err)
		}
		if mode.String() != name {
			t.Fatalf("ParseClipboardMode(%q).String() = %q", name, mode.String())
		}
	}
	if mode, _ := ParseClipboardMode("terminal"); mode != ClipboardTerminal {
		t.Fatal("the zero value must be terminal")
	}
	for _, name := range []string{"", "Both", "sometimes"} {
		if _, err := ParseClipboardMode(name); err == nil {
			t.Fatalf("ParseClipboardMode(%q) accepted an unknown mode", name)
		}
	}
}

func TestSanitizeClipboardText(t *testing.T) {
	cases := map[string]string{
		"a\r\nb\rc":       "a\nb\nc",
		"x\x1b[31my\x07z": "x[31myz",
		"tab\there\n":     "tab\there\n",
		"é\u009bz":        "éz",
		"bad\xffbyte":     "bad�byte",
		"\x7fdel":         "del",
	}
	for in, want := range cases {
		if got := sanitizeClipboardText(in); got != want {
			t.Fatalf("sanitizeClipboardText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDetectClipboardHelpers(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"pbcopy", "pbpaste", "wl-copy", "wl-paste", "xclip"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	env := func(values map[string]string) func(string) string {
		return func(key string) string { return values[key] }
	}
	cases := []struct {
		name      string
		goos      string
		env       map[string]string
		timeout   time.Duration
		wantCopy  []string
		wantPaste []string
	}{
		{"darwin", "darwin", nil, time.Second, []string{"pbcopy"}, []string{"pbpaste"}},
		{"wayland wins over x11", "linux", map[string]string{"WAYLAND_DISPLAY": "w", "DISPLAY": ":0"}, time.Second, []string{"wl-copy"}, []string{"wl-paste", "--no-newline"}},
		{"x11", "linux", map[string]string{"DISPLAY": ":0"}, time.Second, []string{"xclip", "-selection", "clipboard", "-in"}, []string{"xclip", "-selection", "clipboard", "-out"}},
		{"no display", "linux", nil, time.Second, nil, nil},
		{"zero timeout", "linux", map[string]string{"DISPLAY": ":0"}, 0, nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			backend := detectClipboard(tc.goos, env(tc.env), tc.timeout, 1024)
			if tc.wantCopy == nil {
				if backend != nil {
					t.Fatalf("detectClipboard() = %v, want nil", backend)
				}
				return
			}
			got, ok := backend.(*systemClipboard)
			if !ok {
				t.Fatalf("detectClipboard() = %T, want *systemClipboard", backend)
			}
			wantCopy := append([]string{filepath.Join(dir, tc.wantCopy[0])}, tc.wantCopy[1:]...)
			wantPaste := append([]string{filepath.Join(dir, tc.wantPaste[0])}, tc.wantPaste[1:]...)
			if !slices.Equal(got.copyArgv, wantCopy) || !slices.Equal(got.pasteArgv, wantPaste) {
				t.Fatalf("argv = %q / %q, want %q / %q", got.copyArgv, got.pasteArgv, wantCopy, wantPaste)
			}
		})
	}
}

func TestDetectClipboardWithoutHelperIsNil(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	env := func(key string) string {
		if key == "DISPLAY" {
			return ":0"
		}
		return ""
	}
	if backend := detectClipboard("linux", env, time.Second, 1024); backend != nil {
		t.Fatalf("detectClipboard() = %v with no helper on PATH, want nil", backend)
	}
}

func TestSystemClipboardCopySendsArgvAndStdin(t *testing.T) {
	backend, record := stubBackend(t, "record", "", time.Second, 1024)
	if err := backend.Copy("é\nline 2\n"); err != nil {
		t.Fatalf("Copy: %v", err)
	}
	data, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Argv  []string
		Stdin string
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Argv, []string{"wl-copy"}) {
		t.Fatalf("helper argv = %q, want [wl-copy]", got.Argv)
	}
	if got.Stdin != "é\nline 2\n" {
		t.Fatalf("helper stdin = %q", got.Stdin)
	}
}

func TestSystemClipboardPasteReadsSanitisedStdout(t *testing.T) {
	backend, _ := stubBackend(t, "paste", "a\r\nb\x1b", time.Second, 1024)
	text, err := backend.Paste()
	if err != nil {
		t.Fatalf("Paste: %v", err)
	}
	if text != "a\nb" {
		t.Fatalf("Paste() = %q, want %q", text, "a\nb")
	}
}

func TestSystemClipboardPasteTimeout(t *testing.T) {
	backend, _ := stubBackend(t, "hang", "", 50*time.Millisecond, 1024)
	if _, err := backend.Paste(); !errors.Is(err, errClipboardTimeout) {
		t.Fatalf("Paste() error = %v, want errClipboardTimeout", err)
	}
}

func TestSystemClipboardSizeCap(t *testing.T) {
	backend, record := stubBackend(t, "big", "1024", time.Second, 1024)
	text, err := backend.Paste()
	if err != nil || len(text) != 1024 {
		t.Fatalf("Paste() at the cap = %d bytes, err %v; want 1024, nil", len(text), err)
	}

	backend, _ = stubBackend(t, "big", "1025", time.Second, 1024)
	if _, err := backend.Paste(); !errors.Is(err, errClipboardTooLarge) {
		t.Fatalf("Paste() over the cap error = %v, want errClipboardTooLarge", err)
	}

	backend, record = stubBackend(t, "record", "", time.Second, 4)
	if err := backend.Copy("12345"); !errors.Is(err, errClipboardTooLarge) {
		t.Fatalf("Copy() over the cap error = %v, want errClipboardTooLarge", err)
	}
	if _, err := os.Stat(record); !os.IsNotExist(err) {
		t.Fatal("Copy over the cap must not start the helper")
	}
}

func TestSystemClipboardMissingHelper(t *testing.T) {
	absent := filepath.Join(t.TempDir(), "absent")
	backend := &systemClipboard{copyArgv: []string{absent}, pasteArgv: []string{absent}, timeout: time.Second, maxBytes: 1024}
	if err := backend.Copy("x"); err == nil {
		t.Fatal("Copy with a missing helper returned nil")
	}
	if _, err := backend.Paste(); err == nil {
		t.Fatal("Paste with a missing helper returned nil")
	}
}

func TestSystemClipboardIsBackend(t *testing.T) {
	var _ ClipboardBackend = (*systemClipboard)(nil)
}
