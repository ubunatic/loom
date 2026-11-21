# 494 — VS16 emoji like U+2699 U+FE0F misalign borders: loom counts 2 cells, alacritty draws 1

**Status**: Closed — owner check passed in alacritty, foot, GNOME Terminal, Ptyxis (7b57106a)
**Priority**: P2 (Medium)
**Severity**: Moderate
**Category**: Bug
**Related**: 048, 109, 114, 115, 431, 483

---

## 1. Problem & Motivation
Owner (2026-11-21): `loom edit Makefile` (this repo's Makefile) shows a misaligned right border
in alacritty 0.17.0:

```
│.PHONY: ⚙️ 🤖  # ⚙️ = manual/once, 🤖 = managed                │
```

"there are two 'virtual' spaces behind the last │": the border sits two cells left of the other
rows' borders. The line holds two `⚙️` (U+2699 + VS16 U+FE0F); `🤖` (U+1F916, emoji by default)
is fine. Any loom box with a text-default base plus VS16 (⚙️ ❤️ ✔️ ☀️ ...) drifts the same way.

## 2. Findings (host, 2026-11-21; unverified on the owner's screen)
- loom's width is consistent: `loom measure` gives 47 columns for the line; in a ptytest VT,
  `loom edit` writes the line plus 21 pad spaces into a 68-cell interior, so loom counts each
  `⚙️` as 2.
- Alacritty sizes cells per code point (wcwidth) and does not widen a cluster for VS16:
  U+2699 = 1, U+FE0F = 0, so `⚙️` advances 1 cell. Two `⚙️` = the 2-cell shortfall the owner
  sees. To verify in the canary.
- `measure.DetectRenderPath` (`measure/spec.go:189-215`) maps alacritty (TERM=alacritty,
  TERM_PROGRAM=alacritty) to `RenderPathStandard`, which uses `vs16_default_width: 2`
  (`spec/emoji.yaml`); the VTE path pads instead (`vs16_vte_mode: pad-1`). So the standard
  path's assumption is wrong for alacritty. foot (default `grapheme-width-method=wcswidth`)
  likely behaves the same; kitty, ghostty and wezterm are expected to give 2.
- The owner has `~/.config/alacritty/alacritty.toml`; alacritty has no setting for VS16 width
  as far as known.

## 3. Implementation & Verification Plan
/goal `loom edit Makefile` and every loom box keep their right border aligned in the owner's
alacritty and in terminals that draw VS16 emoji as 2 cells, without per-widget workarounds
(fix the width layer); stop and report when the width cannot be detected reliably and needs an
owner decision (setting vs probe); on a loop or no progress, clear the goal and write a failure
report here.

- M1 (canary): in alacritty, write `⚙️` and query the cursor position (CPR, `ESC[6n`) to read
  the real advance; repeat in foot (default and `double-width`) and kitty/VTE if available;
  record results here. Check whether 114's loomoji measure tool already does this.
- M2: pick the fix the canary supports, in the measure/canvas layer: a startup CPR probe of a
  VS16 cluster cached per terminal (preferred: follows the real terminal), or a per-code-point
  render path for alacritty (pad-1 like VTE), or an override in `~/.config/loom/` (setting).
  Tests: width table for VS16 clusters per render path; a box with `⚙️` rows aligns in a ptytest
  VT configured for each width; `loom check-box` and `loom measure` agree with the chosen path.
- Owner check: `loom edit Makefile` in alacritty, border aligned.

## Owner note (2026-11-21)
"In other terminals it may look different." Decision (host, decide mode): no static
per-terminal width table as the main fix. The width of VS16 clusters is measured at runtime
in the terminal at hand (CPR probe, cached per terminal and size class), and the static
render paths stay only as the fallback when the probe gets no answer (pipes, timeouts,
multiplexers). The canary covers alacritty, foot (both width methods), VTE and kitty to prove
the probe gives the right answer in each.
- Owner canary data (2026-11-21): the same `loom edit Makefile` line is aligned in GNOME
  Terminal (VTE), where loom takes `RenderPathVTE` (`vs16_vte_mode: pad-1`). So the VTE path is
  right; the defect is the standard path's VS16 width 2 for alacritty (and possibly others it
  lumps in: foot, kitty, ghostty, wezterm, to be probed).
- Owner canary data (2026-11-21, second check): aligned in Ptyxis (VTE path) and foot 1.28
  default config (standard path, VS16 = 2 is right there; the earlier wcswidth guess for foot
  was wrong). So far only alacritty 0.17 draws VS16 clusters 1 cell wide. Narrowest fix if the
  probe proves hard: an alacritty render path with VS16 padding (pad-1, like VTE) chosen from
  TERM/TERM_PROGRAM=alacritty; the runtime probe stays preferred for terminals not yet seen.

## M2 delivered (host, 2026-11-21)
7b57106a, decided in decide mode: the runtime probe plus the alacritty fallback, both in the
measure layer, no per-widget change.
- `Pane.run` calls `measure.DetectVS16RenderPath` right after the ZWJ probe: it writes `⚙️`,
  reads `ESC[6n` (200 ms timeout) and erases the row. Advance 1 selects `RenderPathVTE` (pad the
  second cell), advance 2 selects `RenderPathStandard`, anything else keeps the guess.
- Precedence in `ActiveRenderPath`: `SetRenderPath`, explicit `LOOM_RENDER_PATH` (also skips the
  probe), probe answer, then `DetectRenderPath`, which now maps TERM/TERM_PROGRAM=alacritty to
  the VTE path (owner data above), for commands that run no pane (`loom eval`, pipes).
- PTY test harnesses (`internal/ptytest`, the root package PTY helpers) pin `LOOM_RENDER_PATH`
  to the detected path: no emulator answers the probe. `loom-probe` lists the gear's advance.
- Tests: advance mapping, precedence, alacritty fallback (pad applied), probe on a real PTY for
  1- and 2-cell replies, and a pane test where TERM=foot plus a 1-cell answer switches to the
  VTE path. Host `make test`: only the known sandbox failures. Docs: EmojiWidth.md (Terminal VS16
  Detection), Testing.md, an Upgrading.md "next" row (second startup cursor query).
- Owner check: `loom edit Makefile` in alacritty, foot, GNOME Terminal and Ptyxis: the
  `.PHONY: ⚙️ 🤖` row's right border lines up with the others; `loom-probe` shows
  "VS16 gear: 1 columns" in alacritty and VTE, 2 in foot.
