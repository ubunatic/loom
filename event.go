// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// KeyEvent is a decoded keyboard event.
// Key names match common terminal conventions; Text carries printable input.
type KeyEvent struct {
	Key string // "up","down","left","right","home","end","delete","enter","esc",
	//            "backspace","tab","shift-tab","shift-up","shift-down","shift-left","shift-right",
	//            "ctrl-up","ctrl-down","ctrl-left","ctrl-right","alt-up","alt-down",
	//            "f1","f2","f3","f4","f5","f6","f7","f8","f9","f10","f11","f12",
	//            "ctrl-b","ctrl-c","ctrl-d","ctrl-f","ctrl-q","ctrl-u","ctrl-w",
	//            or "" for plain text
	Text string // typed printable text (Key == "" when Text != "")

	// Report marks a terminal report (cursor position, DA, DSR status or
	// DECRPM) consumed by ScanKey. It answers a query and is never a keypress;
	// callers drop it instead of forwarding it or treating it as text.
	Report bool
}

// PasteEvent carries the text from one bracketed terminal paste operation.
type PasteEvent struct{ Text string }

// DecodePaste decodes a complete bracketed-paste frame at the start of b.
func DecodePaste(b []byte) (PasteEvent, int, bool) {
	const start, end = "\x1b[200~", "\x1b[201~"
	if !strings.HasPrefix(string(b), start) {
		return PasteEvent{}, 0, false
	}
	i := strings.Index(string(b[len(start):]), end)
	if i < 0 {
		return PasteEvent{}, 0, false
	}
	used := len(start) + i + len(end)
	return PasteEvent{Text: string(b[len(start) : len(start)+i])}, used, true
}

// PasteConsumer optionally handles a complete terminal paste event.
type PasteConsumer interface {
	ConsumePaste(PasteEvent) EventResult
}

// DispatchPasteEvent sends a paste only to widgets that explicitly support it.
func DispatchPasteEvent(root any, event PasteEvent) EventResult {
	if root == nil {
		return Ignored()
	}
	if consumer, ok := root.(PasteConsumer); ok {
		return consumer.ConsumePaste(event)
	}
	return Ignored()
}

// Name returns the special-key name or printable text carried by the event.
func (e KeyEvent) Name() string {
	if e.Key != "" {
		return e.Key
	}
	return e.Text
}

// Is reports whether the event name matches one of the provided key identifiers.
func (e KeyEvent) Is(keys ...string) bool {
	name := e.Name()
	for _, key := range keys {
		if name == key {
			return true
		}
	}
	return false
}

// Rune returns the first printable rune in the event text, or zero otherwise.
func (e KeyEvent) Rune() rune {
	for _, r := range e.Text {
		if unicode.IsPrint(r) {
			return r
		}
	}
	return 0
}

// MouseAction classifies a mouse event.
type MouseAction int

const (
	MousePress       MouseAction = iota
	MouseRelease                 // button released
	MouseHover                   // motion with no button held
	MouseDrag                    // motion with button held
	MouseScrollUp                // wheel up
	MouseScrollDown              // wheel down
	MouseScrollLeft              // horizontal wheel left (SGR 66, issue 468)
	MouseScrollRight             // horizontal wheel right (SGR 67, issue 468)
)

// MouseButton identifies which button triggered the event.
type MouseButton int

const (
	MouseLeft   MouseButton = iota // left / primary
	MouseMiddle                    // middle / scroll-click
	MouseRight                     // right / secondary
	MouseNone                      // hover or scroll (no button)
)

// MouseEvent is a decoded SGR (1006) mouse report.
type MouseEvent struct {
	Action     MouseAction
	Button     MouseButton
	Shift      bool // SGR modifier bit 4.
	Alt        bool // SGR modifier bit 8.
	Ctrl       bool // SGR modifier bit 16.
	X, Y       int  // DecodeMouse reports 1-based terminal coordinates; Pane converts them before widget dispatch.
	RawX, RawY int  // Original 1-based SGR coordinates, preserved when Pane translates X/Y.
}

// DecodeKey converts raw bytes from a /dev/tty read into a KeyEvent.
// It handles both normal cursor keys (\x1b[A) and application cursor keys
// (\x1bOA) because ZSH ZLE enables DECCKM and zle -I does not reset it.
// See docs/TuiInput.md §3.
func DecodeKey(b []byte) KeyEvent {
	if len(b) == 0 {
		return KeyEvent{}
	}
	switch {
	case b[0] == 0:
		return KeyEvent{Key: "ctrl-space"}
	case b[0] >= 1 && b[0] <= 26 && b[0] != 2 && b[0] != 3 && b[0] != 4 && b[0] != 6 && b[0] != 8 && b[0] != 9 && b[0] != 10 && b[0] != 13 && b[0] != 17 && b[0] != 21 && b[0] != 23:
		return KeyEvent{Key: "ctrl-" + string(rune('a'+b[0]-1))}
	case b[0] == 3:
		return KeyEvent{Key: "ctrl-c"}
	case b[0] == 2:
		return KeyEvent{Key: "ctrl-b"}
	case b[0] == 4:
		return KeyEvent{Key: "ctrl-d"}
	case b[0] == 6:
		return KeyEvent{Key: "ctrl-f"}
	case b[0] == 9:
		return KeyEvent{Key: "tab"}
	case b[0] == 10 || b[0] == 13:
		return KeyEvent{Key: "enter"}
	case b[0] == 17:
		return KeyEvent{Key: "ctrl-q"}
	case b[0] == 21:
		return KeyEvent{Key: "ctrl-u"}
	case b[0] == 23:
		return KeyEvent{Key: "ctrl-w"}
	case b[0] == 29:
		return KeyEvent{Key: "ctrl-]"}
	case b[0] == 127 || b[0] == 8:
		return KeyEvent{Key: "backspace"}
	case b[0] == 27:
		if len(b) == 1 {
			return KeyEvent{Key: "esc"}
		}
		if key, ok := decodeCSIu(b); ok {
			return key
		}
		if key, ok := decodeModifyOtherKeys(b); ok {
			return key
		}
		// ESC CR is legacy Alt+Enter (issue 398).
		if len(b) == 2 && b[1] == '\r' {
			return KeyEvent{Key: "alt-enter"}
		}
		// ESC + control byte is Ctrl+Alt+letter on legacy terminals; Backspace,
		// Tab and LF keep their historical alt- names.
		if len(b) == 2 && b[1] >= 1 && b[1] <= 26 && b[1] != 8 && b[1] != 9 && b[1] != 10 && b[1] != 13 {
			return KeyEvent{Key: "ctrl-alt-" + string(rune('a'+b[1]-1))}
		}
		// CSI 1;<mod><final> (xterm modified cursor keys). Any modifier
		// value decodes (issue 409): 1 is no modifier, 9 and up add super,
		// hyper or meta, and Caps/Num Lock bits are ignored. A value the
		// switch once missed left the key unnamed, and older scanners
		// leaked its tail ("9D") as text.
		if len(b) >= 6 && b[1] == '[' && b[2] == '1' && b[3] == ';' {
			if prefix, ok := csiCursorModifier(string(b[4:len(b)-1]), b[len(b)-1]); ok {
				switch b[len(b)-1] {
				case 'A':
					return KeyEvent{Key: prefix + "up"}
				case 'B':
					return KeyEvent{Key: prefix + "down"}
				case 'C':
					return KeyEvent{Key: prefix + "right"}
				case 'D':
					return KeyEvent{Key: prefix + "left"}
				case 'H':
					return KeyEvent{Key: prefix + "home"}
				case 'F':
					return KeyEvent{Key: prefix + "end"}
				case 'P':
					return KeyEvent{Key: prefix + "f1"}
				case 'Q':
					return KeyEvent{Key: prefix + "f2"}
				case 'R':
					return KeyEvent{Key: prefix + "f3"}
				case 'S':
					return KeyEvent{Key: prefix + "f4"}
				}
			}
		}
		// \x1b[ (CSI) and \x1bO (application cursor) share the same final byte.
		if b[1] != '[' && b[1] != 'O' {
			return KeyEvent{Key: "alt-" + string(b[1:])}
		}
		if len(b) >= 3 && (b[1] == '[' || b[1] == 'O') {
			switch b[2] {
			case 'Z':
				return KeyEvent{Key: "shift-tab"}
			case 'A':
				return KeyEvent{Key: "up"}
			case 'B':
				return KeyEvent{Key: "down"}
			case 'C':
				return KeyEvent{Key: "right"}
			case 'D':
				return KeyEvent{Key: "left"}
			case 'a':
				return KeyEvent{Key: "shift-up"}
			case 'b':
				return KeyEvent{Key: "shift-down"}
			case 'c':
				return KeyEvent{Key: "shift-right"}
			case 'd':
				return KeyEvent{Key: "shift-left"}
			case 'P':
				return KeyEvent{Key: "f1"}
			case 'Q':
				return KeyEvent{Key: "f2"}
			case 'R':
				return KeyEvent{Key: "f3"}
			case 'S':
				return KeyEvent{Key: "f4"}
			case 'H':
				return KeyEvent{Key: "home"}
			case 'F':
				return KeyEvent{Key: "end"}
			}
			// Numeric tilde sequences: \x1b[1~ home, \x1b[3~ delete, \x1b[4~ end,
			// \x1b[5~ pgup, \x1b[6~ pgdown, \x1b[7~ home, \x1b[8~ end,
			// and function keys \x1b[15~ .. \x1b[24~ (f5..f12).
			if len(b) >= 4 && b[len(b)-1] == '~' {
				seq := string(b[2 : len(b)-1])
				prefix := ""
				if strings.Contains(seq, ";") {
					parts := strings.SplitN(seq, ";", 2)
					seq = parts[0]
					prefix = csiModifierPrefix(parts[1])
				}
				switch seq {
				case "1", "7":
					return KeyEvent{Key: prefix + "home"}
				case "3":
					return KeyEvent{Key: prefix + "delete"}
				case "2":
					return KeyEvent{Key: prefix + "insert"}
				case "4", "8":
					return KeyEvent{Key: prefix + "end"}
				case "5":
					return KeyEvent{Key: prefix + "pgup"}
				case "6":
					return KeyEvent{Key: prefix + "pgdown"}
				case "11":
					return KeyEvent{Key: prefix + "f1"}
				case "12":
					return KeyEvent{Key: prefix + "f2"}
				case "13":
					return KeyEvent{Key: prefix + "f3"}
				case "14":
					return KeyEvent{Key: prefix + "f4"}
				case "15":
					return KeyEvent{Key: prefix + "f5"}
				case "17":
					return KeyEvent{Key: prefix + "f6"}
				case "18":
					return KeyEvent{Key: prefix + "f7"}
				case "19":
					return KeyEvent{Key: prefix + "f8"}
				case "20":
					return KeyEvent{Key: prefix + "f9"}
				case "21":
					return KeyEvent{Key: prefix + "f10"}
				case "23":
					return KeyEvent{Key: prefix + "f11"}
				case "24":
					return KeyEvent{Key: prefix + "f12"}
				}
			}
		}
		return KeyEvent{} // unhandled escape sequence
	default:
		if utf8.Valid(b) {
			for _, r := range string(b) {
				if !unicode.IsPrint(r) {
					return KeyEvent{}
				}
			}
			return KeyEvent{Text: string(b)}
		}
		return KeyEvent{}
	}
}

// csiModifierPrefix maps an xterm/kitty modifier parameter (1 + bitmask of
// shift=1, alt=2, ctrl=4, super=8, hyper=16, meta=32) to a key-name prefix
// such as "ctrl-shift-" or "super-". Caps Lock (64) and Num Lock (128) are
// ignored.
func csiModifierPrefix(param string) string {
	if i := strings.IndexByte(param, ':'); i >= 0 {
		param = param[:i]
	}
	mod, err := strconv.Atoi(param)
	if err != nil || mod < 1 {
		return ""
	}
	bits := (mod - 1) & 63
	prefix := ""
	for _, m := range []struct {
		bit  int
		name string
	}{{4, "ctrl-"}, {1, "shift-"}, {2, "alt-"}, {8, "super-"}, {16, "hyper-"}, {32, "meta-"}} {
		if bits&m.bit != 0 {
			prefix += m.name
		}
	}
	return prefix
}

// csiCursorModifier parses the modifier parameter of CSI 1;<mod><final>: a
// decimal value of at least 1, optionally followed by a ":"-separated kitty
// event type. It reports false for anything else, so CPR-style replies such
// as CSI 1;80R never decode as keys.
func csiCursorModifier(param string, final byte) (string, bool) {
	value := param
	if i := strings.IndexByte(value, ':'); i >= 0 {
		value = value[:i]
	}
	if value == "" {
		return "", false
	}
	for _, c := range value {
		if c < '0' || c > '9' {
			return "", false
		}
	}
	mod, err := strconv.Atoi(value)
	if err != nil || mod < 1 || mod > 255 {
		return "", false
	}
	// CSI 1;<col>R is also a cursor position report for row 1, so F3 keeps
	// the historical single-modifier range 2..8 to stay distinguishable.
	if final == 'R' && (mod < 2 || mod > 8) {
		return "", false
	}
	return csiModifierPrefix(param), true
}

// decodeCSIu decodes the kitty/CSI-u form \x1b[<code>;<mod>u (see
// Pane.KittyKeyboard). Enter (13), Escape (27), Backspace (127), Tab (9) and
// Space (32) keep their legacy names, prefixed by modifiers ("shift-enter",
// "ctrl-esc", "alt-backspace", "ctrl-tab"); other printable code points decode
// as text when unmodified and as "<mods>-<rune>" otherwise ("ctrl-i",
// "alt-1"). Legacy terminals never send it, so plain 0x09 stays "tab".
func decodeCSIu(b []byte) (KeyEvent, bool) {
	if len(b) < 4 || b[1] != '[' || b[len(b)-1] != 'u' {
		return KeyEvent{}, false
	}
	fields := strings.SplitN(string(b[2:len(b)-1]), ";", 2)
	codeText := fields[0]
	if i := strings.IndexByte(codeText, ':'); i >= 0 {
		codeText = codeText[:i]
	}
	code, err := strconv.Atoi(codeText)
	if err != nil {
		return KeyEvent{}, false
	}
	prefix := ""
	if len(fields) == 2 {
		prefix = csiModifierPrefix(fields[1])
	}
	switch code {
	case 9:
		return KeyEvent{Key: prefix + "tab"}, true
	case 13:
		return KeyEvent{Key: prefix + "enter"}, true
	case 27:
		return KeyEvent{Key: prefix + "esc"}, true
	case 32:
		return KeyEvent{Key: prefix + "space"}, true
	case 127:
		return KeyEvent{Key: prefix + "backspace"}, true
	}
	if name, ok := kittyFunctionalKey(code); ok {
		return KeyEvent{Key: prefix + name}, true
	}
	if r, ok := kittyKeypadRune(code); ok {
		code = int(r)
	}
	if code > 32 && code <= unicode.MaxRune && unicode.IsPrint(rune(code)) {
		if prefix == "" {
			return KeyEvent{Text: string(rune(code))}, true
		}
		return KeyEvent{Key: prefix + string(rune(code))}, true
	}
	return KeyEvent{}, false
}

// Kitty functional keys live in the Unicode private use area (57344-63743).
const (
	kittyKeypadFirst = 57399 // KP_0
	kittyKeypadLast  = 57427 // KP_BEGIN
	kittyF13         = 57376
	kittyF35         = 57398
	kittyPUAFirst    = 57344
	kittyPUALast     = 63743
)

// kittyKeypadRunes maps KP_0..KP_SEPARATOR (57399-57416) to the characters
// the keypad types; KP_ENTER is handled as a named key.
const kittyKeypadRunes = "0123456789./*-+\x00=,"

// kittyKeypadRune returns the printable character of a keypad key code.
func kittyKeypadRune(code int) (rune, bool) {
	i := code - kittyKeypadFirst
	if i < 0 || i >= len(kittyKeypadRunes) || kittyKeypadRunes[i] == 0 {
		return 0, false
	}
	return rune(kittyKeypadRunes[i]), true
}

// kittyFunctionalKey names the private-use key codes that are not printable:
// keypad Enter and navigation keys get their legacy names, F13-F35 are
// "f13".."f35", and any other private-use code is "key-<code>" so it never
// vanishes silently.
func kittyFunctionalKey(code int) (string, bool) {
	switch code {
	case 57414:
		return "enter", true
	case 57417:
		return "left", true
	case 57418:
		return "right", true
	case 57419:
		return "up", true
	case 57420:
		return "down", true
	case 57421:
		return "pgup", true
	case 57422:
		return "pgdown", true
	case 57423:
		return "home", true
	case 57424:
		return "end", true
	case 57425:
		return "insert", true
	case 57426:
		return "delete", true
	case 57427:
		return "begin", true
	}
	if code >= kittyF13 && code <= kittyF35 {
		return "f" + strconv.Itoa(13+code-kittyF13), true
	}
	if _, ok := kittyKeypadRune(code); ok {
		return "", false
	}
	if code >= kittyPUAFirst && code <= kittyPUALast {
		return "key-" + strconv.Itoa(code), true
	}
	return "", false
}

// decodeModifyOtherKeys decodes the xterm modifyOtherKeys form
// \x1b[27;<mod>;<code>~ for modified letters and Enter (code 13), named
// like the kitty CSI-u forms: alt-enter, shift-enter, ctrl-enter.
func decodeModifyOtherKeys(b []byte) (KeyEvent, bool) {
	if len(b) < 8 || b[1] != '[' || b[len(b)-1] != '~' {
		return KeyEvent{}, false
	}
	fields := strings.Split(string(b[2:len(b)-1]), ";")
	if len(fields) != 3 || fields[0] != "27" {
		return KeyEvent{}, false
	}
	code, err := strconv.Atoi(fields[2])
	prefix := csiModifierPrefix(fields[1])
	name := ""
	switch {
	case code >= 'a' && code <= 'z':
		name = string(rune(code))
	case code == 13:
		name = "enter"
	}
	if err != nil || prefix == "" || name == "" {
		return KeyEvent{}, false
	}
	return KeyEvent{Key: prefix + name}, true
}

// DecodeMouse parses an SGR (\x1b[<…M or \x1b[<…m) mouse report.
// Returns (event, true) on success, (zero, false) if b is not an SGR mouse report.
func DecodeMouse(b []byte) (MouseEvent, bool) {
	// SGR format: \x1b [ < Cb ; Cx ; Cy M|m
	if len(b) < 6 || b[0] != 27 || b[1] != '[' || b[2] != '<' {
		return MouseEvent{}, false
	}
	s := string(b[3:])
	term := s[len(s)-1]
	if term != 'M' && term != 'm' {
		return MouseEvent{}, false
	}
	s = s[:len(s)-1]
	var cb, cx, cy int
	if n, _ := parseInts(s, &cb, &cx, &cy); n != 3 {
		return MouseEvent{}, false
	}
	btn := cb & 3
	motion := cb&32 != 0
	scroll := cb&64 != 0
	makeEvent := func(action MouseAction, button MouseButton) MouseEvent {
		return MouseEvent{
			Action: action, Button: button,
			Shift: cb&4 != 0, Alt: cb&8 != 0, Ctrl: cb&16 != 0,
			X: cx, Y: cy, RawX: cx, RawY: cy,
		}
	}

	var action MouseAction
	var button MouseButton
	switch {
	case scroll && btn == 0:
		return makeEvent(MouseScrollUp, MouseNone), true
	case scroll && btn == 1:
		return makeEvent(MouseScrollDown, MouseNone), true
	case scroll && btn == 2:
		return makeEvent(MouseScrollLeft, MouseNone), true
	case scroll && btn == 3:
		return makeEvent(MouseScrollRight, MouseNone), true
	case motion:
		if btn == 3 {
			action = MouseHover
			button = MouseNone
		} else {
			action = MouseDrag
			button = MouseButton(btn)
		}
	case term == 'M':
		action = MousePress
		button = MouseButton(btn)
	default:
		action = MouseRelease
		button = MouseButton(btn)
	}
	return makeEvent(action, button), true
}

// scanMouse extracts the leading SGR mouse report from b, returning the decoded
// event and the number of bytes consumed. ok is false if b does not start with a
// complete SGR mouse report. It exists to drain a buffer holding several reports:
// \x1b[?1003h any-motion tracking floods multiple reports per read, so a single
// os.File.Read often returns "\x1b[<…M\x1b[<…M\x1b[<…M". Callers loop on the
// remaining bytes to dispatch each report in order.
func scanMouse(b []byte) (MouseEvent, int, bool) {
	if len(b) < 6 || b[0] != 27 || b[1] != '[' || b[2] != '<' {
		return MouseEvent{}, 0, false
	}
	end := -1
	for i := 3; i < len(b); i++ {
		if b[i] == 'M' || b[i] == 'm' {
			end = i
			break
		}
	}
	if end < 0 {
		return MouseEvent{}, 0, false
	}
	ev, ok := DecodeMouse(b[:end+1])
	if !ok {
		return MouseEvent{}, 0, false
	}
	return ev, end + 1, true
}

// ScanMouse scans the next SGR mouse event and consumed byte count from b.
func ScanMouse(b []byte) (MouseEvent, int, bool) {
	return scanMouse(b)
}

// scanKey extracts the leading key event from b, the non-mouse counterpart to
// scanMouse: a single tty read (or several coalesced reads) can carry more
// than one complete key sequence, and a fast terminal can split one escape
// sequence across two reads. ok is false when b ends with bytes that could
// still be the unfinished prefix of a UTF-8 rune or longer escape sequence
// ScanKey scans the next key event and consumed byte count from b.
func ScanKey(b []byte) (KeyEvent, int, bool) {
	return scanKey(b)
}

// scanKey returns the next KeyEvent and the number of bytes consumed from b.
// When b begins with an escape sequence that is valid but incomplete
// wait for more data (or time out and treat a standalone ESC as a plain
// "esc" keypress; see Pane.run) instead of dispatching a wrong decode. When
// ok is true, used is the number of bytes consumed for the returned event.
func scanKey(b []byte) (KeyEvent, int, bool) {
	if len(b) == 0 {
		return KeyEvent{}, 0, true
	}
	switch b[0] {
	case 3, 2, 4, 6, 9, 10, 13, 17, 21, 23, 29, 127, 8:
		return DecodeKey(b[:1]), 1, true
	case 27:
		return scanEscapeKey(b)
	default:
		// Read boundaries are not key boundaries: dispatch one rune so rapid
		// printable shortcuts work even when the tty batches them together.
		// Bracketed paste is handled separately by Pane as a PasteEvent.
		if !utf8.FullRune(b) {
			return KeyEvent{}, 0, false
		}
		_, size := utf8.DecodeRune(b)
		return DecodeKey(b[:size]), size, true
	}
}

// scanEscapeKey handles the b[0] == 27 (ESC) case for scanKey, mirroring the
// escape-sequence forms DecodeKey recognizes so it can report how many bytes
// each one consumes (or that more bytes are needed to tell). CSI sequences are
// scanned whole by scanCSI, so a terminal report never leaves tail bytes behind.
func scanEscapeKey(b []byte) (KeyEvent, int, bool) {
	if len(b) == 1 {
		return KeyEvent{}, 0, false // could be a standalone ESC, or the start of a sequence
	}
	if b[1] == '[' {
		return scanCSI(b)
	}
	if b[1] != 'O' {
		if b[1] >= 0x80 {
			if !utf8.FullRune(b[1:]) {
				return KeyEvent{}, 0, false
			}
			_, n := utf8.DecodeRune(b[1:])
			return DecodeKey(b[:1+n]), 1 + n, true
		}
		return DecodeKey(b[:2]), 2, true
	}
	// SS3 (ESC O <final>): a single final byte follows the introducer.
	if len(b) == 2 {
		return KeyEvent{}, 0, false
	}
	switch b[2] {
	case 'Z', 'A', 'B', 'C', 'D', 'a', 'b', 'c', 'd', 'P', 'Q', 'R', 'S', 'H', 'F':
		return DecodeKey(b[:3]), 3, true
	}
	// Unrecognized SS3 form; consume the 3 bytes seen so far.
	return KeyEvent{}, 3, true
}

// csiMaxLen bounds one CSI sequence so a runaway parameter run cannot hold the
// input buffer forever.
const csiMaxLen = 64

// csiSpan returns the length of the CSI sequence at the start of b, which
// begins with ESC [. Per ECMA-48 it is parameter bytes 0x30-0x3F (this covers
// the private markers <=>?), intermediate bytes 0x20-0x2F and one final byte
// 0x40-0x7E. complete is false while b ends before the final byte. malformed is
// true when a byte outside those classes, or csiMaxLen, ends the scan early; n
// then counts the bytes before it, so the caller consumes them and moves on.
func csiSpan(b []byte) (n int, complete, malformed bool) {
	for i := 2; i < len(b); i++ {
		switch c := b[i]; {
		case c >= 0x40 && c <= 0x7e:
			return i + 1, true, false
		case c >= 0x20 && c <= 0x3f && i < csiMaxLen:
			// parameter or intermediate byte; keep scanning
		default:
			return i, false, true
		}
	}
	return len(b), false, false
}

// scanCSI scans the CSI sequence at the start of b (b begins with ESC [). A
// complete sequence is decoded as a whole by DecodeKey; when that yields no key
// and the sequence is a terminal report, the event is marked Report.
func scanCSI(b []byte) (KeyEvent, int, bool) {
	n, complete, malformed := csiSpan(b)
	if !complete && !malformed {
		return KeyEvent{}, 0, false
	}
	if !complete {
		return KeyEvent{}, n, true
	}
	ev := DecodeKey(b[:n])
	if ev == (KeyEvent{}) && isTerminalReply(b[:n]) {
		ev.Report = true
	}
	return ev, n, true
}

// isTerminalReply reports whether seq, one complete CSI sequence, is a terminal
// report: cursor position (CPR, DECXCPR), DSR status, primary or secondary DA,
// or DECRPM. Such a sequence answers a query and is never a keypress.
func isTerminalReply(seq []byte) bool {
	if len(seq) < 3 || seq[1] != '[' {
		return false
	}
	final := seq[len(seq)-1]
	body := seq[2 : len(seq)-1]
	switch final {
	case 'R': // CPR "ESC [ row ; col R" or DECXCPR "ESC [ ? row ; col ; page R"
		if len(body) > 0 && body[0] == '?' {
			body = body[1:]
		}
		return isNumberList(body)
	case 'n': // DSR status "ESC [ 0 n"
		return isNumberList(body)
	case 'c': // DA reply "ESC [ ? ... c" or secondary DA "ESC [ > ... c"
		return len(body) > 0 && (body[0] == '?' || body[0] == '>') && isNumberList(body[1:])
	case 'y': // DECRPM "ESC [ ? Ps ; Pm $ y"
		n := len(body)
		return n > 1 && body[0] == '?' && body[n-1] == '$' && isNumberList(body[1:n-1])
	}
	return false
}

// isNumberList reports whether s is a non-empty list of decimal numbers
// separated by ';'.
func isNumberList(s []byte) bool {
	if len(s) == 0 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c == ';') {
			return false
		}
	}
	return true
}

// parseInts parses semicolon-separated ints into dst, returning how many were filled.
func parseInts(s string, dst ...*int) (int, error) {
	n := 0
	for _, p := range dst {
		semi := len(s)
		for i, c := range s {
			if c == ';' {
				semi = i
				break
			}
		}
		v := 0
		for _, c := range s[:semi] {
			if c < '0' || c > '9' {
				return n, nil
			}
			v = v*10 + int(c-'0')
		}
		*p = v
		n++
		if semi == len(s) {
			break
		}
		s = s[semi+1:]
	}
	return n, nil
}

// EventResult indicates whether an input event (keyboard or mouse) was consumed,
// whether a widget interaction completed, and whether the application event loop
// should terminate.
// EventResult is a small value struct and must always be returned by value (not pointer).
type EventResult struct {
	Consumed bool
	Quit     bool
	Done     bool // the widget interaction is complete; the host app remains active
}

// Handled returns an EventResult indicating that the event was consumed without quitting.
func Handled() EventResult {
	return EventResult{Consumed: true, Quit: false}
}

// Consumed returns an EventResult indicating that the event was consumed without quitting.
func Consumed() EventResult {
	return EventResult{Consumed: true, Quit: false}
}

// Ignored returns an EventResult indicating that the event was not consumed and does not request quit.
func Ignored() EventResult {
	return EventResult{Consumed: false, Quit: false}
}

// Unhandled returns an EventResult indicating that the event was not handled.
func Unhandled() EventResult {
	return EventResult{Consumed: false, Quit: false}
}

// Quit returns an EventResult indicating that the event was consumed and requests application termination.
func Quit() EventResult {
	return EventResult{Consumed: true, Quit: true}
}

// QuitResult returns an EventResult indicating that the event was consumed and requests application termination.
func QuitResult() EventResult {
	return EventResult{Consumed: true, Quit: true}
}

// DoneResult returns an EventResult indicating that the widget interaction is
// complete, without requesting the host application's event loop to terminate.
func DoneResult() EventResult {
	return EventResult{Consumed: true, Done: true}
}

// DispatchKeyEvent dispatches a key event to a widget.
func DispatchKeyEvent(root Widget, ke KeyEvent) EventResult {
	if root == nil {
		return Ignored()
	}
	return root.ConsumeKey(ke)
}

// DispatchMouseEvent dispatches a mouse event to a widget.
func DispatchMouseEvent(root Widget, me MouseEvent) EventResult {
	if root == nil {
		return Ignored()
	}
	return root.ConsumeMouse(me)
}
