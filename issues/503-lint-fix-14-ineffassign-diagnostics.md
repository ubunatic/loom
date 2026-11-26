# 503 — lint: fix 14 ineffassign diagnostics

**Status**: Closed — Fixed all 14 ineffassign diagnostics across 11 files in b510f78f; gokay check --all --json reports 0 ineffassign issues and 69/69 packages pass.
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Bug
**Related**:

---

## 1. Problem & Motivation
`gokay check --all --json` (`golangci-lint`) reports 14 `ineffassign` diagnostics across production and test files.

## 2. Technical Specification / Findings
- `clipboard_system_test.go:195:11`: ineffectual assignment to `record`
- `cmd/loom-demo/main_test.go:70:3`: ineffectual assignment to `initialIdx`
- `internal/editor/edit_287_test.go:354:2`: ineffectual assignment to `c`
- `pane_run.go:578:6`: ineffectual assignment to `pending`
- `pane_run.go:579:6`: ineffectual assignment to `pendingC`
- `pane_run.go:594:6`: ineffectual assignment to `pending`
- `pane_run.go:595:6`: ineffectual assignment to `pendingC`
- `pane_screen.go:20:3`: ineffectual assignment to `cols`
- `parse_ansi_evidence_test.go:140:2`: ineffectual assignment to `x`
- `richtextedit_submenu_test.go:369:10`: ineffectual assignment to `selectionFrom`
- `richtextedit_test.go:1136:2`: ineffectual assignment to `before`
- `split.go:140:3`: ineffectual assignment to `key`
- `text_entry.go:417:4`: ineffectual assignment to `x`
- `view.go:220:3`: ineffectual assignment to `key`

## 3. Implementation & Verification Plan
- Remove or use each ineffectual assignment appropriately (ensuring no unintended behavioral change).
- Verify with `golangci-lint run` (no `ineffassign` diagnostics) and `go test` on affected packages.
