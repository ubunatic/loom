// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom_test

import (
	"slices"
	"testing"

	"ubunatic.com/loom"
	"ubunatic.com/loom/loomtest"
)

func assertVTScreensEqual(t *testing.T, label string, gotVT, wantVT *loomtest.VT) {
	t.Helper()
	if got, want := gotVT.Screen(), wantVT.Screen(); !slices.Equal(got, want) {
		t.Fatalf("%s: screen mismatch:\n got: %q\nwant: %q", label, got, want)
	}
	gotCells, wantCells := gotVT.Cells(), wantVT.Cells()
	if len(gotCells) != len(wantCells) {
		t.Fatalf("%s: row count %d != %d", label, len(gotCells), len(wantCells))
	}
	for y := range gotCells {
		if len(gotCells[y]) != len(wantCells[y]) {
			t.Fatalf("%s: row %d col count %d != %d", label, y, len(gotCells[y]), len(wantCells[y]))
		}
		for x := range gotCells[y] {
			if gotCells[y][x] != wantCells[y][x] {
				t.Fatalf("%s: cell (%d,%d) = %+v, want %+v", label, x, y, gotCells[y][x], wantCells[y][x])
			}
		}
	}
	if gotVT.CursorVisible != wantVT.CursorVisible {
		t.Fatalf("%s: cursor visible = %v, want %v", label, gotVT.CursorVisible, wantVT.CursorVisible)
	}
	if wantVT.CursorVisible {
		gx, gy := gotVT.Cursor()
		wx, wy := wantVT.Cursor()
		if gx != wx || gy != wy {
			t.Fatalf("%s: cursor = (%d,%d), want (%d,%d)", label, gx, gy, wx, wy)
		}
	}
}

func TestCanvasFlushDiffMatrixAndVTPlayback(t *testing.T) {
	const cols = 80
	cfg := loom.DefaultResizeConfig()

	diffCanvas := loom.NewCanvas(cols, 24)
	diffCanvas.ColorProfile = loom.ColorProfileTrueColor
	vtDiff := loomtest.NewVT(cols, 24)
	vtFull := loomtest.NewVT(cols, 24)
	// Disable DECAWM on both VTs as Pane does in production.
	_, _ = vtDiff.Write([]byte("\x1b[?7l"))
	_, _ = vtFull.Write([]byte("\x1b[?7l"))

	type step struct {
		name      string
		rows      int
		startRow  int
		clearRows int
		maxBytes  int  // >0 enforces upper bound on diff flush bytes
		wantEmpty bool // enforces 0 bytes emitted
		wantFull  bool // enforces byte-for-byte match with full repaint
		mutate    func(c *loom.Canvas)
	}

	steps := []step{
		{
			name:     "blank",
			rows:     24,
			wantFull: true,
			mutate:   func(c *loom.Canvas) {},
		},
		{
			name:      "unchanged",
			rows:      24,
			wantEmpty: true,
			mutate:    func(c *loom.Canvas) {},
		},
		{
			name:     "one cell",
			rows:     24,
			maxBytes: 99,
			mutate: func(c *loom.Canvas) {
				c.Set(4, 4, loom.Cell{Text: "X"})
			},
		},
		{
			name:     "style only",
			rows:     24,
			maxBytes: 99,
			mutate: func(c *loom.Canvas) {
				c.Set(4, 4, loom.Cell{Text: "X", Style: loom.Style{Bold: true}})
			},
		},
		{
			name:     "wide cell",
			rows:     24,
			maxBytes: 99,
			mutate: func(c *loom.Canvas) {
				c.Set(4, 4, loom.Cell{Text: "界", Style: loom.Style{Bold: true}})
			},
		},
		{
			name:     "wide to narrow",
			rows:     24,
			maxBytes: 99,
			mutate: func(c *loom.Canvas) {
				c.Set(4, 4, loom.Cell{Text: "a"})
				c.Set(5, 4, loom.Cell{Text: "b"})
			},
		},
		{
			name:     "cursor show and move",
			rows:     24,
			maxBytes: 99,
			mutate: func(c *loom.Canvas) {
				c.CursorX, c.CursorY = 10, 5
			},
		},
		{
			name:     "cursor hide",
			rows:     24,
			maxBytes: 99,
			mutate: func(c *loom.Canvas) {
				c.CursorX, c.CursorY = -1, -1
			},
		},
		{
			name:      "shrink",
			rows:      20,
			clearRows: 4,
			mutate: func(c *loom.Canvas) {
				// Simulate Pane allocating a smaller canvas on shrink.
			},
		},
		{
			name: "resize",
			rows: 22,
			mutate: func(c *loom.Canvas) {
				c.Write(2, 2, "resized", loom.Style{FG: loom.ColorRGB(10, 200, 100)})
			},
		},
		{
			name:     "resume invalidation",
			rows:     22,
			wantFull: true,
			mutate: func(c *loom.Canvas) {
				c.InvalidateFlush()
			},
		},
		{
			name:     "startRow change",
			rows:     22,
			startRow: 2,
			wantFull: true,
			mutate:   func(c *loom.Canvas) {},
		},
	}

	// Keep a shadow state of all cells so fullCanvas can replay the exact same frame.
	fullCanvas := loom.NewCanvas(cols, 24)
	fullCanvas.ColorProfile = loom.ColorProfileTrueColor

	for _, s := range steps {
		startRow := s.startRow
		if startRow == 0 {
			startRow = 1
		}
		if s.rows != diffCanvas.Rows() {
			diffCanvas = loom.NewCanvas(cols, s.rows)
			diffCanvas.ColorProfile = loom.ColorProfileTrueColor
			fullCanvas = loom.NewCanvas(cols, s.rows)
			fullCanvas.ColorProfile = loom.ColorProfileTrueColor
		}
		s.mutate(diffCanvas)
		// Apply identical mutations to a fresh fullCanvas (with InvalidateFlush) for reference.
		s.mutate(fullCanvas)
		fullCanvas.InvalidateFlush()

		var dw countingWriter
		diffCanvas.FlushWithConfig(&dw, startRow, s.clearRows, cfg)
		diffBytes := dw.buf.Len()

		var fw countingWriter
		fullCanvas.FlushWithConfig(&fw, startRow, s.clearRows, cfg)

		if s.wantEmpty && diffBytes != 0 {
			t.Fatalf("%s: diff bytes = %d, want 0", s.name, diffBytes)
		}
		if s.wantFull && diffBytes != fw.buf.Len() {
			t.Fatalf("%s: diff bytes = %d, want full repaint %d", s.name, diffBytes, fw.buf.Len())
		}
		if s.maxBytes > 0 {
			if diffBytes >= s.maxBytes {
				t.Fatalf("%s: diff bytes = %d, want < %d (out=%q)", s.name, diffBytes, s.maxBytes, dw.buf.String())
			}
			if cfg.AtomicFlush && dw.writes != 1 {
				t.Fatalf("%s: atomic flush writes = %d, want 1", s.name, dw.writes)
			}
		}

		if _, err := vtDiff.Write([]byte(dw.buf.String())); err != nil {
			t.Fatalf("%s: vtDiff.Write: %v", s.name, err)
		}
		if _, err := vtFull.Write([]byte(fw.buf.String())); err != nil {
			t.Fatalf("%s: vtFull.Write: %v", s.name, err)
		}
		assertVTScreensEqual(t, s.name, vtDiff, vtFull)
	}
}
