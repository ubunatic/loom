# 490 — TestRecordReplaysToTheLastFrame/inline flakes under full-suite load (cols 99 vs 100)

**Status**: Open
**Priority**: P3 (Low)
**Severity**: Minor
**Category**: Bug
**Related**: 487, 465

---

## Problem
During the host's full `make test` for 465 M1 (2026-11-20, taia sandbox), the root package
failed once with `pane_record_test.go:568: replayed row 5 = "cols 99", want "cols 100"`
(`TestRecordReplaysToTheLastFrame/inline`). The same test passed 3/3 alone and the root
package passed 3/3 both at 465 M1 (`49ad82ea`) and at the pre-M1 commit `e2f8b4f9`. Likely a
resize/record ordering race in the 487 asciicast recorder or its test under CPU load.

## Goal
/goal Find the race behind the one-column-short replay and make the test deterministic
(condition waits, no sleeps; docs/TestTiers.md), with a repeated-run check
(`go test -count=50 -run TestRecordReplaysToTheLastFrame` under load, e.g. `-cpu 1,4` with a
parallel busy package). Stop and report when blocked on a user decision or denied permission;
on a loop or no progress, clear the goal and write a failure report here.
