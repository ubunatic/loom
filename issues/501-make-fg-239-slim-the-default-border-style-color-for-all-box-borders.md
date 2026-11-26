# 501 — Make FG 239 (slim) the default border style/color for all box borders

**Status**: Closed
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Enhancement
**Related**: 454, taia#423

---

## Goal

`/goal` Make `FG 239` (`loom.ColorIndex(239)`) a loom setting/option/style for all box borders (including `TextEntryFrame`, `BoxStyle`, and theme/spec defaults) and make it the default, and verify with `make test-q1`, or stop and report when blocked on a user decision or denied permission.

## 1. Problem & Motivation

Using SGR `Dim` (`Style{Dim: true}`) for borders dims the terminal's foreground color, which still renders too bright/heavy in many terminals (observed in `taia` live testing). Drawing borders with `FG 239` (`ColorIndex(239)`) makes `Sharp`, `Rounded`, `Double`, `ASCII`, and `TextEntryFrameSimple` borders appear visually slimmer.

## 2. Scope & Notes

- Check live code and `spec/defaults.yaml`, `spec/themes.yaml`, `box.go`, `theme.go`, and `text_entry_frame.go` before implementing.
- Provide a clear setting/option/style for box borders (e.g., `BorderColor` / `BoxStyle.Border` / theme `border_fg` default) and set `FG 239` (`ColorIndex(239)`) as the default for **box borders only**.
- Keep labels (`Title`, `Hint`, `Footer`, `TextEntryFrame.LabelColor`, `BoxStyle.Title`/`Footer`) on their existing style (`SGR 2` / `Style{Dim: true}` or theme default) so label text stays legible across backgrounds.
- Preserve explicit caller overrides (`BorderColor`, custom `BoxStyle`, theme overrides) and check existing visual/golden tests.
- Keep `docs/Upgrading.md` updated if any default visual/API contract changes for callers.
