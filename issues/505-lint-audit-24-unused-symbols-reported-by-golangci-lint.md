# 505 — lint: audit 24 unused symbols reported by golangci-lint

**Status**: Open
**Priority**: P3 (Low)
**Severity**: Minor
**Category**: Chore
**Related**:

---

## 1. Problem & Motivation
`gokay check --all --json` (`golangci-lint`) reports 24 `unused` symbols across root and example packages. Some may be dead code left behind after refactors, while others may be platform-specific or planned helpers.

## 2. Technical Specification / Findings
- `canvas.go:735`: `plainTerminalText`
- `examples/filebrowser/filebrowser/browser.go:111`: `(*browser).applyTheme`
- `examples/media/main.go:70`: `run`
- `examples/treemap/treemap/terminal.go:19`: `resolveDimensions`
- `frame.go:568`: `(*Frame).cycleFocus`
- `frame.go:871`: `writeBounded`
- `graph/treemap_layout.go:315,330,343`: `squarifiedBetter`, `squarifiedWorst`, `allocateCellsForValues`
- `internal/editor/edit.go:866`: `findRuneMatches`
- `key_defaults.go:3`: `keyDefault`
- `measure/measure.go:434`: `plainTerminalText`
- `media/widget_test.go:627`: `absFloat`
- `pane_pty_test.go:1090`: `(*ptyResizeWidget).history`
- `pane_terminal.go:248`: `(*Pane).drainInput`
- `pane_wait_unix.go:32`: `drainTerminalInput`
- `scrollbar.go:3,6,7`: `scrollbarAxis`, `verticalScrollbar`, `horizontalScrollbar`
- `split.go:321,322,332,342`: `(*Split).focusFirst`, `(*Split).focusLast`, `firstFocusableIndex`, `lastFocusableIndex`
- `vt/vt.go:599`: `(*VT).put`

## 3. Implementation & Verification Plan
- Audit each symbol: remove dead code or wire/test if intentionally needed.
- Verify `golangci-lint run` reports 0 `unused` diagnostics and tests pass.
