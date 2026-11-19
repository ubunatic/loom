// Package asciicast writes asciinema asciicast v3 recordings.
//
// A recording is newline-delimited JSON: a header object on the first line,
// then one event per line as [interval, code, data]. Intervals are seconds
// since the previous event. The spec is at
// https://docs.asciinema.org/manual/asciicast/v3/.
//
// The package uses only the standard library.
package asciicast

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"
)

// Header holds the session metadata written as the first line.
type Header struct {
	Cols, Rows     int       // required (v3 term.cols/rows)
	Timestamp      time.Time // zero = omit; a wall-clock label only, not the interval baseline
	Command, Title string    // empty = omit
}

// Writer records events as asciicast v3 lines.
//
// Writes are synchronous: each event is encoded under a mutex and written with
// a single Write call to the underlying io.Writer. A slow writer slows the
// caller. Any write error is sticky: Err reports it, and later events are
// dropped. All methods are safe for concurrent use.
type Writer struct {
	mu        sync.Mutex
	out       io.Writer
	now       func() time.Time
	enc       *json.Encoder // encodes into buf; Encode ends each line with '\n'
	buf       bytes.Buffer  // one line, reused
	start     time.Time     // interval baseline: the clock reading at construction
	last      time.Time     // latest accepted event time; never moves backwards
	emittedMs int64         // cumulative milliseconds already written
	carry     []byte        // incomplete UTF-8 tail of the last Output, at most 3 bytes
	exited    bool
	closed    bool
	err       error
}

// headerWire is the header line in the order the spec documents it.
type headerWire struct {
	Version   int      `json:"version"`
	Term      termWire `json:"term"`
	Timestamp *int64   `json:"timestamp,omitempty"`
	Command   string   `json:"command,omitempty"`
	Title     string   `json:"title,omitempty"`
}

type termWire struct {
	Cols int `json:"cols"`
	Rows int `json:"rows"`
}

// ── Construction ────────────────────────────────────────────────────────

// NewWriter writes the header line to w and returns a Writer. Event intervals
// are measured from the moment NewWriter is called. Check Err for a header
// write failure.
func NewWriter(w io.Writer, h Header) *Writer {
	return newWriter(w, h, time.Now)
}

// newWriter is NewWriter with an injectable clock, for deterministic tests.
func newWriter(out io.Writer, h Header, now func() time.Time) *Writer {
	w := &Writer{out: out, now: now}
	w.enc = json.NewEncoder(&w.buf)
	w.enc.SetEscapeHTML(false) // keep <, > and & readable in the output
	w.start = now()
	w.last = w.start

	hw := headerWire{
		Version: 3,
		Term:    termWire{Cols: h.Cols, Rows: h.Rows},
		Command: h.Command,
		Title:   h.Title,
	}
	if !h.Timestamp.IsZero() {
		ts := h.Timestamp.Unix()
		hw.Timestamp = &ts
	}
	w.writeLine(hw)
	return w
}

// ── Events ──────────────────────────────────────────────────────────────

// Output records the program output b at time t. Empty b records nothing.
//
// A UTF-8 sequence split across calls is joined: an incomplete sequence at the
// end of b is held until the next Output. Exit and Close flush a held tail as
// one event, where invalid bytes become U+FFFD.
func (w *Writer) Output(t time.Time, b []byte) {
	if len(b) == 0 {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.carry) > 0 {
		b = append(w.carry, b...)
		w.carry = nil
	}
	b, w.carry = splitIncompleteTail(b)
	if len(b) == 0 {
		return
	}
	w.emit(t, "o", string(b))
}

// splitIncompleteTail splits b into the bytes to emit now and an incomplete
// UTF-8 sequence at its end, at most utf8.UTFMax-1 bytes. The tail is a copy,
// so the caller may reuse b.
func splitIncompleteTail(b []byte) (head, tail []byte) {
	for k := 1; k < utf8.UTFMax && k <= len(b); k++ {
		c := b[len(b)-k]
		if c&0xC0 == 0x80 { // continuation byte: keep looking for its lead
			continue
		}
		if c >= 0xC0 && !utf8.FullRune(b[len(b)-k:]) {
			return b[:len(b)-k], append([]byte(nil), b[len(b)-k:]...)
		}
		break
	}
	return b, nil
}

// flushTail emits a held incomplete sequence as one event at time t. The caller
// holds w.mu.
func (w *Writer) flushTail(t time.Time) {
	if len(w.carry) == 0 {
		return
	}
	tail := w.carry
	w.carry = nil
	w.emit(t, "o", string(tail))
}

// Resize records a terminal size change at time t.
func (w *Writer) Resize(t time.Time, cols, rows int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.emit(t, "r", fmt.Sprintf("%dx%d", cols, rows))
}

// Marker records a labelled marker at the current time. An empty label is
// allowed. Marker is safe to call from any goroutine.
func (w *Writer) Marker(label string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.emit(w.now(), "m", label)
}

// Exit records the exit status of the child process at the current time.
// Only the first call writes an event.
func (w *Writer) Exit(code int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.exited {
		return
	}
	w.exited = true
	w.flushTail(w.now())
	w.emit(w.now(), "x", strconv.Itoa(code))
}

// Close stops recording: later events are dropped. A held UTF-8 tail is written
// first. Close returns the first write error, if any, and it is idempotent. It
// does not close the underlying writer.
func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.closed {
		w.flushTail(w.now())
	}
	w.closed = true
	return w.err
}

// Err returns the first write error, or nil.
func (w *Writer) Err() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.err
}

// ── Encoding ────────────────────────────────────────────────────────────

// emit writes one event line. It does nothing after Close or a write error.
// The caller holds w.mu.
func (w *Writer) emit(t time.Time, code, data string) {
	if w.closed || w.err != nil {
		return
	}
	w.writeLine([]any{json.RawMessage(w.interval(t)), code, data})
}

// writeLine encodes v as one JSON line and writes it with a single Write call.
// It records the first error as sticky. The caller holds w.mu, or the Writer is
// not yet shared.
func (w *Writer) writeLine(v any) {
	w.buf.Reset()
	if err := w.enc.Encode(v); err != nil {
		w.setErr(err)
		return
	}
	n, err := w.out.Write(w.buf.Bytes())
	if err == nil && n < w.buf.Len() {
		err = io.ErrShortWrite
	}
	if err != nil {
		w.setErr(err)
	}
}

// setErr keeps the first error only.
func (w *Writer) setErr(err error) {
	if w.err == nil {
		w.err = err
	}
}

// interval returns the interval since the previous event as a JSON number with
// exactly three decimals, for example "1.500". The caller holds w.mu.
//
// Error diffusion: the rounding applies to the cumulative elapsed time, not to
// each delta. Every event's cumulative value is round(elapsed since start), so
// the emitted intervals always sum to round(elapsed) at the latest event. The
// error stays within half a millisecond however many events there are. Per-event
// rounding would instead drift: 1000 events of 0.4 ms would sum to 0, not 400 ms.
//
// Times earlier than the previous event are clamped to it, so a negative
// interval becomes 0 (for example, when goroutines race). This also keeps the
// cumulative time monotonic.
func (w *Writer) interval(t time.Time) string {
	if t.Before(w.last) {
		t = w.last
	}
	w.last = t
	cumMs := roundMs(t.Sub(w.start))
	ms := cumMs - w.emittedMs
	w.emittedMs = cumMs
	return fmt.Sprintf("%d.%03d", ms/1000, ms%1000)
}

// roundMs rounds d to the nearest whole millisecond, with halves rounded up.
// It works on integer nanoseconds, so there is no float error. d is never
// negative, because interval clamps times to the baseline.
func roundMs(d time.Duration) int64 {
	return (d.Nanoseconds() + 500_000) / 1_000_000
}
