// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package editor

import (
	"testing"

	"ubunatic.com/loom"
)

// The clipboard walk reaches the editor's RichTextEdit only through the view,
// so the view must list it as a child.
func TestEditViewListsRichTextEditChild(t *testing.T) {
	edit := loom.NewRichTextEdit(nil)
	view, err := newEditView(edit, "", loom.EditorConfig{Theme: "plain"})
	if err != nil {
		t.Fatal(err)
	}
	children := view.ChildWidgets()
	if len(children) != 1 || children[0] != loom.Widget(edit) {
		t.Fatalf("ChildWidgets() = %v, want only the rich text edit", children)
	}
}
