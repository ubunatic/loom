// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package monitor

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"ubunatic.com/loom"
)

// fakeClock is an injected clock; tests advance it instead of sleeping.
type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newTestModel(t *testing.T) (*Model, *fakeClock) {
	t.Helper()
	clock := &fakeClock{t: time.Unix(1000, 0)}
	m := NewModel(Options{
		Now:        clock.now,
		QuitKeys:   []string{"ctrl-q", "f10"},
		QuitWindow: time.Second,
		MaxEvents:  1000,
	})
	return m, clock
}

func lastEntry(t *testing.T, m *Model) Entry {
	t.Helper()
	if len(m.log) == 0 {
		t.Fatal("log is empty")
	}
	return m.log[len(m.log)-1]
}

func TestQuitNeedsSecondPressWithinWindow(t *testing.T) {
	m, clock := newTestModel(t)
	ctrlQ := loom.KeyEvent{Key: "ctrl-q"}

	if m.Key(ctrlQ) {
		t.Fatal("first Ctrl+Q quit; want a notice only")
	}
	if got := lastEntry(t, m); got.Kind != "notice" || got.Text != "press Ctrl+Q again to quit" {
		t.Fatalf("notice = %+v", got)
	}
	clock.advance(999 * time.Millisecond)
	if !m.Key(ctrlQ) {
		t.Fatal("second Ctrl+Q at 999ms did not quit")
	}
}

func TestQuitWindowExpiresAndRearms(t *testing.T) {
	m, clock := newTestModel(t)
	ctrlQ := loom.KeyEvent{Key: "ctrl-q"}

	m.Key(ctrlQ)
	clock.advance(time.Second) // the window is exclusive: exactly 1 s is too late
	if m.Key(ctrlQ) {
		t.Fatal("Ctrl+Q at 1000ms quit; the window is under 1 s")
	}
	clock.advance(500 * time.Millisecond)
	if !m.Key(ctrlQ) {
		t.Fatal("Ctrl+Q 500ms after the re-armed press did not quit")
	}
}

func TestF10QuitsTheSameWay(t *testing.T) {
	m, clock := newTestModel(t)
	f10 := loom.KeyEvent{Key: "f10"}

	if m.Key(f10) {
		t.Fatal("first F10 quit")
	}
	if got := lastEntry(t, m); got.Text != "press F10 again to quit" {
		t.Fatalf("notice = %q", got.Text)
	}
	clock.advance(100 * time.Millisecond)
	if !m.Key(f10) {
		t.Fatal("second F10 did not quit")
	}
}

func TestAnyQuitKeyConfirmsTheFirst(t *testing.T) {
	m, clock := newTestModel(t)
	m.Key(loom.KeyEvent{Key: "ctrl-q"})
	clock.advance(200 * time.Millisecond)
	if !m.Key(loom.KeyEvent{Key: "f10"}) {
		t.Fatal("F10 within the window of Ctrl+Q did not quit")
	}
}

func TestNonQuitKeysNeverQuit(t *testing.T) {
	m, _ := newTestModel(t)
	for _, ke := range []loom.KeyEvent{
		{Key: "ctrl-c"}, {Key: "esc"}, {Key: "ctrl-c"}, {Text: "q"}, {Key: "tab"}, {Key: "f9"},
	} {
		if m.Key(ke) {
			t.Fatalf("key %+v quit", ke)
		}
	}
	if m.counts.Keys != 6 {
		t.Fatalf("keys counted = %d, want 6 (Ctrl+C included)", m.counts.Keys)
	}
}

func TestKeyEntryNamesAndTextQuoting(t *testing.T) {
	m, _ := newTestModel(t)
	m.Key(loom.KeyEvent{Key: "ctrl-c"})
	m.Key(loom.KeyEvent{Text: "é"})
	m.Key(loom.KeyEvent{Text: "\x1b"})
	want := []string{"ctrl-c", `"é"`, `"\x1b"`}
	for i, text := range want {
		entry := m.log[i]
		if entry.Kind != "key" || entry.Text != text {
			t.Errorf("entry %d = %+v, want key %q", i, entry, text)
		}
	}
}

func TestTerminalReportIsNotAKey(t *testing.T) {
	m, _ := newTestModel(t)
	m.Key(loom.KeyEvent{Key: "a"})
	before := m.keys
	m.Key(loom.KeyEvent{Report: true})
	if m.keys != before {
		t.Fatalf("report changed the keyboard state: %+v -> %+v", before, m.keys)
	}
	if got := lastEntry(t, m); got.Kind != "report" {
		t.Fatalf("report logged as %+v", got)
	}
	if m.counts.Reports != 1 || m.counts.Keys != 1 {
		t.Fatalf("counts = %+v, want one report and one key", m.counts)
	}
}

func TestKeyStateDecodesCapAndModifiers(t *testing.T) {
	tests := []struct {
		name string
		ke   loom.KeyEvent
		want KeyState
	}{
		{"letter text", loom.KeyEvent{Text: "a"}, KeyState{Cap: "a"}},
		{"uppercase text is shift", loom.KeyEvent{Text: "A"}, KeyState{Cap: "a", Mods: Mods{Shift: true}}},
		{"shifted symbol", loom.KeyEvent{Text: "!"}, KeyState{Cap: "1", Mods: Mods{Shift: true}}},
		{"space text", loom.KeyEvent{Text: " "}, KeyState{Cap: "space"}},
		{"ctrl letter", loom.KeyEvent{Key: "ctrl-q"}, KeyState{Cap: "q", Mods: Mods{Ctrl: true}}},
		{"ctrl alt letter", loom.KeyEvent{Key: "ctrl-alt-a"}, KeyState{Cap: "a", Mods: Mods{Ctrl: true, Alt: true}}},
		{"alt enter", loom.KeyEvent{Key: "alt-enter"}, KeyState{Cap: "enter", Mods: Mods{Alt: true}}},
		{"shift tab", loom.KeyEvent{Key: "shift-tab"}, KeyState{Cap: "tab", Mods: Mods{Shift: true}}},
		{"ctrl shift up", loom.KeyEvent{Key: "ctrl-shift-up"}, KeyState{Cap: "up", Mods: Mods{Shift: true, Ctrl: true}}},
		{"insert", loom.KeyEvent{Key: "insert"}, KeyState{Cap: "insert"}},
		{"pgdown", loom.KeyEvent{Key: "pgdown"}, KeyState{Cap: "pgdown"}},
		{"f10", loom.KeyEvent{Key: "f10"}, KeyState{Cap: "f10"}},
		{"super is not lit", loom.KeyEvent{Key: "super-a"}, KeyState{Cap: "a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := keyStateOf(tt.ke); got != tt.want {
				t.Fatalf("keyStateOf(%+v) = %+v, want %+v", tt.ke, got, tt.want)
			}
		})
	}
}

func TestLastKeyReplacesKeyboardState(t *testing.T) {
	m, _ := newTestModel(t)
	m.Key(loom.KeyEvent{Key: "ctrl-q"})
	m.Key(loom.KeyEvent{Text: "x"})
	if m.keys != (KeyState{Cap: "x"}) {
		t.Fatalf("keys = %+v, want only x lit", m.keys)
	}
	if m.counts.Keys != 2 {
		t.Fatalf("keys counted = %d", m.counts.Keys)
	}
}

func TestMouseButtonsHeldFromPressToRelease(t *testing.T) {
	m, _ := newTestModel(t)
	m.Mouse(loom.MouseEvent{Action: loom.MousePress, Button: loom.MouseLeft, X: 3, Y: 4})
	m.Mouse(loom.MouseEvent{Action: loom.MousePress, Button: loom.MouseRight, X: 3, Y: 4})
	if m.mouse.Held != [3]bool{true, false, true} {
		t.Fatalf("held after left+right press = %v", m.mouse.Held)
	}
	m.Mouse(loom.MouseEvent{Action: loom.MouseRelease, Button: loom.MouseLeft, X: 3, Y: 4})
	if m.mouse.Held != [3]bool{false, false, true} {
		t.Fatalf("held after left release = %v", m.mouse.Held)
	}
	m.Mouse(loom.MouseEvent{Action: loom.MouseDrag, Button: loom.MouseMiddle, X: 5, Y: 4})
	if m.mouse.Held != [3]bool{false, true, true} {
		t.Fatalf("held after middle drag = %v", m.mouse.Held)
	}
	m.Mouse(loom.MouseEvent{Action: loom.MouseRelease, Button: loom.MouseNone})
	if m.mouse.Held != [3]bool{} {
		t.Fatalf("release without a button left %v held", m.mouse.Held)
	}
}

func TestMouseReportsLogActionButtonPositionAndMods(t *testing.T) {
	tests := []struct {
		name string
		me   loom.MouseEvent
		want string
	}{
		{"press left", loom.MouseEvent{Action: loom.MousePress, Button: loom.MouseLeft, X: 3, Y: 4}, "press left 3,4"},
		{"release middle shift", loom.MouseEvent{Action: loom.MouseRelease, Button: loom.MouseMiddle, X: 0, Y: 0, Shift: true}, "release middle 0,0 shift"},
		{"drag right ctrl alt", loom.MouseEvent{Action: loom.MouseDrag, Button: loom.MouseRight, X: 9, Y: 2, Ctrl: true, Alt: true}, "drag right 9,2 ctrl alt"},
		{"hover", loom.MouseEvent{Action: loom.MouseHover, Button: loom.MouseNone, X: 7, Y: 1}, "hover 7,1"},
		{"scroll up", loom.MouseEvent{Action: loom.MouseScrollUp, Button: loom.MouseNone, X: 1, Y: 1}, "scroll-up 1,1"},
		{"scroll down", loom.MouseEvent{Action: loom.MouseScrollDown, Button: loom.MouseNone, X: 1, Y: 1}, "scroll-down 1,1"},
		{"scroll left", loom.MouseEvent{Action: loom.MouseScrollLeft, Button: loom.MouseNone, X: 2, Y: 3}, "scroll-left 2,3"},
		{"scroll right", loom.MouseEvent{Action: loom.MouseScrollRight, Button: loom.MouseNone, X: 2, Y: 3}, "scroll-right 2,3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := newTestModel(t)
			m.Mouse(tt.me)
			got := lastEntry(t, m)
			if got.Kind != "mouse" || got.Text != tt.want {
				t.Fatalf("log = %+v, want mouse %q", got, tt.want)
			}
			if !m.mouse.Known || m.mouse.X != tt.me.X || m.mouse.Y != tt.me.Y {
				t.Fatalf("pointer = %+v, want %d,%d", m.mouse, tt.me.X, tt.me.Y)
			}
		})
	}
}

func TestWheelBurstFoldsIdenticalReports(t *testing.T) {
	m, _ := newTestModel(t)
	up := loom.MouseEvent{Action: loom.MouseScrollUp, Button: loom.MouseNone, X: 5, Y: 5}
	for range 4 {
		m.Mouse(up)
	}
	if len(m.log) != 1 || m.log[0].Count != 4 {
		t.Fatalf("log = %+v, want one line folded 4 times", m.log)
	}
	if m.counts.Wheel != 4 {
		t.Fatalf("wheel count = %d, want 4 (every delivered report)", m.counts.Wheel)
	}
	m.Mouse(loom.MouseEvent{Action: loom.MouseScrollUp, Button: loom.MouseNone, X: 6, Y: 5})
	if len(m.log) != 2 {
		t.Fatalf("report at another cell folded: %+v", m.log)
	}
}

func TestHoverAndDragFoldPressDoesNot(t *testing.T) {
	m, _ := newTestModel(t)
	hover := loom.MouseEvent{Action: loom.MouseHover, Button: loom.MouseNone, X: 1, Y: 1}
	m.Mouse(hover)
	m.Mouse(hover)
	if len(m.log) != 1 || m.log[0].Count != 2 {
		t.Fatalf("hover log = %+v, want folded", m.log)
	}
	press := loom.MouseEvent{Action: loom.MousePress, Button: loom.MouseLeft, X: 1, Y: 1}
	m.Mouse(press)
	m.Mouse(press)
	if len(m.log) != 3 {
		t.Fatalf("presses folded: %+v", m.log)
	}
}

func TestTouchpadTracksDirectionAndBurst(t *testing.T) {
	m, _ := newTestModel(t)
	down := loom.MouseEvent{Action: loom.MouseScrollDown, Button: loom.MouseNone}
	m.Mouse(down)
	m.Mouse(down)
	m.Mouse(down)
	if m.pad != (Touchpad{Dir: "down", Count: 3}) {
		t.Fatalf("touchpad = %+v, want down x3", m.pad)
	}
	m.Mouse(loom.MouseEvent{Action: loom.MouseScrollLeft, Button: loom.MouseNone})
	if m.pad != (Touchpad{Dir: "left", Count: 1}) {
		t.Fatalf("touchpad after a sideways report = %+v", m.pad)
	}
	m.Mouse(loom.MouseEvent{Action: loom.MousePress, Button: loom.MouseLeft})
	if m.pad.Count != 0 || m.pad.Dir != "left" {
		t.Fatalf("a press must end the burst and keep the direction: %+v", m.pad)
	}
}

func TestPasteEscapesControlsAndCounts(t *testing.T) {
	m, _ := newTestModel(t)
	text := "a\x1b[31m\nb\tc"
	m.Paste(text)
	got := lastEntry(t, m)
	if got.Kind != "paste" {
		t.Fatalf("kind = %q", got.Kind)
	}
	want := fmt.Sprintf(`%d bytes "a\x1b[31m\nb\tc"`, len(text))
	if got.Text != want {
		t.Fatalf("paste text = %q, want %q", got.Text, want)
	}
	if m.counts.Paste != 1 {
		t.Fatalf("paste count = %d", m.counts.Paste)
	}
}

func TestPasteLongPreviewIsTruncated(t *testing.T) {
	m, _ := newTestModel(t)
	m.Paste(strings.Repeat("x", 200))
	got := lastEntry(t, m)
	if !strings.HasPrefix(got.Text, "200 bytes ") || !strings.HasSuffix(got.Text, "…\"") {
		t.Fatalf("paste text = %q, want a truncated preview", got.Text)
	}
	if n := len([]rune(got.Text)); n > 70 {
		t.Fatalf("preview has %d runes; too long for the log", n)
	}
}

func TestResizeLogsChangesOnly(t *testing.T) {
	m, _ := newTestModel(t)
	m.Resize(80, 24)
	if len(m.log) != 0 {
		t.Fatalf("first size logged: %+v", m.log)
	}
	m.Resize(80, 24)
	if len(m.log) != 0 {
		t.Fatalf("unchanged size logged: %+v", m.log)
	}
	m.Resize(100, 30)
	if got := lastEntry(t, m); got.Kind != "resize" || got.Text != "100x30 area" {
		t.Fatalf("resize entry = %+v", got)
	}
	if m.counts.Resize != 1 {
		t.Fatalf("resize count = %d", m.counts.Resize)
	}
}

func TestEntriesCarryTimeSinceStart(t *testing.T) {
	m, clock := newTestModel(t)
	clock.advance(250 * time.Millisecond)
	m.Key(loom.KeyEvent{Key: "tab"})
	if got := lastEntry(t, m); got.At != 250*time.Millisecond {
		t.Fatalf("At = %v, want 250ms", got.At)
	}
}

func TestLogKeepsNewestMaxEvents(t *testing.T) {
	clock := &fakeClock{t: time.Unix(0, 0)}
	m := NewModel(Options{Now: clock.now, MaxEvents: 3})
	for _, key := range []string{"a", "b", "c", "d", "e"} {
		m.Key(loom.KeyEvent{Text: key})
	}
	if len(m.log) != 3 {
		t.Fatalf("log length = %d, want 3", len(m.log))
	}
	if m.log[0].Text != `"c"` || m.log[2].Text != `"e"` {
		t.Fatalf("log = %+v, want c..e", m.log)
	}
}

func TestLogWindowFollowsNewestUntilScrolled(t *testing.T) {
	clock := &fakeClock{t: time.Unix(0, 0)}
	m := NewModel(Options{Now: clock.now, MaxEvents: 100})
	for range 10 {
		m.Key(loom.KeyEvent{Text: "k"})
	}
	if top := m.LogWindow(3); top != 7 {
		t.Fatalf("following window top = %d, want 7", top)
	}
	m.ScrollLog(-2)
	if top := m.LogWindow(3); top != 5 || m.follow {
		t.Fatalf("scrolled top = %d follow=%v, want 5 and not following", top, m.follow)
	}
	m.Key(loom.KeyEvent{Text: "new"})
	if top := m.LogWindow(3); top != 5 {
		t.Fatalf("a new line moved the scrolled window to %d, want it anchored at 5", top)
	}
	m.ScrollLog(100)
	if top := m.LogWindow(3); top != 8 || !m.follow {
		t.Fatalf("scrolled to the bottom: top = %d follow=%v, want 8 and following", top, m.follow)
	}
}

func TestLogTrimKeepsScrolledWindowOnSameLines(t *testing.T) {
	clock := &fakeClock{t: time.Unix(0, 0)}
	m := NewModel(Options{Now: clock.now, MaxEvents: 5})
	for _, text := range []string{"1", "2", "3", "4", "5"} {
		m.Key(loom.KeyEvent{Text: text})
	}
	m.LogWindow(2) // following: top = 3
	m.ScrollLog(-1)
	before := m.log[m.top].Text     // the line "3" is the first one shown
	m.Key(loom.KeyEvent{Text: "z"}) // trims line "1"
	top := m.LogWindow(2)
	if got := m.log[top].Text; got != before {
		t.Fatalf("trim moved the window off its line: top line %q, want %q", got, before)
	}
}
