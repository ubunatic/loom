// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// PrimaryMode selects what a RichTextEdit selection does for middle-click
// paste (issue 489). The zero value is PrimaryOff.
type PrimaryMode int

const (
	// PrimaryOff keeps no primary selection; a middle-click is ignored.
	PrimaryOff PrimaryMode = iota
	// PrimaryInternal keeps the last ended selection, with styles, in the
	// editor; a middle-click without Shift inserts it at the click.
	PrimaryInternal
)

var primaryModeNames = [...]string{"off", "internal"}

// String returns the configuration name of the mode.
func (m PrimaryMode) String() string {
	if m < 0 || int(m) >= len(primaryModeNames) {
		return fmt.Sprintf("PrimaryMode(%d)", int(m))
	}
	return primaryModeNames[m]
}

// ParsePrimaryMode maps a configuration name (off or internal) to its
// PrimaryMode.
func ParsePrimaryMode(name string) (PrimaryMode, error) {
	for i, known := range primaryModeNames {
		if name == known {
			return PrimaryMode(i), nil
		}
	}
	return 0, fmt.Errorf("unknown primary mode %q", name)
}

// UnmarshalYAML reads a primary mode name: off or internal.
func (m *PrimaryMode) UnmarshalYAML(value *yaml.Node) error {
	var name string
	if err := value.Decode(&name); err != nil {
		return err
	}
	mode, err := ParsePrimaryMode(name)
	if err != nil {
		return err
	}
	*m = mode
	return nil
}

// SetPrimary selects the middle-click paste mode. PrimaryOff also forgets the
// kept selection.
func (e *RichTextEdit) SetPrimary(mode PrimaryMode) {
	e.primaryMode = mode
	if mode == PrimaryOff {
		e.primary, e.primaryHeld = nil, false
	}
}

// selectionRichLines returns the selected lines with their styles, a pill
// touched by the selection included whole; nil when nothing is selected.
func (e *RichTextEdit) selectionRichLines() []RichLine {
	from, to := e.selectionBounds()
	e.clampPosition(&from, e.Document.Lines)
	e.clampPosition(&to, e.Document.Lines)
	from, to = expandRangeForPills(e.Document.Lines, from, to)
	if from == to {
		return nil
	}
	var lines []RichLine
	for lineIndex := from.Line; lineIndex <= to.Line; lineIndex++ {
		line := e.Document.Lines[lineIndex]
		start, end := e.selectionLineBounds(lineIndex)
		end = min(end, richLineRuneCount(line))
		_, rest := splitRichLine(line, start)
		part, _ := splitRichLine(RichLine{Spans: rest}, end-start)
		lines = append(lines, RichLine{Spans: part})
	}
	return lines
}

// capturePrimary keeps an ended selection as the primary selection: after a
// mouse release, a double or triple click, or a keyboard selection step. It
// copies only when the range or the document changed since the last copy.
func (e *RichTextEdit) capturePrimary() {
	if e.primaryMode == PrimaryOff || !e.HasSelection || e.dragSelecting || e.Document == nil {
		return
	}
	from, to := e.selectionBounds()
	if e.primaryHeld && !e.primaryStale && from == e.primaryFrom && to == e.primaryTo {
		return
	}
	lines := e.selectionRichLines()
	if len(lines) == 0 {
		return
	}
	e.primary, e.primaryFrom, e.primaryTo = lines, from, to
	e.primaryHeld, e.primaryStale = true, false
}

// primaryPasteReady reports whether a middle press inserts the kept selection:
// a mode that keeps one, something kept, no Shift (Shift+middle-click is the
// terminal's own paste) and an editable document.
func (e *RichTextEdit) primaryPasteReady(mouse MouseEvent) bool {
	return mouse.Action == MousePress && mouse.Button == MouseMiddle && !mouse.Shift &&
		e.primaryMode != PrimaryOff && e.primaryHeld && !e.ViewMode && !e.BoxMode
}

// pastePrimary inserts the kept selection at the clicked position as one undo
// step. The current selection is dropped, not deleted.
func (e *RichTextEdit) pastePrimary(mouse MouseEvent) EventResult {
	if !e.mouseInBounds(mouse) {
		return Ignored()
	}
	e.typingRun = false
	position := e.mousePosition(mouse)
	e.cursorInVoid = false
	e.ClearSelection()
	e.Cursor, e.selectionAnchor = position, position
	clip := cloneRichLines(e.primary)
	e.mutate(false, false, func() { e.insertRich(clip) })
	return Handled()
}

func cloneRichLines(lines []RichLine) []RichLine {
	out := make([]RichLine, len(lines))
	for i, line := range lines {
		out[i] = RichLine{Spans: append([]RichSpan(nil), line.Spans...)}
	}
	return out
}
