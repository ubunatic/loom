// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRichTextEditTextFilesKeepEscapeBytesUnchanged(t *testing.T) {
	const content = "a\x1b[1mb\x1b[0m\n"
	for _, name := range []string{"notes.md", "data.yaml", "Makefile"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), name)
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			edit, err := NewRichTextEditFromFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := edit.Document.ToPlainText(), "a\x1b[1mb\x1b[0m"; got != want {
				t.Fatalf("loaded text = %q, want escape bytes kept as text %q", got, want)
			}
			if err := edit.Save(); err != nil {
				t.Fatal(err)
			}
			if data, _ := os.ReadFile(path); string(data) != content {
				t.Fatalf("saved %q, want unchanged %q", data, content)
			}
		})
	}
}

func TestRichTextEditTextFilesKeepLineEndingsAndFinalNewline(t *testing.T) {
	tests := []struct {
		name, content string
	}{
		{name: "config.toml", content: "a\r\nb\r\n"},
		{name: "notes.txt", content: "a\nb"},
		{name: "main.go", content: "package x\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tt.name)
			if err := os.WriteFile(path, []byte(tt.content), 0o644); err != nil {
				t.Fatal(err)
			}
			edit, err := NewRichTextEditFromFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := edit.SaveAs(path); err != nil {
				t.Fatal(err)
			}
			if data, _ := os.ReadFile(path); string(data) != tt.content {
				t.Fatalf("saved %q, want unchanged %q", data, tt.content)
			}
		})
	}
}

// Markdown saves its subset as markup and drops colour, which Markdown cannot hold.
func TestRichTextEditSaveAsMarkdownWritesMarkupNotColour(t *testing.T) {
	doc := &RichDocument{Lines: []RichLine{{Spans: []RichSpan{{Text: "hi", Style: Style{Bold: true, FG: ColorIndex(1)}}}}}}
	for _, name := range []string{"out.md", "out.rtf"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), name)
			edit := NewRichTextEdit(doc)
			if err := edit.SaveAs(path); err != nil {
				t.Fatal(err)
			}
			if data, _ := os.ReadFile(path); string(data) != "**hi**\n" {
				t.Fatalf("saved %q, want markup %q", data, "**hi**\n")
			}
		})
	}
}

// Plain files save visible text only: no markers, no colour.
func TestRichTextEditSaveAsPlainWritesNoStyles(t *testing.T) {
	doc := &RichDocument{Lines: []RichLine{{Spans: []RichSpan{{Text: "hi", Style: Style{Bold: true, FG: ColorIndex(1)}}}}}}
	for _, name := range []string{"out.go", "out.yaml"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), name)
			edit := NewRichTextEdit(doc)
			if err := edit.SaveAs(path); err != nil {
				t.Fatal(err)
			}
			if data, _ := os.ReadFile(path); string(data) != "hi\n" {
				t.Fatalf("saved %q, want plain text %q", data, "hi\n")
			}
		})
	}
}

func TestRichTextEditTextFilesIgnoreStyleKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.md")
	if err := os.WriteFile(path, []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	edit, err := NewRichTextEditFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	edit.ShowFileBar, edit.ShowPopover = false, false
	edit.SelectionFrom, edit.SelectionTo, edit.HasSelection = RichPosition{}, RichPosition{Offset: 5}, true
	defs := SpeccedDefaults.RichTextEdit
	keys := []string{
		defs.Bindings["bold"][0],
		defs.Bindings["italic"][0],
		defs.Bindings["underline"][0],
		defs.Bindings["tab"][0],
		SpeccedDefaults.Editor.HotkeyBoxBinding,
	}
	for _, key := range keys {
		if result := edit.ConsumeKey(KeyEvent{Key: key}); result.Consumed {
			t.Fatalf("key %q was consumed in a text file, want Ignored", key)
		}
	}
	if edit.IsModified() || edit.BoxMode || edit.Document.ToPlainText() != "hello" {
		t.Fatalf("style keys changed a text file: text %q, modified %v, box %v", edit.Document.ToPlainText(), edit.IsModified(), edit.BoxMode)
	}
}

func richPopoverLabelsOf(edit *RichTextEdit) []string {
	var labels []string
	for _, button := range edit.popoverButtons {
		labels = append(labels, button.label)
	}
	return labels
}

func TestRichTextEditTextFilesMenuShowsOnlyHamburger(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.md")
	if err := os.WriteFile(path, []byte("one\ntwo\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	textEdit, err := NewRichTextEditFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	selectLineTwo := func(edit *RichTextEdit) {
		edit.popoverExplicit = true
		edit.SelectionFrom, edit.SelectionTo, edit.HasSelection = RichPosition{Line: 2}, RichPosition{Line: 2, Offset: 3}, true
	}
	selectLineTwo(textEdit)
	canvas := NewCanvas(60, 6)
	textEdit.Draw(canvas, canvas.Bounds())
	defs := SpeccedDefaults.RichTextEdit
	if got, want := richPopoverLabelsOf(textEdit), []string{defs.PopoverHamburgerLabel}; !reflect.DeepEqual(got, want) {
		t.Fatalf("text file menu labels = %q, want only %q", got, want)
	}

	styledEdit := NewRichTextEdit(&RichDocument{Lines: []RichLine{{Spans: []RichSpan{{Text: "one"}}}, {Spans: []RichSpan{{Text: "two"}}}, {Spans: []RichSpan{{Text: "three"}}}}})
	selectLineTwo(styledEdit)
	styledEdit.Draw(canvas, canvas.Bounds())
	if got := richPopoverLabelsOf(styledEdit); len(got) != len(defs.PopoverLabels)+1 || got[0] != defs.PopoverLabels[0] {
		t.Fatalf("ansi menu labels = %q, want all %d items starting with %q", got, len(defs.PopoverLabels)+1, defs.PopoverLabels[0])
	}
}
