// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"testing"
	"time"

	"ubunatic.com/loom/internal/ptytest"
)

func TestMonitorPTYLogsKeyAndQuitsOnSecondCtrlQ(t *testing.T) {
	if testing.Short() {
		t.Skip("PTY, media or subprocess integration test")
	}

	bin := buildLoomBinary(t)
	mon := ptytest.Start(t, 80, 24, bin, "monitor")
	mon.WaitFor("loom monitor", 3*time.Second)
	mon.Send("a")
	mon.WaitFor(`"a"`, 3*time.Second)

	// The first Ctrl+Q only arms the quit and logs the notice; the second,
	// within the quit window, exits.
	mon.Send("\x11")
	mon.WaitFor("again to quit", 3*time.Second)
	mon.Send("\x11")
	if err := mon.Wait(3 * time.Second); err != nil {
		t.Fatalf("monitor did not quit on the second Ctrl+Q: %v", err)
	}
}
