// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package monitor

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"ubunatic.com/loom"
)

// newTestRoot returns a root widget over a model with a fake clock.
func newTestRoot(t *testing.T) (*Root, *fakeClock) {
	t.Helper()
	m, clock := newTestModel(t)
	root := NewRoot(m)
	root.ApplyTheme(loom.DefaultTheme())
	return root, clock
}

// render draws root into a fresh canvas of the given size.
func render(root *Root, cols, rows int) *loom.Canvas {
	c := loom.NewCanvas(cols, rows)
	root.Draw(c, c.Bounds())
	return c
}

// rowText returns the plain text of canvas row y, one rune per cell.
func rowText(c *loom.Canvas, y int) string {
	var b strings.Builder
	for x := range c.Cols() {
		cell := c.Get(x, y)
		if cell.Continuation {
			continue
		}
		if cell.Text == "" {
			b.WriteByte(' ')
			continue
		}
		b.WriteString(cell.Text)
	}
	return b.String()
}

// locate finds the first cell where text starts and returns its position.
func locate(c *loom.Canvas, text string) (x, y int, ok bool) {
	for y := range c.Rows() {
		line := rowText(c, y)
		if i := strings.Index(line, text); i >= 0 {
			return utf8.RuneCountInString(line[:i]), y, true
		}
	}
	return 0, 0, false
}

// rowsContaining returns the rows whose text contains s.
func rowsContaining(c *loom.Canvas, s string) []string {
	var rows []string
	for y := range c.Rows() {
		if line := rowText(c, y); strings.Contains(line, s) {
			rows = append(rows, line)
		}
	}
	return rows
}

func TestRootFitsEightyByTwentyFour(t *testing.T) {
	root, _ := newTestRoot(t)
	c := render(root, 80, 24)

	for _, tc := range []struct {
		name string
		x, y int
		want string
	}{
		{"keyboard top left", 0, 1, "╭"},
		{"keyboard top right", 79, 1, "╮"},
		{"keyboard bottom right", 79, 8, "╯"},
		{"log bottom left", 0, 22, "╰"},
		{"log bottom right", 79, 22, "╯"},
	} {
		if got := c.Get(tc.x, tc.y).Text; got != tc.want {
			t.Errorf("%s at (%d,%d) = %q, want %q", tc.name, tc.x, tc.y, got, tc.want)
		}
	}
	if line := rowText(c, 0); !strings.Contains(line, "loom monitor") {
		t.Errorf("header row = %q, want the title", line)
	}
	if line := rowText(c, 23); !strings.Contains(line, "Ctrl+Q") || !strings.Contains(line, "F10") {
		t.Errorf("footer row = %q, want the quit keys", line)
	}
	if got := root.model.logHeight; got < 5 {
		t.Errorf("log window height at 80x24 = %d, want at least 5 lines", got)
	}
}

func TestDrawTinyAreasDoNotPanic(t *testing.T) {
	root, _ := newTestRoot(t)
	for _, size := range [][2]int{{1, 1}, {4, 2}, {10, 3}, {20, 8}, {40, 12}} {
		render(root, size[0], size[1])
	}
}

func TestResizeIsLoggedOnceAfterBaseline(t *testing.T) {
	root, _ := newTestRoot(t)
	render(root, 80, 24)
	render(root, 80, 24)
	render(root, 100, 30)
	render(root, 100, 30)
	if got := root.model.counts.Resize; got != 1 {
		t.Errorf("resize count = %d, want 1 (baseline is not logged)", got)
	}
	if got := lastEntry(t, root.model); got.Kind != "resize" || got.Text != "100x30 area" {
		t.Errorf("resize entry = %+v, want the drawing area size", got)
	}
}

func TestCapsLockAndBareModifiersDimWhenUnlit(t *testing.T) {
	root, _ := newTestRoot(t)
	c := render(root, 80, 24)
	for _, label := range []string{"cap", "sft", "ctl", "alt"} {
		x, y, ok := locate(c, label)
		if !ok {
			t.Fatalf("keycap %q not drawn", label)
		}
		if !c.Get(x, y).Style.Dim {
			t.Errorf("unlit keycap %q is not dim", label)
		}
	}
	x, y, ok := locate(c, "<")
	if !ok {
		t.Fatal("arrow keycap not drawn")
	}
	if c.Get(x, y).Style.Dim {
		t.Errorf("unlit arrow keycap is dim; only keys a terminal cannot report on their own should be")
	}

	root.ConsumeKey(loom.KeyEvent{Key: "ctrl-shift-up"})
	c = render(root, 80, 24)
	for _, label := range []string{"sft", "ctl"} {
		x, y, ok := locate(c, label)
		if !ok {
			t.Fatalf("keycap %q not drawn", label)
		}
		if c.Get(x, y).Style.Dim {
			t.Errorf("lit modifier keycap %q is dim", label)
		}
	}
	x, y, _ = locate(c, "cap")
	if !c.Get(x, y).Style.Dim {
		t.Errorf("Caps Lock keycap is not dim after a Ctrl+Shift press")
	}
}

func TestKeyboardLightsCapAndModifiers(t *testing.T) {
	root, _ := newTestRoot(t)
	root.ConsumeKey(loom.KeyEvent{Key: "ctrl-shift-up"})
	c := render(root, 80, 24)

	lit := loom.DefaultTheme().SelectedBG.Color()
	unlit := loom.DefaultTheme().KeyCapBG.Color()
	for _, tc := range []struct {
		label string
		want  loom.Color
	}{
		{"^", lit},   // the up arrow cap
		{"sft", lit}, // Shift modifier
		{"ctl", lit}, // Ctrl modifier, first of two caps
		{"alt", unlit},
		{"<", unlit}, // left arrow stays dark
	} {
		x, y, ok := locate(c, tc.label)
		if !ok {
			t.Errorf("keycap %q not drawn", tc.label)
			continue
		}
		if got := c.Get(x, y).Style.BG; got != tc.want {
			t.Errorf("keycap %q BG = %v, want %v", tc.label, got, tc.want)
		}
	}
}

func TestMouseShowsPointerButtonsAndHeld(t *testing.T) {
	root, _ := newTestRoot(t)
	root.ConsumeMouse(loom.MouseEvent{Action: loom.MousePress, Button: loom.MouseLeft, X: 3, Y: 2})
	c := render(root, 80, 24)

	if rows := rowsContaining(c, "press left"); len(rows) == 0 {
		t.Errorf("mouse box does not show the press action")
	}
	if rows := rowsContaining(c, "x=3 y=2"); len(rows) == 0 {
		t.Errorf("mouse box does not show the 0-based pointer position")
	}
	lit := loom.DefaultTheme().SelectedBG.Color()
	x, y, ok := locate(c, "left")
	if !ok {
		t.Fatal("held button label not drawn")
	}
	if got := c.Get(x, y).Style.BG; got != lit {
		t.Errorf("held left button BG = %v, want lit %v", got, lit)
	}

	root.ConsumeMouse(loom.MouseEvent{Action: loom.MouseRelease, Button: loom.MouseLeft, X: 3, Y: 2})
	c = render(root, 80, 24)
	x, y, _ = locate(c, "left")
	if got := c.Get(x, y).Style.BG; got == lit {
		t.Errorf("released left button still lit")
	}
}

func TestTouchpadShowsDirectionAndBurst(t *testing.T) {
	root, _ := newTestRoot(t)
	for range 3 {
		root.ConsumeMouse(loom.MouseEvent{Action: loom.MouseScrollDown, X: 1, Y: 1})
	}
	c := render(root, 80, 24)
	if line := touchpadRow(c, "direction"); !strings.Contains(line, "down") {
		t.Errorf("touchpad direction row = %q, want down", line)
	}
	if line := touchpadRow(c, "burst"); !strings.Contains(line, "x3") {
		t.Errorf("touchpad burst row = %q, want x3", line)
	}

	root.ConsumeMouse(loom.MouseEvent{Action: loom.MousePress, Button: loom.MouseLeft, X: 1, Y: 1})
	c = render(root, 80, 24)
	if line := touchpadRow(c, "burst"); strings.Contains(line, "x3") {
		t.Errorf("burst row = %q, want the burst cleared by a non-wheel report", line)
	}
}

// touchpadRow returns the first row that has label, cut to the touchpad box.
func touchpadRow(c *loom.Canvas, label string) string {
	for y := range c.Rows() {
		if line := rowText(c, y); strings.Contains(line, label) {
			return string([]rune(line)[:touchpadCols])
		}
	}
	return ""
}

func TestLogShowsKeysPastesAndNotices(t *testing.T) {
	root, _ := newTestRoot(t)
	root.ConsumeKey(loom.KeyEvent{Text: "a"})
	root.ConsumePaste(loom.PasteEvent{Text: "hi\n"})
	c := render(root, 80, 24)

	for _, want := range []string{`"a"`, `3 bytes "hi\n"`} {
		if rows := rowsContaining(c, want); len(rows) == 0 {
			t.Errorf("log does not show %s", want)
		}
	}
}

func TestQuitNoticeAndConfirmThroughRoot(t *testing.T) {
	root, clock := newTestRoot(t)
	if got := root.ConsumeKey(loom.KeyEvent{Key: "ctrl-q"}); got.Quit {
		t.Fatal("first Ctrl+Q quit; want a notice only")
	}
	c := render(root, 80, 24)
	if rows := rowsContaining(c, "again to quit"); len(rows) == 0 {
		t.Errorf("log does not show the quit notice")
	}
	clock.advance(500 * time.Millisecond)
	if got := root.ConsumeKey(loom.KeyEvent{Key: "ctrl-q"}); !got.Quit {
		t.Errorf("second Ctrl+Q within the window did not quit")
	}
}

func TestOrdinaryKeysAreConsumedAndNeverQuit(t *testing.T) {
	root, _ := newTestRoot(t)
	got := root.ConsumeKey(loom.KeyEvent{Key: "ctrl-c"})
	if got.Quit || !got.Consumed {
		t.Errorf("Ctrl+C result = %+v, want consumed without quit", got)
	}
}

func TestWheelOverLogScrollsIt(t *testing.T) {
	root, _ := newTestRoot(t)
	for i := range 26 {
		root.ConsumeKey(loom.KeyEvent{Text: string(rune('a' + i))})
	}
	c := render(root, 80, 24)
	if rows := rowsContaining(c, `"z"`); len(rows) == 0 {
		t.Fatal("newest log line not shown while following")
	}

	x, y := 10, 18 // inside the log box
	for range 5 {
		root.ConsumeMouse(loom.MouseEvent{Action: loom.MouseScrollUp, X: x, Y: y})
	}
	c = render(root, 80, 24)
	if rows := rowsContaining(c, `"z"`); len(rows) != 0 {
		t.Errorf("newest line still shown after scrolling the log up: %q", rows)
	}
}

func TestPaneRequestAsksForMouseAndOwnsQuit(t *testing.T) {
	root, _ := newTestRoot(t)
	want := loom.PaneRequest{Mouse: 1003, Resizeable: true, MaxCols: 0, OwnsQuit: true}
	if got := root.PaneRequest(); got != want {
		t.Errorf("PaneRequest() = %+v, want %+v", got, want)
	}
}

var (
	_ loom.Themeable     = (*Root)(nil)
	_ loom.PasteConsumer = (*Root)(nil)
	_ loom.PaneRequester = (*Root)(nil)
)
