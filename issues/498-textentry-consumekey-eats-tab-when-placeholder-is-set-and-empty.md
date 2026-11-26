# 498 — TextEntry.ConsumeKey eats Tab when Placeholder is set and empty

**Status**: Open
**Priority**: P2 (Medium)
**Severity**: Moderate
**Category**: Bug
**Related**:

---

## 1. Problem & Motivation

Reported by `voxi` on `ubunatic.com/loom@v0.16.0`:

`TextEntry.ConsumeKey` (`text_entry.go:468-470`) consumes `Tab` when `Placeholder` is set and the entry is empty:
```go
if (name == "tab" || name == "end" || name == "ctrl-e") && e.caret == 0 && e.anchor == 0 && e.AcceptPlaceholder() {
    return Consumed()
}
```
This conflicts with `TextEntry`'s own doc comment ("Tab ... reach the host") and with the loom Tab policy (`docs/Widgets.md`: Tab belongs to containers for focus moves), breaking Tab field-switching in multi-field forms unless the host intercepts Tab first.

## 2. Technical Specification / Findings

- Remove `"tab"` from the placeholder-accept shortcut in `TextEntry.ConsumeKey` (`text_entry.go:468-470`) so `Tab` is left unconsumed for container focus navigation, while keeping `end` / `ctrl-e` (or an explicit opt-in if needed) for accepting the placeholder.
- Note: touches event routing (Tab / `EventResult`), so start implementation on `terra:med`, not `luna`.

## 3. Implementation & Verification Plan

1. Update `TextEntry.ConsumeKey` in `text_entry.go` so `Tab` is not consumed for placeholder acceptance.
2. Add/update unit tests verifying `Tab` returns unconsumed even when `Placeholder` is set and the entry is empty, while `end`/`ctrl-e` still accept the placeholder.
3. Run `make test-q1` to verify.
