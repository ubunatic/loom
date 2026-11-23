# 458 — Confirm: return Handled on navigation keys and clip Prompt in Draw

**Status**: Open
**Priority**: P2 (Medium)
**Severity**: Moderate
**Category**: Bug
**Related**:

---

## 1. Problem & Motivation

Reported by `voxi` after upgrading to `ubunatic.com/loom@v0.16.0` and adopting `Confirm` in `internal/sample/`:

1. **`Confirm.ConsumeKey` returns `Ignored()` on navigation** (`confirm.go:71-73, 88-91`):
   `left`/`right`/`h`/`l` flip `c.yes` and return `Ignored()` instead of `Handled()`. Any host or parent checking `res.Consumed` treats the key as unhandled.
2. **`Confirm.Draw` does not clip/wrap `Prompt` to `r.W`** (`confirm.go:48-54`):
   `cv.Write(r.X, r.Y, c.Prompt, Style{})` writes unclipped past `r.W` (overflows narrow panes), and when `r.H < 2`, `optY = r.Y` overwrites `Prompt` on row 0.

## 2. Technical Specification / Findings

- In `confirm.go`, `ConsumeKey` should return `Handled()` (not `Ignored()`) when `left`/`right`/`h`/`l` flips `c.yes`.
- In `confirm.go`, `Draw` should clip or wrap `c.Prompt` to `r.W` (using display width / runes) and handle `r.H < 2` without overwriting row 0's prompt text (e.g. only draw options when `r.H >= 2`, or place them cleanly if `r.H == 1`).
- Note: touches event routing (`EventResult`), so start implementation on `terra:med`, not `luna`.

## 3. Implementation & Verification Plan

1. Update `Confirm.ConsumeKey` in `confirm.go` to return `Handled()` on navigation keys.
2. Update `Confirm.Draw` in `confirm.go` to clip/wrap `Prompt` to `r.W` and guard `r.H < 2`.
3. Add unit tests for `Confirm.ConsumeKey` (`res.Consumed == true` on `left`/`right`/`h`/`l`) and `Confirm.Draw` (narrow `r.W` clipping, `r.H == 1` non-overlap).
4. Run `make test-q1` to verify.
