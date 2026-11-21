// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !windows

package measure

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// clearTerminalEnv empties every variable DetectRenderPath reads.
func clearTerminalEnv(t *testing.T) {
	t.Helper()
	t.Cleanup(ReloadEnvSwitches)
	t.Cleanup(ResetProbedRenderPath)
	for _, key := range []string{"LOOM_RENDER_PATH", "FOOT_TERMINAL_PID", "FOOT_APP_ID", "TERM", "TERM_PROGRAM", "VTE_VERSION"} {
		t.Setenv(key, "")
	}
}

func TestRenderPathFromVS16Advance(t *testing.T) {
	for _, tc := range []struct {
		advance int
		path    RenderPath
		ok      bool
	}{{1, RenderPathVTE, true}, {2, RenderPathStandard, true}, {0, "", false}, {3, "", false}} {
		path, ok := renderPathFromVS16Advance(tc.advance)
		if path != tc.path || ok != tc.ok {
			t.Errorf("renderPathFromVS16Advance(%d) = %q, %t; want %q, %t", tc.advance, path, ok, tc.path, tc.ok)
		}
	}
}

// TestDetectRenderPathAlacrittyPadsVS16 covers issue 494: alacritty 0.17 draws
// U+2699 U+FE0F 1 cell wide, so without a probe answer it takes the padding path.
func TestDetectRenderPathAlacrittyPadsVS16(t *testing.T) {
	for _, key := range []string{"TERM", "TERM_PROGRAM"} {
		t.Run(key, func(t *testing.T) {
			clearTerminalEnv(t)
			t.Setenv(key, "alacritty")
			ReloadEnvSwitches()
			if got := ActiveRenderPath(); got != RenderPathVTE {
				t.Fatalf("ActiveRenderPath() = %q with %s=alacritty, want %q", got, key, RenderPathVTE)
			}
			if got := ApplyAutoRenderMode(vs16ProbeGlyph); got != vs16ProbeGlyph+" " {
				t.Fatalf("ApplyAutoRenderMode(gear) = %q, want the glyph plus a pad space", got)
			}
		})
	}
}

func TestActiveRenderPathPrecedence(t *testing.T) {
	clearTerminalEnv(t)
	t.Setenv("TERM", "foot")
	ReloadEnvSwitches()
	vte := RenderPathVTE
	probedRenderPath.Store(&vte)
	if got := ActiveRenderPath(); got != RenderPathVTE {
		t.Fatalf("probe answer: ActiveRenderPath() = %q, want %q over the TERM=foot guess", got, RenderPathVTE)
	}
	t.Setenv("LOOM_RENDER_PATH", "standard")
	ReloadEnvSwitches()
	if got := ActiveRenderPath(); got != RenderPathStandard {
		t.Fatalf("LOOM_RENDER_PATH=standard: ActiveRenderPath() = %q, want it over the probe", got)
	}
	SetRenderPath(RenderPathVTE)
	t.Cleanup(ResetRenderPath)
	if got := ActiveRenderPath(); got != RenderPathVTE {
		t.Fatalf("SetRenderPath: ActiveRenderPath() = %q, want %q", got, RenderPathVTE)
	}
}

func TestDetectVS16RenderPathKeepsExplicitPath(t *testing.T) {
	clearTerminalEnv(t)
	t.Setenv("LOOM_RENDER_PATH", "vte")
	ReloadEnvSwitches()
	DetectVS16RenderPath(nil, nil, 1)
	if probedRenderPath.Load() != nil {
		t.Fatal("probe stored a path although LOOM_RENDER_PATH is explicit")
	}
}

// TestProbeTerminalVS16PathReadsCursorAdvance answers the probe's cursor query
// on a real PTY as a 1-cell and a 2-cell terminal would.
func TestProbeTerminalVS16PathReadsCursorAdvance(t *testing.T) {
	if testing.Short() {
		t.Skip("PTY, media or subprocess integration test")
	}
	for _, tc := range []struct {
		reply string
		want  RenderPath
	}{{"\x1b[3;2R", RenderPathVTE}, {"\x1b[3;3R", RenderPathStandard}} {
		t.Run(string(tc.want), func(t *testing.T) {
			master, slave := openRawPTY(t)
			sent := make(chan string, 1)
			go func() {
				var got strings.Builder
				buf := make([]byte, 64)
				for !strings.Contains(got.String(), "\x1b[6n") {
					n, err := master.Read(buf)
					if err != nil {
						break
					}
					got.Write(buf[:n])
				}
				_, _ = master.WriteString(tc.reply)
				sent <- got.String()
			}()
			path, err := probeTerminalVS16Path(slave, slave, 3, 5*time.Second)
			if err != nil {
				t.Fatalf("probe: %v", err)
			}
			if path != tc.want {
				t.Fatalf("probe path = %q for reply %q, want %q", path, tc.reply, tc.want)
			}
			if out := <-sent; !strings.Contains(out, "\x1b[3;1H"+vs16ProbeGlyph+"\x1b[6n") {
				t.Fatalf("probe wrote %q, want the gear glyph at row 3 then a cursor query", out)
			}
		})
	}
}

func openRawPTY(t *testing.T) (master, slave *os.File) {
	t.Helper()
	m, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("open /dev/ptmx: %v", err)
	}
	t.Cleanup(func() { m.Close() })
	if err := unix.IoctlSetPointerInt(int(m.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Skipf("unlock pty: %v", err)
	}
	n, err := unix.IoctlGetInt(int(m.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Skipf("pty number: %v", err)
	}
	s, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("open slave: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	if _, err := term.MakeRaw(int(s.Fd())); err != nil {
		t.Skipf("raw mode: %v", err)
	}
	return m, s
}
