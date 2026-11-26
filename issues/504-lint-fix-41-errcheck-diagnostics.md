# 504 — lint: fix 41 errcheck diagnostics

**Status**: Open
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Bug
**Related**:

---

## 1. Problem & Motivation
`gokay check --all --json` (`golangci-lint`) reports 41 `errcheck` diagnostics where returned errors from `Close`, `Write`, `WriteString`, `Unsetenv`, `Mkdir`, `WriteFile`, `Kill`, or channel/func calls are ignored.

## 2. Technical Specification / Findings
Affected files (41 diagnostics):
- `asciicast/writer_test.go:168,306,314` (`w.Close`)
- `canvas.go:587` (`sink.WriteString` — note: inline comment had `// move to row //nolint:errcheck` which did not suppress `errcheck`)
- `cmd/loom/session_test.go:62` (`os.Unsetenv`)
- `driver_completion_test.go:132` (`<-runDone` returns error)
- `examples/loomoji/loomoji_107_pty_test.go:450` (`terminal.Write`)
- `examples/monitor/monitor/monitor.go:36` (`document.Close`)
- `examples/monitor/monitor/state_test.go:102` (`document.Close`)
- `examples/textedit/textedit/textedit_test.go:211,212,236` (`os.WriteFile`, `os.Mkdir`)
- `examples/treemap/treemap/treemap.go:106` (`screen.Close`)
- `internal/ptytest/view/relay_test.go:111` (`unix.Kill`)
- `internal/session/client.go:42` (`conn.Close`)
- `internal/session/control.go:102` (`conn.Close`)
- `internal/session/ipc.go:120,125,169` (`listener.Close`, `conn.Close`)
- `internal/session/ipc_test.go:169,201,271,274` (`listener*.Close`)
- `internal/session/server_test.go:39,70,95,244` (`client*.Close`)
- `pane_pty_test.go:433,992` (unchecked error return)
- `render_test.go:22,25,44` (`vt.Write`)
- `text_entry_paste_test.go:73,91` (`terminal.Write`)
- `vt/split_every_byte_test.go:23,28,29,42` (`whole.Write`, `v.Write`)
- `vt/vt_fuzz_test.go:21,38,39` (`term1.Write`, `term2.Write`)

## 3. Implementation & Verification Plan
- Check returned errors in tests (`if err := ...; err != nil { t.Fatal(err) }` or `t.Helper()`), and handle or explicitly ignore best-effort cleanup `Close()` calls (`_ = ...`) where appropriate.
- Verify with `golangci-lint run` (0 `errcheck` diagnostics) and `go test` on affected packages.

## 4. Progress Notes
- Fixed all 41 baseline `errcheck` diagnostics plus 13 additional `errcheck`s across 26 files (`asciicast/writer_test.go`, `canvas.go`, `cmd/loom/session_test.go`, `driver_completion_test.go`, `examples/loomoji/loomoji_107_pty_test.go`, `examples/monitor/monitor/*`, `examples/textedit/textedit/textedit_test.go`, `examples/treemap/treemap/treemap.go`, `examples/ansiviewer/ansiviewer/record.go`, `internal/ptytest/view/relay_test.go`, `internal/session/*`, `loomtest/*`, `pane_pty_test.go`, `render_test.go`, `text_entry_paste_test.go`, `vt/*`).
- Remaining work: `golangci-lint run --max-same-issues=0 --max-issues-per-linter=0 --enable-only=errcheck ./...` still reports 165 `errcheck` diagnostics across untouched files (`cmd/loom-probe/*`, `cmd/loom/diff.go`, `vt/vt_modes_test.go`, `vt/vt_test.go`, `pane_terminal.go`, `scripts/canary095/*`, etc.).
