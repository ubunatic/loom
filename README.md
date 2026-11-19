<!--
SPDX-FileCopyrightText: 2026 Uwe Jugel
SPDX-License-Identifier: AGPL-3.0-or-later
-->

# loom

`loom` is a small, dependency-light **inline TUI widget library** for Go. It
renders in-place on the current terminal line (no alternate screen, no
full-screen takeover) and pipes the selected result back to the cursor.

It was extracted from [`uzu`](https://codeberg.org/ubunatic/uzu) so that other
tools — starting with [`uman`](https://codeberg.org/ubunatic/uman) — can share
the same widgets and look/feel.

## Widgets

| Widget | File | Purpose |
|---|---|---|
| `Choice` | `choice.go` | single- or multi-select list (typed filtering) |
| `Table` | `table.go` | sortable multi-column data |
| `Confirm` | `confirm.go` | yes/no guard |
| `TextInput` | `textinput.go` | single-line input |
| `TextArea` | `textarea.go` | multi-line input |
| `Settings` | `settings.go` | key/value settings pane |
| `Pane` / `Canvas` | `pane.go`, `canvas.go` | layout + rendering primitives |

Declarative layouts (`.loom.yaml`) are supported via `yaml.go`
(`BuildWidget` / `ParseYAML`, Router, ASCII grids).

A [static monitor example](examples/monitor/README.md) declares a title bar,
two empty boxes, and a status bar in embedded YAML. Run it without a TTY:

```sh
GOWORK=off go run ./examples/monitor
```

This is the first dashboard slice; watch and responsive wrapping follow later.

`examples/` holds several standalone demo programs (`filebrowser`, `monitor`,
`splash`, `split`, `treemap`). Browse and launch any of them via the
installable `loom-demo` app, or smoke-test all of them at once with
`loom-bench`:

```sh
make install                 # installs loom and its command-line tools
loom-demo --list              # list all examples
loom-demo filebrowser         # run one directly
loom-bench                    # smoke-test every example, report PASS/FAIL
loom diff want.ansi got.ansi  # compare ANSI screens by cell
```

`loom diff` compares ANSI sketches or `tmux capture-pane -pe` output, reports
glyph and foreground/background colour differences, and supports a cell region
with `--region row,col,width,height`. See [Loom CLI](docs/CLI.md) for options
and exit statuses.

`loom-repaint-probe` is a standalone raw-terminal benchmark for comparing full
and incremental screen repaint strategies. Run it with `loom-repaint-probe`
after `make install`, or use `go run ./cmd/loom-repaint-probe` from this checkout.
See [the probe guide](docs/TerminalRepaintProbe.md) for modes, tuning, and report details.

## Usage

```go
import "ubunatic.com/loom"

choice := loom.NewChoice(items)
choice.Prompt = ":pick> "

// RunPane opens a pane sized to the widget, runs it, and always closes the
// pane (restoring the terminal) before returning the selection.
item, ok, _, err := loom.RunPane(choice)
if err != nil {
	return err
}
if ok {
	fmt.Println(item.Name)
}
```

If you need finer control, drive the pane yourself — always `Close` before
printing to stdout:

```go
pane, err := loom.New(choice.ContentHeight())
if err != nil {
	return err
}
err = pane.Run(choice)
pane.Close() // always close before printing to stdout
item, ok := choice.Selected()
```

To record what a pane prints as an asciicast v3 file, see
[docs/Recording.md](docs/Recording.md).

## Dependencies

Intentionally minimal:
`golang.org/x/sys`, `golang.org/x/term`, `gopkg.in/yaml.v3`.

## Status

Released as `v0.3.0` from module path `ubunatic.com/loom`. Current adopters
include [`uman`](https://codeberg.org/ubunatic/uman) and other workspace
projects; [`uzu`](https://codeberg.org/ubunatic/uzu) is archived and does not
track this release. Pre-1.0: the API may still move. See
[`issues/`](issues/) for what is open.

## License

AGPL-3.0-or-later © Uwe Jugel. Every source file carries an SPDX header; see
`REUSE.toml`.
