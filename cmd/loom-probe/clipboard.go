// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"golang.org/x/term"
	"ubunatic.com/loom"
	"ubunatic.com/loom/terminal"
)

// clipboardHelpers are the system clipboard tools loom can call (issue 465).
var clipboardHelpers = []string{"wl-copy", "wl-paste", "xclip", "xsel", "pbcopy", "pbpaste"}

// osc52ReplyWait is how long the probe waits for an OSC 52 read reply; kitty
// may ask the user first.
const osc52ReplyWait = 3 * time.Second

// middleClickWait bounds the middle-click part when no q arrives.
const middleClickWait = 60 * time.Second

// runClipboard is the canary for issues 489 and 493: which clipboard helpers
// exist, whether the terminal takes an OSC 52 write to the primary selection,
// answers OSC 52 reads, and what a middle-click sends under mouse grab.
func runClipboard(input *os.File, output io.Writer) error {
	inFD := int(input.Fd())
	outFile, ok := output.(*os.File)
	if !ok || !term.IsTerminal(inFD) || !term.IsTerminal(int(outFile.Fd())) {
		return fmt.Errorf("stdin and stdout must be attached to a real terminal")
	}
	writeClipboardEnv(output, exec.LookPath)

	marker := "loom-probe primary " + time.Now().Format("15:04:05")
	if _, err := io.WriteString(output, osc52Write("p", marker)); err != nil {
		return err
	}
	fmt.Fprintf(output, "\nOSC 52 write: sent %q to the primary selection.\n", marker)
	fmt.Fprintln(output, "  Check later: middle-click in another app; the marker means OSC 52 p works.")

	oldState, err := term.MakeRaw(inFD)
	if err != nil {
		return fmt.Errorf("enable raw terminal input: %w", err)
	}
	restored := false
	restore := func() {
		if !restored {
			io.WriteString(output, "\x1b[?2004l\x1b[?1006l\x1b[?1000l") //nolint:errcheck
			_ = terminal.Restore(inFD, oldState, output, false)
			restored = true
		}
	}
	defer restore()

	fmt.Fprint(output, "\r\nOSC 52 read (another app's copy, Ctrl+V in loom edit):\r\n")
	for _, sel := range []string{"c", "p"} {
		if _, err := io.WriteString(output, "\x1b]52;"+sel+";?\x1b\\"); err != nil {
			return err
		}
		reply, err := readOSCReply(inFD, osc52ReplyWait)
		fmt.Fprintf(output, "  %s: %s\r\n", selectionName(sel), describeOSC52Reply(reply, err))
	}

	fmt.Fprint(output, "\r\nMiddle-click under mouse grab: middle-click in this window, then\r\n"+
		"Shift+middle-click, then press q.\r\n")
	if _, err := io.WriteString(output, "\x1b[?1000h\x1b[?1006h\x1b[?2004h"); err != nil {
		return err
	}
	deadline := time.Now().Add(middleClickWait)
	for time.Now().Before(deadline) {
		chunk, err := readChunk(inFD, time.Until(deadline))
		for _, line := range describeInput(chunk) {
			fmt.Fprintf(output, "  %s\r\n", line)
		}
		if err != nil || bytes.ContainsRune(stripPaste(chunk), 'q') {
			break
		}
	}
	restore()
	fmt.Fprintln(output, "Done.")
	return nil
}

func writeClipboardEnv(output io.Writer, lookPath func(string) (string, error)) {
	fmt.Fprintln(output, "Clipboard environment:")
	for _, key := range []string{"WAYLAND_DISPLAY", "DISPLAY", "TERM", "TERM_PROGRAM"} {
		fmt.Fprintf(output, "  %s=%q\n", key, os.Getenv(key))
	}
	var found, missing []string
	for _, name := range clipboardHelpers {
		if _, err := lookPath(name); err == nil {
			found = append(found, name)
		} else {
			missing = append(missing, name)
		}
	}
	fmt.Fprintf(output, "  helpers found: %s\n", listOrNone(found))
	fmt.Fprintf(output, "  helpers missing: %s\n", listOrNone(missing))
}

func listOrNone(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

func osc52Write(sel, text string) string {
	return "\x1b]52;" + sel + ";" + base64.StdEncoding.EncodeToString([]byte(text)) + "\x07"
}

func selectionName(sel string) string {
	if sel == "p" {
		return "primary (p)"
	}
	return "clipboard (c)"
}

// describeOSC52Reply says whether the terminal answered a read and how much
// text came back, with a short escaped preview.
func describeOSC52Reply(reply []byte, err error) string {
	if err != nil {
		return "no reply (" + err.Error() + "): the terminal does not allow OSC 52 reads"
	}
	s := string(reply)
	s = strings.TrimPrefix(s, "\x1b]52;")
	s = strings.TrimSuffix(strings.TrimSuffix(s, "\x07"), "\x1b\\")
	_, data, ok := strings.Cut(s, ";")
	if !ok {
		return fmt.Sprintf("unexpected reply %q", reply)
	}
	text, decodeErr := base64.StdEncoding.DecodeString(data)
	if decodeErr != nil {
		return fmt.Sprintf("reply with invalid base64 (%d bytes)", len(data))
	}
	preview := string(text)
	if len([]rune(preview)) > 24 {
		preview = string([]rune(preview)[:24]) + "..."
	}
	return fmt.Sprintf("reply with %d bytes of text, starts %q", len(text), preview)
}

// describeInput names the mouse reports, pastes and keys in one input chunk.
func describeInput(chunk []byte) []string {
	var lines []string
	for len(chunk) > 0 {
		if paste, n, ok := loom.DecodePaste(chunk); ok {
			lines = append(lines, fmt.Sprintf("paste: %d bytes, starts %q", len(paste.Text), previewText(paste.Text)))
			chunk = chunk[n:]
			continue
		}
		if n := sgrMouseLen(chunk); n > 0 {
			if me, ok := loom.DecodeMouse(chunk[:n]); ok {
				lines = append(lines, fmt.Sprintf("mouse: %s %s at %d,%d%s", actionName(me.Action), buttonName(me.Button), me.X, me.Y, mouseMods(me)))
			} else {
				lines = append(lines, fmt.Sprintf("mouse: undecoded %q", chunk[:n]))
			}
			chunk = chunk[n:]
			continue
		}
		lines = append(lines, fmt.Sprintf("key: %q", chunk[:1]))
		chunk = chunk[1:]
	}
	return lines
}

// stripPaste drops bracketed pastes so a pasted q does not end the probe.
func stripPaste(chunk []byte) []byte {
	var out []byte
	for len(chunk) > 0 {
		if _, n, ok := loom.DecodePaste(chunk); ok {
			chunk = chunk[n:]
			continue
		}
		if n := sgrMouseLen(chunk); n > 0 {
			chunk = chunk[n:]
			continue
		}
		out = append(out, chunk[0])
		chunk = chunk[1:]
	}
	return out
}

// sgrMouseLen returns the length of an SGR mouse report at the start of b, or 0.
func sgrMouseLen(b []byte) int {
	if !bytes.HasPrefix(b, []byte("\x1b[<")) {
		return 0
	}
	for i := 3; i < len(b); i++ {
		switch c := b[i]; {
		case c == 'M' || c == 'm':
			return i + 1
		case c != ';' && (c < '0' || c > '9'):
			return 0
		}
	}
	return 0
}

func previewText(s string) string {
	if len([]rune(s)) > 24 {
		return string([]rune(s)[:24]) + "..."
	}
	return s
}

func actionName(a loom.MouseAction) string {
	switch a {
	case loom.MousePress:
		return "press"
	case loom.MouseRelease:
		return "release"
	case loom.MouseDrag:
		return "drag"
	case loom.MouseHover:
		return "hover"
	default:
		return "wheel"
	}
}

func buttonName(b loom.MouseButton) string {
	switch b {
	case loom.MouseLeft:
		return "left"
	case loom.MouseMiddle:
		return "middle"
	case loom.MouseRight:
		return "right"
	default:
		return "none"
	}
}

func mouseMods(me loom.MouseEvent) string {
	var mods []string
	if me.Shift {
		mods = append(mods, "Shift")
	}
	if me.Alt {
		mods = append(mods, "Alt")
	}
	if me.Ctrl {
		mods = append(mods, "Ctrl")
	}
	if len(mods) == 0 {
		return ""
	}
	return " +" + strings.Join(mods, "+")
}
