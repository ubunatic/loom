---
title: "Two-Agent Lean Sprint: U+2630 Startup Width Probe (#512)"
date: 2026-12-07
kind: sprint
issues: [512]
---

# Two-Agent Lean Sprint: Issue #512

Executed a lean sprint for issue `#512` (`measure: probe or handle terminal-dependent width for U+2630 and similar glyphs`) with bounded Searcher `search-512` (`claude:haiku:low`), lean Developer `dev-512` (`claude:haiku:high`), and host diff/test review (`--model lean` dev, host review per user request).

## Searcher Findings (`search-512`)

- `measure.RuneWidth` (`measure/measure.go:303-319`) returned `1` for `U+2630` (`☰`) because `0x2630` falls below wide ranges (`0x2e80`) and `spec/emoji.yaml` had no override.
- `DetectZWJMode` (`measure/zwj.go`) and `DetectVS16RenderPath` (`measure/vs16.go`) probe at startup in `pane_run.go:186-187` via `readProbeCursor` (200 ms timeout) and store results in package-level atomics without running in `init()`.
- `GraphemeWidth` does not exist; `ClusterWidth`, `StringWidthNew`, and `StringWidthOld` all route through `RuneWidth`.

## Developer Milestones & Commits (`dev-512`)

- **Plan turn (read-only)**: Verified `RuneWidth`/`ClusterWidth`/`StringWidth` call paths, designed `DetectU2630Width(input, output *os.File, row int)` + `probeU2630Advance` + `u2630WidthFromAdvance`, and planned `measure/u2630_test.go`.
- **M1 pre-work & Option 1 decision (`7fe4942d`, `f69eee3a`)**: Unmocked PTY tests (`openPTY`, `openPTYWithCookedState`, and `internal/ptytest/session.go`) pin `LOOM_ZWJ` and `LOOM_RENDER_PATH` so tests don't block 200 ms on unanswered DSR probes. Approved `LOOM_U2630_WIDTH=1|2` env pin matching `LOOM_ZWJ`.
- **Commit `7b0aba2f`**: `feat(measure): probe U+2630 cell width at startup`:
  - Added `measure/u2630.go` (`DetectU2630Width`, `LOOM_U2630_WIDTH`, atomic `probedU2630Width`, 200 ms CPR probe via `readProbeCursor`).
  - Hooked `probedU2630()` into `measure.RuneWidth` (`measure/measure.go`) and `DetectU2630Width` into `pane_run.go`.
  - Pinned `LOOM_U2630_WIDTH=1` in `pane_pty_test.go` and `internal/ptytest/session.go`.
  - Added `measure/u2630_test.go` (7 unit tests covering mocked 1/2-cell CPR advances, error/out-of-range fallback, `StringWidth`/`ClusterWidth`/`RuneWidth`, `LOOM_FAST_MEASURE` parity, non-TTY nil files, and `LOOM_U2630_WIDTH` env pin).
  - Updated `testdata/api/measure.txt`.

## Verification & Close (`5e5c7b58`)

- Host `HTO=0 make test-q1`: `ubunatic.com/loom` (`13.417s`), `measure` (`0.128s`), `internal/apitest` (`0.804s`), `internal/examplesreg` (`6.138s`), `internal/ptytest` (`0.035s`), `internal/specdefaults` (`1.246s`), `media` (`0.249s`) all `ok`. One unrelated pre-existing `internal/session` screenshot flake (`TestSessionFailedScreenshotReportedOnStderr`, tracked under `#508`) failed once under `-p 2 ./...` and passed standalone in `0.373s`.
- `make install` succeeded; `dev-512` and `search-512` rated `5/5` and deleted; issue `#512` closed (`5e5c7b58`).
