// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

// ToANSI serializes visible text and SGR styling. Each span emits only the codes
// that change from the previous span. A reset closes styled text before each
// line break, so a line that ends in plain text has no reset. Empty spans emit
// nothing.
// Pill labels are serialized as text; semantic metadata remains in the document.
func (d RichDocument) ToANSI() string {
	var out []byte
	current := Style{}
	for lineIndex, line := range d.Lines {
		for _, span := range line.Spans {
			if span.Text == "" {
				continue
			}
			out = appendRichSGR(out, current, span.Style)
			current = span.Style
			out = append(out, span.Text...)
		}
		if current != (Style{}) {
			out = append(out, "\x1b[0m"...)
			current = Style{}
		}
		if lineIndex+1 < len(d.Lines) {
			out = append(out, '\n')
		}
	}
	return string(out)
}

// appendRichSGR appends the codes that change the terminal state from prev to
// next. Off codes come first; 22 clears both bold and faint, so a kept one is
// re-emitted. A transition to the default style is a single reset.
func appendRichSGR(b []byte, prev, next Style) []byte {
	if prev == next {
		return b
	}
	if next == (Style{}) {
		return append(b, "\x1b[0m"...)
	}
	cur := prev
	if (cur.Bold && !next.Bold) || (cur.Dim && !next.Dim) {
		b = append(b, "\x1b[22m"...)
		cur.Bold, cur.Dim = false, false
	}
	if cur.Italic && !next.Italic {
		b = append(b, "\x1b[23m"...)
		cur.Italic = false
	}
	if cur.Underline && !next.Underline {
		b = append(b, "\x1b[24m"...)
		cur.Underline = false
	}
	if cur.Invert && !next.Invert {
		b = append(b, "\x1b[27m"...)
		cur.Invert = false
	}
	if cur.Strike && !next.Strike {
		b = append(b, "\x1b[29m"...)
		cur.Strike = false
	}
	if next.Bold && !cur.Bold {
		b = append(b, "\x1b[1m"...)
	}
	if next.Dim && !cur.Dim {
		b = append(b, "\x1b[2m"...)
	}
	if next.Italic && !cur.Italic {
		b = append(b, "\x1b[3m"...)
	}
	if next.Underline && !cur.Underline {
		b = append(b, "\x1b[4m"...)
	}
	if next.Invert && !cur.Invert {
		b = append(b, "\x1b[7m"...)
	}
	if next.Strike && !cur.Strike {
		b = append(b, "\x1b[9m"...)
	}
	if next.FG != cur.FG {
		if next.FG == ColorReset() {
			b = append(b, "\x1b[39m"...)
		} else {
			b = next.FG.AppendFG(b, ColorProfileTrueColor)
		}
	}
	if next.BG != cur.BG {
		if next.BG == ColorReset() {
			b = append(b, "\x1b[49m"...)
		} else {
			b = next.BG.AppendBG(b, ColorProfileTrueColor)
		}
	}
	return b
}
