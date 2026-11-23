# 461 — SearchBar: clip query, add caret navigation, and make cmdBar optional

**Status**: Open
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Bug
**Related**:

---

## 1. Problem & Motivation

Reported by `voxi` on `ubunatic.com/loom@v0.16.0`:

`SearchBar` (`searchbar.go:115-165, 203-231`) has three usability/rendering gaps:
1. **Unclipped query & controls overlap**: `Draw` clips `Placeholder` (`:143`) but writes `s.Query` unclipped (`:149`) and lets `s.Controls` overwrite long queries (`:152-160`).
2. **Mandatory `cmdBar`**: `NewSearchBar()` always enables `cmdBar` (`:`/`/` command mode) with no opt-out for literal `/` substring search.
3. **No caret navigation**: `ConsumeKey` only supports append + backspace (no `left`/`right`/`home`/`end` editing).

## 2. Technical Specification / Findings

- Clip/scroll `s.Query` in `SearchBar.Draw` to the available width between the prefix and `s.Controls` so long queries never overflow or collide with controls.
- Add an option or setter on `SearchBar` to disable `cmdBar` (`:`/`/` command mode) for callers that want literal `/` substring search.
- Add caret state and `left`/`right`/`home`/`end` (and mid-string insert/backspace/delete) in `SearchBar.ConsumeKey`.

## 3. Implementation & Verification Plan

1. Clip/scroll `s.Query` in `SearchBar.Draw` against the space remaining before `s.Controls`.
2. Add opt-out for `cmdBar` mode on `SearchBar`.
3. Add caret tracking and `left`/`right`/`home`/`end` editing in `SearchBar.ConsumeKey`.
4. Add unit tests covering long query clipping, controls non-overlap, disabled `cmdBar` with literal `/`, and caret navigation.
5. Run `make test-q1` to verify.
