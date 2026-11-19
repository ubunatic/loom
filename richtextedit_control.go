// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import "ubunatic.com/loom/measure"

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

// richTextCellWidth returns the cells text is drawn at: each control rune takes
// its glyph width, which measure.StringWidth does not count (issue 488 M1).
func richTextCellWidth(text string) int {
	width := 0
	for _, cluster := range richClusters(text) {
		_, w := richClusterDisplay(cluster)
		width += w
	}
	return width
}

// richClusterDisplay returns the text drawn for a cluster and its cell width.
// A control rune is drawn as the spec control glyph; a tab takes one space cell.
func richClusterDisplay(cluster string) (string, int) {
	if len(cluster) == 1 && richControlRune(rune(cluster[0])) {
		if cluster == "\t" {
			return " ", 1
		}
		glyph := SpeccedDefaults.RichTextEdit.FileTypes.ControlGlyph
		return glyph, measure.StringWidth(glyph)
	}
	return cluster, measure.StringWidth(cluster)
}
