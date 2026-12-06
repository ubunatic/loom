// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package measure

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"
)

// fakeU2630CPR returns a cursor reply for column col of row 3, as a terminal would.
func fakeU2630CPR(col int) func(time.Duration) (int, int, error) {
	return func(time.Duration) (int, int, error) { return 3, col, nil }
}

// setU2630FastMeasure pins LOOM_FAST_MEASURE for one test and restores the
// process snapshot afterwards.
func setU2630FastMeasure(t *testing.T, value string) {
	t.Helper()
	t.Cleanup(ReloadEnvSwitches)
	t.Setenv("LOOM_FAST_MEASURE", value)
	ReloadEnvSwitches()
}

// TestU2630ProbeStoresCursorAdvance mocks the cursor reply of a 1-cell and a
// 2-cell terminal and checks the width every measure API then reports.
func TestU2630ProbeStoresCursorAdvance(t *testing.T) {
	for _, tc := range []struct {
		name string
		col  int
		want int
	}{{"one-cell", 2, 1}, {"two-cell", 3, 2}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Cleanup(resetProbedU2630Width)
			resetProbedU2630Width()
			var out bytes.Buffer
			probeU2630Width(&out, fakeU2630CPR(tc.col), 3)
			if got := out.String(); !strings.Contains(got, "\x1b[3;1H☰\x1b[6n") {
				t.Fatalf("probe wrote %q, want the trigram at row 3 then a cursor query", got)
			}
			if w, ok := probedU2630(); !ok || w != tc.want {
				t.Fatalf("probedU2630() = %d, %t; want %d, true", w, ok, tc.want)
			}
			if got := RuneWidth('☰'); got != tc.want {
				t.Errorf("RuneWidth(☰) = %d, want %d", got, tc.want)
			}
			if got := ClusterWidth("☰"); got != tc.want {
				t.Errorf("ClusterWidth(☰) = %d, want %d", got, tc.want)
			}
			if got := StringWidth("☰x"); got != tc.want+1 {
				t.Errorf("StringWidth(☰x) = %d, want %d", got, tc.want+1)
			}
		})
	}
}

// TestU2630ProbeErrorsKeepDefault covers a failed reply and advances outside
// {1, 2}: none may store a width, so RuneWidth stays at its default of 1.
func TestU2630ProbeErrorsKeepDefault(t *testing.T) {
	for _, tc := range []struct {
		name string
		cpr  func(time.Duration) (int, int, error)
	}{
		{"timeout", func(time.Duration) (int, int, error) { return 0, 0, fmt.Errorf("terminal probe timed out") }},
		{"advance-0", fakeU2630CPR(1)},
		{"advance-3", fakeU2630CPR(4)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Cleanup(resetProbedU2630Width)
			resetProbedU2630Width()
			probeU2630Width(&bytes.Buffer{}, tc.cpr, 3)
			if w, ok := probedU2630(); ok {
				t.Fatalf("probedU2630() stored %d after %s; want no answer", w, tc.name)
			}
			if got := RuneWidth('☰'); got != 1 {
				t.Fatalf("RuneWidth(☰) = %d after %s, want the default 1", got, tc.name)
			}
		})
	}
}

// TestU2630WidthHonoredByStringWidth checks that a stored width reaches
// StringWidth on both the fast and the legacy measure path, and that the two
// paths agree.
func TestU2630WidthHonoredByStringWidth(t *testing.T) {
	t.Cleanup(resetProbedU2630Width)
	for _, fast := range []string{"1", "0"} {
		t.Run("LOOM_FAST_MEASURE="+fast, func(t *testing.T) {
			setU2630FastMeasure(t, fast)
			for _, w := range []int32{1, 2} {
				probedU2630Width.Store(w)
				text := "a☰b"
				want := 2 + int(w)
				if got := StringWidth(text); got != want {
					t.Errorf("StringWidth(%q) = %d with probed %d, want %d", text, got, w, want)
				}
				if old, new := StringWidthOld(text), StringWidthNew(text); old != new || old != want {
					t.Errorf("StringWidthOld=%d StringWidthNew=%d with probed %d, want both %d", old, new, w, want)
				}
			}
		})
	}
}

// TestU2630UnprobedDefaultsToOne checks the width before any probe ran.
func TestU2630UnprobedDefaultsToOne(t *testing.T) {
	t.Cleanup(resetProbedU2630Width)
	resetProbedU2630Width()
	if got := RuneWidth('☰'); got != 1 {
		t.Errorf("RuneWidth(☰) = %d unprobed, want 1", got)
	}
	if got := ClusterWidth("☰"); got != 1 {
		t.Errorf("ClusterWidth(☰) = %d unprobed, want 1", got)
	}
	if got := StringWidth("a☰b"); got != 3 {
		t.Errorf("StringWidth(a☰b) = %d unprobed, want 3", got)
	}
}

// TestDetectU2630NonTTYKeepsDefault checks that nil files, as in a pipe run,
// never reach the probe and leave the default in place.
func TestDetectU2630NonTTYKeepsDefault(t *testing.T) {
	t.Cleanup(resetProbedU2630Width)
	resetProbedU2630Width()
	DetectU2630Width(nil, nil, 1)
	if w, ok := probedU2630(); ok {
		t.Fatalf("DetectU2630Width with nil files stored %d; want no answer", w)
	}
	if got := RuneWidth('☰'); got != 1 {
		t.Fatalf("RuneWidth(☰) = %d after non-TTY detect, want 1", got)
	}
}

// TestParseU2630Width checks which LOOM_U2630_WIDTH values pin a width.
func TestParseU2630Width(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  int32
		ok    bool
	}{
		{"1", 1, true},
		{"2", 2, true},
		{" 2 ", 2, true},
		{"", 0, false},
		{"0", 0, false},
		{"3", 0, false},
		{"two", 0, false},
	} {
		got, ok := parseU2630Width(tc.value)
		if got != tc.want || ok != tc.ok {
			t.Errorf("parseU2630Width(%q) = %d, %t; want %d, %t", tc.value, got, ok, tc.want, tc.ok)
		}
	}
}

// TestDetectU2630EnvPinSkipsProbe checks that LOOM_U2630_WIDTH stores the
// pinned width without a probe, even with no terminal attached.
func TestDetectU2630EnvPinSkipsProbe(t *testing.T) {
	t.Cleanup(resetProbedU2630Width)
	resetProbedU2630Width()
	t.Setenv(u2630WidthEnv, "2")
	DetectU2630Width(nil, nil, 1)
	if w, ok := probedU2630(); !ok || w != 2 {
		t.Fatalf("probedU2630() = %d, %t after pin 2; want 2, true", w, ok)
	}
	if got := RuneWidth('☰'); got != 2 {
		t.Fatalf("RuneWidth(☰) = %d with pin 2, want 2", got)
	}
}
