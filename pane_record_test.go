// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"ubunatic.com/loom/asciicast"
	"ubunatic.com/loom/internal/ptytest"
	"ubunatic.com/loom/terminal"
	"ubunatic.com/loom/vt"
)

// The asciicast writer is the Recorder this package is built for. This fails to
// compile if its method set drifts from the interface.
var _ Recorder = (*asciicast.Writer)(nil)

// ── Fakes and waits ─────────────────────────────────────────────────────

// recEvent is one recorded event: kind "o" carries data, kind "r" carries a size.
type recEvent struct {
	kind       string
	data       string
	cols, rows int
}

// memRecorder is a fake Recorder. It keeps events under a mutex and wakes
// waiters through notify (capacity 1), so tests wait on conditions, not sleeps.
// When gate is set, Output signals entered and then blocks until gate closes.
type memRecorder struct {
	mu      sync.Mutex
	events  []recEvent
	notify  chan struct{}
	gate    chan struct{}
	entered chan struct{}
}

func newMemRecorder() *memRecorder {
	return &memRecorder{notify: make(chan struct{}, 1)}
}

func (r *memRecorder) wake() {
	select {
	case r.notify <- struct{}{}:
	default:
	}
}

func (r *memRecorder) Output(_ time.Time, b []byte) {
	if r.gate != nil {
		select {
		case r.entered <- struct{}{}:
		default:
		}
		<-r.gate
	}
	r.mu.Lock()
	r.events = append(r.events, recEvent{kind: "o", data: string(b)})
	r.mu.Unlock()
	r.wake()
}

func (r *memRecorder) Resize(_ time.Time, cols, rows int) {
	r.mu.Lock()
	r.events = append(r.events, recEvent{kind: "r", cols: cols, rows: rows})
	r.mu.Unlock()
	r.wake()
}

func (r *memRecorder) snapshot() []recEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]recEvent(nil), r.events...)
}

// output is the concatenated data of every "o" event.
func (r *memRecorder) output() string {
	return joinOutput(r.snapshot())
}

// await returns the recorded events once ok accepts them.
func (r *memRecorder) await(t *testing.T, what string, ok func([]recEvent) bool) []recEvent {
	t.Helper()
	var evs []recEvent
	waitCond(t, r.notify, what, func() bool {
		evs = r.snapshot()
		return ok(evs)
	})
	return evs
}

// ptyTap drains the pty master on its own goroutine, so frames never block on a
// full pty buffer, and keeps every byte. eof is set once the slave is closed and
// the buffer is empty.
type ptyTap struct {
	mu     sync.Mutex
	buf    []byte
	eof    bool
	notify chan struct{}
}

func tapPTY(master *os.File) *ptyTap {
	tap := &ptyTap{notify: make(chan struct{}, 1)}
	go func() {
		chunk := make([]byte, 4096)
		for {
			n, err := master.Read(chunk)
			tap.mu.Lock()
			tap.buf = append(tap.buf, chunk[:n]...)
			tap.eof = err != nil
			tap.mu.Unlock()
			select {
			case tap.notify <- struct{}{}:
			default:
			}
			if err != nil {
				return
			}
		}
	}()
	return tap
}

func (tap *ptyTap) bytes() string {
	tap.mu.Lock()
	defer tap.mu.Unlock()
	return string(tap.buf)
}

// waitCond returns once ok reports true. It rechecks each time notify fires and
// fails the test at the race-scaled deadline. It never sleeps.
func waitCond(t *testing.T, notify <-chan struct{}, what string, ok func() bool) {
	t.Helper()
	deadline := time.NewTimer(2 * time.Second * ptytest.RaceFactor)
	defer deadline.Stop()
	for !ok() {
		select {
		case <-notify:
		case <-deadline.C:
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// waitSignal returns once ch is signalled or closed, and fails at the deadline.
func waitSignal(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	deadline := time.NewTimer(2 * time.Second * ptytest.RaceFactor)
	defer deadline.Stop()
	select {
	case <-ch:
	case <-deadline.C:
		t.Fatalf("timed out waiting for %s", what)
	}
}

func joinOutput(evs []recEvent) string {
	var b strings.Builder
	for _, ev := range evs {
		if ev.kind == "o" {
			b.WriteString(ev.data)
		}
	}
	return b.String()
}

func countResizes(evs []recEvent, cols, rows int) int {
	n := 0
	for _, ev := range evs {
		if ev.kind == "r" && ev.cols == cols && ev.rows == rows {
			n++
		}
	}
	return n
}

// hasOutput reports whether the recorded output contains needle.
func hasOutput(needle string) func([]recEvent) bool {
	return func(evs []recEvent) bool { return strings.Contains(joinOutput(evs), needle) }
}

// requireOrdered fails unless enter occurs in out and leave occurs after it.
func requireOrdered(t *testing.T, out, enter, leave string) {
	t.Helper()
	i := strings.Index(out, enter)
	j := strings.LastIndex(out, leave)
	if i < 0 || j < i {
		t.Errorf("output lacks %q followed by %q", enter, leave)
	}
}

// ── Pane harness ────────────────────────────────────────────────────────

// recordTestWidget draws its width, so a resize shows in the next frame, and
// quits on q. onKey, when set, sees each key before the default handling.
type recordTestWidget struct {
	onKey func(e KeyEvent)
}

func (w recordTestWidget) Draw(c *Canvas, _ Rect) {
	c.Write(0, 0, fmt.Sprintf("cols %d", c.Cols()), Style{})
}

func (w recordTestWidget) ConsumeMouse(MouseEvent) EventResult { return Ignored() }

func (w recordTestWidget) ConsumeKey(e KeyEvent) EventResult {
	if w.onKey != nil {
		w.onKey(e)
	}
	if e.Key == "q" || e.Text == "q" {
		return QuitResult()
	}
	return Ignored()
}

// newRecordedPane returns an inline Pane on a fresh pty sized width x height,
// recording to rec, and the pty tap. The pane sits at row 5 with 10 rows, which
// fits every test terminal, so its frames start with ESC[5;1H.
func newRecordedPane(t *testing.T, width, height int, rec Recorder) (*Pane, *os.File, *ptyTap) {
	t.Helper()
	return newRecordedPaneIn(t, width, height, rec, ScreenInline)
}

// newRecordedPaneIn is newRecordedPane in the given layout. An inline pane sets
// InlineOnly, so auto full screen cannot move it to the alternate screen.
func newRecordedPaneIn(t *testing.T, width, height int, rec Recorder, mode ScreenMode) (*Pane, *os.File, *ptyTap) {
	t.Helper()
	master, slave := openPTY(t)
	setPTYSize(t, master, width, height)
	p := &Pane{
		tty:                slave,
		fd:                 int(slave.Fd()),
		startRow:           5,
		rows:               10,
		wantRows:           10,
		cols:               width,
		ResizeConfig:       DefaultResizeConfig(),
		InlineOnly:         mode == ScreenInline,
		WidthGuardDuration: 30 * time.Millisecond,
	}
	p.SetScreenMode(mode)
	p.SetRecorder(rec)
	return p, master, tapPTY(master)
}

// layouts are the pane kinds the recording tests pin. Each has its own first
// frame cursor move and its own reset at close.
var layouts = []struct {
	name  string
	mode  ScreenMode
	frame string // the cursor move that starts a frame
	row   int    // the 1-based terminal row of the frame's first line
	reset string // what close writes last
}{
	{name: "inline", mode: ScreenInline, frame: "\x1b[5;1H", row: 5, reset: terminal.Reset(false)},
	{name: "alt", mode: ScreenAlt, frame: "\x1b[1;1H", row: 1, reset: terminal.Reset(true)},
}

// startRun runs p with w on its own goroutine and returns the Run result.
func startRun(p *Pane, w Widget) <-chan error {
	errc := make(chan error, 1)
	go func() { errc <- p.Run(w) }()
	return errc
}

func sendKey(t *testing.T, master *os.File, key string) {
	t.Helper()
	if _, err := master.Write([]byte(key)); err != nil {
		t.Fatalf("write %q: %v", key, err)
	}
}

// waitRun fails unless Run returns nil before the deadline.
func waitRun(t *testing.T, errc <-chan error) {
	t.Helper()
	deadline := time.NewTimer(3 * time.Second * ptytest.RaceFactor)
	defer deadline.Stop()
	select {
	case err := <-errc:
		if err != nil {
			t.Fatalf("Pane.Run: %v", err)
		}
	case <-deadline.C:
		t.Fatal("timed out waiting for Run to return")
	}
}

// ── Recording ───────────────────────────────────────────────────────────

// TestRecordRunStartResize: the size changes between SetRecorder and Run. Run
// records the new size before its first frame.
func TestRecordRunStartResize(t *testing.T) {
	rec := newMemRecorder()
	p, master, _ := newRecordedPane(t, 80, 24, rec)
	setPTYSize(t, master, 100, 30)
	errc := startRun(p, recordTestWidget{})

	evs := rec.await(t, "a frame at 100 columns", hasOutput("cols 100"))
	resize, frame := -1, -1
	for i, ev := range evs {
		if ev == (recEvent{kind: "r", cols: 100, rows: 30}) && resize < 0 {
			resize = i
		}
		if ev.kind == "o" && frame < 0 && strings.Contains(ev.data, "cols 100") {
			frame = i
		}
	}
	if resize < 0 || resize > frame {
		t.Fatalf("events = %+v, want r 100x30 before the first frame at 100 columns", evs)
	}
	if n := countResizes(evs, 100, 30); n != 1 {
		t.Errorf("got %d start resize events, want 1", n)
	}
	sendKey(t, master, "q")
	waitRun(t, errc)
}

// TestRecordFrameCarriesCursorMove: the first frame text is written right after
// the frame's own cursor move to the pane's first row, with at most a row erase
// between them. An earlier move elsewhere in the stream does not count. In the
// alternate-screen layout the frame comes after the enter sequence.
func TestRecordFrameCarriesCursorMove(t *testing.T) {
	for _, l := range layouts {
		t.Run(l.name, func(t *testing.T) {
			rec := newMemRecorder()
			p, master, _ := newRecordedPaneIn(t, 80, 24, rec, l.mode)
			errc := startRun(p, recordTestWidget{})

			rec.await(t, "a frame", hasOutput("cols 80"))
			sendKey(t, master, "q")
			waitRun(t, errc)
			p.Close()
			out := rec.output()
			text := strings.Index(out, "cols 80")
			if text < 0 {
				t.Fatal("no frame text in the recording")
			}
			before := out[:text]
			if !strings.HasSuffix(before, l.frame) && !strings.HasSuffix(before, l.frame+"\x1b[K") {
				t.Errorf("frame text at %d is not written right after %q; the %d bytes before it end %q",
					text, l.frame, len(before), before[max(0, len(before)-16):])
			}
			if l.mode == ScreenAlt {
				if enter := strings.Index(out, "\x1b[?1049h"); enter < 0 || enter > text {
					t.Errorf("alternate screen enter at %d does not come before the frame text at %d", enter, text)
				}
			}
		})
	}
}

// TestRecordAltScreen: the enter and leave sequences for the alternate screen
// are both recorded, in that order.
func TestRecordAltScreen(t *testing.T) {
	rec := newMemRecorder()
	p, master, _ := newRecordedPane(t, 80, 24, rec)
	p.ResizeConfig.AltScreen = true
	errc := startRun(p, recordTestWidget{})

	rec.await(t, "the alternate screen enter", hasOutput("\x1b[?1049h"))
	sendKey(t, master, "q")
	waitRun(t, errc)
	p.Close()
	requireOrdered(t, rec.output(), "\x1b[?1049h", "\x1b[?1049l")
}

// TestRecordModeToggles: mouse and bracketed-paste mode changes are recorded,
// each enabled and then disabled.
func TestRecordModeToggles(t *testing.T) {
	rec := newMemRecorder()
	p, master, _ := newRecordedPane(t, 80, 24, rec)
	p.EnableMouseClicks() // writes before Run are recorded too
	errc := startRun(p, recordTestWidget{})

	rec.await(t, "bracketed paste on", hasOutput("\x1b[?2004h"))
	sendKey(t, master, "q")
	waitRun(t, errc)
	p.Close()
	out := rec.output()
	requireOrdered(t, out, "\x1b[?1000h", "\x1b[?1000l")
	requireOrdered(t, out, "\x1b[?2004h", "\x1b[?2004l")
}

// TestRecordFirstEventIsResize: the first recorded event is the Resize that
// SetRecorder sends, even when a write comes before Run. In the alternate-screen
// layout the layout switch comes after it too.
func TestRecordFirstEventIsResize(t *testing.T) {
	for _, l := range layouts {
		t.Run(l.name, func(t *testing.T) {
			rec := newMemRecorder()
			p, master, _ := newRecordedPaneIn(t, 80, 24, rec, l.mode)
			p.EnableMouseClicks() // a tty write after SetRecorder and before Run
			errc := startRun(p, recordTestWidget{})

			rec.await(t, "a frame", hasOutput("cols 80"))
			sendKey(t, master, "q")
			waitRun(t, errc)
			evs := rec.snapshot()
			if len(evs) == 0 || evs[0] != (recEvent{kind: "r", cols: 80, rows: 24}) {
				t.Errorf("first event = %+v, want a Resize to 80x24", evs[:min(1, len(evs))])
			}
		})
	}
}

// TestRecordResizeOnce: one real resize gives one Resize event. The one from
// SetRecorder and the resize are the only two.
func TestRecordResizeOnce(t *testing.T) {
	rec := newMemRecorder()
	p, master, _ := newRecordedPane(t, 80, 24, rec)
	errc := startRun(p, recordTestWidget{})

	rec.await(t, "the 80-column frame", hasOutput("cols 80"))
	setPTYSize(t, master, 100, 30)
	rec.await(t, "one resize event to 100x30", func(evs []recEvent) bool {
		return countResizes(evs, 100, 30) == 1
	})
	rec.await(t, "a frame at 100 columns", hasOutput("cols 100"))
	sendKey(t, master, "q")
	waitRun(t, errc)
	p.Close()

	var resizes []recEvent
	for _, ev := range rec.snapshot() {
		if ev.kind == "r" {
			resizes = append(resizes, ev)
		}
	}
	want := []recEvent{{kind: "r", cols: 80, rows: 24}, {kind: "r", cols: 100, rows: 30}}
	if len(resizes) != len(want) || resizes[0] != want[0] || resizes[1] != want[1] {
		t.Errorf("resize events = %+v, want %+v", resizes, want)
	}
}

// TestRecordCloseWritesCaptured: the reset written at close reaches the recorder,
// exactly as terminal.Restore writes it for the pane's layout. Only the alt
// layout enters the alternate screen.
func TestRecordCloseWritesCaptured(t *testing.T) {
	for _, l := range layouts {
		t.Run(l.name, func(t *testing.T) {
			rec := newMemRecorder()
			p, master, _ := newRecordedPaneIn(t, 80, 24, rec, l.mode)
			errc := startRun(p, recordTestWidget{})

			rec.await(t, "a frame", hasOutput("cols 80"))
			sendKey(t, master, "q")
			waitRun(t, errc)
			p.Close()
			out := rec.output()
			if !strings.HasSuffix(out, l.reset) {
				t.Errorf("recorded output ends %q, want exactly the reset %q", out[max(0, len(out)-40):], l.reset)
			}
			if entered := strings.Contains(out, "\x1b[?1049h"); entered != (l.mode == ScreenAlt) {
				t.Errorf("alternate screen entered = %v, want %v", entered, l.mode == ScreenAlt)
			}
		})
	}
}

// TestRecordSlowRecorderEndsRun: a recorder that blocks on Output delays the
// frame, not the shutdown. Run still returns nil once the recorder releases.
func TestRecordSlowRecorderEndsRun(t *testing.T) {
	rec := newMemRecorder()
	rec.gate = make(chan struct{})
	rec.entered = make(chan struct{}, 1)
	p, master, _ := newRecordedPane(t, 80, 24, rec)
	errc := startRun(p, recordTestWidget{})

	waitSignal(t, rec.entered, "the recorder to block on its first write")
	sendKey(t, master, "q")
	close(rec.gate)
	waitRun(t, errc)
	p.Close()
}

// TestSetRecorderWhileRunningIsNoop: SetRecorder from a key handler does not
// replace the recorder. The second recorder gets nothing.
func TestSetRecorderWhileRunningIsNoop(t *testing.T) {
	first, second := newMemRecorder(), newMemRecorder()
	p, master, _ := newRecordedPane(t, 80, 24, first)
	w := recordTestWidget{onKey: func(e KeyEvent) {
		if e.Key == "x" || e.Text == "x" {
			p.SetRecorder(second)
		}
	}}
	errc := startRun(p, w)

	first.await(t, "a frame", hasOutput("cols 80"))
	sendKey(t, master, "x")
	sendKey(t, master, "q") // keys arrive in order, so "x" is handled first
	waitRun(t, errc)
	p.Close()
	if n := len(second.snapshot()); n != 0 {
		t.Errorf("second recorder got %d events, want 0", n)
	}
	if out := first.output(); !strings.HasSuffix(out, terminal.Reset(false)) {
		t.Errorf("first recorder stopped receiving output; it ends %q", out[max(0, len(out)-40):])
	}
}

// TestRecordingCoversEveryTTYWrite: every byte the pane writes is recorded, in
// order, in both layouts. Mouse mode, a resize and close all write.
func TestRecordingCoversEveryTTYWrite(t *testing.T) {
	for _, l := range layouts {
		t.Run(l.name, func(t *testing.T) {
			rec := newMemRecorder()
			p, master, tap := newRecordedPaneIn(t, 80, 24, rec, l.mode)
			p.EnableMouseClicks()
			errc := startRun(p, recordTestWidget{})

			rec.await(t, "a frame", hasOutput("cols 80"))
			setPTYSize(t, master, 100, 30)
			rec.await(t, "a frame at 100 columns", hasOutput("cols 100"))
			sendKey(t, master, "q")
			waitRun(t, errc)
			p.Close()

			// Close makes the master read EOF once the buffered bytes are drained,
			// so the tap holds the whole stream.
			waitCond(t, tap.notify, "the pty to reach EOF", func() bool {
				tap.mu.Lock()
				defer tap.mu.Unlock()
				return tap.eof
			})
			if got, want := tap.bytes(), rec.output(); got != want {
				t.Errorf("the terminal received %d bytes, the recorder %d; the streams differ", len(got), len(want))
			}
		})
	}
}

// TestRecordReplaysToTheLastFrame: the recording, replayed into a vt terminal of
// the pane's size, shows the last frame the widget drew, in both layouts.
func TestRecordReplaysToTheLastFrame(t *testing.T) {
	for _, l := range layouts {
		t.Run(l.name, func(t *testing.T) {
			var cast bytes.Buffer
			w := asciicast.NewWriter(&cast, asciicast.Header{Cols: 100, Rows: 30})
			p, master, tap := newRecordedPaneIn(t, 80, 24, w, l.mode)
			setPTYSize(t, master, 100, 30)
			errc := startRun(p, recordTestWidget{})

			waitCond(t, tap.notify, "a frame at 100 columns", func() bool {
				return strings.Contains(tap.bytes(), "cols 100")
			})
			sendKey(t, master, "q")
			waitRun(t, errc)
			// Replay before Close: close clears the inline rows and resets the
			// terminal, which is not part of the last frame. The widget draws its
			// text on the frame's first row and nothing else, so every other row
			// of the replayed screen must be blank.
			screen := replayCast(t, cast.String(), 100, 30)
			want := make([]string, 30)
			want[l.row-1] = "cols 100"
			if len(screen) != len(want) {
				t.Fatalf("replayed screen has %d rows, want %d", len(screen), len(want))
			}
			for i := range want {
				if screen[i] != want[i] {
					t.Errorf("replayed row %d = %q, want %q", i+1, screen[i], want[i])
				}
			}
			p.Close()
		})
	}
}

// replayCast feeds the output events of an asciicast v3 stream into a vt terminal
// of the given size and returns its screen rows.
func replayCast(t *testing.T, cast string, cols, rows int) []string {
	t.Helper()
	term := vt.NewVT(cols, rows)
	for i, line := range strings.Split(strings.TrimSuffix(cast, "\n"), "\n") {
		if i == 0 {
			continue // the header
		}
		var ev []any
		if err := json.Unmarshal([]byte(line), &ev); err != nil || len(ev) != 3 {
			t.Fatalf("event line %q: %v", line, err)
		}
		if code, _ := ev[1].(string); code == "o" {
			data, _ := ev[2].(string)
			_, _ = term.Write([]byte(data))
		}
	}
	return term.Screen()
}

// ── No-PTY checks ───────────────────────────────────────────────────────

// TestNilRecorderAddsNoAllocation: with no recorder, a write through the pane
// allocates no more than a direct write to the tty.
func TestNilRecorderAddsNoAllocation(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "tty")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	p := &Pane{tty: f}
	const s = "x"
	direct := testing.AllocsPerRun(100, func() { _, _ = f.WriteString(s) })
	viaPane := testing.AllocsPerRun(100, func() { _, _ = p.write(s) })
	if viaPane > direct {
		t.Errorf("pane write allocates %.0f per call, direct write %.0f", viaPane, direct)
	}
}

// TestSetRecorderNilKeepsSize: SetRecorder(nil) stops recording and leaves the
// pane's size alone. The terminal here is 100x30, so reading it would show.
func TestSetRecorderNilKeepsSize(t *testing.T) {
	master, slave := openPTY(t)
	setPTYSize(t, master, 100, 30)
	p := &Pane{tty: slave, fd: int(slave.Fd()), cols: 80, termRows: 24}
	p.SetRecorder(nil)
	if p.cols != 80 || p.termRows != 24 {
		t.Errorf("after SetRecorder(nil) the size is %dx%d, want 80x24 kept", p.cols, p.termRows)
	}
}

// TestRecordSizeDedupe: SetRecorder sends the first Resize. Later sends happen
// only when the cols or rows differ from the last one sent.
func TestRecordSizeDedupe(t *testing.T) {
	rec := newMemRecorder()
	p := &Pane{cols: 80, termRows: 24}
	p.SetRecorder(rec)  // no tty, so the size stays as set; sends the first Resize
	p.recordSize(false) // unchanged: nothing
	p.cols = 100
	p.recordSize(false) // cols changed
	p.recordSize(false) // unchanged again
	p.termRows = 30
	p.recordSize(false) // rows changed
	want := []recEvent{
		{kind: "r", cols: 80, rows: 24},
		{kind: "r", cols: 100, rows: 24},
		{kind: "r", cols: 100, rows: 30},
	}
	got := rec.snapshot()
	if len(got) != len(want) {
		t.Fatalf("events = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("event %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}
