// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom_test

import (
	"slices"
	"testing"

	"ubunatic.com/loom"
)

// TestViewportHorizontalWheelPansX checks that the sideways wheel pans
// Viewport.ScrollX one column per report, clamped at both ends, and never
// reaches the child as a mouse event (issue 468).
func TestViewportHorizontalWheelPansX(t *testing.T) {
	child := &viewportChild{width: 8, height: 8}
	viewport := loom.NewViewport(child)
	viewport.ScrollbarMode = loom.ScrollbarNever
	viewport.Draw(loom.NewCanvas(4, 3), loom.Rect{W: 4, H: 3})

	wheel := func(action loom.MouseAction) loom.EventResult {
		return viewport.ConsumeMouse(loom.MouseEvent{Action: action})
	}
	for range 10 {
		if result := wheel(loom.MouseScrollRight); result != loom.Handled() {
			t.Fatalf("right wheel = %+v, want handled", result)
		}
	}
	if viewport.ScrollX != 4 || viewport.ScrollY != 0 {
		t.Fatalf("after right wheel ScrollX=%d ScrollY=%d, want 4 and 0 (clamped)", viewport.ScrollX, viewport.ScrollY)
	}
	wheel(loom.MouseScrollLeft)
	if viewport.ScrollX != 3 {
		t.Fatalf("left wheel ScrollX=%d, want 3", viewport.ScrollX)
	}
	for range 10 {
		wheel(loom.MouseScrollLeft)
	}
	if viewport.ScrollX != 0 {
		t.Fatalf("left wheel at origin ScrollX=%d, want 0", viewport.ScrollX)
	}
	if child.mouse != (loom.MouseEvent{}) {
		t.Fatalf("sideways wheel reached the child as %+v", child.mouse)
	}
}

// TestViewHorizontalWheelMatchesArrowPan checks that the sideways wheel pans
// View's columns with the same limits as the Left and Right arrows (issue 468).
func TestViewHorizontalWheelMatchesArrowPan(t *testing.T) {
	lines := []string{"abcdefghijklmnop"}
	wheel := loom.NewView(lines)
	wheel.Draw(loom.NewCanvas(4, 2), loom.Rect{W: 4, H: 2})
	arrows := loom.NewView(lines)
	arrows.Draw(loom.NewCanvas(4, 2), loom.Rect{W: 4, H: 2})
	for range 30 {
		arrows.ConsumeKey(loom.KeyEvent{Key: "right"})
	}
	for range 30 {
		if result := wheel.ConsumeMouse(loom.MouseEvent{Action: loom.MouseScrollRight}); result != loom.Handled() {
			t.Fatalf("right wheel = %+v, want handled", result)
		}
	}
	if wheel.OffsetX != arrows.OffsetX || wheel.OffsetX == 0 {
		t.Fatalf("wheel OffsetX=%d, arrows OffsetX=%d; want equal and past zero", wheel.OffsetX, arrows.OffsetX)
	}
	if wheel.Scroll != 0 {
		t.Fatalf("sideways wheel moved the vertical offset to %d", wheel.Scroll)
	}
	for range 30 {
		wheel.ConsumeMouse(loom.MouseEvent{Action: loom.MouseScrollLeft})
	}
	if wheel.OffsetX != 0 {
		t.Fatalf("left wheel at origin OffsetX=%d, want 0", wheel.OffsetX)
	}
}

// TestTableHorizontalWheelMovesCellCursor checks that, in cell-cursor mode, the
// sideways wheel moves the cursor one column as the arrow keys do, stops at the
// edges, and that a table without cell cursor ignores it (issue 468).
func TestTableHorizontalWheelMovesCellCursor(t *testing.T) {
	cols := []loom.Column{{Header: "ID", Width: 3}, {Header: "A", Width: 5}, {Header: "B", Width: 5}}
	rows := []loom.Row{{Key: "r", Cells: []string{"row", "aaaaa", "bbbbb"}}}
	tbl := loom.NewTable(cols, rows)
	tbl.CellCursor = true
	var gotCols []int
	tbl.OnCellSelect = func(_, col int) {
		gotCols = append(gotCols, col)
	}
	wheel := func(action loom.MouseAction) loom.EventResult {
		return tbl.ConsumeMouse(loom.MouseEvent{Action: action})
	}

	if result := wheel(loom.MouseScrollRight); result != loom.Handled() {
		t.Fatalf("right wheel = %+v, want handled", result)
	}
	if result := wheel(loom.MouseScrollRight); result != loom.Handled() {
		t.Fatalf("right wheel to last column = %+v, want handled", result)
	}
	if result := wheel(loom.MouseScrollRight); result != loom.Ignored() {
		t.Fatalf("right wheel past last column = %+v, want ignored", result)
	}
	if result := wheel(loom.MouseScrollLeft); result != loom.Handled() {
		t.Fatalf("left wheel = %+v, want handled", result)
	}
	if want := []int{1, 2, 1}; !slices.Equal(gotCols, want) {
		t.Fatalf("cell columns = %v, want %v", gotCols, want)
	}

	plain := loom.NewTable(cols, rows)
	if result := plain.ConsumeMouse(loom.MouseEvent{Action: loom.MouseScrollRight}); result != loom.Ignored() {
		t.Fatalf("sideways wheel without cell cursor = %+v, want ignored", result)
	}
}
