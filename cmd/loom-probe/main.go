// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

// Command loom-probe measures how the current terminal advances its cursor
// after representative emoji sequences. "loom-probe keys" reports kitty
// keyboard protocol support and echoes the bytes each key sends. "loom-probe
// mods" echoes keys together with the voxi-modifierd modifier state.
// "loom-probe clipboard" checks the clipboard paths of issues 489 and 493.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"
	"ubunatic.com/loom/terminal"
)

type sample struct {
	name string
	text string
}

type result struct {
	sample sample
	row    int
	col    int
	err    error
}

const usage = `Usage:
  loom-probe                    measure emoji cursor advances
  loom-probe keys               report kitty support and echo key bytes
  loom-probe mouse              print raw mouse reports (drag out of the window)
  loom-probe clipboard          check clipboard helpers, OSC 52 primary write and
                                reads, and what a middle-click sends
  loom-probe mods [--path FILE] echo keys with the voxi modifier mask
                                (default FILE ` + defaultModsPath + `)
`

func main() {
	probe := run
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "keys":
			probe = runKeys
		case "mouse":
			probe = runMouse
		case "clipboard":
			probe = runClipboard
		case "mods":
			fs := flag.NewFlagSet("mods", flag.ExitOnError)
			fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
			path := fs.String("path", defaultModsPath, "modifier state file")
			fs.Parse(os.Args[2:]) //nolint:errcheck // ExitOnError
			probe = func(input *os.File, output io.Writer) error {
				return runMods(input, output, *path)
			}
		case "-h", "--help", "help":
			fmt.Print(usage)
			return
		default:
			fmt.Fprint(os.Stderr, usage)
			os.Exit(2)
		}
	}
	if err := probe(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "loom-probe:", err)
		os.Exit(1)
	}
}

func run(input *os.File, output io.Writer) error {
	inFD := int(input.Fd())
	outFD, ok := output.(*os.File)
	if !ok || !term.IsTerminal(inFD) || !term.IsTerminal(int(outFD.Fd())) {
		return fmt.Errorf("stdin and stdout must be attached to a real terminal")
	}
	oldState, err := term.MakeRaw(inFD)
	if err != nil {
		return fmt.Errorf("enable raw terminal input: %w", err)
	}
	raw := true
	inAlternateScreen := false
	defer func() {
		if raw {
			_ = terminal.Restore(inFD, oldState, output, inAlternateScreen)
			raw = false
		}
	}()

	defer func() {
		if inAlternateScreen {
			io.WriteString(output, "\x1b[?1049l") //nolint:errcheck
		}
	}()
	if _, err := io.WriteString(output, "\x1b[?1049h\x1b[2J"); err != nil {
		return fmt.Errorf("enter alternate screen: %w", err)
	}
	inAlternateScreen = true

	samples := []sample{
		{name: "ZWJ family", text: "👨‍👩‍👧‍👦"},
		{name: "DE flag", text: "🇩🇪"},
		{name: "plain emoji", text: "😀"},
		{name: "VS16 gear", text: "\u2699\uFE0F"},
	}
	results := make([]result, 0, len(samples))
	for i, s := range samples {
		labelRow := i*2 + 1
		textRow := labelRow + 1
		if _, err := fmt.Fprintf(output, "\x1b[%d;1H%s\x1b[%d;1H%s\x1b[6n", labelRow, s.name, textRow, s.text); err != nil {
			return fmt.Errorf("write %s sample: %w", s.name, err)
		}
		row, col, err := readCursorReport(inFD, time.Second)
		if err == nil && row != textRow {
			err = fmt.Errorf("cursor reported row %d, want %d", row, textRow)
		}
		results = append(results, result{sample: s, row: row, col: col, err: err})
	}
	if _, err := io.WriteString(output, "\x1b[?1049l"); err != nil {
		return fmt.Errorf("leave alternate screen: %w", err)
	}
	inAlternateScreen = false
	if err := terminal.Restore(inFD, oldState, output, false); err != nil {
		return fmt.Errorf("restore terminal: %w", err)
	}
	raw = false
	writeResults(output, results)
	return nil
}

func writeResults(output io.Writer, results []result) {
	fmt.Fprintln(output, "Terminal cursor advances (start column 1):")
	for _, r := range results {
		if r.err != nil {
			fmt.Fprintf(output, "  %s: unavailable (%v)\n", r.sample.name, r.err)
			continue
		}
		fmt.Fprintf(output, "  %s: %d columns (cursor column %d)\n", r.sample.name, cursorAdvance(1, r.col), r.col)
	}
}

func parseCursorReport(reply string) (int, int, error) {
	if !strings.HasPrefix(reply, "\x1b[") || !strings.HasSuffix(reply, "R") {
		return 0, 0, fmt.Errorf("invalid DSR reply %q", reply)
	}
	parts := strings.Split(reply[2:len(reply)-1], ";")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("invalid DSR reply %q", reply)
	}
	row, rowErr := strconv.Atoi(parts[0])
	col, colErr := strconv.Atoi(parts[1])
	if rowErr != nil || colErr != nil || row < 1 || col < 1 {
		return 0, 0, fmt.Errorf("invalid DSR reply %q", reply)
	}
	return row, col, nil
}

func cursorAdvance(startColumn, endColumn int) int {
	return endColumn - startColumn
}
