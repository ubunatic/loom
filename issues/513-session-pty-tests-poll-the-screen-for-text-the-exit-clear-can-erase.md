# 513 — Session PTY tests poll the screen for text the exit clear can erase

**Status**: Closed — Converted 10 session PTY tests to wait for EOF and assert on Raw(), so the exit clear can no longer erase checked text (e69f54a5). Host test-q1 and container-test green.
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Bug
**Related**: 508

---

## 1. Problem & Motivation
`loom session` writes `\x1b[H\x1b[J` on exit, which clears the screen. Tests that
`WaitFor` text printed shortly before exit poll the rendered screen and can miss
it under `-race`, then fail with a blank screen after the timeout.

`make container-test` (root, 2 CPUs, -race) fails both reliably after 508: 20 s timeout, blank screen. dev-508 also saw `TestSessionPassThroughIO` and `TestSessionStderrCleanLineStart`
in `internal/session/session_pty_test.go` flake this way in one `go test -race
./internal/session` run (they passed in the run before).

## 2. Fix
Use the pattern from 508's `TestSessionFailedScreenshotReportedOnStderr`: wait
for EOF with `session.Wait(... * ptytest.RaceFactor)`, then assert on
`session.Raw()`. Audit the other session PTY tests for the same shape.

## 3. Verify
`go test -race -count=3 ./internal/session` passes; then `make test-q1`.
