# 508 — Fix 4 container-test -race failures in clipboard and session screenshot tests

**Status**: Closed — Fixed in b0909a4a: clipboard helper timeout scaled by ptytest.RaceFactor; screenshot test fails the save via a removed cwd (works as root) and asserts on the raw stream after EOF. Host make test-q1: only the sandbox tmux tests fail (/tmp/tmux-1000). container-test not run here (no podman). Follow-up flake: 513.
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Bug
**Related**: 335

---

## 1. Problem & Motivation
Running `HTO=0 make container-test` (`podman`, 2 CPUs, `GOMAXPROCS=2`, `LOOM_CONTAINER_TEST=1`, running as `root` with `go test -race ./...`) passes `lint`, `spec`, `geometry`, `build`, and `install` (`1701 ms`, `98M`), but fails 4 tests across 2 packages:

- `ubunatic.com/loom`:
  - `TestSystemClipboardCopySendsArgvAndStdin` (1.00s): `Copy: loom.test: clipboard helper timed out`
  - `TestSystemClipboardPasteReadsSanitisedStdout` (1.01s): `Paste: loom.test: clipboard helper timed out`
  - `TestSystemClipboardSizeCap` (1.01s): `Paste() at the cap = 0 bytes, err loom.test: clipboard helper timed out; want 1024, nil`
- `ubunatic.com/loom/internal/session`:
  - `TestSessionFailedScreenshotReportedOnStderr` (20.14s): `timed out waiting for screen state` (blank screen)

## 2. Technical Specification / Findings
1. **Clipboard helper timeouts (`clipboard_system_test.go`, lines 152-209):**
   - Non-hang tests pass `time.Second` to `stubBackend`, which spawns `os.Executable()` (`loom.test` compiled with `-race`). Under `-race` on 2 CPUs, subprocess startup exceeds 1s (`TestSystemClipboardPasteTimeout` intentionally uses 50ms).
   - Fix direction: scale the non-hang helper timeout with `raceFactor` (or use a larger `-race` subprocess budget).
2. **Screenshot failure test running as root (`internal/session/session_pty_test.go`, lines 822-844):**
   - `TestSessionFailedScreenshotReportedOnStderr` uses `os.Chmod(dir, 0o555)` so screenshot creation fails, but inside the container `container-test` runs as `root` (`uid=0`), bypassing `0o555` directory permissions so screenshot creation succeeds and `"Error saving screenshot:"` is never printed.
   - Fix direction: trigger screenshot failure without relying on POSIX permission denial for `uid=0` (or run `container-test` as a non-root user / skip permission-only check when `os.Geteuid() == 0`).

## 3. Implementation & Verification Plan
- Update `clipboard_system_test.go` and `internal/session/session_pty_test.go` (or `Containerfile`) to resolve both causes.
- Verify with `HTO=0 make container-test` (all steps `lint`, `spec`, `geometry`, `build`, `install`, `test` exit 0) and `HTO=0 make test-q1`.
