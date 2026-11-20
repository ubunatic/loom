// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"errors"
	"slices"
	"testing"
)

// clipTestBackend is a ClipboardBackend that records calls and returns canned
// paste results.
type clipTestBackend struct {
	paste    string
	pasteErr error
	copied   []string
	pastes   int
}

func (b *clipTestBackend) Copy(text string) error {
	b.copied = append(b.copied, text)
	return nil
}

func (b *clipTestBackend) Paste() (string, error) {
	b.pastes++
	return b.paste, b.pasteErr
}

// clipTestWriter returns an OSC 52 writer that records each call.
func clipTestWriter(written *[]string) func(string) {
	return func(text string) { *written = append(*written, text) }
}

func TestRichTextEditCopyWritesByMode(t *testing.T) {
	cases := []struct {
		name        string
		mode        ClipboardMode
		wantOSC     []string
		wantBackend []string
	}{
		{"terminal", ClipboardTerminal, []string{"b cd"}, nil},
		{"system", ClipboardSystem, nil, []string{"b cd"}},
		{"both", ClipboardBoth, []string{"b cd"}, []string{"b cd"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := richTestEditor(RichSpan{Text: "ab "}, RichSpan{Text: "cd", Style: Style{Bold: true}})
			var osc []string
			backend := &clipTestBackend{}
			e.SetClipboardWriter(clipTestWriter(&osc))
			e.SetClipboard(tc.mode, backend)
			e.SetSelection(RichPosition{Offset: 1}, RichPosition{Offset: 5})
			richTestKey(e, "ctrl-c")
			if !slices.Equal(osc, tc.wantOSC) {
				t.Fatalf("OSC 52 writes = %q, want %q", osc, tc.wantOSC)
			}
			if !slices.Equal(backend.copied, tc.wantBackend) {
				t.Fatalf("backend copies = %q, want %q", backend.copied, tc.wantBackend)
			}
			if got := richTestText(e); got != "ab cd" {
				t.Fatalf("copy changed the document: %q", got)
			}
		})
	}
}

func TestRichTextEditCopyWithoutWriterOrBackendIsSafe(t *testing.T) {
	e := richTestEditor(RichSpan{Text: "ab cd"})
	e.SetClipboard(ClipboardBoth, nil)
	e.SetSelection(RichPosition{Offset: 0}, RichPosition{Offset: 2})
	richTestKey(e, "ctrl-c")
	richTestKey(e, "ctrl-x")
	if got := richTestText(e); got != " cd" {
		t.Fatalf("cut without a writer = %q, want \" cd\"", got)
	}
}

func TestRichTextEditCutPublishesPlainText(t *testing.T) {
	e := richTestEditor(RichSpan{Text: "ab "}, RichSpan{Text: "cd", Style: Style{Bold: true}})
	var osc []string
	backend := &clipTestBackend{}
	e.SetClipboardWriter(clipTestWriter(&osc))
	e.SetClipboard(ClipboardBoth, backend)
	e.SetSelection(RichPosition{Offset: 0}, RichPosition{Offset: 2})
	richTestKey(e, "ctrl-x")
	if !slices.Equal(osc, []string{"ab"}) || !slices.Equal(backend.copied, []string{"ab"}) {
		t.Fatalf("cut wrote OSC %q and backend %q, want \"ab\" to both", osc, backend.copied)
	}
	if got := richTestText(e); got != " cd" {
		t.Fatalf("cut text = %q", got)
	}
}

func TestRichTextEditCopyWithoutSelectionWritesNothing(t *testing.T) {
	e := richTestEditor(RichSpan{Text: ""})
	var osc []string
	backend := &clipTestBackend{}
	e.SetClipboardWriter(clipTestWriter(&osc))
	e.SetClipboard(ClipboardBoth, backend)
	if got := e.ConsumeKey(KeyEvent{Key: "ctrl-c"}); got != Ignored() {
		t.Fatal("copy with nothing to copy must be Ignored")
	}
	if len(osc) != 0 || len(backend.copied) != 0 {
		t.Fatalf("copy with nothing selected wrote OSC %q and backend %q", osc, backend.copied)
	}
}

func TestRichTextEditPasteRule(t *testing.T) {
	cases := []struct {
		name        string
		mode        ClipboardMode
		withBackend bool
		paste       string
		pasteErr    error
		want        string
		wantBold    bool
		wantPastes  int
	}{
		{"terminal ignores the system clipboard", ClipboardTerminal, true, "zzz", nil, "ab cdcd", true, 0},
		{"system text equal to the last copy keeps styles", ClipboardBoth, true, "cd", nil, "ab cdcd", true, 1},
		{"other system text pastes as plain text", ClipboardBoth, true, "one\r\ntwo\x1b", nil, "ab cdone\ntwo", false, 1},
		{"system mode pastes other text too", ClipboardSystem, true, "xyz", nil, "ab cdxyz", false, 1},
		{"read error falls back to the internal clip", ClipboardSystem, true, "", errors.New("boom"), "ab cdcd", true, 1},
		{"empty system clipboard falls back to the internal clip", ClipboardBoth, true, "", nil, "ab cdcd", true, 1},
		{"no backend falls back to the internal clip", ClipboardSystem, false, "", nil, "ab cdcd", true, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := richTestEditor(RichSpan{Text: "ab "}, RichSpan{Text: "cd", Style: Style{Bold: true}})
			// The copy runs in terminal mode so that it makes no backend calls.
			e.SetSelection(RichPosition{Offset: 3}, RichPosition{Offset: 5})
			richTestKey(e, "ctrl-c")
			e.ClearSelection()
			e.Cursor.Offset = 5

			backend := &clipTestBackend{paste: tc.paste, pasteErr: tc.pasteErr}
			var b ClipboardBackend
			if tc.withBackend {
				b = backend
			}
			e.SetClipboard(tc.mode, b)
			richTestKey(e, "ctrl-v")

			if got := richTestText(e); got != tc.want {
				t.Fatalf("paste = %q, want %q", got, tc.want)
			}
			spans := e.Document.Lines[0].Spans
			if last := spans[len(spans)-1]; last.Style.Bold != tc.wantBold {
				t.Fatalf("last pasted span bold = %v, want %v (spans %#v)", last.Style.Bold, tc.wantBold, spans)
			}
			if backend.pastes != tc.wantPastes {
				t.Fatalf("backend pastes = %d, want %d", backend.pastes, tc.wantPastes)
			}
		})
	}
}

func TestRichTextEditPasteWithoutCopyUsesSystemText(t *testing.T) {
	e := richTestEditor(RichSpan{Text: "x"})
	backend := &clipTestBackend{paste: "hi"}
	e.SetClipboard(ClipboardBoth, backend)
	e.Cursor.Offset = 1
	richTestKey(e, "ctrl-v")
	if got := richTestText(e); got != "xhi" {
		t.Fatalf("paste without a prior copy = %q, want \"xhi\"", got)
	}
}
