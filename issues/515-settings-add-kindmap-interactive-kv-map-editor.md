# 515 — Settings: add KindMap interactive KV-map editor

**Status**: Done
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Feature
**Related**: `../settings` (`type: map` / `[aliases]` in `shell.toml`)

---

## 1. Problem & Motivation
Dependent project `../settings` uses `loom.Settings` inside an inline `Pane` (`InlineOnly = true`, `MaxCols = 0`) and added `type: map` (starting with shared cross-shell `[aliases]` in `shell.toml`). Currently `loom.Settings` only supports `KindBool`, `KindString`, `KindChoice`, and `KindNumber`, forcing callers to skip map settings in the TUI.

## 2. Technical Specification / Findings
- Add `KindMap` to `SettingKind` and `Map *map[string]string` to `Setting`.
- Summary row in `Settings` renders entry count + deterministic sorted preview (e.g. `(empty)` or `2 entries: gs=git status, ll=ls -la`).
- Pressing `Enter` / `right` on a `KindMap` row opens an inline KV-map editor sub-view (`Settings.Editing()` returns `true` while open so host shortcuts like `s` save-and-quit do not intercept typing or sub-view navigation):
  - Deterministic sorted key order (`slices.Sort`).
  - `up` / `down` navigate entries and `[+ Add entry]`; `left` / `right` switch between Key and Value columns on an entry.
  - `enter` on Key or Value opens inline `TextInput` (`enter` commits, `esc` cancels and restores prior text). Renaming a key deletes the old key and writes the new key; empty key edit is rejected/restored.
  - `a` / `+` (or `enter` on `[+ Add entry]`) starts adding a new entry: Key input -> `enter` (non-empty) -> Value input -> `enter` commits; `esc` cancels at either step.
  - `d` / `delete` deletes the selected entry from `*Map`.
  - `esc` (when not in a `TextInput`) returns cleanly to the main `Settings` list (`Editing()` returns `false`, `ConsumeKey` returns `Handled()`).
- Mutations update `*Setting.Map` directly so callers (`../settings/tui/editor.go`) can diff initial vs final map entries and persist via `SetMap`/`UnsetMap` on explicit `s` save.
- Display-width safe alignment via `StringWidth`, `Canvas.Write`, and `TextInput.Draw`; no external dependencies; Tab is not consumed (per `docs/Widgets.md` Tab policy).

## 3. Implementation & Verification Plan
- Implement `KindMap` in `settings.go` (and helper if needed in `settings_map.go` or `settings.go`).
- Add unit tests in `settings_map_test.go` covering summary rendering, open/close (`Esc`), add/edit/rename/delete, cancel, empty/unicode/wide-char keys and values, `Editing()` state, `ContentHeight()`, and viewport scrolling.
- Update `testdata/api/loom.txt` via `go test ./internal/apitest -update`.
- Run `make test-q1`, `make lint`, and `make install` (all passed: `go test -p 2 ./...`, `make lint`, `make install` green).
