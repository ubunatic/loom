// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom_test

import (
	"slices"
	"strings"
	"testing"

	"ubunatic.com/loom"
	"ubunatic.com/loom/loomtest"
)

func TestCanvasFlushPreservesRightBorderWithAutoWrapDisabled(t *testing.T) {
	for _, width := range []int{1, 2, 40, 80} {
		c := loom.NewCanvas(width, 3)
		for y := range 3 {
			c.Set(width-1, y, loom.Cell{Text: "│"})
		}
		vt := loomtest.NewVT(width, 3)
		if _, err := vt.Write([]byte("\x1b[?7l")); err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		c.Flush(&out, 1)
		if _, err := vt.Write([]byte(out.String())); err != nil {
			t.Fatal(err)
		}
		for y := range 3 {
			if got := vt.Cells()[y][width-1].Rune; got != '│' {
				t.Fatalf("width %d row %d border = %q", width, y, got)
			}
		}
		if !strings.Contains(out.String(), "\x1b[1;1H\x1b[K") {
			t.Fatal("row clear must precede drawing, while cursor is at column 1")
		}
	}
}

// ── A4: Canvas.Flush — absolute row positioning + cursor placement ────────────

func TestCanvasFlushRowPositioning(t *testing.T) {
	c := loom.NewCanvas(3, 2)
	c.Write(0, 0, "ab", loom.Reset)
	c.Write(0, 1, "xy", loom.Reset)
	vt := loomtest.NewVT(6, 8)
	if _, err := vt.Write([]byte("\x1b[4;1Habove\x1b[5;1Hstale\x1b[6;1Hstale\x1b[7;1Hbelow")); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	c.Flush(&b, 5)
	if _, err := vt.Write([]byte(b.String())); err != nil {
		t.Fatal(err)
	}
	want := []string{"", "", "", "above", "ab", "xy", "below", ""}
	if got := vt.Screen(); !slices.Equal(got, want) {
		t.Fatalf("Flush at row 5: screen = %q, want %q", got, want)
	}
}

func TestCanvasFlushCursorMove(t *testing.T) {
	c := loom.NewCanvas(4, 2)
	c.CursorX, c.CursorY = 1, 0
	var b strings.Builder
	c.Flush(&b, 5)
	vt := loomtest.NewVT(8, 8)
	if _, err := vt.Write([]byte("\x1b[?25l")); err != nil {
		t.Fatal(err)
	}
	if _, err := vt.Write([]byte(b.String())); err != nil {
		t.Fatal(err)
	}
	if x, y := vt.Cursor(); x != 1 || y != 4 || !vt.CursorVisible {
		t.Fatalf("cursor = (%d,%d), visible=%v; want (1,4), visible", x, y, vt.CursorVisible)
	}
	if len(vt.Frames) != 1 {
		t.Fatalf("completed synchronized frames = %d, want 1", len(vt.Frames))
	}
}

func TestCanvasFlushNoCursorWhenHidden(t *testing.T) {
	c := loom.NewCanvas(4, 1)
	var b strings.Builder
	c.Flush(&b, 3)
	vt := loomtest.NewVT(8, 6)
	if _, err := vt.Write([]byte(b.String())); err != nil {
		t.Fatal(err)
	}
	if vt.CursorVisible {
		t.Fatal("Flush with no canvas cursor left the terminal cursor visible")
	}
}

type countingWriter struct {
	writes int
	buf    strings.Builder
}

func (w *countingWriter) WriteString(s string) (int, error) {
	w.writes++
	return w.buf.WriteString(s)
}

func TestCanvasFlushWithConfig(t *testing.T) {
	c := loom.NewCanvas(4, 2)
	c.Write(0, 0, "test", loom.Reset)

	// Default config
	cfg := loom.DefaultResizeConfig()
	var w countingWriter
	c.FlushWithConfig(&w, 1, 1, cfg)
	out := w.buf.String()

	if w.writes != 1 {
		t.Errorf("atomic flush writes = %d, want 1", w.writes)
	}
	if !strings.HasPrefix(out, "\x1b[?2026h") || !strings.HasSuffix(out, "\x1b[?2026l") {
		t.Errorf("expected synchronized output wrapping in default mode: %q", out)
	}
	if !strings.Contains(out, "\x1b[K") {
		t.Errorf("expected per-row clear in default mode: %q", out)
	}
	if !strings.Contains(out, "\x1b[3;1H\x1b[2K") {
		t.Errorf("expected clearRows output: %q", out)
	}

	// Disable synchronized output
	c.InvalidateFlush()
	cfg.SynchronizedOutput = false
	var w2 countingWriter
	c.FlushWithConfig(&w2, 1, 0, cfg)
	out2 := w2.buf.String()
	if strings.Contains(out2, "\x1b[?2026h") || strings.Contains(out2, "\x1b[?2026l") {
		t.Errorf("did not expect synchronized output when disabled: %q", out2)
	}

	// Disable per-row clear
	c.InvalidateFlush()
	cfg.RowClear = false
	var w3 countingWriter
	c.FlushWithConfig(&w3, 1, 0, cfg)
	out3 := w3.buf.String()
	if strings.Contains(out3, "\x1b[K") {
		t.Errorf("did not expect per-row clear when disabled: %q", out3)
	}

	// Disable atomic flush
	c.InvalidateFlush()
	cfg.AtomicFlush = false
	var w4 countingWriter
	c.FlushWithConfig(&w4, 1, 0, cfg)
	if w4.writes <= 1 {
		t.Errorf("expected multiple piecewise writes when atomic flush is disabled, got %d", w4.writes)
	}
}

// ── A5: View scroll-indicator visual math ─────────────────────────────────────

// hasIndicator reports whether the rightmost column holds the specced thumb.
func hasIndicator(c *loom.Canvas) (row int, ok bool) {
	x := c.Cols() - 1
	for y := 0; y < c.Rows(); y++ {
		if c.Get(x, y).Text == loom.SpeccedDefaults.Scrollbar.ForegroundChar {
			return y, true
		}
	}
	return -1, false
}

func TestViewNoIndicatorWhenFits(t *testing.T) {
	v := loom.NewView([]string{"a", "b"})
	c := loom.NewCanvas(6, 3) // 3 rows ≥ 2 lines → not scrollable
	v.Draw(c, c.Bounds())
	if _, ok := hasIndicator(c); ok {
		t.Error("non-scrollable view should not draw a scroll indicator")
	}
}

func TestViewIndicatorAtTopAndBottom(t *testing.T) {
	lines := make([]string, 10)
	for i := range lines {
		lines[i] = "line"
	}
	v := loom.NewView(lines)
	c := loom.NewCanvas(6, 3) // scrollable: 10 lines, height 3, maxScroll = 7

	// Scroll=0 → indicator at the top row (0).
	v.Draw(c, c.Bounds())
	if row, ok := hasIndicator(c); !ok || row != 0 {
		t.Errorf("at top: indicator row = %d, ok=%v; want row 0", row, ok)
	}

	// Scroll to max → indicator at the bottom row (H-1 = 2).
	v.Scroll = 7
	c.Clear()
	v.Draw(c, c.Bounds())
	if row, ok := hasIndicator(c); !ok || row != c.Rows()-1 {
		t.Errorf("at bottom: indicator row = %d, ok=%v; want row %d", row, ok, c.Rows()-1)
	}
}

func TestViewContentTruncatedToReserveIndicatorColumn(t *testing.T) {
	lines := make([]string, 5)
	for i := range lines {
		lines[i] = strings.Repeat("X", 10) // wider than the canvas
	}
	v := loom.NewView(lines)
	c := loom.NewCanvas(6, 3) // scrollable → content width is 5 (W-1)
	v.Draw(c, c.Bounds())

	// Rightmost column on the indicator row holds the thumb, not content.
	if got := c.Get(5, 0).Text; got != loom.SpeccedDefaults.Scrollbar.ForegroundChar {
		t.Errorf("rightmost col on indicator row = %q, want %q", got, loom.SpeccedDefaults.Scrollbar.ForegroundChar)
	}
	// Column W-2 still holds content.
	if got := c.Get(4, 0).Text; got != "X" {
		t.Errorf("content column 4 = %q, want X", got)
	}
}
