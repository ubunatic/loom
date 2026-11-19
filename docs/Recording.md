---
title: Recording
weight: 36
---

# Recording

A pane can record the bytes it writes to the terminal as an asciicast v3 file,
so a session can be replayed later. The recording is written by
`ubunatic.com/loom/asciicast`; the pane side is `Pane.SetRecorder`.

## API

- `loom.Recorder` has two methods: `Output(t, b)` for terminal bytes and
  `Resize(t, cols, rows)` for size changes. `*asciicast.Writer` implements it.
- `asciicast.NewWriter(w, Header{Cols, Rows, ...})` writes the header line.
- `(*Writer).Marker(label)` adds a named point in time.
- `(*Writer).Exit(code)` writes the exit event.
- `(*Writer).Close()` flushes and returns the sticky write error, if any.
- `(*Writer).Err()` reports the sticky write error without closing.
- `(*Pane).SetRecorder(r)` starts recording; `nil` stops it.

```go
f, _ := os.OpenFile("session.cast", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
rec := asciicast.NewWriter(f, asciicast.Header{Cols: 80, Rows: 24})
pane.SetRecorder(rec)
pane.Run(root)
pane.Close()
rec.Exit(0)
rec.Close()
f.Close()
```

Error checks are omitted above. `examples/record` shows the full version.

## Close order

1. `Pane.Close` restores the terminal. Its restore sequences are recorded.
2. `Writer.Exit(code)` writes the exit event. It first flushes any held partial
   UTF-8 bytes.
3. `Writer.Close` flushes and seals the writer. Later events are dropped.
4. Close the file.

## SetRecorder contract

- Call `SetRecorder` from the goroutine that calls `Run`, before `Run`.
- While `Run` is active, `SetRecorder` does nothing. Calling it from another
  goroutine during `Run` is a data race and is not supported.
- `SetRecorder` records a `Resize` with the current size at once. Later size
  changes are recorded when they happen. At startup, `Run` records a `Resize`
  only if the size changed since `SetRecorder`.
- Output is teed after the terminal write. Only the bytes the terminal
  accepted are recorded.
- The recorder runs on the `Run` goroutine. `Writer` writes synchronously, so a
  slow `io.Writer` slows every frame.

## Not in the recording

- Input is never recorded: no keys, mouse events or pasted text.
- Writes made in `New` happen before `SetRecorder` and are not recorded. This
  includes the cursor placement and the cursor-position query.
- The zero-width-joiner probe writes are not recorded, so playback shows no
  probe artifacts.
- Output that a `Suspend` callback writes is not recorded, because the child
  writes to the terminal directly. The pane's own leave and resume sequences
  around the callback are recorded.
- Redaction is out of scope. The file holds everything the pane printed,
  including anything a widget showed on screen, such as secrets.

## Files and permissions

- The library takes an `io.Writer`, so the caller chooses the file and its
  mode.
- `examples/record` sets mode `0600` on the file, including a file that already
  existed. It also truncates the file.

## Errors

- A write error is sticky: `Err` reports it, and later events are dropped.
- The pane does not stop on a recorder error.

## Example

```sh
go run ./examples/record [file.cast]
```

Run it in a real terminal, since it needs `/dev/tty`. Press `x` to add a
marker and `q` to quit. The default file is `loom-record.cast`.

## Tests

- `TestRecordReplaysToTheLastFrame` in `pane_record_test.go` replays the
  recording into a `vt` terminal and compares every row of the screen with the
  last frame, in both inline and alternate-screen layouts.
