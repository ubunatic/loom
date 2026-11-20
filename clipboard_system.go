// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// ClipboardBackend reads and writes plain text on the operating system
// clipboard. Each call returns within the backend's own timeout.
type ClipboardBackend interface {
	// Copy replaces the system clipboard with text.
	Copy(text string) error
	// Paste returns the system clipboard as sanitised plain text.
	Paste() (string, error)
}

// ClipboardMode selects how RichTextEdit copies and pastes. The zero value is
// ClipboardTerminal, which starts no helper process.
type ClipboardMode int

const (
	// ClipboardTerminal writes copies as OSC 52 and pastes the internal clip.
	ClipboardTerminal ClipboardMode = iota
	// ClipboardSystem copies to and pastes from the system clipboard helper only.
	ClipboardSystem
	// ClipboardBoth writes OSC 52 and the system clipboard, and pastes from the
	// system clipboard.
	ClipboardBoth
)

var clipboardModeNames = [...]string{"terminal", "system", "both"}

// String returns the configuration name of the mode.
func (m ClipboardMode) String() string {
	if m < 0 || int(m) >= len(clipboardModeNames) {
		return fmt.Sprintf("ClipboardMode(%d)", int(m))
	}
	return clipboardModeNames[m]
}

// ParseClipboardMode maps a configuration name (terminal, system or both) to
// its ClipboardMode.
func ParseClipboardMode(name string) (ClipboardMode, error) {
	for i, known := range clipboardModeNames {
		if name == known {
			return ClipboardMode(i), nil
		}
	}
	return 0, fmt.Errorf("unknown clipboard mode %q", name)
}

var (
	errClipboardTimeout  = errors.New("clipboard helper timed out")
	errClipboardTooLarge = errors.New("clipboard text exceeds the size limit")
)

// sanitizeClipboardText makes text from the system clipboard safe to insert.
// CR and CRLF become LF, invalid UTF-8 becomes U+FFFD, and control characters
// other than tab and newline (ESC included) are dropped.
func sanitizeClipboardText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.ToValidUTF8(text, "�")
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return r
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0):
			return -1
		}
		return r
	}, text)
}

// clipboardHelper names one helper pair and the fixed arguments it takes.
type clipboardHelper struct {
	copyName, pasteName string
	copyArgs, pasteArgs []string
}

// clipboardHelpers lists the helper pairs to try, in order, for a platform
// and display environment.
func clipboardHelpers(goos string, wayland, x11 bool) []clipboardHelper {
	if goos == "darwin" {
		return []clipboardHelper{{copyName: "pbcopy", pasteName: "pbpaste"}}
	}
	var helpers []clipboardHelper
	if wayland {
		helpers = append(helpers, clipboardHelper{
			copyName:  "wl-copy",
			pasteName: "wl-paste",
			pasteArgs: []string{"--no-newline"},
		})
	}
	if x11 {
		helpers = append(helpers, clipboardHelper{
			copyName:  "xclip",
			pasteName: "xclip",
			copyArgs:  []string{"-selection", "clipboard", "-in"},
			pasteArgs: []string{"-selection", "clipboard", "-out"},
		})
	}
	return helpers
}

// DetectSystemClipboard returns a backend for the first clipboard helper that
// the session can use: wl-copy and wl-paste on Wayland, xclip on X11, pbcopy
// and pbpaste on macOS. It returns nil when no helper is found on PATH or when
// timeout or maxBytes is not positive. timeout bounds each helper run, and
// maxBytes caps the text in either direction.
func DetectSystemClipboard(timeout time.Duration, maxBytes int) ClipboardBackend {
	return detectClipboard(runtime.GOOS, os.Getenv, timeout, maxBytes)
}

func detectClipboard(goos string, getenv func(string) string, timeout time.Duration, maxBytes int) ClipboardBackend {
	if timeout <= 0 || maxBytes <= 0 {
		return nil
	}
	wayland := getenv("WAYLAND_DISPLAY") != ""
	x11 := getenv("DISPLAY") != ""
	for _, helper := range clipboardHelpers(goos, wayland, x11) {
		copyPath, errCopy := exec.LookPath(helper.copyName)
		pastePath, errPaste := exec.LookPath(helper.pasteName)
		if errCopy != nil || errPaste != nil {
			continue
		}
		return &systemClipboard{
			copyArgv:  append([]string{copyPath}, helper.copyArgs...),
			pasteArgv: append([]string{pastePath}, helper.pasteArgs...),
			timeout:   timeout,
			maxBytes:  maxBytes,
		}
	}
	return nil
}

// systemClipboard runs fixed helper argv. Copied text goes to the helper's
// stdin; no shell is involved.
type systemClipboard struct {
	copyArgv  []string
	pasteArgv []string
	timeout   time.Duration
	maxBytes  int
}

var _ ClipboardBackend = (*systemClipboard)(nil)

// Copy sends text to the copy helper. Text over maxBytes is refused before
// the helper starts.
func (c *systemClipboard) Copy(text string) error {
	if len(text) > c.maxBytes {
		return errClipboardTooLarge
	}
	return c.run(c.copyArgv, strings.NewReader(text), nil)
}

// Paste reads the paste helper's stdout, capped at maxBytes, and sanitises it.
// Output over the cap is an error, never a truncated paste.
func (c *systemClipboard) Paste() (string, error) {
	out := clipboardCapBuffer{limit: c.maxBytes}
	err := c.run(c.pasteArgv, nil, &out)
	if out.over {
		return "", errClipboardTooLarge
	}
	if err != nil {
		return "", err
	}
	return sanitizeClipboardText(out.buf.String()), nil
}

// run executes argv under the backend timeout. Stderr is discarded. The error
// wraps errClipboardTimeout when the timeout expires.
func (c *systemClipboard) run(argv []string, stdin io.Reader, stdout io.Writer) error {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	// Helpers such as wl-copy and xclip may fork a server that keeps the
	// pipes open; WaitDelay stops Wait from blocking on them.
	cmd.WaitDelay = c.timeout
	err := cmd.Run()
	name := filepath.Base(argv[0])
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%s: %w", name, errClipboardTimeout)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// clipboardCapBuffer keeps at most limit bytes and records when a helper
// wrote more.
type clipboardCapBuffer struct {
	buf   bytes.Buffer
	limit int
	over  bool
}

func (b *clipboardCapBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > b.limit {
		b.over = true
		return 0, errClipboardTooLarge
	}
	return b.buf.Write(p)
}
