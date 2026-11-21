# 494 — VS16 emoji like U+2699 U+FE0F misalign borders in foot: loom counts 2 cells, foot draws 1

**Status**: Open
**Priority**: P2 (Medium)
**Severity**: Moderate
**Category**: Bug
**Related**: 048, 109, 114, 115, 431, 483

---

## 1. Problem & Motivation
Owner (2026-11-21): `loom edit Makefile` (this repo's Makefile) shows a misaligned right border
in foot:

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
- foot 1.28.0 (+graphemes) runs without `~/.config/foot/foot.ini`, so
  `grapheme-width-method` is the default, which per foot's docs is `wcswidth` (sum of code point
  widths: U+2699 = 1, U+FE0F = 0, so 1 cell). Two `⚙️` at 1 cell each = the 2-cell shortfall the
  owner sees. To verify in the canary.
- `measure.DetectRenderPath` (`measure/spec.go:189-215`) maps foot (FOOT_TERMINAL_PID,
  TERM=foot, TERM_PROGRAM=foot) to `RenderPathStandard`, which uses `vs16_default_width: 2`
  (`spec/emoji.yaml`); the VTE path pads instead (`vs16_vte_mode: pad-1`). 115's measured
  widths cover VTE and "standard", not foot's wcswidth default.
- foot's other methods (`double-width`, `max`) would give 2, so the width depends on the
  user's foot config, not just on the terminal name.

## 3. Implementation & Verification Plan
/goal `loom edit Makefile` and every loom box keep their right border aligned in the owner's
foot (default config) and in terminals that draw VS16 emoji as 2 cells, without per-widget
workarounds (fix the width layer); stop and report when the width cannot be detected reliably
and needs an owner decision (setting vs probe); on a loop or no progress, clear the goal and
write a failure report here.

- M1 (canary): in the owner's foot, write `⚙️` and query the cursor position (CPR, `ESC[6n`)
  to read the real advance; repeat with `grapheme-width-method=double-width`; record both
  here, plus kitty/VTE if available. Check whether 114's loomoji measure tool already does
  this.
- M2: pick the fix the canary supports, in the measure/canvas layer: a startup CPR probe of a
  VS16 cluster cached per terminal (preferred: follows the user's config), or a foot
  wcswidth render path (pad-1 like VTE), or an override in `~/.config/loom/` (setting). Tests:
  width table for VS16 clusters per render path; a box with `⚙️` rows aligns in a ptytest VT
  configured for each width; `loom check-box` and `loom measure` agree with the chosen path.
- Owner check: `loom edit Makefile` in foot, border aligned.
