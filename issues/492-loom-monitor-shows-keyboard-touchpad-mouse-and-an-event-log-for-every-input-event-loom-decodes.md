# 492 — loom monitor shows keyboard, touchpad, mouse and an event log for every input event loom decodes

**Status**: Open
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Feature
**Related**: 464, 468, 451, `cmd/loom-probe`

---

## 1. Problem & Motivation
Owner request (2026-11-21): "create `loom monitor` that shows a keyboard, touchpad, mouse, and
a status pane where I can see all events that loom supports". Checking input (468 sideways
wheel, 464 paste, 451 wheel burst, modifier keys) needs a live view of what loom decodes, in
the terminal under test. `cmd/loom-probe` is a raw diagnostic with fixed text rows, not a
library app, and shows mouse only.

## 2. Technical Specification / Findings
Live code (main 10cb5ad5 plus PR 101):
- Events: `KeyEvent{Key, Text, Report}` (`event.go:15`; key names in its comment, plus
  ctrl-/alt- combos from `DecodeKey`), `MouseEvent{Action, Button, Shift, Alt, Ctrl, X, Y,
  RawX, RawY}` (`event.go:117`) with actions Press, Release, Hover, Drag, ScrollUp/Down/
  Left/Right and buttons Left, Middle, Right, None; `PasteEvent{Text}` via `PasteConsumer`;
  resize arrives as a new Draw rect. Pane defaults to any-motion mouse (1003, `pane_modes.go:15`)
  and bracketed paste; the wheel burst (451) repeats wheel reports to the widget.
- `cmd/loom` registers subcommands in `cmd/loom/main.go:37`; `loom edit` keeps its app in
  `internal/editor`, a thin command in `cmd/loom/edit.go`.

### Decisions (host, 2026-11-21)
1. `loom monitor` (cobra, `cmd/loom/monitor.go`, thin) runs a Pane with a root widget from a
   new `internal/monitor` package (docs/Go.md: feature code and tests in internal/).
2. Layout, top to bottom, fitting 80x24 and growing with the terminal:
   - Keyboard: a compact US layout (Esc, F1-F12, number row, letters, modifiers, space,
     arrows, Home/End/PgUp/PgDn/Ins/Del, Enter, Tab, Backspace). The key of the last KeyEvent
     lights up, with the decoded modifiers (Ctrl/Alt/Shift) lit too; a key the terminal cannot
     report separately (bare modifier) is drawn dim. Built from library widgets or Canvas
     drawing, not a static ANSI file.
   - Touchpad: a box that shows the last wheel direction (up, down, left, right) with the
     burst count, plus the pointer position inside the monitor.
   - Mouse: three buttons (left, middle, right) lit while held (press until release), the
     action of the last report (press/release/hover/drag/scroll), X/Y and modifiers.
   - Event log (status pane): newest last, scroll back with the wheel over the log; one line
     per event: time (ms since start), kind, decoded fields (key name or quoted text, mouse
     action/button/x,y/mods, paste length plus a sanitised escaped preview, resize WxH).
     Consecutive identical hover/drag/wheel reports fold into one line with a `xN` count.
   - Footer: quit hint and counters per kind.
3. Every key reaches the log, Ctrl+C included. Quit: Ctrl+Q pressed twice within 1 s (the first
   press logs "press Ctrl+Q again to quit"), or F10 twice the same way. Terminal reports
   (`KeyEvent.Report`) are logged as reports, never as keys.
4. Wheel over the keyboard/touchpad/mouse areas is logged and shown, not used for scrolling;
   only the log scrolls. The log shows each delivered report (burst repeats count in `xN`).
5. Theme from the spec/theme system like other cmd/loom apps; no hard-coded colours beyond the
   theme roles; no new spec values duplicated in Go (docs/Spec.md).
6. Tests in `internal/monitor`: view-level tests that feed each event kind (every
   MouseAction incl. ScrollLeft/Right, every button, modifiers, Ctrl+C, a paste with controls,
   a report, resize) and assert the log line and the lit keyboard/mouse/touchpad state; quit
   needs two Ctrl+Q within 1 s (injectable clock, no sleeps); render at 80x24 fits without
   overflow. One PTY smoke test in the full tier only (docs/TestTiers.md).
7. Docs: `loom monitor` in the README command list or the CLI docs where `loom edit` is
   listed; man page comes from cobra. The rendered 80x24 layout passes `loom eval`,
   `loom measure` and `loom check-box` (AGENTS.md ANSI design rule).

## 3. Implementation & Verification Plan
/goal `loom monitor` shows keyboard, touchpad, mouse and a log line for every input event loom
decodes, quits only on a double Ctrl+Q or F10, and its 80x24 render passes the geometry
checks; stop and report when blocked on an API decision or denied permission; on a loop or no
progress, clear the goal and write a failure report.

- Owner check: run `loom monitor` in foot, type, use modifiers, click/drag each button, swipe
  vertically and sideways on the touchpad, paste, resize, quit with Ctrl+Q twice.

## M1 review (host, 2026-11-21)
Commits d3701e23 (model), ec979e27 (drawing), f3153b4d (command + PTY smoke test), b902decf
(docs/CLI.md), host snapshot commit for `specdefaults.MonitorDefaults`.
- Host `make test`: `internal/monitor` ok; failures only the known sandbox ones and 491.
  `TestMonitorPTYLogsKeyAndQuitsOnSecondCtrlQ` passes (run on its own); `-race` on
  internal/monitor ok.
- Live run of the installed binary in a 100x30 PTY: keys, Ctrl+C (logged, no quit), SGR
  press/drag/release, 66/67 as scroll-left/right with `x2` folding, Shift+right press, a paste
  with ESC shown escaped, resize, double Ctrl+Q quit: all as decided. 80x24 render passes
  check-box, measure and eval.
- Accepted deviations: 4-column keycaps; docs in docs/CLI.md; Ctrl+Q then F10 also quits; the
  wheel over the log scrolls and is logged; PgUp/PgDn/Home/End scroll the log; spec values
  `monitor.quit_window` and `monitor.max_events`.

### M1 fix-up Pre-Work
1. Decision 2 gap: keys a terminal cannot report on their own (Caps Lock, and any bare
   modifier keycap when no decoded modifier lights it) are drawn dim with the theme's dim role;
   test the Caps Lock keycap style.
2. Resize at 90x28 logs `resize 89x28`: the drawing area, not the terminal size. Log what the
   number is, e.g. `resize 89x28 area` (or the terminal size if Pane exposes it without a new
   API); test the line text.

## M1 fix-up delivered (host, 2026-11-21)
0f4da33b: Caps Lock and unlit bare modifier keycaps draw with `Style.Dim` (no theme role for
it); resize lines read `WxH area`. Host: `go test ./internal/monitor` ok, the monitor PTY test
ok, `make install` done. Remaining: owner check (section 3).
