// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package monitor

import (
	"fmt"
	"strings"

	"ubunatic.com/loom"
)

// Layout at 80x24, in rows from the top of the pane:
//
//	0       header: title and event counts
//	1-8     keyboard box (6 keycap rows)
//	9-15    touchpad box (left) and mouse box (right)
//	16-22   event log box, newest line at the bottom while following
//	23      footer: quit keys and scroll hints
const (
	keyboardRows = 6
	keyboardTop  = 1
	lowerTop     = keyboardTop + keyboardRows + 2
	lowerRows    = 7
	logTop       = lowerTop + lowerRows
	touchpadCols = 30
	labelCols    = 10 // width of the field label in the touchpad and mouse boxes
	keyCols      = 4  // a keycap is three columns plus one gap column
	keyLabelCols = keyCols - 1
	spaceCols    = 10
	keyGap       = 2 // columns between the main keys and the navigation block
	keyboardLeft = 2 // column of the first keycap inside the box
)

// mainKeys lays out the letter block, one slice per keycap row.
var mainKeys = [keyboardRows][]string{
	{"esc", "f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12"},
	{"`", "1", "2", "3", "4", "5", "6", "7", "8", "9", "0", "-", "=", "backspace"},
	{"tab", "q", "w", "e", "r", "t", "y", "u", "i", "o", "p", "[", "]", `\`},
	{"caps", "a", "s", "d", "f", "g", "h", "j", "k", "l", ";", "'", "enter"},
	{"shift", "z", "x", "c", "v", "b", "n", "m", ",", ".", "/", "shift"},
	{"ctrl", "alt", "space", "alt", "ctrl"},
}

// navKeys lays out the navigation cluster to the right of mainKeys. An empty
// id leaves a blank gap.
var navKeys = [4][]string{
	{"insert", "home", "pgup"},
	{"delete", "end", "pgdown"},
	{"", "up", ""},
	{"left", "down", "right"},
}

// capLabels are the keycap labels that are not the key id cut to three columns.
var capLabels = map[string]string{
	"backspace": "bsp", "enter": "ent", "caps": "cap", "shift": "sft", "ctrl": "ctl",
	"space": "", "insert": "ins", "delete": "del", "home": "hom", "end": "end",
	"pgup": "pgu", "pgdown": "pgd", "up": "^", "down": "v", "left": "<", "right": ">",
}

// Root is the monitor widget. It feeds every event to its Model and draws the
// Model's state. It is the only widget of `loom monitor`.
type Root struct {
	model  *Model
	theme  loom.ThemeColors
	logBox loom.Rect // log box in pane cells, recorded by Draw for wheel routing
}

// NewRoot returns the monitor widget over m with the default theme.
func NewRoot(m *Model) *Root {
	return &Root{model: m, theme: loom.DefaultTheme()}
}

// ApplyTheme sets the colours used by the next Draw.
func (r *Root) ApplyTheme(t loom.ThemeColors) { r.theme = t }

// PaneRequest asks for 1003 mouse tracking, resizes and quit handling: the
// monitor owns F10 and Ctrl+C, which quit only on the second press.
func (r *Root) PaneRequest() loom.PaneRequest {
	return loom.PaneRequest{Mouse: 1003, Resizeable: true, MaxCols: 0, OwnsQuit: true}
}

// ConsumeKey logs the key and moves the log with PgUp, PgDn, Home and End.
// It quits on the second quit key within the quit window.
func (r *Root) ConsumeKey(e loom.KeyEvent) loom.EventResult {
	if r.model.Key(e) {
		return loom.QuitResult()
	}
	page := max(r.model.logHeight-1, 1)
	switch e.Key {
	case "pgup":
		r.model.ScrollLog(-page)
	case "pgdown":
		r.model.ScrollLog(page)
	case "home":
		r.model.ScrollLog(-len(r.model.log))
	case "end":
		r.model.ScrollLog(len(r.model.log))
	}
	return loom.Handled()
}

// ConsumeMouse logs the report. A vertical wheel over the log also scrolls it.
func (r *Root) ConsumeMouse(e loom.MouseEvent) loom.EventResult {
	r.model.Mouse(e)
	if !r.logBox.Contains(e.X, e.Y) {
		return loom.Handled()
	}
	switch e.Action {
	case loom.MouseScrollUp:
		r.model.ScrollLog(-1)
	case loom.MouseScrollDown:
		r.model.ScrollLog(1)
	}
	return loom.Handled()
}

// ConsumePaste logs one bracketed paste.
func (r *Root) ConsumePaste(e loom.PasteEvent) loom.EventResult {
	r.model.Paste(e.Text)
	return loom.Handled()
}

// Draw renders the monitor into area. It draws into a local canvas and blits
// it, so nothing lands outside area even at tiny sizes.
func (r *Root) Draw(c *loom.Canvas, area loom.Rect) {
	local := loom.NewCanvas(area.W, area.H)
	bounds := local.Bounds()
	r.model.Resize(bounds.W, bounds.H)

	t := r.theme
	local.PaintSurface(bounds, loom.Style{FG: t.NormalFG.Color(), BG: t.NormalBG.Color()})
	r.drawHeader(local, bounds)

	keyboard := loom.Rect{X: 0, Y: keyboardTop, W: bounds.W, H: keyboardRows + 2}
	touch := loom.Rect{X: 0, Y: lowerTop, W: min(touchpadCols, bounds.W/2), H: lowerRows}
	mouse := loom.Rect{X: touch.W, Y: lowerTop, W: bounds.W - touch.W, H: lowerRows}
	logBox := loom.Rect{X: 0, Y: logTop, W: bounds.W, H: max(bounds.H-logTop-1, 0)}
	r.logBox = logBox

	r.drawKeyboard(local, keyboard)
	r.drawTouchpad(local, touch)
	r.drawMouse(local, mouse)
	r.drawLog(local, logBox)
	r.drawFooter(local, bounds)

	c.Blit(local, area.X, area.Y)
}

func (r *Root) drawHeader(c *loom.Canvas, bounds loom.Rect) {
	t := r.theme
	m := r.model
	st := loom.Style{FG: t.HeaderFG.Color(), BG: t.HeaderBG.Color()}
	c.Fill(loom.Rect{X: 0, Y: 0, W: bounds.W, H: 1}, loom.Cell{Text: " ", Style: st})
	text := fmt.Sprintf("loom monitor  keys %d  reports %d  mouse %d  wheel %d  paste %d  resize %d",
		m.counts.Keys, m.counts.Reports, m.counts.Mouse, m.counts.Wheel, m.counts.Paste, m.counts.Resize)
	c.Write(0, 0, loom.TruncateText(text, bounds.W, "…"), st)
}

func (r *Root) drawFooter(c *loom.Canvas, bounds loom.Rect) {
	t := r.theme
	st := loom.Style{FG: t.StatusFG.Color(), BG: t.StatusBG.Color()}
	y := bounds.H - 1
	if y < 0 {
		return
	}
	c.Fill(loom.Rect{X: 0, Y: y, W: bounds.W, H: 1}, loom.Cell{Text: " ", Style: st})
	text := "Ctrl+Q or F10 twice quits | PgUp PgDn Home End or wheel scroll the log"
	c.Write(0, y, loom.TruncateText(text, bounds.W, "…"), st)
}

func (r *Root) drawKeyboard(c *loom.Canvas, box loom.Rect) {
	t := r.theme
	c.DrawBox(box, loom.BoxBorderStyleRounded, "keyboard", borderStyle(t))
	x := box.X + keyboardLeft
	navX := x + maxRowWidth(mainKeys[:]) + keyGap
	for row, ids := range mainKeys {
		r.drawKeys(c, x, box.Y+1+row, ids)
	}
	for row, ids := range navKeys {
		r.drawKeys(c, navX, box.Y+1+row, ids)
	}
}

// drawKeys draws one keycap row starting at column x. A lit keycap is drawn
// in the selected colours.
func (r *Root) drawKeys(c *loom.Canvas, x, y int, ids []string) {
	t := r.theme
	for _, id := range ids {
		w := keyCols
		if id == "space" {
			w = spaceCols
		}
		if id != "" {
			lit := r.keyLit(id)
			st := keyStyle(t, lit)
			if !lit && silentKey(id) {
				st.Dim = true
			}
			body := loom.Rect{X: x, Y: y, W: w - 1, H: 1}
			c.Fill(body, loom.Cell{Text: " ", Style: st})
			label := capLabel(id)
			c.Write(body.X+(body.W-len(label)+1)/2, y, label, st)
		}
		x += w
	}
}

// keyLit reports whether a keycap is held: its own key, or its modifier.
func (r *Root) keyLit(id string) bool {
	k := r.model.keys
	switch id {
	case "shift":
		return k.Mods.Shift
	case "ctrl":
		return k.Mods.Ctrl
	case "alt":
		return k.Mods.Alt
	}
	return k.Cap != "" && k.Cap == id
}

func (r *Root) drawTouchpad(c *loom.Canvas, box loom.Rect) {
	if box.W < 2 {
		return
	}
	m := r.model
	c.DrawBox(box, loom.BoxBorderStyleRounded, "touchpad", borderStyle(r.theme))
	x, y := box.X+2, box.Y+1
	burst := "-"
	if m.pad.Count > 0 {
		burst = fmt.Sprintf("x%d", m.pad.Count)
	}
	c.Write(x, y, field("direction", orDash(m.pad.Dir)), textStyle(r.theme))
	c.Write(x, y+1, field("burst", burst), textStyle(r.theme))
	c.Write(x, y+2, field("wheel", fmt.Sprintf("%d reports", m.counts.Wheel)), textStyle(r.theme))
}

func (r *Root) drawMouse(c *loom.Canvas, box loom.Rect) {
	if box.W < 2 {
		return
	}
	t := r.theme
	m := r.model
	c.DrawBox(box, loom.BoxBorderStyleRounded, "mouse", borderStyle(t))
	x, y := box.X+2, box.Y+1

	c.Write(x, y, field("buttons", ""), textStyle(t))
	bx := x + labelCols
	for i, name := range []string{"left", "middle", "right"} {
		bx += c.Write(bx, y, " "+name+" ", keyStyle(t, m.mouse.Held[i]))
		bx++
	}

	action, pointer := "none yet", "none yet"
	if m.mouse.Known {
		action = m.mouse.Action + " " + m.mouse.Button
		pointer = fmt.Sprintf("x=%d y=%d", m.mouse.X, m.mouse.Y)
	}
	c.Write(x, y+1, field("action", action), textStyle(t))
	c.Write(x, y+2, field("pointer", pointer), textStyle(t))
	c.Write(x, y+3, field("mods", orDash(modsText(m.mouse.Mods))), textStyle(t))
	c.Write(x, y+4, field("reports", fmt.Sprintf("%d", m.counts.Mouse)), textStyle(t))
}

// drawLog draws the newest lines of the log, or the lines the user scrolled to.
func (r *Root) drawLog(c *loom.Canvas, box loom.Rect) {
	if box.W < 2 || box.H < 2 {
		return
	}
	t := r.theme
	m := r.model
	title := "event log"
	if !m.follow {
		title += " (scrolled: End resumes)"
	}
	c.DrawBox(box, loom.BoxBorderStyleRounded, title, borderStyle(t))

	rows := box.H - 2
	cols := box.W - 2
	top := m.LogWindow(rows)
	for i := range rows {
		idx := top + i
		if idx >= len(m.log) {
			break
		}
		line := logLine(m.log[idx])
		st := textStyle(t)
		if m.log[idx].Kind == "notice" {
			st = loom.Style{FG: t.ModifiedFG.Color(), BG: t.NormalBG.Color()}
		}
		c.Write(box.X+1, box.Y+1+i, loom.TruncateText(line, cols, "…"), st)
	}
}

func logLine(e Entry) string {
	line := fmt.Sprintf("%7.3fs %-7s %s", e.At.Seconds(), e.Kind, e.Text)
	if e.Count > 1 {
		line += fmt.Sprintf(" x%d", e.Count)
	}
	return line
}

func keyStyle(t loom.ThemeColors, lit bool) loom.Style {
	if lit {
		return loom.Style{FG: t.SelectedFG.Color(), BG: t.SelectedBG.Color()}
	}
	return loom.Style{FG: t.KeyCapFG.Color(), BG: t.KeyCapBG.Color()}
}

// silentKey reports whether a terminal cannot report the keycap on its own:
// Caps Lock and the bare modifiers only show up as part of another key.
func silentKey(id string) bool {
	switch id {
	case "caps", "shift", "ctrl", "alt":
		return true
	}
	return false
}

func textStyle(t loom.ThemeColors) loom.Style {
	return loom.Style{FG: t.NormalFG.Color(), BG: t.NormalBG.Color()}
}

func borderStyle(t loom.ThemeColors) loom.Style {
	return loom.Style{FG: t.BorderFG.Color(), BG: t.BorderBG.Color()}
}

func capLabel(id string) string {
	if label, ok := capLabels[id]; ok {
		return label
	}
	if len(id) <= keyLabelCols {
		return id
	}
	return id[:keyLabelCols]
}

// field formats one aligned line of a box: a label column, then the value.
func field(label, value string) string {
	return fmt.Sprintf("%-*s%s", labelCols, label, value)
}

func maxRowWidth(rows [][]string) int {
	widest := 0
	for _, ids := range rows {
		w := 0
		for _, id := range ids {
			if id == "space" {
				w += spaceCols
			} else {
				w += keyCols
			}
		}
		widest = max(widest, w)
	}
	return widest
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
