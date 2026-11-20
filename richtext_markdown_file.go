// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"fmt"
	"strings"
)

// markdownLCSCells caps the longest-common-subsequence table (old lines times
// new lines). Above it, unchanged lines are matched in order by content.
const markdownLCSCells = 1 << 20

// markdownSourceLine is one line of the last loaded or saved Markdown file: the
// text as written, its line break, and the content key that matches it.
type markdownSourceLine struct {
	raw string
	eol string
	key string
}

// richDocumentFromMarkdown loads a Markdown file. Each line renders with the
// subset, except lines in a fenced code block, which stay plain. The raw text
// and line break of every line are returned as the source for saving. The
// first line break sets CRLF or LF for lines written without a source.
func richDocumentFromMarkdown(input string) (RichDocument, richFileFormat, []markdownSourceLine) {
	var format richFileFormat
	pieces := strings.SplitAfter(input, "\n")
	if last := pieces[len(pieces)-1]; last == "" && len(pieces) > 1 {
		pieces = pieces[:len(pieces)-1]
		format.finalNewline = true
	}
	source := make([]markdownSourceLine, len(pieces))
	for i, piece := range pieces {
		raw, eol := piece, ""
		if strings.HasSuffix(piece, "\n") {
			raw, eol = piece[:len(piece)-1], "\n"
			if strings.HasSuffix(raw, "\r") {
				raw, eol = raw[:len(raw)-1], "\r\n"
			}
		}
		source[i] = markdownSourceLine{raw: raw, eol: eol}
	}
	for _, line := range source {
		if line.eol != "" {
			format.crlf = line.eol == "\r\n"
			break
		}
	}
	doc := RichDocument{Lines: make([]RichLine, len(source))}
	var fence markdownFence
	for i := range source {
		raw := source[i].raw
		var line RichLine
		if fence.step(raw) {
			line = markdownPlainLine(raw)
		} else {
			line = markdownRenderLine(raw)
		}
		doc.Lines[i] = line
		source[i].key = markdownLineKey(line.Spans)
	}
	return doc, format, source
}

// markdownFence tracks the fenced code block a line is in, as the loader sees
// it. A fence opens with three or more backticks or tildes and closes with a
// run of the same character at least as long, alone on its line.
type markdownFence struct {
	c byte
	n int
}

// active reports whether the next line is inside a fenced code block.
func (f markdownFence) active() bool {
	return f.c != 0
}

// step consumes one line of text and reports whether it is inside a fenced code
// block, including the opening and closing lines. It then updates the state.
func (f *markdownFence) step(text string) (inFence bool) {
	c, n, bare := markdownFenceLine(text)
	inFence = f.c != 0 || n > 0
	switch {
	case f.c != 0:
		if c == f.c && n >= f.n && bare {
			f.c, f.n = 0, 0
		}
	case n > 0:
		f.c, f.n = c, n
	}
	return inFence
}

// markdownFenceLine reports the fence marker of raw: its character, its run
// length, and whether only spaces follow the run. A line is a fence when the run
// is at least three characters and indented by at most three spaces; n is 0 otherwise.
func markdownFenceLine(raw string) (c byte, n int, bare bool) {
	trimmed := strings.TrimLeft(raw, " ")
	if len(raw)-len(trimmed) > 3 || trimmed == "" || (trimmed[0] != '`' && trimmed[0] != '~') {
		return 0, 0, false
	}
	c = trimmed[0]
	n = markdownRunLength(trimmed, 0, c)
	if n < 3 {
		return 0, 0, false
	}
	return c, n, strings.TrimLeft(trimmed[n:], " ") == ""
}

// markdownLineKey is the content of a line: its text and styles, merged. Lines
// with equal keys render the same, so a saved line can stand in for its source.
func markdownLineKey(spans []RichSpan) string {
	var key strings.Builder
	for _, span := range mergeRichSpans(spans) {
		fmt.Fprintf(&key, "%q%v;", span.Text, span.Style)
	}
	return key.String()
}

// markdownPlainLine is a line with its text and no styles.
func markdownPlainLine(raw string) RichLine {
	if raw == "" {
		return RichLine{}
	}
	return RichLine{Spans: []RichSpan{{Text: raw}}}
}

// markdownFileBytes serializes doc as Markdown with the line breaks of format.
// A line whose content matches a source line is written as that source line, so
// untouched lines keep their bytes. Any other line is written with canonical
// markers when it has styles, and verbatim when it has none. It returns the
// text and the source for the next save.
func markdownFileBytes(doc *RichDocument, format richFileFormat, source []markdownSourceLine) (string, []markdownSourceLine) {
	keys := make([]string, len(doc.Lines))
	for i, line := range doc.Lines {
		keys[i] = markdownLineKey(line.Spans)
	}
	oldKeys := make([]string, len(source))
	for i := range source {
		oldKeys[i] = source[i].key
	}
	match := markdownMatch(oldKeys, keys)
	defaultEOL := "\n"
	if format.crlf {
		defaultEOL = "\r\n"
	}
	var out strings.Builder
	next := make([]markdownSourceLine, len(doc.Lines))
	last := len(doc.Lines) - 1
	var fence markdownFence
	for i, line := range doc.Lines {
		text, eol := markdownLineText(line, fence.active()), ""
		if j := match[i]; j >= 0 {
			text, eol = source[j].raw, source[j].eol
		}
		fence.step(text)
		if eol == "" {
			eol = defaultEOL
		}
		if i == last && !format.finalNewline {
			eol = ""
		}
		out.WriteString(text)
		out.WriteString(eol)
		next[i] = markdownSourceLine{raw: text, eol: eol, key: keys[i]}
	}
	return out.String(), next
}

// markdownLineText is the text of a line that has no source. A styled line is
// written with canonical markers and escaped literal markers, unless it sits in a
// fenced code block, where markers would be code: there it is written as its
// visible text. An unstyled line is written verbatim.
func markdownLineText(line RichLine, inFence bool) string {
	if markdownStyled(line) && !inFence {
		return markdownWrite(line.Spans, true)
	}
	var text strings.Builder
	for _, span := range line.Spans {
		text.WriteString(span.Text)
	}
	return text.String()
}

// markdownMatch pairs each new line with the old line it is unchanged from:
// match[i] is the old index, or -1 for an edited or inserted line. The common
// prefix and suffix are matched first, then the middle uses a longest common
// subsequence, or in-order matching by content above markdownLCSCells.
func markdownMatch(old, cur []string) []int {
	match := make([]int, len(cur))
	for i := range match {
		match[i] = -1
	}
	p := 0
	for p < len(old) && p < len(cur) && old[p] == cur[p] {
		match[p] = p
		p++
	}
	s := 0
	for s < len(old)-p && s < len(cur)-p && old[len(old)-1-s] == cur[len(cur)-1-s] {
		match[len(cur)-1-s] = len(old) - 1 - s
		s++
	}
	a, b := old[p:len(old)-s], cur[p:len(cur)-s]
	var pairs []int
	if len(a)*len(b) <= markdownLCSCells {
		pairs = markdownLCS(a, b)
	} else {
		pairs = markdownInOrder(a, b)
	}
	for j, i := range pairs {
		if i >= 0 {
			match[p+j] = p + i
		}
	}
	return match
}

// markdownLCS returns, for each b index, the matching a index of a longest
// common subsequence, or -1.
func markdownLCS(a, b []string) []int {
	width := len(b) + 1
	table := make([]int, (len(a)+1)*width)
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				table[i*width+j] = table[(i+1)*width+j+1] + 1
			} else {
				table[i*width+j] = max(table[(i+1)*width+j], table[i*width+j+1])
			}
		}
	}
	pairs := make([]int, len(b))
	for j := range pairs {
		pairs[j] = -1
	}
	for i, j := 0, 0; i < len(a) && j < len(b); {
		switch {
		case a[i] == b[j]:
			pairs[j] = i
			i++
			j++
		case table[(i+1)*width+j] >= table[i*width+j+1]:
			i++
		default:
			j++
		}
	}
	return pairs
}

// markdownInOrder matches each b line to the first unused a line with the same
// key. Each a line is used once, so no two new lines take the same source text.
func markdownInOrder(a, b []string) []int {
	free := make(map[string][]int, len(a))
	for i, key := range a {
		free[key] = append(free[key], i)
	}
	pairs := make([]int, len(b))
	for j, key := range b {
		pairs[j] = -1
		if queue := free[key]; len(queue) > 0 {
			pairs[j] = queue[0]
			free[key] = queue[1:]
		}
	}
	return pairs
}
