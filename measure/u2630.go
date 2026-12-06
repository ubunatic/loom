// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package measure

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/term"
)

// u2630WidthEnv pins the U+2630 width for a run, like LOOM_ZWJ: "1" or "2"
// skips the probe. Test PTYs pin "1" because no emulator answers them.
const u2630WidthEnv = "LOOM_U2630_WIDTH"

// u2630Rune is U+2630 TRIGRAM FOR HEAVEN. foot and alacritty draw it 2 cells
// wide, while VTE (ptyxis, gnome-terminal) draws it 1 cell wide (issue 512).
const u2630Rune rune = 0x2630

// u2630ProbeTimeout bounds the cursor reply wait, like the other startup probes.
const u2630ProbeTimeout = 200 * time.Millisecond

// probedU2630Width holds the width measured by the startup probe: 1 or 2.
// Zero means unprobed, and RuneWidth keeps its default of 1.
var probedU2630Width atomic.Int32

// DetectU2630Width probes how many cells an interactive terminal advances after
// drawing U+2630 and stores that width for RuneWidth, StringWidth and
// ClusterWidth. Call it like DetectVS16RenderPath: in raw mode, in the selected
// screen, before the input reader starts. LOOM_U2630_WIDTH=1|2 stores that
// width without probing. On no answer (pipes, timeouts, an advance other than
// 1 or 2) the default width of 1 stays in effect. It is safe to call with
// non-terminal files.
func DetectU2630Width(input, output *os.File, row int) {
	if width, ok := parseU2630Width(os.Getenv(u2630WidthEnv)); ok {
		probedU2630Width.Store(width)
		return
	}
	if input == nil || output == nil || !term.IsTerminal(int(input.Fd())) || !term.IsTerminal(int(output.Fd())) {
		return
	}
	probeU2630Width(output, func(timeout time.Duration) (int, int, error) {
		return readProbeCursor(int(input.Fd()), timeout)
	}, row)
}

// probeU2630Width draws U+2630 at row, reads the cursor reply through cpr and
// stores the measured width when it is 1 or 2. Anything else stores nothing.
func probeU2630Width(w io.Writer, cpr func(time.Duration) (int, int, error), row int) {
	advance, err := probeU2630Advance(w, cpr, row)
	if err != nil {
		return
	}
	if width, ok := u2630WidthFromAdvance(advance); ok {
		probedU2630Width.Store(int32(width))
	}
}

// probeU2630Advance returns the cursor advance after drawing U+2630 at column 1
// of row. It restores the cursor and erases the line before it returns.
func probeU2630Advance(w io.Writer, cpr func(time.Duration) (int, int, error), row int) (int, error) {
	if row < 1 {
		row = 1
	}
	defer io.WriteString(w, "\r\x1b[2K\x1b8") //nolint:errcheck
	if _, err := fmt.Fprintf(w, "\x1b7\x1b[%d;1H%s\x1b[6n", row, string(u2630Rune)); err != nil {
		return 0, err
	}
	_, col, err := cpr(u2630ProbeTimeout)
	if err != nil {
		return 0, err
	}
	return col - 1, nil
}

// u2630WidthFromAdvance accepts only the two widths terminals are known to use.
func u2630WidthFromAdvance(advance int) (int, bool) {
	switch advance {
	case 1, 2:
		return advance, true
	default:
		return 0, false
	}
}

// parseU2630Width reads a LOOM_U2630_WIDTH value; only 1 and 2 pin a width.
func parseU2630Width(value string) (int32, bool) {
	switch strings.TrimSpace(value) {
	case "1":
		return 1, true
	case "2":
		return 2, true
	default:
		return 0, false
	}
}

// probedU2630 returns the startup probe width for U+2630, if one was stored.
func probedU2630() (int, bool) {
	w := probedU2630Width.Load()
	if w == 0 {
		return 0, false
	}
	return int(w), true
}

// resetProbedU2630Width forgets the startup probe result. Tests use it.
func resetProbedU2630Width() {
	probedU2630Width.Store(0)
}
