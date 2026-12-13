// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"fmt"
	"strings"
)

// SettingKind identifies how a Setting is rendered and edited.
type SettingKind int

const (
	KindBool   SettingKind = iota // toggle: true / false
	KindString                    // editable text value
	KindChoice                    // cycle through a fixed list of options
	KindNumber                    // bounded numeric value
	KindMap                       // ordered key-value map
)

// Setting is a single configurable option.
// Set the fields used by Kind: Bool, Str, Options+Index, Num+Min+Max+Step, or Map.
type Setting struct {
	Label   string
	Kind    SettingKind
	Bool    *bool              // KindBool: pointer to the governed value
	Str     *string            // KindString: pointer to the governed value
	Options []string           // KindChoice: available values
	Index   *int               // KindChoice: pointer to the current index
	Num     *float64           // KindNumber: pointer to the governed value
	Min     float64            // KindNumber: inclusive lower bound
	Max     float64            // KindNumber: inclusive upper bound
	Step    float64            // KindNumber: step amount; zero defaults to 1
	Format  string             // KindNumber: fmt format; empty defaults to %g
	Map     *map[string]string // KindMap: pointer to the governed map
}

// value returns the human-readable current value for the setting.
func (s Setting) value() string {
	switch s.Kind {
	case KindBool:
		return NewToggle(s.Bool).String()
	case KindString:
		if s.Str != nil {
			return *s.Str
		}
		return ""
	case KindChoice:
		if s.Index != nil && len(s.Options) > 0 {
			i := *s.Index
			if i < 0 || i >= len(s.Options) {
				i = 0
			}
			out := ""
			for j, opt := range s.Options {
				if j > 0 {
					out += "  "
				}
				if j == i {
					out += "● " + opt
				} else {
					out += "○ " + opt
				}
			}
			return out
		}
	case KindNumber:
		return s.numberInput().String()
	case KindMap:
		return formatMapSummary(s.Map)
	}
	return ""
}

func (s Setting) numberInput() *NumberInput {
	return &NumberInput{Value: s.Num, Min: s.Min, Max: s.Max, Step: s.Step, Format: s.Format}
}

// activate toggles or advances the setting's value.
func (s Setting) activate() {
	switch s.Kind {
	case KindBool:
		NewToggle(s.Bool).ConsumeKey(KeyEvent{Key: "enter"})
	case KindChoice:
		if s.Index != nil && len(s.Options) > 0 {
			*s.Index = (*s.Index + 1) % len(s.Options)
		}
	case KindNumber:
		s.stepNumber(1)
	}
}

// prev moves a KindChoice setting one step backward.
func (s Setting) prev() {
	if s.Kind == KindNumber {
		s.stepNumber(-1)
	} else if s.Kind == KindChoice && s.Index != nil && len(s.Options) > 0 {
		n := len(s.Options)
		*s.Index = (*s.Index + n - 1) % n
	}
}

func (s Setting) stepNumber(direction float64) {
	s.numberInput().StepBy(direction)
}

// Settings is a navigable list of configurable options.
// ↑ ↓ move between settings; Enter / → toggle, advance or edit;
// ← steps a KindChoice or KindNumber backward. Esc returns quit=true.
//
// A KindString row enters inline edit mode on Enter/→: printable keys append,
// Backspace deletes, Enter commits, Esc cancels (restoring the prior value
// without quitting the widget). Navigation is locked while editing.
type Settings struct {
	Items       []Setting
	Prompt      string // header line; empty = no header
	sel         int
	searching   bool
	searchBar   *SearchBar
	filtered    []int      // indexes into Items
	editing     bool       // a KindString or KindNumber row is in inline edit mode
	editOrig    string     // value captured at edit start, restored on cancel
	editor      *TextInput // active line editor while editing a KindString row
	numberInput *NumberInput
	mapEdit     *mapEditor // active inline sub-view while editing a KindMap row
}

// NewSettings creates a Settings widget.
func NewSettings(items []Setting) *Settings {
	s := &Settings{Items: items}
	s.searchBar = NewSearchBar()
	s.searchBar.Prompt = SpeccedDefaults.SearchBar.Prompt
	s.searchBar.Placeholder = SpeccedDefaults.SearchBar.Placeholder
	s.searchBar.Focused = false
	s.searchBar.OnChange = func(string) { s.refilter() }
	s.refilter()
	return s
}

func (s *Settings) refilter() {
	query := strings.ToLower(s.searchBar.Query)
	s.filtered = s.filtered[:0]
	for i := range s.Items {
		if query == "" || strings.Contains(strings.ToLower(s.Items[i].Label), query) {
			s.filtered = append(s.filtered, i)
		}
	}
	if s.sel >= len(s.filtered) {
		s.sel = max(0, len(s.filtered)-1)
	}
}

func (s *Settings) selectedItem() int {
	if s.sel < 0 || s.sel >= len(s.filtered) {
		return -1
	}
	return s.filtered[s.sel]
}

// Draw renders each setting as a labeled row with its current value.
// The selected row is bold; unselected rows are normal.
func (s *Settings) Draw(c *Canvas, r Rect) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	if s.mapEdit != nil {
		s.mapEdit.draw(c, r)
		return
	}
	c.PaintSurface(r, Style{})
	start := 0
	if s.Prompt != "" {
		c.Write(r.X, r.Y, s.Prompt, Style{Dim: true})
		start = 1
	}
	if s.searching {
		s.searchBar.Draw(c, Rect{r.X, r.Y + start, r.W, 1})
		start++
	}
	for i, original := range s.filtered {
		item := s.Items[original]
		y := r.Y + start + i
		if y >= r.Y+r.H {
			break
		}
		c.PaintSurface(Rect{r.X, y, r.W, 1}, Style{})
		sel := i == s.sel
		labelStyle := Style{}
		valueStyle := Style{Dim: true}
		marker := "  "
		if sel {
			labelStyle = Style{Bold: true}
			valueStyle = Style{}
			marker = "▶ "
		}
		label := fmt.Sprintf("%-16s", item.Label)
		n := c.Write(r.X, y, marker+label, labelStyle)
		editing := sel && s.editing && (item.Kind == KindString || item.Kind == KindNumber)
		if editing {
			valueStyle = Style{} // never dim the value being edited
		}
		if editing && s.editor != nil {
			// Draw the live editor (with caret) instead of the static value.
			s.editor.Draw(c, Rect{r.X + n, y, r.W - n, 1}, true)
		} else {
			c.Write(r.X+n, y, item.value(), valueStyle)
		}
	}
	if s.numberInput != nil && s.numberInput.Error() != "" && len(s.filtered) > 0 {
		y := r.Y + start + len(s.filtered)
		if y < r.Y+r.H {
			c.Write(r.X, y, s.numberInput.Error(), Style{Dim: true})
		}
	}
}

// ConsumeKey navigates settings and edits values.
func (s *Settings) ConsumeKey(e KeyEvent) (quit EventResult) {
	bindings := SpeccedDefaults.Settings.Bindings
	if s.mapEdit != nil {
		if s.mapEdit.consumeKey(e) {
			s.mapEdit = nil
		}
		return Handled()
	}
	if s.editing {
		if s.handleEditKey(e) {
			return Handled()
		}
		return Ignored()
	}
	if s.searching {
		switch e.Key {
		case "esc", "ctrl-c", "ctrl-d", "ctrl-q":
			s.searchBar.Clear()
			s.searching = false
			s.searchBar.Focused = false
			return Handled()
		case "enter":
			s.searching = false
			s.searchBar.Focused = false
			return Handled()
		default:
			return s.searchBar.ConsumeKey(e)
		}
	}
	if e.Is(bindings["search"]...) {
		s.searching = true
		s.searchBar.Focused = true
		return Handled()
	}
	if e.Is(bindings["quit"]...) && s.searchBar.Query != "" {
		s.searchBar.Clear()
		return Handled()
	}
	if len(s.filtered) == 0 {
		if e.Is(bindings["quit"]...) {
			return QuitResult()
		}
		return Ignored()
	}
	n := len(s.filtered)
	switch {
	case e.Is(bindings["quit"]...):
		return QuitResult()
	case e.Is(bindings["up"]...):
		if s.sel > 0 {
			s.sel--
		} else {
			s.sel = n - 1
		}
	case e.Is(bindings["down"]...):
		if s.sel < n-1 {
			s.sel++
		} else {
			s.sel = 0
		}
	case e.Is(bindings["activate"]...):
		item := s.Items[s.selectedItem()]
		if item.Kind == KindNumber && e.Key == "right" {
			item.stepNumber(1)
		} else if item.Kind == KindString {
			s.beginEdit()
		} else if item.Kind == KindNumber {
			s.beginNumberEdit()
		} else if item.Kind == KindMap {
			s.beginMapEdit()
		} else {
			item.activate()
		}
	case e.Is(bindings["previous"]...):
		item := s.Items[s.selectedItem()]
		if item.Kind == KindNumber {
			item.stepNumber(-1)
		} else {
			item.prev()
		}
	case e.Is(bindings["step_minus"]...):
		if item := s.Items[s.selectedItem()]; item.Kind == KindNumber {
			item.stepNumber(-1)
		}
	case e.Is(bindings["step_plus"]...):
		if item := s.Items[s.selectedItem()]; item.Kind == KindNumber {
			item.stepNumber(1)
		}
	default:
		if item := s.Items[s.selectedItem()]; item.Kind == KindNumber && (e.Text == "+" || e.Text == "-") {
			direction := 1.0
			if e.Text == "-" {
				direction = -1
			}
			item.stepNumber(direction)
		}
	}
	return Ignored()
}

// beginEdit puts the selected KindString row into edit mode, capturing the
// current value so Esc can restore it. No-op for other kinds or a nil pointer.
func (s *Settings) beginEdit() {
	index := s.selectedItem()
	if index < 0 {
		return
	}
	item := s.Items[index]
	if item.Kind != KindString || item.Str == nil {
		return
	}
	s.editOrig = *item.Str
	s.editor = NewTextInput(*item.Str)
	s.editing = true
}

func (s *Settings) beginNumberEdit() {
	index := s.selectedItem()
	if index < 0 {
		return
	}
	item := s.Items[index]
	if item.Kind != KindNumber || item.Num == nil {
		return
	}
	s.numberInput = item.numberInput()
	s.numberInput.beginEdit()
	s.editor = s.numberInput.editor
	s.editing = true
}

func (s *Settings) beginMapEdit() {
	index := s.selectedItem()
	if index < 0 {
		return
	}
	item := s.Items[index]
	if item.Kind != KindMap || item.Map == nil {
		return
	}
	s.mapEdit = newMapEditor(item.Label, item.Map)
}

// handleEditKey drives the line editor for the in-edit KindString value. Enter
// commits the editor's value into Str, Esc cancels (restoring the captured
// value); neither quits the widget. All other editing keys go to the editor.
func (s *Settings) handleEditKey(e KeyEvent) (quit bool) {
	index := s.selectedItem()
	if index < 0 {
		return false
	}
	item := s.Items[index]
	if item.Kind == KindNumber {
		if s.numberInput != nil {
			s.numberInput.ConsumeKey(e)
		}
		s.editor = nil
		if s.numberInput != nil {
			s.editor = s.numberInput.editor
		}
		if !s.numberInput.Editing() {
			s.endEdit()
		}
		return false
	}
	switch e.Key {
	case "enter":
		if item.Str != nil && s.editor != nil {
			*item.Str = s.editor.Value()
		}
		s.endEdit()
	case "esc", "ctrl-c":
		if item.Str != nil {
			*item.Str = s.editOrig
		}
		s.endEdit()
	default:
		// Keep the governed value live so callers see edits as they happen;
		// editOrig still restores it on cancel.
		if s.editor != nil {
			s.editor.ConsumeKey(e)
			if item.Str != nil {
				*item.Str = s.editor.Value()
			}
		}
	}
	return false
}

// endEdit leaves inline edit mode and releases the editor.
func (s *Settings) endEdit() {
	s.editing = false
	s.editor = nil
	s.numberInput = nil
}

// Editing reports whether a KindString, KindNumber, or KindMap row is currently being edited.
func (s *Settings) Editing() bool { return s.editing || s.mapEdit != nil }

// SetSearching enables or disables the inline search bar.
func (s *Settings) SetSearching(searching bool) {
	s.searching = searching
	s.searchBar.Focused = searching
}

// SetQuery sets the search query and updates the visible settings.
func (s *Settings) SetQuery(query string) { s.searchBar.SetQuery(query) }

// SetSel selects a visible row. It returns false when index is out of range.
func (s *Settings) SetSel(index int) bool {
	if index < 0 || index >= len(s.filtered) {
		return false
	}
	s.sel = index
	return true
}

// SetEditing enters inline edit mode for the selected editable row.
func (s *Settings) SetEditing(editing bool) bool {
	if !editing {
		s.endEdit()
		s.mapEdit = nil
		return true
	}
	index := s.selectedItem()
	if index < 0 {
		return false
	}
	switch s.Items[index].Kind {
	case KindString:
		s.beginEdit()
		return s.editing
	case KindNumber:
		s.beginNumberEdit()
		return s.editing
	case KindMap:
		s.beginMapEdit()
		return s.mapEdit != nil
	default:
		return false
	}
}

// ConsumeMouse is a no-op for now.
func (s *Settings) ConsumeMouse(MouseEvent) (quit EventResult) { return Ignored() }

// Sel returns the index of the currently selected setting.
func (s *Settings) Sel() int { return s.sel }

// ContentHeight estimates the required height for this settings list.
func (s *Settings) ContentHeight() int {
	if s.mapEdit != nil {
		return s.mapEdit.contentHeight()
	}
	h := len(s.filtered)
	if s.numberInput != nil && s.numberInput.Error() != "" {
		h++
	}
	if s.Prompt != "" {
		h++
	}
	if s.searching {
		h++
	}
	return h
}
