// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"strings"
	"testing"
	"time"
)

// newPrimaryEdit returns an editor drawn at the canvas origin with two lines,
// so mouse X/Y are document columns and lines.
func newPrimaryEdit(t *testing.T, mode PrimaryMode) (*RichTextEdit, *Canvas) {
	t.Helper()
	doc := &RichDocument{Lines: []RichLine{
		{Spans: []RichSpan{{Text: "hello "}, {Text: "world", Style: Style{Bold: true}}}},
		{Spans: []RichSpan{{Text: "second"}}},
	}}
	edit := NewRichTextEdit(doc)
	edit.SetPrimary(mode)
	canvas := NewCanvas(30, 6)
	edit.Draw(canvas, Rect{W: 30, H: 6})
	return edit, canvas
}

func dragSelect(edit *RichTextEdit, fromX, fromY, toX, toY int) {
	edit.ConsumeMouse(MouseEvent{Action: MousePress, Button: MouseLeft, X: fromX, Y: fromY})
	edit.ConsumeMouse(MouseEvent{Action: MouseDrag, Button: MouseLeft, X: toX, Y: toY})
	edit.ConsumeMouse(MouseEvent{Action: MouseRelease, Button: MouseLeft, X: toX, Y: toY})
}

func middleClick(edit *RichTextEdit, x, y int, shift bool) EventResult {
	result := edit.ConsumeMouse(MouseEvent{Action: MousePress, Button: MouseMiddle, X: x, Y: y, Shift: shift})
	edit.ConsumeMouse(MouseEvent{Action: MouseRelease, Button: MouseMiddle, X: x, Y: y, Shift: shift})
	return result
}

// TestRichTextEditMiddleClickPastesLastSelection covers issue 489: the last
// ended selection, styles kept, goes in at the middle-click as one undo step,
// and stays kept after the selection is gone.
func TestRichTextEditMiddleClickPastesLastSelection(t *testing.T) {
	edit, canvas := newPrimaryEdit(t, PrimaryInternal)
	dragSelect(edit, 6, 0, 11, 0) // "world", bold
	edit.ConsumeMouse(MouseEvent{Action: MousePress, Button: MouseLeft, X: 0, Y: 1})
	edit.ConsumeMouse(MouseEvent{Action: MouseRelease, Button: MouseLeft, X: 0, Y: 1})
	if edit.HasSelection {
		t.Fatal("a click should clear the selection")
	}
	edit.Draw(canvas, Rect{W: 30, H: 6})
	if got := middleClick(edit, 6, 1, false); !got.Consumed {
		t.Fatalf("middle-click result = %+v, want consumed", got)
	}
	if got := richLinesText(edit.Document.Lines); got != "hello world\nsecondworld" {
		t.Fatalf("document = %q, want the kept selection at the click", got)
	}
	spans := edit.Document.Lines[1].Spans
	if last := spans[len(spans)-1]; last.Text != "world" || !last.Style.Bold {
		t.Fatalf("pasted span = %+v, want bold world", last)
	}
	if edit.Cursor != (RichPosition{Line: 1, Offset: 11}) {
		t.Fatalf("cursor = %+v, want after the paste", edit.Cursor)
	}
	edit.ConsumeKey(KeyEvent{Key: "ctrl-z"})
	if got := richLinesText(edit.Document.Lines); got != "hello world\nsecond" {
		t.Fatalf("after one undo document = %q, want the paste undone", got)
	}
}

func TestRichTextEditMiddleClickWithPopoverOpenPastesAtClick(t *testing.T) {
	doc := &RichDocument{Lines: []RichLine{
		{Spans: []RichSpan{{Text: "hello world"}}}, {}, {}, {}, {},
		{Spans: []RichSpan{{Text: "last"}}},
	}}
	edit := NewRichTextEdit(doc)
	edit.SetPrimary(PrimaryInternal)
	now := time.Unix(1000, 0)
	edit.now = func() time.Time { return now }
	canvas := NewCanvas(60, 8)
	edit.Draw(canvas, Rect{W: 60, H: 8})
	dragSelect(edit, 0, 0, 5, 0) // "hello"
	edit.Draw(canvas, Rect{W: 60, H: 8})
	now = now.Add(time.Minute) // past the popover open delay
	edit.Draw(canvas, Rect{W: 60, H: 8})
	if !edit.popoverOpen() || edit.popoverHit(4, 5) {
		t.Fatal("the format popover should be open over the selection, away from line 5")
	}
	middleClick(edit, 4, 5, false)
	if got := richLinesText(edit.Document.Lines); got != "hello world\n\n\n\n\nlasthello" {
		t.Fatalf("document = %q, want hello inserted at the end of the last line", got)
	}
	if edit.HasSelection {
		t.Fatal("the paste should drop the selection, not keep it")
	}
}

func TestRichTextEditKeyboardSelectionSetsPrimary(t *testing.T) {
	edit, canvas := newPrimaryEdit(t, PrimaryInternal)
	for range 3 {
		edit.ConsumeKey(KeyEvent{Key: "shift-right"})
	}
	edit.ConsumeKey(KeyEvent{Key: "end"})
	edit.Draw(canvas, Rect{W: 30, H: 6})
	middleClick(edit, 6, 1, false)
	if got := richLinesText(edit.Document.Lines); got != "hello world\nsecondhel" {
		t.Fatalf("document = %q, want the Shift+Right selection pasted", got)
	}
}

func TestRichTextEditMiddleClickIgnored(t *testing.T) {
	for _, tc := range []struct {
		name string
		mode PrimaryMode
		view bool
	}{
		{name: "off", mode: PrimaryOff},
		{name: "view mode", mode: PrimaryInternal, view: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			edit, canvas := newPrimaryEdit(t, tc.mode)
			dragSelect(edit, 6, 0, 11, 0)
			edit.ClearSelection()
			edit.ViewMode = tc.view
			edit.Draw(canvas, Rect{W: 30, H: 6})
			middleClick(edit, 6, 1, false)
			if got := richLinesText(edit.Document.Lines); got != "hello world\nsecond" {
				t.Fatalf("document = %q, want unchanged", got)
			}
		})
	}
}

// TestRichTextEditShiftMiddleClickPastesWhenReported: GNOME Terminal reports
// Shift+middle-click to the app instead of pasting, so it inserts as well.
func TestRichTextEditShiftMiddleClickPastesWhenReported(t *testing.T) {
	edit, canvas := newPrimaryEdit(t, PrimaryInternal)
	dragSelect(edit, 6, 0, 11, 0)
	edit.ClearSelection()
	edit.Draw(canvas, Rect{W: 30, H: 6})
	middleClick(edit, 6, 1, true)
	if got := richLinesText(edit.Document.Lines); got != "hello world\nsecondworld" {
		t.Fatalf("document = %q, want world pasted on a reported Shift+middle-click", got)
	}
}

func TestRichTextEditMiddleClickWithNothingKept(t *testing.T) {
	edit, _ := newPrimaryEdit(t, PrimaryInternal)
	if got := middleClick(edit, 6, 1, false); got.Consumed {
		t.Fatalf("middle-click with nothing kept = %+v, want ignored", got)
	}
}

func TestParsePrimaryMode(t *testing.T) {
	for _, name := range []string{"off", "internal", "system", "both"} {
		mode, err := ParsePrimaryMode(name)
		if err != nil || mode.String() != name {
			t.Errorf("ParsePrimaryMode(%q) = %v, %v", name, mode, err)
		}
	}
	if _, err := ParsePrimaryMode("sometimes"); err == nil {
		t.Error("ParsePrimaryMode(sometimes) succeeded")
	}
}

// TestRichTextEditPrimarySystemWritesEndedSelections covers the system layer
// of issue 489: each ended selection goes to the primary writer once; a
// drag in progress, a repeated event and a too-large text write nothing.
func TestRichTextEditPrimarySystemWritesEndedSelections(t *testing.T) {
	for _, mode := range []PrimaryMode{PrimarySystem, PrimaryBoth} {
		t.Run(mode.String(), func(t *testing.T) {
			edit, canvas := newPrimaryEdit(t, mode)
			var written []string
			bindPrimaryTree(edit, func(text string) { written = append(written, text) })
			edit.ConsumeMouse(MouseEvent{Action: MousePress, Button: MouseLeft, X: 6, Y: 0})
			edit.ConsumeMouse(MouseEvent{Action: MouseDrag, Button: MouseLeft, X: 9, Y: 0})
			if len(written) != 0 {
				t.Fatalf("written during the drag = %q, want nothing", written)
			}
			edit.ConsumeMouse(MouseEvent{Action: MouseRelease, Button: MouseLeft, X: 11, Y: 0})
			edit.ConsumeMouse(MouseEvent{Action: MouseHover, Button: MouseNone, X: 2, Y: 1})
			if len(written) != 1 || written[0] != "world" {
				t.Fatalf("written = %q, want one write of world", written)
			}
			// A keyboard selection starts at the caret (end of world).
			edit.ConsumeKey(KeyEvent{Key: "shift-left"})
			if len(written) != 2 || written[1] != "d" {
				t.Fatalf("written after Shift+Left = %q, want d added", written)
			}
			edit.ClearSelection()
			edit.Draw(canvas, Rect{W: 30, H: 6})
			middleClick(edit, 6, 1, false)
			want := "hello world\nsecond"
			if mode == PrimaryBoth {
				want = "hello world\nsecondd"
			}
			if got := richLinesText(edit.Document.Lines); got != want {
				t.Fatalf("after middle-click document = %q, want %q", got, want)
			}
		})
	}
}

func TestRichTextEditPrimaryWriteSkipsOversizedText(t *testing.T) {
	big := strings.Repeat("x", SpeccedDefaults.Editor.ClipboardMaxBytes+1)
	edit := NewRichTextEdit(&RichDocument{Lines: []RichLine{{Spans: []RichSpan{{Text: big}}}}})
	edit.SetPrimary(PrimarySystem)
	wrote := false
	bindPrimaryTree(edit, func(string) { wrote = true })
	edit.selectAll()
	edit.capturePrimary()
	if wrote {
		t.Fatal("a selection over editor.clipboard_max_bytes was written to the primary selection")
	}
}

func TestWriteOSC52SelectionTargetsPrimary(t *testing.T) {
	var b strings.Builder
	if err := writeOSC52Selection(&b, "p", "hi"); err != nil || b.String() != "\x1b]52;p;aGk=\x07" {
		t.Fatalf("writeOSC52Selection = %q, %v", b.String(), err)
	}
}
