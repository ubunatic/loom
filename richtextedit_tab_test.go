// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"os"
	"path/filepath"
	"testing"
)

// A tab in a text file advances to the next tab stop (spec file_types.tab_stop),
// so its width depends on its column. Cursor columns, the drawn cells, selection
// and search highlights all follow the same cells (issue 488 M2).
func TestRichTextEditTabStopCells(t *testing.T) {
	stop := SpeccedDefaults.RichTextEdit.FileTypes.TabStop
	if stop < 1 {
		t.Fatalf("spec tab_stop = %d, want at least 1", stop)
	}
	path := filepath.Join(t.TempDir(), "doc.md")
	if err := os.WriteFile(path, []byte("a\tb\tc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	edit, err := NewRichTextEditFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	edit.ShowPopover = false
	line := edit.documentLines()[0]

	// a takes cell 0; the first tab fills cells 1..stop-1; b is at stop; the
	// second tab fills stop+1..2*stop-1; c is at 2*stop.
	for offset, want := range map[int]int{0: 0, 1: 1, 2: stop, 3: stop + 1, 4: 2 * stop, 5: 2*stop + 1} {
		if got := richLineColumn(line, offset); got != want {
			t.Fatalf("cursor at offset %d is cell %d, want %d", offset, got, want)
		}
	}
	for column, want := range map[int]int{1: 1, stop - 1: 1, stop: 2, stop + 1: 3} {
		if got := richLineOffsetAtColumn(line, column); got != want {
			t.Fatalf("offset at cell %d = %d, want %d", column, got, want)
		}
	}
	if got := richTextCellWidth("\t", 1); got != stop-1 {
		t.Fatalf("tab at cell 1 is %d wide, want %d", got, stop-1)
	}

	c := NewCanvas(2*stop+2, 2)
	edit.Draw(c, c.Bounds())
	if got := c.Get(stop, 0); got.Text != "b" {
		t.Fatalf("cell %d = %q, want b after the first tab", stop, got.Text)
	}
	for x := 1; x < stop; x++ {
		if got := c.Get(x, 0); got.Text != " " {
			t.Fatalf("tab cell %d = %q, want a blank cell", x, got.Text)
		}
	}
	if got := c.Get(2*stop, 0); got.Text != "c" {
		t.Fatalf("cell %d = %q, want c after the second tab", 2*stop, got.Text)
	}

	edit.Highlights = []RichTextHighlight{{From: RichPosition{Offset: 2}, To: RichPosition{Offset: 3}, Style: Style{BG: ColorIndex(4)}}}
	c = NewCanvas(2*stop+2, 2)
	edit.Draw(c, c.Bounds())
	if got := c.Get(stop, 0); got.Style.BG != ColorIndex(4) {
		t.Fatalf("search highlight on b: got %#v, want BG 4 at cell %d", got, stop)
	}
	if got := c.Get(stop-1, 0); got.Style.BG == ColorIndex(4) {
		t.Fatalf("highlight leaked onto the tab cell %d", stop-1)
	}

	edit.Highlights = nil
	edit.SetSelection(RichPosition{Offset: 1}, RichPosition{Offset: 2})
	c = NewCanvas(2*stop+2, 2)
	edit.Draw(c, c.Bounds())
	plain := c.Get(0, 0).Style
	for x := 1; x < stop; x++ {
		if got := c.Get(x, 0); got.Style == plain {
			t.Fatalf("selected tab cell %d is not selected: %#v", x, got)
		}
	}
	if got := c.Get(stop, 0); got.Style != plain {
		t.Fatalf("selection leaked onto b: got %#v, want %#v", got.Style, plain)
	}
}
