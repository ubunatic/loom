package editor

import (
	"strings"
	"testing"

	"ubunatic.com/loom"
)

// Issue 488 M1 fix-up: a Markdown file is plain text in M1, so its formatting
// popover offers only the menu item, and style keys leave the document alone.

func TestEditMarkdownPopoverShowsOnlyMenu(t *testing.T) {
	view, _ := new287ViewAt(t, "README.md", "alpha beta\n")
	view.edit.SetSelection(loom.RichPosition{}, loom.RichPosition{Offset: 5})
	view.ConsumeKey(loom.KeyEvent{Key: "ctrl-space"})
	text := canvasScreenText(draw287(view, 100, 24))
	if !view.edit.ModalOpen() {
		t.Fatalf("formatting popover did not open on a selection:\n%s", text)
	}
	if !strings.Contains(text, "≡") {
		t.Fatalf("text file popover lacks the menu item:\n%s", text)
	}
	for _, label := range []string{"🎨", "Frame", "Link"} {
		if strings.Contains(text, label) {
			t.Fatalf("text file popover shows %q, want only the menu item:\n%s", label, text)
		}
	}
}

func TestEditMarkdownStyleKeysDoNothing(t *testing.T) {
	for _, key := range []string{"ctrl-b", "ctrl-i", "ctrl-u", "ctrl-d"} {
		t.Run(key, func(t *testing.T) {
			view, _ := new287ViewAt(t, "README.md", "alpha beta\n")
			view.edit.SetSelection(loom.RichPosition{}, loom.RichPosition{Offset: 5})
			// Drawing a selection opens the formatting popover, so draw first and
			// compare the popup state with the state before the key.
			draw287(view, 100, 24)
			before := view.edit.Document.ToANSI()
			modal := view.edit.ModalOpen()
			view.ConsumeKey(loom.KeyEvent{Key: key})
			draw287(view, 100, 24)
			if got := view.edit.Document.ToANSI(); got != before {
				t.Fatalf("%s changed a text file: %q, want %q", key, got, before)
			}
			if view.edit.IsModified() {
				t.Fatalf("%s marked a text file modified", key)
			}
			if view.edit.BoxMode {
				t.Fatalf("%s enabled box mode on a text file", key)
			}
			if got := view.edit.ModalOpen(); got != modal {
				t.Fatalf("%s changed the popup state on a text file: open=%v, want %v", key, got, modal)
			}
		})
	}
}

// hintBarHasBinding reports whether the view's hint bar lists binding.
func hintBarHasBinding(view *editView, binding string) bool {
	for _, entry := range view.hotkeyBar().Entries {
		if entry.Binding == binding {
			return true
		}
	}
	return false
}

// Issue 488 M1 fix-up: the box hint and the formatting help are styling items,
// so text files hide them, and styled files keep them.
func TestEditTextFileHintBarHidesBox(t *testing.T) {
	md, _ := new287ViewAt(t, "README.md", "alpha beta\n")
	if hintBarHasBinding(md, "ctrl-d") {
		t.Fatal("text file hint bar shows the box key")
	}
	ansi, _ := new287ViewAt(t, "doc.ansi", "alpha beta\n")
	if !hintBarHasBinding(ansi, "ctrl-d") {
		t.Fatal("styled file hint bar lost the box key")
	}
}

// helpText opens F1 and returns the help popup at every scroll position. The
// popup is 18 rows high and the Formatting section starts below the first page,
// so a single page cannot show it.
func helpText(t *testing.T, view *editView) string {
	t.Helper()
	view.ConsumeKey(loom.KeyEvent{Key: "f1"})
	var pages []string
	for range 200 {
		page := canvasScreenText(draw287(view, 120, 60))
		if len(pages) > 0 && page == pages[len(pages)-1] {
			break
		}
		pages = append(pages, page)
		view.edit.ConsumeKey(loom.KeyEvent{Key: "down"})
	}
	return strings.Join(pages, "\n")
}

func TestEditTextFileHelpOmitsStylingRows(t *testing.T) {
	md, _ := new287ViewAt(t, "README.md", "alpha beta\n")
	text := helpText(t, md)
	if !strings.Contains(text, "RichTextEdit Help") {
		t.Fatalf("help did not open on a text file:\n%s", text)
	}
	// Rows after the removed section must still be listed, so the scroll covered
	// the whole help.
	if !strings.Contains(text, "Modes and boxes") {
		t.Fatalf("text file help does not reach the rows after Formatting:\n%s", text)
	}
	for _, label := range []string{"Formatting", "Color picker", "While drawing", "Box selection"} {
		if strings.Contains(text, label) {
			t.Fatalf("text file help shows %q:\n%s", label, text)
		}
	}
	ansi, _ := new287ViewAt(t, "doc.ansi", "alpha beta\n")
	text = helpText(t, ansi)
	for _, label := range []string{"Formatting", "Color picker", "Box selection"} {
		if !strings.Contains(text, label) {
			t.Fatalf("styled file help lost %q:\n%s", label, text)
		}
	}
}
