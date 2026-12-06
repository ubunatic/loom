---
title: "Two-Agent Lean Sprint: RichTextEdit Wheel, Choice/FilePicker Wheel, and FilePicker Directory Sorting"
date: 2026-12-07
kind: sprint
issues: [509, 510, 511]
---

# Two-Agent Lean Sprint: Issues #509, #510, #511

Executed three consecutive lean sprints on `main` using `claude:haiku:high` developers (`dev-509-2`, `dev-510`, `dev-511`) and one-shot `claude:haiku:low` diff reviewers (`rev-509`, `rev-510`, `rev-511`), all dispatched asynchronously via `taia` `background_task` (`HTO=0 harnez agent ...`).

## Summary of Tickets

| Issue | Title | Developer Commit | Review | Close Commit | Verification |
| --- | --- | --- | --- | --- | --- |
| #509 | RichTextEdit mouse-wheel scrolling snaps back to cursor | `5bef7b75` (`dev-509-2`) | `rev-509`: no blocking findings | `836b0561` | `TestRichTextEditWheel*` (0.014s), `make test-q1` ok, `make install` |
| #510 | FilePicker/Choice mouse-wheel moves selection items instead of viewport | `fe2a2152` (`dev-510`) | `rev-510`: no blocking/important findings | `593ed722` | `make test-q1` (49 packages ok), `make install` |
| #511 | Sort directories before files in FilePicker | `81d3b03f` (`dev-511`) | `rev-511`: no blocking/important findings | `825bb82d` | `make test-q1` (49 packages ok), `make install` |

## Searcher Decisions & Milestones

- **Issue #509 (`RichTextEdit` wheel snap-back)**: Skipped separate Searcher because exact file/symbol context was already anchored in the issue (`richtextedit.go`). `dev-509-2` detached wheel scrolling from caret snapping (`ensureCursorVisible` on cursor-moving input vs. wheel scroll) and removed a dead duplicate switch branch.
- **Issue #510 (`Choice` / `FilePicker` wheel viewport scrolling)**: Skipped separate Searcher (`choice.go` / `choice_test.go` / `filepicker_test.go`). `dev-510` updated `Choice.wheelScroll` to scroll the viewport (`Choice` viewport offset) rather than mutating selection index, updated tests and `testdata/api/loom.txt`.
- **Issue #511 (`FilePicker` directory-first sorting)**: Skipped separate Searcher (`filepicker.go` / `filepicker_test.go`). `dev-511` added `slices.SortStableFunc(dir.Entries, compareFilePickerEntries)` in `FilePicker.open` with rank `IsParent` (0) < `FileKindDirectory` (1) < other entries (2) and byte-wise `cmp.Compare(a.Name, b.Name)`, preserving `ListDirectory` and `Choice` untouched.

## Efficiency & Process Notes

- **Model routing**: Using `haiku:high` for scoped single-milestone developers and `haiku:low` for one-shot diff reviewers kept latency low (~1–2 min per turn) with zero blocking defects on review.
- **Resilience**: Server restarts interrupted two background `harnez agent` waits (`dev-511` and `rev-511`); `harnez agent resume` / `harnez agent wait` via `taia` `background_task` recovered cleanly without duplicating work or leaving zombie processes.
- **Cleanup**: All `harnez` agent sessions were rated `5/5` and deleted (`harnez agent list` empty for this session).
