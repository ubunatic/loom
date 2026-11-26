# 506 — session: TestServeSessionInteractiveShellClose and TestSessionDetachPrefixDAndReattach flake under full-suite load

**Status**: Open
**Priority**: P3 (Low)
**Severity**: Minor
**Category**: Bug
**Related**: #495

---

## 1. Problem & Motivation
During `gokay check --all --json` (full parallel suite across 69 packages), two PTY tests in `ubunatic.com/loom/internal/session` failed, while both pass immediately when `ubunatic.com/loom/internal/session` is run in isolation (`0.379s`).

## 2. Technical Specification / Findings
1. `internal/session/server_signal_test.go:101` (`TestServeSessionInteractiveShellClose`):
   - `timed out waiting for screen state` after printing `INTERACTIVE_READY` and `SHELL_PID:491710` (5.06s).
2. `internal/session/session_pty_test.go:167` (`TestSessionDetachPrefixDAndReattach`):
   - `reattach did not repaint retained screen and tabs:` screen only showed `BASE_SCREEN` / `DETACHED_OUTPUT` without the tab bar (0.07s).
3. `internal/session/session_pty_test.go:870` (`TestSessionStderrCleanLineStart`):
   - `timed out waiting for screen state` under `make test-q1` parallel suite load (5.05s).

## 3. Implementation & Verification Plan
- Investigate why both tests race/time out under full-suite CPU contention (`server_signal_test.go` and `session_pty_test.go`).
- Ensure `PollUntil` / `raceFactor` budgets and synchronization wait for the expected screen repaint before asserting.
- Verify both tests pass under `gokay check --all --json` and `HTO=0 make test-q1`.
