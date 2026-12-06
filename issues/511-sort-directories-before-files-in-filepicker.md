# 511 — Sort directories before files in FilePicker

**Status**: Closed — Sorted FilePicker entries with parent (..) first, then directories, then files/symlinks, each group sorted by byte-wise name; verified with TestFilePickerListsParentDirectoriesThenFiles, make test-q1, and rev-511 review (commit 81d3b03f)
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Enhancement
**Related**: 510

---

## 1. Problem & Motivation
`FilePicker` currently interleaves directories and regular files alphabetically in its list, making directory navigation harder in folders with many files. Directories should be listed before files (after `..` when present), sorted alphabetically within each group.

## 2. Technical Specification / Findings
- `fs.go:61-76`: `ReadDirectory` reads entries via `os.ReadDir(absPath)` (which sorts purely by filename), optionally prepends `..` (`IsParent: true`), and appends all entries in `os.ReadDir` order.
- `filepicker.go:121-148`: `FilePicker.open` iterates `dir.Entries` directly without grouping `FileKindDirectory` entries before non-directory entries.

## 3. Implementation & Verification Plan
1. Sort entries so parent `..` (when present) comes first, followed by directories (`FileKindDirectory`) in alphabetical order, followed by non-directory entries in alphabetical order (either in `FilePicker.open` or via `DirectoryOptions` / `ReadDirectory` without breaking existing `ReadDirectory` callers/tests).
2. Add/update unit tests verifying `FilePicker` lists `..`, then directories sorted alphabetically, then files sorted alphabetically.

/goal Sort `FilePicker` entries so `..` comes first, followed by directories sorted by name, then files sorted by name. Exit when `make lint` and `make test-q1` pass with tests verifying directory-first ordering in `FilePicker` (and stop/report if blocked on an API/behavioural ambiguity).

**How you are graded**:
- `FilePicker` displays `..` (if present), then all directories in name order, then all non-directory entries in name order, while preserving existing filtering (`Patterns`, `FilePickerDirectories`) and initial selection behaviour.
- `make lint` and `make test-q1` pass with deterministic tests.

## Decision
- **Scope & ordering**: sort in `FilePicker.open` (leaving `ReadDirectory` and `examples/filebrowser` unchanged) with rank `..` (`IsParent`) < `FileKindDirectory` < other entries, using `cmp.Compare` on raw `Name` (matching `os.ReadDir` byte order) and keeping `FileKindSymlink` with non-directory entries (since `ReadDirectory` does not follow symlinks). No `docs/Upgrading.md` row needed (UX sort-order improvement, no API contract break).
