// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package monitor is the state and drawing behind `loom monitor`: it shows
// every input event loom decodes (keys, touchpad wheel, mouse buttons, paste,
// terminal reports and resizes) in a live view and an event log.
package monitor

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"ubunatic.com/loom"
)

// previewRunes bounds the escaped paste preview kept in a log line.
const previewRunes = 40

// Entry is one line of the event log.
type Entry struct {
	At    time.Duration // time since the monitor started
	Kind  string        // key, report, mouse, paste, resize or notice
	Text  string        // decoded fields, already escaped for display
	Count int           // reports folded into this line, at least 1
}

// Mods are the modifiers decoded from a key or mouse report.
type Mods struct{ Shift, Ctrl, Alt bool }

// KeyState is the keyboard view: the keycap of the last key and its modifiers.
type KeyState struct {
	Cap  string // keycap id (see the layout in draw.go); "" when the key has none
	Mods Mods
}

// MouseState is the mouse view: the buttons held, the last report and its position.
type MouseState struct {
	Held   [3]bool // left, middle, right: held from press until release
	Action string  // last action: press, release, hover, drag, scroll-up, ...
	Button string  // left, middle, right or none
	X, Y   int     // 0-based, child-local pane cell of the last report
	Known  bool    // a mouse report has arrived
	Mods   Mods
}

// Touchpad is the wheel view: the last wheel direction and its burst.
type Touchpad struct {
	Dir   string // up, down, left or right; "" before the first wheel report
	Count int    // reports in the current burst; 0 after any non-wheel mouse report
}

// Counts tallies the delivered events by kind.
type Counts struct {
	Keys, Reports, Mouse, Wheel, Paste, Resize int
}

// Options configures a Model.
type Options struct {
	Now        func() time.Time // clock; time.Now when nil
	QuitKeys   []string         // lower-case key names that quit on a second press
	QuitWindow time.Duration    // a second quit press quits when it is this soon after the first
	MaxEvents  int              // log lines kept; the oldest drop first
}

// Model is the monitor state. The pane's event loop drives it from one goroutine.
type Model struct {
	now        func() time.Time
	start      time.Time
	quitKeys   []string
	quitWindow time.Duration
	maxEvents  int

	log       []Entry
	top       int  // first shown log line while not following the newest
	follow    bool // keep the newest line at the bottom of the log window
	logHeight int  // rows of the log window, recorded by the drawing code

	keys   KeyState
	mouse  MouseState
	pad    Touchpad
	counts Counts

	armed   bool      // a quit key was pressed and may be confirmed
	armedAt time.Time // when that press happened

	sized      bool
	cols, rows int
}

// NewModel returns a monitor whose log starts now and that follows the newest line.
func NewModel(opts Options) *Model {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	quitKeys := make([]string, len(opts.QuitKeys))
	for i, key := range opts.QuitKeys {
		quitKeys[i] = strings.ToLower(key)
	}
	return &Model{
		now:        now,
		start:      now(),
		quitKeys:   quitKeys,
		quitWindow: opts.QuitWindow,
		maxEvents:  max(opts.MaxEvents, 1),
		follow:     true,
	}
}

// Key records a key event and reports whether it confirms a quit: the second
// quit key within the quit window. Terminal reports are logged, never keys.
func (m *Model) Key(e loom.KeyEvent) (quit bool) {
	if e.Report {
		m.counts.Reports++
		m.append("report", "terminal reply, not a key", false)
		return false
	}
	m.counts.Keys++
	name := e.Name()
	if e.Key == "" {
		name = `"` + escape(e.Text) + `"`
	}
	m.append("key", name, false)
	m.keys = keyStateOf(e)

	if e.Key == "" || !slices.Contains(m.quitKeys, strings.ToLower(e.Key)) {
		return false
	}
	now := m.now()
	if m.armed && now.Sub(m.armedAt) < m.quitWindow {
		m.armed = false
		return true
	}
	m.armed, m.armedAt = true, now
	m.append("notice", "press "+keyLabel(e.Key)+" again to quit", false)
	return false
}

// Mouse records a mouse report, updating the held buttons, the pointer and
// the touchpad. Hover, drag and wheel reports fold into a repeated line.
func (m *Model) Mouse(e loom.MouseEvent) {
	name, wheel := actionName(e.Action)
	button := buttonName(e.Button)
	mods := Mods{Shift: e.Shift, Ctrl: e.Ctrl, Alt: e.Alt}

	m.mouse.Action, m.mouse.Button = name, button
	m.mouse.X, m.mouse.Y, m.mouse.Known, m.mouse.Mods = e.X, e.Y, true, mods
	m.trackHeld(e)

	if wheel {
		m.counts.Wheel++
		dir, _ := strings.CutPrefix(name, "scroll-")
		if m.pad.Count > 0 && m.pad.Dir == dir {
			m.pad.Count++
		} else {
			m.pad = Touchpad{Dir: dir, Count: 1}
		}
	} else {
		m.counts.Mouse++
		m.pad.Count = 0
	}
	fold := wheel || e.Action == loom.MouseHover || e.Action == loom.MouseDrag
	m.append("mouse", mouseText(name, button, e, mods), fold)
}

// Paste records one bracketed paste: its size in bytes and an escaped preview.
func (m *Model) Paste(text string) {
	m.counts.Paste++
	preview := []rune(escape(text))
	if len(preview) > previewRunes {
		preview = append(preview[:previewRunes], '…')
	}
	m.append("paste", fmt.Sprintf(`%d bytes "%s"`, len(text), string(preview)), false)
}

// Resize records a new drawing size. The first size is the baseline and is not logged.
func (m *Model) Resize(cols, rows int) {
	if m.sized && cols == m.cols && rows == m.rows {
		return
	}
	first := !m.sized
	m.sized, m.cols, m.rows = true, cols, rows
	if first {
		return
	}
	m.counts.Resize++
	m.append("resize", fmt.Sprintf("%dx%d area", cols, rows), false)
}

// LogWindow records the rows the log window shows and returns the index of its
// first line. While following, the newest line stays at the bottom.
func (m *Model) LogWindow(rows int) int {
	m.logHeight = max(rows, 1)
	maxTop := max(0, len(m.log)-m.logHeight)
	if m.follow || m.top >= maxTop {
		m.top, m.follow = maxTop, true
	}
	return m.top
}

// ScrollLog moves the log window by delta lines; negative values show older lines.
// Reaching the newest line resumes following it.
func (m *Model) ScrollLog(delta int) {
	maxTop := max(0, len(m.log)-m.logHeight)
	top := m.top
	if m.follow {
		top = maxTop
	}
	top = min(max(top+delta, 0), maxTop)
	m.top, m.follow = top, top >= maxTop
}

// append adds one log line stamped with the time since start. When fold is set
// and the newest line has the same kind and text, it counts the repeat instead.
func (m *Model) append(kind, text string, fold bool) {
	if fold && len(m.log) > 0 {
		last := &m.log[len(m.log)-1]
		if last.Kind == kind && last.Text == text {
			last.Count++
			return
		}
	}
	m.log = append(m.log, Entry{At: m.now().Sub(m.start), Kind: kind, Text: text, Count: 1})
	if over := len(m.log) - m.maxEvents; over > 0 {
		m.log = append([]Entry(nil), m.log[over:]...)
		m.top = max(0, m.top-over)
	}
}

func (m *Model) trackHeld(e loom.MouseEvent) {
	switch e.Action {
	case loom.MousePress, loom.MouseDrag:
		if i, ok := heldIndex(e.Button); ok {
			m.mouse.Held[i] = true
		}
	case loom.MouseRelease:
		if e.Button == loom.MouseNone {
			m.mouse.Held = [3]bool{}
		} else if i, ok := heldIndex(e.Button); ok {
			m.mouse.Held[i] = false
		}
	}
}

// keyLabel names a quit key the way the notice shows it: Ctrl+Q, F10.
func keyLabel(name string) string {
	if rest, ok := strings.CutPrefix(name, "ctrl-"); ok {
		return "Ctrl+" + strings.ToUpper(rest)
	}
	return strings.ToUpper(name)
}

var modifierPrefixes = []string{"shift-", "ctrl-", "alt-", "super-", "hyper-", "meta-"}

// keyStateOf decodes a key event into its keycap and the Shift, Ctrl and Alt
// modifiers. Super, Hyper and Meta are not shown on the keyboard.
func keyStateOf(e loom.KeyEvent) KeyState {
	if e.Key == "" {
		return textKeyState(e.Text)
	}
	var mods Mods
	name := strings.ToLower(e.Key)
	for progress := true; progress; {
		progress = false
		for _, prefix := range modifierPrefixes {
			rest, ok := strings.CutPrefix(name, prefix)
			if !ok {
				continue
			}
			switch prefix {
			case "shift-":
				mods.Shift = true
			case "ctrl-":
				mods.Ctrl = true
			case "alt-":
				mods.Alt = true
			}
			name, progress = rest, true
		}
	}
	return KeyState{Cap: name, Mods: mods}
}

// shiftedSymbols maps the shifted US-layout symbols to the keycap they sit on.
var shiftedSymbols = map[rune]rune{
	'!': '1', '@': '2', '#': '3', '$': '4', '%': '5', '^': '6', '&': '7', '*': '8',
	'(': '9', ')': '0', '_': '-', '+': '=', '{': '[', '}': ']', '|': '\\', ':': ';',
	'"': '\'', '<': ',', '>': '.', '?': '/', '~': '`',
}

// textKeyState decodes typed text: an upper-case letter or shifted symbol is
// Shift on its keycap; any other single rune lights its own keycap.
func textKeyState(text string) KeyState {
	runes := []rune(text)
	if len(runes) != 1 {
		return KeyState{}
	}
	r := runes[0]
	if base, ok := shiftedSymbols[r]; ok {
		return KeyState{Cap: string(base), Mods: Mods{Shift: true}}
	}
	if unicode.IsUpper(r) {
		return KeyState{Cap: string(unicode.ToLower(r)), Mods: Mods{Shift: true}}
	}
	if r == ' ' {
		return KeyState{Cap: "space"}
	}
	return KeyState{Cap: string(unicode.ToLower(r))}
}

func actionName(a loom.MouseAction) (name string, wheel bool) {
	switch a {
	case loom.MousePress:
		return "press", false
	case loom.MouseRelease:
		return "release", false
	case loom.MouseHover:
		return "hover", false
	case loom.MouseDrag:
		return "drag", false
	case loom.MouseScrollUp:
		return "scroll-up", true
	case loom.MouseScrollDown:
		return "scroll-down", true
	case loom.MouseScrollLeft:
		return "scroll-left", true
	case loom.MouseScrollRight:
		return "scroll-right", true
	}
	return "unknown", false
}

func buttonName(b loom.MouseButton) string {
	switch b {
	case loom.MouseLeft:
		return "left"
	case loom.MouseMiddle:
		return "middle"
	case loom.MouseRight:
		return "right"
	}
	return "none"
}

func heldIndex(b loom.MouseButton) (int, bool) {
	switch b {
	case loom.MouseLeft:
		return 0, true
	case loom.MouseMiddle:
		return 1, true
	case loom.MouseRight:
		return 2, true
	}
	return 0, false
}

func mouseText(name, button string, e loom.MouseEvent, mods Mods) string {
	var b strings.Builder
	b.WriteString(name)
	if button != "none" {
		b.WriteString(" " + button)
	}
	fmt.Fprintf(&b, " %d,%d", e.X, e.Y)
	if text := modsText(mods); text != "" {
		b.WriteString(" " + text)
	}
	return b.String()
}

// modsText lists the set modifiers in Shift, Ctrl, Alt order.
func modsText(m Mods) string {
	var parts []string
	if m.Shift {
		parts = append(parts, "shift")
	}
	if m.Ctrl {
		parts = append(parts, "ctrl")
	}
	if m.Alt {
		parts = append(parts, "alt")
	}
	return strings.Join(parts, " ")
}

// escape makes text safe to show in a log line: control characters become
// visible escapes, so a paste cannot move the cursor or change colours.
func escape(text string) string {
	var b strings.Builder
	for _, r := range text {
		switch {
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case unicode.IsControl(r):
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
