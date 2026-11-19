// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mdGoldenFixture covers lists, a fenced block, inline code, escapes, a glob,
// HTML underline and unbalanced markers. It has no final line break.
const mdGoldenFixture = "# Notes\n" +
	"\n" +
	"- **bold** item with *italic*\n" +
	"- ***both*** and ~~gone~~\n" +
	"* star list\n" +
	"Use `**not bold**` and \\*escaped\\* text.\n" +
	"Glob **/*.go and 2 * 3 stays.\n" +
	"<ins>under</ins> and <u>also</u>\n" +
	"unbalanced **open\n" +
	"```go\n" +
	"fmt.Println(\"**x**\")\n" +
	"```\n" +
	"\ttabbed line\n" +
	"last line without break"

// mdEditFile writes content to a new .md file, loads it, runs edit on the
// editor, saves in place and returns the file bytes.
func mdEditFile(t *testing.T, content string, edit func(*RichTextEdit)) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "doc.md")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	rich, err := NewRichTextEditFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(rich)
	}
	if err := rich.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func mdSetLine(rich *RichTextEdit, index int, spans ...RichSpan) {
	rich.Document.Lines[index] = RichLine{Spans: spans}
}

func TestMarkdownFileUntouchedSavesByteIdentical(t *testing.T) {
	crlf := strings.ReplaceAll(mdGoldenFixture, "\n", "\r\n")
	cases := map[string]string{
		"lf-no-final-newline":   mdGoldenFixture,
		"lf-final-newline":      mdGoldenFixture + "\n",
		"crlf-no-final-newline": crlf,
		"crlf-final-newline":    crlf + "\r\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			if got := mdEditFile(t, content, nil); got != content {
				t.Fatalf("untouched save changed bytes:\nwant %q\n got %q", content, got)
			}
		})
	}
}

func TestMarkdownFileRendersInlineStyles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "doc.md")
	if err := os.WriteFile(path, []byte("**bold** *it* ~~s~~ <u>u</u>\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rich, err := NewRichTextEditFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "{B|bold}{| }{I|it}{| }{S|s}{| }{U|u}"
	if got := mdShow(rich.Document.Lines[0].Spans); got != want {
		t.Fatalf("rendered spans:\nwant %s\n got %s", want, got)
	}
}

func TestMarkdownFileFencedBlockStaysPlain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "doc.md")
	if err := os.WriteFile(path, []byte("```\n**x**\n```\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rich, err := NewRichTextEditFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := mdShow(rich.Document.Lines[1].Spans), "{|**x**}"; got != want {
		t.Fatalf("fenced line:\nwant %s\n got %s", want, got)
	}
}

func TestMarkdownFileStyledEditSavesMarkup(t *testing.T) {
	got := mdEditFile(t, "a\n**b** c\n", func(rich *RichTextEdit) {
		mdSetLine(rich, 0, RichSpan{Text: "a", Style: Style{Bold: true}})
	})
	if want := "**a**\n**b** c\n"; got != want {
		t.Fatalf("styled save:\nwant %q\n got %q", want, got)
	}
}

func TestMarkdownFileStyledEditEscapesLiteralMarkers(t *testing.T) {
	got := mdEditFile(t, "x\n", func(rich *RichTextEdit) {
		mdSetLine(rich, 0, RichSpan{Text: "bold", Style: Style{Bold: true}}, RichSpan{Text: "*"})
	})
	if want := "**bold**\\*\n"; got != want {
		t.Fatalf("escaped marker:\nwant %q\n got %q", want, got)
	}
}

func TestMarkdownFileUnstyledEditSavesVerbatim(t *testing.T) {
	got := mdEditFile(t, "**a**\n", func(rich *RichTextEdit) {
		mdSetLine(rich, 0, RichSpan{Text: "*a*"})
	})
	if want := "*a*\n"; got != want {
		t.Fatalf("unstyled edit:\nwant %q\n got %q", want, got)
	}
}

func TestMarkdownFileOneLineEditChangesOnlyThatLine(t *testing.T) {
	cases := []struct {
		name, content, want string
		index               int
		text                string
	}{
		{"crlf-middle", "**a**\r\nb\r\n*c*\r\n", "**a**\r\nB\r\n*c*\r\n", 1, "B"},
		{"lf-last-no-final", "x\n**y**\nz", "x\n**y**\nZ", 2, "Z"},
		{"lf-first", "x\n**y**\n*z*\n", "X\n**y**\n*z*\n", 0, "X"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := mdEditFile(t, tc.content, func(rich *RichTextEdit) {
				mdSetLine(rich, tc.index, RichSpan{Text: tc.text})
			})
			if got != tc.want {
				t.Fatalf("one-line edit:\nwant %q\n got %q", tc.want, got)
			}
		})
	}
}

func TestMarkdownFileDeleteEarlierLineKeepsLaterBytes(t *testing.T) {
	got := mdEditFile(t, "a\n<u>x</u>\n<ins>x</ins>\n", func(rich *RichTextEdit) {
		rich.Document.Lines = rich.Document.Lines[1:]
	})
	if want := "<u>x</u>\n<ins>x</ins>\n"; got != want {
		t.Fatalf("delete earlier line:\nwant %q\n got %q", want, got)
	}
}

func TestMarkdownFileSourceFollowsEachSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "doc.md")
	if err := os.WriteFile(path, []byte("<u>x</u>\nb\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rich, err := NewRichTextEditFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"B", "C"} {
		mdSetLine(rich, 1, RichSpan{Text: text})
		if err := rich.Save(); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := "<u>x</u>\nC\n"; string(data) != want {
		t.Fatalf("second save:\nwant %q\n got %q", want, string(data))
	}
}

func TestMarkdownFileLongFileMatchesPastCap(t *testing.T) {
	var content, want strings.Builder
	for i := range 1100 {
		fmt.Fprintf(&content, "line %04d\n", i)
		if i > 0 {
			fmt.Fprintf(&want, "line %04d\n", i)
		}
	}
	got := mdEditFile(t, content.String(), func(rich *RichTextEdit) {
		rich.Document.Lines = rich.Document.Lines[1:]
	})
	if got != want.String() {
		t.Fatalf("long file after deleting the first line: %d bytes, want %d", len(got), want.Len())
	}
}
