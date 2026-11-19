# 487 — Pane records its terminal output as an asciicast v3 session

**Status**: Open
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Feature
**Related**: taia #314 (https://codeberg.org/harnez/taia/issues/314), which waits for the 487 release; message the taia session on release, on any API change, and with the v3-vs-v2 canary result

---

## 1. Problem & Motivation
Apps built on loom (first user: taia) want to record their full TUI for playback, in the
terminal now and on the web later. They cannot do it in-process: Pane opens `/dev/tty` itself
(`pane_terminal.go:30`) and writes to the unexported `p.tty` from many places. There is no
public writer hook.

Scope: playback only. Goldens, snapshot assertions and secret redaction are out of scope.
Redaction is out because a raw stream cannot be redacted reliably. Taia creates the files
with mode 0600 and warns when recording starts.

## 2. Technical Specification / Findings
Wanted:
- A Pane option or setter that receives **every** byte Pane writes to the tty, with
  timestamps. That covers frames, OSC 52, alt-screen enter and exit, and the mode toggles
  (mouse, paste, kitty, autowrap).
- The starting size and every resize, written as asciicast `r` events (`"{COLS}x{ROWS}"`).
- A built-in asciicast v3 writer, stdlib only. Spec:
  https://docs.asciinema.org/manual/asciicast/v3/ (rev 2025-10-20).
  - Header: `{"version":3,"term":{"cols":N,"rows":N}}`, plus optional `timestamp`,
    `command` and `title`.
  - Then one event per line: `[interval seconds since the previous event, code, data]`.
  - Codes `o`, `m`, `r` and `x` (exit status).
- An app-callable marker (`m`), safe to call from any goroutine. Taia marks each turn with it.
- Keyboard input (`i`) is NOT recorded by default, because users paste credentials.

Host's first look at live code (2026-11-19), with the tty write sites the searcher must
confirm in full:
- Frames: `pane_run.go:297` (`out := &countingWriter{w: p.tty}`).
- OSC 52: `pane_run.go:111`.
- Mode toggles: `pane_modes.go:80-163`.
- Autowrap: `pane_run.go:236-253`.
- Screen and alt screen: `pane_screen.go:39,118,224,242-256`.
- Close and restore: `pane_terminal.go:237,240` (`terminal.Restore` gets `p.tty`).
- Setup before the Pane exists: `pane_terminal.go:83-90`.
- The ZWJ probe: `pane_run.go:179`.
- `p.tty` is an `*os.File`.

Open facts (canary before v3 is final):
- Can `asciinema play` 3.2.1 (Arch extra; not installed on this host yet) and
  asciinema-player read the output? If not, fall back to v2 (absolute times).
- How many bytes per minute does a recording take? Pane redraws whole frames.
- How does playback look in a terminal of a different size?

## Decision
- Tracked here as one loom ticket and run as a lean sprint. Dev ladder: haiku:high >
  hydrogen:med > neon:med. Review ladder: haiku:high > argon:high > neon:med. Cross-vendor
  review at the end.
- No terra or GPT models (owner, 2026-11-19).

### Searcher/architect findings (s487, haiku:high, 2026-11-19)
- About 35 direct `p.tty.WriteString` sites exist: `pane_run.go`, `pane_modes.go`,
  `pane_screen.go`, `pane_suspend.go:216,227,248,289`, `pane_cursor.go:36,47` and
  `pane_terminal.go:237`. Three more writes don't use `WriteString`:
  - `countingWriter` at `pane_run.go:297`;
  - `WriteOSC52` at `pane_run.go:111`;
  - `terminal.Restore` at `pane_terminal.go:240`.
- The ZWJ probe `measure.DetectZWJMode(p.tty, p.tty, …)` (`pane_run.go:179`) takes `*os.File`.
- Queries that read a reply: `queryCursor` (`pane_terminal.go:132`), `queryCursorKeep`
  (`pane_suspend.go:335`) and the ZWJ probe.
- The writes in `New` (`pane_terminal.go:83-90`) happen before any Pane exists. They only
  scroll and move the cursor, so playback doesn't need them.
- Size hooks:
  - `New` (`pane_terminal.go:44`);
  - `refreshStartupSize` (`pane_screen.go:130`);
  - `applyWinch` (`pane_screen.go:91`);
  - `Resize` (`pane_screen.go:14`);
  - after Suspend (`pane_suspend.go:269`).
- `p.rows` is the pane height. The asciicast size is the full terminal size, so Pane needs
  `termRows`.
- Pane is configured through exported fields and `Set*` methods; there are no `With*`
  options. A recorder is a runtime object, so it gets no spec entry.
- The v3 header requires `term.cols` and `term.rows`. Event data for `r` is `"COLSxROWS"`
  and for `x` a string. Readers ignore unknown codes. The spec recommends error diffusion
  (Bresenham) so ms rounding does not drift.

## Decision
(host, 2026-11-19, low-risk and reversible)
- **Choke point, Option B:** keep `p.tty *os.File` for `Fd`, `Read` and `Close`. Add an
  unexported `p.write(s string)` that tees to the recorder (nil means passthrough) and then
  writes to the tty. Rename every write site to it, and adapt `countingWriter`, `WriteOSC52`
  and `terminal.Restore` to a writer that tees. Test literals `tty: slave` stay unchanged.
- **ZWJ probe:** record it as-is ("every byte"); the player shows a brief flash. Do not
  change `measure.DetectZWJMode` (exported, breaking). Pass a teeing writer only if that
  needs no signature change; otherwise document the gap.
- **Attach only before Run** in v1. `SetRecorder` while running is a no-op that the docs
  describe. Mid-session attach would need a mode keyframe; that is a later ticket if asked.
- **Writer is synchronous.** No goroutine and no queue: each event is written under a mutex
  straight to the `io.Writer`. A slow writer slows the UI, and the docs say so; taia writes
  to a local file. Reason: simplest correct design and no lost tail on a crash.
- **Write errors are sticky** (`Err()`) and never panic. After an error the Writer drops
  events.
- **Clock:** `Output` and `Resize` take `t` from Pane, and `Marker` uses `time.Now`. Under
  the mutex, an interval below 0 (concurrent goroutines) is clamped to 0.
- **Suspend gap:** the output of a `Suspend` callback (child process) is not recorded.
  Documented.
- **Close order:** the caller calls `Pane.Close`, then `Writer.Exit(code)`, then
  `Writer.Close`. Loom never imports `asciicast`.
- **Add a small example**, `examples/record`. It also serves as the canary binary.

### API (sent to taia)
```go
// package ubunatic.com/loom/asciicast
type Header struct {
    Cols, Rows     int       // required (v3 term.cols/rows)
    Timestamp      time.Time // zero = omit
    Command, Title string    // empty = omit
}
func NewWriter(w io.Writer, h Header) *Writer // writes the header line
func (w *Writer) Output(t time.Time, b []byte)
func (w *Writer) Resize(t time.Time, cols, rows int)
func (w *Writer) Marker(label string)         // any goroutine
func (w *Writer) Exit(code int)               // once
func (w *Writer) Close() error                // idempotent; does not close w
func (w *Writer) Err() error

// package loom
type Recorder interface {
    Output(t time.Time, b []byte)
    Resize(t time.Time, cols, rows int)
}
func (p *Pane) SetRecorder(r Recorder) // before Run; Pane emits an "r" at Run start only if the size changed since the header
```

## 3. Implementation & Verification Plan

### M1 — asciicast package
Write set: `asciicast/writer.go`, `asciicast/writer_test.go` (new).
- Header JSON: required `version` and `term`; optional fields omitted when zero.
  `o`, `m`, `r` and `x` lines are `[interval, code, data]`. Intervals use ms precision with
  error diffusion. Data is JSON-escaped with stdlib `encoding/json`.
- Tests:
  - exact header bytes, with and without the optional fields;
  - each event's exact line;
  - interval drift: 1000 events of 1.0004 ms sum to the real elapsed time within 1 ms;
  - negative interval clamped to 0;
  - empty marker label;
  - `Exit` written once;
  - `Close` idempotent; `Output` after `Close` is a no-op;
  - invalid UTF-8 bytes still produce valid JSON (check with `json.Valid` on each line);
  - a failing writer sets a sticky `Err` without panicking;
  - concurrent `Marker` and `Output` under `-race`.
- `Writer` satisfies an interface shaped like `loom.Recorder`; a compile-time check goes in
  the M2 test.

**M1 delivered (asciicast v3 writer):** commit `9c04fcb8`, `go test -race` ok. The host's diff
review and the haiku:high reviewer (r487m1) both found the API scope clean and the error
diffusion correct.

### M2 — Pane wiring
**M2 plan decisions (host, 2026-11-19), from the d487 plan:**
- **ZWJ probe not recorded.** `measure.DetectZWJMode` writes to an `*os.File`. The gap is
  documented, so no probe flash appears in playback.
- **Write first, then record.** `p.write` writes to the tty and records only the `n` bytes
  the tty accepted.
- The DSR query in `queryCursorKeep` is recorded. The writes in `New` and in `queryCursor` are
  not (no Pane exists yet).
- **Run always emits one `r` event at start** with the current terminal size, even when the
  size is unchanged. This replaces "only if changed", so a resize between the header and
  `SetRecorder` cannot be missed. Dedupe applies after that.
- **M1 gap:** `testdata/api/asciicast.txt` is missing, so `TestPublicAPI` is red. One extra run
  of `go test ./internal/apitest -update` is approved to write the asciicast and loom
  snapshots. The host reviews both.
- Approved extra test: `TestRecordingCoversEveryTTYWrite` (master bytes == recorded bytes).
- Do not use `drainPTY`, which sleeps (issue 480). Use a blocking reader instead.

**Pre-Work / Required Refinements (from the M1 review), done first in a separate commit:**
1. **UTF-8 carry** (decision: carry, not just document). `Output` keeps an incomplete
   trailing UTF-8 sequence (at most 3 bytes) and prepends it to the next `Output`. Invalid
   bytes elsewhere still become U+FFFD. `Exit` and `Close` flush a pending tail as one `o`
   event, which then holds U+FFFD. Test: a 4-byte emoji split 1+3 and 2+2 across two
   `Output` calls gives one `o` line with the intact emoji; a dangling tail before `Close`
   gives `"\ufffd"`.
2. **Rounding mode pinned:** add test cases at 0.4999 ms (rounds to 0) and 0.5 ms (rounds
   to 1), so truncation fails.
3. **Event before construction:** an `Output` stamped before `NewWriter` must give
   `[0.000,...]`. This pins the `w.last = w.start` clamp.
4. **Drift tolerance:** tighten the drift test bound from 1 ms to 0.5 ms (the design
   guarantee).
5. `make test-q1` has no `-race`. The concurrency test only proves the lock under `-race`,
   so the developer's quota run keeps `-race` for `./asciicast/` and the loom package.

Write set:
- `pane.go`: fields `recorder` and `termRows`;
- `pane_record.go` (new): `Recorder`, `SetRecorder`, `p.write`, and the teeing writer;
- every write site listed above;
- `terminal.Restore` gets an `io.Writer`, or an adapter, without an exported breaking
  change;
- `pane_test`/PTY tests following `pane_pty_test.go`, with condition waits and no sleeps
  (issue 480).

Tests:
- the `r` event when the size changes at Run start;
- `o` carries the frame (`ESC[startRow;1H`);
- alt screen enter and exit captured;
- mode toggles (mouse, paste) captured;
- resize emits `r` once (dedupe against the per-frame `termSize`);
- `Close` writes captured;
- a recorder that returns slowly still ends Run cleanly;
- `SetRecorder` while running is a no-op;
- a nil recorder adds no allocation per frame (benchmark or AllocsPerRun).

**M2 delivered (Pane wiring):** commits `3d96c87b` (pre-work) and `81711dfe`. Every tty write
after `New` goes through `p.write` or `recordingSink`; the only exception is the ZWJ probe
(documented gap). The host ran `make test-q1`: 47 packages ok, none failed (root 13.9s).
The cross-vendor review was x487 (agy:argon:high).

### M3 — playback check, docs, example
**Pre-Work / Required Refinements (from the M2 reviews), done first in separate commits:**
1. **[high] Test panes are not inline.** `newRecordedPane` uses `DefaultResizeConfig()`, and
   `auto_fullscreen` (`spec/resize.yaml`) puts every test pane on the alt screen.
   `endsWithReset` (accepts `Reset(false)` or `Reset(true)`) hid this.
   `TestRecordFrameCarriesCursorMove` matched the `switchAltScreen` erase, not a frame.
   Fix:
   - Remove `endsWithReset`.
   - Run the close and frame tests twice, once on an inline pane (`InlineOnly = true`,
     expect exactly `terminal.Reset(false)`, first frame at `ESC[startRow;1H`) and once on an
     alt pane (expect exactly `terminal.Reset(true)`, frame at `ESC[1;1H` after `?1049h`).
   - `TestRecordingCoversEveryTTYWrite` runs on both kinds of pane.
2. **[med] The size event comes first.** `SetRecorder` emits the `Resize` immediately with
   the current `termSize(p.fd)` (when the tty is set) and enables size events from then on.
   `startRecording` and `recLive` go away, or become that. `refreshStartupSize` then emits
   `r` only if the size changed. As a result, startup `changeScreen` writes come after the
   first `r`. Test: the first recorded event is a `Resize`.
3. **[med] asciicast carry ordering.**
   - A pending UTF-8 tail keeps the `t` of the `Output` that held it.
   - `Resize`, `Marker`, `Exit` and `Close` flush a pending tail first, stamped with that
     held `t`, so no event reorders around it.
   - `Exit` reads the clock once.
   - `Output` after `Close` or after an error leaves the carry untouched.
   - Tests for each.
4. **[med] SetRecorder concurrency contract.** The doc comment says: call `SetRecorder` from
   the goroutine that will call `Run`, before `Run`. Do not try to make it safe off-goroutine.
   Calling `Close` from another goroutine while Run is active is the existing caller-owned
   Close contract (issue 479), not 487's.

Then M3 proper:
Write set: `docs/Recording.md` (new), a README pointer, `examples/record/main.go`.
- Round trip: feed a recorded stream into `vt.NewVT(cols, rows)` and compare the final screen
  with the last canvas.
- Docs cover the API, the close order, the Suspend gap, the probe flash, that keyboard input
  is not recorded, and redaction being out of scope.
- Canary, done by the host: `asciinema play` 3.2.1 plays the example's file. Measure bytes
  per minute. Play in a terminal of a different size.

**M3 delivered (playback check, docs, example):** pre-work commits `21cd6652`, `1159b3a1` and
`e16f73fb`, then `f61a2abb`. The developer's quota run `go test -race ./asciicast/ .` passed
(root 30.9s). The host ran a live check in a scripted pty (100x30, two markers, a resize to
90x25, then `q`). The cast had the header, then `r 100x30` as the first event, the frames,
`m` x2, `r 90x25`, the restore and `x 0`. The file mode was 0600 and the size 10 KB for
about 3.5 s. A full 6-row frame takes about 1 KB, and an idle screen writes nothing, so
bytes per minute scale with the redraw rate. Still open: the `asciinema play` canary, since
asciinema is not installed.

### M4 — hardening from the M3 review (r487m3, haiku:high)
**Pre-Work / Required Refinements:**
1. **[high]** `pane_record_test.go:341`: the frame check accepts any earlier `ESC[1;1H`.
   Assert the frame's own move directly followed by its row content (the move, then
   `ESC[K`, then the first text). In alt, it must come after `?1049h`.
2. **[med]** The first-event test (`:383`) covers inline only. Add alt, so changeScreen
   writes come after the first `r`.
3. **[med]** asciicast tests:
   - `Close` flushing a held tail when the clock differs from the tail's `t` (reverting
     `writer.go:220` to `flushTail(w.now())` must fail);
   - `Output` after `Close` leaves the carry untouched.
4. **[med]** The replay test (`:543`) checks one row prefix. Compare every pane row of the
   replayed `vt` screen with the last canvas text, in both layouts. Otherwise make
   `docs/Recording.md:86-88` claim only what the test checks; prefer the full compare.
5. **[low]** `examples/record/main.go`:
   - Use `loom.TerminalSize()` for the header and drop `x/term`.
   - Make the file 0600 even when it already exists (`f.Chmod(0o600)` after open), and keep
     the docs consistent with that.
6. **[low]** `SetRecorder(nil)` skips `termSize`, so it has no side effects on `p.cols` or
   `p.termRows`. Test it.
7. **[low]** `docs/Recording.md`:
   - Add the `title` front matter like the sibling docs.
   - Say that the ZWJ probe's bytes are missing from playback, so playback shows no probe
     artifacts.

**Canary (host, 2026-11-19), asciinema 3.2.1:**
- `asciinema play -s 4 demo.cast` exits 0 in a 100x30 pty and in a smaller 60x20 pty. Its
  output contains the last frame ("markers: 2") and no errors.
- `asciinema play --help` lists v1, v2 and v3 as supported.
- `asciinema convert -f asciicast-v2` converts the file cleanly (header `width` 100,
  `height` 30; `r` events kept).
- **Decision: keep v3.** Users who need v2 can convert it with asciinema.
- Still unverified:
  - asciinema-player on the web (taia's later need);
  - how playback looks in the smaller terminal; the bytes are written, but nobody has looked
    at it yet.
