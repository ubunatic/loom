# 457 — Add bottom-left border slot (FooterLeft) to TextEntryFrame

**Status**: Open
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Feature
**Related**: #454

---

## 1. Problem & Motivation

`TextEntryFrame` (`text_entry_frame.go`) currently provides three border label slots:
- Top-left: `Title` (`SetTitle`)
- Top-right: `Hint` (`SetHint`)
- Bottom-right: `Footer` (`SetFooter`)

There is no bottom-left border slot. Callers such as `taia` (which wired `SetTitle`, `SetHint`, and `SetFooter` to configurable status templates in `taia#355` / PR #375) cannot place independent left and right status segments on the bottom border cleanly.

## 2. Technical Specification / Findings

- Extend `TextEntryFrame` in `text_entry_frame.go` with a bottom-left slot (e.g., `FooterLeft string`), symmetric with `Title` + `Hint` on the top border.
- Add a convenience setter on `TextEntry` (e.g., `SetFooterLeft(s string)`), matching `SetTitle`, `SetHint`, and `SetFooter`.
- Render `FooterLeft` in both `TextEntryFrameBox` and `TextEntryFrameSimple`:
  - `TextEntryFrameBox`: `╰─ footerLeft ─────── footer ─╯`
  - `TextEntryFrameSimple`: `── footerLeft ────── footer ──`
- Preserve existing behavior when `FooterLeft` is empty (plain border rule on the left).
- Use `LabelColor` for `FooterLeft` styling and handle narrow widths / truncation consistently with `Title` + `Hint`.

## 3. Implementation & Verification Plan

1. Add `FooterLeft` to `TextEntryFrame` and `SetFooterLeft` to `TextEntry` in `text_entry_frame.go`.
2. Update bottom border rendering for both `TextEntryFrameBox` and `TextEntryFrameSimple` to lay out `FooterLeft` (left) and `Footer` (right) with the same rule/truncation logic as the top border (`Title` + `Hint`).
3. Add unit tests covering `FooterLeft` alone, `Footer` alone, both set, narrow widths, and both frame styles (`TextEntryFrameBox` and `TextEntryFrameSimple`).
4. Run `make test-q1` to verify.
