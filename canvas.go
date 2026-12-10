// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"strconv"
	"strings"
	"time"
	"unicode"

	"ubunatic.com/loom/measure"
)

// Rect describes a rectangular region within the canvas (0-based, top-left origin).
type Rect struct {
	X, Y int // top-left corner
	W, H int // width and height
}

// Contains reports whether (x, y) falls inside r.
func (r Rect) Contains(x, y int) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Cell is a single terminal cell with printable content and visual style.
// Text should be a single printable character (or empty for a blank cell).
// Wide characters (emoji) occupy two consecutive cells; the right half
// should be stored as an empty Cell with the same style.
type Cell struct {
	Text         string
	Style        Style
	Continuation bool
	// Claim marks the cell as foreground-owned even when it is blank and has
	// the default style. This is useful for widgets whose layout owns a cell
	// without relying on text or style inference.
	Claim bool
	// Surface marks an explicit background painted by PaintSurface. Surface
	// cells remain eligible for decoration while their background is inherited
	// by later foreground writes.
	Surface bool
}

// blank is the default empty cell.
var blank = Cell{Text: " "}

// Canvas is a 2-D frame buffer. Widgets draw into it; Pane flushes it to the terminal.
type Canvas struct {
	cols, rows int
	// ColorProfile is captured when the canvas is created and controls SGR output.
	ColorProfile   ColorProfile
	cells          [][]Cell
	claimed        [][]bool
	composing      bool
	mouseX         int
	mouseY         int
	mouseKnown     bool
	CursorX        int // 0-based column index, -1 if hidden
	CursorY        int // 0-based row index, -1 if hidden
	CursorShape    CursorShape
	CursorShapeSet bool

	prevCells      [][]Cell
	prevCols       int
	prevRows       int
	prevStartRow   int
	prevProfile    ColorProfile
	prevRenderPath measure.RenderPath
	prevCursorX    int
	prevCursorY    int
	hasPrev        bool
}

// NewCanvas allocates a cols×rows canvas filled with blank cells.
func NewCanvas(cols, rows int) *Canvas {
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	cells := make([][]Cell, rows)
	claimed := make([][]bool, rows)
	for y := range cells {
		cells[y] = make([]Cell, cols)
		claimed[y] = make([]bool, cols)
		for x := range cells[y] {
			cells[y][x] = blank
		}
	}
	return &Canvas{cols: cols, rows: rows, cells: cells, claimed: claimed, ColorProfile: DetectColorProfile(), CursorX: -1, CursorY: -1}
}

// SubCanvas returns an independent canvas containing the requested region.
// Its local origin (0, 0) corresponds to (r.X, r.Y) in c. Cells outside c's
// bounds remain blank, and changes to the returned canvas do not affect c.
func (c *Canvas) SubCanvas(r Rect) *Canvas {
	sub := NewCanvas(r.W, r.H)
	if c == nil || r.W <= 0 || r.H <= 0 {
		return sub
	}
	sub.ColorProfile = c.ColorProfile
	for sy := 0; sy < r.H && sy < sub.rows; sy++ {
		py := r.Y + sy
		if py < 0 || py >= c.rows {
			continue
		}
		for sx := 0; sx < r.W && sx < sub.cols; sx++ {
			px := r.X + sx
			if px < 0 || px >= c.cols {
				continue
			}
			cell := c.cells[py][px]
			if cell.Continuation {
				if sx == 0 || sub.cells[sy][sx-1].Continuation || StringWidth(sub.cells[sy][sx-1].Text) < 2 {
					sub.cells[sy][sx] = blank
					continue
				}
			}
			if StringWidth(cell.Text) >= 2 && (sx+1 >= sub.cols || px+1 >= c.cols || !c.cells[py][px+1].Continuation) {
				sub.cells[sy][sx] = blank
				continue
			}
			sub.cells[sy][sx] = cell
			sub.claimed[sy][sx] = c.claimed[py][px]
		}
	}
	if c.CursorX >= r.X && c.CursorX < r.X+r.W && c.CursorY >= r.Y && c.CursorY < r.Y+r.H {
		sub.CursorX = c.CursorX - r.X
		sub.CursorY = c.CursorY - r.Y
		sub.CursorShape, sub.CursorShapeSet = c.CursorShape, c.CursorShapeSet
	}
	return sub
}

// Blit copies src into c with its top-left corner at (dstX, dstY). The copy is
// clipped to c's bounds; wide glyphs are copied only when both cells fit.
func (c *Canvas) Blit(src *Canvas, dstX, dstY int) {
	if c == nil || src == nil {
		return
	}
	for sy := 0; sy < src.rows; sy++ {
		for sx := 0; sx < src.cols; sx++ {
			cell := src.cells[sy][sx]
			if cell.Continuation {
				continue
			}
			dx, dy := dstX+sx, dstY+sy
			width := StringWidth(cell.Text)
			if width >= 2 {
				if sx+1 >= src.cols || !src.cells[sy][sx+1].Continuation || dx < 0 || dx+1 >= c.cols || dy < 0 || dy >= c.rows {
					continue
				}
				c.clearCellAt(dx, dy)
				c.clearCellAt(dx+1, dy)
				c.cells[dy][dx] = cell
				c.cells[dy][dx+1] = src.cells[sy][sx+1]
				c.claimed[dy][dx] = src.claimed[sy][sx]
				c.claimed[dy][dx+1] = src.claimed[sy][sx+1]
				continue
			}
			if dx < 0 || dx >= c.cols || dy < 0 || dy >= c.rows {
				continue
			}
			c.clearCellAt(dx, dy)
			c.cells[dy][dx] = cell
			c.claimed[dy][dx] = src.claimed[sy][sx]
		}
	}
	if src.CursorX >= 0 && src.CursorY >= 0 {
		cx := dstX + src.CursorX
		cy := dstY + src.CursorY
		if cx >= 0 && cx < c.cols && cy >= 0 && cy < c.rows {
			c.CursorX = cx
			c.CursorY = cy
			c.CursorShape, c.CursorShapeSet = src.CursorShape, src.CursorShapeSet
		}
	}
}

func (c *Canvas) clearCellAt(x, y int) {
	if c.cells[y][x].Continuation && x > 0 {
		c.cells[y][x-1] = blank
		c.claimed[y][x-1] = false
	}
	if x+1 < c.cols && c.cells[y][x+1].Continuation {
		c.cells[y][x+1] = blank
		c.claimed[y][x+1] = false
	}
	c.cells[y][x] = blank
	c.claimed[y][x] = false
}

// Cols returns the canvas width.
func (c *Canvas) Cols() int { return c.cols }

// Rows returns the canvas height.
func (c *Canvas) Rows() int { return c.rows }

// Bounds returns a Rect covering the full canvas.
func (c *Canvas) Bounds() Rect { return Rect{W: c.cols, H: c.rows} }

// PaintSurface paints a background surface without claiming its cells from
// the decoration layer.
func (c *Canvas) PaintSurface(r Rect, style Style) {
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			c.set(x, y, Cell{Text: " ", Style: style, Surface: true}, false)
		}
	}
}

// PaintDefaultSurface is a weak version of PaintSurface: it skips cells that
// already carry an explicit surface paint (Surface flag set and BG non-reset),
// preserving a parent's PaintSurface (e.g. Grid FocusBG or an ambient canvas
// background). Cells with foreground content or no surface are overwritten,
// clearing stale content from a previous frame. When a widget is drawn
// standalone on a blank canvas the default surface shows the theme's normal
// background, satisfying ticket 222. Explicit surfaces such as Dialog and Popup
// should use PaintSurface instead.
func (c *Canvas) PaintDefaultSurface(r Rect, style Style) {
	for y := r.Y; y < r.Y+r.H; y++ {
		if y < 0 || y >= c.rows {
			continue
		}
		for x := r.X; x < r.X+r.W; x++ {
			if x < 0 || x >= c.cols {
				continue
			}
			existing := c.cells[y][x]
			// Skip cells that are already owned by an explicit surface (e.g. a
			// parent's PaintSurface). Both the Surface flag and a non-reset BG must
			// be set — a bare Surface=true with ColorReset means no colour was
			// established yet, and we should still paint.
			if existing.Surface && existing.Style.BG != ColorReset() {
				continue
			}
			c.set(x, y, Cell{Text: " ", Style: style, Surface: true}, false)
		}
	}
}

// PaintForeground paints content that owns its cell, including an explicitly
// blank cell via Claim.
func (c *Canvas) PaintForeground(x, y int, cell Cell) {
	cell.Claim = true
	cell.Surface = false
	c.set(x, y, cell, true)
}

// PaintDecoration paints only into cells available to the decoration layer.
// It is safe to call during or outside ComposeBackground.
func (c *Canvas) PaintDecoration(x, y int, cell Cell) {
	if !c.IsEligibleBackground(x, y) {
		return
	}
	cell.Claim = false
	cell.Surface = false
	c.set(x, y, cell, false)
}

// Set places a single cell at (x, y). Out-of-bounds writes are silently dropped.
// Writing the lead cell of a wide grapheme automatically propagates its Style
// to its Continuation cell(s); callers transforming cells across a span (such
// as selection highlighting) should skip Continuation cells so styles are not
// toggled twice.
func (c *Canvas) Set(x, y int, cell Cell) {
	c.set(x, y, cell, true)
}

func (c *Canvas) set(x, y int, cell Cell, claim bool) {
	if !useFastANSI() {
		c.setOld(x, y, cell, claim)
		return
	}
	c.setNew(x, y, cell, claim)
}

func (c *Canvas) setOld(x, y int, cell Cell, claim bool) {
	if x < 0 || x >= c.cols || y < 0 || y >= c.rows {
		return
	}
	if c.composing && !c.IsEligibleBackground(x, y) {
		return
	}
	if !cell.Claim && (cell.Text == "" || cell.Text == " ") &&
		cell.Style.BG == ColorReset() && c.cells[y][x].Style.BG != ColorReset() {
		cell.Style.BG = c.cells[y][x].Style.BG
		cell.Surface = cell.Surface || c.cells[y][x].Surface
	}
	if claim && !cell.Surface {
		c.claimed[y][x] = true
	}
	if cell.Continuation {
		if x > 0 && (c.cells[y][x-1].Continuation || StringWidth(c.cells[y][x-1].Text) >= 2) {
			c.cells[y][x] = cell
		}
		return
	}
	clusters := textClusters(cell.Text)
	cell.Text = " "
	if len(clusters) > 0 {
		cell.Text = clusters[0]
	}
	w := StringWidth(cell.Text)
	if w >= 2 && x+w-1 >= c.cols {
		return
	}
	// A reset background inherits the surface below, except for cells painted
	// with PaintForeground, which keep the terminal default.
	if !cell.Claim && cell.Style.BG == ColorReset() && c.cells[y][x].Style.BG != ColorReset() {
		cell.Style.BG = c.cells[y][x].Style.BG
	}
	clear := func(col int) {
		if c.cells[y][col].Continuation && col > 0 {
			c.cells[y][col-1] = blank
		}
		if col+1 < c.cols && c.cells[y][col+1].Continuation {
			c.cells[y][col+1] = blank
		}
		c.cells[y][col] = blank
	}
	clear(x)
	for k := 1; k < w; k++ {
		clear(x + k)
	}
	c.cells[y][x] = cell
	for k := 1; k < w && x+k < c.cols; k++ {
		cont := cell
		cont.Continuation = true
		c.cells[y][x+k] = cont
	}
}

func (c *Canvas) setNew(x, y int, cell Cell, claim bool) {
	if x < 0 || x >= c.cols || y < 0 || y >= c.rows {
		return
	}
	if c.composing && !c.IsEligibleBackground(x, y) {
		return
	}
	// A blank cell without an explicit background inherits the surface
	// already present at this coordinate, including its decoration
	// eligibility. This must happen before the claim check below so a blank
	// cell merged up from a nested canvas (e.g. Box -> child widget) keeps
	// the Surface marker its inherited color came from, instead of looking
	// like claimed foreground content one level up.
	if !cell.Claim && (cell.Text == "" || cell.Text == " ") &&
		cell.Style.BG == ColorReset() && c.cells[y][x].Style.BG != ColorReset() {
		cell.Style.BG = c.cells[y][x].Style.BG
		cell.Surface = cell.Surface || c.cells[y][x].Surface
	}
	// A blank cell with the default background is transparent foreground
	// surface. Containers commonly paint these cells to establish their
	// bounds, but they must not hide a composited background. Text, explicit
	// background colors, and attributes remain foreground-owned.
	if claim && !cell.Surface {
		c.claimed[y][x] = true
	}
	if cell.Continuation {
		// Only a real wide lead may own a continuation cell.
		if x > 0 && (c.cells[y][x-1].Continuation || StringWidth(c.cells[y][x-1].Text) >= 2) {
			c.cells[y][x] = cell
		}
		return
	}
	var w int
	if len(cell.Text) == 1 && cell.Text[0] >= 0x20 && cell.Text[0] <= 0x7e {
		w = 1
	} else if len(cell.Text) == 0 {
		cell.Text = " "
		w = 1
	} else {
		clusters := textClusters(cell.Text)
		cell.Text = " "
		if len(clusters) > 0 {
			cell.Text = clusters[0]
		}
		w = StringWidth(cell.Text)
	}
	if w >= 2 && x+w-1 >= c.cols {
		return
	}
	// A foreground cell without an explicit background inherits the surface
	// already present at this coordinate. This is what lets a child canvas
	// paint decoration without erasing its parent's colored surface.
	// Same rule as setOld: PaintForeground keeps the terminal default background.
	if !cell.Claim && cell.Style.BG == ColorReset() && c.cells[y][x].Style.BG != ColorReset() {
		cell.Style.BG = c.cells[y][x].Style.BG
	}
	// Erase both halves of any previous wide glyph touched by this write.
	clear := func(col int) {
		if c.cells[y][col].Continuation && col > 0 {
			c.cells[y][col-1] = blank
		}
		if col+1 < c.cols && c.cells[y][col+1].Continuation {
			c.cells[y][col+1] = blank
		}
		c.cells[y][col] = blank
	}
	clear(x)
	for k := 1; k < w; k++ {
		clear(x + k)
	}
	c.cells[y][x] = cell
	for k := 1; k < w && x+k < c.cols; k++ {
		c.cells[y][x+k] = Cell{Style: cell.Style, Continuation: true}
	}
}

// IsEligibleBackground reports whether a cell may be filled by a background
// compositor. Cells written by the foreground, wide-rune continuations, and
// the active cursor are protected.
func (c *Canvas) IsEligibleBackground(x, y int) bool {
	if x < 0 || x >= c.cols || y < 0 || y >= c.rows {
		return false
	}
	if c.claimed[y][x] || (x == c.CursorX && y == c.CursorY) {
		return false
	}
	return !c.Get(x, y).Continuation
}

// ComposeBackground renders a background only into cells not claimed by the
// foreground pass. The canvas cursor is restored even if the effect changes
// it accidentally, keeping cursor ownership with the foreground renderer.
func (c *Canvas) ComposeBackground(background Background, area Rect, now time.Time) {
	if c == nil || background == nil {
		return
	}
	cursorX, cursorY := c.CursorX, c.CursorY
	c.composing = true
	defer func() {
		c.composing = false
		c.CursorX, c.CursorY = cursorX, cursorY
	}()
	if animated, ok := background.(AnimatedBackground); ok {
		animated.DrawBackgroundAt(c, area, now)
		return
	}
	background.DrawBackground(c, area)
}

// Get returns the cell at (x, y), or blank for out-of-bounds coordinates.
func (c *Canvas) Get(x, y int) Cell {
	if x >= 0 && x < c.cols && y >= 0 && y < c.rows {
		return c.cells[y][x]
	}
	return blank
}

// Fill fills the rectangle r with cell. Clips to canvas bounds.
func (c *Canvas) Fill(r Rect, cell Cell) {
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			c.Set(x, y, cell)
		}
	}
}

// ClearRect resets cells in r without inheriting their previous surface style.
func (c *Canvas) ClearRect(r Rect) {
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			if x < 0 || x >= c.cols || y < 0 || y >= c.rows {
				continue
			}
			c.cells[y][x] = blank
			c.claimed[y][x] = false
		}
	}
}

// Write renders text starting at (x, y) using style, advancing x for each rune.
// Returns the number of columns consumed. Clips at canvas right edge.
// Correctly handles wide characters (emojis) by creating continuation cells.
func (c *Canvas) Write(x, y int, text string, style Style) int {
	col := x
	for _, cluster := range textClusters(text) {
		w := StringWidth(cluster)
		if col+w > c.cols {
			break
		}
		if col >= 0 {
			c.Set(col, y, Cell{Text: cluster, Style: style})
		}
		col += w
	}
	return col - x
}

// WriteDefault is Write for normal text over a default surface: the style's
// BG is dropped so every cell inherits the surface below (a parent's
// PaintSurface, or the widget's own PaintDefaultSurface when standalone).
// Selected or highlighted text should keep its BG and use Write.
func (c *Canvas) WriteDefault(x, y int, text string, style Style) int {
	style.BG = ColorReset()
	return c.Write(x, y, text, style)
}

// WriteANSI renders ANSI-formatted text starting at (x, y), preserving inline
// colors and styles from SGR escape sequences. Returns the number of columns
// consumed. Clips at canvas right edge and bottom.
func (c *Canvas) WriteANSI(x, y int, text string) int {
	if x >= c.cols || y >= c.rows || x < 0 {
		return 0
	}

	cells := ParseANSI(text)
	col := x
	for _, cell := range cells {
		if col >= c.cols || y >= c.rows {
			break
		}

		// Skip continuation cells from ParseANSI; Set will create them automatically
		if cell.Continuation {
			continue
		}

		w := StringWidth(cell.Text)
		if col+w > c.cols {
			break
		}

		c.Set(col, y, cell)
		col += w
	}

	return col - x
}

// Row renders row y as an ANSI string, resetting style at the end.
// Returns an empty string for out-of-range rows.
func (c *Canvas) Row(y int) string {
	if y < 0 || y >= c.rows {
		return ""
	}
	var b strings.Builder
	writeCellRun(&b, c.cells[y], 0, c.cols, c.ColorProfile, measure.ActiveRenderPath(), true)
	return b.String()
}

func writeCellRun(b *strings.Builder, row []Cell, startX, endX int, profile ColorProfile, renderPath measure.RenderPath, alwaysReset bool) {
	var styleBuf [80]byte
	var cur Style
	vteNeedPad := false
	isVTE := renderPath == measure.RenderPathVTE
	for x := startX; x < endX; x++ {
		cell := row[x]
		if cell.Continuation {
			if vteNeedPad {
				if cell.Style != cur {
					b.Write(cell.Style.AppendANSIFor(styleBuf[:0], profile))
					cur = cell.Style
				}
				b.WriteByte(' ')
				vteNeedPad = false
			}
			continue
		}
		vteNeedPad = false
		if isVTE && measure.VTEMode(cell.Text) == "pad-1" {
			vteNeedPad = true
		}
		if cell.Style != cur {
			b.Write(cell.Style.AppendANSIFor(styleBuf[:0], profile))
			cur = cell.Style
		}
		if text := safeCellText(cell.Text); text == "" {
			b.WriteByte(' ')
		} else {
			b.WriteString(text)
		}
	}
	if alwaysReset || cur != (Style{}) {
		b.WriteString("\x1b[0m") // reset so colors don't bleed
	}
}

// InvalidateFlush forces the next FlushWithConfig call on this canvas to emit
// a full repaint instead of a cell-level diff. Call this whenever external
// terminal state becomes unknown (for example after switching screens).
func (c *Canvas) InvalidateFlush() {
	c.hasPrev = false
}

func cellsEqual(a, b Cell) bool {
	return a.Text == b.Text && a.Style == b.Style && a.Continuation == b.Continuation
}

func (c *Canvas) canDiffFlush(startRow int, renderPath measure.RenderPath) bool {
	return c.hasPrev &&
		c.prevCols == c.cols &&
		c.prevRows == c.rows &&
		c.prevStartRow == startRow &&
		c.prevProfile == c.ColorProfile &&
		c.prevRenderPath == renderPath
}

func (c *Canvas) hasAnyDiff() bool {
	for y := 0; y < c.rows; y++ {
		curRow, prevRow := c.cells[y], c.prevCells[y]
		for x := 0; x < c.cols; x++ {
			if !cellsEqual(curRow[x], prevRow[x]) {
				return true
			}
		}
	}
	return false
}

func (c *Canvas) savePrevFrame(startRow int, renderPath measure.RenderPath) {
	if c.prevRows != c.rows || c.prevCols != c.cols || len(c.prevCells) != c.rows {
		c.prevCells = make([][]Cell, c.rows)
		for y := 0; y < c.rows; y++ {
			c.prevCells[y] = make([]Cell, c.cols)
		}
		c.prevCols = c.cols
		c.prevRows = c.rows
	}
	for y := 0; y < c.rows; y++ {
		copy(c.prevCells[y], c.cells[y])
	}
	c.prevStartRow = startRow
	c.prevProfile = c.ColorProfile
	c.prevRenderPath = renderPath
	c.prevCursorX = c.CursorX
	c.prevCursorY = c.CursorY
	c.hasPrev = true
}

func appendCUP(b *strings.Builder, row, col int) {
	var buf [32]byte
	p := append(buf[:0], "\x1b["...)
	p = strconv.AppendInt(p, int64(row), 10)
	p = append(p, ';')
	p = strconv.AppendInt(p, int64(col), 10)
	p = append(p, 'H')
	b.Write(p)
}

func writeDiffRow(sink interface{ WriteString(string) (int, error) }, curRow, prevRow []Cell, termRow int, profile ColorProfile, renderPath measure.RenderPath) {
	cols := len(curRow)
	var run strings.Builder
	x := 0
	for x < cols {
		if cellsEqual(curRow[x], prevRow[x]) {
			x++
			continue
		}
		runStart := x
		for runStart > 0 && curRow[runStart].Continuation {
			runStart--
		}
		runEnd := x + 1
		for runEnd < cols {
			if !cellsEqual(curRow[runEnd], prevRow[runEnd]) || curRow[runEnd].Continuation {
				runEnd++
				continue
			}
			// Coalesce short unchanged gaps (<= 8 cells) to avoid extra CUP+reset overhead.
			nextDirty := -1
			limit := min(cols, runEnd+9)
			for k := runEnd + 1; k < limit; k++ {
				if !cellsEqual(curRow[k], prevRow[k]) {
					nextDirty = k
					break
				}
			}
			if nextDirty >= 0 {
				runEnd = nextDirty + 1
				continue
			}
			break
		}
		run.Reset()
		appendCUP(&run, termRow, runStart+1)
		writeCellRun(&run, curRow, runStart, runEnd, profile, renderPath, false)
		sink.WriteString(run.String()) //nolint:errcheck
		x = runEnd
	}
}

// Flush writes all rows to out using absolute cursor positioning.
// startRow is the 1-based terminal row of the canvas top-left corner.
func (c *Canvas) Flush(out interface{ WriteString(string) (int, error) }, startRow int) {
	c.FlushWithClear(out, startRow, 0)
}

// FlushWithClear writes the complete canvas as one synchronized terminal
// update using the default resize rendering configuration. clearRows requests
// additional rows below the canvas to be erased; this is used when a resize
// shrinks the pane without exposing a blank intermediate frame.
func (c *Canvas) FlushWithClear(out interface{ WriteString(string) (int, error) }, startRow, clearRows int) {
	c.FlushWithConfig(out, startRow, clearRows, DefaultResizeConfig())
}

// FlushWithConfig writes the canvas to out with the provided resize rendering
// switches (atomic buffered flush, per-row clearing, synchronized output).
// After the first flush, subsequent flushes with matching dimensions, startRow,
// color profile, and render path emit only changed cell runs unless invalidated.
func (c *Canvas) FlushWithConfig(out interface{ WriteString(string) (int, error) }, startRow, clearRows int, cfg ResizeConfig) {
	renderPath := measure.ActiveRenderPath()
	diffMode := c.canDiffFlush(startRow, renderPath)
	nowCursorVisible := c.CursorX >= 0 && c.CursorY >= 0
	wasCursorVisible := c.prevCursorX >= 0 && c.prevCursorY >= 0
	cursorChanged := !diffMode ||
		wasCursorVisible != nowCursorVisible ||
		(nowCursorVisible && (c.CursorX != c.prevCursorX || c.CursorY != c.prevCursorY))

	hasCellDiff := true
	if diffMode {
		hasCellDiff = c.hasAnyDiff()
		if !hasCellDiff && clearRows == 0 && !cursorChanged {
			return
		}
	}

	var b strings.Builder
	var sink interface{ WriteString(string) (int, error) } = &b
	if !cfg.AtomicFlush {
		sink = out
	}

	if cfg.SynchronizedOutput {
		sink.WriteString("\x1b[?2026h") //nolint:errcheck
	}
	if diffMode {
		if hasCellDiff {
			for y := 0; y < c.rows; y++ {
				writeDiffRow(sink, c.cells[y], c.prevCells[y], startRow+y, c.ColorProfile, renderPath)
			}
		}
	} else {
		var rowBuf strings.Builder
		for y := 0; y < c.rows; y++ {
			rowBuf.Reset()
			appendCUP(&rowBuf, startRow+y, 1)
			if cfg.RowClear {
				// With DECAWM disabled, writing the rightmost cell leaves the
				// cursor on that cell. EL after drawing would erase the border.
				rowBuf.WriteString("\x1b[K")
			}
			writeCellRun(&rowBuf, c.cells[y], 0, c.cols, c.ColorProfile, renderPath, true)
			sink.WriteString(rowBuf.String()) //nolint:errcheck
		}
	}
	if clearRows > 0 {
		var clearBuf strings.Builder
		for y := 0; y < clearRows; y++ {
			clearBuf.Reset()
			appendCUP(&clearBuf, startRow+c.rows+y, 1)
			clearBuf.WriteString("\x1b[2K")
			sink.WriteString(clearBuf.String()) //nolint:errcheck
		}
	}
	if nowCursorVisible {
		if !diffMode || hasCellDiff || clearRows > 0 || cursorChanged {
			var curBuf strings.Builder
			appendCUP(&curBuf, startRow+c.CursorY, c.CursorX+1)
			if !diffMode || !wasCursorVisible {
				curBuf.WriteString("\x1b[?25h")
			}
			sink.WriteString(curBuf.String()) //nolint:errcheck
		}
	} else if !diffMode || wasCursorVisible {
		// No prompt on this frame: hide the hardware cursor so it doesn't linger
		// as a stray block after the last drawn cell.
		sink.WriteString("\x1b[?25l") //nolint:errcheck
	}
	if cfg.SynchronizedOutput {
		sink.WriteString("\x1b[?2026l") //nolint:errcheck
	}
	if cfg.AtomicFlush {
		out.WriteString(b.String()) //nolint:errcheck
	}
	c.savePrevFrame(startRow, renderPath)
}

// Clear resets every cell in the canvas to blank and hides the cursor. The
// cursor is reset each frame so a widget that wants it visible must set it
// during Draw; otherwise a prompt-less page (e.g. a View) would inherit a stale
// cursor position from the previous frame and leave a stray block on screen.
func (c *Canvas) Clear() {
	for y := range c.cells {
		for x := range c.cells[y] {
			c.cells[y][x] = blank
			c.claimed[y][x] = false
		}
	}
	c.CursorX = -1
	c.CursorY = -1
	c.CursorShapeSet = false
}

// ── Border Drawing Primitives ────────────────────────────────────────────

// DrawBorder paints the border of a rectangle using the specified style.
// The border is clipped to the canvas bounds. Rectangles smaller than 2×2
// are not drawn.
func (c *Canvas) DrawBorder(r Rect, style BoxBorderStyle, s Style) {
	if r.W < 2 || r.H < 2 {
		return
	}

	border, err := getBoxBorderGlyphs(style)
	if err != nil {
		// Fall back to sharp style on error
		border, _ = getBoxBorderGlyphs(BoxBorderStyleSharp)
	}

	// Clip to canvas bounds
	x0 := r.X
	x1 := r.X + r.W - 1
	y0 := r.Y
	y1 := r.Y + r.H - 1

	// Top and bottom edges
	for x := x0 + 1; x < x1; x++ {
		c.Set(x, y0, Cell{Text: border.Horizontal, Style: s})
		c.Set(x, y1, Cell{Text: border.Horizontal, Style: s})
	}

	// Left and right edges
	for y := y0 + 1; y < y1; y++ {
		c.Set(x0, y, Cell{Text: border.Vertical, Style: s})
		c.Set(x1, y, Cell{Text: border.Vertical, Style: s})
	}

	// Corners
	c.Set(x0, y0, Cell{Text: border.TopLeft, Style: s})
	c.Set(x1, y0, Cell{Text: border.TopRight, Style: s})
	c.Set(x0, y1, Cell{Text: border.BottomLeft, Style: s})
	c.Set(x1, y1, Cell{Text: border.BottomRight, Style: s})
}

// DrawBox paints a border with an optional left-aligned title.
// The title is display-width aware and truncated with an ellipsis (…) if it
// does not fit. Multi-byte runes and combining marks are never split.
// Rectangles smaller than 2×2 are not drawn.
func (c *Canvas) DrawBox(r Rect, style BoxBorderStyle, title string, s Style) {
	if r.W < 2 || r.H < 2 {
		return
	}

	// Draw the border first
	c.DrawBorder(r, style, s)

	// Write title if present
	if title != "" {
		// Title position: top edge, starting at (r.X+1, r.Y)
		// Available width: r.W - 2 (excluding corners)
		titleX := r.X + 1
		titleY := r.Y

		// Build title string with spacing
		titleStr := " " + title + " "

		// Fit the title into available space using cluster-aware truncation
		availableWidth := r.W - 2
		if StringWidth(titleStr) <= availableWidth {
			// Title fits completely
			c.Write(titleX, titleY, titleStr, s)
		} else {
			// Title needs truncation with ellipsis
			fit := 0
			for _, cluster := range textClusters(titleStr) {
				clusterWidth := StringWidth(cluster)
				// Reserve 1 cell for ellipsis
				if fit+clusterWidth >= availableWidth-1 {
					break
				}
				n := c.Write(titleX+fit, titleY, cluster, s)
				if n <= 0 {
					break
				}
				fit += clusterWidth
			}
			// Add ellipsis if there's room
			if fit < availableWidth {
				c.Write(titleX+fit, titleY, "…", s)
			}
		}
	}
}

// RuneWidth returns the visual column width of a single rune.
func RuneWidth(r rune) int {
	return measure.RuneWidth(r)
}

// StringWidth returns the visual column width of a string.
func StringWidth(s string) int {
	return measure.StringWidth(s)
}

// plainTerminalText removes terminal instructions from untrusted text. Styles
// are supplied through Style, not embedded control sequences. Unterminated
// control strings consume the remainder rather than leaking terminal commands.
func plainTerminalText(s string) string {
	return strings.Join(measure.Clusters(s), "")
}

// textClusters keeps base runes, combining marks, and emoji ZWJ sequences together.
// Leading combining marks are dropped: they must not attach outside the region.
// safeCellText drops control runes (C0 incl. ESC, DEL, C1) from cell text so
// a cell can never emit terminal control bytes, whatever path filled it.
// Controls have zero width, so dropping them keeps the row geometry; a cell
// left empty is written as a blank by the caller.
func safeCellText(s string) string {
	clean := true
	for i := 0; i < len(s); i++ {
		if b := s[i]; b < 0x20 || b == 0x7f || (b == 0xc2 && i+1 < len(s) && s[i+1] >= 0x80 && s[i+1] <= 0x9f) {
			clean = false
			break
		}
	}
	if clean {
		return s
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

func textClusters(text string) []string {
	return measure.Clusters(text)
}
