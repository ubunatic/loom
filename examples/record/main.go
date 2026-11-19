// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

// Command record runs a small pane and records its terminal output as an
// asciicast v3 file. Press x to add a marker and q to quit.
//
// Usage:
//
//	go run ./examples/record [file.cast]
//
// It needs a real terminal (/dev/tty). The default file is loom-record.cast.
package main

import (
	"errors"
	"fmt"
	"os"

	"ubunatic.com/loom"
	"ubunatic.com/loom/asciicast"
)

const defaultCast = "loom-record.cast"

func main() {
	if len(os.Args) > 2 || (len(os.Args) == 2 && (os.Args[1] == "-h" || os.Args[1] == "--help")) {
		fmt.Fprintln(os.Stderr, "usage: go run ./examples/record [file.cast]")
		os.Exit(2)
	}
	path := defaultCast
	if len(os.Args) == 2 {
		path = os.Args[1]
	}
	if err := run(path); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run records one pane session to path. The file is created with mode 0600,
// since the recording holds everything the pane printed.
func run(path string) error {
	pane, err := loom.New(6)
	if err != nil {
		return err
	}

	f, err := openCast(path)
	if err != nil {
		pane.Close()
		return err
	}

	cols, rows, err := loom.TerminalSize()
	if err != nil {
		cols, rows = 80, 24
	}
	rec := asciicast.NewWriter(f, asciicast.Header{Cols: cols, Rows: rows, Title: "loom record example"})

	demo := &recordDemo{rec: rec}
	pane.SetRecorder(rec)
	runErr := pane.Run(demo)

	// Close order: the pane first (it writes its final reset), then the
	// recording's exit event, then the writer, then the file.
	pane.Close()
	code := 0
	if runErr != nil {
		code = 1
	}
	rec.Exit(code)
	closeErr := rec.Close()
	fileErr := f.Close()
	return errors.Join(runErr, closeErr, fileErr)
}

// openCast creates or truncates path and sets its mode to 0600. The mode is set
// after the open, so a file that already existed gets it too; O_CREATE alone
// applies only to new files, and the umask can narrow it.
func openCast(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// recordDemo draws a help line and a marker count. Its keys are handled on the
// Run goroutine, so calling the writer from ConsumeKey is safe.
type recordDemo struct {
	rec     *asciicast.Writer
	markers int
}

func (d *recordDemo) Draw(c *loom.Canvas, _ loom.Rect) {
	c.Write(0, 0, "recording: x adds a marker, q quits", loom.Style{})
	c.Write(0, 1, fmt.Sprintf("markers: %d", d.markers), loom.Style{})
}

func (d *recordDemo) ConsumeMouse(loom.MouseEvent) loom.EventResult { return loom.Ignored() }

func (d *recordDemo) ConsumeKey(e loom.KeyEvent) loom.EventResult {
	switch e.Text {
	case "q":
		return loom.QuitResult()
	case "x":
		d.markers++
		d.rec.Marker(fmt.Sprintf("marker %d", d.markers))
		return loom.Consumed()
	}
	return loom.Ignored()
}
