// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"fmt"
	"slices"
	"strings"
)

// mapEditor is the inline sub-view for editing a KindMap setting.
type mapEditor struct {
	label      string
	target     *map[string]string
	keys       []string
	sel        int // 0..len(keys)-1 are entries; len(keys) is the add row
	prevSel    int
	col        int // 0 = key, 1 = value
	scroll     int
	editing    bool
	adding     bool
	addStep    int // 0 = key, 1 = value
	pendingKey string
	editor     *TextInput
}

func newMapEditor(label string, target *map[string]string) *mapEditor {
	m := &mapEditor{
		label:  label,
		target: target,
		col:    1,
	}
	m.refreshKeys("")
	return m
}

func (m *mapEditor) refreshKeys(selectKey string) {
	m.keys = m.keys[:0]
	if m.target != nil && *m.target != nil {
		for k := range *m.target {
			m.keys = append(m.keys, k)
		}
	}
	slices.Sort(m.keys)
	if selectKey != "" {
		if idx := slices.Index(m.keys, selectKey); idx >= 0 {
			m.sel = idx
			return
		}
	}
	if m.sel > len(m.keys) {
		m.sel = len(m.keys)
	}
	if m.sel < 0 {
		m.sel = 0
	}
}

func (m *mapEditor) startAdd() {
	m.prevSel = m.sel
	m.sel = len(m.keys)
	m.editing = true
	m.adding = true
	m.addStep = 0
	m.pendingKey = ""
	m.editor = NewTextInput("")
}

func (m *mapEditor) startEditField() {
	if m.sel < 0 || m.sel >= len(m.keys) || m.target == nil {
		return
	}
	k := m.keys[m.sel]
	initial := k
	if m.col == 1 && *m.target != nil {
		initial = (*m.target)[k]
	}
	m.editing = true
	m.adding = false
	m.editor = NewTextInput(initial)
}

func (m *mapEditor) stopInput() {
	m.editing = false
	m.adding = false
	m.addStep = 0
	m.pendingKey = ""
	m.editor = nil
}

func (m *mapEditor) ensureMap() {
	if m.target != nil && *m.target == nil {
		*m.target = make(map[string]string)
	}
}

// consumeKey handles key events inside the KindMap sub-view.
// It returns closed=true when the user exits back to the main Settings list.
func (m *mapEditor) consumeKey(e KeyEvent) (closed bool) {
	if m.editing {
		return m.handleInputKey(e)
	}
	bindings := SpeccedDefaults.Settings.Bindings
	n := len(m.keys) + 1 // entries + "[+ Add entry]"
	switch {
	case e.Is(bindings["quit"]...):
		return true
	case e.Is(bindings["up"]...):
		if m.sel > 0 {
			m.sel--
		} else {
			m.sel = n - 1
		}
	case e.Is(bindings["down"]...):
		if m.sel < n-1 {
			m.sel++
		} else {
			m.sel = 0
		}
	case e.Key == "left":
		m.col = 0
	case e.Key == "right":
		m.col = 1
	case e.Key == "enter":
		if m.sel == len(m.keys) {
			m.startAdd()
		} else {
			m.startEditField()
		}
	case e.Text == "a" || e.Text == "+" || e.Key == "plus":
		m.startAdd()
	case e.Text == "e":
		if m.sel < len(m.keys) {
			m.startEditField()
		}
	case e.Text == "d" || e.Key == "delete" || e.Key == "backspace":
		if m.sel < len(m.keys) && m.target != nil && *m.target != nil {
			delete(*m.target, m.keys[m.sel])
			m.refreshKeys("")
		}
	}
	return false
}

func (m *mapEditor) handleInputKey(e KeyEvent) (closed bool) {
	switch e.Key {
	case "enter":
		if m.editor == nil {
			m.stopInput()
			return false
		}
		if m.adding {
			if m.addStep == 0 {
				k := m.editor.Value()
				if k == "" {
					return false
				}
				m.pendingKey = k
				m.addStep = 1
				m.editor = NewTextInput("")
				return false
			}
			m.ensureMap()
			(*m.target)[m.pendingKey] = m.editor.Value()
			added := m.pendingKey
			m.stopInput()
			m.refreshKeys(added)
			m.col = 1
			return false
		}
		if m.sel >= 0 && m.sel < len(m.keys) && m.target != nil {
			oldKey := m.keys[m.sel]
			if m.col == 0 {
				newKey := m.editor.Value()
				if newKey != "" && newKey != oldKey {
					m.ensureMap()
					val := (*m.target)[oldKey]
					delete(*m.target, oldKey)
					(*m.target)[newKey] = val
					m.stopInput()
					m.refreshKeys(newKey)
					return false
				}
				m.stopInput()
				return false
			}
			m.ensureMap()
			(*m.target)[oldKey] = m.editor.Value()
		}
		m.stopInput()
	case "esc", "ctrl-c":
		wasAdding := m.adding
		m.stopInput()
		if wasAdding {
			m.sel = min(m.prevSel, len(m.keys))
		}
	default:
		if m.editor != nil {
			m.editor.ConsumeKey(e)
		}
	}
	return false
}

func (m *mapEditor) contentHeight() int {
	// header + entries + add row + hint row
	return 1 + len(m.keys) + 1 + 1
}

func (m *mapEditor) draw(c *Canvas, r Rect) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	c.PaintSurface(r, Style{})
	title := fmt.Sprintf("%s (%d %s)", m.label, len(m.keys), mapEntryWord(len(m.keys)))
	c.Write(r.X, r.Y, title, Style{Bold: true})
	if r.H == 1 {
		return
	}

	showHint := r.H >= 3
	bodyH := r.H - 1
	if showHint {
		bodyH--
	}

	totalRows := len(m.keys) + 1
	if m.sel < m.scroll {
		m.scroll = m.sel
	}
	if bodyH > 0 && m.sel >= m.scroll+bodyH {
		m.scroll = m.sel - bodyH + 1
	}
	if m.scroll < 0 {
		m.scroll = 0
	}

	keyColW := m.keyColumnWidth(r.W)
	const sep = " → "
	sepW := StringWidth(sep)

	for rowIdx := 0; rowIdx < bodyH; rowIdx++ {
		itemIdx := m.scroll + rowIdx
		if itemIdx >= totalRows {
			break
		}
		y := r.Y + 1 + rowIdx
		selected := itemIdx == m.sel
		marker := "  "
		if selected {
			marker = "▶ "
		}
		x := r.X + c.Write(r.X, y, marker, Style{Bold: selected})

		if itemIdx == len(m.keys) {
			m.drawAddRow(c, Rect{x, y, max(0, r.X+r.W-x), 1}, selected, keyColW, sep)
			continue
		}

		k := m.keys[itemIdx]
		var v string
		if m.target != nil && *m.target != nil {
			v = (*m.target)[k]
		}
		if m.editing && !m.adding && selected && m.editor != nil {
			if m.col == 0 {
				w := min(keyColW, max(1, r.X+r.W-x))
				m.editor.Draw(c, Rect{x, y, w, 1}, true)
				x += w
				x += c.Write(x, y, sep, Style{})
				c.Write(x, y, v, Style{})
				continue
			}
			x += writePaddedKey(c, x, y, k, keyColW, Style{})
			x += c.Write(x, y, sep, Style{})
			valW := max(1, r.X+r.W-x)
			m.editor.Draw(c, Rect{x, y, valW, 1}, true)
			continue
		}

		keyStyle := Style{}
		valStyle := Style{Dim: !selected}
		if selected {
			if m.col == 0 {
				keyStyle = Style{Bold: true}
			} else {
				valStyle = Style{Bold: true}
			}
		}
		_ = sepW
		x += writePaddedKey(c, x, y, k, keyColW, keyStyle)
		x += c.Write(x, y, sep, Style{Dim: !selected})
		c.Write(x, y, v, valStyle)
	}

	if showHint {
		hint := "enter: edit  ←/→: key/val  a: add  d: del  esc: back"
		if m.editing {
			hint = "enter: commit  esc: cancel"
		}
		c.Write(r.X, r.Y+r.H-1, hint, Style{Dim: true})
	}
}

func (m *mapEditor) drawAddRow(c *Canvas, r Rect, selected bool, keyColW int, sep string) {
	if r.W <= 0 {
		return
	}
	if m.adding && m.editor != nil {
		if m.addStep == 0 {
			w := min(keyColW, max(1, r.W))
			m.editor.Draw(c, Rect{r.X, r.Y, w, 1}, true)
			c.Write(r.X+w, r.Y, sep, Style{Dim: true})
			return
		}
		x := r.X + writePaddedKey(c, r.X, r.Y, m.pendingKey, keyColW, Style{Bold: true})
		x += c.Write(x, r.Y, sep, Style{})
		m.editor.Draw(c, Rect{x, r.Y, max(1, r.X+r.W-x), 1}, true)
		return
	}
	style := Style{Dim: true}
	if selected {
		style = Style{Bold: true}
	}
	c.Write(r.X, r.Y, "+ Add entry", style)
}

func (m *mapEditor) keyColumnWidth(totalW int) int {
	w := 8
	for _, k := range m.keys {
		if kw := StringWidth(k); kw > w {
			w = kw
		}
	}
	if m.adding && StringWidth(m.pendingKey) > w {
		w = StringWidth(m.pendingKey)
	}
	maxW := max(8, (totalW-10)/2)
	if w > maxW {
		return maxW
	}
	return w
}

func writePaddedKey(c *Canvas, x, y int, key string, colW int, style Style) int {
	n := c.Write(x, y, key, style)
	if n < colW {
		n += c.Write(x+n, y, strings.Repeat(" ", colW-n), style)
	}
	return n
}

func mapEntryWord(n int) string {
	if n == 1 {
		return "entry"
	}
	return "entries"
}

func formatMapSummary(m *map[string]string) string {
	if m == nil || len(*m) == 0 {
		return "(empty)"
	}
	keys := make([]string, 0, len(*m))
	for k := range *m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	const maxPreview = 3
	limit := min(len(keys), maxPreview)
	parts := make([]string, 0, limit)
	for _, k := range keys[:limit] {
		parts = append(parts, k+"="+(*m)[k])
	}
	preview := strings.Join(parts, ", ")
	if len(keys) > maxPreview {
		preview += ", …"
	}
	return fmt.Sprintf("%d %s: %s", len(keys), mapEntryWord(len(keys)), preview)
}
