# 493 — loom edit Ctrl+V pastes other apps' clipboard, not only loom's own copy

**Status**: Open
**Priority**: P2 (Medium)
**Severity**: Minor
**Category**: Feature
**Related**: 465, 489, 464, 473

---

## 1. Problem & Motivation
Owner (2026-11-21, after the 465 M1 check): "also support paste from clipboard via ^C not
just ^-S-C. Make this a loom setting." Read as: Ctrl+V inside `loom edit` should paste what
another app copied, as the terminal's Ctrl+Shift+V already does (the owner wrote C; the
context is paste, so V is meant; ask only if the owner corrects it).

Today Ctrl+V in `clipboard: system|both` reads the system clipboard through a helper
(`wl-paste`, `xclip`, `pbpaste`; 465 M1, `clipboard_system.go`), and falls back to loom's own
clip. Without an installed helper (the owner's machine has none yet, 465 M2 blocker), and in
`clipboard: terminal` mode, Ctrl+V only pastes loom's own copy.

## 2. Technical Specification / Findings (canary first)
- Mechanisms: (a) the system helper (exists, needs wl-clipboard/xclip installed); (b) an
  OSC 52 read query `ESC]52;c;?ESC\` that the terminal answers with the clipboard as base64,
  if it allows reads (xterm with `allowWindowOps`, kitty asks the user; foot and others:
  unknown). The reply arrives on stdin like a terminal report and must not be typed as keys
  (`KeyEvent.Report` path), needs a timeout, a size cap and the 464 multi-line sanitiser.
- A Ctrl+V that cannot read the system clipboard keeps today's behaviour (loom's own clip).
- Setting in `~/.config/loom/editor.yaml`, next to `clipboard:` (which also chooses the copy
  target): e.g. `paste_source: auto|system|terminal|internal` (auto: helper, then OSC 52 read,
  then internal). Name and values settle after the canary; unknown values are rejected like
  `clipboard:`.

## 3. Implementation & Verification Plan
/goal Ctrl+V in `loom edit` pastes another app's clipboard in the owner's foot setup through
the mechanism the setting selects, falling back to loom's own clip; stop and report when
blocked on a terminal capability, a helper install or a denied permission; on a loop or no
progress, clear the goal and write a failure report here.

- M1 (canary): in foot (and the owner's other terminals), probe the OSC 52 read reply and the
  helper path once wl-clipboard is installed; record results here.
- M2: implement the setting and the read path the canary proves, sharing 465's backend; tests
  for each setting value, the timeout, the size cap and the sanitiser; owner check.
- Re-check live code first; 465 M2 may have changed the clipboard backend.
