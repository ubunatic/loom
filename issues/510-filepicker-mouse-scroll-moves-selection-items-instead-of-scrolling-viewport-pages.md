# 510 — FilePicker mouse scroll moves selection items instead of scrolling viewport/pages

**Status**: Closed — Fixed Choice and FilePicker mouse-wheel viewport scrolling (commit fe2a2152; make test-q1 49 packages ok)
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Bug
**Related**: 509

---

## 1. Problem & Motivation
Mouse-wheel scrolling in `FilePicker` moves the highlighted selection 1 item at a time instead of scrolling the list viewport/pages. Scrolling through large directories is tedious and feels unnatural compared to standard list viewport scrolling.

## 2. Technical Specification / Findings
- `filepicker.go:49,62`: `FilePicker` delegates its list rendering and mouse handling to its embedded `list *Choice` (`filepicker.go` has no separate `MouseScroll` handler).
- `choice.go:571-584`: `Choice` handles `MouseScrollUp` and `MouseScrollDown` by stepping `c.sel--` / `c.sel++` by 1 item instead of scrolling `c.viewOffset` (e.g., by a multi-line/page step clamped to `[0, max(0, len(c.filtered)-c.itemRows)]`).
- `choice.go:562-565`: scrollbar dragging already updates `c.viewOffset` directly and clamps `c.sel` into the visible window (`[c.viewOffset, c.viewOffset+c.itemRows-1]`) or leaves selection independent.
- Note `AGENTS.md`: fix the library (`Choice` / `FilePicker`), not callers.

## 3. Implementation & Verification Plan
1. Update `Choice` (`choice.go`) mouse-wheel handling so `MouseScrollUp`/`MouseScrollDown` scrolls `c.viewOffset` by a natural step (multi-line or page-proportional, clamped to valid bounds) rather than stepping `c.sel` by 1 item, and ensure `Draw` / selection handling does not snap `viewOffset` back on the next frame.
2. Verify `FilePicker` inherits the fixed viewport scrolling and add unit tests for both `Choice` and `FilePicker` mouse-wheel scrolling.

/goal Fix `Choice` and `FilePicker` mouse-wheel scrolling so wheel events scroll the list viewport (`viewOffset`) by a natural multi-line/page step instead of moving `sel` by 1 item. Exit when `make lint` and `make test-q1` pass with new regression tests for `Choice` and `FilePicker` mouse-wheel scrolling.

**How you are graded**:
- `MouseScrollUp`/`MouseScrollDown` in `choice.go` scrolls `viewOffset` smoothly (clamped to `[0, maxOffset]`) rather than stepping `sel` by 1 item, and stays scrolled across `Draw`.
- `FilePicker` inherits the fix with no caller-specific workarounds.
- `make lint` and `make test-q1` pass with deterministic tests (no sleeps).

## Decision
- **Wheel step & selection clamp**: scroll `viewOffset` by `1` row per wheel report (matching `Pane.wheelGain` ~3 reports per foot notch, `View`, `Viewport`, `TextEntry`, and `RichTextEdit` #509) and clamp `sel` into `[viewOffset, viewOffset+itemRows-1]` (matching scrollbar drag at `choice.go:563-564`). No `docs/Upgrading.md` breaking-change row needed (bugfix to match standard list viewport scrolling). Model `haiku:high` approved by owner.
