# 491 — TestSessionPrefixDetachRestoresCookedTerminal times out in the taia sandbox

**Status**: Open
**Priority**: P3 (Low)
**Severity**: Minor
**Category**: Bug
**Related**: 383, 490

---

## 1. Problem & Motivation
`internal/session` `TestSessionPrefixDetachRestoresCookedTerminal` fails after its ~5 s wait
in most runs inside the taia sandbox. Host runs on 2026-11-21: branch `sprint/464-468`
1 of 3 runs failed; pre-sprint base 10cb5ad5 failed 5 of 6 runs
(`go test -count=1 -run 'TestSessionPrefixDetachRestoresCookedTerminal$' ./internal/session`).
So 464/468 did not cause it. A test that fails this often hides real session regressions.

## 2. Technical Specification / Findings
- It joins the known sandbox-only `internal/session` failures (socket path length,
  wait-for-attach), but those fail every run, while this one is intermittent.
- Unknown: whether it also flakes outside taia (owner's plain terminal), and which wait times
  out (detach prefix delivery vs cooked-mode restore check).

## 3. Implementation & Verification Plan
/goal The detach test passes 20 of 20 runs under taia and outside it, without sleeps
(docs/TestTiers.md: raceFactor budgets); stop and report when the cause lies in the sandbox
itself (then skip with a sandbox probe and file a taia report), or on no progress (clear the
goal and write a failure report).

- Reproduce outside taia first; log which wait expires.
