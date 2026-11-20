// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"os"
	"path/filepath"
	"testing"
)

// richLineTextOf joins the span texts of line.
func richLineTextOf(line RichLine) string {
	text := ""
	for _, span := range line.Spans {
		text += span.Text
	}
	return text
}

// A literal ESC in a Markdown file is a control rune. It is drawn as the control
// glyph in one cell, so the cursor, a selection and a search highlight must use
// that cell width too (issue 488 M1).
func TestRichTextEditMarkdownLiteralEscapeCells(t *testing.T) {
	path := filepath.Join(t.TempDir(), "doc.md")
	if err := os.WriteFile(path, []byte("界\x1bz\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	edit, err := NewRichTextEditFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	edit.ShowPopover = false
	line := edit.documentLines()[0]
	glyph := SpeccedDefaults.RichTextEdit.FileTypes.ControlGlyph

	// 界 takes cells 0-1, the ESC glyph cell 2, z cell 3.
	if got := richLineColumn(line, 1); got != 2 {
		t.Fatalf("cursor at ESC offset is cell %d, want 2", got)
	}
	if got := richLineColumn(line, 2); got != 3 {
		t.Fatalf("cursor after ESC is cell %d, want 3", got)
	}
	for column, want := range map[int]int{0: 0, 1: 0, 2: 1, 3: 2, 4: 3} {
		if got := richLineOffsetAtColumn(line, column); got != want {
			t.Fatalf("offset at cell %d = %d, want %d", column, got, want)
		}
	}
	if got := richLineTextOf(richLineSetCell(line, 2, "X")); got != "界Xz" {
		t.Fatalf("setting the ESC cell changed %q, want %q", got, "界Xz")
	}
	if got := richLineCell(line, 2); got != "\x1b" {
		t.Fatalf("cell 2 holds %q, want the ESC rune", got)
	}

	edit.Highlights = []RichTextHighlight{{From: RichPosition{Offset: 1}, To: RichPosition{Offset: 2}, Style: Style{BG: ColorIndex(4)}}}
	c := NewCanvas(8, 2)
	edit.Draw(c, c.Bounds())
	if got := c.Get(2, 0); got.Text != glyph || got.Style.BG != ColorIndex(4) {
		t.Fatalf("search highlight on the ESC cell: got %#v, want glyph %q with BG 4", got, glyph)
	}
	if got := c.Get(3, 0); got.Text != "z" || got.Style.BG == ColorIndex(4) {
		t.Fatalf("cell after ESC: got %#v, want z without the highlight", got)
	}
	if got := c.Get(0, 0); got.Text != "界" || got.Style.BG == ColorIndex(4) {
		t.Fatalf("wide cell before ESC: got %#v, want 界 without the highlight", got)
	}

	edit.Highlights = nil
	edit.SetSelection(RichPosition{Offset: 1}, RichPosition{Offset: 2})
	c = NewCanvas(8, 2)
	edit.Draw(c, c.Bounds())
	selected, plain := c.Get(2, 0), c.Get(3, 0)
	if selected.Text != glyph || selected.Style == plain.Style {
		t.Fatalf("selection on the ESC cell: got %#v, unselected z is %#v", selected, plain)
	}
	if got := c.Get(0, 0); got.Style != plain.Style {
		t.Fatalf("selection leaked onto 界: got %#v, want style %#v", got, plain.Style)
	}
}

// richLineStyleAtColumn reads the span that covers a cell, and a control rune
// in its own span takes one cell.
func TestRichLineStyleAtColumnCountsControlCells(t *testing.T) {
	line := RichLine{Spans: []RichSpan{
		{Text: "界", Style: Style{Italic: true}},
		{Text: "\x1b", Style: Style{FG: ColorIndex(2)}},
		{Text: "z", Style: Style{Bold: true}},
	}}
	if style, ok := richLineStyleAtColumn(line, 2); !ok || style != (Style{FG: ColorIndex(2)}) {
		t.Fatalf("style at the ESC cell = %#v, %v; want the ESC span style", style, ok)
	}
	if style, ok := richLineStyleAtColumn(line, 3); !ok || style != (Style{Bold: true}) {
		t.Fatalf("style after the ESC cell = %#v, %v; want the z span style", style, ok)
	}
}
