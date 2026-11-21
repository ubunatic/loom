// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import "strings"

// sanitizePasteMultiLine makes pasted or clipboard text safe to store in a
// multi-line widget. CR and CRLF become LF, NEL (U+0085) becomes LF, invalid
// UTF-8 becomes U+FFFD, and every other control character is dropped: C0
// except tab and LF (ESC included), DEL and C1. Tab and LF are kept.
func sanitizePasteMultiLine(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.ToValidUTF8(text, "�")
	return strings.Map(func(r rune) rune {
		switch {
		case r == 0x85:
			return '\n'
		case r == '\n' || r == '\t':
			return r
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0):
			return -1
		}
		return r
	}, text)
}

// sanitizePasteSingleLine is sanitizePasteMultiLine for single-line widgets:
// each line break and each tab becomes one space.
func sanitizePasteSingleLine(text string) string {
	return strings.NewReplacer("\n", " ", "\t", " ").Replace(sanitizePasteMultiLine(text))
}
