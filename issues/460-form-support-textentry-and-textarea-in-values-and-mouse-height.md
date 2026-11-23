# 460 — Form: support TextEntry and TextArea in values and mouse height

**Status**: Open
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Feature
**Related**: #169

---

## 1. Problem & Motivation

Reported by `voxi` on `ubunatic.com/loom@v0.16.0`:

`Form` (`form.go:198-219, 335`) does not fully support `*TextEntry` or `*TextArea` fields:
1. `formValue` checks `interface{ Value() string }`, but `Form.values()` only type-switches on `*TextInput`, `*NumberInput`, `*Toggle`, and `*Choice` — dropping `*TextEntry` / `*TextArea` from `OnSubmit` maps.
2. `Form.ConsumeMouse` checks `ContentHeighter` (`ContentHeight()`), which `TextEntry` does not implement (it only provides `Measure` / `Heights`), causing mouse hit-testing / height calculation gaps for multi-line `TextEntry` fields in forms.

## 2. Technical Specification / Findings

- Update `Form.values()` in `form.go` to include `*TextEntry` and `*TextArea` (or any field implementing `interface{ Value() string }`, consistent with `formValue`).
- Ensure `Form.ConsumeMouse` (and layout/height calculation) accounts for `*TextEntry` height — either by implementing `ContentHeight()` on `TextEntry` or by supporting `Measure` in `Form`.

## 3. Implementation & Verification Plan

1. Update `Form.values()` in `form.go` to collect values from `*TextEntry` and `*TextArea`.
2. Ensure `TextEntry` height is properly measured in `Form.ConsumeMouse` and layout.
3. Add unit tests for `Form` containing `*TextEntry` and `*TextArea` (submit map values and mouse hit-testing).
4. Run `make test-q1` to verify.
