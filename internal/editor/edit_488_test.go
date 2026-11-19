package editor

import (
	"strings"
	"testing"

	"ubunatic.com/loom"
)

// Issue 488 M2: a Markdown file offers bold, italic, underline and strike in its
// formatting popover and applies bold, italic and underline keys. Box and colour
// stay ANSI-only. Plain files keep the M1 behaviour (see the plain tests below).

func TestEditMarkdownPopoverHidesColourAndBox(t *testing.T) {
	view, _ := new287ViewAt(t, "README.md", "alpha beta\n")
	view.edit.SetSelection(loom.RichPosition{}, loom.RichPosition{Offset: 5})
	view.ConsumeKey(loom.KeyEvent{Key: "ctrl-space"})
	text := canvasScreenText(draw287(view, 100, 24))
	if !view.edit.ModalOpen() {
		t.Fatalf("formatting popover did not open on a selection:\n%s", text)
	}
	if !strings.Contains(text, "≡") {
		t.Fatalf("markdown popover lacks the menu item:\n%s", text)
	}
	for _, label := range []string{"🎨", "Frame", "Link"} {
		if strings.Contains(text, label) {
			t.Fatalf("markdown popover shows %q, want no colour, box or link:\n%s", label, text)
		}
	}
}

func TestEditMarkdownStyleKeysApply(t *testing.T) {
	for _, key := range []string{"ctrl-b", "ctrl-i", "ctrl-u"} {
		t.Run(key, func(t *testing.T) {
			view, _ := new287ViewAt(t, "README.md", "alpha beta\n")
			view.edit.SetSelection(loom.RichPosition{}, loom.RichPosition{Offset: 5})
			draw287(view, 100, 24)
			view.ConsumeKey(loom.KeyEvent{Key: key})
			draw287(view, 100, 24)
			if !view.edit.IsModified() {
				t.Fatalf("%s did not style the markdown selection", key)
			}
			if view.edit.BoxMode {
				t.Fatalf("%s enabled box mode on a markdown file", key)
			}
		})
	}
}

func TestEditMarkdownBoxAndColourKeysDoNothing(t *testing.T) {
	for _, key := range []string{"ctrl-d"} {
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
				t.Fatalf("%s changed a markdown file: %q, want %q", key, got, before)
			}
			if view.edit.IsModified() || view.edit.BoxMode {
				t.Fatalf("%s changed a markdown file: modified %v, box %v", key, view.edit.IsModified(), view.edit.BoxMode)
			}
			if got := view.edit.ModalOpen(); got != modal {
				t.Fatalf("%s changed the popup state on a markdown file: open=%v, want %v", key, got, modal)
			}
		})
	}
}

// Plain files (code and data) keep the M1 assertions: only the menu item, and
// style keys do nothing.
func TestEditPlainPopoverShowsOnlyMenu(t *testing.T) {
	view, _ := new287ViewAt(t, "notes.go", "alpha beta\n")
	view.edit.SetSelection(loom.RichPosition{}, loom.RichPosition{Offset: 5})
	view.ConsumeKey(loom.KeyEvent{Key: "ctrl-space"})
	text := canvasScreenText(draw287(view, 100, 24))
	if !view.edit.ModalOpen() {
		t.Fatalf("formatting popover did not open on a selection:\n%s", text)
	}
	if !strings.Contains(text, "≡") {
		t.Fatalf("plain file popover lacks the menu item:\n%s", text)
	}
	for _, label := range []string{"🎨", "Frame", "Link", "B  "} {
		if strings.Contains(text, label) {
			t.Fatalf("plain file popover shows %q, want only the menu item:\n%s", label, text)
		}
	}
}

func TestEditPlainStyleKeysDoNothing(t *testing.T) {
	for _, key := range []string{"ctrl-b", "ctrl-i", "ctrl-u", "ctrl-d"} {
		t.Run(key, func(t *testing.T) {
			view, _ := new287ViewAt(t, "notes.go", "alpha beta\n")
			view.edit.SetSelection(loom.RichPosition{}, loom.RichPosition{Offset: 5})
			draw287(view, 100, 24)
			before := view.edit.Document.ToANSI()
			modal := view.edit.ModalOpen()
			view.ConsumeKey(loom.KeyEvent{Key: key})
			draw287(view, 100, 24)
			if got := view.edit.Document.ToANSI(); got != before {
				t.Fatalf("%s changed a plain file: %q, want %q", key, got, before)
			}
			if view.edit.IsModified() {
				t.Fatalf("%s marked a plain file modified", key)
			}
			if view.edit.BoxMode {
				t.Fatalf("%s enabled box mode on a plain file", key)
			}
			if got := view.edit.ModalOpen(); got != modal {
				t.Fatalf("%s changed the popup state on a plain file: open=%v, want %v", key, got, modal)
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

// Issue 488 M2: Markdown help keeps Formatting (bold, italic, underline) and
// drops the colour, drawing and box rows.
func TestEditMarkdownHelpKeepsFormattingWithoutColourOrBox(t *testing.T) {
	md, _ := new287ViewAt(t, "README.md", "alpha beta\n")
	text := helpText(t, md)
	if !strings.Contains(text, "RichTextEdit Help") {
		t.Fatalf("help did not open on a markdown file:\n%s", text)
	}
	// Rows after the Formatting section must still be listed, so the scroll covered
	// the whole help.
	for _, label := range []string{"Formatting", "Bold", "Modes and boxes"} {
		if !strings.Contains(text, label) {
			t.Fatalf("markdown help lacks %q:\n%s", label, text)
		}
	}
	for _, label := range []string{"Color picker", "While drawing", "Box selection"} {
		if strings.Contains(text, label) {
			t.Fatalf("markdown help shows %q:\n%s", label, text)
		}
	}
}

// Plain files (code and data) keep the M1 help: no styling section at all.
func TestEditPlainHelpOmitsStylingRows(t *testing.T) {
	plain, _ := new287ViewAt(t, "notes.go", "alpha beta\n")
	text := helpText(t, plain)
	if !strings.Contains(text, "RichTextEdit Help") {
		t.Fatalf("help did not open on a plain file:\n%s", text)
	}
	if !strings.Contains(text, "Modes and boxes") {
		t.Fatalf("plain file help does not reach the rows after Formatting:\n%s", text)
	}
	for _, label := range []string{"Formatting", "Color picker", "While drawing", "Box selection"} {
		if strings.Contains(text, label) {
			t.Fatalf("plain file help shows %q:\n%s", label, text)
		}
	}
}

func TestEditStyledHelpKeepsStylingRows(t *testing.T) {
	ansi, _ := new287ViewAt(t, "doc.ansi", "alpha beta\n")
	text := helpText(t, ansi)
	for _, label := range []string{"Formatting", "Color picker", "Box selection"} {
		if !strings.Contains(text, label) {
			t.Fatalf("styled file help lost %q:\n%s", label, text)
		}
	}
}
