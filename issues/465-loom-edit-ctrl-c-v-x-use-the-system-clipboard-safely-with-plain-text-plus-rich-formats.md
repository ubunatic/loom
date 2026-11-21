# 465 — loom edit Ctrl+C/V/X use the system clipboard safely, with plain text plus rich formats

**Status**: Open
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Feature
**Related**: 464, 194, 257, 441, 415, 473, 488, 489

---

## 1. Problem & Motivation
Owner request: `loom edit` Ctrl+C, Ctrl+V and Ctrl+X should work with the system clipboard,
safely. Idea: copy a compound clip, plain text plus a rich attachment (`.ansi`, HTML or
Markdown), the way browsers offer copied content as text or as rich text.

Today (checked at `7ecfba5e`):
- RichTextEdit copy and cut fill only an in-memory `[]RichLine` (`richtextedit_clipboard.go`
  `copySelectionOrWord`); paste inserts only that (`richtextedit_input.go` ~L170). Nothing
  leaves or enters the app. Pane binds OSC 52 writes only for `SetClipboardWriter` /
  `setClipboardWriter` widgets (`clipboard.go` `bindClipboardTree`); TextEntry has it,
  RichTextEdit does not.
- The terminal's own paste (bracketed paste) is ignored by RichTextEdit; ticket 464 adds
  `ConsumePaste` with a shared sanitiser.

## 2. Technical Specification / Findings
- **Copy/cut**: write plain text through the existing Pane OSC 52 path (works over SSH, needs no
  tool), and keep the styled `[]RichLine` internally as today.
- **Paste**: Ctrl+V pastes the internal rich clip when it still matches the system clipboard,
  else the system text. Ctrl+Shift+V is the terminal's paste (bracketed, 464 path) and stays
  untouched; Ctrl+V reads the desktop clipboard itself (owner design, 466).
- **Fallback (owner, 2026-11-10)**: when no system clipboard is available (no desktop session,
  e.g. a server over SSH), Ctrl+C/X/V fall back to loom's internal copy buffer instead of showing
  a notice, so copy and paste inside the app keep working. Copy/cut still also send OSC 52, which
  can reach the user's local clipboard over SSH.
- **Rich formats (idea, unverified)**: OSC 52 carries one text payload, no MIME types. A
  multi-format clip (text/plain plus text/html, text/markdown or an `.ansi` type) needs a local
  clipboard API: Wayland data-control or `wl-copy --type`, X11 `xclip -t`, macOS pasteboard.
  Check first which of these can offer several types in one clip; `wl-copy` may offer only one
  type per call. HTML output can reuse 415 (`WriteHTML`), Markdown 441.
- **Safety**: sanitise every incoming clip (464 rules) and cap its size; never run a shell, pass
  data to helpers on stdin with fixed argv; no OSC 52 read without an explicit opt-in (terminals
  differ and it can leak); a missing helper falls back to OSC 52 text with no error dialog.

## 3. Implementation & Verification Plan
/goal In `loom edit`, Ctrl+C/X put the selection on the system clipboard as plain text and
Ctrl+V pastes from it safely, with styled round-trips inside loom kept; rich formats land as a
second milestone only if the canary shows a working multi-type offer. Stop and report when
blocked on a format or platform decision or a denied permission; on a loop or no progress, clear
the goal and write a failure report.

- M1: OSC 52 copy/cut for RichTextEdit; paste rule above; tests with a recording clipboard
  writer; owner check in foot and kitty (copy in loom edit, paste in another app).
- M2 (canary first): probe multi-type clipboard offers on the owner's Wayland session; if one
  works, add text/html or text/markdown alongside text/plain, else record the result here.
- Re-check live code first; 464 may have landed and changed the paste path.

## Owner addendum (2026-11-19): clipboard backend setting

Owner request: Ctrl+C/V/X use the terminal's copy/paste, the system clipboard, or both, chosen
in the loom config. Decision (host, decide mode):
- Key `clipboard` in `~/.config/loom/editor.yaml` (the existing editor config; there is no
  `config.yaml`), value spec-defined in `spec/defaults.yaml`:
  - `terminal`: copy/cut write OSC 52; Ctrl+V uses loom's internal clip, and the terminal's
    own paste (bracketed, Ctrl+Shift+V) stays the way to paste foreign text.
  - `system`: copy/cut and Ctrl+V use the local clipboard helper (Wayland/X11/macOS); no OSC 52.
  - `both` (default): copy/cut write OSC 52 and the local helper when present; Ctrl+V reads the
    local helper, else the internal clip.
- Every mode falls back to the internal clip when its backend is missing (rule above).
- The primary selection (middle-click) is 489 and reuses this backend and setting.

## Pre-Work (from 436 audit, 2026-11-20)
- `TextEntry` hard-codes `"ctrl-c"` (`text_entry.go:532`) while RichTextEdit reads the spec
  `copy` binding (`spec/defaults.yaml:442`, `richtextedit_input.go:161`). Move TextEntry's
  copy/cut/paste keys onto the spec bindings so both widgets share one source (docs/Spec.md),
  keeping 436's contract: selected Ctrl+C copies and is consumed, unselected is `Ignored()`
  (tests `TestTextEntryHasSelectionHostCopyRouting`, gallery `TestTextEntryDemoCtrlCPolicy`).

## Searcher findings (2026-11-20, haiku:low, read-only; at `d5cabae4`)
- RichTextEdit copy/cut/paste: `richtextedit_input.go:168-185` via spec bindings;
  `copySelectionOrWord` (`richtextedit_clipboard.go:9-30`) fills only `e.clipboard`
  (`richtextedit.go:108`); no OSC 52, no writer field. 464 (`ConsumePaste` for RichTextEdit)
  has not landed.
- OSC 52: `WriteOSC52` (`clipboard.go:11-15`, write-only); `bindClipboardTree`
  (`clipboard.go:24-48`) binds `SetClipboardWriter`/`setClipboardWriter` but walks only Tabs,
  Stack, Grid, Frame (Split, Popup and others are skipped); Pane binds it at
  `pane_run.go:111-115`. TextEntry writer at `text_entry.go:118,350,1034-1036`.
- TextEntry hard-codes `ctrl-c/x/v` (`text_entry.go:528-548`); spec has
  `copy: [ctrl-c, ctrl-insert]`, `cut: [ctrl-x, shift-delete]`, `paste: [ctrl-v, shift-insert]`
  (`spec/defaults.yaml:442-444`).
- Editor config: `EditorConfig` (`editor_config.go:28-32`), schema
  `spec/schemas/editor.schema.json` has `additionalProperties: false`; `editor:` spec block at
  `spec/defaults.yaml:171`.
- No existing code runs `wl-copy`/`wl-paste`/`xclip`/`xsel`/`pbcopy`; no exec helper feeds
  stdin. **None of these helpers is installed on the owner's machine** (Wayland and X11
  displays are present).
- 473 gates child OSC 52 in `internal/session/session.go:764,782-784`; `loom edit` inside a
  `loom session` tab writes OSC 52 through that path (unverified).

## Decision (host, 2026-11-20)
1. M1 scope: OSC 52 copy/cut for RichTextEdit; the paste rule (internal rich clip when it still
   matches the last copy, else system text when a helper exists, else internal clip); the
   `clipboard: terminal|system|both` setting (default `both`) in spec, schema, `EditorConfig`;
   a local-helper backend behind an interface (fixed argv, data on stdin, no shell, size cap,
   sanitised reads, Wayland `wl-copy`/`wl-paste`, X11 `xclip`, macOS `pbcopy`/`pbpaste`),
   tested with a stub; a missing helper falls back silently.
2. Fix the library: `bindClipboardTree` reaches every container (a children interface or the
   existing widget walk), not a fixed type list.
3. TextEntry reads copy/cut/paste from spec bindings (436 Pre-Work); it gains the
   insert/delete variants; 436's contract and tests stay green.
4. No OSC 52 *read* (no opt-in in M1).
5. M2 (multi-type rich clip) stays canary-first and is **blocked on the owner installing
   `wl-clipboard`** (or `xclip`); record the probe result here when it runs. Owner check of M1
   in foot and inside a `loom session` tab (473 interplay).

## M1 plan review (host, 2026-11-20): decisions 6-13
6. Library zero value is `terminal` (no helper process for library users); `loom edit` applies
   the spec default `both` from `editor.yaml`.
7. Export `WidgetChildren{ChildWidgets() []Widget}` (additive API). Implement it on the
   containers and `editView`, and use **one shared walk** for all three fixed-type-switch walkers
   (`clipboard.go:24`, `widget.go:151`, `widget.go:179`) with `UnwrapWidget` at each level, so
   the same gap does not stay open in invalidation and tickers. Existing walker tests stay green.
8. TextEntry stays OSC-52-only in M1 (no mode, no helper read); it moves to the shared spec
   copy/cut/paste bindings, 436 contract unchanged.
9. Sanitiser: one unexported function shared by RichTextEdit paste and the helper read, written
   so 464 can adopt it; note it in 464 is the host's job.
10. Spec values: `clipboard_timeout: 500ms`, `clipboard_max_bytes: 1048576` (1 MiB) in the
    `editor:` block; not user-configurable in `editor.yaml` for now.
11. Helper argv canary: unverified until the owner installs `wl-clipboard`; the re-exec test
    pins argv and stdin only.
12. Model: the owner chose haiku:high for this sprint; it overrides the AGENTS.md `terra:med`
    default for routing tickets (as in 488 Decision 11). The host reviews key-routing diffs
    closely.
13. The 473 OSC 52 gate was not found in code; the owner's in-session check decides whether
    copy survives inside a `loom session` tab.

## M1 delivered (OSC 52 copy, clipboard modes, container walk), 2026-11-20
Commits `193c124b` shared container walk, `a475159a` helper backend, `e491df8a` RichTextEdit
copy/cut/paste, `68d0a62a` TextEntry spec bindings, `568a6dcd` `editor.yaml` clipboard,
`7ced5773` docs; API snapshot `49ad82ea` (host; matches the plan's export list).
Host `make test`: baseline sandbox failures only, plus one flake
(`TestRecordReplaysToTheLastFrame/inline`, failed once under full-suite load; 3/3 green alone
and on the pre-M1 commit; filed separately). TextEntry diff keeps 436's contract.
Accepted: no-helper `system`/`both` fall back to terminal (OSC 52); paste in `system`/`both`
may block up to the 500 ms timeout; the hang stub's `time.Sleep` runs in the re-exec'd helper,
not as a test wait.
Open: owner check (foot, and inside a `loom session` tab for 473). `system`/`both` and M2
(multi-type canary) need `wl-clipboard` installed.

## Handoff (2026-11-20, end of host session)
State: M1 merged in PR 98 (`5274d31d`): RichTextEdit copy/cut write OSC 52; `clipboard:
terminal|system|both` in `~/.config/loom/editor.yaml` (default `both`; library zero value
`terminal`); helper backend `clipboard_system.go` (wl-copy/wl-paste, xclip, pbcopy/pbpaste;
fixed argv, stdin, 500 ms timeout, 1 MiB cap, silent fallback); shared container walk via
`WidgetChildren`; TextEntry copy/cut/paste from spec bindings (436 contract kept). Host
`make test` green apart from sandbox-only baseline failures and flake 490.

Resume point, in order:
1. **Owner check of M1** (not yet run), in foot, file `.harnez/scratch/465-m1/copy.ansi`
   (untracked scratch; recreate with any short `.ansi` file if gone): (a) select, ^C, paste in
   another app; (b) ^X/^V inside loom edit keeps styles; (c) same as (a) inside a
   `loom session` tab (decides the 473 question, Decision 13); (d) `clipboard: sometimes` in
   `editor.yaml` is rejected with a clear error. Record results here; fixes become M1 fix-up
   pre-work.
2. **M2 (multi-type rich clip) is blocked** until the owner installs `wl-clipboard` (or
   `xclip`); none is installed (Decision 5, 11). Then canary: does `wl-copy` offer several MIME
   types in one clip? Also verify the helper argv and fork/WaitDelay behaviour live, and check
   `system`/`both` paste end to end.
3. Close 465 only after M2 is delivered or explicitly dropped by the owner; the close reason
   cites the owner check.

Environment notes for agents in a taia sandbox (see `.harnez/scratch/taia/inbox/`, untracked):
background tasks lack taia's PATH, `TAIA_*`, `GIT_SSH_COMMAND` and a writable TMPDIR, and cannot
read `~/.gitconfig`; the quota-1 wrapper's bwrap cannot run. Workers were started with a
generated env file setting `TMPDIR`/`CLAUDE_CODE_TMPDIR` under the taia session dir,
`PATH=<taia>/bin:$PATH`, `GIT_CONFIG_GLOBAL=/dev/null`, and `GIT_AUTHOR_*`/`GIT_COMMITTER_*` =
`The Flash <flashcoder@noreply.codeberg.org>` (never a personal address). Tests ran from the
host shell with `TMPDIR=<taia>/tmp` (a longer TMPDIR breaks session socket tests).

## Owner check M1 (2026-11-21)
In `loom edit` in foot: Ctrl+C copy then Ctrl+V paste into another app works; middle-click
paste of another app's selection works (terminal paste); Ctrl+Shift+V paste from another app
works (terminal bracketed paste). Not yet reported: Ctrl+X/Ctrl+V style round trip, `loom
session` tab (Decision 13), rejected `clipboard: sometimes`. Owner follow-ups filed: Ctrl+V
reading other apps' clipboard (493), middle-click of loom's own selection (489 addendum).
