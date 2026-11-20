# 489 — loom edit selection sets the primary selection (middle-click paste) where available

**Status**: Draft
**Priority**: P3 (Low)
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
