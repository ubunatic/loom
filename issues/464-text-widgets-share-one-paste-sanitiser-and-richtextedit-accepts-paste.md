# 464 — Text widgets share one paste sanitiser and RichTextEdit accepts paste

**Status**: Closed — Merged in PR 101 (4a879e15): one shared paste sanitiser for TextInput/TextArea/TextEntry and the system clipboard, RichTextEdit.ConsumePaste and loom edit paste forwarding; table test with the 458 batch 4 payload per widget, host make test green apart from known sandbox-only failures
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Bug
**Related**: 458, 462

---

## 1. Problem & Motivation
A bracketed paste carrying control characters lands differently in each text widget
(458 batch 4, `docs/studies/tuios/report-input.md`, payload with Ctrl+C, CR, ESC, Tab, CRLF, NEL):

- TextEntry normalises line breaks and strips controls (`text_entry.go` ~L1101-1125).
- TextInput replaces only line breaks and keeps `\x03` and `\x1b` in its value (`textinput.go` ~L54-61).
- TextArea inserts the raw text (`textarea.go` ~L81-96).
- RichTextEdit has no `ConsumePaste`, so a paste does nothing.

The terminal is safe: `Canvas.Write` drops control bytes and escape sequences from cell text
(canary: `a\x1b[31mb\x03c\x07d` flushes as `abcd`). The harm is in the widget value: an
application reads, saves or copies text with hidden ESC or Ctrl+C bytes. TUIOS `SanitizePaste`
drops C0/C1 except Tab, LF and CR.

## 2. Technical Specification / Findings
- Fix the library, not the caller: one shared sanitiser (the TextEntry rules, or a policy the
  widget picks: single-line vs multi-line) used by every widget that consumes paste.
- Single-line widgets fold line breaks as TextEntry does; multi-line widgets keep LF, map CRLF,
  CR and NEL to LF, and keep or expand Tab per the widget's Tab handling.
- RichTextEdit implements `ConsumePaste` with the same sanitiser and its own undo step.

## 3. Implementation & Verification Plan
/goal Every loom text widget stores a pasted payload without C0/C1 controls (except the line
breaks and Tab the widget supports), and RichTextEdit accepts paste; stop and report when blocked
on an API decision or denied permission, or when no progress is made (clear the goal and write a
failure report).

- Re-check live code first; line numbers above are from 458 batch 4.
- One table test per widget with the batch 4 payload, through the Pane paste route.
- Update `docs/Widgets.md` (paste section) and the `features.md` paste row in the TUIOS study.

## Pre-work (host, 2026-11-21)
Searcher audit on main 10cb5ad5 (line numbers live at that commit):
- TextEntry `text_entry.go:353` -> `textEntryUnits` (~L1100-1125): CR/CRLF -> LF, Tab -> 4
  spaces, drops `unicode.IsControl`. TextInput `textinput.go:55-61`: line breaks -> space, keeps
  `\x03`, ESC, C1, Tab. TextArea `textarea.go:82-100`: raw. RichTextEdit and `internal/editor`
  `editView`: no `ConsumePaste` (paste in `loom edit` does nothing).
- 465 M1 sanitiser `sanitizeClipboardText` (`clipboard_system.go:72`): CR/CRLF -> LF, invalid
  UTF-8 -> U+FFFD, drops C0 except Tab/LF, DEL and C1. Used only by `systemClipboard.Paste`.
- Pane: `DispatchPasteEvent(root, paste)` (`event.go:53`) is a `PasteConsumer` type assertion;
  containers (Frame, Grid, Stack, Split, Tabs, Popup) forward to the focused child.
- RichTextEdit insert: `e.mutate(false, false, func() { e.insertText(s) })`
  (`richtextedit_history.go:43`, `richtextedit_edit.go:48`); `mutate` with style=false is never
  refused in Markdown (488 Decision: typing is never refused).

### Decisions
1. One shared unexported sanitiser in a new `paste_sanitize.go`, with two policies:
   multi-line (keep LF and Tab; CRLF, CR and NEL (U+0085) -> LF; invalid UTF-8 -> U+FFFD; drop
   other C0, DEL and C1, which removes ESC) and single-line (same, then each line break and Tab
   -> one space). `sanitizeClipboardText` becomes the multi-line policy (move, keep its tests).
2. Widget Tab handling stays after the sanitiser: TextEntry keeps its 4-space expansion;
   TextArea and RichTextEdit keep Tab; TextInput (single-line) folds Tab to a space.
3. RichTextEdit implements `ConsumePaste`: ignored when read-only or unfocused-disabled as its
   key path is; sanitise multi-line; replace the selection like Ctrl+V's plain path; one undo
   step; no style change (never refused in Markdown).
4. `editView` (internal/editor) forwards paste to its focused child (dialogs/prompts first if
   they have focus), so `loom edit` accepts paste.
5. `docs/Upgrading.md`: one Unreleased row (TextInput and TextArea no longer store control
   characters from paste).
6. Tests: one table test with the 458 batch 4 payload (`a\x03b\rc\x1bd\te\r\nf\u0085g`) per
   widget through a Pane paste route; RichTextEdit single undo step and selection replace;
   `loom edit` view-level paste test. No PTY test in the short tier.

## Delivered (host review, 2026-11-21)
Commits on `sprint/464-468`: b57d2b4b (shared sanitiser), 6556fe9a (TextInput, TextArea,
TextEntry), 24a7ea03 (RichTextEdit `ConsumePaste`, `loom edit` forwarding), 79c1c9e7 (docs),
a5048aba (API snapshot), plus the Upgrading row relabelled `next`.
- Review: decisions 1-6 met. Deviations accepted: RichTextEdit ignores paste in `ViewMode`,
  `BoxMode` and with help/save/convert overlays open (same gate as typed text); `loom edit`
  ignores paste while the search bar or file browser has focus, and the unsaved dialog
  swallows it (SearchBar has no paste consumer; follow-up only if the owner asks).
- Host `make test` (one run): all packages ok except the known sandbox-only failures
  (cmd/loom session attach flag, examples/media width, examples/usage colour cells,
  internal/session socket path and wait-for-attach), also failing on the pre-sprint base.
