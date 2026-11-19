# 488 — loom edit treats files by type: Markdown and plain text keep their format, ANSI styling only in .ansi

**Status**: Draft
**Priority**: P2 (Medium)
**Severity**: Major
**Category**: Feature
**Related**: 364, 306, 308, 441, 268, 305, 265, 465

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

## 2. Owner ideas (first draft, to be challenged before building)
- ANSI styling only for `.ansi` (and `.tui`) files.
- `.md`: render a basic Markdown subset as styles and save it back as Markdown, best effort:
  `**bold**`, `*italic*`, `<ins>underline</ins>`, `~~strike~~`. Keep what cannot be rendered as
  plain text.
- C-space menu shows only actions the current file type can save (no colours or boxes in
  Markdown).
- `loom edit` without a file opens in ANSI mode and offers `.ansi` on save. When the user
  picks another known type, offer: keep styles as MD, ANSI or TUI, or clear styles and save.
- Unknown types and plain-text types (`.txt`, `.yaml`, `.json`, …) are treated as basic
  Markdown.

## 3. Open questions for the owner (challenges)
- **Round trip**: hiding `**`/`*` and re-serializing can rewrite source the user did not
  touch (`*` vs `_`, `* bullet` vs `- bullet`, escaped `\*`, code spans, fenced code). Proposal:
  lines the user did not edit are written back byte-identical; only edited lines are
  re-serialized. Alternative: show markers in the text with live styling (no hidden syntax),
  which makes the round trip trivially lossless.
- **Markdown in data files**: `*` and `_` are common in YAML (`*alias`), globs (`**/*.go`),
  JSON strings and source code. Rendering them as emphasis there would hide characters and
  change meaning on save. Proposal: plain mode (no styling actions, no rendering) for known
  code and data types; basic Markdown only for `.md` and perhaps extensionless or unknown
  `.txt` files.
- **Underline**: `<ins>` is HTML, not CommonMark; fine for GitHub/Forgejo, shown as raw tags in
  other viewers. Confirm.
- **Inside code fences**: no rendering, text kept verbatim.
- **No-arg flow**: overlaps 305 (Ctrl+N new file) and 268 (Save as). Decide where the
  convert prompt lives.

## 4. Implementation & Verification Plan
/goal `loom edit` never writes ANSI escape codes into files whose type does not support them,
offers only the styling actions the file type can save, and round-trips the agreed basic
Markdown subset in `.md` files without changing unedited text. Start with the owner's answers to
section 3; stop and report when blocked on a format or UX decision or a denied permission; on a
loop or no progress, clear the goal and write a failure report here.

- M0: owner answers section 3; record decisions here, then set Status Open.
- M1: file-type model (ansi, tui, markdown, plain) chosen from the path; non-ANSI types never
  save SGR; the C-space menu and style keys follow the type; reproduction test from the scratch
  file first (styled save of a `.md`, trailing `ESC[0m`, repeated default codes; check whether
  306 regressed).
- M2: Markdown subset render and save, with the round-trip rule from M0; golden tests on a
  Markdown file with lists, code fences and HTML.
- M3: no-arg ANSI mode and the convert-on-save prompt.
- Re-check live code and recent commits first; the save path may have moved.
