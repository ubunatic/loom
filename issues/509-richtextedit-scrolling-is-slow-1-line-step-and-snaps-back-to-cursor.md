# 509 — RichTextEdit scrolling is slow (1-line step) and snaps back to cursor

**Status**: Closed — Fixed RichTextEdit wheel scroll snap-back and removed dead switch branch (commit 5bef7b75; make test-q1 green)
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Bug
**Related**: 467

---

## 1. Problem & Motivation
Mouse-wheel scrolling in `RichTextEdit` feels slow and broken: each wheel tick scrolls by only 1 line, and when the editor has a cursor or reveal highlight, `Draw` immediately snaps `ScrollY` back to keep `followLine` in view. Users cannot naturally scroll through a document with the mouse wheel.

## 2. Technical Specification / Findings
- `richtextedit_mouse.go:141-148` and `154-160`: `ConsumeMouse` has duplicate `MouseScrollUp`/`MouseScrollDown` branches that adjust `e.ScrollY` by `1` line per wheel event (`e.ScrollY = max(0, e.ScrollY-1)` / `e.ScrollY++`).
- `richtextedit_render.go:36-47`: `Draw` computes `followLine` (`cursorLine` or `revealCoordinates`) and unconditionally clamps `e.ScrollY` to `[followLine - r.H + 1, followLine]` on every draw, undoing mouse-wheel scrolling whenever `followLine` leaves the viewport.
- Note `AGENTS.md`: fix the library, not callers; keep mouse/event routing consistent with the library's model.

## 3. Implementation & Verification Plan
1. Replace the 1-line step and duplicate `MouseScrollUp`/`MouseScrollDown` branches in `richtextedit_mouse.go` with a natural multi-line wheel step (e.g., 3 lines, clamped to `[0, maxScrollY]`), and detach or defer cursor-follow clamping during mouse-wheel scrolling until the next cursor/edit/reveal action.
2. Add unit tests covering `RichTextEdit` mouse-wheel scrolling: multi-line step per tick, clamping at top/bottom bounds, staying scrolled away from the cursor across `Draw`, and re-anchoring on cursor movement or edit.

/goal Fix `RichTextEdit` mouse-wheel scrolling so each wheel event scrolls smoothly by a multi-line step and `Draw` does not snap `ScrollY` back to the cursor until the cursor moves or text is edited. Exit when `make lint` and `make test-q1` pass with new regression tests covering scroll step, bounds, and cursor-follow detachment.

**How you are graded**:
- Multi-line wheel scroll step (or 1-line per dispatch matching `Pane.wheelGain` / `Viewport` / `TextEntry`) and removal of the duplicate scroll branch in `richtextedit_mouse.go`.
- Viewport stays at the wheel-scrolled `ScrollY` across `Draw` until cursor movement, edit, or reveal, without breaking keyboard cursor-follow.
- `make lint` and `make test-q1` pass with deterministic tests (no sleeps).

## Decision
- **Wheel step per dispatch**: keep `1` line per wheel event (matching `Viewport`, `View`, and `TextEntry`), because `Pane` already multiplies wheel reports (`pane_wheel.go`, ~3 reports per foot notch -> ~3 lines per notch + `wheelGain` ramp); the root cause of broken/stuck scrolling was `Draw` snapping `ScrollY` back to `followLine`. Recorded here as a reversible choice (`spec/defaults.yaml` / `richtextedit_mouse.go`).
