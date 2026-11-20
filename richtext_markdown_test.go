// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"strings"
	"testing"
)

// mdShow writes spans as {flags|text} pairs; flags are B, I, U, S in that order.
func mdShow(spans []RichSpan) string {
	var b strings.Builder
	for _, span := range spans {
		flags := ""
		if span.Style.Bold {
			flags += "B"
		}
		if span.Style.Italic {
			flags += "I"
		}
		if span.Style.Underline {
			flags += "U"
		}
		if span.Style.Strike {
			flags += "S"
		}
		b.WriteString("{" + flags + "|" + span.Text + "}")
	}
	return b.String()
}

func TestMarkdownRenderLineSubset(t *testing.T) {
	cases := []struct {
		raw, want string
	}{
		{"**bold**", "{B|bold}"},
		{"a *it* b", "{|a }{I|it}{| b}"},
		{"***both***", "{BI|both}"},
		{"~~gone~~", "{S|gone}"},
		{"<ins>u</ins> <u>v</u>", "{U|u}{| }{U|v}"},
		{`\*x\*`, "{|*x*}"},
		{`\\ \~ \<`, `{|\ ~ <}`},
		{`a\b`, `{|a\b}`},
		{"`**x**`", "{|`**x**`}"},
		{"**/*.go", "{|**/*.go}"},
		{"**open", "{|**open}"},
		{"# **Title**", "{|# }{B|Title}"},
		{"- *item*", "{|- }{I|item}"},
		{"2 * 3", "{|2 * 3}"},
		{"x ** y", "{|x ** y}"},
		{"a~b~c", "{|a~b~c}"},
		{"<div>x</div>", "{|<div>x</div>}"},
		{"****", "{|****}"},
		{"<ins></ins>", "{|<ins></ins>}"},
		{`**a\*b**`, "{B|a*b}"},
		{"** world**", "{B| world}"},
		{"**a *b* c**", "{B|a }{BI|b}{B| c}"},
		{"", ""},
		{"\\`x", "{|`x}"},
	}
	for _, tc := range cases {
		line := markdownRenderLine(tc.raw)
		if got := mdShow(line.Spans); got != tc.want {
			t.Errorf("markdownRenderLine(%q) = %s, want %s", tc.raw, got, tc.want)
		}
	}
}

func TestMarkdownWriteCanonical(t *testing.T) {
	cases := []struct {
		name  string
		spans []RichSpan
		want  string
	}{
		{"bold", []RichSpan{{Text: "x", Style: Style{Bold: true}}}, "**x**"},
		{"nested bold italic", []RichSpan{{Text: "x", Style: Style{Bold: true, Italic: true}}}, "***x***"},
		{"underline", []RichSpan{{Text: "x", Style: Style{Underline: true}}}, "<ins>x</ins>"},
		{"strike", []RichSpan{{Text: "x", Style: Style{Strike: true}}}, "~~x~~"},
		{"style change keeps nesting", []RichSpan{
			{Text: "A", Style: Style{Bold: true, Italic: true}},
			{Text: "B", Style: Style{Bold: true}},
		}, "***A*B**"},
		{"adjacent italic then bold", []RichSpan{
			{Text: "a", Style: Style{Italic: true}},
			{Text: "b", Style: Style{Bold: true}},
		}, "*a***b**"},
		{"escapes literal markers in styled text", []RichSpan{
			{Text: "a*b~c<d\\e", Style: Style{Bold: true}},
		}, `**a\*b\~c\<d\\e**`},
		{"escapes a backtick so the line cannot open a code span or fence", []RichSpan{
			{Text: "`x", Style: Style{Bold: true}},
		}, "**\\`x**"},
	}
	for _, tc := range cases {
		if got := markdownWrite(tc.spans, true); got != tc.want {
			t.Errorf("%s: markdownWrite = %q, want %q", tc.name, got, tc.want)
		}
	}
	if got := markdownWrite([]RichSpan{{Text: "2 * 3 \\x"}}, false); got != `2 * 3 \x` {
		t.Errorf("unescaped write = %q, want verbatim text", got)
	}
}

// TestMarkdownWriteReadsBack checks that canonical output renders to the same
// spans, for every span shape the editor can produce.
func TestMarkdownWriteReadsBack(t *testing.T) {
	shapes := [][]RichSpan{
		{{Text: "Hello", Style: Style{Bold: true}}, {Text: " world"}},
		{{Text: " lead", Style: Style{Bold: true}}, {Text: "tail ", Style: Style{Bold: true}}},
		{{Text: "a", Style: Style{Italic: true}}, {Text: "b", Style: Style{Bold: true}}},
		{{Text: "A", Style: Style{Bold: true, Italic: true}}, {Text: "B", Style: Style{Italic: true}}},
		{{Text: "star*and~tilde", Style: Style{Strike: true, Underline: true}}},
		{{Text: "x "}, {Text: "y", Style: Style{Bold: true, Italic: true, Strike: true, Underline: true}}},
	}
	for _, spans := range shapes {
		written := markdownWrite(spans, true)
		again := markdownRenderLine(written)
		if mdShow(again.Spans) != mdShow(mergeRichSpans(spans)) {
			t.Errorf("write %q reads back as %s, want %s", written, mdShow(again.Spans), mdShow(mergeRichSpans(spans)))
		}
	}
}

func TestMarkdownSubsetStable(t *testing.T) {
	if !markdownSubsetStable([]RichSpan{{Text: "a", Style: Style{Bold: true}}, {Text: " b"}}) {
		t.Error("bold word followed by plain text must be stable")
	}
	if markdownSubsetStable([]RichSpan{{Text: "a"}, {Text: " b", Style: Style{Italic: true}}}) {
		t.Error("italic run starting with a space cannot be written as a single marker pair")
	}
}

// TestMarkdownWriteEdgeSpaces covers spaces typed at the edge of an italic run.
// A single * cannot sit beside a space, so the space moves outside the marker.
func TestMarkdownWriteEdgeSpaces(t *testing.T) {
	cases := []struct {
		name  string
		spans []RichSpan
		want  string
		show  string
	}{
		{"space at end of italic", []RichSpan{{Text: "a ", Style: Style{Italic: true}}}, "*a* ", "{I|a}{| }"},
		{"italic then plain", []RichSpan{{Text: "a ", Style: Style{Italic: true}}, {Text: "b"}}, "*a* b", "{I|a}{| b}"},
		{"space before italic", []RichSpan{{Text: "x"}, {Text: " a", Style: Style{Italic: true}}}, "x *a*", "{|x }{I|a}"},
		{"bold keeps its space", []RichSpan{{Text: "a ", Style: Style{Bold: true}}}, "**a **", "{B|a }"},
		{"bold then italic", []RichSpan{{Text: "a ", Style: Style{Bold: true}}, {Text: "b", Style: Style{Italic: true}}}, "**a** *b*", "{B|a}{| }{I|b}"},
		{"bold italic then italic", []RichSpan{{Text: "a ", Style: Style{Bold: true, Italic: true}}, {Text: "b", Style: Style{Italic: true}}}, "***a ****b*", "{BI|a }{I|b}"},
	}
	for _, tc := range cases {
		written := markdownWrite(tc.spans, true)
		if written != tc.want {
			t.Errorf("%s: markdownWrite = %q, want %q", tc.name, written, tc.want)
		}
		if got := mdShow(markdownRenderLine(written).Spans); got != tc.show {
			t.Errorf("%s: %q reads back as %s, want %s", tc.name, written, got, tc.show)
		}
	}
}
