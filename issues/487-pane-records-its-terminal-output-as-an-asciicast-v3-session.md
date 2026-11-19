# 487 — Pane records its terminal output as an asciicast v3 session

**Status**: Open
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Feature
**Related**: taia session request 2026-11-19 (taia `--record [file]` depends on this API)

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

## 3. Implementation & Verification Plan
Milestones are set after the searcher/architect pass (see below).
