// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package editor

import (
	"os"
	"path/filepath"
	"testing"

	"ubunatic.com/loom"
	"ubunatic.com/loom/media"
)

// newPasteTestView opens a plain-text note in an edit view with the caret at
// the start of the document.
func newPasteTestView(t *testing.T) (*editView, *loom.RichTextEdit) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(path, []byte("abc\n"), 0600); err != nil {
		t.Fatal(err)
	}
	edit, err := loom.NewRichTextEditFromFileWith(path, media.MarkupOptions(path))
	if err != nil {
		t.Fatal(err)
	}
	v, err := newEditView(edit, path, loom.EditorConfig{Theme: "plain"})
	if err != nil {
		t.Fatal(err)
	}
	edit.Cursor = loom.RichPosition{}
	return v, edit
}

func lineText(edit *loom.RichTextEdit, line int) string {
	var text string
	for _, span := range edit.Document.Lines[line].Spans {
		text += span.Text
	}
	return text
}

// With the editor focused, a paste reaches the document through the view.
func TestEditViewPasteInsertsIntoEditor(t *testing.T) {
	v, edit := newPasteTestView(t)
	if res := v.ConsumePaste(loom.PasteEvent{Text: "x\x1b\ny"}); !res.Consumed {
		t.Fatal("paste was not consumed")
	}
	if got := lineText(edit, 0); got != "x" {
		t.Fatalf("line 0 = %q, want %q", got, "x")
	}
	if got := lineText(edit, 1); got != "yabc" {
		t.Fatalf("line 1 = %q, want %q", got, "yabc")
	}
}

// The file browser and the search panel take no paste, so the document keeps
// its text.
func TestEditViewPasteIgnoredOutsideEditorFocus(t *testing.T) {
	for _, focus := range []editFocus{focusBrowser, focusSearch} {
		v, edit := newPasteTestView(t)
		v.focused = focus
		if res := v.ConsumePaste(loom.PasteEvent{Text: "x"}); res.Consumed {
			t.Fatalf("focus %d consumed paste", focus)
		}
		if got := lineText(edit, 0); got != "abc" {
			t.Fatalf("focus %d changed the document to %q", focus, got)
		}
	}
}
