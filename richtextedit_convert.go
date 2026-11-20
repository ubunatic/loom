// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// richConvert is the Save As question open over the editor (issue 488 M3). It
// appears when the chosen path would drop the document's styles, and again to
// confirm an overwrite. actions maps each button label to its effect. Esc and a
// press outside the dialog act as Cancel.
type richConvert struct {
	dialog  *Dialog
	actions map[string]func()
}

// richConvertChoice is one button of a save question.
type richConvertChoice struct {
	label  string
	action func()
}

// richDocumentStyled reports whether any span carries a style, link or code
// mark that a text file cannot keep.
func richDocumentStyled(doc *RichDocument) bool {
	for _, line := range doc.Lines {
		for _, span := range line.Spans {
			if span.Style != (Style{}) || span.Link != "" || span.Code {
				return true
			}
		}
	}
	return false
}

// richStylesFitMarkdown reports whether every style in doc is one the Markdown
// subset keeps (bold, italic, underline, strike) and the document reads back
// with the same styles. Colour, dim, inverse, links and code do not fit.
func richStylesFitMarkdown(doc *RichDocument) bool {
	for _, line := range doc.Lines {
		for _, span := range line.Spans {
			style := span.Style
			if style.FG != (Color{}) || style.BG != (Color{}) || style.Dim || style.Invert || span.Link != "" || span.Code {
				return false
			}
		}
	}
	return markdownLinesReadBack(doc.Lines, 0, len(doc.Lines)-1)
}

// convertNeeded reports whether saving to path would drop styles: a Markdown
// target needs styles the subset keeps, and a plain target needs no styles at
// all. ANSI and TUI keep every style, so they never ask.
func (e *RichTextEdit) convertNeeded(path string) bool {
	e.ensureDocument()
	switch richFileTypeForPath(path) {
	case richFileMarkdown:
		return richDocumentStyled(e.Document) && !richStylesFitMarkdown(e.Document)
	case richFilePlain:
		return richDocumentStyled(e.Document)
	}
	return false
}

// richPathAs returns path with its extension replaced by the first extension
// the spec lists for kind. A name without an extension gets one.
func richPathAs(path string, kind richFileType) string {
	defs := SpeccedDefaults.RichTextEdit.FileTypes
	ext := defs.ANSI[0]
	switch kind {
	case richFileTUI:
		ext = defs.TUI[0]
	case richFileMarkdown:
		ext = defs.Markdown[0]
	}
	base := filepath.Base(path)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if stem == "" {
		stem = base
	}
	return filepath.Join(filepath.Dir(path), stem+ext)
}

// richPathExists reports whether a file or directory is at path.
func richPathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// openConvert asks how to save the document to picked, whose type would drop
// styles. Cancel is the first button, so Enter on the default selection cancels.
// Markdown is offered only when the styles fit the subset; otherwise the body
// says why.
func (e *RichTextEdit) openConvert(picked string) {
	defs := SpeccedDefaults.RichTextEdit
	body := fmt.Sprintf(defs.ConvertBody, filepath.Base(picked))
	choices := []richConvertChoice{{SpeccedDefaults.Editor.CancelLabel, func() { e.reopenSavePicker(picked) }}}
	if richStylesFitMarkdown(e.Document) {
		choices = append(choices, richConvertChoice{defs.ConvertKeepMarkdown, func() { e.convertKeep(picked, richFileMarkdown) }})
	} else {
		body += "\n" + defs.ConvertMarkdownOmitted
	}
	choices = append(choices,
		richConvertChoice{defs.ConvertKeepANSI, func() { e.convertKeep(picked, richFileANSI) }},
		richConvertChoice{defs.ConvertKeepTUI, func() { e.convertKeep(picked, richFileTUI) }},
		richConvertChoice{defs.ConvertClear, func() {
			e.clearStyles()
			e.convertWrite(picked)
		}},
	)
	e.showConvert(defs.ConvertTitle, body, choices)
}

// convertKeep saves the document as kind. The name takes the kind's extension;
// when that changes the name onto a file that exists, the user confirms first.
func (e *RichTextEdit) convertKeep(picked string, kind richFileType) {
	path := richPathAs(picked, kind)
	if path != picked && richPathExists(path) {
		defs := SpeccedDefaults.RichTextEdit
		e.showConvert(defs.ConvertOverwriteTitle, fmt.Sprintf(defs.ConvertOverwriteBody, filepath.Base(path)), []richConvertChoice{
			{SpeccedDefaults.Editor.CancelLabel, func() { e.reopenSavePicker(picked) }},
			{defs.ConvertOverwriteButton, func() { e.convertWrite(path) }},
		})
		return
	}
	e.convertWrite(path)
}

// convertWrite saves the document to path. SaveAs records a failure in
// LastSaveError, which the document state shows.
func (e *RichTextEdit) convertWrite(path string) {
	_ = e.SaveAs(path)
}

// clearStyles removes colour, text styles, links and code marks from every span
// in one undoable edit, so the buffer matches a plain-text file.
func (e *RichTextEdit) clearStyles() {
	e.mutate(false, false, func() {
		for i := range e.Document.Lines {
			for j := range e.Document.Lines[i].Spans {
				span := &e.Document.Lines[i].Spans[j]
				span.Style, span.Link, span.Code = Style{}, "", false
			}
		}
	})
}

// reopenSavePicker returns to the save picker with the name the user typed.
func (e *RichTextEdit) reopenSavePicker(picked string) {
	if err := e.openSavePickerAt(filepath.Dir(picked), filepath.Base(picked), ""); err != nil {
		e.LastSaveError = err
	}
}

// showConvert opens a question with the given choices. The first choice is
// selected by default.
func (e *RichTextEdit) showConvert(title, body string, choices []richConvertChoice) {
	buttons := make([]string, len(choices))
	actions := make(map[string]func(), len(choices))
	for i, choice := range choices {
		buttons[i] = choice.label
		actions[choice.label] = choice.action
	}
	dialog := NewDialog(title, body, buttons...)
	dialog.Style = DefaultMenuStyle().Normal
	e.convert = &richConvert{dialog: dialog, actions: actions}
}

// convertOpen reports whether a Save As question is open and captures input.
func (e *RichTextEdit) convertOpen() bool {
	return e.convert != nil && e.convert.dialog.Open
}

// convertKey routes a key to the open question.
func (e *RichTextEdit) convertKey(key KeyEvent) EventResult {
	return e.routeConvert(func(d *Dialog) EventResult { return d.ConsumeKey(key) })
}

// convertMouse routes a mouse event to the open question.
func (e *RichTextEdit) convertMouse(mouse MouseEvent) EventResult {
	return e.routeConvert(func(d *Dialog) EventResult { return d.ConsumeMouse(mouse) })
}

// routeConvert runs route on the open question. When the dialog closes, its
// chosen button runs; a close without a choice (Esc) counts as Cancel.
func (e *RichTextEdit) routeConvert(route func(*Dialog) EventResult) EventResult {
	prompt := e.convert
	label, chosen := "", false
	prompt.dialog.OnSelect = func(selected string) {
		label, chosen = selected, true
	}
	result := route(prompt.dialog)
	if prompt.dialog.Open {
		return result
	}
	e.convert = nil
	if !chosen {
		label = SpeccedDefaults.Editor.CancelLabel
	}
	if action := prompt.actions[label]; action != nil {
		action()
	}
	return result
}
