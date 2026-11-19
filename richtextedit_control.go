// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"strings"

	"ubunatic.com/loom/measure"
)

// richControlRune reports the C0 controls, tab included, and DEL. Text files may
// hold them; they are never cluster-merged with neighbours.
func richControlRune(r rune) bool {
	return r < 0x20 || r == 0x7f
}

// richClusters splits text into display clusters. Each control rune is one
// cluster, so offsets count it once. measure.Clusters drops control runes, so
// the text between them is split by it. ASCII control bytes never occur inside
// a multi-byte UTF-8 sequence, so a byte scan is safe.
func richClusters(text string) []string {
	var out []string
	start := 0
	for i := 0; i < len(text); i++ {
		if !richControlRune(rune(text[i])) {
			continue
		}
		out = append(out, measure.Clusters(text[start:i])...)
		out = append(out, text[i:i+1])
		start = i + 1
	}
	return append(out, measure.Clusters(text[start:])...)
}

// richTextCellWidth returns the cells text fills when drawn from column col:
// each control rune takes its glyph width, which measure.StringWidth does not
// count (issue 488 M1), and a tab fills the cells up to the next tab stop
// (issue 488 M2).
func richTextCellWidth(text string, col int) int {
	width := 0
	for _, cluster := range richClusters(text) {
		_, w := richClusterDisplay(cluster, col+width)
		width += w
	}
	return width
}

// richClusterDisplay returns the text drawn for a cluster that starts at column
// col, and its cell width. A tab draws spaces up to the next tab stop from the
// spec; any other control rune draws the spec control glyph.
func richClusterDisplay(cluster string, col int) (string, int) {
	if len(cluster) == 1 && richControlRune(rune(cluster[0])) {
		if cluster == "\t" {
			stop := max(1, SpeccedDefaults.RichTextEdit.FileTypes.TabStop)
			width := stop - col%stop
			return strings.Repeat(" ", width), width
		}
		glyph := SpeccedDefaults.RichTextEdit.FileTypes.ControlGlyph
		return glyph, measure.StringWidth(glyph)
	}
	return cluster, measure.StringWidth(cluster)
}
