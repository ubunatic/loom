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

// TestEditViewMiddleClickPastesSelection covers issue 489 in loom edit: with
// primary: internal a middle-click inserts the last selection; with off it
// does nothing.
func TestEditViewMiddleClickPastesSelection(t *testing.T) {
	for _, tc := range []struct {
		mode loom.PrimaryMode
		want string
	}{{loom.PrimaryInternal, "abc"}, {loom.PrimaryBoth, "abc"}, {loom.PrimarySystem, ""}, {loom.PrimaryOff, ""}} {
		t.Run(tc.mode.String(), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "note.txt")
			if err := os.WriteFile(path, []byte("abc\n\n"), 0600); err != nil {
				t.Fatal(err)
			}
			edit, err := loom.NewRichTextEditFromFileWith(path, media.MarkupOptions(path))
			if err != nil {
				t.Fatal(err)
			}
			v, err := newEditView(edit, path, loom.EditorConfig{Theme: "plain", Primary: tc.mode})
			if err != nil {
				t.Fatal(err)
			}
			canvas := loom.NewCanvas(60, 12)
			v.Draw(canvas, loom.Rect{W: 60, H: 12})
			r := v.editorRect
			mouse := func(action loom.MouseAction, button loom.MouseButton, x, y int) {
				v.ConsumeMouse(loom.MouseEvent{Action: action, Button: button, X: r.X + x, Y: r.Y + y})
			}
			mouse(loom.MousePress, loom.MouseLeft, 0, 0)
			mouse(loom.MouseDrag, loom.MouseLeft, 3, 0)
			mouse(loom.MouseRelease, loom.MouseLeft, 3, 0)
			if !edit.HasSelection {
				t.Fatal("drag did not select")
			}
			v.Draw(canvas, loom.Rect{W: 60, H: 12})
			mouse(loom.MousePress, loom.MouseMiddle, 0, 1)
			mouse(loom.MouseRelease, loom.MouseMiddle, 0, 1)
			if got := lineText(edit, 1); got != tc.want {
				t.Fatalf("line 1 = %q, want %q", got, tc.want)
			}
		})
	}
}
