// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"strings"

	"ubunatic.com/loom/specdefaults"
)

// ScrollbarMode controls when a widget displays its scrollbar.
type ScrollbarMode = specdefaults.ScrollbarMode

const (
	// ScrollbarAuto displays a scrollbar only when content overflows.
	ScrollbarAuto ScrollbarMode = specdefaults.ScrollbarAuto
	// ScrollbarAlways displays a scrollbar regardless of overflow.
	ScrollbarAlways ScrollbarMode = specdefaults.ScrollbarAlways
	// ScrollbarNever hides the scrollbar and does not reserve its column.
	ScrollbarNever ScrollbarMode = specdefaults.ScrollbarNever
)

func scrollbarVisible(mode ScrollbarMode, overflow bool) bool {
	if mode == "" {
		mode = SpeccedDefaults.Scrollbar.Mode
	}
	switch mode {
	case ScrollbarAlways:
		return true
	case ScrollbarNever:
		return false
	default:
		return overflow
	}
}

// ScrollbarStyle controls the visual appearance of scrollbar cells.
type ScrollbarStyle struct {
	Track Style
	Thumb Style
}

// DefaultScrollbarStyle returns terminal-default track and thumb styles.
func DefaultScrollbarStyle() ScrollbarStyle {
	return ScrollbarStyle{Track: Style{Dim: true}, Thumb: Style{Bold: true}}
}

// View is a scrollable list of text lines rendered into a Rect.
// When content exceeds the visible area a specced scroll indicator appears on the
// right edge, proportional to the current scroll position.
type View struct {
	Lines      []string
	Scroll     int   // first visible line index
	OffsetX    int   // first visible display column
	OffsetY    int   // first visible line index (alias for Scroll)
	Height     int   // preferred visible height cap; 0 = len(Lines)
	Style      Style // base style for all lines
	FocusStyle Style // style for all lines when focused (falls back to Style if zero)
	Scrollbar  ScrollbarStyle
	// ScrollbarMode overrides the spec default for this widget.
	ScrollbarMode ScrollbarMode
	focused       bool
	lastH         int // height from last Draw; gates scroll in ConsumeKey
	lastRect      Rect
	drag          scrollbarDrag
	pan           contentPan
}

// Pan moves the view by display columns and lines, clamping at the origin.
func (v *View) Pan(dx, dy int) {
	v.OffsetX = max(0, v.OffsetX+dx)
	v.Scroll = max(0, v.Scroll+dy)
	v.OffsetY = v.Scroll
}

// SetOffset sets the view's display-column and line offsets.
func (v *View) SetOffset(x, y int) {
	v.OffsetX = max(0, x)
	v.Scroll = max(0, y)
	v.OffsetY = v.Scroll
}

// Offset returns the current display-column and line offsets.
func (v *View) Offset() (x, y int) { return v.OffsetX, v.Scroll }

// NewView creates a View from a slice of pre-formatted lines.
func NewView(lines []string) *View {
	return &View{Lines: lines, Scrollbar: DefaultScrollbarStyle()}
}

// Focused reports whether the view currently has input focus.
func (v *View) Focused() bool { return v.focused }

// SetFocus sets whether the view currently has input focus.
func (v *View) SetFocus(focused bool) {
	// Only a real focus loss ends a capture. Containers re-apply focus on every
	// draw, so an unfocused View would otherwise lose its drag on each redraw.
	if !focused && v.focused {
		v.endMouseCapture(true)
	}
	v.focused = focused
}

// mouseCaptureTarget claims the pointer while the scrollbar thumb is dragged
// or the content is panned, so the drag survives leaving the view (see
// mouse_capture.go).
func (v *View) mouseCaptureTarget() (Widget, Rect) {
	if v.drag.active || v.pan.active {
		return v, Rect{}
	}
	return nil, Rect{}
}

// endMouseCapture ends a thumb drag or a pan. cancel restores the offset from
// before the press.
func (v *View) endMouseCapture(cancel bool) {
	if cancel && v.drag.active {
		v.Scroll = v.drag.start
		v.OffsetY = v.Scroll
	}
	if cancel && v.pan.active {
		v.Scroll = v.pan.start
		v.OffsetY = v.Scroll
	}
	v.drag.cancel()
	v.pan.end()
}

// Draw renders visible lines into r. When scrollable, the rightmost column is
// reserved for the scroll indicator and content is truncated one column shorter.
func (v *View) Draw(c *Canvas, r Rect) {
	v.lastH = r.H
	v.lastRect = r
	total := len(v.Lines)
	scrollable := scrollbarVisible(v.ScrollbarMode, total > r.H)

	// Clamp scroll.
	if v.Scroll < 0 {
		v.Scroll = 0
	}
	if total > r.H && v.Scroll > total-r.H {
		v.Scroll = total - r.H
	}
	v.OffsetY = v.Scroll

	// Thumb position in half-row units, proportional to the scroll position.
	thumbStart, thumbLen := 0, 0
	if scrollable {
		thumbStart, thumbLen = scrollbarUnitThumb(r.H, total, r.H, v.Scroll, total-r.H)
	}

	contentW := r.W
	if scrollable {
		contentW = r.W - 1 // reserve rightmost column for indicator
	}

	lineStyle := v.Style
	if v.focused && v.FocusStyle != (Style{}) {
		lineStyle = v.FocusStyle
	}

	for row := 0; row < r.H; row++ {
		y := r.Y + row
		c.PaintSurface(Rect{r.X, y, r.W, 1}, lineStyle)
		lineIdx := v.Scroll + row
		if lineIdx >= 0 && lineIdx < total {
			drawViewLine(c, r.X, y, contentW, v.Lines[lineIdx], v.OffsetX, lineStyle)
		}
	}
	if scrollable {
		for row, cell := range scrollbarColumn(v.Scrollbar, c.ColorProfile, r.H, thumbStart, thumbLen) {
			c.Set(r.X+r.W-1, r.Y+row, cell)
		}
	}
}

func drawViewLine(c *Canvas, x, y, width int, line string, offset int, base Style) {
	col := 0
	out := x
	for _, cell := range ParseANSI(line) {
		if cell.Continuation {
			continue
		}
		cellWidth := StringWidth(cell.Text)
		if cellWidth <= 0 {
			continue
		}
		if col >= offset && out+cellWidth <= x+width {
			style := cell.Style
			if style == (Style{}) {
				style = base
			}
			c.Set(out, y, Cell{Text: cell.Text, Style: style})
			out += cellWidth
		}
		col += cellWidth
		if out >= x+width {
			break
		}
	}
}

// scrollbarCell uses a light track and a solid thumb in the clickable column.
func scrollbarCell(style ScrollbarStyle, thumb bool) Cell {
	if thumb {
		return Cell{Text: SpeccedDefaults.Scrollbar.ForegroundChar, Style: style.Thumb}
	}
	return Cell{Text: SpeccedDefaults.Scrollbar.BackgroundChar, Style: style.Track}
}

// ConsumeKey supports line, half-page, page, and boundary navigation.
func (v *View) ConsumeKey(e KeyEvent) (quit EventResult) {
	maxScroll := len(v.Lines) - v.lastH
	if maxScroll < 0 {
		maxScroll = 0
	}
	key := e.Key
	if key == "" {
		key = e.Text
	}
	page := max(1, v.lastH)
	halfPage := max(1, page/2)
	bindings := SpeccedDefaults.View.Bindings
	switch {
	case e.Is(bindings["up"]...):
		if v.Scroll <= 0 {
			return Ignored()
		}
		v.Scroll--
		v.OffsetY = v.Scroll
	case e.Is(bindings["down"]...):
		if v.Scroll >= maxScroll {
			return Ignored()
		}
		v.Scroll++
		v.OffsetY = v.Scroll
	case e.Is(bindings["left"]...):
		if v.OffsetX <= 0 {
			return Ignored()
		}
		v.OffsetX--
	case e.Is(bindings["right"]...):
		if v.OffsetX >= v.maxOffsetX() {
			return Ignored()
		}
		v.OffsetX++
	case e.Is(bindings["page_down"]...):
		v.Scroll = min(maxScroll, v.Scroll+page)
		v.OffsetY = v.Scroll
	case e.Is(bindings["page_up"]...):
		v.Scroll = max(0, v.Scroll-page)
		v.OffsetY = v.Scroll
	case e.Is(bindings["half_page_down"]...):
		v.Scroll = min(maxScroll, v.Scroll+halfPage)
		v.OffsetY = v.Scroll
	case e.Is(bindings["half_page_up"]...):
		v.Scroll = max(0, v.Scroll-halfPage)
		v.OffsetY = v.Scroll
	case e.Is(bindings["home"]...):
		v.Scroll = 0
		v.OffsetY = v.Scroll
	case e.Is(bindings["end"]...):
		v.Scroll = maxScroll
		v.OffsetY = v.Scroll
	case e.Is(bindings["quit"]...):
		v.endMouseCapture(true)
		return QuitResult()
	default:
		return Ignored()
	}
	return Handled()
}

func (v *View) maxOffsetX() int {
	contentW := v.lastRect.W
	if scrollbarVisible(v.ScrollbarMode, len(v.Lines) > v.lastH) {
		contentW--
	}
	maxWidth := 0
	for _, line := range v.Lines {
		maxWidth = max(maxWidth, StringWidth(stripANSI(line)))
	}
	return max(0, maxWidth-contentW)
}

// ConsumeMouse supports wheel navigation and clicks in the scrollbar track.
func (v *View) ConsumeMouse(e MouseEvent) (quit EventResult) {
	maxScroll := len(v.Lines) - v.lastH
	if maxScroll < 0 {
		maxScroll = 0
	}
	switch e.Action {
	case MouseScrollUp:
		if v.Scroll > 0 {
			v.Scroll--
			v.OffsetY = v.Scroll
		}
	case MouseScrollDown:
		if v.Scroll < maxScroll {
			v.Scroll++
			v.OffsetY = v.Scroll
		}
	case MouseScrollLeft:
		if v.OffsetX > 0 {
			v.OffsetX--
		}
	case MouseScrollRight:
		if v.OffsetX < v.maxOffsetX() {
			v.OffsetX++
		}
	case MousePress:
		v.pan.end()
		if e.Button == MouseLeft && maxScroll > 0 && scrollbarVisible(v.ScrollbarMode, true) && v.lastRect.W > 0 &&
			e.X == v.lastRect.W-1 &&
			e.Y >= 0 && e.Y < v.lastRect.H {
			row := e.Y
			start, thumb := scrollbarUnitThumb(v.lastRect.H, len(v.Lines), v.lastH, v.Scroll, maxScroll)
			if scrollbarRowTouchesThumb(row, start, thumb) {
				v.drag.press(scrollbarUnitPointer(row), start, v.Scroll)
			} else {
				v.Scroll = scrollTrackPosition(row, v.lastRect.H, maxScroll)
				v.OffsetY = v.Scroll
			}
			return Handled()
		}
		reserve := scrollbarVisible(v.ScrollbarMode, len(v.Lines) > v.lastH)
		if panStarts(e, reserve, v.lastRect.W, v.lastRect.H, maxScroll) {
			v.pan.press(e.Y, v.Scroll, v.lastRect.H)
			return Handled()
		}
	case MouseDrag:
		if v.drag.active {
			_, thumb := scrollbarUnitThumb(v.lastRect.H, len(v.Lines), v.lastH, v.Scroll, maxScroll)
			v.Scroll = scrollbarUnitOffset(v.lastRect.H, thumb, scrollbarUnitPointer(e.Y), v.drag.grab, maxScroll)
			v.OffsetY = v.Scroll
			return Handled()
		}
		if v.pan.active {
			v.Scroll = v.pan.offset(e.Y, maxScroll)
			v.OffsetY = v.Scroll
			return Handled()
		}
	case MouseRelease:
		if v.drag.active {
			v.drag.cancel()
			return Handled()
		}
		if v.pan.active {
			v.pan.end()
			return Handled()
		}
	}
	if isWheel(e.Action) {
		return Handled()
	}
	return Ignored()
}

// scrollTrackPosition maps a clicked track row to the viewport's first item.
func scrollTrackPosition(row, rows, maxOffset int) int {
	if rows < 2 || maxOffset <= 0 {
		return 0
	}
	return row * maxOffset / (rows - 1)
}

// stripANSI removes escape sequences from s, returning plain text.
func stripANSI(s string) string {
	var b strings.Builder
	esc := false
	csi := false
	for _, r := range s {
		switch {
		case r == '\x1b':
			esc = true
		case esc && r == '[':
			csi = true
			esc = false
		case csi && r >= 0x40 && r <= 0x7e:
			csi = false
		case esc:
			esc = false
		case !csi:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ContentHeight estimates the required height for this view.
func (v *View) ContentHeight() int {
	if v.Height > 0 && v.Height < len(v.Lines) {
		return v.Height
	}
	return len(v.Lines)
}

// Selected satisfies Paneable; View is read-only and yields no selection.
func (v *View) Selected() (Item, bool) {
	return Item{}, false
}

// Nav satisfies Paneable; View generates no navigation signals.
func (v *View) Nav() Nav {
	return NavNone
}
