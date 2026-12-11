# 514 — Split session_pty_test.go and scale remaining PTY waits by RaceFactor

**Status**: Draft
**Priority**: P3 (Low)
**Severity**: Minor
**Category**: Chore
**Related**: 508, 513

---

## 1. Problem & Motivation
After 513, `internal/session/session_pty_test.go` is about 1965 lines, above
the 1500-line lint limit. Many `session.Wait(time.Second * 5)` calls still
omit `ptytest.RaceFactor`, so they can time out under `-race` in slow
containers, which is the same kind of flake as 508 and 513.

## 2. Technical Specification / Findings
- Split the file by theme (I/O pass-through, prefix hotkeys, screenshots,
  terminal queries/replies) into sibling `_pty_test.go` files.
- Scale every fixed PTY bound by `ptytest.RaceFactor`.
- `runSessionCore` takes 8 parameters (limit 6); this is out of scope here,
  so note it only.

## 3. Implementation & Verification Plan
Move the tests without changing their logic. Verify with `make lint`,
`make test-q1` and `make container-test`.
