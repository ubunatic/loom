// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom_test

import (
	"testing"
	"time"

	"ubunatic.com/loom"
)

func newSelectionTestCanvas(lines ...string) *loom.Canvas {
	c := loom.NewCanvas(40, len(lines))
	for y, line := range lines {
		c.Write(0, y, line, loom.Style{})
	}
	return c
}

func TestScreenSelectionDragAndExtract(t *testing.T) {
	c := newSelectionTestCanvas(
		"hello world   ",
		"second line here",
	)
	var sel loom.ScreenSelection
	sel.HandlePress(loom.CellPos{X: 6, Y: 0}, c)
	sel.HandleDrag(loom.CellPos{X: 10, Y: 0})
	res := sel.HandleRelease(loom.CellPos{X: 10, Y: 0}, c)
	if res.WasSingleClick {
		t.Fatal("drag reported WasSingleClick=true")
	}
	if res.SelectedText != "world" {
		t.Fatalf("got %q, want %q", res.SelectedText, "world")
	}
	if !sel.Contains(6, 0) || !sel.Contains(10, 0) || sel.Contains(5, 0) || sel.Contains(11, 0) {
		t.Fatal("Contains bounds mismatch on single-line selection")
	}

	// Backward multi-line drag.
	sel.HandlePress(loom.CellPos{X: 5, Y: 1}, c)
	sel.HandleDrag(loom.CellPos{X: 6, Y: 0})
	res = sel.HandleRelease(loom.CellPos{X: 6, Y: 0}, c)
	if want := "world\nsecond"; res.SelectedText != want {
		t.Fatalf("backward multi-line got %q, want %q", res.SelectedText, want)
	}
	if !sel.Contains(39, 0) || !sel.Contains(0, 1) || sel.Contains(6, 1) {
		t.Fatal("Contains bounds mismatch on multi-line selection")
	}

	sel.Clear()
	if sel.Active || sel.Contains(6, 0) {
		t.Fatal("Clear did not reset selection")
	}

	// Pressing at the same anchor cell immediately after a drag must not chain
	// into a double-click.
	sel.HandlePress(loom.CellPos{X: 6, Y: 0}, c)
	sel.HandleDrag(loom.CellPos{X: 10, Y: 0})
	sel.HandleRelease(loom.CellPos{X: 10, Y: 0}, c)
	sel.HandlePress(loom.CellPos{X: 6, Y: 0}, c)
	res = sel.HandleRelease(loom.CellPos{X: 6, Y: 0}, c)
	if !res.WasSingleClick {
		t.Fatal("press immediately after drag chained into multi-click")
	}
}

func TestScreenSelectionWideCharExtractAndHighlight(t *testing.T) {
	c := newSelectionTestCanvas("ab 日本語 cd")
	var sel loom.ScreenSelection
	// Start inside the continuation cell of '日' (x=4) and end on lead of '本' (x=5).
	sel.HandlePress(loom.CellPos{X: 4, Y: 0}, c)
	sel.HandleDrag(loom.CellPos{X: 5, Y: 0})
	res := sel.HandleRelease(loom.CellPos{X: 5, Y: 0}, c)
	if want := "日本"; res.SelectedText != want {
		t.Fatalf("wide char got %q, want %q", res.SelectedText, want)
	}

	sel.ApplyHighlight(c)
	for x := 3; x <= 6; x++ {
		if !c.Get(x, 0).Style.Invert {
			t.Fatalf("expected wide char cell x=%d to be inverted", x)
		}
	}
	if c.Get(2, 0).Style.Invert || c.Get(7, 0).Style.Invert {
		t.Fatal("unexpected highlight outside wide char bounds")
	}
}

func TestScreenSelectionDoubleAndTripleClick(t *testing.T) {
	c := newSelectionTestCanvas("  foo_bar_123 + baz   ")
	now := time.Unix(1000, 0)
	sel := loom.ScreenSelection{Now: func() time.Time { return now }}

	// 1st click: single click clears selection and flags WasSingleClick.
	sel.HandlePress(loom.CellPos{X: 5, Y: 0}, c)
	res := sel.HandleRelease(loom.CellPos{X: 5, Y: 0}, c)
	if !res.WasSingleClick {
		t.Fatal("expected 1st click to be WasSingleClick=true")
	}

	// 2nd click within interval: selects word "foo_bar_123".
	now = now.Add(150 * time.Millisecond)
	sel.HandlePress(loom.CellPos{X: 5, Y: 0}, c)
	res = sel.HandleRelease(loom.CellPos{X: 5, Y: 0}, c)
	if res.WasSingleClick || res.SelectedText != "foo_bar_123" {
		t.Fatalf("double-click got (%v, %q), want (false, %q)", res.WasSingleClick, res.SelectedText, "foo_bar_123")
	}

	// 3rd click within interval: selects entire line up to last non-space.
	now = now.Add(150 * time.Millisecond)
	sel.HandlePress(loom.CellPos{X: 5, Y: 0}, c)
	res = sel.HandleRelease(loom.CellPos{X: 5, Y: 0}, c)
	if res.WasSingleClick || res.SelectedText != "  foo_bar_123 + baz" {
		t.Fatalf("triple-click got (%v, %q), want (false, %q)", res.WasSingleClick, res.SelectedText, "  foo_bar_123 + baz")
	}

	// Click after DoubleClickInterval resets to single click.
	now = now.Add(loom.SpeccedDefaults.Mouse.DoubleClickInterval + time.Millisecond)
	sel.HandlePress(loom.CellPos{X: 5, Y: 0}, c)
	res = sel.HandleRelease(loom.CellPos{X: 5, Y: 0}, c)
	if !res.WasSingleClick {
		t.Fatal("expected click after threshold to reset to single click")
	}
}

func TestScreenSelectionOffScreenGuards(t *testing.T) {
	c := newSelectionTestCanvas("row zero")
	sel := loom.ScreenSelection{
		Active: true,
		Anchor: loom.CellPos{X: 0, Y: -5},
		End:    loom.CellPos{X: 5, Y: -2},
	}
	if got := sel.ExtractText(c); got != "" {
		t.Fatalf("off-screen above got %q, want empty", got)
	}
	sel.ApplyHighlight(c)
	if c.Get(0, 0).Style.Invert {
		t.Fatal("off-screen selection highlighted row 0")
	}

	sel.Anchor = loom.CellPos{X: 0, Y: 10}
	sel.End = loom.CellPos{X: 5, Y: 12}
	if got := sel.ExtractText(c); got != "" {
		t.Fatalf("off-screen below got %q, want empty", got)
	}
	sel.ApplyHighlight(c)
	if c.Get(0, 0).Style.Invert {
		t.Fatal("off-screen selection below highlighted row 0")
	}
}
