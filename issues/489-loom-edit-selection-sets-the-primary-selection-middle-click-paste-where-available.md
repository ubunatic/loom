# 489 — loom edit selection sets the primary selection (middle-click paste) where available

**Status**: Closed — owner checks passed: loom buffer middle-click, OSC 52 p to other apps (c45e0ede, 5acd0e6e)
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Feature
**Related**: 465, 473, 392, 194

---

## 1. Problem & Motivation
Owner request (2026-11-19): selecting text in `loom edit` should set the system primary
selection (X11/Wayland, pasted with middle-click), not the clipboard, when it is available,
detectable and scriptable. With mouse grab on, the terminal's own selection does not happen, so a
loom selection never reaches primary today. 465 covers the clipboard (Ctrl+C/X/V) only.

## 2. Findings (unverified, canary first)
- OSC 52 has a selection parameter: `ESC]52;p;<base64>` targets primary. Terminal support
  varies (xterm yes; foot, kitty, Tilix unknown); it works over SSH.
- Local helpers: Wayland `wl-copy --primary`, X11 `xclip -selection primary`. macOS and Windows
  have no primary selection; there the feature is a no-op.
- Detection: terminals offer no reliable query for OSC 52 support; helper presence plus
  `WAYLAND_DISPLAY`/`DISPLAY` is detectable, OSC 52 support is not.
- Middle-click into loom: with mouse grab, the terminal may send button 2 to the app instead of
  pasting; reading primary (`wl-paste --primary`) would be an opt-in, as 465 requires for reads.
- Same safety rules as 465: fixed argv, data on stdin, no shell, size cap, sanitise reads.
- Setting primary on every selection change floods helpers; set it on selection end (mouse
  release, Shift+arrow release or a debounce).

## 3. Implementation & Verification Plan
/goal Ending a selection in `loom edit` sets the primary selection where the platform has one,
silently doing nothing elsewhere, and middle-click paste works in the owner's terminal. Probe the
mechanisms first; stop and report when blocked on a platform decision or a denied permission; on
a loop or no progress, clear the goal and write a failure report here.

- M1 (canary): in foot and the owner's other terminals, check OSC 52 `p`, `wl-copy --primary`
  and middle-click behaviour under mouse grab; record results here.
- M2: build on the mechanism the canary proves, sharing 465's clipboard backend and its
  `editor.yaml` setting if one exists by then.
- Re-check live code first; 465 and 473 may have landed and changed the clipboard path.

## Owner addendum (2026-11-21): own paste buffer fallback, behind a setting
Owner: "when I select in loom edit, I want the paste buffer to be updated (if possible) OR we
keep our own paste buffer so we can at least MMB paste our own loom selections. Toggle this
feature behind a loom setting." Today middle-click pasting another app's selection into
`loom edit` works (terminal paste, 465 owner check 2026-11-21).

### Decisions (host, decide mode)
1. Status Open, P2: the owner asked for it directly.
2. Two layers: (a) set the system primary selection on selection end where a mechanism works
   (canary M1 as above); (b) always keep loom's own primary buffer (last ended selection, with
   styles) so a middle-click inside loom pastes it even when (a) is unavailable.
3. Middle-click inside loom with mouse grab arrives as `MousePress` + `MouseMiddle`: insert
   loom's own primary buffer at the click position, one undo step. When the terminal instead
   delivers its own paste (no grab), the bracketed paste path (464) handles it.
4. Setting in `~/.config/loom/editor.yaml` next to `clipboard:`, e.g.
   `primary: off|internal|system|both` (default `internal`; `system`/`both` also set the
   system primary). Name and values settle in M2 after the canary; unknown values are rejected
   with a clear error like `clipboard:`.

## M2a delivered: loom's own primary buffer (host, 2026-11-21)
Built ahead of the canary because it needs no external mechanism (decision 2b); the system
layer (2a) waits for M1.
- `loom.PrimaryMode` (`off`, `internal`; zero value off), `RichTextEdit.SetPrimary`,
  `EditorConfig.Primary` from `editor.yaml` `primary:` (spec `editor.primary`, default
  `internal`; schema rejects other values). `system`/`both` are not accepted yet: they come
  with the M1 answer.
- The editor keeps the last ended selection with styles (mouse release, double/triple click,
  keyboard selection step; copied again only when the range or the document changed). A
  middle-click without Shift inserts it at the click as one undo step, drops the current
  selection and closes the format popover. Shift+middle-click, view mode, box mode and `off`
  leave the click alone (Shift is the terminal's own paste).
- Tests: `richtextedit_primary_test.go` (paste with styles and undo, popover open, keyboard
  selection, ignored cases, mode names), `editor_config_test.go` (default, values, rejected
  value), `internal/editor/edit_489_primary_test.go` (loom edit, internal vs off).
- Docs: Widgets.md (RichTextEdit clipboard paragraph), Spec.md (`editor.primary`).

### M1 canary (owner): `loom-probe clipboard`
Run it in alacritty and foot (and any other terminal you use). It prints:
1. Clipboard helpers on PATH (host sandbox: none, WAYLAND_DISPLAY and DISPLAY set).
2. An OSC 52 write of `loom-probe primary HH:MM:SS` to the primary selection: afterwards
   middle-click in another app (a browser text field, a second terminal without mouse grab).
   Seeing the marker means OSC 52 `p` works there.
3. OSC 52 read replies for clipboard and primary (493 uses this).
4. A middle-click and a Shift+middle-click in its window, then q: whether the terminal sends a
   mouse report, a paste, or both. Both on one plain middle-click would double-insert with
   M2a, so record it here.

## M1 canary result (owner, 2026-11-21, alacritty 0.17)
`loom-probe clipboard`: no helpers on PATH; the OSC 52 `p` write reached alacritty's primary
(Shift+middle-click pasted the 27-byte `loom-probe primary 15:11:30` marker); a plain
middle-click under mouse grab sent only press/release, no paste, so M2a inserts once; OSC 52
reads got no reply. M2a owner check: select, then middle-click elsewhere inserts (lgtm).

## M2b delivered: system primary via OSC 52 p (host, 2026-11-21)
Decided in decide mode on the canary: OSC 52 `p` is the proven path; helper `--primary`
writes are left out (no helper installed, unproven, and a process per keyboard step).
- `PrimarySystem` and `PrimaryBoth` added; `editor.primary` default now `both` (owner: update
  the paste buffer if possible, else keep loom's own). Pane binds an OSC 52 `p` writer through
  an unexported sink, like TextEntry's clipboard writer.
- A write happens per ended selection whose text changed, skipped above
  `editor.clipboard_max_bytes`; none during a drag or on hover.
- Tests: system and both write once per ended selection and paste only in both; oversized
  text is skipped; OSC 52 `p` bytes; loom edit with all four modes; config values.
- Owner check: in alacritty `loom edit`, select a word, then middle-click into another app (or
  Shift+middle-click in another terminal window): the word is pasted.

## Canary, GNOME Terminal (owner, 2026-11-21)
`loom-probe clipboard` in GNOME Terminal (VTE, TERM=xterm-256color): no helpers, no OSC 52
read reply; plain and Shift+middle-click both arrive as mouse press/release (Shift set), no
terminal paste. VTE has no OSC 52, so the `p` write is a no-op there. Ptyxis (VTE, same
day): identical result.
Decision (host): a middle press that reaches the editor means the terminal did not paste, so
it inserts loom's buffer with or without Shift (the earlier Shift exception would have left
GNOME Terminal with no Shift+middle-click at all). Alacritty pastes Shift+middle-click itself
and sends no press, so nothing doubles.
