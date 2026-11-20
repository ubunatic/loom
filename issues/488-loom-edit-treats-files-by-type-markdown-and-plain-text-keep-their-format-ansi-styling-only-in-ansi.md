# 488 — loom edit treats files by type: Markdown and plain text keep their format, ANSI styling only in .ansi

**Status**: Closed — M1-M3 delivered and merged in PR 98 (5274d31d): file types from spec (plain/markdown never get SGR, literal escape bytes, line endings kept), minimal ToANSI SGR, Markdown subset with unedited lines byte-identical (LCS), tab stops, untitled.ansi placeholder and Save As prompt with overwrite confirmation; host make test green apart from sandbox-only baseline failures; owner manual checks M1, M2, M3 all pass (2026-11-20)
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

8. **Loading non-ANSI types**: `plain` and `markdown` files are loaded as text; escape bytes
   already in them (like the owner's damaged `test.md`) are not parsed into styles but kept as
   literal characters, shown visibly, and saved back unchanged. Reason: parsing then dropping
   them on save would silently change the file.

9. **Line endings** (dev question B): `markdown` and `plain` keep the source's CRLF/LF and
   final-newline state; FinalNewline applies only to `ansi`/`tui` and to new files.
10. **Interim style loss** (dev question D): until M3, Save As from a styled document to a
    `markdown`/`plain` path drops the styles without a prompt. Acceptable only because M3
    follows in this sprint; the ticket does not close before M3.
11. **Developer model** (dev question C): the owner chose haiku:high for this sprint; that
    overrides the AGENTS.md `terra:med` default for routing tickets. Keep the routing change
    minimal: on `plain`/`markdown`, style keys (ctrl-b/i/u, ctrl-d box, Tab-with-selection
    italic) fall through to the exact behaviour they have with no styling feature, returning
    `Ignored()` where the key has no other action. Tab never gains a new action (Tab policy in
    docs/Widgets.md). The host reviews this diff closely.
12. **Test runs** (dev question A): every run, targeted or full, goes through the quota wrapper
    and needs a source change since the previous run (`.harnez/rules/Quota.md`). Allowed order:
    red targeted run → implement → `go test ./internal/apitest -update` if the API snapshot
    changes → final `make test-q1`.

## M1 Pre-Work / Required Refinements (host review of the plan, 2026-11-19)
- Off-code diff writer: `22` clears both bold and faint, `23` italic, `24` underline (incl.
  styled underlines, if any), `27` reverse, `29` strike; when one of a shared-off pair stays
  (bold→faint only), re-emit it after `22`. Test bold+faint→faint, colour→default FG with BG
  kept, 256-colour and truecolour to default.
- `FromANSI(ToANSI(d))` round-trip test must cover every attribute the Style type has, not
  only bold/italic.
- Visible control glyph: only C0 controls (and DEL) other than tab; the glyph comes from spec;
  cursor movement, selection and search use the same width-1 cell. Canary first, as planned.
- Keep `Style.ANSI` and `AnsiBuffer` unchanged (Canvas depends on them).
- `cmd/loom/markup.go` output change is fine; note it in the Upgrading row.

## Searcher findings (2026-11-19, haiku:low, read-only; verify before use)
- Load: `richtextedit_file.go:92-108` `NewRichTextEditFromFile(With)`: `.tui` → markup, else
  `doc.FromANSI` (l.108). `IsMarkupPath` at l.81-83.
- Save: `richtextedit_file.go:166-199` `SaveAs`: `.tui` → `ToMarkup()` (l.176), else
  `Document.ToANSI()` (l.179) plus final newline (l.180-182). Definition of `Document.ToANSI`
  not located by the searcher.
- Serializer: `ansibuffer.go` `writeStyleTransition` (~l.432-441): the 306 trim only covers
  blank→styled; styled→styled transitions emit the full `Style().ANSI()` (likely the repeated
  `ESC[0m … ESC[39m ESC[49m`). End-of-row reset at ~l.474-478 (likely source of the stray
  `ESC[0m`). 306 commits `cec99d6b`, `cba4c6d9` were not reverted.
- Menu: `richtextedit_popover_draw.go:32` `richPopoverActions` {B, I, U, S, ColorPicker, Box,
  Link, Hamburger}; dispatch `richtextedit_popover_input.go:173-181`; filter hook
  `popoverActionEnabled` (`richtextedit_popover_input.go:290-293`). Style keys in
  `spec/defaults.yaml:433-441` (ctrl-b/i/u), handled in `richtextedit_input.go` (unverified).
- Spec: `spec/defaults.yaml:423` `rich_text_edit` section; parsed in `specdefaults/defaults.go`
  (~l.1039); `SpeccedDefaults` re-exported in `defaults.go:137`.
- No reusable Markdown parser found in the root package (441's `MarkdownValue` not found there).
- Tests to extend: `richtextedit_file_test.go`, `richtextedit_test.go`,
  `richtextedit_golden_test.go`, `markup_test.go`, `ansibuffer_test.go`, `ansi_compat_test.go`.

## 3. Implementation & Verification Plan
/goal `loom edit` never writes ANSI escape codes into files whose type does not support them,
offers only the styling actions the file type can save, and round-trips the basic Markdown
subset in Markdown files without changing unedited lines (Decision 1-7). Stop and report when
blocked on a format or UX decision or a denied permission; on a loop or no progress, clear the
goal and write a failure report here.

- M1 (file types and safe save): file-type model (Decision 1) with the spec list; load per Decision 8; `plain` and
  `markdown` never write SGR; menu and style keys follow the type (Decision 5); serializer bugs
  (Decision 6). Reproduction tests first: styled save of a `.md` and a `.yaml`, trailing
  `ESC[0m`, repeated default codes. Until M2 lands, `markdown` behaves like `plain`.
- M2 (Markdown subset): render and save per Decision 2-4; golden tests on a Markdown file with
  lists, a fenced block, inline code, `\*`, `**/*.go`, `<ins>`, unbalanced markers; a test that
  an untouched file saves byte-identical; a test that editing one line changes only that line.
- M3 (no-arg and convert prompt): Decision 7, reusing the Save As dialog (268).
- Owner check after M1 and M2 with files in `.harnez/scratch/` (owner runs `loom edit` on them).
- Re-check live code and recent commits first; the save path may have moved.

## Blocker: Quota-1 wrapper inside taia (2026-11-19)
`harnez exec --quota-1` sandboxes with bwrap. In this taia session the taia bwrap broker
refuses a `/` bind and the system bwrap fails (`setting up uid map: Permission denied`), so no
test run is possible here; the failed attempt still consumed the quota slot. Agents must not
bypass. Pending owner choice: run `make test-q1` on the host when asked, `/disable` the quota
rule for this session, or restart taia with user namespaces allowed. Meanwhile the developer
implements M1 with `go vet` only and reports the code as untested.

Resolved 2026-11-19 18:22: the owner disabled `process quota-1` for this session. The session id is
empty, so `harnez exec --quota-1` cannot see it (and its bwrap fails anyway); tests run directly
with `make test` / targeted `go test`, no bypass flags. Full-suite runs stay rare: one per milestone.

## M1 review (host, 2026-11-19)
Delivered (untested by dev): `98a355c9` minimal SGR diff writer, `650590f1` load/save by file
type + control glyphs, `a9be4de0` menu and style keys gated on text files, `c84919d7` docs.
Diff review: serializer covers all 8 `Style` fields, `22` re-emits kept bold/faint, reset
colour is the zero value; file-type lookup reads the spec; Tab-with-selection on text files
returns `Ignored()` like Tab without selection (consistent with the Tab policy).

Host `make test` at `c84919d7` (quota-1 disabled): FAIL. Baseline at `7ad4e1f2` (pre-M1) for
the suspect packages separates sandbox failures from regressions.
- Pre-existing, environmental (also fail at `7ad4e1f2`; sandbox TMPDIR makes session socket
  paths too long, PTY colour cells): `cmd/loom` TestSessionAttachUsesPersistentSessionFlag…,
  `examples/media` TestMediaDemoPTYFillsAvailableWidth, `examples/usage/usage`
  TestUsagePTYColorCells, `internal/session` (3 tests). Do not touch.
- M1 regressions: `internal/editor` (green at `7ad4e1f2`): Test287MouseEditRefreshesMatches,
  TestEditPTYDrawKeyAndBoxSubmenu, TestEditBottomBarClicks/Box, Test304, Test316, Test317,
  Test318, Test358, Test349, Test356, Test361; root `TestRichDocumentANSIStyleRoundTrip`
  (`richtext_test.go:48` "must end with a style reset"); `internal/apitest` TestPublicAPI
  (loom, loom/specdefaults).

### M1 fix-up Pre-Work (before M2)
1. `internal/editor` tests that exercise styling, boxes or the popover open text-type paths
   (`.txt`, `.md`, …) and now see the text-file menu. Switch those fixtures to `.ansi` paths;
   change no assertion. Add editor-level tests that the same flows on a `.md` show only the
   menu item and that ^D/^B do nothing.
2. Hint bar and help still offer styling on text files (screen shows `^D Box` for a text
   file). Hide style and box hints and help rows on `markdown`/`plain` (Decision 5).
3. `richtext_test.go:48`: replace "ends with a reset" with the new contract, not a weaker one:
   every line holding styled text ends with exactly one `ESC[0m` before its line break; an
   unstyled trailing line has none; output never contains a line that is only `ESC[0m`.
4. API snapshot: run `go test ./internal/apitest -update`, commit, and list the snapshot diff
   in your report (expect `FileTypesDefaults` and the `FileTypes` field only).
5. Width consistency: `richtextedit_box.go` (~254, 279), `richtextedit_box_selection.go`
   (~165), `richtextedit_style.go` (~17), `richtextedit_popover_draw.go` (~387) still measure
   with the old width path. Switch each to the control-aware width, or show why it cannot see a
   control rune; add a test with a literal ESC in a `.md` line where cursor, selection and
   search highlight land on the right cells.
6. Test runs: targeted `go test` on touched packages as needed, then one full `make test` with
   `TMPDIR` as given; report every FAIL, split into the baseline list above and new ones. Only
   baseline failures may remain.

### M2 Pre-Work (after fix-up)
- Tabs: text files render a tab as one space; Go files and Makefiles use tabs. Render tabs to
  the next tab stop (width from spec), with cursor and selection following the same cells.

### M1 fix-up round 2 (host `make test` on the uncommitted fix-up, 2026-11-19)
Only baseline failures plus these remain:
1. **Revert the extra reset** (host wording error in item 3): `ToANSI` must not emit a reset
   when the style is already default. `a ESC[0m b` stays as it was (`richtext_ansi_test.go:63`
   back to `"\x1b[38;2;1;2;3ma\x1b[0mb"`); restore the end-state check (`current != Style{}`).
   Contract for `assertANSIResetContract`: (a) never two resets with no text between them;
   (b) a line whose last non-empty span is styled ends with one reset; (c) a line whose last
   non-empty span is plain does not end with a reset; (d) an unstyled line has no reset;
   (e) no line is only a reset. Every line break is reached in the default state.
2. `TestEditMarkdownStyleKeysDoNothing`: `modal` is read before the first draw, but drawing a
   selection opens the popover. Draw once before taking `before`/`modal`, then assert as now.
3. `TestEditTextFileHelpHidesFormatting`: help on a `.md` still shows "Formatting"; check
   whether the help popup path reads the gated help text, then fix the code, not the test.
4. API snapshot: regenerate; `StyledFile()` is accepted as a new exported method (needed by
   `internal/editor` for hints). Report the snapshot diff.
Test runs: the worker's quota hook still applies there (the owner's disable has no session
id). Each run needs a source change since the last one, so make all code changes first, then
run once: `go test . ./internal/editor && go test ./internal/apitest -update` in one command.
The host runs the full suite afterwards. Commit when that run is green.

## M1 delivered (file types and safe save), 2026-11-19
Commits: `98a355c9`, `650590f1`, `a9be4de0`, `c84919d7`, fix-up `f072d385`, `036d9330`,
`8c848028`, `94ae46d2` (API snapshot regenerated by the host; diff matched the expected list:
doc comments, `StyledFile()`, `FileTypesDefaults`, `FileTypes`).
Host `make test` at `94ae46d2`: only the 6 baseline sandbox failures listed above remain
(cmd/loom session attach, examples/media width, examples/usage colour cells, internal/session
x3); internal/editor, root, apitest green. `make install` installed loom (loomoji step fails:
`~/.local/share/loomoji` not writable in the sandbox).
Owner check pending with files in `.harnez/scratch/488-m1/` (originals in `orig/`).

### M2 Pre-Work (addition)
- `ToANSI` doc comment says "a styled line ends with one reset"; make it say the reset closes
  styled text before each line break, and a line ending in plain text has none.

Note: fix-up commits were re-authored before publishing (worker had set a private author email); hashes above are the rewritten ones.

## M2 plan review (host, 2026-11-20): decisions 13-19
13. **LCS instead of multiset** for matching unchanged lines (dev's finding: a multiset can
    swap `<u>x</u>`/`<ins>x</ins>` twins). Common prefix/suffix trim, multiset fallback above a
    size cap. Supersedes the "multiset" wording in Decision 2.
14. **Inline markers inside block lines render** (`# **Title**`, `- *item*`); the block prefix
    stays visible text. This is what Decision 3 meant.
15. `***x***` is bold+italic. Strike stays menu-only (no new key binding).
16. **Tab stop 8** from spec (`file_types.tab_stop`), terminal and gofmt convention.
17. **No clear-style entry in 488.** Ticket 265 (open) owns the clear-style popover button for
    all types; drop "clear style" from Decision 5 here.
18. **Backslash escapes are parsed, not a plain-line trigger** (amends Decision 3): `\*`, `\~`,
    `\<`, `\\` render as the literal character. When an *edited* line holds styles, the
    canonical writer escapes literal marker characters in its text, so `**bold**` followed by a
    typed `*` saves as `**bold**\*`. An edited line with no styles is written verbatim (no
    escaping). Unedited lines stay byte-identical regardless (Decision 2).
19. If a styled edited line still fails the parse→serialize→parse check, refuse the style
    action that caused it and show a status message; never drop or silently rewrite text.
Accepted: M1 tests `TestEditMarkdownPopoverShowsOnlyMenu` and
`TestEditMarkdownStyleKeysDoNothing` are rewritten for M2 behaviour (ctrl-d and colours still
do nothing on `.md`; `plain` keeps the M1 assertions in a separate test).

## M2 review (host, 2026-11-20)
Delivered: `055833c9` parser/serializer, `0b6df825` tab stops, `863a2a4b` byte-for-byte
Markdown load/save (LCS), `05275652` style keys and menu, `ddd42a4e` docs; host regenerated
the API snapshot (`StyleNotice()`, `TabStop`, `MarkdownHelpHidden`, two notices; matches the
dev's list). Host `make test`: only sandbox failures, all in packages M2 does not touch
(`internal/session`, `examples/media` vary with TMPDIR length; with the short TMPDIR they
match the M1 baseline); root and `internal/editor` green.

Accepted: spec key `markdown_help_hidden`; fence-opener refusal for style actions; unstyled
`*a*` typed by the user reloads as italic (typing Markdown is Markdown); `<u>`/`<ins>`
survivor spelling; search on rendered text; tab stops for all text types.

### M2 fix-up Pre-Work (before M3)
1. **Never refuse typing** (deviation 2 overreaches Decision 19). `mutate`
   (`richtextedit_history.go:50`) refuses every edit whose document does not read back. Typing,
   Enter, Backspace/Delete, paste and undo/redo must always apply. Make the serializer handle
   them: whitespace at the edge of a styled run moves outside the markers (`*a *` → `*a* `),
   literal markers in edited styled lines are escaped (Decision 18), Enter inside a styled word
   styles both halves. Refusal stays only for explicit style actions (keys, menu). Tests: type
   a space at the end of an italic word, then a letter; Enter in the middle of a bold word;
   Backspace next to a closing marker; paste `**` inside a styled line; each saves and reloads
   to the same rendering.
2. **Check only changed lines**: the read-back check runs over the whole document on every
   edit. Limit it to the lines the edit touched (and their fence context).
3. **No-selection style keys**: ansi files toggle the typing style when nothing is selected;
   Markdown shows a "needs selection" notice instead. Give Markdown the same behaviour as ansi
   (typed text gets the active style and saves with canonical markers), unless that cannot
   read back, then keep the notice. Remove `StyleNeedsSelectionNotice` if it becomes unused.
4. Help on Markdown still lists Frame and Link in the Formatting row (deviation 4): hide them.
5. File bar notice drops the state colour (deviation 5): keep the state colour while a notice
   shows.
Test runs as before; the host runs the full suite after your commits.

### M2 fix-up round 2 (host run on the uncommitted fix-up, 2026-11-20)
`go test . ./internal/editor ./specdefaults`: editor and specdefaults ok; root FAIL:
1. `TestMarkdownRenderLineSubset` (`richtext_markdown_test.go:65`): `**a *b* c**` renders as a
   plain line; nested italic inside bold must render `{B|a }{BI|b}{B| c}`. Fix the parser.
2. `TestRichTextEditMarkdownNoticeKeepsStateColour` (`richtext_markdown_edit_test.go:257`):
   the bar shows `Saved` where the test expects `Modified`. Check whether the test's edit
   really modifies the document (a refused style action does not), then fix the test setup or
   the code, without weakening the colour assertion.
The quota wrapper cannot run in your sandbox (`TAIA_BWRAP_SOCK not set`); the host runs the
tests. After fixing, run `go vet` and `gofmt -l` only, commit with suffix `(issue 488 M2)`, and
the host verifies.

## M2 delivered (Markdown subset), 2026-11-20
Commits `055833c9`, `0b6df825`, `863a2a4b`, `05275652`, `ddd42a4e`, fix-up `b98279f1`,
`f859981e`; API snapshots `a3217cda`, `e14df208` (host). Typing is never refused; style
actions are refused only when a touched line would not read back; no-selection style keys set
the typing style. Host `make test`: only the 6 baseline sandbox failures; loom installed.
Owner check pending with `.harnez/scratch/488-m2/` (originals in `orig/`).
Known limits (accepted): a space between bold and italic runs may lose the edge style on
reload; a typed plain fence opener starts a fence on reload; search matches rendered text.

## M3 plan review (host, 2026-11-20): decisions 20-25
20. Markdown option is **omitted** when the styles do not fit (no `Dialog` API change); the
    body text says why.
21. Boxes prompt only when they carry colour; uncoloured box glyphs are text and survive.
22. "Clear styles and save" clears in memory through one undoable edit, so buffer and file
    match.
23. **No silent overwrite of a path the user did not pick.** When a keep option changes the
    extension and the resulting path already exists, the prompt asks to confirm the overwrite
    (Cancel default) before writing. The path the user picked in the Save As dialog keeps
    today's behaviour. In M3, not a follow-up ticket.
24. Save As dialog focus stays on the directory list (existing test); 268's filename-focus
    wish is out of scope.
25. Markdown → ANSI writes text bytes verbatim, including literal ESC bytes from a damaged
    file (they become real SGR in the `.ansi` file). Pin that with a test; no prompt.

## M3 review round 1 (host, 2026-11-20)
Host regenerated the API snapshot (`91a0ba26`: 11 spec fields, `SaveAs` doc). Host
`go test . ./internal/editor ./specdefaults ./internal/apitest`: editor, specdefaults, apitest
ok; root FAIL in two existing tests (do not change their assertions):
1. `TestRichTextEditFileBarKeyboardSaveAndPathlessSaveAs` (`richtextedit_filebar_test.go:227`):
   typing a name after the `untitled.ansi` prefill gives `untitled.ansicreated.ansi`. The
   prefill must be replaced by the first typed character (select it, as file dialogs do).
2. `TestRichTextEditSaveAsPopupDrawsBoundedBorderAndRoutesEvents` (`:294`): the extension
   button appends to the prefill (`untitled.ansi.ansi`). An extension button replaces an
   existing known extension instead of appending.
3. Nit: the `SaveAs` doc comment names the unexported `convertNeeded`; describe the rule
   instead of naming an unexported identifier in public docs.

## M3 review round 2 (host, 2026-11-20)
`ae4f1c98` makes the FilePicker select its seeded name on focus. That breaks the existing
FilePicker contract (`TestFilePickerSaveModeMouseSelectsFilenameAndDirectoryFocus`,
`filepicker_test.go:226`: click places the caret, typing appends) and the selection is invisible
(TextInput draws no selection; that belongs to open ticket 470). Decision 26:
26. **The untitled name is a placeholder, not a seed.** Revert the select-on-focus change in
    `FilePicker`. The pathless Save As starts with an empty name field showing the spec
    `untitled_file_name` as a dim placeholder; typing starts a fresh name; Enter (or the save
    button) with an empty field uses the placeholder name. A caller-provided `FileName` seed
    keeps today's behaviour. If FilePicker needs a new option for this, add it (public API
    addition, list the snapshot change). Tests: existing FilePicker and RichTextEdit file-bar
    tests unchanged and green; new tests for placeholder shown, typing replaces nothing,
    Enter on empty saves `untitled.ansi`, typed `.ansi` gives `.ansi` only.
The host regenerates the API snapshot afterwards.

## M3 review round 3 (host, 2026-11-20)
Snapshot regenerated (ab554e51: `FilePickerOptions.NamePlaceholder`, FileName and SaveAs docs).
Only failure: the new `TestRichTextEditPathlessSaveEnterOnEmptyNameWritesPlaceholder`
(`richtextedit_file_test.go:616`): behaviour is right (file written, picker closed), but
`FilePath` is the absolute path in the test's cwd, not the bare `untitled.ansi`. Compare
against `filepath.Join(<cwd>, "untitled.ansi")` (resolve the temp dir with
`filepath.EvalSymlinks` if needed); keep the "picker closed" and "file exists" checks.

## M3 delivered (no-arg and convert prompt), 2026-11-20
Commits `61566cc0`, `a16e2d9d`, `08cfe6e5`, fix-ups `ae4f1c98` (select-on-focus, reverted by)
`849f9b6c` (placeholder, Decision 26), `246f6d2a`; API snapshots `91a0ba26`, `ab554e51`
(host). Host `make test`: only the 6 baseline sandbox failures; loom installed.
Goal check: no SGR in non-ANSI files (M1), only savable style actions per type (M1/M2),
Markdown round trip keeps unedited lines byte-identical (M2), no-arg ansi mode and the
Save As prompt with overwrite confirmation (M3). Close after the owner's manual checks
(`.harnez/scratch/488-m1/`, `488-m2/`, `488-m3/`).

## Owner check M1 (2026-11-20): pass
Owner ran `loom edit` on `.harnez/scratch/488-m1/`: data.yaml (plain, no styling, one-line diff), notes.md (escape bytes as `▯`, one-line diff), art.ansi (clean SGR on save): all lgtm.

## Owner check M2 (2026-11-20): pass
Owner ran `loom edit` on `.harnez/scratch/488-m2/guide.md`: subset renders (incl. nested, block lines, literal code/escapes/globs/fence, tab stop), untouched save gives an empty diff, styling/typing/Enter edits change only touched lines with canonical markers: all lgtm.
