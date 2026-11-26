# 502 — lint: fix 5 staticcheck diagnostics

**Status**: Closed — Fixed all 5 staticcheck diagnostics (SA6003, SA9003, SA1011) in f368058a; gokay check --all --json reports 0 staticcheck issues and 69/69 packages pass.
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Bug
**Related**:

---

## 1. Problem & Motivation
`gokay check --all --json` (`golangci-lint`) reports 5 `staticcheck` diagnostics (`SA6003`, `SA9003`, `SA1011`).

## 2. Technical Specification / Findings
- `ansieditor.go:263:4`: `SA6003`: should range over string, not `[]rune(string)`
- `examples/ansiedit/ansiedit/app.go:783:4`: `SA6003`: should range over string, not `[]rune(string)`
- `table_test.go:286:2`: `SA9003`: empty branch
- `terminal/terminal_test.go:64:2`: `SA9003`: empty branch
- `vt/vt_test.go:153:33`: `SA1011`: argument is not a valid UTF-8 encoded string

## 3. Implementation & Verification Plan
- Fix each of the 5 `staticcheck` diagnostics cleanly.
- Verify with `golangci-lint run` (or `gokay lint`) and `go test` on affected packages (`ubunatic.com/loom`, `ubunatic.com/loom/examples/ansiedit/ansiedit`, `ubunatic.com/loom/terminal`, `ubunatic.com/loom/vt`).
