// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"path/filepath"
	"strings"
)

// richFileType selects how a RichTextEdit loads, styles and saves its file.
// The zero value is ansi, the type of a document without a path.
type richFileType int

const (
	// richFileANSI is styled text saved as SGR (.ansi, .ans).
	richFileANSI richFileType = iota
	// richFileTUI is styled text saved as bracket markup (.tui).
	richFileTUI
	// richFileMarkdown is text with the Markdown subset (.md, .markdown, .txt,
	// unknown extensions). Lines render with the subset and save back byte for
	// byte unless edited.
	richFileMarkdown
	// richFilePlain is text with no rendering and no styling (code and data files).
	richFilePlain
)

// richFileFormat is the line-ending state of a text file: CRLF or LF, and
// whether the file ends with a line break.
type richFileFormat struct {
	crlf         bool
	finalNewline bool
}

// richFileTypeForPath classifies path from the spec file_types lists. Names and
// extensions match case-insensitively. An empty path is ansi, the type of an
// untitled document; an unknown extension or none uses the spec default.
func richFileTypeForPath(path string) richFileType {
	if path == "" {
		return richFileANSI
	}
	defs := SpeccedDefaults.RichTextEdit.FileTypes
	base := filepath.Base(path)
	for _, name := range defs.PlainNames {
		if strings.EqualFold(base, name) {
			return richFilePlain
		}
	}
	ext := filepath.Ext(base)
	for _, group := range []struct {
		kind richFileType
		exts []string
	}{
		{richFileANSI, defs.ANSI},
		{richFileTUI, defs.TUI},
		{richFileMarkdown, defs.Markdown},
		{richFilePlain, defs.Plain},
	} {
		for _, candidate := range group.exts {
			if strings.EqualFold(ext, candidate) {
				return group.kind
			}
		}
	}
	return richFileTypeNamed(defs.Default)
}

// richFileTypeNamed maps a spec file_types name to its type.
func richFileTypeNamed(name string) richFileType {
	switch name {
	case "tui":
		return richFileTUI
	case "markdown":
		return richFileMarkdown
	case "plain":
		return richFilePlain
	}
	return richFileANSI
}

// richDocumentFromText loads a text file as one plain span per line. Escape
// bytes stay literal characters, so the file saves back unchanged. A CRLF file
// is recognised by its first line break; mixed endings are saved in that style.
func richDocumentFromText(input string) (RichDocument, richFileFormat) {
	var format richFileFormat
	if i := strings.IndexByte(input, '\n'); i > 0 && input[i-1] == '\r' {
		format.crlf = true
	}
	parts := strings.Split(input, "\n")
	if len(parts) > 1 && parts[len(parts)-1] == "" {
		format.finalNewline = true
		parts = parts[:len(parts)-1]
	}
	terminated := len(parts) - 1
	if format.finalNewline {
		terminated = len(parts)
	}
	doc := RichDocument{Lines: make([]RichLine, len(parts))}
	for i, part := range parts {
		if format.crlf && i < terminated {
			part = strings.TrimSuffix(part, "\r")
		}
		if part != "" {
			doc.Lines[i].Spans = []RichSpan{{Text: part}}
		}
	}
	return doc, format
}

// richTextFileBytes serializes doc as text: visible characters only, with the
// file's line endings and final-newline state. Styles are not written.
func richTextFileBytes(doc *RichDocument, format richFileFormat) string {
	eol := "\n"
	if format.crlf {
		eol = "\r\n"
	}
	var out strings.Builder
	for i, line := range doc.Lines {
		if i > 0 {
			out.WriteString(eol)
		}
		for _, span := range line.Spans {
			out.WriteString(span.Text)
		}
	}
	if format.finalNewline {
		out.WriteString(eol)
	}
	return out.String()
}

// styledFile reports whether the document may hold and show styles: ansi and tui.
func (e *RichTextEdit) styledFile() bool {
	return e.fileType == richFileANSI || e.fileType == richFileTUI
}

// StyledFile reports whether the file keeps colour and box styling (ansi and
// tui files). Text files show no colour, box or formatting items.
func (e *RichTextEdit) StyledFile() bool { return e.styledFile() }

// saveFormat returns the line-ending state for a save. A document loaded from a
// text file keeps that state; otherwise the spec final_newline setting applies.
func (e *RichTextEdit) saveFormat() richFileFormat {
	if e.fileType == richFileMarkdown || e.fileType == richFilePlain {
		return e.fileFormat
	}
	return richFileFormat{finalNewline: SpeccedDefaults.RichTextEdit.FinalNewline}
}

// markdownFile reports whether the document is a Markdown file.
func (e *RichTextEdit) markdownFile() bool { return e.fileType == richFileMarkdown }

// StyleNotice returns why the last style key or edit was refused in a Markdown
// file, or "" when nothing was refused since the last key.
func (e *RichTextEdit) StyleNotice() string { return e.styleNotice }

// popoverActionVisible reports whether the format popover lists the action at
// index in richPopoverActions. Styled files list every action, Markdown lists
// the text styles and the menu, and plain files list only the menu.
func (e *RichTextEdit) popoverActionVisible(index int) bool {
	if index < 0 || index >= len(richPopoverActions) {
		return false
	}
	switch richPopoverActions[index] {
	case "Hamburger":
		return true
	case "B", "I", "U", "S":
		return e.styledFile() || e.markdownFile()
	}
	return e.styledFile()
}

// popoverVisibleActions returns the listed action indices in bar order.
func (e *RichTextEdit) popoverVisibleActions() []int {
	var visible []int
	for i := range richPopoverActions {
		if e.popoverActionVisible(i) {
			visible = append(visible, i)
		}
	}
	return visible
}

// firstPopoverAction returns the first listed action index, the default focus.
func (e *RichTextEdit) firstPopoverAction() int {
	for i := range richPopoverActions {
		if e.popoverActionVisible(i) {
			return i
		}
	}
	return 0
}

// isStyleKey reports keys that apply a style or enter box drawing: the box
// binding and the text styles.
func (e *RichTextEdit) isStyleKey(key KeyEvent) bool {
	return key.Is(SpeccedDefaults.Editor.HotkeyBoxBinding) || e.isTextStyleKey(key)
}

// isTextStyleKey reports keys that apply a text style: bold, italic, underline,
// and Tab with a selection (italic).
func (e *RichTextEdit) isTextStyleKey(key KeyEvent) bool {
	defs := SpeccedDefaults.RichTextEdit
	switch {
	case key.Is(defs.Bindings["bold"]...), key.Is(defs.Bindings["italic"]...), key.Is(defs.Bindings["underline"]...):
		return true
	case key.Is(defs.Bindings["tab"]...):
		return e.HasSelection
	}
	return false
}

// styleKeyApplies reports whether a style key acts on this file. Styled files
// act on every style key, Markdown files on the text styles only (box and colour
// stay ANSI), and plain files on none.
func (e *RichTextEdit) styleKeyApplies(key KeyEvent) bool {
	switch {
	case e.styledFile():
		return e.isStyleKey(key)
	case e.markdownFile():
		return e.isTextStyleKey(key)
	}
	return false
}
