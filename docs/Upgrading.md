# Upgrading Loom in Dependent Projects

How to move a project that imports loom to a newer release, and the breaking changes that need code
changes. Field data: the 2026-10-01 migration of 8 workspace repos
([study](studies/2026-10-01-loom-module-migration.md), issue 235).

`TextEntry.EnableBold` and `TextEntry.MarkdownValue` are additive APIs. Bold is opt-in, so existing hosts keep their Ctrl+B routing and plain-text `Value`, callbacks and clipboard behavior.

## Breaking changes by release

| Release | Change | What callers do |
|---|---|---|
| next | `loom.Pane` asks the terminal at startup how wide it draws `⚙️` (U+2699 U+FE0F) with a second `ESC[6n` cursor query after the ZWJ probe, and picks the render path from the answer (issue 494). A 1-cell answer selects the VTE padding path even where `TERM` would pick the standard path, and alacritty without an answer now takes the VTE path | Test harnesses that answer the startup cursor queries must answer both, or set `LOOM_RENDER_PATH` (for example to `measure.DetectRenderPath()`) to skip the width probe; `LOOM_RENDER_PATH` still overrides both probe and guess |
| next | Sideways wheel: SGR buttons 66 and 67 decode as `loom.MouseScrollLeft` and `loom.MouseScrollRight` instead of `MousePress` with buttons 2 and 3, so a sideways swipe no longer acts as a right or middle click (issue 468). `Viewport` and `View` pan sideways on it, `Table` with `CellCursor` moves the cell cursor one column, and other widgets ignore it. The API snapshot gains the two constants | Handle `MouseScrollLeft` and `MouseScrollRight` where you matched presses on buttons 2 and 3 for sideways swipes; a custom widget that wants the sideways wheel must handle the new actions itself |
| next | `loom.TextInput`, `loom.TextArea` and `loom.TextEntry` store pasted text without control characters: ESC, Ctrl+C and other C0/C1 bytes are dropped, and CR, CRLF and NEL become line breaks (issue 464). `TextInput` also turns tabs into spaces, as it already did for line breaks. The system clipboard uses the same rules, so NEL is now a line break | Strip control characters from paste yourself if the app needs raw bytes; `TextInput` values from paste now contain spaces where tabs were |
| next | `loom.TextEntryOptions.MaxHeight` 0 now means automatic (30% of the app height, spec `text_entry.max_height_percent`), no longer unbounded (issue 454). `Height` and `MinHeight` default to 1 | Pass `MaxHeight: -1` for the old unbounded growth, or a row count |
| next | `loom.TextEntry` consumes Tab, End and Ctrl+E to accept a nonempty placeholder when empty with caret and anchor at zero (issue 439) | Route host shortcuts first if they must take precedence over placeholder acceptance |
| next | `loom.TextEntry` handles Ctrl+U for visual-line clearing and hard-line navigation (issue 438); it previously ignored the key | Route a host Ctrl+U shortcut before the entry if the host needs it |
| next | `loom.View` and `loom view` no longer page with Ctrl+F or Ctrl+B; `view.bindings.page_down`/`page_up` dropped them (issue 407). Ctrl+F is reserved for find, Ctrl+B is the session prefix, and View now returns `Ignored` for both | Page with PgUp/PgDn or Space/`b`. A host that wants the old keys adds them to `view.bindings` in its spec override |
| next | `loom.RichTextEdit` picks the file type from the path (case-insensitive): `.ansi`/`.ans` save ANSI, `.tui` saves markup, and `.md`, `.markdown`, `.txt`, unknown and code/data files load and save as plain text with no styles, escape bytes kept literal, and line endings and final newline kept (issue 488 M1). Control bytes show as `▯` instead of being dropped | Hosts that relied on styles or ESC bytes surviving a `.md`/`.txt`/code round trip must use `SerializeDocument` or an `.ansi`/`.tui` path. Text files show only the File menu's Hamburger action and ignore the box, bold, italic, underline and Tab-with-selection keys |
| next | `loom.RichTextEdit` Markdown files (`.md`, `.markdown`, `.txt`, unknown extensions) render and style the Markdown subset (issue 488 M2): `**bold**`, `*italic*`, `~~strike~~`, `<ins>`/`<u>` underline and backslash escapes. Unedited lines save byte for byte; a styled edited line saves as markup. A style action that would not read back is refused and `StyleNotice()` says why; typing is never refused. Text files advance tabs to `file_types.tab_stop` (default 8). Save As to `.md` writes markup for styles, not plain text | Hosts that expected `.md`/`.txt` saves to hold no markup must strip the markers or save to a plain path such as `.go`. Re-record byte-level expectations for Markdown saves. The spec `file_types` block gains `markdown_help_hidden` and `style_refused_notice`; copy them into spec overrides or accept the defaults. No `style_needs_selection_notice` exists: with no selection, style keys set the typing style |
| next | The `loom.RichTextEdit` save picker asks before a save to a plain-text name drops styles, or to a Markdown name drops styles the subset cannot keep (issue 488 M3). The picker's Enter then opens a question instead of writing; Cancel is the default and returns to the picker. Keep Markdown, Keep ANSI and Keep TUI can ask to confirm an overwrite. Direct `SaveAs` calls are unchanged. The spec `rich_text_edit` block gains the `convert_*` labels and `untitled_file_name` | Hosts that drive the save picker by keys and expect a write on Enter must answer the question (Enter on the default cancels). Copy the new labels into spec overrides or accept the defaults. The API snapshot gains the new `RichTextEditDefaults` fields and `FilePickerOptions.NamePlaceholder` (the pathless save name is now a placeholder, so `FilePicker.FileName()` returns it while the field is empty) |
| next | `loom.RichDocument.ToANSI` writes one SGR diff per span with no repeated default codes, one `\x1b[0m` at the end of each styled line, and closes bold/faint with 22 before re-emitting kept attributes (issue 488 M1) | Re-record byte-level expectations that pin the old SGR sequence; compare rendered cells if the goal is the look, not the bytes |
| next | Home/End outside text input scroll vertically only (issue 407): `loom.Viewport` Home/End no longer reset or max `ScrollX`, and `loom view` Home/End go to the top/bottom instead of the line start/end | Pan columns with Left/Right (or `[`/`]` and Shift+Left/Right in `loom view`); set `ScrollX` directly if a host needs a column reset |
| v0.5.8 | Measure reads `LOOM_FAST_MEASURE`, `LOOM_ZWJ` and `LOOM_RENDER_PATH` (and the terminal variables behind `ActiveRenderPath`) once at process start instead of on every width call (issue 403). Changes made to these variables at runtime are not seen until a reload | Programs or tests that change these variables after startup call `measure.ReloadEnvSwitches()` after the change; tests should register `t.Cleanup(measure.ReloadEnvSwitches)` before `t.Setenv` |
| v0.5.7 | Alt+Enter decodes as `alt-enter` for legacy `ESC CR` (was `alt-\r`), with no alias kept. modifyOtherKeys Enter forms now decode too (`ESC[27;3;13~` as `alt-enter`, `ESC[27;2;13~` as `shift-enter`, `ESC[27;5;13~` as `ctrl-enter`; issue 398 M1) | Match `alt-enter` instead of `alt-\r` for Alt+Enter bindings |
| v0.4.0 | `collector.DefaultRetention`, `graph.MaxWidth` and `graph.DefaultBackgroundANSI` are now variables sourced from the embedded spec; this completes the previously documented changes for issues 327/326 (issue 366) | Use runtime expressions; replace uses requiring Go constants with application-owned constants. Importing `measure` alone now also loads the embedded emoji policy; omitted emoji fields inherit its defaults |
| v0.4.0 | `RichDocument.ToANSI` (and `RichTextEdit` saves) no longer emit SGR codes for a document without styled text; the final `\x1b[0m` reset appears only when styles were used (issue 364) | Do not expect a trailing reset on unstyled output; plain-text files now save byte-exact |
| v0.3.11 | `ColorPicker` Up/Down preserves one shared cursor column; Enter applies only the active row and closes, replacing the two-row application from issue 359 (issue 361). Inactive markers show applied values and the preview overlays the active cursor on those values | Use Space or a swatch click to apply each row you want to retain before closing. Cursor movement alone leaves `FG`/`BG` unchanged; FG 1, Space, Down, Right, Enter yields FG 1 on BG 2 |
| v0.3.11 | `RichTextEdit` popover closes now clear the selection by default; either vertical arrow closes a focused bar, including when the bar is above the text (issue 358) | Set `UnselectOnCancel` to `false` to retain selections on close; update integrations that expected the focused bar to remain open after a vertical arrow |
| v0.3.11 | `ColorPicker` Enter applies the highlighted swatch and closes; Enter was removed from `color_picker.bindings.close` and added to `apply` (issue 357) | Move custom Enter close bindings to another key; use Space to apply while keeping the picker open |
| v0.3.11 | `ColorPicker` now switches FG/BG mode with Down/Tab/`b`/right-click and Up; right-click no longer picks, Shift+click/Shift+Space/`f`/`x` are removed, and the FG/BG selector row is gone. `ColorPickerGlyphs.Separator`/`Focus` and `ColorPickerLabels.FG`/`BG` were removed (issue 347) | Use `Target` as the current mode; switch modes before picking with Click or Space; remove references to the deleted config fields |
| v0.3.11 | Color picker panel now follows `rich_text_edit.toolbar_bg`; `color_picker.panel_bg` and `marker_fg` plus exported `ColorPickerDefaults.PanelBG` and `MarkerFG` were removed. `rich_text_edit.selection_bg` and `popover_focus_bg` plus exported `RichTextEditDefaults.SelectionBG` and `PopoverFocusBG` were replaced by theme role `selection`; `selected_bg` still styles selected list rows. The picker adds `trailing_padding` and `inactive_marker_fg` (issue 360) | Remove the deleted spec keys and Go field references. Set `themes.<name>.selection` for editor selection, focused bar items, and the active picker row. Set `inactive_marker_fg` for the dim picker row and `trailing_padding` for the right edge |
| v0.3.11 | `ColorPicker` now has independent FG/BG rows; Enter applies both rows, Space or a row click applies that row and stays open, and Tab follows container focus. `color_picker.glyphs.mode_marker` and `preview_text` were replaced by `edge_lower` and `edge_upper`; `mode_bg`, `mode_fg` and `mode_toggle` bindings became `row_bg` and `row_fg`, with new padding and preview width defaults (issue 359) | Remove the old mode toggle bindings and marker/preview text fields. Use Up/Down to select a row, Left/Right to choose a color, and retain Tab for host focus traversal. Set edge glyphs in spec; fonts without `🮂` can use `▁`/`▔` |
| v0.3.11 | `collector.DefaultRetention` is now a variable loaded from `spec/defaults.yaml` (issue 327) | Use it in runtime expressions; replace uses requiring a Go constant with an application-owned constant |
| v0.3.11 | `DefaultPlaceholder` is now a variable loaded from `spec/defaults.yaml` (issue 324) | Use it in runtime expressions; replace uses requiring a Go constant with an application-owned constant |
| v0.3.11 | `graph.MaxWidth` and `graph.DefaultBackgroundANSI` are now variables loaded from `spec/defaults.yaml` (issue 326) | Use them in runtime expressions; replace uses requiring Go constants with application-owned constants |
| v0.3.3 | Modal overlay capture and temporary mouse grab: overlays implement `ModalTarget` and capture all mouse events while active; backdrop clicks dismiss the overlay as `loom.Handled()` without leaking to underlying widgets. In mouse-off (`"m"`) mode, opening an overlay temporarily engages mouse tracking in the terminal and restores `"m"` on close (issues 303, 304) | No caller workarounds needed; containers and `Pane` route directly to active modal targets. Embed static previews with `Modeless: true` if modal capture is not desired |
| v0.3.3 | `RichTextEdit` hotkey and popover structure: box drawing bound to `ctrl-d` (`^D`) with Enter/Esc exiting box mode; "Draw" nested under "Box" submenu; bottom bar keycaps and status icons clickable (issue 301) | Use `ctrl-d` for box drawing or toggle via the Box submenu |
| v0.3.3 | Default editor and widget styles use `julia256`; inline/full primary-screen panes can use the terminal's last row. `RichTextEditDefaults.HotkeySaveAsBinding` was removed and Save as is menu-only. Popups dismiss on backdrop clicks; dialogs invoke their Cancel button (issue 302) | Apply `Theme("plain")` explicitly to retain plain styling; remove references to the deleted binding field. Set `Popup.DismissOnOutsideClick = false` to retain a popup on backdrop clicks. Hosts route input to `RichTextEdit` first while `ModalOpen()` is true, including mouse events outside its bounds |
| v0.3.3 | Keycaps derive from bindings: the spec `*_key` fields `Hotkey{Files,Box,Screenshot}Key` (editor) and `Hotkey{Help,Save,SaveAs,ViewEdit,Quit}Key` (rich text edit) were removed, `HintEntry.Key` may be empty and then renders `KeyCap(Binding)` (`⌃S`, `⌃⌥S`, `⇧Tab`), menu shortcuts accept the same glyphs, `KeyHelp` renders `KeyCap`, and the Save-as binding changed from `ctrl-shift-s` to `ctrl-alt-s`; the decoder now reports `ESC ^S` and `ESC[27;7;115~` as `ctrl-alt-s` instead of `alt-\x13` (issue 295) | Drop the removed fields (leave `HintEntry.Key` empty or call `loom.KeyCap(binding)`), match `ctrl-alt-s` for Save as, expect `^S` caps to now read `⌃S` in text assertions |
| v0.3.3 | Default quit keys: spec `fallback_quit_keys` is replaced by `quit_keys: [ctrl-q, f10]` and `escape_quits: false`; an unhandled `Esc`, `q` or `ctrl-d` no longer quits a pane, and `LibDefaults.FallbackQuitKeys` became `QuitKeys` (issue 297) | Quit via `^Q`/`F10`, handle `q`/`Esc` in your widget (`QuitResult()`), or set `Pane.EscapeQuits`; use `Pane.OnCloseRequest` to veto or confirm a close and `Pane.Quit()` to close later |
| v0.3.1 | Key decoding: `shift-insert`, `ctrl-insert`, `shift-delete` and `ctrl-delete` are no longer reported as plain `insert`/`delete` (issue 257, 40c153a) | Match the modified key names (`ctrl-insert`, `shift-insert`, `shift-delete`, `ctrl-delete`) where you handled `insert`/`delete` for them |
| v0.3.1 | Key decoding: modified Home/End (`ESC[1;2H`, `ESC[1;5F`, `ESC[1;2~`, `ESC[4;2~`, ...) are no longer reported as plain `home`/`end` (or dropped); they decode as `shift-home`, `ctrl-end`, `alt-home`, `ctrl-shift-end` and so on (issue 263) | Match the modified key names where you handled `home`/`end` for them |
| v0.3.1 | `RichTextEdit`: `ctrl-shift-b` no longer toggles box mode; F5 wraps an active selection in a box and toggles draw mode only without a selection; an open popover consumes arrows, Space and Esc (issue 264) | Bind box drawing to F5 or the popover Draw button; send arrows after closing the popover |
| v0.2.22 | `loom.Style` gained `Italic`, `Strike`, and `Invert` fields (issue 254 M1) | Use keyed `Style` literals or add values to positional literals |
| v0.2.18 | Module path `codeberg.org/ubunatic/loom` → `ubunatic.com/loom` (issue 235) | Rewrite imports, require `ubunatic.com/loom` |
| v0.2.15 | `Widget` lost the bool `HandleKey`/`HandleMouse`; only `ConsumeKey`/`ConsumeMouse` returning `EventResult` remain (9dd183b) | Map results as below |
| v0.2.6 | `EventResult` introduced (issue 126) | — |

Add a row here with every release that breaks callers. New rows start as `Unreleased`; before
`harnez release`, relabel them with the new version (a break makes it a minor bump while on 0.x). At
v0.4.0, 20 rows from v0.2.22–v0.3.11 were still `Unreleased` and were relabelled from
`git tag --contains` of the commit that added each row.

## Module path

- `ubunatic.com/loom` is a vanity path: `https://ubunatic.com/loom?go-get=1` (301 to `/loom/`) serves
  `go-import "ubunatic.com/loom git https://codeberg.org/ubunatic/loom"`. Source: `~/projects/ubunatic.com/loom/index.html`.
- The code stays on Codeberg: repository URLs (`https://codeberg.org/ubunatic/loom`, issues, releases)
  do not change. Tags before v0.2.18 declare the old path, so `go get ubunatic.com/loom` needs ≥ v0.2.18.
- Rewrite only module/import paths, never URLs:
  `perl -pi -e 's{(?<![/@])codeberg\.org/ubunatic/loom}{ubunatic.com/loom}g' <files>`.

## Switching a dependent

1. Rewrite `.go` files and live docs; leave closed `issues/` and dated `docs/studies/` as history.
2. `go mod edit -droprequire codeberg.org/ubunatic/loom`, `go get ubunatic.com/loom@<tag>`, `go mod tidy`.
   Never text-edit `go.sum` or `go.work.sum`: a rewritten line is a checksum for a module that does not exist.
3. Repos that build against the checkout keep it: `replace ubunatic.com/loom => ../loom`.
4. Verify with `GOWORK=off go build ./... && GOWORK=off go vet ./...`: a `go.work` that uses `../loom`
   hides problems with the released module.

## bool → EventResult

In the old API, `HandleKey`/`HandleMouse` returning **`true` meant quit**, not "consumed".

| Old | New |
|---|---|
| `return true` | `return loom.Quit()` |
| `return false`, key was used (navigation, state change) | `return loom.Handled()` |
| `return false`, key not used | `return loom.Ignored()` |
| `return child.HandleKey(e)` | `return child.ConsumeKey(e)` (forward the result unchanged) |
| child confirmed a selection | check `result.Done` (see [Widgets](Widgets.md) §8) |

Pitfalls seen in the migration: mapping old `true` to `Handled()` (q no longer quits), and falling
through to `Ignored()` after a key that changed state, e.g. a wizard step. Add a test that the quit keys
return `Quit` and an unrelated key returns `Ignored`.

## Releasing so dependents can fetch

The Go module zip rejects paths that differ only in case; such a tag can never be fetched (v0.2.16,
issue 234). A test guards tracked paths. After a release, check from a scratch module:
`go mod init x && go get ubunatic.com/loom@<tag> && go build ./...`.
