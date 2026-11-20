# Handoff prompt: ticket 465 (local agent)

Written 2026-11-20 at the end of the host session that delivered 465 M1 (PR 98). Paste the
block below into a local agent (Claude, Codex or Gemini) on the owner's machine. Cloud agents
cannot reach this repository (Codeberg only).

```markdown
Repository: /home/alfred/projects/loom (Go TUI library "loom"; remote origin on Codeberg,
PRs via AGit as described in AGENTS.md). Read AGENTS.md and the Harnez rules it names first.

Ticket: issues/465-loom-edit-ctrl-c-v-x-use-the-system-clipboard-safely-with-plain-text-plus-rich-formats.md
Read it fully, especially "Decision" 1-13, "M1 delivered" and "Handoff (2026-11-20)".

Context: M1 is merged (PR 98, 5274d31d). RichTextEdit copy/cut write OSC 52; `clipboard:
terminal|system|both` in ~/.config/loom/editor.yaml (default both); helper backend in
clipboard_system.go (wl-copy/wl-paste, xclip, pbcopy/pbpaste, fixed argv, stdin, 500 ms timeout,
1 MiB cap, silent fallback); shared container walk via WidgetChildren; TextEntry copy/cut/paste
from spec bindings with ticket 436's contract (selected Ctrl+C copies and is consumed,
unselected is Ignored). Related: 473 (session OSC 52 gate, not found in code), 464 (shared paste
sanitiser), 489 (primary selection, draft), 490 (recorder test flake, unrelated).

Do, in order:
1. Owner check of M1: open foot for the owner as AGENTS.md describes (background task, short
   checklist, login shell) with these steps, and keep full steps and expected results in chat:
   (a) `loom edit` a short .ansi file, select text, Ctrl+C, paste in another app: text arrives;
   (b) Ctrl+X / Ctrl+V inside loom edit keeps styles; (c) repeat (a) inside a `loom session`
   tab (settles Decision 13); (d) `clipboard: sometimes` in editor.yaml is rejected with a clear
   error. Record results in the ticket; any defect becomes M1 fix-up pre-work in the ticket.
2. M2 (multi-type rich clip) is blocked until the owner installs wl-clipboard (or xclip). Ask
   once; when installed, canary first: can wl-copy offer several MIME types in one clip? Verify
   the helper argv and fork/WaitDelay behaviour live and system/both paste end to end. Record
   the probe result in the ticket, then implement M2 only if the canary works.
3. Close 465 only after M2 is delivered or the owner drops it; cite the owner check in the
   close reason (`harnez issues close -d . 465 "<evidence>"`).

Leave alone: .harnez/scratch/ (owner's untracked notes and test files), tickets other than 465.
Git identity must be "The Flash <flashcoder@noreply.codeberg.org>"; if git cannot read its
config, stop and report instead of choosing an identity. Never amend, rebase or force-push.

Verify: `make test-q1` (one run, output to a file, grep `--- FAIL`, quote the summary line). In
a taia sandbox the quota wrapper's bwrap cannot run; then report that and ask the owner how to
run tests. Known sandbox-only failures (also on the pre-sprint base): cmd/loom session attach,
examples/media width, examples/usage colour cells, internal/session socket-path tests; ticket
490 is a load flake. After code changes run `make install`.

/goal Get the owner's M1 check for ticket 465 recorded, then deliver M2 if the canary shows a
working multi-type clipboard offer (or record why not), and close 465 with evidence; stop and
report when blocked on the owner (check results, helper install) or a denied permission; on a
loop or no progress, clear the goal and write a failure report in the ticket.
```
