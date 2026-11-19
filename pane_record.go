// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import "time"

// Recorder receives a copy of the terminal output a Pane writes, so a session
// can be replayed later. asciicast.Writer implements it.
type Recorder interface {
	// Output records the bytes written to the terminal at time t.
	Output(t time.Time, b []byte)
	// Resize records a terminal size change at time t. Run emits one at its
	// start, then one per later size change.
	Resize(t time.Time, cols, rows int)
}

// SetRecorder sets the recorder for the pane's terminal output. Call it before
// Run: while Run is active it does nothing. Pass nil to stop recording.
//
// Writes are teed in order. The pane writes to the terminal first and then
// records the bytes the terminal accepted, so a recording never holds bytes
// the terminal did not get. The recorder runs on the Run goroutine, so a slow
// recorder slows the frame. Bytes the probe for the zero-width-joiner mode
// writes are not recorded.
func (p *Pane) SetRecorder(r Recorder) {
	if p.running.Load() {
		return
	}
	p.recorder = r
}

// recordingSink is an io.Writer and io.StringWriter that sends through the pane,
// so the bytes it passes on are recorded. It holds only a pointer, so passing
// it as an interface does not allocate.
type recordingSink struct{ p *Pane }

func (s recordingSink) WriteString(str string) (int, error) { return s.p.write(str) }

func (s recordingSink) Write(b []byte) (int, error) { return s.p.write(string(b)) }

// write sends s to the terminal and records the n bytes it accepted.
func (p *Pane) write(s string) (int, error) {
	n, err := p.tty.WriteString(s)
	if r := p.recorder; r != nil && n > 0 {
		r.Output(p.clock(), []byte(s[:n]))
	}
	return n, err
}

// clock returns the pane's clock: the injected one in tests, else time.Now.
func (p *Pane) clock() time.Time {
	if p.now != nil {
		return p.now()
	}
	return time.Now()
}

// startRecording enables size events and emits the start Resize with the size
// read at Run start. Writes before this point are recorded without a size
// event; the start Resize corrects a size that changed since the header.
func (p *Pane) startRecording() {
	p.recLive = true
	p.recordSize(true)
}

// recordSize records a Resize when the terminal size differs from the last one
// recorded. force records it regardless (Run start). It does nothing without a
// recorder, or before startRecording.
func (p *Pane) recordSize(force bool) {
	if p.recorder == nil || !p.recLive {
		return
	}
	if !force && p.cols == p.recCols && p.termRows == p.recRows {
		return
	}
	p.recCols, p.recRows = p.cols, p.termRows
	p.recorder.Resize(p.clock(), p.cols, p.termRows)
}
