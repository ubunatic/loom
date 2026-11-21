// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"ubunatic.com/loom/measure"
)

// TextEntryOptions configures a TextEntry. The zero value gives a plain entry
// that grows without a height limit, submits on Enter or Ctrl+Enter and breaks lines on
// Shift+Enter, Ctrl+J or Alt+Enter.
type TextEntryOptions struct {
	Placeholder string
	Prompt      string // first-row prefix, e.g. "> "
	// Height is the number of rows shown while the text is short, MinHeight the
	// fewest rows ever shown and MaxHeight the most before the text scrolls.
	// Zero takes the spec defaults: 1, 1 and automatic (a share of the app
	// height, see spec text_entry). A negative MaxHeight means unbounded.
	Height, MinHeight, MaxHeight int
	// Frame draws a border, title, hint and footer around the entry. The zero
	// value draws none.
	Frame TextEntryFrame
	// SendButton shows a clickable send button on the last row. Clicking it
	// calls OnSubmit like a submit key. SendLabel overrides the spec label.
	SendButton  bool
	SendLabel   string
	SubmitKeys  []string // default ["enter", "ctrl-enter"]
	NewlineKeys []string // default ["shift-enter", "ctrl-j", "alt-enter"]
	OnChange    func(value string)
	OnSubmit    func(value string) EventResult
	// Highlight is called on each draw and styles the spans it returns. Nil
	// leaves the text plain.
	Highlight func(value string) []TextEntrySpan
}

// TextEntrySpan styles the bytes from Start to End of the value, End exclusive.
// Offsets snap and clamp as in SetCursorOffset. Overlapping spans take the
// later one, and a reversed span is ignored. With bold enabled, highlight
// styles retain their foreground and background colors under selection
// inversion and compose with bold. Without bold, selection keeps the legacy
// selection-only style.
type TextEntrySpan struct {
	Start, End int // byte offsets into the value, end exclusive
	Style      Style
}

// Default key bindings, used when TextEntryOptions leaves a list empty.
var (
	textEntrySubmitDefault  = []string{"enter", "ctrl-enter"}
	textEntryNewlineDefault = []string{"shift-enter", "ctrl-j", "alt-enter"}
)

// TextEntry is a plain-text input for chat-style lines. It wraps its text to
// the width it is given, grows with its content up to MaxHeight and then
// scrolls, and edits with mouse and keyboard selection, cut, copy and paste
// (internal clipboard, OSC 52 through the host clipboard hook, bracketed
// paste), and undo and redo.
//
// The host keeps its own keys: TextEntry returns Ignored for every key that is
// not an editing key, so Tab, Ctrl+O, Ctrl+S and similar host shortcuts reach
// the host. Cursor keys are always consumed, except Up and Down (and page keys)
// at the first or last row, which are ignored so the host can use them for
// history. Edits and clipboard actions that change nothing are also ignored.
// The Submit and Newline bindings decide between submitting and inserting a
// line break; Enter without OnSubmit is ignored as well.
//
// Text is plain: tabs become four spaces and CR or CRLF become LF.
type TextEntry struct {
	placeholder string
	prompt      string
	height      int
	minHeight   int
	maxHeight   int
	frame       TextEntryFrame
	sendButton  bool
	sendLabel   string
	theme       ThemeColors // for named frame colors; the default theme until ApplyTheme
	appRows     int         // canvas height at the latest Draw, 0 before one
	offX, offY  int         // content origin inside the widget at the latest Draw
	innerW      int         // content width and height inside the frame at the latest Draw
	innerH      int
	sendRect    Rect // send button cells, widget-local; empty when hidden
	submitKeys  []string
	newlineKeys []string
	onChange    func(string)
	onSubmit    func(string) EventResult
	highlight   func(string) []TextEntrySpan

	units       []string // one grapheme cluster per element; "\n" is a hard line break
	bold        []bool   // bold formatting aligned with units
	boldEnabled bool
	typingBold  bool
	caret       int // unit index in [0, len(units)]
	anchor      int // the selection runs between anchor and caret
	goalCol     int // display column kept across Up and Down
	goalSet     bool
	scroll      int // first visible visual row
	scrollbar   ScrollbarStyle
	bar         bool // the latest layout reserves the last column for a scrollbar
	barDrag     scrollbarDrag
	pan         contentPan

	focused     bool
	dragging    bool
	typingRun   bool
	followCaret bool // Draw scrolls the caret into view once after a caret move
	undo        []textEntrySnapshot
	redo        []textEntrySnapshot

	clipboard      string
	writeClipboard func(string)

	layoutWidth  int  // width of the latest Draw or Measure, 0 before either
	layoutHeight int  // visible rows at the latest Draw
	barAbove     bool // the scrollbar sits above the send button instead of beside the text
	barX, barH   int  // scrollbar column (content-local) and track rows at the latest Draw
	clickCount   int
	lastClick    time.Time
	lastX, lastY int
	now          func() time.Time
}

type textEntrySnapshot struct {
	units      []string
	bold       []bool
	caret      int
	anchor     int
	typingBold bool
}

type textEntryRow struct {
	start, end int  // unit range shown on the row; end excludes a line break
	hard       bool // the row ends a line (line break or end of text)
}

// textEntryUnbounded is the layout width used when no width is known.
const textEntryUnbounded = 1 << 30

// NewTextEntry creates an empty entry configured by opts.
func NewTextEntry(opts TextEntryOptions) *TextEntry {
	e := &TextEntry{
		placeholder: opts.Placeholder,
		prompt:      opts.Prompt,
		height:      opts.Height,
		minHeight:   opts.MinHeight,
		maxHeight:   opts.MaxHeight,
		frame:       opts.Frame,
		sendButton:  opts.SendButton,
		sendLabel:   opts.SendLabel,
		theme:       DefaultTheme(),
		submitKeys:  slices.Clone(opts.SubmitKeys),
		newlineKeys: slices.Clone(opts.NewlineKeys),
		onChange:    opts.OnChange,
		onSubmit:    opts.OnSubmit,
		highlight:   opts.Highlight,
		now:         time.Now,
		scrollbar:   DefaultScrollbarStyle(),
	}
	if len(e.submitKeys) == 0 {
		e.submitKeys = slices.Clone(textEntrySubmitDefault)
	}
	if len(e.newlineKeys) == 0 {
		e.newlineKeys = slices.Clone(textEntryNewlineDefault)
	}
	return e
}

// Value returns the entry text with line breaks as "\n".
func (e *TextEntry) Value() string {
	return strings.Join(e.units, "")
}

// EnableBold enables Ctrl+B formatting and MarkdownValue serialization.
// Until enabled, Ctrl+B remains available to the host.
func (e *TextEntry) EnableBold() { e.boldEnabled = true }

// SetValue replaces the text, puts the caret at the end and clears the
// selection. The change is one undo step. It does not call OnChange.
func (e *TextEntry) SetValue(s string) {
	next := textEntryUnits(s)
	if !slices.Equal(e.units, next) || slices.ContainsFunc(e.bold, func(v bool) bool { return v }) || e.typingBold {
		e.pushUndo(e.snapshot())
	}
	e.redo = nil
	e.units = next
	e.bold = make([]bool, len(next))
	e.typingBold = false
	e.caret = len(next)
	e.anchor = e.caret
	e.typingRun = false
	e.goalSet = false
	e.followCaret = true
}

// Prompt returns the first-row prefix.
func (e *TextEntry) Prompt() string { return e.prompt }

// SetPrompt replaces the first-row prefix at runtime, for example when a mode
// changes the indicator. Continuation rows are indented by its display width,
// and the text re-wraps at the next Measure or Draw. It does not call OnChange.
func (e *TextEntry) SetPrompt(s string) { e.prompt = s }

// Placeholder returns the hint drawn dim while the entry is empty.
func (e *TextEntry) Placeholder() string { return e.placeholder }

// SetPlaceholder replaces the hint drawn while the entry is empty. The next Draw
// shows it. The value does not change, so OnChange is not called. Only the
// first line of a multi-line hint is drawn.
func (e *TextEntry) SetPlaceholder(s string) { e.placeholder = s }

// AcceptPlaceholder inserts the placeholder as the value when the entry is
// empty and the placeholder is not empty. The whole placeholder is inserted,
// including any further lines, and the caret goes to its end. The change is one
// undo step and calls OnChange. It reports whether the value changed; otherwise
// the call does nothing and returns false.
func (e *TextEntry) AcceptPlaceholder() bool {
	if len(e.units) != 0 || e.placeholder == "" {
		return false
	}
	return e.change(false, func() {
		e.units = textEntryUnits(e.placeholder)
		e.bold = make([]bool, len(e.units))
		if e.typingBold {
			for i, unit := range e.units {
				if unit != "\n" {
					e.bold[i] = true
				}
			}
		}
		e.caret = len(e.units)
		e.anchor = e.caret
		e.goalSet = false
	})
}

// CursorOffset returns the caret as a byte offset into Value().
func (e *TextEntry) CursorOffset() int {
	return e.byteStarts()[e.caret]
}

// SetCursorOffset moves the caret to byte offset off of Value() and clears the
// selection. An offset inside a grapheme cluster snaps to the start of that
// cluster, and an offset outside the text clamps to it. This is not an edit: it
// makes no undo step and does not call OnChange.
func (e *TextEntry) SetCursorOffset(off int) {
	e.caret = textEntryUnitAt(e.byteStarts(), off)
	e.anchor = e.caret
	e.goalSet = false
	e.typingRun = false
	e.followCaret = true
}

// ReplaceRange replaces the text from byte offset start to end of Value() with
// s. Offsets snap and clamp as in SetCursorOffset, and a reversed range is
// swapped. The change is one undo step. The caret moves to the end of s, the
// selection clears, and OnChange is not called, as with SetValue.
func (e *TextEntry) ReplaceRange(start, end int, s string) {
	starts := e.byteStarts()
	lo, hi := textEntryUnitAt(starts, start), textEntryUnitAt(starts, end)
	if hi < lo {
		lo, hi = hi, lo
	}
	ins := textEntryUnits(s)
	next := make([]string, 0, len(e.units)-(hi-lo)+len(ins))
	next = append(next, e.units[:lo]...)
	next = append(next, ins...)
	next = append(next, e.units[hi:]...)
	formatted := make([]bool, 0, len(next))
	formatted = append(formatted, e.bold[:lo]...)
	for _, unit := range ins {
		formatted = append(formatted, e.typingBold && unit != "\n")
	}
	formatted = append(formatted, e.bold[hi:]...)
	if !slices.Equal(next, e.units) || !slices.Equal(formatted, e.bold) {
		e.pushUndo(e.snapshot())
		e.redo = nil
		e.units = next
		e.bold = formatted
	}
	e.caret = lo + len(ins)
	e.anchor = e.caret
	e.typingRun = false
	e.goalSet = false
	e.followCaret = true
}

// Cursor returns the caret cell relative to the widget's visible top-left
// corner, after soft wrap and scrolling. The wrap width is that of the latest
// Draw or Measure call.
func (e *TextEntry) Cursor() (row, col int) {
	rows := e.rows(e.layoutWidth)
	r, c := e.locate(rows, e.caret)
	return r - e.scroll + e.offY, e.offX + e.promptWidth() + c
}

// Measure reports the soft-wrapped size at width, including the frame and the
// send button. The text height is clamped to the height bounds. A width of zero
// or less measures the text on its own lines.
func (e *TextEntry) Measure(width int) measure.Size {
	cw, ch := e.chromeSize()
	btn := e.buttonWidth()
	avail := width
	if width > 0 {
		avail = max(1, width-cw-btn)
	}
	rows := e.rows(avail)
	height := e.boundedRows(len(rows))
	if width > 0 {
		if e.barAboveButton(height) {
			e.layoutWidth = avail
		} else {
			e.layoutWidth, _ = e.textWidth(avail, height)
		}
		return measure.Size{Width: width, Height: height + ch}
	}
	widest := 0
	for _, row := range rows {
		widest = max(widest, e.widthBetween(row.start, row.end))
	}
	return measure.Size{Width: e.promptWidth() + widest + cw + btn, Height: height + ch}
}

// Focused reports whether the entry shows the caret.
func (e *TextEntry) Focused() bool { return e.focused }

// HasSelection reports whether the entry has a nonempty text selection.
func (e *TextEntry) HasSelection() bool { return e.hasSelection() }

// SetFocus sets whether the entry shows the caret and takes editing input. Losing
// focus ends a mouse drag and the current typing run.
func (e *TextEntry) SetFocus(focused bool) {
	e.focused = focused
	if !focused {
		if e.focused {
			e.endMouseCapture(true)
		}
		e.dragging = false
		e.typingRun = false
	}
}

// setClipboardWriter receives copy and cut text; Pane binds it to OSC 52.
func (e *TextEntry) setClipboardWriter(write func(string)) { e.writeClipboard = write }

// ConsumePaste inserts pasted text at the caret as one undo step. Control
// characters are dropped; CR, CRLF and NEL become line breaks.
func (e *TextEntry) ConsumePaste(event PasteEvent) EventResult {
	return e.insert(sanitizePasteMultiLine(event.Text), false)
}

// Draw paints the prompt, the wrapped text or the placeholder into r. When
// focused, it places the hardware cursor at the caret and keeps the caret row
// visible; the prompt stays on the first visible row. Mouse wheel scrolling is kept until the caret moves again.
func (e *TextEntry) Draw(c *Canvas, r Rect) {
	c.PaintSurface(r, Style{})
	e.appRows = c.Bounds().H
	inner := e.drawFrame(c, r)
	e.offX, e.offY = inner.X-r.X, inner.Y-r.Y
	e.innerW, e.innerH = inner.W, inner.H
	e.sendRect = Rect{}
	btn := e.buttonWidth()
	e.barAbove = false
	if btn == 0 || inner.W <= btn+2 || inner.H <= 0 {
		e.drawText(c, inner)
		return
	}
	inner.W -= btn
	e.barAbove = e.barAboveButton(inner.H)
	e.sendRect = Rect{X: e.offX + inner.W, Y: e.offY + inner.H - 1, W: btn, H: 1}
	e.drawText(c, inner)
	c.Write(r.X+e.sendRect.X, r.Y+e.sendRect.Y, e.buttonLabel(), Style{Invert: true})
}

// drawText paints the prompt and text into r.
func (e *TextEntry) drawText(c *Canvas, r Rect) {
	c.PaintSurface(r, Style{})
	e.layoutHeight = r.H
	e.barX, e.barH = r.W-1, r.H
	if e.barAbove {
		// The text keeps its width; the bar sits over the send button, one
		// cell from its middle, on the rows above it.
		e.layoutWidth = r.W
		e.bar = scrollbarVisible("", len(e.rows(r.W)) > r.H)
		e.barH = r.H - 1
		e.barX = r.W + e.buttonWidth()/2
	} else {
		e.layoutWidth, e.bar = e.textWidth(r.W, r.H)
		e.barX = e.layoutWidth
	}
	rows := e.rows(e.layoutWidth)
	caretRow, caretCol := e.locate(rows, e.caret)
	if e.followCaret && r.H > 0 {
		if caretRow < e.scroll {
			e.scroll = caretRow
		}
		if caretRow >= e.scroll+r.H {
			e.scroll = caretRow - r.H + 1
		}
	}
	e.followCaret = false
	e.scroll = min(max(0, e.scroll), max(0, len(rows)-r.H))

	promptW := e.promptWidth()
	right := r.X + e.layoutWidth
	styles := e.unitStyles()
	for y := 0; y < r.H && e.scroll+y < len(rows); y++ {
		row := rows[e.scroll+y]
		x := r.X
		if y == 0 { // the prompt stays on the first visible row while the text scrolls
			x = e.writeClipped(c, x, r.Y+y, right, e.prompt, Style{})
		}
		x = r.X + promptW
		if len(e.units) == 0 && e.scroll+y == 0 {
			e.writeClipped(c, x, r.Y+y, right, textEntryFirstLine(e.placeholder), Style{Dim: true})
			continue
		}
		for i := row.start; i < row.end; i++ {
			style := Style{}
			if styles != nil {
				style = styles[i]
			}
			if e.selected(i) {
				if e.boldEnabled {
					style.Invert = true
				} else {
					style = Style{Invert: true}
				}
			}
			if i < len(e.bold) && e.bold[i] {
				style.Bold = true
			}
			x = e.writeClipped(c, x, r.Y+y, right, e.units[i], style)
		}
	}
	if e.bar {
		maxScroll := len(rows) - r.H
		start, length := scrollbarUnitThumb(e.barH, len(rows), r.H, e.scroll, maxScroll)
		for y, cell := range scrollbarColumn(e.scrollbar, c.ColorProfile, e.barH, start, length) {
			c.Set(r.X+e.barX, r.Y+y, cell)
		}
	}
	if e.focused {
		cy := caretRow - e.scroll
		cx := r.X + promptW + caretCol
		if cy >= 0 && cy < r.H && cx < right {
			c.CursorX, c.CursorY = cx, r.Y+cy
			c.CursorShape, c.CursorShapeSet = CursorShapeBar, true
		}
	}
}

// ConsumeKey applies an editing key. Keys it does not use are returned Ignored.
func (e *TextEntry) ConsumeKey(ke KeyEvent) EventResult {
	if ke.Report {
		return Ignored()
	}
	if ke.Key == "" {
		return e.insert(ke.Text, true)
	}
	name := normalizeTextEntryKey(ke.Key)
	if (name == "tab" || name == "end" || name == "ctrl-e") && e.caret == 0 && e.anchor == 0 && e.AcceptPlaceholder() {
		return Consumed()
	}
	if name == "ctrl-b" && e.boldEnabled {
		return e.toggleBold()
	}
	e.typingRun = false
	if !isTextEntryVerticalKey(name) {
		e.goalSet = false
	}
	if textEntryBound(name, e.submitKeys) {
		return e.submit()
	}
	if textEntryBound(name, e.newlineKeys) {
		return e.insert("\n", false)
	}
	// Copy, cut and paste take their keys from the shared spec bindings.
	if textEntryBound(name, SpeccedDefaults.RichTextEdit.Bindings["copy"]) {
		if !e.hasSelection() {
			return Ignored()
		}
		e.setClipboard(e.selectedText())
		return Consumed()
	}
	if textEntryBound(name, SpeccedDefaults.RichTextEdit.Bindings["cut"]) {
		if !e.hasSelection() {
			return Ignored()
		}
		e.setClipboard(e.selectedText())
		e.change(false, func() { e.deleteSelection() })
		return Consumed()
	}
	if textEntryBound(name, SpeccedDefaults.RichTextEdit.Bindings["paste"]) {
		if e.clipboard == "" {
			return Ignored()
		}
		return e.insert(e.clipboard, false)
	}
	extend := strings.HasPrefix(name, "shift-") || strings.HasPrefix(name, "ctrl-shift-")
	page := max(1, e.layoutHeight)
	switch name {
	case "left", "shift-left":
		return e.step(-1, extend)
	case "right", "shift-right":
		return e.step(1, extend)
	case "ctrl-left", "ctrl-shift-left":
		e.setCaret(e.wordLeft(e.caret), extend)
		return Consumed()
	case "ctrl-right", "ctrl-shift-right":
		e.setCaret(e.wordRight(e.caret), extend)
		return Consumed()
	case "up", "shift-up":
		return e.vertical(-1, extend)
	case "down", "shift-down":
		return e.vertical(1, extend)
	case "pgup", "shift-pgup":
		return e.vertical(-page, extend)
	case "pgdown", "shift-pgdown":
		return e.vertical(page, extend)
	case "home", "shift-home":
		rows := e.rows(e.layoutWidth)
		row, _ := e.locate(rows, e.caret)
		e.setCaret(rows[row].start, extend)
		return Consumed()
	case "end", "shift-end":
		rows := e.rows(e.layoutWidth)
		row, _ := e.locate(rows, e.caret)
		e.setCaret(rows[row].end, extend)
		return Consumed()
	case "ctrl-home", "ctrl-shift-home":
		e.setCaret(0, extend)
		return Consumed()
	case "ctrl-end", "ctrl-shift-end":
		e.setCaret(len(e.units), extend)
		return Consumed()
	case "backspace":
		return e.removeNear(true)
	case "delete":
		return e.removeNear(false)
	case "ctrl-u":
		return e.clearVisualPrefix()
	case "ctrl-a":
		if len(e.units) == 0 {
			return Ignored()
		}
		e.anchor, e.caret = 0, len(e.units)
		return Consumed()
	case "ctrl-z":
		return e.undoStep()
	case "ctrl-y", "ctrl-shift-z":
		return e.redoStep()
	}
	return Ignored()
}

// ConsumeMouse places the caret on a press, extends the selection on a drag,
// selects a word on a double click and a line on a triple click, and scrolls
// the wheel. Coordinates are 0-based and relative to the widget.
func (e *TextEntry) ConsumeMouse(me MouseEvent) EventResult {
	if me.Action == MousePress {
		r := e.sendRect
		if r.W > 0 && me.X >= r.X && me.X < r.X+r.W && me.Y >= r.Y && me.Y < r.Y+r.H {
			if me.Button != MouseLeft {
				return Ignored()
			}
			return e.submit()
		}
		// A press on the frame is not a press on the text.
		if e.frame.Style != TextEntryFrameNone && (me.X < e.offX || me.Y < e.offY || me.X >= e.offX+e.innerW || me.Y >= e.offY+e.innerH) {
			return Ignored()
		}
	}
	me.X -= e.offX
	me.Y -= e.offY
	switch me.Action {
	case MouseScrollUp:
		return e.scrollBy(-1)
	case MouseScrollDown:
		return e.scrollBy(1)
	case MousePress:
		e.barDrag.cancel()
		e.pan.end()
		panW, reserve := e.layoutWidth+1, e.bar
		if e.barAbove {
			panW, reserve = e.layoutWidth, false
		}
		if panStarts(me, reserve, panW, e.layoutHeight, e.maxScroll()) {
			e.pan.press(me.Y, e.scroll, e.layoutHeight)
			return Consumed()
		}
		if me.Button != MouseLeft {
			return Ignored()
		}
		if e.bar && me.X == e.barX && me.Y >= 0 && me.Y < e.barH {
			return e.pressScrollbar(me.Y)
		}
		e.goalSet = false
		e.typingRun = false
		pos := e.positionAt(me.X, me.Y)
		switch e.registerClick(me) {
		case 2:
			e.dragging = false
			e.anchor, e.caret = e.wordAt(pos)
		case 3:
			e.dragging = false
			e.anchor, e.caret = e.lineAt(pos)
		default:
			e.setCaret(pos, me.Shift)
			e.dragging = true
		}
		e.followCaret = false
		return Consumed()
	case MouseDrag:
		if e.barDrag.active {
			e.scrollTo(e.barDrag.pointerOffset(e, me.Y))
			return Consumed()
		}
		if e.pan.active {
			e.scrollTo(e.pan.offset(me.Y, e.maxScroll()))
			return Consumed()
		}
		if !e.dragging {
			return Ignored()
		}
		e.setCaret(e.positionAt(me.X, me.Y), true)
		return Consumed()
	case MouseRelease:
		if e.barDrag.active {
			e.barDrag.cancel()
			return Consumed()
		}
		if e.pan.active {
			e.pan.end()
			return Consumed()
		}
		if !e.dragging {
			return Ignored()
		}
		e.dragging = false
		return Consumed()
	}
	return Ignored()
}

func (e *TextEntry) promptWidth() int { return StringWidth(e.prompt) }

// rows lays the text out at width. The last display cell is kept free so the
// caret at the end of a full row stays visible. Rows break after a space so a
// word that fits on a row is not split; a word wider than a row still breaks at
// the edge. A width of zero or less means the text is not wrapped.
func (e *TextEntry) rows(width int) []textEntryRow {
	avail := textEntryUnbounded
	if width > 0 {
		avail = max(1, width-e.promptWidth()-1)
	}
	var out []textEntryRow
	start := 0
	for {
		used, i := 0, start
		for i < len(e.units) && e.units[i] != "\n" {
			w := measure.ClusterWidth(e.units[i])
			if used+w > avail && i > start {
				// A space that ends a full row hangs into the reserved caret
				// cell, so the next word starts its row; the caret after it
				// belongs to the next row. Not at the end of a line, where the
				// caret needs that cell.
				if e.units[i] == " " && used+w == avail+1 && i+1 < len(e.units) && e.units[i+1] != "\n" {
					used += w
					i++
				}
				break
			}
			used += w
			i++
		}
		if i == len(e.units) {
			return append(out, textEntryRow{start: start, end: i, hard: true})
		}
		if e.units[i] == "\n" {
			out = append(out, textEntryRow{start: start, end: i, hard: true})
			start = i + 1
			continue
		}
		// Wrap at a word boundary: when the unit that does not fit continues a
		// word, the row ends after the last space on it and the word moves down.
		// A word with no earlier space on the row, or one wider than a row,
		// still breaks at the edge.
		if e.units[i] != " " {
			for j := i - 1; j >= start; j-- {
				if e.units[j] == " " {
					i = j + 1
					break
				}
			}
		}
		out = append(out, textEntryRow{start: start, end: i})
		start = i
	}
}

// locate returns the visual row and display column of the caret at pos. A
// caret at a soft wrap belongs to the start of the next row.
func (e *TextEntry) locate(rows []textEntryRow, pos int) (row, col int) {
	for k, r := range rows {
		if pos < r.end || (pos == r.end && r.hard) {
			return k, e.widthBetween(r.start, pos)
		}
	}
	last := rows[len(rows)-1]
	return len(rows) - 1, e.widthBetween(last.start, last.end)
}

// positionAt maps a widget-relative cell to the nearest caret position on
// that cell's visual row.
func (e *TextEntry) positionAt(x, y int) int {
	rows := e.rows(e.layoutWidth)
	row := min(max(0, e.scroll+y), len(rows)-1)
	return e.indexAtColumn(rows[row], max(0, x-e.promptWidth()))
}

// indexAtColumn returns the caret position nearest to display column col on r.
// The left half of a cluster puts the caret before it, the right half after it.
func (e *TextEntry) indexAtColumn(r textEntryRow, col int) int {
	acc := 0
	for i := r.start; i < r.end; i++ {
		w := measure.ClusterWidth(e.units[i])
		if col < acc+w {
			if col-acc < (w+1)/2 {
				return i
			}
			return i + 1
		}
		acc += w
	}
	return r.end
}

func (e *TextEntry) widthBetween(from, to int) int {
	w := 0
	for i := from; i < to; i++ {
		w += measure.ClusterWidth(e.units[i])
	}
	return w
}

func (e *TextEntry) selected(i int) bool {
	lo, hi := e.selectionBounds()
	return lo <= i && i < hi
}

func (e *TextEntry) hasSelection() bool { return e.anchor != e.caret }

func (e *TextEntry) selectionBounds() (int, int) {
	if e.anchor < e.caret {
		return e.anchor, e.caret
	}
	return e.caret, e.anchor
}

func (e *TextEntry) selectedText() string {
	lo, hi := e.selectionBounds()
	return strings.Join(e.units[lo:hi], "")
}

// setCaret moves the caret and, unless extend is set, collapses the selection.
func (e *TextEntry) setCaret(pos int, extend bool) {
	e.caret = min(max(0, pos), len(e.units))
	if !extend {
		e.anchor = e.caret
	}
	e.followCaret = true
}

// step moves one cell left or right. Without extend, a selection collapses to
// its near edge instead of moving.
func (e *TextEntry) step(dir int, extend bool) EventResult {
	if !extend && e.hasSelection() {
		lo, hi := e.selectionBounds()
		if dir < 0 {
			e.setCaret(lo, false)
		} else {
			e.setCaret(hi, false)
		}
		return Consumed()
	}
	e.setCaret(e.caret+dir, extend)
	return Consumed()
}

// vertical moves the caret delta visual rows, keeping its display column. It
// is ignored when the caret is already on the first or last row.
func (e *TextEntry) vertical(delta int, extend bool) EventResult {
	rows := e.rows(e.layoutWidth)
	row, col := e.locate(rows, e.caret)
	target := min(max(0, row+delta), len(rows)-1)
	if target == row {
		return Ignored()
	}
	if !e.goalSet {
		e.goalCol, e.goalSet = col, true
	}
	e.setCaret(e.indexAtColumn(rows[target], e.goalCol), extend)
	return Consumed()
}

func (e *TextEntry) scrollBy(delta int) EventResult {
	_, maxScroll := e.scrollRange()
	next := min(max(0, e.scroll+delta), maxScroll)
	if next == e.scroll {
		return Ignored()
	}
	e.scroll = next
	return Consumed()
}

// registerClick counts presses on the same cell within the double-click
// interval and tolerance: 1, 2, 3 and then back to 1.
func (e *TextEntry) registerClick(me MouseEvent) int {
	now := e.now()
	if !e.lastClick.IsZero() && now.Sub(e.lastClick) <= SpeccedDefaults.Mouse.DoubleClickInterval &&
		withinMovementTolerance(me.X, me.Y, e.lastX, e.lastY, SpeccedDefaults.Mouse.MovementTolerance) {
		e.clickCount = e.clickCount%3 + 1
	} else {
		e.clickCount = 1
	}
	e.lastClick, e.lastX, e.lastY = now, me.X, me.Y
	return e.clickCount
}

// wordAt returns the run of same-class units (word, space or other) around pos.
func (e *TextEntry) wordAt(pos int) (int, int) {
	n := len(e.units)
	k := pos
	if k >= n || e.units[k] == "\n" {
		k = pos - 1
	}
	if k < 0 || k >= n || e.units[k] == "\n" {
		return pos, pos
	}
	class := textEntryClass(e.units[k])
	lo, hi := k, k+1
	for lo > 0 && textEntryClass(e.units[lo-1]) == class {
		lo--
	}
	for hi < n && textEntryClass(e.units[hi]) == class {
		hi++
	}
	return lo, hi
}

// lineAt returns the logical line around pos, without its line break.
func (e *TextEntry) lineAt(pos int) (int, int) {
	lo := pos
	for lo > 0 && e.units[lo-1] != "\n" {
		lo--
	}
	hi := pos
	for hi < len(e.units) && e.units[hi] != "\n" {
		hi++
	}
	return lo, hi
}

func (e *TextEntry) wordLeft(pos int) int {
	i := pos
	for i > 0 && !isTextEntryWord(e.units[i-1]) {
		i--
	}
	for i > 0 && isTextEntryWord(e.units[i-1]) {
		i--
	}
	return i
}

func (e *TextEntry) wordRight(pos int) int {
	i := pos
	for i < len(e.units) && isTextEntryWord(e.units[i]) {
		i++
	}
	for i < len(e.units) && !isTextEntryWord(e.units[i]) {
		i++
	}
	return i
}

// insert replaces the selection with text. Typed runs join one undo step.
func (e *TextEntry) insert(text string, typing bool) EventResult {
	ins := textEntryUnits(text)
	if len(ins) == 0 {
		return Ignored()
	}
	e.change(typing, func() {
		e.deleteSelection()
		next := make([]string, 0, len(e.units)+len(ins))
		formatted := make([]bool, 0, len(e.units)+len(ins))
		next = append(next, e.units[:e.caret]...)
		formatted = append(formatted, e.bold[:e.caret]...)
		next = append(next, ins...)
		for _, unit := range ins {
			formatted = append(formatted, e.typingBold && unit != "\n")
		}
		next = append(next, e.units[e.caret:]...)
		formatted = append(formatted, e.bold[e.caret:]...)
		e.units = next
		e.bold = formatted
		e.caret += len(ins)
		e.anchor = e.caret
	})
	return Consumed()
}

// removeNear deletes the selection, or the unit before or after the caret.
func (e *TextEntry) removeNear(backward bool) EventResult {
	if !e.change(false, func() {
		if e.deleteSelection() {
			return
		}
		if backward && e.caret > 0 {
			e.units = slices.Delete(e.units, e.caret-1, e.caret)
			e.bold = slices.Delete(e.bold, e.caret-1, e.caret)
			e.caret--
		}
		if !backward && e.caret < len(e.units) {
			e.units = slices.Delete(e.units, e.caret, e.caret+1)
			e.bold = slices.Delete(e.bold, e.caret, e.caret+1)
		}
		e.anchor = e.caret
	}) {
		return Ignored()
	}
	return Consumed()
}

func (e *TextEntry) clearVisualPrefix() EventResult {
	if e.hasSelection() {
		e.change(false, func() { e.deleteSelection() })
		return Consumed()
	}
	rows := e.rows(e.layoutWidth)
	row, _ := e.locate(rows, e.caret)
	start := rows[row].start
	if start == e.caret {
		if row == 0 {
			return Ignored()
		}
		if rows[row-1].hard {
			e.setCaret(e.caret-1, false)
			return Consumed()
		}
		start = rows[row-1].start
	}
	e.change(false, func() {
		e.units = slices.Delete(e.units, start, e.caret)
		e.bold = slices.Delete(e.bold, start, e.caret)
		e.caret, e.anchor = start, start
	})
	return Consumed()
}

func (e *TextEntry) deleteSelection() bool {
	if !e.hasSelection() {
		return false
	}
	lo, hi := e.selectionBounds()
	e.units = slices.Delete(e.units, lo, hi)
	e.bold = slices.Delete(e.bold, lo, hi)
	e.caret, e.anchor = lo, lo
	return true
}

// change runs edit and records one undo step when the text changed. A typed
// edit that follows another typed edit joins its step. It reports whether the
// text changed and notifies OnChange when it did.
func (e *TextEntry) change(typing bool, edit func()) bool {
	before := e.snapshot()
	edit()
	if slices.Equal(before.units, e.units) && slices.Equal(before.bold, e.bold) && before.typingBold == e.typingBold {
		return false
	}
	if !(typing && e.typingRun) {
		e.pushUndo(before)
	}
	e.redo = nil
	e.typingRun = typing
	e.followCaret = true
	if !slices.Equal(before.units, e.units) && e.onChange != nil {
		e.onChange(e.Value())
	}
	return true
}

func (e *TextEntry) pushUndo(snap textEntrySnapshot) {
	e.undo = append(e.undo, snap)
	if limit := SpeccedDefaults.RichTextEdit.UndoLimit; len(e.undo) > limit {
		e.undo = e.undo[len(e.undo)-limit:]
	}
}

func (e *TextEntry) undoStep() EventResult {
	return e.restoreFrom(&e.undo, &e.redo)
}

func (e *TextEntry) redoStep() EventResult {
	return e.restoreFrom(&e.redo, &e.undo)
}

// restoreFrom moves the newest snapshot from history onto other and restores it.
func (e *TextEntry) restoreFrom(history, other *[]textEntrySnapshot) EventResult {
	if len(*history) == 0 {
		return Ignored()
	}
	before := e.Value()
	prev := (*history)[len(*history)-1]
	*history = (*history)[:len(*history)-1]
	*other = append(*other, e.snapshot())
	e.units, e.bold, e.caret, e.anchor, e.typingBold = prev.units, prev.bold, prev.caret, prev.anchor, prev.typingBold
	e.typingRun = false
	e.followCaret = true
	if after := e.Value(); after != before && e.onChange != nil {
		e.onChange(after)
	}
	return Consumed()
}

func (e *TextEntry) snapshot() textEntrySnapshot {
	return textEntrySnapshot{units: slices.Clone(e.units), bold: slices.Clone(e.bold), caret: e.caret, anchor: e.anchor, typingBold: e.typingBold}
}

// setClipboard stores text in the internal clipboard and the host clipboard hook.
func (e *TextEntry) setClipboard(text string) {
	e.clipboard = text
	if e.writeClipboard != nil {
		e.writeClipboard(text)
	}
}

// byteStarts returns the byte offset where each unit starts, followed by the
// total length, so a byte offset into Value() maps to a unit index.
func (e *TextEntry) byteStarts() []int {
	starts := make([]int, len(e.units)+1)
	for i, u := range e.units {
		starts[i+1] = starts[i] + len(u)
	}
	return starts
}

// textEntryUnitAt returns the unit that contains byte offset off, so an offset
// inside a cluster snaps to its start. Offsets clamp to the text, and the total
// length maps to the unit count.
func textEntryUnitAt(starts []int, off int) int {
	off = min(max(0, off), starts[len(starts)-1])
	pos, found := slices.BinarySearch(starts, off)
	if found {
		return pos
	}
	return pos - 1
}

// unitStyles returns the highlight style of each unit, or nil when there is no
// Highlight hook or no text. Later spans win, and out-of-range or reversed spans
// reduce to nothing.
func (e *TextEntry) unitStyles() []Style {
	if e.highlight == nil || len(e.units) == 0 {
		return nil
	}
	spans := e.highlight(e.Value())
	starts := e.byteStarts()
	styles := make([]Style, len(e.units))
	for _, s := range spans {
		lo, hi := textEntryUnitAt(starts, s.Start), textEntryUnitAt(starts, s.End)
		for i := lo; i < hi; i++ {
			styles[i] = s.Style
		}
	}
	return styles
}

// textEntryFirstLine returns the part of a placeholder drawn on its row: the
// text before the first line break. CR and CRLF count as line breaks.
func textEntryFirstLine(s string) string {
	line, _, _ := strings.Cut(textEntryNormalizer.Replace(s), "\n")
	return line
}

// writeClipped writes text starting at x and stops before column right. It
// returns the column after the last cell written.
func (e *TextEntry) writeClipped(c *Canvas, x, y, right int, text string, style Style) int {
	for _, cluster := range measure.Clusters(text) {
		w := measure.ClusterWidth(cluster)
		if x+w > right {
			break
		}
		x += c.Write(x, y, cluster, style)
	}
	return x
}

// textEntryUnits splits text into clusters, keeping "\n" as its own unit.
// CR and CRLF become LF, tabs become four spaces and other controls are dropped.
// Lines are split before clustering because measure.Clusters drops controls.
func textEntryUnits(text string) []string {
	text = textEntryNormalizer.Replace(text)
	if text == "" {
		return nil
	}
	var units []string
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			units = append(units, "\n")
		}
		line = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, line)
		units = append(units, measure.Clusters(line)...)
	}
	return units
}

var (
	textEntryNormalizer = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\t", "    ")
	textEntryKeyAliases = strings.NewReplacer("pagedown", "pgdown", "pgdn", "pgdown", "pageup", "pgup")
)

// normalizeTextEntryKey maps page-key aliases to the names the decoder emits.
func normalizeTextEntryKey(key string) string {
	return textEntryKeyAliases.Replace(key)
}

func textEntryBound(name string, bindings []string) bool {
	for _, b := range bindings {
		if normalizeTextEntryKey(b) == name {
			return true
		}
	}
	return false
}

func isTextEntryVerticalKey(name string) bool {
	switch strings.TrimPrefix(name, "shift-") {
	case "up", "down", "pgup", "pgdown":
		return true
	}
	return false
}

// textEntryClass groups units for word selection: 0 word, 1 space, 2 other.
func textEntryClass(unit string) int {
	if unit == "\n" {
		return 3
	}
	if isTextEntryWord(unit) {
		return 0
	}
	if r, _ := utf8.DecodeRuneInString(unit); unicode.IsSpace(r) {
		return 1
	}
	return 2
}

func isTextEntryWord(unit string) bool {
	r, _ := utf8.DecodeRuneInString(unit)
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// SetSubmitKeys replaces the Submit and Newline key bindings, for example to
// swap Enter and Alt+Enter at run time. A nil or empty list restores that
// list's default (see TextEntryOptions).
func (e *TextEntry) SetSubmitKeys(submit, newline []string) {
	e.submitKeys = slices.Clone(submit)
	e.newlineKeys = slices.Clone(newline)
	if len(e.submitKeys) == 0 {
		e.submitKeys = slices.Clone(textEntrySubmitDefault)
	}
	if len(e.newlineKeys) == 0 {
		e.newlineKeys = slices.Clone(textEntryNewlineDefault)
	}
}

// textWidth returns the width the text wraps at in a widget of width by height
// cells, and whether a scrollbar takes the last column. The bar shows when the
// text at the full width needs more than height rows (see scrollbarVisible), and
// then the text wraps one column narrower.
func (e *TextEntry) textWidth(width, height int) (text int, bar bool) {
	if width <= 2 || height <= 0 {
		return width, false
	}
	if scrollbarVisible("", len(e.rows(width)) > height) {
		return width - 1, true
	}
	return width, false
}

// scrollRange returns the row count and the largest scroll offset.
func (e *TextEntry) scrollRange() (rows, maxScroll int) {
	rows = len(e.rows(e.layoutWidth))
	return rows, max(0, rows-max(1, e.layoutHeight))
}

func (e *TextEntry) maxScroll() int {
	_, m := e.scrollRange()
	return m
}

// scrollTo sets the first visible row, clamped. The caret is not followed.
func (e *TextEntry) scrollTo(row int) {
	_, maxScroll := e.scrollRange()
	e.scroll = min(max(0, row), maxScroll)
	e.followCaret = false
}

// pressScrollbar starts a thumb drag on a thumb row, or jumps to the clicked
// track position.
func (e *TextEntry) pressScrollbar(row int) EventResult {
	rows, maxScroll := e.scrollRange()
	start, length := scrollbarUnitThumb(e.barH, rows, e.layoutHeight, e.scroll, maxScroll)
	if scrollbarRowTouchesThumb(row, start, length) {
		e.barDrag.press(scrollbarUnitPointer(row), start, e.scroll)
	} else {
		e.scrollTo(scrollTrackPosition(row, e.barH, maxScroll))
	}
	e.dragging = false
	return Consumed()
}

// pointerOffset maps a pointer row to the scroll offset of the dragged thumb.
func (d *scrollbarDrag) pointerOffset(e *TextEntry, row int) int {
	rows, maxScroll := e.scrollRange()
	_, length := scrollbarUnitThumb(e.barH, rows, e.layoutHeight, e.scroll, maxScroll)
	return scrollbarUnitOffset(e.barH, length, scrollbarUnitPointer(row), d.grab, maxScroll)
}

// mouseCaptureTarget claims the pointer while the scrollbar thumb is dragged,
// so the drag survives leaving the entry (see mouse_capture.go).
func (e *TextEntry) mouseCaptureTarget() (Widget, Rect) {
	if e.barDrag.active || e.pan.active {
		return e, Rect{}
	}
	return nil, Rect{}
}

// endMouseCapture ends a thumb drag; cancel restores the scroll from before the press.
func (e *TextEntry) endMouseCapture(cancel bool) {
	if cancel && e.barDrag.active {
		e.scroll = e.barDrag.start
	}
	if cancel && e.pan.active {
		e.scroll = e.pan.start
	}
	e.barDrag.cancel()
	e.pan.end()
}

// submit calls OnSubmit with the value; without one it ignores the request.
func (e *TextEntry) submit() EventResult {
	if e.onSubmit == nil {
		return Ignored()
	}
	return e.onSubmit(e.Value())
}

// ApplyTheme sets the scrollbar colours from the theme and the colours that
// frame colors can name.
func (e *TextEntry) ApplyTheme(theme ThemeColors) {
	e.theme = theme
	e.scrollbar = theme.ScrollbarStyle()
	if e.scrollbar.Track.BG == ColorReset() {
		e.scrollbar.Track.BG = theme.NormalBG.Color()
	}
	if e.scrollbar.Thumb.BG == ColorReset() {
		e.scrollbar.Thumb.BG = theme.NormalBG.Color()
	}
}
