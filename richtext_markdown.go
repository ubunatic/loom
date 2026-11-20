// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import "strings"

// The Markdown subset of a text file (issue 488 M2). Inline **bold**, *italic*
// (***both***), ~~strike~~ and <ins>/<u> underline render as styles. A backslash
// escapes * ~ < and \ . Inline code spans and block prefixes (#, -, >) stay
// text, with their markers visible. A line that does not read back unchanged
// stays plain text.

// markdownOpen is an open inline marker: its token and the output size when it
// was opened, so an empty styled run is rejected.
type markdownOpen struct {
	token string
	start int
}

// markdownRenderLine returns the rendered line for one source line of a
// Markdown file. The line is plain text when the subset does not parse, or when
// the canonical form does not parse back to the same spans.
func markdownRenderLine(raw string) RichLine {
	spans, ok := markdownParseLine(raw)
	if !ok || !markdownSameSpans(spans, markdownReparse(spans)) {
		return markdownPlainLine(raw)
	}
	return RichLine{Spans: spans}
}

// markdownSubsetStable reports whether spans survive a write and read back
// unchanged. The editor refuses a style action that fails this check.
func markdownSubsetStable(spans []RichSpan) bool {
	return markdownSameSpans(mergeRichSpans(spans), markdownReparse(spans))
}

func markdownReparse(spans []RichSpan) []RichSpan {
	again, ok := markdownParseLine(markdownWrite(spans, true))
	if !ok {
		return nil
	}
	return again
}

func markdownSameSpans(a, b []RichSpan) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Text != b[i].Text || a[i].Style != b[i].Style {
			return false
		}
	}
	return true
}

// markdownParseLine parses one line. ok is false when the line must stay plain:
// a marker that does not close, a crossed or empty pair, or an unclosed code span.
func markdownParseLine(raw string) (spans []RichSpan, ok bool) {
	var stack []markdownOpen
	out := 0
	emit := func(text string) {
		if text == "" {
			return
		}
		out += len(text)
		style := markdownStyleOf(stack)
		if n := len(spans); n > 0 && spans[n-1].Style == style {
			spans[n-1].Text += text
			return
		}
		spans = append(spans, RichSpan{Text: text, Style: style})
	}
	push := func(token string) {
		stack = append(stack, markdownOpen{token: token, start: out})
	}
	// popHTML closes the innermost <ins> or <u> when it matches token.
	popHTML := func(token string) bool {
		k := len(stack) - 1
		if k < 0 || stack[k].token != token || stack[k].start == out {
			return false
		}
		stack = stack[:k]
		return true
	}
	for i := 0; i < len(raw); {
		switch c := raw[i]; c {
		case '\\':
			if i+1 < len(raw) && strings.IndexByte("*~<\\`", raw[i+1]) >= 0 {
				emit(raw[i+1 : i+2])
				i += 2
				continue
			}
			emit(raw[i : i+1])
			i++
		case '`':
			n := markdownRunLength(raw, i, '`')
			end := markdownClosingBackticks(raw, i+n, n)
			if end < 0 {
				return nil, false
			}
			emit(raw[i : end+n])
			i = end + n
		case '<':
			switch {
			case strings.HasPrefix(raw[i:], "<ins>"):
				push("<ins>")
				i += len("<ins>")
			case strings.HasPrefix(raw[i:], "<u>"):
				push("<u>")
				i += len("<u>")
			case strings.HasPrefix(raw[i:], "</ins>"):
				if !popHTML("<ins>") {
					return nil, false
				}
				i += len("</ins>")
			case strings.HasPrefix(raw[i:], "</u>"):
				if !popHTML("<u>") {
					return nil, false
				}
				i += len("</u>")
			default:
				emit("<")
				i++
			}
		case '*', '~':
			n := markdownRunLength(raw, i, c)
			if c == '~' && n != 2 {
				if n == 1 {
					emit("~")
					i++
					continue
				}
				return nil, false
			}
			// A single * is italic: it needs a non-space neighbour on the side it
			// opens or closes, so bullets and "2 * 3" stay text.
			odd := n%2 == 1
			canOpen := i+n < len(raw) && (!odd || !markdownSpace(raw[i+n]))
			canClose := i > 0 && (!odd || !markdownSpace(raw[i-1]))
			if canClose {
				rem, k := n, len(stack)
				for k > 0 && rem > 0 && markdownCloses(c, stack[k-1].token, rem) {
					rem -= len(stack[k-1].token)
					k--
				}
				if k < len(stack) {
					for _, open := range stack[k:] {
						if open.start == out {
							return nil, false
						}
					}
					stack = stack[:k]
					if rem > 0 {
						if !canOpen {
							return nil, false
						}
						pushMarkdownRun(push, c, rem)
					}
					i += n
					continue
				}
			}
			if canOpen {
				pushMarkdownRun(push, c, n)
				i += n
				continue
			}
			emit(raw[i : i+n])
			i += n
		default:
			j := i + 1
			for j < len(raw) && strings.IndexByte("\\`<*~", raw[j]) < 0 {
				j++
			}
			emit(raw[i:j])
			i = j
		}
	}
	if len(stack) > 0 {
		return nil, false
	}
	return spans, true
}

// pushMarkdownRun opens a run of n marker characters: ** pairs first, then a
// single * or ~~ token, so ***x*** opens bold outside italic.
func pushMarkdownRun(push func(string), c byte, n int) {
	if c == '~' {
		push("~~")
		return
	}
	for ; n >= 2; n -= 2 {
		push("**")
	}
	if n == 1 {
		push("*")
	}
}

// markdownCloses reports whether a run of c can close token with rem characters left.
func markdownCloses(c byte, token string, rem int) bool {
	if c == '~' {
		return token == "~~" && rem >= 2
	}
	return (token == "*" || token == "**") && len(token) <= rem
}

// markdownStyleOf returns the style of text written inside the open markers.
func markdownStyleOf(stack []markdownOpen) Style {
	var style Style
	for _, open := range stack {
		switch open.token {
		case "**":
			style.Bold = true
		case "*":
			style.Italic = true
		case "~~":
			style.Strike = true
		case "<ins>", "<u>":
			style.Underline = true
		}
	}
	return style
}

// markdownRunLength returns how many consecutive bytes equal c at i.
func markdownRunLength(raw string, i int, c byte) int {
	n := 0
	for i+n < len(raw) && raw[i+n] == c {
		n++
	}
	return n
}

// markdownClosingBackticks returns the start of the next run of exactly n
// backticks at or after from, or -1.
func markdownClosingBackticks(raw string, from, n int) int {
	for j := from; j < len(raw); {
		if raw[j] != '`' {
			j++
			continue
		}
		m := markdownRunLength(raw, j, '`')
		if m == n {
			return j
		}
		j += m
	}
	return -1
}

func markdownSpace(c byte) bool {
	return c == ' ' || c == '\t'
}

var markdownEscaper = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `~`, `\~`, `<`, `\<`, "`", "\\`")

// markdownEdgeSpaces moves whitespace at the edge of a styled span into a plain
// span when an odd star run must sit beside it. An odd run cannot close after a
// space or open before one (see markdownParseLine), so only a space before a
// closing odd run, or after an opening odd run, moves. A space before an opener
// (`**a *b*`) or after a closer stays where it is. Even runs keep their spaces.
func markdownEdgeSpaces(spans []RichSpan) []RichSpan {
	var live []RichSpan
	for _, span := range spans {
		if span.Text != "" {
			live = append(live, span)
		}
	}
	var out []RichSpan
	var prev []string
	for i, span := range live {
		cur := markdownTokens(span.Style)
		if len(cur) == 0 {
			out = append(out, span)
			prev = nil
			continue
		}
		var next []string
		if i+1 < len(live) {
			next = markdownTokens(live[i+1].Style)
		}
		text := span.Text
		lead := 0
		if len(cur) > markdownCommon(prev, cur) && markdownStarsOdd(markdownBoundary(prev, cur), true) {
			for lead < len(text) && markdownSpace(text[lead]) {
				lead++
			}
		}
		rest := text[lead:]
		trail := 0
		if len(cur) > markdownCommon(cur, next) && markdownStarsOdd(markdownBoundary(cur, next), false) {
			for trail < len(rest) && markdownSpace(rest[len(rest)-1-trail]) {
				trail++
			}
		}
		core := rest[:len(rest)-trail]
		plain := span.Style
		plain.Bold, plain.Italic, plain.Underline, plain.Strike = false, false, false, false
		if lead > 0 {
			out = append(out, RichSpan{Text: text[:lead], Style: plain})
		}
		if core != "" {
			out = append(out, RichSpan{Text: core, Style: span.Style})
		}
		if trail > 0 {
			out = append(out, RichSpan{Text: rest[len(rest)-trail:], Style: plain})
		}
		prev = nil
		if core != "" && trail == 0 {
			prev = cur
		}
	}
	return out
}

// markdownCommon returns how many leading tokens from and to share.
func markdownCommon(from, to []string) int {
	k := 0
	for k < len(from) && k < len(to) && from[k] == to[k] {
		k++
	}
	return k
}

// markdownBoundary is the markers written between a span styled from and a span
// styled to: closers of from beyond the common prefix, then openers of to.
func markdownBoundary(from, to []string) string {
	k := markdownCommon(from, to)
	var b strings.Builder
	for j := len(from) - 1; j >= k; j-- {
		b.WriteString(markdownCloser(from[j]))
	}
	for _, token := range to[k:] {
		b.WriteString(token)
	}
	return b.String()
}

// markdownStarsOdd reports whether the star run at one edge of boundary is odd.
// atEnd picks the run at the right edge, the one beside the text that follows.
func markdownStarsOdd(boundary string, atEnd bool) bool {
	var n int
	if atEnd {
		n = len(boundary) - len(strings.TrimRight(boundary, "*"))
	} else {
		n = len(boundary) - len(strings.TrimLeft(boundary, "*"))
	}
	return n%2 == 1
}

// markdownWrite serializes spans as canonical Markdown: markers open in the
// order ~~, **, *, <ins> and close in reverse. With escape set, literal marker
// characters in the text are escaped and edge spaces are kept outside odd runs.
func markdownWrite(spans []RichSpan, escape bool) string {
	if escape {
		spans = markdownEdgeSpaces(spans)
	}
	var out strings.Builder
	var open []string
	for _, span := range spans {
		want := markdownTokens(span.Style)
		k := 0
		for k < len(open) && k < len(want) && open[k] == want[k] {
			k++
		}
		for j := len(open) - 1; j >= k; j-- {
			out.WriteString(markdownCloser(open[j]))
		}
		open = append(open[:k:k], want[k:]...)
		for _, token := range want[k:] {
			out.WriteString(token)
		}
		text := span.Text
		if escape {
			text = markdownEscaper.Replace(text)
		}
		out.WriteString(text)
	}
	for j := len(open) - 1; j >= 0; j-- {
		out.WriteString(markdownCloser(open[j]))
	}
	return out.String()
}

// markdownTokens lists the markers a style needs, outermost first.
func markdownTokens(style Style) []string {
	var tokens []string
	if style.Strike {
		tokens = append(tokens, "~~")
	}
	if style.Bold {
		tokens = append(tokens, "**")
	}
	if style.Italic {
		tokens = append(tokens, "*")
	}
	if style.Underline {
		tokens = append(tokens, "<ins>")
	}
	return tokens
}

func markdownCloser(token string) string {
	if token == "<ins>" {
		return "</ins>"
	}
	return token
}

// markdownLinesReadBack reports whether the lines from..to (inclusive) save and
// load with the same styles, as a style action needs. Lines outside the range
// are not checked, but their fences count, as they do when the file loads. A
// styled line must read back on its own and must not sit in a fenced code block,
// where its markers would be code. An unstyled line must not read back styled.
func markdownLinesReadBack(lines []RichLine, from, to int) bool {
	var fence markdownFence
	for i, line := range lines {
		text := markdownLineText(line, fence.active())
		inFence := fence.step(text)
		if i < from || i > to {
			continue
		}
		switch {
		case inFence:
			if markdownStyled(line) {
				return false
			}
		case markdownStyled(line):
			if !markdownSubsetStable(line.Spans) {
				return false
			}
		default:
			if markdownStyled(markdownRenderLine(text)) {
				return false
			}
		}
	}
	return true
}

// markdownStyled reports whether any span of line has a Markdown style marker.
func markdownStyled(line RichLine) bool {
	for _, span := range line.Spans {
		if len(markdownTokens(span.Style)) > 0 {
			return true
		}
	}
	return false
}
