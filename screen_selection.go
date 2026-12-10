// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"strings"
	"time"
	"unicode"
)

// CellPos is a 0-based (X, Y) coordinate on a Canvas.
type CellPos struct {
	X int
	Y int
}

// SelectionRelease describes the outcome of ScreenSelection.HandleRelease.
type SelectionRelease struct {
	// WasSingleClick is true when a single press/release did not drag, so
	// callers can dispatch click actions (optionally delayed by
	// SpeccedDefaults.Mouse.DoubleClickInterval so double-clicks do not fire
	// single-click actions).
	WasSingleClick bool
	// SelectedText is the plain text extracted from the active selection, or
	// empty when no text was selected.
	SelectedText string
}

// ScreenSelection tracks mouse drag, double-click word, and triple-click line
// selections over a rendered Canvas.
type ScreenSelection struct {
	Active   bool
	Dragging bool
	Anchor   CellPos
	End      CellPos

	// Now provides the clock for multi-click detection; defaults to time.Now.
	Now func() time.Time

	lastTime   time.Time
	lastPos    CellPos
	clickCount int
	moved      bool
}

func (s *ScreenSelection) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Clear resets any active selection.
func (s *ScreenSelection) Clear() {
	s.Active = false
	s.Dragging = false
	s.moved = false
}

// Ordered returns the normalized (start, end) bounds in reading order.
func (s *ScreenSelection) Ordered() (start, end CellPos, ok bool) {
	if !s.Active {
		return CellPos{}, CellPos{}, false
	}
	a, b := s.Anchor, s.End
	if a.Y > b.Y || (a.Y == b.Y && a.X > b.X) {
		a, b = b, a
	}
	return a, b, true
}

// HandlePress starts a drag or advances double-click (word) and triple-click
// (line) selection. canvas may be nil when testing pure press/drag state
// without word or line expansion.
func (s *ScreenSelection) HandlePress(pos CellPos, canvas *Canvas) {
	t := s.now()
	if !s.lastTime.IsZero() &&
		t.Sub(s.lastTime) <= SpeccedDefaults.Mouse.DoubleClickInterval &&
		s.lastPos == pos {
		s.clickCount = s.clickCount%3 + 1
	} else {
		s.clickCount = 1
	}
	s.lastTime = t
	s.lastPos = pos
	s.moved = false

	switch s.clickCount {
	case 2:
		if canvas != nil {
			s.Anchor, s.End = selectionWordBoundsAt(canvas, pos)
			s.Active = true
			s.Dragging = false
			return
		}
	case 3:
		if canvas != nil {
			s.Anchor, s.End = selectionLineBoundsAt(canvas, pos.Y)
			s.Active = true
			s.Dragging = false
			return
		}
	}

	s.Anchor = pos
	s.End = pos
	s.Active = true
	s.Dragging = true
}

// HandleDrag updates the active drag endpoint.
func (s *ScreenSelection) HandleDrag(pos CellPos) {
	if !s.Dragging {
		return
	}
	if pos != s.Anchor {
		s.moved = true
	}
	s.End = pos
}

// HandleRelease finishes a drag or multi-click and extracts the selected text
// from canvas if any.
func (s *ScreenSelection) HandleRelease(pos CellPos, canvas *Canvas) SelectionRelease {
	if s.Dragging {
		if pos != s.Anchor {
			s.moved = true
		}
		s.End = pos
		s.Dragging = false
	}

	if s.clickCount == 1 && !s.moved {
		s.Active = false
		return SelectionRelease{WasSingleClick: true}
	}
	if s.moved {
		s.lastTime = time.Time{}
		s.clickCount = 0
	}

	if canvas == nil || !s.Active {
		return SelectionRelease{}
	}
	return SelectionRelease{
		SelectedText: s.ExtractText(canvas),
	}
}

// Contains reports whether (x, y) is inside the active selection.
func (s *ScreenSelection) Contains(x, y int) bool {
	start, end, ok := s.Ordered()
	if !ok {
		return false
	}
	if y < start.Y || y > end.Y {
		return false
	}
	if start.Y == end.Y {
		return x >= start.X && x <= end.X
	}
	if y == start.Y {
		return x >= start.X
	}
	if y == end.Y {
		return x <= end.X
	}
	return true
}

// ApplyHighlight inverts the style of every selected cell on canvas, snapping
// boundaries to wide-glyph edges and skipping continuation cells so Canvas.Set
// does not toggle wide graphemes twice.
func (s *ScreenSelection) ApplyHighlight(canvas *Canvas) {
	if canvas == nil || !s.Active {
		return
	}
	start, end, ok := s.Ordered()
	if !ok {
		return
	}
	cols, rows := canvas.Cols(), canvas.Rows()
	if cols <= 0 || rows <= 0 || end.Y < 0 || start.Y >= rows {
		return
	}
	if start.Y < 0 {
		start.Y = 0
		start.X = 0
	}
	if end.Y >= rows {
		end.Y = rows - 1
		end.X = cols - 1
	}

	for y := start.Y; y <= end.Y; y++ {
		x0 := 0
		if y == start.Y {
			x0 = max(0, min(start.X, cols-1))
			for x0 > 0 && canvas.Get(x0, y).Continuation {
				x0--
			}
		}
		x1 := cols - 1
		if y == end.Y {
			x1 = max(0, min(end.X, cols-1))
			for x1+1 < cols && canvas.Get(x1+1, y).Continuation {
				x1++
			}
		}
		for x := x0; x <= x1; x++ {
			cell := canvas.Get(x, y)
			if cell.Continuation {
				continue
			}
			cell.Style.Invert = !cell.Style.Invert
			canvas.Set(x, y, cell)
		}
	}
}

// ExtractText reads the selected cells from canvas as plain text, trimming
// trailing spaces on each line, snapping wide-glyph boundaries, and skipping
// continuation cells.
func (s *ScreenSelection) ExtractText(canvas *Canvas) string {
	start, end, ok := s.Ordered()
	if !ok || canvas == nil {
		return ""
	}
	cols, rows := canvas.Cols(), canvas.Rows()
	if cols <= 0 || rows <= 0 || end.Y < 0 || start.Y >= rows {
		return ""
	}
	if start.Y < 0 {
		start.Y = 0
		start.X = 0
	}
	if end.Y >= rows {
		end.Y = rows - 1
		end.X = cols - 1
	}

	lines := make([]string, 0, end.Y-start.Y+1)
	for y := start.Y; y <= end.Y; y++ {
		x0 := 0
		if y == start.Y {
			x0 = max(0, min(start.X, cols-1))
			for x0 > 0 && canvas.Get(x0, y).Continuation {
				x0--
			}
		}
		x1 := cols - 1
		if y == end.Y {
			x1 = max(0, min(end.X, cols-1))
			for x1+1 < cols && canvas.Get(x1+1, y).Continuation {
				x1++
			}
		}
		var b strings.Builder
		for x := x0; x <= x1; x++ {
			cell := canvas.Get(x, y)
			if cell.Continuation {
				continue
			}
			if cell.Text == "" {
				b.WriteByte(' ')
				continue
			}
			b.WriteString(cell.Text)
		}
		lines = append(lines, strings.TrimRight(b.String(), " "))
	}
	return strings.Join(lines, "\n")
}

func selectionWordBoundsAt(canvas *Canvas, pos CellPos) (CellPos, CellPos) {
	cols, rows := canvas.Cols(), canvas.Rows()
	if cols <= 0 || rows <= 0 {
		return pos, pos
	}
	y := max(0, min(pos.Y, rows-1))
	x := max(0, min(pos.X, cols-1))
	for x > 0 && canvas.Get(x, y).Continuation {
		x--
	}

	target := selectionCellClass(canvas.Get(x, y).Text)
	if target == selectionClassSpace {
		return CellPos{X: x, Y: y}, CellPos{X: x, Y: y}
	}

	left := x
	for left > 0 {
		nx := left - 1
		for nx > 0 && canvas.Get(nx, y).Continuation {
			nx--
		}
		if selectionCellClass(canvas.Get(nx, y).Text) != target {
			break
		}
		left = nx
	}

	right := x
	for right+1 < cols {
		nx := right + 1
		for nx < cols && canvas.Get(nx, y).Continuation {
			nx++
		}
		if nx >= cols {
			break
		}
		if selectionCellClass(canvas.Get(nx, y).Text) != target {
			break
		}
		right = nx
	}
	for right+1 < cols && canvas.Get(right+1, y).Continuation {
		right++
	}
	return CellPos{X: left, Y: y}, CellPos{X: right, Y: y}
}

func selectionLineBoundsAt(canvas *Canvas, y int) (CellPos, CellPos) {
	cols, rows := canvas.Cols(), canvas.Rows()
	if cols <= 0 || rows <= 0 {
		return CellPos{X: 0, Y: y}, CellPos{X: 0, Y: y}
	}
	y = max(0, min(y, rows-1))
	last := cols - 1
	for last > 0 {
		cell := canvas.Get(last, y)
		if (cell.Text != "" && cell.Text != " ") || cell.Continuation {
			break
		}
		last--
	}
	return CellPos{X: 0, Y: y}, CellPos{X: last, Y: y}
}

type selectionCharClass int

const (
	selectionClassSpace selectionCharClass = iota
	selectionClassWord
	selectionClassPunct
)

func selectionCellClass(text string) selectionCharClass {
	if text == "" {
		return selectionClassSpace
	}
	for _, r := range text {
		if unicode.IsSpace(r) {
			return selectionClassSpace
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			return selectionClassWord
		}
		return selectionClassPunct
	}
	return selectionClassSpace
}
