// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package measure exposes Loom's terminal-cell measurement policy to layout
// planners and applications without introducing a second width contract.
package measure

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// useFastMeasure reports whether the fast measure path is enabled. The switch
// is LOOM_FAST_MEASURE=0|false|off, read once at process start (see env.go).
func useFastMeasure() bool {
	return env().fastMeasure
}

// Size describes the visible terminal-cell dimensions of text lines.
type Size struct {
	Width  int
	Height int
}

// StringWidth returns the visible terminal-cell width of text according to
// Loom's rendering policy.
func StringWidth(text string) int {
	if useFastMeasure() {
		return StringWidthNew(text)
	}
	return StringWidthOld(text)
}

// StringWidthOld is the legacy StringWidth preserved for fallback and comparison.
func StringWidthOld(text string) int {
	w := 0
	for _, c := range ClustersOld(text) {
		w += ClusterWidth(c)
	}
	return w
}

// StringWidthNew is the zero-allocation fast path for StringWidth.
func StringWidthNew(text string) int {
	if text == "" {
		return 0
	}
	// Fast path for plain printable ASCII
	isPureASCII := true
	for i := 0; i < len(text); i++ {
		b := text[i]
		if b < 0x20 || b > 0x7e {
			isPureASCII = false
			break
		}
	}
	if isPureASCII {
		return len(text)
	}

	w := 0
	i := 0
	n := len(text)
	for i < n {
		b := text[i]
		if b == 27 { // ESC
			i++
			if i >= n {
				break
			}
			switch text[i] {
			case '[':
				i++
				for i < n && (text[i] < '@' || text[i] > '~') {
					i++
				}
				if i < n {
					i++
				}
			case ']', 'P', '^', '_':
				i++
				for i < n {
					if text[i] == 7 {
						i++
						break
					}
					if text[i] == 27 && i+1 < n && text[i+1] == '\\' {
						i += 2
						break
					}
					i++
				}
			}
			continue
		}

		r, sz := utf8.DecodeRuneInString(text[i:])
		if unicode.IsControl(r) || (unicode.Is(unicode.Cf, r) && !isFormatRune(r)) {
			i += sz
			continue
		}

		start := i
		clusterWidth := RuneWidth(r)

		var isFlag, hasZWJ, hasVS16, hasVS15 bool
		i, isFlag, hasZWJ, hasVS16, hasVS15 = nextClusterBoundary(text, start)

		if isFlag {
			w += ActiveEmojiSpec().FlagDefaultWidth
			continue
		}

		if hasZWJ {
			w += ZWJClusterWidth(text[start:i])
		} else if gw, ok := getGlyphOverride(text[start:i]); ok {
			w += gw
		} else if hasVS16 && isEmojiPresentationBase(r) {
			w += ActiveEmojiSpec().VS16DefaultWidth
		} else if hasVS15 {
			w += 1
		} else {
			w += clusterWidth + linkedConsonants(text[start:i])
		}
	}
	return w
}

func nextClusterBoundary(s string, i int) (next int, isFlag, hasZWJ, hasVS16, hasVS15 bool) {
	n := len(s)
	r, sz := utf8.DecodeRuneInString(s[i:])

	if isRegionalIndicator(r) {
		nextIdx := i + sz
		if nextIdx < n {
			r2, sz2 := utf8.DecodeRuneInString(s[nextIdx:])
			if isRegionalIndicator(r2) {
				return nextIdx + sz2, true, false, false, false
			}
		}
	}

	if r == 0x200D {
		hasZWJ = true
	} else if r == 0xFE0F {
		hasVS16 = true
	} else if r == 0xFE0E {
		hasVS15 = true
	}

	indicState := 0
	if isIndicConsonant(r) {
		indicState = 1
	}

	i += sz
	for i < n {
		if s[i] == 27 {
			break
		}
		nr, nsz := utf8.DecodeRuneInString(s[i:])
		if nr == 0x200D {
			hasZWJ = true
			i += nsz
			if i < n {
				if jr, jsz := utf8.DecodeRuneInString(s[i:]); JoinsAfterZWJ(jr) {
					i += jsz
				}
			}
			continue
		}
		if nr == 0xFE0F {
			hasVS16 = true
			i += nsz
			continue
		}
		if nr == 0xFE0E {
			hasVS15 = true
			i += nsz
			continue
		}
		if unicode.Is(unicode.Mn, nr) || unicode.Is(unicode.Me, nr) || (unicode.Is(unicode.Cf, nr) && !isFormatRune(nr)) || isEmojiModifier(nr) {
			if indicState == 1 && isIndicLinker(nr) {
				indicState = 2
			}
			i += nsz
			continue
		}
		if indicState == 2 && isIndicConsonant(nr) {
			indicState = 1
			i += nsz
			continue
		}
		break
	}
	return i, false, hasZWJ, hasVS16, hasVS15
}

// NextCluster returns the byte index just past the grapheme cluster that
// starts at byte index i in s. It uses the same boundaries as StringWidth.
func NextCluster(s string, i int) int {
	if i >= len(s) {
		return len(s)
	}
	next, _, _, _, _ := nextClusterBoundary(s, max(i, 0))
	return next
}

// PrevCluster returns the byte index where the grapheme cluster that ends at
// byte index i in s starts. It uses the same boundaries as StringWidth.
func PrevCluster(s string, i int) int {
	if i <= 0 {
		return 0
	}
	start := 0
	for {
		next := NextCluster(s, start)
		if next >= i || next <= start {
			return start
		}
		start = next
	}
}

// JoinsAfterZWJ reports whether r may extend a grapheme cluster after a
// zero-width joiner (U+200D). Only printable grapheme starts (letters,
// numbers, punctuation, symbols such as emoji) join. Controls (C0, C1, DEL,
// ESC), spaces, format runes and combining marks end the cluster so they go
// through the normal parser/sanitiser instead of being smuggled into cell
// text and written raw to the terminal.
func JoinsAfterZWJ(r rune) bool {
	return unicode.In(r, unicode.L, unicode.N, unicode.P, unicode.S)
}

// IsFormatRune returns true for variation selectors and joiner formatting controls.
func IsFormatRune(r rune) bool {
	return r == 0xFE0F || r == 0xFE0E || r == 0x200D || r == 0x200C
}

func isFormatRune(r rune) bool {
	return IsFormatRune(r)
}

func isRegionalIndicator(r rune) bool {
	return r >= 0x1F1E6 && r <= 0x1F1FF
}

// ClusterWidth returns the visual column width of a single text cluster.
func ClusterWidth(cluster string) int {
	if cluster == "" {
		return 0
	}
	rs := []rune(cluster)
	if len(rs) == 0 {
		return 0
	}
	// Flag sequence: two regional indicator symbols (U+1F1E6..U+1F1FF)
	if len(rs) == 2 && isRegionalIndicator(rs[0]) && isRegionalIndicator(rs[1]) {
		return ActiveEmojiSpec().FlagDefaultWidth
	}
	// ZWJ sequence width follows the startup terminal probe or LOOM_ZWJ override.
	if strings.ContainsRune(cluster, '\u200D') {
		return ZWJClusterWidth(cluster)
	}
	if w, ok := getGlyphOverride(cluster); ok {
		return w
	}
	// VS16 (Variation Selector-16) emoji presentation: width 2
	if strings.ContainsRune(cluster, '\uFE0F') {
		if isEmojiPresentationBase(rs[0]) {
			return ActiveEmojiSpec().VS16DefaultWidth
		}
	}
	// VS15 (Variation Selector-15) text presentation: width 1
	if strings.ContainsRune(cluster, '\uFE0E') {
		return 1
	}
	return RuneWidth(rs[0]) + linkedConsonants(cluster)
}

// linkedConsonants counts the Indic consonants joined to a cluster's base by
// a virama (GB9c conjunct, such as \u0915\u094D\u0937). The cluster stays one unit for
// cursor moves and deletes, but terminals (VTE, foot, kitty) draw each
// consonant in its own column, so each adds one column (481 F4).
func linkedConsonants(cluster string) int {
	n, linked := 0, false
	for _, r := range cluster {
		switch {
		case isIndicLinker(r):
			linked = true
		case linked && isIndicConsonant(r):
			n++
			linked = false
		default:
			linked = false
		}
	}
	return n
}

// RuneWidth returns the visual column width of a single rune.
func RuneWidth(r rune) int {
	if unicode.IsControl(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) {
		return 0
	}
	if w, ok := getRuneOverride(r); ok {
		return w
	}
	if r == u2630Rune {
		if w, ok := probedU2630(); ok {
			return w
		}
	}
	if unicode.Is(unicode.Cf, r) {
		return 0
	}
	if r >= 0x1100 && r <= 0x115f || r >= 0x2e80 && r <= 0xa4cf && r != 0x303f || r >= 0xac00 && r <= 0xd7a3 || r >= 0xf900 && r <= 0xfaff || r >= 0xfe10 && r <= 0xfe19 || r >= 0xfe30 && r <= 0xfe6f || r >= 0xff01 && r <= 0xff60 || r >= 0xffe0 && r <= 0xffe6 || r >= 0x20000 && r <= 0x3fffd {
		return 2
	}
	if r >= 0x1f000 && r <= 0x1faff {
		return 2
	}
	return 1
}

// Clusters returns printable base-rune clusters with combining marks attached.
func Clusters(text string) []string {
	if useFastMeasure() {
		return ClustersNew(text)
	}
	return ClustersOld(text)
}

// ClustersOld is the legacy Clusters implementation preserved for comparison.
func ClustersOld(text string) []string {
	plain := plainTerminalTextOld(text)
	if plain == "" {
		return nil
	}
	var result []string
	rs := []rune(plain)
	n := len(rs)
	for i := 0; i < n; {
		if (unicode.Is(unicode.Mn, rs[i]) || unicode.Is(unicode.Me, rs[i]) || isEmojiModifier(rs[i])) && !isFormatRune(rs[i]) {
			if len(result) > 0 {
				result[len(result)-1] += string(rs[i])
			}
			i++
			continue
		}
		if isRegionalIndicator(rs[i]) && i+1 < n && isRegionalIndicator(rs[i+1]) {
			result = append(result, string(rs[i:i+2]))
			i += 2
			continue
		}
		start := i
		indicState := 0
		if isIndicConsonant(rs[i]) {
			indicState = 1
		}
		i++
		for i < n {
			r := rs[i]
			if r == 0x200D {
				i++
				if i < n && JoinsAfterZWJ(rs[i]) {
					i++
				}
				continue
			}
			if r == 0xFE0F || r == 0xFE0E || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || (unicode.Is(unicode.Cf, r) && !isFormatRune(r)) || isEmojiModifier(r) {
				if indicState == 1 && isIndicLinker(r) {
					indicState = 2
				}
				i++
				continue
			}
			if indicState == 2 && isIndicConsonant(r) {
				indicState = 1
				i++
				continue
			}
			break
		}
		result = append(result, string(rs[start:i]))
	}
	return result
}

// ClustersNew is the zero-allocation cluster slice scanner.
func ClustersNew(text string) []string {
	if text == "" {
		return nil
	}

	// Fast path for pure printable ASCII
	isPureASCII := true
	for i := 0; i < len(text); i++ {
		b := text[i]
		if b < 0x20 || b > 0x7e {
			isPureASCII = false
			break
		}
	}
	if isPureASCII {
		res := make([]string, len(text))
		for i := 0; i < len(text); i++ {
			res[i] = text[i : i+1]
		}
		return res
	}

	plain := plainTerminalTextNew(text)
	if plain == "" {
		return nil
	}

	var result []string
	n := len(plain)
	for i := 0; i < n; {
		r, _ := utf8.DecodeRuneInString(plain[i:])
		if (unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || isEmojiModifier(r)) && !isFormatRune(r) {
			end, _, _, _, _ := nextClusterBoundary(plain, i)
			if len(result) > 0 {
				result[len(result)-1] += plain[i:end]
			}
			i = end
			continue
		}

		end, _, _, _, _ := nextClusterBoundary(plain, i)
		result = append(result, plain[i:end])
		i = end
	}
	return result
}

func plainTerminalText(s string) string {
	if useFastMeasure() {
		return plainTerminalTextNew(s)
	}
	return plainTerminalTextOld(s)
}

func plainTerminalTextOld(s string) string {
	var b strings.Builder
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == 27 {
			i++
			if i >= len(runes) {
				break
			}
			switch runes[i] {
			case '[':
				for i++; i < len(runes); i++ {
					if runes[i] >= '@' && runes[i] <= '~' {
						break
					}
				}
			case ']', 'P', '^', '_':
				for i++; i < len(runes); i++ {
					if runes[i] == 7 {
						break
					}
					if runes[i] == 27 && i+1 < len(runes) && runes[i+1] == '\\' {
						i++
						break
					}
				}
			}
			continue
		}
		if unicode.IsControl(r) || (unicode.Is(unicode.Cf, r) && !isFormatRune(r)) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func plainTerminalTextNew(s string) string {
	if s == "" {
		return ""
	}

	// Fast path for pure ASCII printable
	isPureASCII := true
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b < 0x20 || b > 0x7e {
			isPureASCII = false
			break
		}
	}
	if isPureASCII {
		return s
	}

	// Check if any filtering is needed at all
	hasEscOrControl := false
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b == 27 || b < 0x20 || b == 0x7f {
			hasEscOrControl = true
			break
		}
	}

	if !hasEscOrControl {
		// Verify no utf8 control/Cf runes
		clean := true
		for _, r := range s {
			if unicode.IsControl(r) || (unicode.Is(unicode.Cf, r) && !isFormatRune(r)) {
				clean = false
				break
			}
		}
		if clean {
			return s
		}
	}

	var b strings.Builder
	b.Grow(len(s))

	i := 0
	n := len(s)
	for i < n {
		byteVal := s[i]
		if byteVal == 27 {
			i++
			if i >= n {
				break
			}
			switch s[i] {
			case '[':
				i++
				for i < n && (s[i] < '@' || s[i] > '~') {
					i++
				}
				if i < n {
					i++
				}
			case ']', 'P', '^', '_':
				i++
				for i < n {
					if s[i] == 7 {
						i++
						break
					}
					if s[i] == 27 && i+1 < n && s[i+1] == '\\' {
						i += 2
						break
					}
					i++
				}
			}
			continue
		}

		r, sz := utf8.DecodeRuneInString(s[i:])
		if unicode.IsControl(r) || (unicode.Is(unicode.Cf, r) && !isFormatRune(r)) {
			i += sz
			continue
		}

		b.WriteRune(r)
		i += sz
	}
	return b.String()
}

// Lines returns the visible dimensions of a multi-line string. An empty
// string is one empty line.
func Lines(text string) Size {
	lines := plainTerminalLines(text)
	result := Size{Height: len(lines)}
	for _, line := range lines {
		if width := StringWidth(line); width > result.Width {
			result.Width = width
		}
	}
	return result
}

// Truncate fits text to a terminal-cell budget. Terminal styling is stripped;
// combining marks stay with their base and wide glyphs are never split.
func Truncate(text string, width int, marker string) string {
	if width <= 0 {
		return ""
	}
	clusters := Clusters(text)
	if StringWidth(strings.Join(clusters, "")) <= width {
		return strings.Join(clusters, "")
	}
	end := fitClusters(Clusters(marker), width)
	return Fit(strings.Join(clusters, ""), width-StringWidth(end)) + end
}

// TruncateLeft fits text to a terminal-cell budget while keeping its trailing
// content. Terminal styling is stripped and wide glyphs are never split.
func TruncateLeft(text string, width int, marker string) string {
	if width <= 0 {
		return ""
	}
	clusters := Clusters(text)
	plain := strings.Join(clusters, "")
	if StringWidth(plain) <= width {
		return plain
	}
	start := Fit(marker, width)
	remain := width - StringWidth(start)
	if remain <= 0 {
		return start
	}
	return start + tailClusters(clusters, remain)
}

func tailClusters(clusters []string, width int) string {
	var result []string
	current := 0
	for i := len(clusters) - 1; i >= 0; i-- {
		w := StringWidth(clusters[i])
		if current+w > width {
			break
		}
		result = append([]string{clusters[i]}, result...)
		current += w
	}
	return strings.Join(result, "")
}

func fitClusters(clusters []string, width int) string {
	var result []string
	current := 0
	for _, c := range clusters {
		w := StringWidth(c)
		if current+w > width {
			break
		}
		result = append(result, c)
		current += w
	}
	return strings.Join(result, "")
}

// Fit returns the longest prefix of text that fits within width terminal cells.
// Terminal styling is stripped; combining marks and wide glyphs are never split.
func Fit(text string, width int) string {
	if width <= 0 {
		return ""
	}
	clusters := Clusters(text)
	return fitClusters(clusters, width)
}

// Pad extends text to width terminal cells using spaces.
func Pad(text string, width int, right bool) string {
	w := StringWidth(text)
	if w >= width {
		return text
	}
	padding := strings.Repeat(" ", width-w)
	if right {
		return padding + text
	}
	return text + padding
}

func plainTerminalLines(s string) []string {
	if useFastMeasure() {
		return plainTerminalLinesNew(s)
	}
	return plainTerminalLinesOld(s)
}

func plainTerminalLinesOld(s string) []string {
	lines := []string{""}
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == 27 {
			i++
			if i >= len(runes) {
				break
			}
			switch runes[i] {
			case '[':
				for i++; i < len(runes); i++ {
					if runes[i] >= '@' && runes[i] <= '~' {
						break
					}
				}
			case ']', 'P', '^', '_':
				for i++; i < len(runes); i++ {
					if runes[i] == 7 {
						break
					}
					if runes[i] == 27 && i+1 < len(runes) && runes[i+1] == '\\' {
						i++
						break
					}
				}
			}
			continue
		}
		if r == '\n' {
			lines = append(lines, "")
			continue
		}
		if unicode.IsControl(r) || (unicode.Is(unicode.Cf, r) && !isFormatRune(r)) {
			continue
		}
		lines[len(lines)-1] += string(r)
	}
	return lines
}

func plainTerminalLinesNew(s string) []string {
	if s == "" {
		return []string{""}
	}

	// Fast path for plain ASCII
	isPureASCII := true
	for i := 0; i < len(s); i++ {
		b := s[i]
		if (b < 0x20 && b != '\n') || b > 0x7e {
			isPureASCII = false
			break
		}
	}
	if isPureASCII {
		return strings.Split(s, "\n")
	}

	var lines []string
	var current strings.Builder
	current.Grow(len(s))

	i := 0
	n := len(s)
	for i < n {
		b := s[i]
		if b == 27 {
			i++
			if i >= n {
				break
			}
			switch s[i] {
			case '[':
				i++
				for i < n && (s[i] < '@' || s[i] > '~') {
					i++
				}
				if i < n {
					i++
				}
			case ']', 'P', '^', '_':
				for i < n {
					if s[i] == 7 {
						i++
						break
					}
					if s[i] == 27 && i+1 < n && s[i+1] == '\\' {
						i += 2
						break
					}
					i++
				}
			}
			continue
		}
		if b == '\n' {
			lines = append(lines, current.String())
			current.Reset()
			i++
			continue
		}

		r, sz := utf8.DecodeRuneInString(s[i:])
		if unicode.IsControl(r) || (unicode.Is(unicode.Cf, r) && !isFormatRune(r)) {
			i += sz
			continue
		}

		current.WriteRune(r)
		i += sz
	}
	lines = append(lines, current.String())
	return lines
}

func isEmojiModifier(r rune) bool {
	return r >= 0x1F3FB && r <= 0x1F3FF
}

func isIndicLinker(r rune) bool {
	switch r {
	case 0x094D, 0x09CD, 0x0ACD, 0x0B4D, 0x0C4D, 0x0D4D:
		return true
	}
	return false
}

func isIndicConsonant(r rune) bool {
	if r >= 0x0915 && r <= 0x0939 {
		return true
	}
	if r >= 0x0958 && r <= 0x095F {
		return true
	}
	if r >= 0x0978 && r <= 0x097F {
		return true
	}

	if r >= 0x0995 && r <= 0x09A8 {
		return true
	}
	if r >= 0x09AA && r <= 0x09B0 {
		return true
	}
	if r == 0x09B2 {
		return true
	}
	if r >= 0x09B6 && r <= 0x09B9 {
		return true
	}
	if r >= 0x09DC && r <= 0x09DD {
		return true
	}
	if r == 0x09DF {
		return true
	}
	if r >= 0x09F0 && r <= 0x09F1 {
		return true
	}

	if r >= 0x0A95 && r <= 0x0AA8 {
		return true
	}
	if r >= 0x0AAA && r <= 0x0AB0 {
		return true
	}
	if r >= 0x0AB2 && r <= 0x0AB3 {
		return true
	}
	if r >= 0x0AB5 && r <= 0x0AB9 {
		return true
	}

	if r >= 0x0B15 && r <= 0x0B28 {
		return true
	}
	if r >= 0x0B2A && r <= 0x0B30 {
		return true
	}
	if r >= 0x0B32 && r <= 0x0B33 {
		return true
	}
	if r >= 0x0B35 && r <= 0x0B39 {
		return true
	}
	if r >= 0x0B5C && r <= 0x0B5D {
		return true
	}
	if r == 0x0B5F {
		return true
	}
	if r == 0x0B71 {
		return true
	}

	if r >= 0x0C15 && r <= 0x0C28 {
		return true
	}
	if r >= 0x0C2A && r <= 0x0C39 {
		return true
	}
	if r >= 0x0C58 && r <= 0x0C5A {
		return true
	}

	if r >= 0x0D15 && r <= 0x0D3A {
		return true
	}
	if r >= 0x0D7A && r <= 0x0D7F {
		return true
	}

	return false
}

func isEmojiPresentationBase(r rune) bool {
	if r == '#' || r == '*' || (r >= '0' && r <= '9') {
		return true
	}
	if r > 0x7F && r != 0xFE0F && r != 0xFE0E {
		return true
	}
	return false
}
