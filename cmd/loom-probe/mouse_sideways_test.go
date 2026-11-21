// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"testing"
	"time"

	"ubunatic.com/loom"
)

// TestMouseStateCountsSidewaysWheel checks that sideways wheel reports are
// counted per direction and never as presses (issue 468).
func TestMouseStateCountsSidewaysWheel(t *testing.T) {
	s := newTestMouseState()
	t0 := time.Unix(1_000_000, 0)
	s.apply(mouseEvent(loom.MouseScrollLeft, loom.MouseNone, 3, 3), t0, 80, 24)
	s.apply(mouseEvent(loom.MouseScrollRight, loom.MouseNone, 3, 3), t0.Add(time.Millisecond), 80, 24)
	s.apply(mouseEvent(loom.MouseScrollRight, loom.MouseNone, 3, 3), t0.Add(2*time.Millisecond), 80, 24)
	if s.counts[loom.MouseScrollLeft] != 1 || s.counts[loom.MouseScrollRight] != 2 {
		t.Fatalf("left=%d right=%d, want 1 and 2", s.counts[loom.MouseScrollLeft], s.counts[loom.MouseScrollRight])
	}
	if s.counts[loom.MousePress] != 0 {
		t.Fatalf("sideways wheel counted %d presses", s.counts[loom.MousePress])
	}
}
