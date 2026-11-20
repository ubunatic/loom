// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

// DocState is the save state of a RichTextEdit document.
type DocState int

const (
	// DocStateUntitled means the document has no file path and no changes.
	DocStateUntitled DocState = iota
	// DocStateSaved means the document matches its file.
	DocStateSaved
	// DocStateModified means the document has unsaved changes.
	DocStateModified
	// DocStateError means the last save failed.
	DocStateError
)

// Label returns the spec-defined display label for the state.
func (s DocState) Label() string {
	defs := SpeccedDefaults.RichTextEdit
	switch s {
	case DocStateSaved:
		return defs.StateSavedLabel
	case DocStateModified:
		return defs.StateModifiedLabel
	case DocStateError:
		return defs.StateErrorLabel
	}
	return defs.StateUntitledLabel
}

// DocState reports the single source of truth for the document's save state.
// A failed save wins over modified; unchanged documents without a path are untitled.
func (e *RichTextEdit) DocState() DocState {
	if e == nil {
		return DocStateUntitled
	}
	switch {
	case e.LastSaveError != nil:
		return DocStateError
	case e.IsModified():
		return DocStateModified
	case e.FilePath == "":
		return DocStateUntitled
	}
	return DocStateSaved
}

// notifyStateChange calls OnStateChange when the state differs from the last
// state reported; the baseline is Untitled until a state was reported.
func (e *RichTextEdit) notifyStateChange() {
	state := e.DocState()
	if state == e.notifiedState {
		return
	}
	e.notifiedState = state
	if e.OnStateChange != nil {
		e.OnStateChange(state)
	}
}

// IsModified reports whether the document has unsaved changes compared to its last saved state.
func (e *RichTextEdit) IsModified() bool {
	if e == nil {
		return false
	}
	e.ensureDocument()
	return !reflect.DeepEqual(e.savedDocument, cloneRichDocumentLines(e.Document))
}

// IsMarkupPath reports whether path names a .tui markup file.
func IsMarkupPath(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".tui")
}

// NewRichTextEditFromFile creates a RichTextEdit populated with content from path.
// The file type follows the path (see spec file_types): .ansi and .ans load as
// ANSI, .tui as bracket markup, and text types (Markdown, plain code and data)
// load as text, so escape bytes stay literal and save back unchanged. A markup
// syntax error is returned with the path, line and column. If path does not
// exist, it initializes an empty document bound to path. It sets FilePath = path
// and ShowFileBar = true. Markup [image] tags show their alt text; use
// NewRichTextEditFromFileWith to render images.
func NewRichTextEditFromFile(path string) (*RichTextEdit, error) {
	return NewRichTextEditFromFileWith(path, MarkupOptions{})
}

// NewRichTextEditFromFileWith is NewRichTextEditFromFile with options for
// parsing a .tui file, such as media.MarkupOptions(path) to render images.
// Saving writes rendered images as styled cells, not as [image] tags.
func NewRichTextEditFromFileWith(path string, opts MarkupOptions) (*RichTextEdit, error) {
	doc := &RichDocument{}
	fileType := richFileTypeForPath(path)
	var format richFileFormat
	var source []markdownSourceLine
	data, err := os.ReadFile(path)
	switch {
	case err == nil && fileType == richFileTUI:
		doc, err = ParseMarkupWith(string(data), opts)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	case err == nil && fileType == richFileMarkdown:
		*doc, format, source = richDocumentFromMarkdown(string(data))
	case err == nil && fileType == richFilePlain:
		*doc, format = richDocumentFromText(string(data))
	case err == nil:
		doc.FromANSI(string(data))
	case os.IsNotExist(err) && SpeccedDefaults.RichTextEdit.CreateMissingFile:
		doc.Lines = []RichLine{{}}
		format.finalNewline = SpeccedDefaults.RichTextEdit.FinalNewline
	default:
		return nil, fmt.Errorf("read RichTextEdit file %q: %w", path, err)
	}
	edit := NewRichTextEdit(doc)
	edit.FilePath = path
	edit.ShowFileBar = true
	edit.fileType = fileType
	edit.fileFormat = format
	edit.markdownSource = source
	edit.notifiedState = edit.DocState()
	return edit, nil
}

// RequestOpen asks the host to open a file by calling OnOpenRequest.
func (e *RichTextEdit) RequestOpen() {
	if e.OnOpenRequest != nil {
		e.OnOpenRequest()
	}
}

// RequestClose asks to close the document. The host's OnCloseRequest owns the
// unsaved-changes guard; without one the document closes immediately.
func (e *RichTextEdit) RequestClose() {
	if e.OnCloseRequest != nil {
		e.OnCloseRequest()
		return
	}
	e.Close()
}

// Close discards the document and its file association and leaves an empty,
// untitled buffer. It does not ask about unsaved changes; hosts do that first.
func (e *RichTextEdit) Close() {
	e.Document = &RichDocument{Lines: []RichLine{{}}}
	e.FilePath = ""
	e.fileType, e.fileFormat = richFileANSI, richFileFormat{}
	e.markdownSource = nil
	e.LastSaveError = nil
	e.Cursor = RichPosition{}
	e.ClearSelection()
	e.undoStack, e.redoStack = nil, nil
	e.savedDocument = cloneRichDocumentLines(e.Document)
	e.Highlights = nil
	e.notifyStateChange()
}

// Save writes the document to its associated path. If no path is associated,
// it opens a FilePicker in save mode and returns while the user chooses one.
func (e *RichTextEdit) Save() error {
	e.ensureDocument()
	if e.FilePath == "" {
		return e.openSavePicker()
	}
	return e.SaveAs(e.FilePath)
}

// SaveAs serializes the document, writes it to path, and associates path only
// after both serialization and writing succeed. Without SerializeDocument the
// format follows the path type (spec file_types): .tui writes markup, .ansi and
// .ans write SGR, and text types write visible text with no styles, so Save As
// to another type converts the document. A text file drops styles: the save
// picker asks first when the picked name would drop them (a plain-text name
// drops every style; a Markdown name drops any style the subset cannot keep),
// but a direct SaveAs call writes the type's bytes without asking.
func (e *RichTextEdit) SaveAs(path string) error {
	defer e.notifyStateChange()
	if path == "" {
		e.LastSaveError = fmt.Errorf("loom: save document: destination path is empty")
		return e.LastSaveError
	}
	e.ensureDocument()
	e.Document.normalize()
	target := richFileTypeForPath(path)
	format := e.saveFormat()
	var data []byte
	var err error
	var source []markdownSourceLine
	switch {
	case e.SerializeDocument != nil:
		data, err = e.SerializeDocument(e.Document)
		if err != nil {
			e.LastSaveError = fmt.Errorf("loom: serialize rich document: %w", err)
			return e.LastSaveError
		}
	case target == richFileTUI:
		data = []byte(e.Document.ToMarkup())
	case target == richFileANSI:
		text := e.Document.ToANSI()
		if SpeccedDefaults.RichTextEdit.FinalNewline {
			text += "\n"
		}
		data = []byte(text)
	case target == richFileMarkdown:
		text, lines := markdownFileBytes(e.Document, format, e.markdownSource)
		data, source = []byte(text), lines
	default:
		data = []byte(richTextFileBytes(e.Document, format))
	}
	if err := os.WriteFile(path, data, os.FileMode(SpeccedDefaults.RichTextEdit.FileMode)); err != nil {
		e.LastSaveError = fmt.Errorf("loom: write rich document %q: %w", path, err)
		return e.LastSaveError
	}
	e.FilePath = path
	e.fileType, e.fileFormat = target, format
	e.markdownSource = source
	e.LastSaveError = nil
	e.savedDocument = cloneRichDocumentLines(e.Document)
	return nil
}

func cloneRichDocumentLines(doc *RichDocument) []RichLine {
	if doc == nil || len(doc.Lines) == 0 {
		return []RichLine{{}}
	}
	lines := make([]RichLine, len(doc.Lines))
	for i, line := range doc.Lines {
		lines[i].Spans = mergeRichSpans(line.Spans)
		for j := range lines[i].Spans {
			pill := lines[i].Spans[j].PillData
			if pill == nil {
				continue
			}
			copyPill := *pill
			if pill.Metadata != nil {
				copyPill.Metadata = make(map[string]string, len(pill.Metadata))
				for key, value := range pill.Metadata {
					copyPill.Metadata[key] = value
				}
			}
			lines[i].Spans[j].PillData = &copyPill
		}
	}
	return lines
}

// openSavePicker opens the save destination picker for the document. A document
// with a path starts in its directory with its file name; a pathless document
// starts in the working directory with an empty name field that shows the spec
// untitled_file_name as a placeholder, which Enter saves under.
func (e *RichTextEdit) openSavePicker() error {
	if e.FilePath == "" {
		return e.openSavePickerAt(".", "", SpeccedDefaults.RichTextEdit.UntitledFileName)
	}
	return e.openSavePickerAt(filepath.Dir(e.FilePath), filepath.Base(e.FilePath), "")
}

// openSavePickerAt opens the save picker in directory with name seeding its name
// field and placeholder shown while that field is empty.
func (e *RichTextEdit) openSavePickerAt(directory, name, placeholder string) error {
	picker, err := NewFilePicker(directory, FilePickerOptions{
		Mode:            FilePickerSave,
		FileName:        name,
		NamePlaceholder: placeholder,
		OnSave: func(path string) error {
			if e.convertNeeded(path) {
				e.savePicker = nil
				e.savePopup = nil
				e.openConvert(path)
				return nil
			}
			if err := e.SaveAs(path); err != nil {
				return err
			}
			e.savePicker = nil
			e.savePopup = nil
			return nil
		},
		OnCancel: func() {
			e.savePicker = nil
			e.savePopup = nil
		},
	})
	if err != nil {
		return fmt.Errorf("loom: open save destination picker: %w", err)
	}
	e.savePicker = picker
	e.savePopup = NewPopup(SpeccedDefaults.RichTextEdit.SaveTitle, picker)
	e.savePopup.Width = SpeccedDefaults.RichTextEdit.SavePopupMaxWidth
	e.savePopup.Height = SpeccedDefaults.RichTextEdit.SavePopupMaxHeight
	e.savePopup.Style = DefaultMenuStyle().Normal
	e.savePopup.DismissOnOutsideClick = true
	return nil
}
