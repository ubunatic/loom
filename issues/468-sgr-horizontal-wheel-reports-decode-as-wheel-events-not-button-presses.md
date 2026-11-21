# 468 — SGR horizontal wheel reports decode as wheel events, not button presses

**Status**: Open
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Bug
**Related**: 458, 451

---

## 1. Problem & Motivation
Touchpads and tilt wheels send horizontal scroll as SGR buttons 66 (left) and 67 (right). loom's
decoder handles only 64 and 65 as wheel events; 66 and 67 fall through to `MousePress` with
buttons 2 and 3 (`event.go` ~L538-556, `case scroll && btn == 0/1`). 458 batch 5 confirmed it in
a Pane PTY canary: `\e[<66;45;15M\e[<67;45;15M` reached TextEntry as two presses
(`docs/studies/tuios/report-mouse.md`). So a sideways swipe acts like a right-click or a
middle-click: it can start a pan or open a context menu. ultraviolet and tcell decode both axes.

## 2. Technical Specification / Findings
- Add `MouseScrollLeft` / `MouseScrollRight` (or one wheel action with a direction) and decode
  64-67 by `cb & 3` with the scroll bit, keeping modifiers.
- Widgets that do not scroll sideways ignore them; widgets that do (wide Table, TextArea without
  wrap, Viewport) scroll horizontally. Shift+vertical wheel as horizontal is a separate choice.
- The wheel burst curve (`pane_wheel.go`, 451) should apply per axis. TUIOS also locks to the
  majority axis for a 250 ms gesture (`wheel_axis.go`); consider it only after both axes decode.
- New public constants change the API (P3 while alpha; add a row to `docs/Upgrading.md` if a
  caller-visible meaning changes).

## 3. Implementation & Verification Plan
/goal SGR buttons 66 and 67 arrive as horizontal wheel events in every widget, never as presses,
and scrolling widgets with horizontal overflow move sideways; stop and report when blocked on an
API decision or denied permission; on a loop or no progress, clear the goal and write a failure
report.

- Re-check live code first; decoder table test for 64-67 with Shift/Alt/Ctrl; Pane route test
  that a horizontal report never produces `MousePress`.
- Owner check: a sideways touchpad swipe in foot and kitty over a wide Table.

## Jules test-draft (GH #122, 2026-11-10)
Session jules-routing-tests-a added `event_hwheel_test.go`: `TestDecodeMouse_SGRHorizontalWheel`
(buttons 66/67 with Shift/Alt/Ctrl) and `TestPaneHorizontalWheelRoute`. Host run on the PR head: both
fail; `DecodeMouse("\x1b[<66;1;1M")` returns `MousePress` with button 2 (`event.go:552`,
`action = MousePress`), and the Pane delivers it to the widget as a press. The report proposes
`MouseScrollLeft`/`MouseScrollRight` actions. Pick the tests from `git fetch github pull/122/head`.

## Pre-work (host, 2026-11-21)
Searcher audit on main 10cb5ad5:
- `DecodeMouse` (`event.go:522-557`): 64/65 -> `MouseScrollUp/Down`; 66/67 fall through to
  `MousePress`/`MouseRelease` with button 2 (`MouseRight`) and 3 (== `MouseNone`). Only SGR
  1006 is enabled (`pane_modes.go:83`); no legacy X10/urxvt decoder, so out of scope.
- `MouseAction` constants `event.go:92-101`, no `String()`. Wheel switches are non-exhaustive
  (ansieditor, choice, cmd, media, numberinput, richtextedit mouse/help, text_entry, view,
  viewport); `pane_run_mouse.go:40` applies the 451 burst to vertical actions only; one
  `wheelBurst` per Pane (`pane.go:168`) resets when the action changes;
  `cmd/loom-probe/mouse.go:31,88` counts actions.
- Horizontal overflow: `Viewport.ScrollX` (`viewport.go:12`, wheel handles ScrollY only at
  ~L211); `Table.scrollCol` (`table.go:100`, cell-cursor scrolling; `ConsumeMouse` ~L603 ignores
  wheel). TextArea and View have no horizontal offset.
- The Jules draft `event_hwheel_test.go` is on no local ref (no `github` remote); write the two
  tests fresh with the same names.

### Decisions
1. Append `MouseScrollLeft` and `MouseScrollRight` after `MouseScrollDown` (existing values
   unchanged). Decode by `cb & 3` with the scroll bit: 66 -> left, 67 -> right, modifiers kept,
   `Button: MouseNone`, both `M` and `m` terminators as 64/65 do today.
2. The Pane burst applies to the horizontal actions too; the burst state resets on an action
   change, so each axis and direction ramps on its own (no axis lock, no Shift+wheel mapping:
   separate choices, out of scope).
3. Viewport scrolls `ScrollX` on left/right with the same step and clamp as its arrows. Table
   with cell-cursor scrolling and overflowing columns moves `scrollCol` by one column per event
   (clamped; cursor unchanged where the type allows it, otherwise the smallest consistent
   rule; document it). Other widgets ignore the new actions (return Ignored, never treat as a
   press).
4. `cmd/loom-probe` counts the new actions.
5. `docs/Widgets.md` wheel prose mentions horizontal wheel; `docs/Upgrading.md` Unreleased row:
   SGR 66/67 are now `MouseScrollLeft/Right`, no longer presses with buttons 2/3.
6. Tests: `TestDecodeMouse_SGRHorizontalWheel` (64-67 x none/Shift/Alt/Ctrl, M and m),
   `TestPaneHorizontalWheelRoute` (a 66/67 report through a Pane never reaches a widget as
   `MousePress`), Viewport and Table sideways scroll tests, burst for horizontal actions.
7. Owner check after merge: a sideways touchpad swipe in foot over a wide Table.

## Delivered (host review, 2026-11-21)
Commits on `sprint/464-468`: f37bd715 (decode 66/67, burst, loom-probe), a762e33b (Viewport,
View, Table), 7662fdee (docs), plus the API snapshot commit.
- Review: decisions 1-6 met. Deviations accepted: View also pans `OffsetX` (it has one);
  Table moves the cell cursor one column per report and fires `OnCellSelect`, because Draw
  re-derives `scrollCol` from the cursor (ignored without `CellCursor`); AnsiEditor and
  RichTextEdit re-derive `ScrollX` from the cursor, so they ignore the sideways wheel; TextArea
  has no horizontal offset (the ticket's "TextArea without wrap" does not exist).
- Host `make test` (one run): root and cmd/loom-probe ok; failures only the known sandbox ones
  plus `TestSessionPrefixDetachRestoresCookedTerminal`, which also fails 5 of 6 runs on the
  pre-sprint base 10cb5ad5 (filed as 491).
- Pending: Decision 7 owner check (sideways touchpad swipe in foot over a wide Table).
