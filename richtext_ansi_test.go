// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"reflect"
	"testing"
)

func TestRichDocumentANSIOutputRules(t *testing.T) {
	tests := []struct {
		name string
		doc  RichDocument
		want string
	}{
		{
			name: "styled last text ends with one reset and no reset line follows an empty line",
			doc: RichDocument{Lines: []RichLine{
				{Spans: []RichSpan{{Text: "a", Style: Style{Bold: true}}}},
				{},
			}},
			want: "\x1b[1ma\x1b[0m\n",
		},
		{
			name: "unstyled span does not repeat default codes",
			doc: RichDocument{Lines: []RichLine{{Spans: []RichSpan{
				{Text: "x"},
				{Text: "y", Style: Style{Bold: true}},
			}}}},
			want: "x\x1b[1my\x1b[0m",
		},
		{
			name: "bold to faint re-emits faint after the shared off code",
			doc: RichDocument{Lines: []RichLine{{Spans: []RichSpan{
				{Text: "a", Style: Style{Bold: true, Dim: true}},
				{Text: "b", Style: Style{Dim: true}},
			}}}},
			want: "\x1b[1m\x1b[2ma\x1b[22m\x1b[2mb\x1b[0m",
		},
		{
			name: "indexed foreground to default keeps the background",
			doc: RichDocument{Lines: []RichLine{{Spans: []RichSpan{
				{Text: "a", Style: Style{FG: ColorIndex(1), BG: ColorIndex(4)}},
				{Text: "b", Style: Style{BG: ColorIndex(4)}},
			}}}},
			want: "\x1b[38;5;1m\x1b[48;5;4ma\x1b[39mb\x1b[0m",
		},
		{
			name: "truecolour foreground to default keeps the background",
			doc: RichDocument{Lines: []RichLine{{Spans: []RichSpan{
				{Text: "a", Style: Style{FG: ColorRGB(1, 2, 3), BG: ColorIndex(4)}},
				{Text: "b", Style: Style{BG: ColorIndex(4)}},
			}}}},
			want: "\x1b[38;2;1;2;3m\x1b[48;5;4ma\x1b[39mb\x1b[0m",
		},
		{
			name: "returning to the default style uses one reset",
			doc: RichDocument{Lines: []RichLine{{Spans: []RichSpan{
				{Text: "a", Style: Style{FG: ColorRGB(1, 2, 3)}},
				{Text: "b"},
			}}}},
			want: "\x1b[38;2;1;2;3ma\x1b[0mb",
		},
		{
			name: "partial attribute removal uses specific off codes",
			doc: RichDocument{Lines: []RichLine{{Spans: []RichSpan{
				{Text: "a", Style: Style{Italic: true, Underline: true, Invert: true, Strike: true}},
				{Text: "b", Style: Style{Underline: true}},
			}}}},
			want: "\x1b[3m\x1b[4m\x1b[7m\x1b[9ma\x1b[23m\x1b[27m\x1b[29mb\x1b[0m",
		},
		{
			name: "empty spans emit nothing",
			doc: RichDocument{Lines: []RichLine{{Spans: []RichSpan{
				{Text: "a"},
				{Text: "", Style: Style{Bold: true}},
				{Text: "b"},
			}}}},
			want: "ab",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.doc.ToANSI(); got != tt.want {
				t.Fatalf("ToANSI() = %q, want %q", got, tt.want)
			}
		})
	}
}

type richRuneStyle struct {
	r     rune
	style Style
}

func richRuneStyles(doc RichDocument) []richRuneStyle {
	var out []richRuneStyle
	for lineIndex, line := range doc.Lines {
		if lineIndex > 0 {
			out = append(out, richRuneStyle{r: '\n'})
		}
		for _, span := range line.Spans {
			for _, r := range span.Text {
				out = append(out, richRuneStyle{r: r, style: span.Style})
			}
		}
	}
	return out
}

func TestRichDocumentANSIRoundTripsEveryAttribute(t *testing.T) {
	original := RichDocument{Lines: []RichLine{
		{Spans: []RichSpan{
			{Text: "B", Style: Style{Bold: true}},
			{Text: "D", Style: Style{Dim: true}},
			{Text: "I", Style: Style{Italic: true}},
			{Text: "U", Style: Style{Underline: true}},
			{Text: "V", Style: Style{Invert: true}},
			{Text: "S", Style: Style{Strike: true}},
			{Text: "f", Style: Style{FG: ColorIndex(2)}},
			{Text: "g", Style: Style{FG: ColorRGB(1, 2, 3), BG: ColorIndex(200)}},
			{Text: "h", Style: Style{FG: ColorIndex(9), BG: ColorRGB(9, 8, 7), Bold: true, Dim: true, Italic: true, Underline: true, Invert: true, Strike: true}},
		}},
		{Spans: []RichSpan{
			{Text: "界x", Style: Style{Bold: true}},
			{Text: "z"},
		}},
	}}
	var parsed RichDocument
	parsed.FromANSI(original.ToANSI())
	if got, want := richRuneStyles(parsed), richRuneStyles(original); !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip styles = %+v, want %+v (ANSI %q)", got, want, original.ToANSI())
	}
}
