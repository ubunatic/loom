// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// mdOpenEdit writes content to a file called name and opens it as an editor
// with the file bar and popover off.
func mdOpenEdit(t *testing.T, name, content string) *RichTextEdit {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	edit, err := NewRichTextEditFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	edit.ShowFileBar, edit.ShowPopover = false, false
	return edit
}

// mdSaved saves edit to its own path and returns the bytes written.
func mdSaved(t *testing.T, edit *RichTextEdit) string {
	t.Helper()
	if err := edit.SaveAs(edit.FilePath); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(edit.FilePath)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func mdSelect(edit *RichTextEdit, from, to RichPosition) {
	edit.SelectionFrom, edit.SelectionTo, edit.HasSelection = from, to, true
}

func TestRichTextEditMarkdownStyleKeysStyleSelection(t *testing.T) {
	defs := SpeccedDefaults.RichTextEdit
	cases := []struct {
		name, key, want string
	}{
		{"bold", defs.Bindings["bold"][0], "**hello**\n"},
		{"italic", defs.Bindings["italic"][0], "*hello*\n"},
		{"underline", defs.Bindings["underline"][0], "<ins>hello</ins>\n"},
		{"tab-italic", defs.Bindings["tab"][0], "*hello*\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			edit := mdOpenEdit(t, "notes.md", "hello\n")
			mdSelect(edit, RichPosition{}, RichPosition{Offset: 5})
			edit.ConsumeKey(KeyEvent{Key: tc.key})
			if got := mdSaved(t, edit); got != tc.want {
				t.Fatalf("%s on markdown saved %q, want %q", tc.key, got, tc.want)
			}
		})
	}
}

func TestRichTextEditMarkdownBoxKeyDoesNothing(t *testing.T) {
	edit := mdOpenEdit(t, "notes.md", "hello\n")
	mdSelect(edit, RichPosition{}, RichPosition{Offset: 5})
	if result := edit.ConsumeKey(KeyEvent{Key: SpeccedDefaults.Editor.HotkeyBoxBinding}); result.Consumed {
		t.Fatal("box key was consumed on a markdown file, want Ignored")
	}
	if edit.BoxMode || edit.IsModified() {
		t.Fatalf("box key changed a markdown file: box %v, modified %v", edit.BoxMode, edit.IsModified())
	}
}

// Italic on " b" would save as "a* b*", which reads back as literal asterisks.
func TestRichTextEditMarkdownRefusesStyleThatWouldNotReadBack(t *testing.T) {
	edit := mdOpenEdit(t, "notes.md", "a b\n")
	mdSelect(edit, RichPosition{Offset: 1}, RichPosition{Offset: 3})
	edit.ConsumeKey(KeyEvent{Key: SpeccedDefaults.RichTextEdit.Bindings["italic"][0]})
	if edit.StyleNotice() == "" {
		t.Fatal("refused style showed no notice")
	}
	if edit.IsModified() || edit.Document.ToPlainText() != "a b" {
		t.Fatalf("refused style changed the document: text %q, modified %v", edit.Document.ToPlainText(), edit.IsModified())
	}
}

func TestRichTextEditMarkdownRefusesStyleInFencedBlock(t *testing.T) {
	edit := mdOpenEdit(t, "notes.md", "```\nabc\n```\n")
	mdSelect(edit, RichPosition{Line: 1}, RichPosition{Line: 1, Offset: 3})
	edit.ConsumeKey(KeyEvent{Key: SpeccedDefaults.RichTextEdit.Bindings["italic"][0]})
	if edit.StyleNotice() == "" || edit.IsModified() {
		t.Fatalf("style inside a fenced block: notice %q, modified %v", edit.StyleNotice(), edit.IsModified())
	}
}

func TestRichTextEditMarkdownTypingThatBreaksStyleIsRefused(t *testing.T) {
	edit := mdOpenEdit(t, "notes.md", "*a*\n")
	edit.Cursor = RichPosition{Offset: 1}
	edit.ConsumeKey(KeyEvent{Text: " "})
	if edit.Document.ToPlainText() != "a" || edit.StyleNotice() == "" {
		t.Fatalf("typed space inside italic: text %q, notice %q, want unchanged text and a notice", edit.Document.ToPlainText(), edit.StyleNotice())
	}
}

func TestRichTextEditMarkdownActiveStyleNeedsSelection(t *testing.T) {
	edit := mdOpenEdit(t, "notes.md", "a b\n")
	edit.Cursor = RichPosition{Offset: 1}
	edit.ConsumeKey(KeyEvent{Key: SpeccedDefaults.RichTextEdit.Bindings["bold"][0]})
	if edit.ActiveStyle.Bold || edit.StyleNotice() == "" {
		t.Fatalf("bold without a selection: active bold %v, notice %q", edit.ActiveStyle.Bold, edit.StyleNotice())
	}
}

func popoverLabels(edit *RichTextEdit) string {
	var labels []string
	for _, i := range edit.popoverVisibleActions() {
		labels = append(labels, richPopoverActions[i])
	}
	return strings.Join(labels, ",")
}

func TestRichTextEditMarkdownPopoverListsStyleActions(t *testing.T) {
	edit := mdOpenEdit(t, "notes.md", "a\n")
	if got, want := popoverLabels(edit), "B,I,U,S,Hamburger"; got != want {
		t.Fatalf("markdown popover actions %q, want %q", got, want)
	}
}

func TestRichTextEditMarkdownHelpKeepsFormattingOnly(t *testing.T) {
	styling := SpeccedDefaults.RichTextEdit.FileTypes.StylingHelpTitle
	box := SpeccedDefaults.Editor.HotkeyBoxBinding
	sections := markdownHelpSections(richTextEditHelpSections(nil))
	var sawFormatting, sawBold bool
	for _, section := range sections {
		for _, entry := range section.Entries {
			if slices.Contains(entry.Keys, box) {
				t.Fatalf("markdown help lists the box key in section %q", section.Title)
			}
		}
		if section.Title == styling {
			sawFormatting = true
			for _, entry := range section.Entries {
				sawBold = sawBold || slices.Contains(entry.Keys, SpeccedDefaults.RichTextEdit.Bindings["bold"][0])
			}
		}
	}
	if !sawFormatting || !sawBold {
		t.Fatalf("markdown help lost the formatting rows: section %v, bold %v", sawFormatting, sawBold)
	}
}

// A styled line whose markup opens a fence would load as code, so it cannot read
// back; a plain line that opens a fence is saved verbatim and is allowed.
func TestMarkdownDocumentReadsBackRefusesFenceOpener(t *testing.T) {
	styled := []RichLine{{Spans: []RichSpan{{Text: "```"}, {Text: "x", Style: Style{Bold: true}}}}}
	if markdownDocumentReadsBack(styled) {
		t.Fatal("styled fence opener reads back, want refused")
	}
	plain := []RichLine{{Spans: []RichSpan{{Text: "```x"}}}}
	if !markdownDocumentReadsBack(plain) {
		t.Fatal("plain fence opener refused, want saved verbatim")
	}
}

// Plain files keep the M1 behaviour: no style keys, only the menu in the popover.
func TestRichTextEditPlainFileIgnoresStyleKeys(t *testing.T) {
	edit := mdOpenEdit(t, "notes.go", "hello\n")
	mdSelect(edit, RichPosition{}, RichPosition{Offset: 5})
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
			t.Fatalf("key %q was consumed in a plain file, want Ignored", key)
		}
	}
	if edit.IsModified() || edit.BoxMode || edit.Document.ToPlainText() != "hello" {
		t.Fatalf("style keys changed a plain file: text %q, modified %v, box %v", edit.Document.ToPlainText(), edit.IsModified(), edit.BoxMode)
	}
	if got := popoverLabels(edit); got != "Hamburger" {
		t.Fatalf("plain popover actions %q, want only the menu", got)
	}
}
