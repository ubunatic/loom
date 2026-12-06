# 512 — measure: probe or handle terminal-dependent width for U+2630 and similar glyphs

**Status**: In Progress — developer dev-512 on haiku:high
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
- Add a startup probe in `measure/` (e.g. `DetectU2630Width(input, output *os.File, timeout time.Duration)` or `DetectGlyphWidths`) that writes `☰` (`\u2630`) + `\x1b[6n` via `readProbeCursor`, stores the probed width (`1` or `2`, default `1` when unprobed/non-TTY/error) in an `atomic.Int32` (with `Reset...` helper for tests), and never runs in `init()`.
- Wire the probe into `pane_run.go` right next to `DetectZWJMode` and `DetectVS16RenderPath`.
- Check the probed `U+2630` atomic width in `measure.RuneWidth` (and ensure `GraphemeWidth`/`StringWidth` honor it) before the default `return 1`.
- Add unit tests in `measure/` following `vs16_test.go` (mocked CPR cursor advance 1 vs 2 + `RuneWidth`/`StringWidth` assertions + `t.Cleanup` reset). If exported symbols are added to `measure`, update `testdata/api/` if an API snapshot test enforces it.
