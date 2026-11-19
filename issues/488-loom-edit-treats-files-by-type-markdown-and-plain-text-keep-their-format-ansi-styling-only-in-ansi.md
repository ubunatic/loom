# 488 — loom edit treats files by type: Markdown and plain text keep their format, ANSI styling only in .ansi

**Status**: Open
**Priority**: P2 (Medium)
**Severity**: Major
**Category**: Feature
**Related**: 364, 306, 308, 441, 268, 305, 265, 465, 489

---

## 1. Problem & Motivation
Owner report (2026-11-19, scratch file `.harnez/scratch/test.md`, not committed): `loom edit`
saves every file except `.tui` as ANSI. Styling a `.md` file with ^B/^U/^I or the C-space menu
writes SGR codes into the Markdown, and the save also appends a lone `ESC[0m` line at the end of
the file. Each span also repeats default codes (`ESC[0m ESC[1m ESC[39m ESC[49m`), which 306 was
meant to remove. Opening and editing a Markdown file must not corrupt it.

Today (checked at `79ff7717`): `richtextedit_file.go` `SaveAs` writes markup for `.tui` and
`Document.ToANSI()` for any other path; load uses `FromANSI`. No type knows about Markdown.
Editor settings live in `~/.config/loom/editor.yaml` (`editor_config.go`).

## 2. Owner ideas (first draft)
- ANSI styling only for `.ansi` (and `.tui`) files.
- `.md`: render a basic Markdown subset as styles and save it back as Markdown, best effort:
  `**bold**`, `*italic*`, `<ins>underline</ins>`, `~~strike~~`. Keep what cannot be rendered as
  plain text.
- C-space menu shows only actions the current file type can save.
- `loom edit` without a file opens in ANSI mode and offers `.ansi` on save. When the user
  picks another known type, offer: keep styles as MD, ANSI or TUI, or clear styles and save.
- Unknown types and plain-text types are treated as basic Markdown.

## Decision
Taken by the host in decide mode (2026-11-19), answering the open questions; reversible.

1. **File types** (chosen from the path, case-insensitive):
   - `ansi`: `.ansi`, `.ans` — full styling, saved as SGR (today's behaviour).
   - `tui`: `.tui` — full styling, saved as markup (today's behaviour).
   - `markdown`: `.md`, `.markdown`, `.txt`, unknown extensions and no extension — basic subset.
   - `plain`: known code and data types (`.go .py .sh .bash .fish .js .ts .json .yaml .yml .toml
     .ini .conf .xml .html .css .c .h .rs .zig .mod .sum`, `Makefile`, `Dockerfile`) — no
     rendering, no styling actions. Reason: `*alias` in YAML, `**/*.go` globs and `_`/`*` in
     code would be hidden or rewritten; plain mode is lossless. This narrows the owner's "txt,
     yaml, json are basic Markdown" to text-like files only.
   - The extension list lives in the spec (`spec/defaults.yaml`), not in Go code (docs/Spec.md).
2. **Round trip (lossless by construction)**: on load, keep each source line next to its rendered
   form. On save, a line whose rendered content (text plus styles) equals a loaded line's
   rendered content is written as that original source line, byte for byte; only lines the user
   changed are serialized with canonical markers (`**`, `*`, `<ins>`, `~~`). Match by content
   (multiset), not by index, so inserted or deleted lines do not shift the mapping.
3. **What is rendered**: only the four inline styles above, and only when the line parses
   cleanly: markers balanced, not inside inline code spans, not escaped (`\*`), and
   parse → serialize → parse gives the same result. Anything else stays plain text with its
   markers visible. Headings, lists, quotes, tables, links and HTML other than `<ins>`/`<u>`
   stay plain text. Lines inside fenced code blocks (```` ``` ````, `~~~`) are never rendered.
4. **Underline**: write `<ins>…</ins>`; accept `<u>…</u>` on load (owner's choice; GitHub and
   Forgejo render `<ins>`).
5. **Menu and keys follow the type**: `markdown` offers bold, italic, underline, strike and
   clear style; colours, boxes and other ANSI-only items are hidden. `plain` hides all styling
   items and style keys do nothing (no SGR, no notice spam). `ansi`/`tui` unchanged.
6. **Serializer bugs** (all types): no lone trailing `ESC[0m` line; no default `ESC[39m ESC[49m`
   or leading `ESC[0m` repeated per span (306 regression check). ANSI output still ends styled
   text with one reset, on the last styled line.
7. **No file argument / Save As**: no-arg opens in `ansi` mode and Save As proposes
   `untitled.ansi`. When Save As targets a type that cannot hold the document's styles, show one
   prompt: keep styles as Markdown (only if the styles fit the subset), ANSI or TUI (each fixes
   the extension), or clear styles and save as is, or cancel. Ctrl+N stays in 305.

## 3. Implementation & Verification Plan
/goal `loom edit` never writes ANSI escape codes into files whose type does not support them,
offers only the styling actions the file type can save, and round-trips the basic Markdown
subset in Markdown files without changing unedited lines (Decision 1-7). Stop and report when
blocked on a format or UX decision or a denied permission; on a loop or no progress, clear the
goal and write a failure report here.

- M1 (file types and safe save): file-type model (Decision 1) with the spec list; `plain` and
  `markdown` never write SGR; menu and style keys follow the type (Decision 5); serializer bugs
  (Decision 6). Reproduction tests first: styled save of a `.md` and a `.yaml`, trailing
  `ESC[0m`, repeated default codes. Until M2 lands, `markdown` behaves like `plain`.
- M2 (Markdown subset): render and save per Decision 2-4; golden tests on a Markdown file with
  lists, a fenced block, inline code, `\*`, `**/*.go`, `<ins>`, unbalanced markers; a test that
  an untouched file saves byte-identical; a test that editing one line changes only that line.
- M3 (no-arg and convert prompt): Decision 7, reusing the Save As dialog (268).
- Owner check after M1 and M2 with files in `.harnez/scratch/` (owner runs `loom edit` on them).
- Re-check live code and recent commits first; the save path may have moved.
