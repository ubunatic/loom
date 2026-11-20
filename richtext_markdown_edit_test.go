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

// mdReload opens the file at path and returns its rendering, as mdRender does.
func mdReload(t *testing.T, path string) string {
	t.Helper()
	edit, err := NewRichTextEditFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return mdRender(edit.Document.Lines)
}

// mdRender shows every line with mdShow, one line per row.
func mdRender(lines []RichLine) string {
	rows := make([]string, len(lines))
	for i, line := range lines {
		rows[i] = mdShow(line.Spans)
	}
	return strings.Join(rows, "\n")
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

// Italic on " b" would save as "a *b*" with the space outside the marker, so the
// style action is refused: it would not read back with the same styles.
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

// Typing is never refused: a space typed after an italic word saves outside the
// marker, so the file reads back with the space plain.
func TestRichTextEditMarkdownTypingSpaceAfterItalicSaves(t *testing.T) {
	edit := mdOpenEdit(t, "notes.md", "*a*\n")
	edit.Cursor = RichPosition{Offset: 1}
	edit.ConsumeKey(KeyEvent{Text: " "})
	if edit.StyleNotice() != "" || edit.Document.ToPlainText() != "a " {
		t.Fatalf("typed space: text %q, notice %q, want text \"a \" and no notice", edit.Document.ToPlainText(), edit.StyleNotice())
	}
	if got := mdSaved(t, edit); got != "*a* \n" {
		t.Fatalf("saved %q, want %q", got, "*a* \n")
	}
	if got := mdReload(t, edit.FilePath); got != "{I|a}{| }" {
		t.Fatalf("reloaded %s, want the italic word and a plain space", got)
	}
}

// A letter typed after the space joins the italic run, so the saved line keeps
// one run and reloads to the rendering on screen.
func TestRichTextEditMarkdownTypingSpaceThenLetterKeepsItalic(t *testing.T) {
	edit := mdOpenEdit(t, "notes.md", "*a*\n")
	edit.Cursor = RichPosition{Offset: 1}
	edit.ConsumeKey(KeyEvent{Text: " "})
	edit.ConsumeKey(KeyEvent{Text: "b"})
	want := mdRender(edit.Document.Lines)
	if got := mdSaved(t, edit); got != "*a b*\n" {
		t.Fatalf("saved %q, want %q", got, "*a b*\n")
	}
	if got := mdReload(t, edit.FilePath); got != want {
		t.Fatalf("reloaded %s, want the screen rendering %s", got, want)
	}
}

// Enter inside a bold word styles both halves, and each half saves with markers.
func TestRichTextEditMarkdownEnterInBoldWordStylesBothHalves(t *testing.T) {
	edit := mdOpenEdit(t, "notes.md", "**abcd**\n")
	edit.Cursor = RichPosition{Offset: 2}
	edit.ConsumeKey(KeyEvent{Key: SpeccedDefaults.RichTextEdit.Bindings["newline"][0]})
	want := mdRender(edit.Document.Lines)
	if got := mdSaved(t, edit); got != "**ab**\n**cd**\n" {
		t.Fatalf("saved %q, want both halves in bold", got)
	}
	if got := mdReload(t, edit.FilePath); got != want {
		t.Fatalf("reloaded %s, want %s", got, want)
	}
}

// Backspace right before a closing marker deletes the last letter; the space left
// at the end of the italic run moves outside its marker.
func TestRichTextEditMarkdownBackspaceBeforeClosingMarkerSaves(t *testing.T) {
	edit := mdOpenEdit(t, "notes.md", "*a b*\n")
	edit.Cursor = RichPosition{Offset: 3}
	edit.ConsumeKey(KeyEvent{Key: SpeccedDefaults.RichTextEdit.Bindings["delete_before"][0]})
	if edit.Document.ToPlainText() != "a " {
		t.Fatalf("backspace text %q, want \"a \"", edit.Document.ToPlainText())
	}
	if got := mdSaved(t, edit); got != "*a* \n" {
		t.Fatalf("saved %q, want %q", got, "*a* \n")
	}
	if got := mdReload(t, edit.FilePath); got != "{I|a}{| }" {
		t.Fatalf("reloaded %s, want the italic word and a plain space", got)
	}
}

// Pasted stars inside a bold word are text: they are escaped and read back as text.
func TestRichTextEditMarkdownPasteStarsInsideBoldIsText(t *testing.T) {
	edit := mdOpenEdit(t, "notes.md", "**ab**\n")
	edit.Cursor = RichPosition{Offset: 1}
	edit.clipboard = []RichLine{{Spans: []RichSpan{{Text: "**", Style: Style{Bold: true}}}}}
	edit.ConsumeKey(KeyEvent{Key: SpeccedDefaults.RichTextEdit.Bindings["paste"][0]})
	if got := mdSaved(t, edit); got != "**a\\*\\*b**\n" {
		t.Fatalf("saved %q, want escaped stars inside bold", got)
	}
	if got := mdReload(t, edit.FilePath); got != "{B|a**b}" {
		t.Fatalf("reloaded %s, want the stars as bold text", got)
	}
}

// Style keys with no selection set the typing style, as in ansi files. Typed
// text takes it and saves with canonical markers.
func TestRichTextEditMarkdownActiveStyleTypesBold(t *testing.T) {
	edit := mdOpenEdit(t, "notes.md", "a  b\n")
	edit.Cursor = RichPosition{Offset: 2}
	edit.ConsumeKey(KeyEvent{Key: SpeccedDefaults.RichTextEdit.Bindings["bold"][0]})
	if !edit.ActiveStyle.Bold || edit.StyleNotice() != "" {
		t.Fatalf("bold without a selection: active bold %v, notice %q", edit.ActiveStyle.Bold, edit.StyleNotice())
	}
	edit.ConsumeKey(KeyEvent{Text: "X"})
	if got := mdSaved(t, edit); got != "a **X** b\n" {
		t.Fatalf("saved %q, want %q", got, "a **X** b\n")
	}
}

// Typed text in a fenced block keeps its text but not its markers: a fence
// reads its contents as code, so markup there would change the file.
func TestRichTextEditMarkdownTypedStyleInFenceSavesPlain(t *testing.T) {
	edit := mdOpenEdit(t, "notes.md", "```\nabc\n```\n")
	edit.Cursor = RichPosition{Line: 1, Offset: 3}
	edit.ActiveStyle.Bold, edit.activeStyleSet = true, true
	edit.ConsumeKey(KeyEvent{Text: "X"})
	if got := mdSaved(t, edit); got != "```\nabcX\n```\n" {
		t.Fatalf("saved %q, want the fence text without markers", got)
	}
}

// A style action is checked only on the lines it touches: an unrelated line that
// would not read back does not refuse the bold on line one.
func TestRichTextEditMarkdownStyleCheckIgnoresUntouchedLines(t *testing.T) {
	edit := mdOpenEdit(t, "notes.md", "hello\na b\n")
	edit.Document.Lines[1].Spans = []RichSpan{{Text: "a"}, {Text: " b", Style: Style{Italic: true}}}
	mdSelect(edit, RichPosition{}, RichPosition{Offset: 5})
	edit.ConsumeKey(KeyEvent{Key: SpeccedDefaults.RichTextEdit.Bindings["bold"][0]})
	if edit.StyleNotice() != "" || !edit.IsModified() {
		t.Fatalf("bold on an untouched-line document: notice %q, modified %v", edit.StyleNotice(), edit.IsModified())
	}
	if got := edit.Document.Lines[0].Spans[0]; got.Text != "hello" || !got.Style.Bold {
		t.Fatalf("line one span %+v, want bold hello", got)
	}
}

// The refusal notice keeps the state colour of the file bar's status.
func TestRichTextEditMarkdownNoticeKeepsStateColour(t *testing.T) {
	edit := mdOpenEdit(t, "notes.md", "a b\n")
	edit.ShowFileBar = true
	// A real edit first: a refused style action restores the document, so the
	// state is Modified only because of the typed x.
	edit.Cursor = RichPosition{}
	edit.ConsumeKey(KeyEvent{Text: "x"})
	mdSelect(edit, RichPosition{Offset: 2}, RichPosition{Offset: 4})
	edit.ConsumeKey(KeyEvent{Key: SpeccedDefaults.RichTextEdit.Bindings["italic"][0]})
	if edit.StyleNotice() == "" {
		t.Fatal("refused style showed no notice")
	}
	c := NewCanvas(100, 4)
	edit.Draw(c, c.Bounds())
	row := hintBarRow(c, 3)
	state := DocStateModified.Label()
	idx := strings.Index(row, state)
	if idx < 0 {
		t.Fatalf("state %s missing from file bar: %q", state, row)
	}
	style := c.Get(StringWidth(row[:idx]), 3).Style
	if want := edit.toolbarTheme().ModifiedFG.Color(); style.FG != want {
		t.Fatalf("state %s colour %+v, want %+v while a notice shows", state, style.FG, want)
	}
	if !strings.Contains(row, edit.StyleNotice()) {
		t.Fatalf("notice missing from file bar: %q", row)
	}
}

// A styled line that would open a fence is written with its backticks escaped,
// so it saves as text and reads back with the same styles.
func TestRichTextEditMarkdownStyleEscapesFenceOpener(t *testing.T) {
	edit := mdOpenEdit(t, "notes.md", "```x\n")
	mdSelect(edit, RichPosition{Offset: 3}, RichPosition{Offset: 4})
	edit.ConsumeKey(KeyEvent{Key: SpeccedDefaults.RichTextEdit.Bindings["bold"][0]})
	if edit.StyleNotice() != "" {
		t.Fatalf("bold in a fence-opening line showed notice %q, want none", edit.StyleNotice())
	}
	if got := mdSaved(t, edit); got != "\\`\\`\\`**x**\n" {
		t.Fatalf("saved %q, want the backticks escaped", got)
	}
	if got := mdReload(t, edit.FilePath); got != "{|```}{B|x}" {
		t.Fatalf("reloaded %s, want the backticks as text and x bold", got)
	}
}

// A plain line that opens a fence is typed and saved verbatim; typing is never refused.
func TestRichTextEditMarkdownTypedPlainFenceOpenerSavesVerbatim(t *testing.T) {
	edit := mdOpenEdit(t, "notes.md", "x\n")
	edit.Cursor = RichPosition{}
	for _, r := range "```" {
		edit.ConsumeKey(KeyEvent{Text: string(r)})
	}
	if edit.StyleNotice() != "" {
		t.Fatalf("typed fence opener showed notice %q, want none", edit.StyleNotice())
	}
	if got := mdSaved(t, edit); got != "```x\n" {
		t.Fatalf("saved %q, want the fence opener verbatim", got)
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
	var sawFormatting, sawPopover bool
	for _, section := range sections {
		for _, entry := range section.Entries {
			if slices.Contains(entry.Keys, box) {
				t.Fatalf("markdown help lists the box key in section %q", section.Title)
			}
			if strings.Contains(entry.Label, "Frame") || strings.Contains(entry.Label, "Link") {
				t.Fatalf("markdown help lists Frame or Link: %q", entry.Label)
			}
			sawPopover = sawPopover || strings.HasPrefix(entry.Label, "Formatting popover")
		}
		sawFormatting = sawFormatting || section.Title == styling
	}
	if !sawFormatting || !sawPopover {
		t.Fatalf("markdown help lost the formatting rows: section %v, popover %v", sawFormatting, sawPopover)
	}
}
