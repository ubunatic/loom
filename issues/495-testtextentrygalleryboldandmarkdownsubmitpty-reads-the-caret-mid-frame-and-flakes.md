# 495 — TestTextEntryGalleryBoldAndMarkdownSubmitPTY reads the caret mid-frame and flakes

**Status**: Open
**Priority**: P3 (Low)
**Severity**: Minor
**Category**: Bug
**Related**: 490, 491, 444

---

## 1. Problem & Motivation
`cmd/loom` `TestTextEntryGalleryBoldAndMarkdownSubmitPTY` fails now and then with
`formatting moved selected caret from (60,22) to (82,0)`. Host runs on 2026-11-21 in the taia
sandbox: origin/main 1 of 20, branch feat/494-489-493 0 of 20 and 1 of 3 under full-suite load.
A flaky test hides real caret regressions.

## 2. Technical Specification / Findings
- The test waits for the bold+reverse `D` cell, then reads `gallery.Cursor()`. (82,0) looks
  like the VT cursor while a frame is still being painted (row 0 after a home/positioning
  sequence), so the wait condition can be true before the frame ends and the caret is placed.
- Unknown: whether the frame write ends with the caret move in one chunk; whether ptytest can
  wait for "frame complete" (e.g. synchronized-output end `ESC[?2026l`) instead of a cell.

## 3. Implementation & Verification Plan
/goal The test passes 50 of 50 runs under load without sleeps (docs/TestTiers.md); stop and
report when the fix needs a ptytest API change the owner should decide; on no progress, clear
the goal and write a failure report.

- Wait for the caret to settle (cursor equals the pre-format position, or a frame-end marker)
  before asserting, or add a ptytest helper that waits for the end of a synchronized update.
