// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// convertColour is a foreground colour that Markdown cannot keep.
var convertColour = Style{FG: ColorIndex(1)}

func convertDoc(style Style) *RichDocument {
	return &RichDocument{Lines: []RichLine{{Spans: []RichSpan{{Text: "hello", Style: style}}}}}
}

// convertPickPath opens the save picker and runs its OnSave for path, as Enter
// in the name field does. It returns the error OnSave returned.
func convertPickPath(t *testing.T, edit *RichTextEdit, path string) error {
	t.Helper()
	if err := edit.openSavePicker(); err != nil {
		t.Fatalf("open save picker: %v", err)
	}
	if edit.savePicker == nil || edit.savePopup == nil {
		t.Fatal("save picker did not open")
	}
	return edit.savePicker.options.OnSave(path)
}

// convertPress moves the prompt selection to label and presses Enter.
func convertPress(t *testing.T, edit *RichTextEdit, label string) {
	t.Helper()
	if edit.convert == nil {
		t.Fatalf("no save prompt open to press %q", label)
	}
	index := -1
	for i, button := range edit.convert.dialog.Buttons {
		if button == label {
			index = i
		}
	}
	if index < 0 {
		t.Fatalf("prompt buttons = %q, want %q", edit.convert.dialog.Buttons, label)
	}
	for i := 0; i < index; i++ {
		edit.ConsumeKey(KeyEvent{Key: "right"})
	}
	edit.ConsumeKey(KeyEvent{Key: "enter"})
}

func convertButtons(edit *RichTextEdit) []string {
	if edit.convert == nil {
		return nil
	}
	return edit.convert.dialog.Buttons
}

func TestRichTextEditConvertPromptFollowsStyleLoss(t *testing.T) {
	cases := []struct {
		name     string
		fileType richFileType
		style    Style
		path     string
		prompt   bool
	}{
		{"colour to markdown", richFileANSI, convertColour, "notes.md", true},
		{"bold to markdown fits", richFileANSI, Style{Bold: true}, "notes.md", false},
		{"bold to plain", richFileANSI, Style{Bold: true}, "main.go", true},
		{"colour to plain", richFileTUI, convertColour, "main.go", true},
		{"unstyled to plain", richFileANSI, Style{}, "main.go", false},
		{"colour to ansi", richFileTUI, convertColour, "copy.ansi", false},
		{"colour to tui", richFileANSI, convertColour, "copy.tui", false},
		{"markdown bold to ansi", richFileMarkdown, Style{Bold: true}, "copy.ansi", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			edit := NewRichTextEdit(convertDoc(tc.style))
			edit.fileType = tc.fileType
			path := filepath.Join(dir, tc.path)
			if err := convertPickPath(t, edit, path); err != nil {
				t.Fatalf("pick %s: %v", tc.path, err)
			}
			_, statErr := os.Stat(path)
			if tc.prompt {
				if edit.convert == nil {
					t.Fatal("save did not ask before dropping styles")
				}
				if statErr == nil {
					t.Fatal("file was written before the prompt was answered")
				}
				return
			}
			if edit.convert != nil {
				t.Fatalf("unexpected prompt with buttons %q", convertButtons(edit))
			}
			if statErr != nil {
				t.Fatalf("file not written without a prompt: %v", statErr)
			}
		})
	}
}

func TestRichTextEditConvertMarkdownOptionOnlyWhenStylesFit(t *testing.T) {
	bold := &RichDocument{Lines: []RichLine{{Spans: []RichSpan{{Text: "hello", Style: Style{Bold: true}}}}}}
	coloured := convertDoc(convertColour)
	cases := []struct {
		name     string
		doc      *RichDocument
		path     string
		buttons  []string
		omitNote bool
	}{
		{"colour to plain omits markdown", coloured, "main.go", []string{"Cancel", "Keep ANSI", "Keep TUI", "Clear styles and save"}, true},
		{"colour to markdown omits markdown", coloured, "notes.md", []string{"Cancel", "Keep ANSI", "Keep TUI", "Clear styles and save"}, true},
		{"bold to plain keeps markdown", bold, "main.go", []string{"Cancel", "Keep Markdown", "Keep ANSI", "Keep TUI", "Clear styles and save"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			edit := NewRichTextEdit(tc.doc)
			if err := convertPickPath(t, edit, filepath.Join(t.TempDir(), tc.path)); err != nil {
				t.Fatalf("pick: %v", err)
			}
			if edit.convert == nil {
				t.Fatal("no prompt")
			}
			if !reflect.DeepEqual(convertButtons(edit), tc.buttons) {
				t.Fatalf("buttons = %q, want %q", convertButtons(edit), tc.buttons)
			}
			if got := strings.Contains(edit.convert.dialog.Body, "Markdown keeps only"); got != tc.omitNote {
				t.Fatalf("body explains omitted Markdown = %v, want %v: %q", got, tc.omitNote, edit.convert.dialog.Body)
			}
		})
	}
}

func TestRichTextEditConvertKeepFixesExtension(t *testing.T) {
	dir := t.TempDir()

	edit := NewRichTextEdit(convertDoc(convertColour))
	if err := convertPickPath(t, edit, filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatal(err)
	}
	convertPress(t, edit, "Keep ANSI")
	data, err := os.ReadFile(filepath.Join(dir, "notes.ansi"))
	if err != nil {
		t.Fatalf("Keep ANSI did not write notes.ansi: %v", err)
	}
	if want := edit.Document.ToANSI() + "\n"; string(data) != want {
		t.Fatalf("notes.ansi = %q, want %q", data, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err == nil {
		t.Fatal("Keep ANSI wrote the picked name too")
	}
	if edit.FilePath != filepath.Join(dir, "notes.ansi") || edit.convert != nil {
		t.Fatalf("after Keep ANSI: path %q, prompt open %v", edit.FilePath, edit.convert != nil)
	}

	edit = NewRichTextEdit(convertDoc(convertColour))
	if err := convertPickPath(t, edit, filepath.Join(dir, "Makefile")); err != nil {
		t.Fatal(err)
	}
	convertPress(t, edit, "Keep TUI")
	data, err = os.ReadFile(filepath.Join(dir, "Makefile.tui"))
	if err != nil {
		t.Fatalf("Keep TUI did not write Makefile.tui: %v", err)
	}
	if want := edit.Document.ToMarkup(); string(data) != want {
		t.Fatalf("Makefile.tui = %q, want %q", data, want)
	}

	edit = NewRichTextEdit(convertDoc(Style{Bold: true}))
	if err := convertPickPath(t, edit, filepath.Join(dir, "main.go")); err != nil {
		t.Fatal(err)
	}
	convertPress(t, edit, "Keep Markdown")
	data, err = os.ReadFile(filepath.Join(dir, "main.md"))
	if err != nil {
		t.Fatalf("Keep Markdown did not write main.md: %v", err)
	}
	if !strings.Contains(string(data), "**hello**") {
		t.Fatalf("main.md = %q, want the bold span in Markdown", data)
	}
}

func TestRichTextEditConvertCancelLeavesFileUntouched(t *testing.T) {
	for _, press := range []string{"esc", "enter"} {
		t.Run(press, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "notes.txt")
			if err := os.WriteFile(path, []byte("original\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			edit := NewRichTextEdit(convertDoc(convertColour))
			if err := convertPickPath(t, edit, path); err != nil {
				t.Fatal(err)
			}
			if press == "esc" {
				edit.ConsumeKey(KeyEvent{Key: "esc"})
			} else {
				// Cancel is the first button, so Enter on the default selection cancels.
				edit.ConsumeKey(KeyEvent{Key: "enter"})
			}
			if edit.convert != nil {
				t.Fatal("cancel left the prompt open")
			}
			if edit.savePicker == nil || edit.savePicker.FileName() != "notes.txt" {
				t.Fatalf("cancel did not return to the save picker with the typed name")
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != "original\n" {
				t.Fatalf("cancel changed notes.txt: %q, %v", data, err)
			}
			if edit.FilePath != "" || edit.fileType != richFileANSI {
				t.Fatalf("cancel changed the document: path %q type %v", edit.FilePath, edit.fileType)
			}
		})
	}
}

func TestRichTextEditConvertOverwriteAsksFirst(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "notes.ansi")
	if err := os.WriteFile(existing, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	edit := NewRichTextEdit(convertDoc(convertColour))
	if err := convertPickPath(t, edit, filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatal(err)
	}
	convertPress(t, edit, "Keep ANSI")
	if edit.convert == nil {
		t.Fatal("Keep ANSI over an existing notes.ansi did not ask to overwrite")
	}
	if want := []string{"Cancel", "Overwrite"}; !reflect.DeepEqual(convertButtons(edit), want) {
		t.Fatalf("overwrite buttons = %q, want %q", convertButtons(edit), want)
	}
	edit.ConsumeKey(KeyEvent{Key: "enter"})
	if data, _ := os.ReadFile(existing); string(data) != "old\n" {
		t.Fatalf("declined overwrite changed notes.ansi: %q", data)
	}
	if edit.savePicker == nil {
		t.Fatal("declined overwrite did not return to the save picker")
	}

	if err := convertPickPath(t, edit, filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatal(err)
	}
	convertPress(t, edit, "Keep ANSI")
	convertPress(t, edit, "Overwrite")
	data, err := os.ReadFile(existing)
	if err != nil {
		t.Fatal(err)
	}
	if want := edit.Document.ToANSI() + "\n"; string(data) != want {
		t.Fatalf("confirmed overwrite wrote %q, want %q", data, want)
	}
}

func TestRichTextEditConvertPickedPathWritesWithoutAsking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.md")
	if err := os.WriteFile(path, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	edit := NewRichTextEdit(convertDoc(convertColour))
	if err := convertPickPath(t, edit, path); err != nil {
		t.Fatal(err)
	}
	convertPress(t, edit, "Clear styles and save")
	if edit.convert != nil {
		t.Fatal("writing the picked path asked for an overwrite")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello\n" {
		t.Fatalf("saved %q, want plain text", data)
	}
	if edit.IsModified() {
		t.Fatal("saved document differs from the file")
	}
	edit.ConsumeKey(KeyEvent{Key: "ctrl-z"})
	if got := edit.Document.Lines[0].Spans[0].Style; got != convertColour {
		t.Fatalf("undo did not restore the cleared style: %+v", got)
	}
	if !edit.IsModified() {
		t.Fatal("undo of clear styles should leave the document modified")
	}
}

func TestRichTextEditConvertKeysAndMouse(t *testing.T) {
	dir := t.TempDir()
	draw := func(edit *RichTextEdit) *Canvas {
		c := NewCanvas(80, 24)
		edit.Draw(c, Rect{W: 80, H: 24})
		return c
	}

	edit := NewRichTextEdit(convertDoc(convertColour))
	if err := convertPickPath(t, edit, filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatal(err)
	}
	draw(edit)
	if !edit.ModalOpen() {
		t.Fatal("open prompt does not capture input")
	}
	if got := edit.convert.dialog.SelectedButton(); got != "Cancel" {
		t.Fatalf("default selection = %q, want Cancel", got)
	}
	if res := edit.ConsumeKey(KeyEvent{Key: "tab"}); res.Consumed {
		t.Fatal("Tab was consumed by the prompt")
	}
	if edit.convert == nil || edit.convert.dialog.SelectedButton() != "Cancel" {
		t.Fatal("Tab changed the prompt")
	}
	edit.ConsumeKey(KeyEvent{Key: "right"})
	if got := edit.convert.dialog.SelectedButton(); got != "Keep ANSI" {
		t.Fatalf("right selected %q, want Keep ANSI", got)
	}
	edit.ConsumeKey(KeyEvent{Key: "left"})
	if got := edit.convert.dialog.SelectedButton(); got != "Cancel" {
		t.Fatalf("left selected %q, want Cancel", got)
	}
	if edit.IsModified() {
		t.Fatal("keys inside the prompt reached the document")
	}
	edit.ConsumeKey(KeyEvent{Key: "esc"})
	if edit.convert != nil {
		t.Fatal("Esc did not close the prompt")
	}

	// A press outside the prompt cancels it, as Dialog does for its Cancel button.
	if err := convertPickPath(t, edit, filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatal(err)
	}
	draw(edit)
	edit.ConsumeMouse(MouseEvent{Action: MousePress, Button: MouseLeft, X: 0, Y: 0})
	if edit.convert != nil || edit.savePicker == nil {
		t.Fatal("outside press did not cancel the prompt")
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.ansi")); err == nil {
		t.Fatal("outside press wrote a file")
	}

	// A click on a button chooses it: Keep ANSI writes notes.ansi.
	if err := convertPickPath(t, edit, filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatal(err)
	}
	c := draw(edit)
	x, y, ok := convertLabelAt(c, "Keep ANSI")
	if !ok {
		t.Fatal("Keep ANSI button not drawn in an 80x24 editor")
	}
	edit.ConsumeMouse(MouseEvent{Action: MousePress, Button: MouseLeft, X: x + 1, Y: y})
	if edit.convert != nil {
		t.Fatal("click on Keep ANSI left the prompt open")
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.ansi")); err != nil {
		t.Fatalf("click on Keep ANSI did not write notes.ansi: %v", err)
	}
}

// convertLabelAt finds label in the canvas and returns its first cell.
func convertLabelAt(c *Canvas, label string) (int, int, bool) {
	runes := []rune(label)
	for y := 0; y < c.Rows(); y++ {
		for x := 0; x+len(runes) <= c.Cols(); x++ {
			match := true
			for i, r := range runes {
				if c.Get(x+i, y).Text != string(r) {
					match = false
					break
				}
			}
			if match {
				return x, y, true
			}
		}
	}
	return 0, 0, false
}

func TestRichTextEditConvertButtonsFitEightyColumns(t *testing.T) {
	edit := NewRichTextEdit(convertDoc(Style{Bold: true}))
	if err := convertPickPath(t, edit, filepath.Join(t.TempDir(), "main.go")); err != nil {
		t.Fatal(err)
	}
	c := NewCanvas(80, 24)
	edit.Draw(c, Rect{W: 80, H: 24})
	for _, label := range []string{"Cancel", "Keep Markdown", "Keep ANSI", "Keep TUI", "Clear styles and save"} {
		if _, _, ok := convertLabelAt(c, label); !ok {
			t.Fatalf("button %q is clipped in an 80-column editor", label)
		}
	}
}

func TestRichTextEditSaveOnExistingFileNeverPrompts(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "notes.md")
	edit := NewRichTextEdit(convertDoc(convertColour))
	edit.FilePath = md
	edit.fileType = richFileMarkdown
	if err := edit.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if edit.convert != nil {
		t.Fatal("Save on an existing Markdown file asked a question")
	}
	if edit.fileType != richFileMarkdown {
		t.Fatalf("Save changed the file type to %v", edit.fileType)
	}

	ansi := filepath.Join(dir, "art.ansi")
	edit = NewRichTextEdit(convertDoc(convertColour))
	edit.FilePath = ansi
	if err := edit.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if edit.convert != nil || edit.fileType != richFileANSI {
		t.Fatalf("Save on an ANSI file: prompt %v, type %v", edit.convert != nil, edit.fileType)
	}
}

func TestRichTextEditMarkdownToANSIKeepsEscapeBytes(t *testing.T) {
	dir := t.TempDir()
	const line = "\x1b[31mred\x1b[0m"
	md := filepath.Join(dir, "damaged.md")
	if err := os.WriteFile(md, []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	edit, err := NewRichTextEditFromFile(md)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "damaged.ansi")
	if err := convertPickPath(t, edit, out); err != nil {
		t.Fatal(err)
	}
	if edit.convert != nil {
		t.Fatal("Markdown to ANSI asked a question")
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != line+"\n" {
		t.Fatalf("damaged.ansi = %q, want the Markdown text bytes verbatim", data)
	}
}
