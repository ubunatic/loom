// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package editor

import (
	"os"
	"path/filepath"
	"testing"

	"ubunatic.com/loom"
	"ubunatic.com/loom/media"
)

// With no clipboard helper on the host, system mode falls back to terminal, so
// a copy still reaches the terminal as OSC 52.
func TestEditViewClipboardFallsBackToTerminalWithoutHelper(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	path := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(path, []byte("abc\n"), 0600); err != nil {
		t.Fatal(err)
	}
	edit, err := loom.NewRichTextEditFromFileWith(path, media.MarkupOptions(path))
	if err != nil {
		t.Fatal(err)
	}
	var osc []string
	edit.SetClipboardWriter(func(text string) { osc = append(osc, text) })
	if _, err := newEditView(edit, path, loom.EditorConfig{Theme: "plain", Clipboard: loom.ClipboardSystem}); err != nil {
		t.Fatal(err)
	}
	edit.ConsumeKey(loom.KeyEvent{Key: "ctrl-alt-a"})
	edit.ConsumeKey(loom.KeyEvent{Key: "ctrl-c"})
	if len(osc) != 1 || osc[0] != "abc" {
		t.Fatalf("OSC 52 writes = %q, want [abc]", osc)
	}
}
