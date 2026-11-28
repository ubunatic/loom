# 095 — Add human-observable PTY test view mode and feedback flow

**Status**: Open
**Priority**: P1
**Severity**: Major
**Category**: Enhancement
**Related**: Issues 088–094, 437

---

## Problem & Motivation

PTY tests prove terminal behavior, but a fully automated run is difficult for a
human to observe and assess. Test runs need a deliberate, human-speed viewing
mode with an explicit handoff between scenarios and a low-friction way to turn
observations into tracker drafts.

## Scope

- Add a PTY test view mode that renders the tested TUI at regular human speed,
  making each interaction observable.
- Between tests, pause and let the observer enter feedback or confirm starting
  the next test. Keep the test sequence and current result visible.
- When feedback is entered, automatically create a draft via `harnez issue new`
  using the raw comments as the draft body and a proposed short, generic title.
- Let the user accept, edit, or cancel the proposed title and draft. When the
  user chooses to write feedback or change the title, support opening `$EDITOR`
  with familiar git-style behavior before filing.
- Preserve a non-interactive/automated mode for CI and unattended regression
  runs, with no observer prompts.

Define interruption, timeout, empty-feedback, cancellation, and failed-test
behavior, and ensure raw observer comments are not lost.

Milestone 1 is split into three independently buildable and unit-testable parts
in `internal/ptytest/view/` (frame renderer, relay loop, observer attach/restore);
the split and the canary findings live in issue 437.

## Goal

/goal: Make PTY test suites human-observable at normal interaction speed, pause
between scenarios for confirmation or feedback, and turn observer feedback into
editable Harnez issue drafts without weakening unattended test execution.

## Verification

Add PTY-level coverage for view-mode pacing, visible test boundaries,
continue/feedback prompts, title editing, `$EDITOR` integration, draft creation,
cancellation, and non-interactive mode. Run a representative Loom TUI suite in
view mode and verify a human can follow each scenario and file feedback safely.

## Jules runs

| kind | session | Jules ID | PR | state |
| --- | --- | --- | --- | --- |
| audit | jules-audit-095 | 5fc48c55-c7c0-4162-bfcd-309b86805cac | GH #61 | kept: still valid, refs 2/2 hold |
| audit | jules-audit-095 | 10208070626976793659 | GH #99 | kept: still valid, 1/1 ref holds, absence searches repeated (2026-11-05) |

## Progress (2026-11-28)

Milestone 1 (`internal/ptytest/view/`: frame renderer, relay loop, observer
attach/restore) is present: b8007fa1, fixes 046638cd, 4c35c139, 43c5f13a. Unit tests
pass, also under `-race` (checked 2026-11-28). Open M1 gaps are listed in issue 437.
Still to do: the `ptytest.Session` integration (M2), pacing, test-boundary and
continue/feedback prompts, `harnez issue new` drafts, title editing, `$EDITOR`
handling, non-interactive mode, and a live human check. These need a real TTY and a
human observer. Status stays Open.
