package asciicast

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strings"
	"sync"
	"testing"
	"time"
)

// hdrPlain is the header for Header{Cols: 80, Rows: 24} with no optional fields.
const hdrPlain = `{"version":3,"term":{"cols":80,"rows":24}}`

// lines joins its arguments, each followed by a newline, as the writer emits them.
func lines(ss ...string) string {
	var b strings.Builder
	for _, s := range ss {
		b.WriteString(s)
		b.WriteByte('\n')
	}
	return b.String()
}

// fakeClock is deterministic: now changes only when a test sets it.
type fakeClock struct {
	t0  time.Time
	now time.Time
}

func newFakeClock() *fakeClock {
	t0 := time.Unix(1700000000, 0)
	return &fakeClock{t0: t0, now: t0}
}

// at sets the clock to t0+d and returns the new time.
func (c *fakeClock) at(d time.Duration) time.Time {
	c.now = c.t0.Add(d)
	return c.now
}

// Now is the clock function handed to newWriter.
func (c *fakeClock) Now() time.Time { return c.now }

// failWriter fails every write and counts the calls.
type failWriter struct {
	calls int
	err   error
}

func (f *failWriter) Write(p []byte) (int, error) {
	f.calls++
	return 0, f.err
}

// shortWriter claims one byte less than it was given, with no error.
type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }

// ── Header ──────────────────────────────────────────────────────────────

func TestHeader(t *testing.T) {
	ts := time.Unix(1700000000, 0)
	tests := []struct {
		name string
		h    Header
		want string
	}{
		{
			name: "required fields only",
			h:    Header{Cols: 80, Rows: 24},
			want: hdrPlain,
		},
		{
			name: "title only",
			h:    Header{Cols: 80, Rows: 24, Title: "x"},
			want: `{"version":3,"term":{"cols":80,"rows":24},"title":"x"}`,
		},
		{
			name: "all optional fields",
			h:    Header{Cols: 80, Rows: 24, Timestamp: ts, Command: "taia", Title: "demo"},
			want: `{"version":3,"term":{"cols":80,"rows":24},"timestamp":1700000000,"command":"taia","title":"demo"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			newWriter(&buf, tt.h, newFakeClock().Now)
			if got, want := buf.String(), lines(tt.want); got != want {
				t.Errorf("header:\n got %q\nwant %q", got, want)
			}
		})
	}
}

// ── Event lines ─────────────────────────────────────────────────────────

func TestEventLines(t *testing.T) {
	tests := []struct {
		name  string
		steps func(t *testing.T, w *Writer, c *fakeClock)
		want  []string // event lines, after the header
	}{
		{
			name: "output, marker, resize and exit with exact lines",
			steps: func(_ *testing.T, w *Writer, c *fakeClock) {
				w.Output(c.at(1500*time.Millisecond), []byte("hi"))
				w.Marker("turn 1") // same clock reading as the output: 0.000
				w.Resize(c.at(2000*time.Millisecond), 100, 30)
				w.Output(c.at(2000*time.Millisecond), []byte("\x1b[2J<&>"))
				w.Output(c.at(2500*time.Millisecond), []byte{0xff})
				c.at(3000 * time.Millisecond) // Exit has no time argument: it reads the clock
				w.Exit(0)
			},
			want: []string{
				`[1.500,"o","hi"]`,
				`[0.000,"m","turn 1"]`,
				`[0.500,"r","100x30"]`,
				`[0.000,"o","\u001b[2J<&>"]`,
				`[0.500,"o","�"]`,
				`[0.500,"x","0"]`,
			},
		},
		{
			name: "empty marker label",
			steps: func(_ *testing.T, w *Writer, c *fakeClock) {
				w.Marker("")
			},
			want: []string{`[0.000,"m",""]`},
		},
		{
			name: "negative interval is clamped to 0 and the clock keeps moving forward",
			steps: func(_ *testing.T, w *Writer, c *fakeClock) {
				w.Output(c.at(5*time.Second), []byte("a"))
				w.Output(c.at(4*time.Second), []byte("b"))
				w.Output(c.at(6*time.Second), []byte("c"))
			},
			want: []string{
				`[5.000,"o","a"]`,
				`[0.000,"o","b"]`,
				`[1.000,"o","c"]`,
			},
		},
		{
			name: "empty output records nothing and does not move the clock",
			steps: func(_ *testing.T, w *Writer, c *fakeClock) {
				w.Output(c.at(time.Second), nil)
				w.Output(c.at(2*time.Second), []byte("x"))
			},
			want: []string{`[2.000,"o","x"]`},
		},
		{
			name: "exit is written once",
			steps: func(_ *testing.T, w *Writer, c *fakeClock) {
				w.Exit(0) // at t0 + 0s
				w.Exit(1)
			},
			want: []string{`[0.000,"x","0"]`},
		},
		{
			name: "nothing is written after Close",
			steps: func(t *testing.T, w *Writer, c *fakeClock) {
				w.Output(c.at(time.Second), []byte("a"))
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
				w.Output(c.at(2*time.Second), []byte("b"))
				w.Marker("m")
				w.Exit(0)
			},
			want: []string{`[1.000,"o","a"]`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clk := newFakeClock()
			var buf bytes.Buffer
			w := newWriter(&buf, Header{Cols: 80, Rows: 24}, clk.Now)
			tt.steps(t, w, clk)
			if got, want := buf.String(), lines(append([]string{hdrPlain}, tt.want...)...); got != want {
				t.Errorf("output:\n got %q\nwant %q", got, want)
			}
		})
	}
}

// ── Interval accuracy ───────────────────────────────────────────────────

// TestIntervalDrift checks that the cumulative rounded time tracks the real
// elapsed time. The 0.4 ms case is the one that fails under naive per-event
// rounding (every delta rounds to 0, so the sum would be 0 instead of 400 ms).
func TestIntervalDrift(t *testing.T) {
	tests := []struct {
		name      string
		step      time.Duration
		n         int
		wantSumMs int64
	}{
		{name: "1.0004 ms steps track real time", step: 1000400 * time.Nanosecond, n: 1000, wantSumMs: 1000},
		{name: "0.4 ms steps sum to 400 ms, not 0", step: 400 * time.Microsecond, n: 1000, wantSumMs: 400},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clk := newFakeClock()
			var buf bytes.Buffer
			w := newWriter(&buf, Header{Cols: 80, Rows: 24}, clk.Now)
			for range tt.n {
				clk.now = clk.now.Add(tt.step)
				w.Output(clk.now, []byte("x"))
			}
			events := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")[1:]
			if len(events) != tt.n {
				t.Fatalf("got %d event lines, want %d", len(events), tt.n)
			}
			var sumMs int64
			for _, line := range events {
				var ev []json.RawMessage
				if err := json.Unmarshal([]byte(line), &ev); err != nil {
					t.Fatalf("event %q is not JSON: %v", line, err)
				}
				var sec float64
				if err := json.Unmarshal(ev[0], &sec); err != nil {
					t.Fatalf("interval in %q is not a number: %v", line, err)
				}
				sumMs += int64(math.Round(sec * 1000))
			}
			if sumMs != tt.wantSumMs {
				t.Errorf("sum of intervals = %d ms, want %d ms", sumMs, tt.wantSumMs)
			}
			elapsed := time.Duration(tt.n) * tt.step
			// Rounding the cumulative time keeps the error within half a millisecond.
			const bound = 500 * time.Microsecond
			if d := time.Duration(sumMs)*time.Millisecond - elapsed; d > bound || d < -bound {
				t.Errorf("sum %v differs from real elapsed %v by %v, want within %v", time.Duration(sumMs)*time.Millisecond, elapsed, d, bound)
			}
		})
	}
}

// ── Encoding ────────────────────────────────────────────────────────────

func TestInvalidUTF8StaysValidJSON(t *testing.T) {
	clk := newFakeClock()
	var buf bytes.Buffer
	w := newWriter(&buf, Header{Cols: 80, Rows: 24}, clk.Now)
	w.Output(clk.at(0), []byte("a\xffb\xc3"))
	// The trailing \xc3 is an incomplete sequence: it is held, not emitted.
	if got, want := buf.String(), lines(hdrPlain, `[0.000,"o","a�b"]`); got != want {
		t.Errorf("before Close:\n got %q\nwant %q", got, want)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close() = %v", err)
	}
	want := lines(hdrPlain, `[0.000,"o","a�b"]`, `[0.000,"o","�"]`)
	if got := buf.String(); got != want {
		t.Errorf("output:\n got %q\nwant %q", got, want)
	}
	for _, line := range strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n") {
		if !json.Valid([]byte(line)) {
			t.Errorf("line %q is not valid JSON", line)
		}
	}
}

// TestUTF8CarryJoinsSplitRunes splits one 4-byte emoji across Output calls.
// The writer holds the incomplete prefix, so the result is one intact event.
func TestUTF8CarryJoinsSplitRunes(t *testing.T) {
	tests := []struct {
		name  string
		parts []string // F0 9F 98 80 is the emoji
	}{
		{name: "split 1+3", parts: []string{"\xf0", "\x9f\x98\x80"}},
		{name: "split 2+2", parts: []string{"\xf0\x9f", "\x98\x80"}},
		{name: "split 3+1", parts: []string{"\xf0\x9f\x98", "\x80"}},
		{name: "split 1+1+2", parts: []string{"\xf0", "\x9f", "\x98\x80"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clk := newFakeClock()
			var buf bytes.Buffer
			w := newWriter(&buf, Header{Cols: 80, Rows: 24}, clk.Now)
			for _, p := range tt.parts {
				w.Output(clk.at(0), []byte(p))
			}
			if got, want := buf.String(), lines(hdrPlain, `[0.000,"o","😀"]`); got != want {
				t.Errorf("output:\n got %q\nwant %q", got, want)
			}
		})
	}
}

// TestUTF8TailFlushedByCloseAndExit checks that a held incomplete sequence is
// written once, as U+FFFD bytes, before Close or the exit event.
func TestUTF8TailFlushedByCloseAndExit(t *testing.T) {
	tests := []struct {
		name  string
		steps func(t *testing.T, w *Writer, c *fakeClock)
		want  []string
	}{
		{
			name: "one byte tail at Close",
			steps: func(t *testing.T, w *Writer, c *fakeClock) {
				w.Output(c.at(0), []byte("\xc3"))
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
			},
			want: []string{`[0.000,"o","�"]`},
		},
		{
			name: "two byte tail at Close gives one U+FFFD per byte",
			steps: func(t *testing.T, w *Writer, c *fakeClock) {
				w.Output(c.at(0), []byte("\xe2\x82"))
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
			},
			want: []string{`[0.000,"o","��"]`},
		},
		{
			name: "tail flushed by Exit before the exit event",
			steps: func(_ *testing.T, w *Writer, c *fakeClock) {
				w.Output(c.at(time.Second), []byte("\xf0")) // held: no event, no clock move
				w.Exit(0)                                   // same clock reading as the output
			},
			want: []string{`[1.000,"o","�"]`, `[0.000,"x","0"]`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clk := newFakeClock()
			var buf bytes.Buffer
			w := newWriter(&buf, Header{Cols: 80, Rows: 24}, clk.Now)
			tt.steps(t, w, clk)
			if got, want := buf.String(), lines(append([]string{hdrPlain}, tt.want...)...); got != want {
				t.Errorf("output:\n got %q\nwant %q", got, want)
			}
		})
	}
}

// TestHeldTailKeepsOrderAndTime: a held tail keeps the time of the Output that
// held it, and every event that follows it comes after the flushed tail.
func TestHeldTailKeepsOrderAndTime(t *testing.T) {
	tests := []struct {
		name  string
		steps func(t *testing.T, w *Writer, c *fakeClock)
		want  []string
	}{
		{
			name: "emoji completed later is stamped with the first half",
			steps: func(_ *testing.T, w *Writer, c *fakeClock) {
				w.Output(c.at(time.Second), []byte("\xf0\x9f"))
				w.Output(c.at(2*time.Second), []byte("\x98\x80"))
				w.Marker("m") // the clock reads 2s
			},
			want: []string{`[1.000,"o","😀"]`, `[1.000,"m","m"]`},
		},
		{
			name: "resize flushes the tail at its own time first",
			steps: func(_ *testing.T, w *Writer, c *fakeClock) {
				w.Output(c.at(500*time.Millisecond), []byte("a\xe2\x82"))
				w.Resize(c.at(time.Second), 100, 30)
			},
			want: []string{`[0.500,"o","a"]`, `[0.000,"o","��"]`, `[0.500,"r","100x30"]`},
		},
		{
			name: "marker flushes the tail at its own time first",
			steps: func(_ *testing.T, w *Writer, c *fakeClock) {
				w.Output(c.at(500*time.Millisecond), []byte("\xe2\x82"))
				c.at(time.Second)
				w.Marker("x")
			},
			want: []string{`[0.500,"o","��"]`, `[0.500,"m","x"]`},
		},
		{
			name: "exit flushes the tail at its own time, then exits",
			steps: func(_ *testing.T, w *Writer, c *fakeClock) {
				w.Output(c.at(500*time.Millisecond), []byte("\xe2\x82"))
				c.at(time.Second)
				w.Exit(3)
			},
			want: []string{`[0.500,"o","��"]`, `[0.500,"x","3"]`},
		},
		{
			name: "close flushes the tail at its own time, not at the close time",
			steps: func(t *testing.T, w *Writer, c *fakeClock) {
				w.Output(c.at(500*time.Millisecond), []byte("\xe2\x82"))
				c.at(time.Second)
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
			},
			want: []string{`[0.500,"o","��"]`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clk := newFakeClock()
			var buf bytes.Buffer
			w := newWriter(&buf, Header{Cols: 80, Rows: 24}, clk.Now)
			tt.steps(t, w, clk)
			if got, want := buf.String(), lines(append([]string{hdrPlain}, tt.want...)...); got != want {
				t.Errorf("output:\n got %q\nwant %q", got, want)
			}
		})
	}
}

// TestExitReadsClockOnce: Exit reads the clock once, and the tail it flushes
// keeps its own time.
func TestExitReadsClockOnce(t *testing.T) {
	clk := newFakeClock()
	reads := 0
	now := func() time.Time {
		reads++
		return clk.Now()
	}
	var buf bytes.Buffer
	w := newWriter(&buf, Header{Cols: 80, Rows: 24}, now)
	w.Output(clk.at(time.Second), []byte("\xf0")) // held from 1s
	clk.at(2 * time.Second)
	before := reads
	w.Exit(0)
	if n := reads - before; n != 1 {
		t.Errorf("Exit read the clock %d times, want 1", n)
	}
	if got, want := buf.String(), lines(hdrPlain, `[1.000,"o","�"]`, `[1.000,"x","0"]`); got != want {
		t.Errorf("output:\n got %q\nwant %q", got, want)
	}
}

// okThenFail accepts its first ok writes and fails every write after them.
type okThenFail struct {
	ok    int
	calls int
	err   error
}

func (f *okThenFail) Write(p []byte) (int, error) {
	f.calls++
	if f.ok > 0 {
		f.ok--
		return len(p), nil
	}
	return 0, f.err
}

// TestOutputAfterErrorKeepsHeldTail: once a write fails, Output writes nothing
// and leaves the held tail as it was.
func TestOutputAfterErrorKeepsHeldTail(t *testing.T) {
	clk := newFakeClock()
	fw := &okThenFail{ok: 1, err: errors.New("disk full")} // the header succeeds
	w := newWriter(fw, Header{Cols: 80, Rows: 24}, clk.Now)
	w.Output(clk.at(0), []byte("a\xf0")) // "a" is written and fails; the lead byte is held
	if w.Err() == nil {
		t.Fatal("the failed write did not set Err")
	}
	calls := fw.calls
	w.Output(clk.at(time.Second), []byte("\x9f\x98\x80"))
	if fw.calls != calls {
		t.Errorf("Output after an error made %d writes, want none", fw.calls-calls)
	}
	if got := string(w.carry); got != "\xf0" {
		t.Errorf("held tail after an error = %q, want %q", got, "\xf0")
	}
}

// TestOutputAfterCloseHoldsNothing: once Close has run, Output writes nothing and
// holds no tail, so a partial sequence passed after Close is not kept.
func TestOutputAfterCloseHoldsNothing(t *testing.T) {
	clk := newFakeClock()
	var buf bytes.Buffer
	w := newWriter(&buf, Header{Cols: 80, Rows: 24}, clk.Now)
	w.Output(clk.at(0), []byte("a"))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	before := buf.String()
	w.Output(clk.at(time.Second), []byte("\xf0\x9f")) // a partial sequence
	if got := buf.String(); got != before {
		t.Errorf("Output after Close wrote %q", got[len(before):])
	}
	if len(w.carry) != 0 {
		t.Errorf("held tail after Close = %q, want none", w.carry)
	}
}

// TestRoundingAtHalfMillisecond pins round-half-up. Truncation would give 0 and 0.
func TestRoundingAtHalfMillisecond(t *testing.T) {
	clk := newFakeClock()
	var buf bytes.Buffer
	w := newWriter(&buf, Header{Cols: 80, Rows: 24}, clk.Now)
	w.Output(clk.at(499999*time.Nanosecond), []byte("a")) // 0.4999 ms rounds to 0
	w.Output(clk.at(500*time.Microsecond), []byte("b"))   // 0.5 ms rounds to 1
	want := lines(hdrPlain, `[0.000,"o","a"]`, `[0.001,"o","b"]`)
	if got := buf.String(); got != want {
		t.Errorf("output:\n got %q\nwant %q", got, want)
	}
}

// TestEventBeforeConstructionClamps: an event stamped before NewWriter sits at
// the baseline, so its interval is 0.000 and the clock does not move back.
func TestEventBeforeConstructionClamps(t *testing.T) {
	clk := newFakeClock()
	var buf bytes.Buffer
	w := newWriter(&buf, Header{Cols: 80, Rows: 24}, clk.Now)
	w.Output(clk.t0.Add(-time.Second), []byte("a"))
	w.Output(clk.at(time.Second), []byte("b"))
	want := lines(hdrPlain, `[0.000,"o","a"]`, `[1.000,"o","b"]`)
	if got := buf.String(); got != want {
		t.Errorf("output:\n got %q\nwant %q", got, want)
	}
}

// ── Errors and lifecycle ────────────────────────────────────────────────

func TestFailingWriterIsSticky(t *testing.T) {
	boom := errors.New("disk full")
	fw := &failWriter{err: boom}
	clk := newFakeClock()
	w := newWriter(fw, Header{Cols: 80, Rows: 24}, clk.Now)
	if err := w.Err(); !errors.Is(err, boom) {
		t.Fatalf("Err() after failing header = %v, want %v", err, boom)
	}
	w.Output(clk.at(time.Second), []byte("a"))
	w.Marker("m")
	w.Resize(clk.at(2*time.Second), 100, 30)
	w.Exit(0)
	if fw.calls != 1 {
		t.Errorf("writes after failure: got %d calls, want 1 (the header only)", fw.calls)
	}
	if err := w.Close(); !errors.Is(err, boom) {
		t.Errorf("Close() = %v, want %v", err, boom)
	}
}

func TestShortWriteIsAnError(t *testing.T) {
	w := newWriter(shortWriter{}, Header{Cols: 80, Rows: 24}, newFakeClock().Now)
	if err := w.Err(); !errors.Is(err, io.ErrShortWrite) {
		t.Errorf("Err() after short write = %v, want %v", err, io.ErrShortWrite)
	}
}

func TestCloseIsIdempotent(t *testing.T) {
	clk := newFakeClock()
	var buf bytes.Buffer
	w := newWriter(&buf, Header{Cols: 80, Rows: 24}, clk.Now)
	w.Output(clk.at(time.Second), []byte("a"))
	for i := range 2 {
		if err := w.Close(); err != nil {
			t.Fatalf("Close() call %d = %v, want nil", i+1, err)
		}
	}
	before := buf.String()
	w.Output(clk.at(2*time.Second), []byte("b"))
	if got := buf.String(); got != before {
		t.Errorf("Output after Close wrote %q", got[len(before):])
	}
}

// ── Concurrency ─────────────────────────────────────────────────────────

// TestConcurrentMarkerAndOutput runs under -race. The clock is never written
// after construction, so every event is at t0 and every interval is 0.000.
func TestConcurrentMarkerAndOutput(t *testing.T) {
	clk := newFakeClock()
	var buf bytes.Buffer
	w := newWriter(&buf, Header{Cols: 80, Rows: 24}, clk.Now)
	const workers, perWorker = 8, 100
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range perWorker {
				w.Output(clk.t0, []byte("x"))
				w.Marker("m")
			}
		}()
	}
	wg.Wait()
	if err := w.Close(); err != nil {
		t.Fatalf("Close() = %v", err)
	}
	got := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
	if want := 1 + 2*workers*perWorker; len(got) != want {
		t.Fatalf("got %d lines, want %d", len(got), want)
	}
	if got[0] != hdrPlain {
		t.Errorf("header line = %q, want %q", got[0], hdrPlain)
	}
	var nOutput, nMarker int
	for _, line := range got[1:] {
		switch line {
		case `[0.000,"o","x"]`:
			nOutput++
		case `[0.000,"m","m"]`:
			nMarker++
		default:
			t.Errorf("unexpected or torn line %q", line)
		}
	}
	if nOutput != workers*perWorker || nMarker != workers*perWorker {
		t.Errorf("got %d output and %d marker lines, want %d of each", nOutput, nMarker, workers*perWorker)
	}
}
