# 489 — loom edit selection sets the primary selection (middle-click paste) where available

**Status**: Open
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
