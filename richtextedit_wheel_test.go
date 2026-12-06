// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import "testing"

// wheelEditor returns a drawn RichTextEdit over a document of the given line
// count, with popovers off and the requested focus state.
func wheelEditor(lines int, focused bool) *RichTextEdit {
	e := NewRichTextEdit(revealDocument(lines, 10))
	e.ShowPopover = false
	e.SetFocus(focused)
	e.Draw(NewCanvas(20, 6), Rect{W: 20, H: 6})
	return e
}

func richWheel(e *RichTextEdit, action MouseAction, count int) {
	for range count {
		e.ConsumeMouse(MouseEvent{Action: action, X: 0, Y: 0})
	}
}

func TestRichTextEditWheelScrollsPastCursorWhileFocused(t *testing.T) {
	e := wheelEditor(40, true)
	richWheel(e, MouseScrollDown, 3)
	e.Draw(NewCanvas(20, 6), Rect{W: 20, H: 6})
	if e.ScrollY != 3 {
		t.Fatalf("three wheel-down steps snapped back to the cursor: ScrollY=%d, want 3", e.ScrollY)
	}
	e.Draw(NewCanvas(20, 6), Rect{W: 20, H: 6})
	if e.ScrollY != 3 {
		t.Fatalf("second frame snapped back to the cursor: ScrollY=%d, want 3", e.ScrollY)
	}
}

func TestRichTextEditWheelClampsToDocumentBounds(t *testing.T) {
	e := wheelEditor(40, true)
	richWheel(e, MouseScrollDown, 100)
	e.Draw(NewCanvas(20, 6), Rect{W: 20, H: 6})
	if want := 40 - e.lastRect.H; e.ScrollY != want {
		t.Fatalf("wheel past the end: ScrollY=%d, want %d", e.ScrollY, want)
	}
	richWheel(e, MouseScrollUp, 100)
	e.Draw(NewCanvas(20, 6), Rect{W: 20, H: 6})
	if e.ScrollY != 0 {
		t.Fatalf("wheel past the top: ScrollY=%d, want 0", e.ScrollY)
	}
}

func TestRichTextEditWheelDetachedFromRevealHighlight(t *testing.T) {
	e := wheelEditor(40, false)
	e.Highlights = []RichTextHighlight{{From: RichPosition{Line: 30}, To: RichPosition{Line: 30, Offset: 3}, Reveal: true}}
	e.Draw(NewCanvas(20, 6), Rect{W: 20, H: 6})
	revealed := e.ScrollY
	if revealed == 0 {
		t.Fatal("reveal highlight did not scroll the unfocused editor")
	}
	richWheel(e, MouseScrollUp, 2)
	e.Draw(NewCanvas(20, 6), Rect{W: 20, H: 6})
	if want := revealed - 2; e.ScrollY != want {
		t.Fatalf("wheel-up snapped back to the reveal line: ScrollY=%d, want %d", e.ScrollY, want)
	}
}

func TestRichTextEditKeyboardMoveReFollowsCursor(t *testing.T) {
	e := wheelEditor(40, true)
	richWheel(e, MouseScrollDown, 10)
	e.Draw(NewCanvas(20, 6), Rect{W: 20, H: 6})
	if e.ScrollY != 10 {
		t.Fatalf("wheel-down setup: ScrollY=%d, want 10", e.ScrollY)
	}
	e.moveCursor(RichPosition{Line: 30}, false)
	e.Draw(NewCanvas(20, 6), Rect{W: 20, H: 6})
	if want := 30 - e.lastRect.H + 1; e.ScrollY != want {
		t.Fatalf("cursor move did not follow: ScrollY=%d, want %d", e.ScrollY, want)
	}
}

func TestRichTextEditEditReFollowsCursor(t *testing.T) {
	e := wheelEditor(40, true)
	richWheel(e, MouseScrollDown, 10)
	e.Draw(NewCanvas(20, 6), Rect{W: 20, H: 6})
	richTestType(e, "z")
	e.Draw(NewCanvas(20, 6), Rect{W: 20, H: 6})
	if e.ScrollY != 0 {
		t.Fatalf("edit did not re-follow the cursor: ScrollY=%d, want 0", e.ScrollY)
	}
}
