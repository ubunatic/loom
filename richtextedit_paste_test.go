// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import "testing"

// RichTextEdit takes the batch 4 payload at the caret, sanitised as multi-line
// text and inserted as styled text. Line breaks split the line; tab is kept.
func TestRichTextEditConsumePastePayload(t *testing.T) {
	e := richEditorLines("xy")
	e.Cursor = RichPosition{Line: 0, Offset: 1}
	if res := e.ConsumePaste(PasteEvent{Text: batchFourPaste}); !res.Consumed {
		t.Fatal("paste was not consumed")
	}
	if got, want := richTestText(e), "xab\ncd\te\nf\ngy"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

// A paste that sanitises to nothing is not consumed, as with an empty typed key.
func TestRichTextEditPasteOnlyControlsIsIgnored(t *testing.T) {
	e := richEditorLines("abc")
	if res := e.ConsumePaste(PasteEvent{Text: "\x03\x1b"}); res.Consumed {
		t.Fatal("control-only paste was consumed")
	}
	if got := richTestText(e); got != "abc" {
		t.Fatalf("text = %q, want %q", got, "abc")
	}
}

// Paste replaces the selection and one undo step restores the original text.
func TestRichTextEditPasteReplacesSelectionInOneUndoStep(t *testing.T) {
	e := richEditorLines("hello world")
	e.SetSelection(RichPosition{Line: 0, Offset: 0}, RichPosition{Line: 0, Offset: 5})
	if res := e.ConsumePaste(PasteEvent{Text: "X\r\nY\x03"}); !res.Consumed {
		t.Fatal("paste was not consumed")
	}
	if got, want := richTestText(e), "X\nY world"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
	richTestKey(e, "ctrl-z")
	if got, want := richTestText(e), "hello world"; got != want {
		t.Fatalf("after undo text = %q, want %q", got, want)
	}
}

// Read-only views and open overlays take no paste, as they take no typed text.
func TestRichTextEditPasteIgnoredInViewModeAndOverlays(t *testing.T) {
	view := richEditorLines("abc")
	view.ViewMode = true
	if res := view.ConsumePaste(PasteEvent{Text: "X"}); res.Consumed {
		t.Fatal("view mode consumed paste")
	}
	if got := richTestText(view); got != "abc" {
		t.Fatalf("view mode text = %q, want %q", got, "abc")
	}

	help := richEditorLines("abc")
	richTestKey(help, "f1")
	if help.helpPopup == nil {
		t.Fatal("help popup did not open")
	}
	if res := help.ConsumePaste(PasteEvent{Text: "X"}); res.Consumed {
		t.Fatal("paste under the help popup was consumed")
	}
	if got := richTestText(help); got != "abc" {
		t.Fatalf("help popup text = %q, want %q", got, "abc")
	}
}
