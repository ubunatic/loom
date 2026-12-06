# 512 — measure: probe or handle terminal-dependent width for U+2630 and similar glyphs

**Status**: Closed — Added DetectU2630Width startup CPR probe, LOOM_U2630_WIDTH=1|2 env pin (pinned in PTY test helpers), RuneWidth hook, unit tests, and measure API snapshot (commit 7b0aba2f); verified with measure/root/apitest/examplesreg/ptytest green under make test-q1 (0.128s measure, 13.417s root) and make install
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Bug
**Related**:

---

## 1. Problem & Motivation
Reported by `splitty`: `☰` (`U+2630` TRIGRAM FOR HEAVEN) has terminal-dependent rendered width:
- In Unicode 16 / `go-runewidth` / `foot` / `alacritty`, `☰` renders **2 cells** wide.
- In VTE (`ptyxis`, `gnome-terminal`), `☰` renders **1 cell** wide.

Currently `measure.RuneWidth` (`measure/measure.go:303-319`) falls through to width `1` for `U+2630` (no `spec/` override), and terminal probing (`measure/zwj.go`, `measure/vs16.go`) only probes ZWJ and VS16 emoji sequences. As a result, `loom` assumes `☰` is always 1 cell wide, matching VTE but misaligning by 1 cell in `foot`/`alacritty`.

## 2. Technical Specification / Findings
- Downstream `splitty` worked around this at attach/startup (`internal/app/menu_width.go`) by probing the terminal's actual cursor advance for `☰` via CSI 6 n (CPR) and setting `Cell.Width` to the probed width (`1` or `2`).
- In `loom`, evaluate whether `measure` should expose a generic/startup glyph-width probe (or extend `ProbeTerminal...` / `spec/`) for terminal-dependent ambiguous/EastAsian/Unicode-16-widened symbols such as `U+2630` (and related symbols/trigrams) so callers and `loom` widgets align correctly on both VTE and `foot`/`alacritty`.

## 3. Implementation & Verification Plan
- Audit `measure/measure.go`, `measure/vs16.go`, `measure/zwj.go`, and `spec/` width tables for `U+2630` and similar terminal-divergent symbols.
- Add probe or width-resolution support plus unit tests (mocked CPR advance of 1 vs 2 cells) and verify with `make test-q1`.

## Decision
Follow the existing `DetectZWJMode` (`measure/zwj.go`) and `DetectVS16RenderPath` (`measure/vs16.go`) pattern without changing any existing exported signatures:
- Add a startup probe in `measure/` (`DetectU2630Width(input, output *os.File, row int)`) that writes `☰` (`\u2630`) + `\x1b[6n` via `readProbeCursor`, stores the probed width (`1` or `2`, default `1` when unprobed/non-TTY/error) in an `atomic.Int32`, and never runs in `init()`.
- Support `LOOM_U2630_WIDTH` (`1` or `2`, matching `LOOM_ZWJ` in `DetectZWJMode`) so `DetectU2630Width` skips the CPR probe when pinned, and pin `LOOM_U2630_WIDTH=1` in `pinTerminalProbes` and `openPTYWithCookedState` so PTY tests do not block 200ms or consume test input.
- Wire `DetectU2630Width` into `pane_run.go` right next to `DetectZWJMode` and `DetectVS16RenderPath`.
- Check the probed `U+2630` atomic width in `measure.RuneWidth` before the default `return 1`.
- Add unit tests in `measure/` following `vs16_test.go` (mocked CPR cursor advance 1 vs 2 + `RuneWidth`/`ClusterWidth`/`StringWidth` assertions + `LOOM_U2630_WIDTH` override + `t.Cleanup` reset) and update `testdata/api/measure.txt`.

## Pre-Work / Required Refinements (M1)
`dev-512` wrote `measure/u2630.go`, `measure/u2630_test.go`, `measure/measure.go`, and `pane_run.go` cleanly, but did not commit because `/tmp/test-q1-512.log` failed on:
1. `TestPublicAPI/loom/measure`: `testdata/api/measure.txt` was not yet updated with `go test ./internal/apitest -run '^TestPublicAPI$' -update`.
2. PTY timeouts (`TestOverlayMousePaneHelpPTY`, `TestFramePTYMouseDragOutsidePane`, `TestPaneRunDecodesMultipleKeysFromOneRead`, `TestPaneRunDispatchesBracketedPaste`, `TestPaneDiscardsOversizedPasteUntilSplitTerminator` at 10m panic, `TestRegisteredExamplesPTYSmoke`): inspect `pane_pty_test.go` / `measure/zwj_unix.go` to find why adding `DetectU2630Width` in `pane_run.go` caused PTY tests to hang or miss input (e.g. pushing total startup probe delay from 400ms to 600ms so `readProbeCursor` consumes test input, or whether probing can skip/pipeline when CPR is unanswered). Fix the root cause, update `testdata/api/measure.txt`, re-run `make test-q1` to a log file until 0 failures, and commit.
