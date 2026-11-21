# Testing

Run checks from the repository root. `make lint-tools` installs the pinned Harnez
version for the lint gate; CI and the container image use the same target.

| Command | Purpose |
| --- | --- |
| `make lint` | gofmt check, go vet, and Harnez rules for tracked Go, shell, Markdown and Makefiles |
| `make test-pkg PKG=./loomtest` | One package or pattern, with `-race -count=1`; defaults to the root package |
| `make test-short` | `go test -short ./...`; unit tests and API snapshots, skipping PTY, external media and subprocess integration |
| `make test` | Specs, saved geometry replay, vet, and all package tests |
| `make test-q1` | Full tests with the agent Quota-1 guard |
| `make container-test` | Lint, specs, geometry replay, build, and full race tests under Podman or Docker |
| `make live-check ARGS='...'` | Run installed `loom` in an isolated tmux server; interactive live check, outside test tiers |

The short tier retains in-memory image and widget unit tests. PTY entry points,
binary-building helpers and external media tests check `testing.Short()` before
opening devices, building binaries or starting tools. Add the same guard to new
integration entry points. Full tests probe external tools and PTY availability,
skipping unavailable features with a reason. Containers exercise `/dev/ptmx` tests;
foreground `/dev/tty` tests still require an interactive controlling terminal.

Tests run from a loom session shell inherit the session's environment. In particular
`LOOM_SESSION_WAIT_ATTACH=1` is set there, and before 393 it made session tests hang. The library now
takes the attach gate from its options, so `make test-q1` works from a loom shell. If a session test
fails in a loom shell but passes outside one, compare with `env -u LOOM_SESSION_WAIT_ATTACH`. See
[Session](Session.md#pitfalls-seen).

`make lint` checks tracked files, so stage newly added sources before validating.
CI runs the lint gate before building and running the race suite. Container logs
are written to `/tmp/loom-container-test` by default; override `CONTAINER_OUTPUT`,
`ENGINE` or `CONTAINER_CPUS` as needed. If the client environment cannot create
container namespaces, select an existing Podman service with
`ENGINE="podman --remote --url unix://$XDG_RUNTIME_DIR/podman/podman.sock"`.
The current Quota-1 sandbox hides runtime sockets and prevents rootless Podman
startup; supported runtime access is tracked in issue #335. Keep quota sandbox
enforcement enabled when validating agent changes.

## Screen assertions

Import `ubunatic.com/loom/loomtest` to test rendered ANSI without a real terminal:

```go
screen := loomtest.NewVT(40, 10)
fmt.Fprint(screen, "\x1b[2;3H\x1b[1;31mOK")
if got := screen.Cell(2, 1); got.Rune != 'O' || !got.Style.Bold {
    t.Fatalf("expected a bold O at column 2, row 1: %v", got)
}
```

Assert the resulting cells, cursor, attributes and `AltScreen()` state rather than
requiring a particular escape sequence order. `Cells()` and `FrameCells()` return
independent snapshots. `Screen()` trims trailing spaces; use `Cells()` when blanks
or wide-character continuation cells matter. Coordinates are zero-based. The
package docs list the supported terminal sequences and limitations.

Code that moves, erases or measures cells (`vt`, `measure`, `ansibuffer.go`, renderers) gets
wide-character cases in its tests: an operation that starts on the left half, one that starts on
the right half, and a wide character that ends exactly at the last column. In the 2026-11 Jules
sweep, three of five adopted changes broke only on these cases
([story](studies/2026-11-11-tuios-research-and-jules-sweep-story.md)). Check a review claim about
escape-sequence behaviour against xterm before changing code for it.

`loomtest.CompareWidget(t, reference, width, height, render)` compares every ANSI
cell rendered by a callback with a checked-in `.ansi` reference. Keep references
under `testdata/` next to the test, with one file for each meaningful widget
state. Set the widget theme explicitly before rendering. Run the package test
with `-update` to deliberately rewrite references and include the reason in the
same change.

Extract a state from a sketch with `loom crop sketch.ansi --region
row,col,width,height`, then use `loom fmt` to normalize SGR encoding. `loom fmt`
is idempotent and preserves the shown cells; it does not fix a design. Inspect
the output and validate it with `loom eval`, `loom measure`, and `loom check-box`
when it contains a box. Pass `loomtest.CompareOptions{IgnoreColour: true}` as an
optional final argument for layout-only comparisons.

New concurrency tests should use channels, barriers or fake clocks instead of
wall-clock sleeps. Scale unavoidable timeout budgets for race builds. Use
`LOOM_ZWJ=join` for deterministic joined emoji, `LOOM_RENDER_PATH` set to the detected path
(`measure.DetectRenderPath()`) so a pane on a test PTY skips the VS16 width probe, and
`LOOMCOLOR=truecolor` when a test
asserts colors rather than terminal profile detection. Measure reads `LOOM_ZWJ`,
`LOOM_FAST_MEASURE` and `LOOM_RENDER_PATH` once at process start, so a test that sets them with
`t.Setenv` must register `t.Cleanup(measure.ReloadEnvSwitches)` before `t.Setenv`, then call
`measure.ReloadEnvSwitches()` after it.

See [APIStability.md](APIStability.md) for the exported API review/update workflow.

## Installed CLI live checks

Use `make live-check` for a reproducible check of the installed `loom` binary. It
starts a detached tmux server on a unique socket, waits for the initial text,
executes stdin steps, prints the pane after each step, and always kills its server.
Requires `tmux` and the installed `loom` on `PATH`.

```bash
make live-check ARGS='--wait "Ln 1, Col 1" --output-dir /tmp/loom-live -- loom edit --mousegrab=false'
```

Steps are one per line: `keys <tmux key names>`, `hex <two-digit bytes...>`
(for terminal sequences such as Shift+Right), `wait <pane text>`, `pause <seconds>`,
`snap [label]`, or `diff <want.ansi>`. By default, `snap` writes the current SGR
capture into a fresh temporary directory and prints its path. Use `--output-dir`
to choose a persistent output directory. `diff` runs installed `loom diff` against the current SGR
capture and stops on a mismatch. For example, open the action bar, move to 🎨 and
open the color picker, then save and compare its screen:

```bash
printf 'keys C-Space\nkeys Right Right Right Right Enter\nsnap picker\ndiff docs/data/colorpicker-redesign-b.ansi\n' |
  scripts/live-tmux.sh -x 100 -y 24 --wait 'Ln 1, Col 1' -- loom edit --mousegrab=false
```

Use `-e` to print SGR in step output and `--rows 4:7` to restrict printed rows.
`--timeout` and `--interval` set bounded text polling. The script is a manual
live check and does not run as part of `make test`.
