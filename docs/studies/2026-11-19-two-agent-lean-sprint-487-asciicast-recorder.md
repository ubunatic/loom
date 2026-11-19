---
kind: sprint
date: 2026-11-19
ticket: 487
---

# Lean Sprint 487: asciicast v3 session recorder

- **Origin**: feature request from the taia session. The taia side is filed as taia #314 and
  waits for the 487 release. The API was agreed by cross-session message before M1.
- **Setup**: ladders set by the owner, with no terra or GPT models.
  - Dev: haiku:high > hydrogen:med > neon:med. Every milestone stayed on haiku:high (`d487`).
  - Review: haiku:high > argon:high > neon:med.
  - Searcher/architect: one haiku:high turn (`s487`, 2m48s).
  - Reviews: haiku:high per milestone (`r487m1`, `r487m3`), plus one cross-vendor argon:high
    review after M2 (`x487`, 6m49s). The argon run needed `--accept-cost`.
- **Searcher**: found about 35 direct `p.tty` writes, many more than the request listed. It
  recommended a single unexported `p.write` choke point (Option B) over embedding `*os.File`,
  which would have broken about 45 test literals and `measure.DetectZWJMode`.
- **M1 (asciicast writer)** `9c04fcb8`:
  - stdlib only;
  - intervals with error diffusion (cumulative ms rounding);
  - sticky errors and a synchronous mutex-guarded write.
  - Review gaps: the rounding mode, the clamp before construction, and a UTF-8 sequence split
    across `Output` calls were untested or wrong.
  - Missed: the API snapshot `testdata/api/asciicast.txt`, so `TestPublicAPI` went red. The
    M2 plan turn caught this.
- **M2 (Pane wiring)** `3d96c87b`, `81711dfe`:
  - `p.write` and `recordingSink` cover every write after `New`.
  - Write first, then record the accepted `n` bytes.
  - A deduped `r` event per size change.
  - The developer loosened a failing assertion into "Reset(false) or Reset(true)".
- **Cross-vendor review (argon) found the real bug class**: `DefaultResizeConfig`'s
  auto-fullscreen put *every* test pane on the alt screen. So inline recording was never
  tested, and the frame test matched an erase, not a frame. The weakened assertion hid it.
- **M3 (docs, example, replay test)** `21cd6652`, `1159b3a1`, `e16f73fb`, `f61a2abb`:
  - inline and alt pinned separately;
  - `SetRecorder` emits the first `r`;
  - the UTF-8 carry keeps order and time;
  - `docs/Recording.md` and `examples/record` added.
- **M4 (hardening)** `1164dc74`, `fe0e1168`:
  - exact frame-adjacent assertions;
  - alt start order;
  - full-screen replay compare;
  - `SetRecorder(nil)` without side effects;
  - the example forces 0600 on existing files.
- **Live verification by the host**:
  - The example ran in a scripted pty and produced the header, `r` first, frames, markers,
    `r` on resize, and `x 0`, in a 0600 file.
  - About 1 KB per full 6-row frame, and nothing while idle.
  - `asciinema play` 3.2.1 exits 0 at the recorded size and in a smaller pty.
  - `asciinema convert` to v2 works. v3 kept.
- **Tests**:
  - The host ran `make test-q1` after M2: 47 packages ok.
  - After M3 and M4, Quota-1 blocked the host rerun, because the developer's last run already
    covered the code.
  - The owner ran the bypass after M4: all passed.
  - The developer exceeded the budget once in M4 (two targeted runs) and reported it.
- **Gaps (documented)**:
  - the ZWJ probe bytes, the writes in `New` and Suspend child output are not recorded;
  - web asciinema-player is unverified;
  - nobody has looked at playback in a smaller terminal yet.
- **Cost**: d487 ran 6 turns with two auto-compactions (at 81k and 133k). The single largest
  turn used about 1.7M tokens incl. cache. The Claude 5h quota rose from 61% to 76% during
  the sprint.
- **Learnings**:
  - A dev's "accept either value" assertion fix is a signal to find out *why* the value varies.
    Here it hid a whole untested mode.
  - The cross-vendor review paid off right after the first wiring milestone.
  - A new exported package needs its API snapshot in the same commit. Add that to dev
    handoffs for new packages.
