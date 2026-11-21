// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"fmt"
	"testing"
	"time"
)

const (
	hwheelLeftReport  = "\x1b[<66;10;5M"
	hwheelRightReport = "\x1b[<67;10;5M"
)

// hwheelRecorder records the action of every mouse event delivered to it.
type hwheelRecorder struct {
	actions []MouseAction
}

func (*hwheelRecorder) Draw(*Canvas, Rect) {}

func (*hwheelRecorder) ConsumeKey(KeyEvent) EventResult { return Ignored() }

func (r *hwheelRecorder) ConsumeMouse(e MouseEvent) EventResult {
	r.actions = append(r.actions, e.Action)
	return Ignored()
}

// TestDecodeMouse_SGRHorizontalWheel checks that SGR buttons 66 and 67 decode
// as sideways wheel actions, keep their modifiers, and never as presses (issue
// 468).
func TestDecodeMouse_SGRHorizontalWheel(t *testing.T) {
	modifiers := []struct {
		name             string
		bits             int
		shift, alt, ctrl bool
	}{
		{"none", 0, false, false, false},
		{"shift", 4, true, false, false},
		{"alt", 8, false, true, false},
		{"ctrl", 16, false, false, true},
	}
	axes := []struct {
		cb     int
		action MouseAction
	}{
		{66, MouseScrollLeft},
		{67, MouseScrollRight},
	}
	for _, axis := range axes {
		for _, mod := range modifiers {
			for _, term := range []string{"M", "m"} {
				t.Run(fmt.Sprintf("%d-%s-%s", axis.cb, mod.name, term), func(t *testing.T) {
					report := fmt.Sprintf("\x1b[<%d;7;9%s", axis.cb+mod.bits, term)
					got, ok := DecodeMouse([]byte(report))
					want := MouseEvent{
						Action: axis.action, Button: MouseNone,
						Shift: mod.shift, Alt: mod.alt, Ctrl: mod.ctrl,
						X: 7, Y: 9, RawX: 7, RawY: 9,
					}
					if !ok || got != want {
						t.Fatalf("DecodeMouse(%q) = %+v, %v; want %+v", report, got, ok, want)
					}
				})
			}
		}
	}
}

// TestPaneHorizontalWheelRoute checks that a sideways wheel report reaches the
// widget as a wheel action and never as a MousePress (issue 468).
func TestPaneHorizontalWheelRoute(t *testing.T) {
	clock := time.Unix(1_000_000, 0)
	for _, tc := range []struct {
		report string
		want   MouseAction
	}{
		{"\x1b[<66;45;15M", MouseScrollLeft},
		{"\x1b[<67;45;15M", MouseScrollRight},
		{"\x1b[<66;45;15m", MouseScrollLeft},
		{"\x1b[<67;45;15m", MouseScrollRight},
	} {
		pane := &Pane{now: func() time.Time { return clock }}
		root := &hwheelRecorder{}
		pane.dispatchMouseRead(root, nil, []byte(tc.report), func(bool) {})
		if len(root.actions) != 1 || root.actions[0] != tc.want {
			t.Fatalf("%q delivered %v, want one %v", tc.report, root.actions, tc.want)
		}
	}
}

// TestHorizontalWheelBurstRampsLikeVertical checks that a fast sideways burst
// ramps the same way a vertical one does, and that a change of axis starts a
// new burst (issue 468).
func TestHorizontalWheelBurstRampsLikeVertical(t *testing.T) {
	const reports = 30
	vertical := newWheelHarness(t).sendScroll(wheelDownReport, reports, fastWheelGap())
	horizontal := newWheelHarness(t).sendScroll(hwheelRightReport, reports, fastWheelGap())
	if horizontal != vertical || horizontal <= reports {
		t.Fatalf("fast sideways burst delivered %d, vertical %d: want equal and more than %d reports", horizontal, vertical, reports)
	}

	h := newWheelHarness(t)
	h.sendScroll(hwheelRightReport, 10, fastWheelGap())
	if got := h.send(wheelDownReport, fastWheelGap()); got != 1 {
		t.Fatalf("first vertical report after a sideways burst delivered %d, want 1", got)
	}
}
