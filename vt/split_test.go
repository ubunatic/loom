package vt

import (
	"strings"
	"testing"
)

func mustWrite(t *testing.T, v *VT, data string) {
	t.Helper()
	if _, err := v.Write([]byte(data)); err != nil {
		t.Fatal(err)
	}
}

func TestB9Replay(t *testing.T) {
	v := NewVT(10, 2)
	mustWrite(t, v, "e")
	mustWrite(t, v, "\u0301")
	cells := v.Screen()
	if !strings.HasPrefix(cells[0], "e\u0301") {
		t.Errorf("Expected e\\u0301, got %q", cells[0])
	}
}

func TestZWJSequenceSplit(t *testing.T) {
	v := NewVT(10, 2)
	mustWrite(t, v, "👨")
	mustWrite(t, v, "\u200D")
	mustWrite(t, v, "🌾")
	cells := v.Screen()
	if !strings.HasPrefix(cells[0], "👨\u200D🌾") {
		t.Errorf("Expected farmer, got %q", cells[0])
	}
}

func TestVariationSelectorSplit(t *testing.T) {
	v := NewVT(10, 2)
	mustWrite(t, v, "❤")
	mustWrite(t, v, "\uFE0F")
	cells := v.Screen()
	if !strings.HasPrefix(cells[0], "❤️") {
		t.Errorf("Expected heart with variation selector, got %q", cells[0])
	}
}

func TestWrapCombine(t *testing.T) {
	v := NewVT(2, 2)
	mustWrite(t, v, "a")
	mustWrite(t, v, "e")
	mustWrite(t, v, "\u0301")
	cells := v.Screen()
	if !strings.HasPrefix(cells[0], "ae\u0301") {
		t.Errorf("Expected ae\\u0301 at 1st row, got %q", cells[0])
	}
}
