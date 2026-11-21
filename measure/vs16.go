// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package measure

import (
	"fmt"
	"os"
	"sync/atomic"
	"time"

	"golang.org/x/term"
)

// vs16ProbeGlyph is a text-default base (U+2699 GEAR) with VS16. Terminals
// that size each code point draw it 1 cell wide; terminals that size the
// cluster draw it vs16_default_width cells wide (issue 494).
const vs16ProbeGlyph = "⚙️"

// probedRenderPath holds the render path chosen by the startup VS16 probe;
// nil until a probe got a usable answer.
var probedRenderPath atomic.Pointer[RenderPath]

// DetectVS16RenderPath probes how wide an interactive terminal draws a VS16
// emoji cluster and selects the render path that keeps loom's cell count
// aligned with it. An explicit LOOM_RENDER_PATH or SetRenderPath wins; on no
// answer (pipes, timeouts) the environment detection stays in effect. Call it
// like DetectZWJMode: in raw mode, in the selected screen, before the input
// reader starts. It is safe to call with non-terminal files.
func DetectVS16RenderPath(input, output *os.File, row int) {
	if env().renderPathExplicit {
		return
	}
	path, err := probeTerminalVS16Path(input, output, row, 200*time.Millisecond)
	if err != nil {
		return
	}
	probedRenderPath.Store(&path)
}

// ResetProbedRenderPath forgets the startup VS16 probe result.
func ResetProbedRenderPath() {
	probedRenderPath.Store(nil)
}

// renderPathFromVS16Advance maps the measured cursor advance of a VS16
// cluster to a render path: 1 cell means per-code-point sizing, which the VTE
// path pads; the spec's VS16 width means the standard path is right.
func renderPathFromVS16Advance(advance int) (RenderPath, bool) {
	switch advance {
	case 1:
		return RenderPathVTE, true
	case ActiveEmojiSpec().VS16DefaultWidth:
		return RenderPathStandard, true
	default:
		return "", false
	}
}

func probeTerminalVS16Path(input, output *os.File, row int, timeout time.Duration) (RenderPath, error) {
	if input == nil || output == nil || !term.IsTerminal(int(input.Fd())) || !term.IsTerminal(int(output.Fd())) {
		return "", fmt.Errorf("terminal probe requires tty stdin and stdout")
	}
	if row < 1 {
		row = 1
	}
	defer output.WriteString("\r\x1b[2K\x1b8") //nolint:errcheck
	if _, err := fmt.Fprintf(output, "\x1b7\x1b[%d;1H%s\x1b[6n", row, vs16ProbeGlyph); err != nil {
		return "", err
	}
	_, col, err := readProbeCursor(int(input.Fd()), timeout)
	if err != nil {
		return "", err
	}
	path, ok := renderPathFromVS16Advance(col - 1)
	if !ok {
		return "", fmt.Errorf("unexpected VS16 advance %d", col-1)
	}
	return path, nil
}
