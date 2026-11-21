// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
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
		name  string
		mode  PrimaryMode
		shift bool
		view  bool
	}{
		{name: "off", mode: PrimaryOff},
		{name: "shift is the terminal paste", mode: PrimaryInternal, shift: true},
		{name: "view mode", mode: PrimaryInternal, view: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			edit, canvas := newPrimaryEdit(t, tc.mode)
			dragSelect(edit, 6, 0, 11, 0)
			edit.ClearSelection()
			edit.ViewMode = tc.view
			edit.Draw(canvas, Rect{W: 30, H: 6})
			middleClick(edit, 6, 1, tc.shift)
			if got := richLinesText(edit.Document.Lines); got != "hello world\nsecond" {
				t.Fatalf("document = %q, want unchanged", got)
			}
		})
	}
}

func TestRichTextEditMiddleClickWithNothingKept(t *testing.T) {
	edit, _ := newPrimaryEdit(t, PrimaryInternal)
	if got := middleClick(edit, 6, 1, false); got.Consumed {
		t.Fatalf("middle-click with nothing kept = %+v, want ignored", got)
	}
}

func TestParsePrimaryMode(t *testing.T) {
	for _, name := range []string{"off", "internal"} {
		mode, err := ParsePrimaryMode(name)
		if err != nil || mode.String() != name {
			t.Errorf("ParsePrimaryMode(%q) = %v, %v", name, mode, err)
		}
	}
	if _, err := ParsePrimaryMode("system"); err == nil {
		t.Error("ParsePrimaryMode(system) succeeded; system primary waits for the issue 489 canary")
	}
}
