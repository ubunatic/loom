// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !windows

package loom

import (
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"ubunatic.com/loom/measure"
)

// TestPaneProbesVS16WidthAtStartup covers issue 494: the pane measures how
// wide the terminal draws a VS16 cluster and takes the padding path when the
// answer is 1 cell, even where TERM alone would pick the standard path.
func TestPaneProbesVS16WidthAtStartup(t *testing.T) {
	master, slave := openPTYForProbe(t)
	t.Cleanup(measure.ReloadEnvSwitches)
	t.Cleanup(measure.ResetProbedRenderPath)
	t.Setenv("LOOM_ZWJ", "join")
	t.Setenv("LOOM_RENDER_PATH", "")
	t.Setenv("FOOT_TERMINAL_PID", "")
	t.Setenv("FOOT_APP_ID", "")
	t.Setenv("TERM", "foot")
	measure.ReloadEnvSwitches()
	if got := measure.ActiveRenderPath(); got != measure.RenderPathStandard {
		t.Fatalf("before the probe ActiveRenderPath() = %q, want %q from TERM=foot", got, measure.RenderPathStandard)
	}
	p := &Pane{tty: slave, fd: int(slave.Fd()), rows: 4, cols: 20, startRow: 1, ResizeConfig: DefaultResizeConfig()}
	rec := newKeyRecorder(1)
	output := make(chan string, 1)
	probed := make(chan struct{})
	stop := make(chan struct{})
	go func() {
		var captured strings.Builder
		buf := make([]byte, 256)
		for {
			select {
			case <-stop:
				output <- captured.String()
				return
			default:
			}
			fds := []unix.PollFd{{Fd: int32(master.Fd()), Events: unix.POLLIN}}
			if n, err := unix.Poll(fds, 20); err != nil || n == 0 {
				continue
			}
			n, err := master.Read(buf)
			if err != nil {
				continue
			}
			before := strings.Contains(captured.String(), "\x1b[6n")
			captured.Write(buf[:n])
			if !before && strings.Contains(captured.String(), "\x1b[6n") {
				_, _ = master.Write([]byte("\x1b[1;2R")) // the gear advanced 1 cell
				close(probed)
			}
		}
	}()
	errC := make(chan error, 1)
	go func() { errC <- p.Run(rec) }()
	select {
	case <-probed:
	case <-time.After(time.Second):
		t.Fatal("pane did not issue the VS16 width probe")
	}
	if _, err := master.Write([]byte("q")); err != nil {
		t.Fatal(err)
	}
	if err := <-errC; err != nil {
		t.Fatalf("Pane.Run: %v", err)
	}
	close(stop)
	raw := <-output
	if !strings.Contains(raw, "\x1b7\x1b[1;1H⚙️\x1b[6n") {
		t.Fatalf("startup output has no VS16 probe: %q", raw)
	}
	if got := measure.ActiveRenderPath(); got != measure.RenderPathVTE {
		t.Fatalf("after a 1-cell answer ActiveRenderPath() = %q, want %q", got, measure.RenderPathVTE)
	}
}
