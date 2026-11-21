// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import "strings"

// SetClipboardWriter sets the callback that receives copied and cut text as an
// OSC 52 request. Pane binds it when the widget is in its tree; it is used in
// the terminal and both modes.
func (e *RichTextEdit) SetClipboardWriter(write func(string)) { e.clipboardWrite = write }

// SetClipboard selects how copy and paste reach the system clipboard. The
// backend serves the system and both modes; a nil backend keeps paste on the
// internal clip. The zero mode is ClipboardTerminal.
func (e *RichTextEdit) SetClipboard(mode ClipboardMode, backend ClipboardBackend) {
	e.clipboardMode = mode
	e.clipboardBackend = backend
}

// copySelectionOrWord stores the selection, or the word at the cursor, in the
// internal clipboard and publishes its text. It reports whether anything was
// copied; a word copy selects the word so that cut can delete it.
func (e *RichTextEdit) copySelectionOrWord() bool {
	if !e.HasSelection && !e.selectWord() {
		return false
	}
	from, to := e.selectionBounds()
	e.clampPosition(&from, e.Document.Lines)
	e.clampPosition(&to, e.Document.Lines)
	from, to = expandRangeForPills(e.Document.Lines, from, to)
	if from == to {
		return false
	}
	e.clipboard = nil
	for lineIndex := from.Line; lineIndex <= to.Line; lineIndex++ {
		line := e.Document.Lines[lineIndex]
		start, end := e.selectionLineBounds(lineIndex)
		end = min(end, richLineRuneCount(line))
		_, rest := splitRichLine(line, start)
		part, _ := splitRichLine(RichLine{Spans: rest}, end-start)
		e.clipboard = append(e.clipboard, RichLine{Spans: part})
	}
	e.publishClipboard()
	return true
}

// publishClipboard sends the plain text of the internal clip to the terminal
// (OSC 52) and to the system clipboard, as the mode selects.
func (e *RichTextEdit) publishClipboard() {
	e.clipboardText = richLinesPlainText(e.clipboard)
	if e.clipboardMode != ClipboardSystem && e.clipboardWrite != nil {
		e.clipboardWrite(e.clipboardText)
	}
	if e.clipboardMode != ClipboardTerminal && e.clipboardBackend != nil {
		_ = e.clipboardBackend.Copy(e.clipboardText)
	}
}

// pasteClipboard inserts the system clipboard when its text differs from the
// last copy, and the internal rich clip otherwise. Terminal mode, a missing
// backend, a read error or an empty clipboard all paste the internal clip.
func (e *RichTextEdit) pasteClipboard() {
	clip := e.clipboard
	if e.clipboardMode != ClipboardTerminal && e.clipboardBackend != nil {
		if text, err := e.clipboardBackend.Paste(); err == nil {
			text = sanitizePasteMultiLine(text)
			if text != "" && text != e.clipboardText {
				clip = plainRichLines(text)
			}
		}
	}
	e.insertRich(clip)
}

// ConsumePaste inserts a bracketed paste at the caret, replacing the selection,
// as one undo step. Control characters are dropped; CR, CRLF and NEL become line
// breaks. A read-only view, box mode and open help, save or convert overlays
// take no paste, as they take no typed text.
func (e *RichTextEdit) ConsumePaste(event PasteEvent) EventResult {
	defer e.notifyStateChange()
	if e.ViewMode || e.BoxMode || e.helpPopup != nil || e.savePopup != nil || e.convert != nil {
		return Ignored()
	}
	text := sanitizePasteMultiLine(event.Text)
	if text == "" {
		return Ignored()
	}
	e.typingRun = false
	e.ensureDocument()
	if !e.cursorInVoid {
		e.clampPosition(&e.Cursor, e.documentLines())
		e.Cursor = e.normalizePosition(e.Cursor, 0)
	}
	e.mutate(false, false, func() { e.insertText(text) })
	return Handled()
}

// richLinesPlainText joins the text of lines with newlines and drops styles.
func richLinesPlainText(lines []RichLine) string {
	var b strings.Builder
	for i, line := range lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		for _, span := range line.Spans {
			b.WriteString(span.Text)
		}
	}
	return b.String()
}

// plainRichLines turns plain text into unstyled lines.
func plainRichLines(text string) []RichLine {
	parts := strings.Split(text, "\n")
	lines := make([]RichLine, len(parts))
	for i, part := range parts {
		if part != "" {
			lines[i] = RichLine{Spans: []RichSpan{{Text: part}}}
		}
	}
	return lines
}

// insertRich inserts styled lines at the cursor, replacing any selection.
func (e *RichTextEdit) insertRich(clip []RichLine) {
	if len(clip) == 0 {
		return
	}
	e.materializeVoidCursor()
	e.deleteSelection()
	e.Cursor = e.normalizePosition(e.Cursor, 0)
	lines := e.Document.Lines
	left, right := splitRichLine(lines[e.Cursor.Line], e.Cursor.Offset)
	last := len(clip) - 1
	origin := e.Cursor.Line
	updated := make([]RichLine, 0, len(lines)+last)
	updated = append(updated, lines[:origin]...)
	first := append(append([]RichSpan(nil), left...), clip[0].Spans...)
	if last == 0 {
		e.Cursor.Offset += richLineRuneCount(clip[0])
		updated = append(updated, RichLine{Spans: mergeRichSpans(append(first, right...))})
	} else {
		updated = append(updated, RichLine{Spans: mergeRichSpans(first)})
		for _, line := range clip[1:last] {
			updated = append(updated, RichLine{Spans: append([]RichSpan(nil), line.Spans...)})
		}
		tail := append(append([]RichSpan(nil), clip[last].Spans...), right...)
		updated = append(updated, RichLine{Spans: mergeRichSpans(tail)})
		e.Cursor.Line += last
		e.Cursor.Offset = richLineRuneCount(clip[last])
	}
	updated = append(updated, lines[origin+1:]...)
	e.Document.Lines = updated
}
