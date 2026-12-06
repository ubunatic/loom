//go:build !cati

// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package media

import (
	"image"
	"strings"
	"testing"
	"time"

	"ubunatic.com/loom"
)

func TestCatiStubErrorsAndSafety(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	checks := []struct {
		name string
		err  error
	}{
		{name: "LoadImage", err: func() error { _, err := LoadImage("a.png", ModeHalfblock); return err }()},
		{name: "NewImage", err: func() error { _, err := NewImage(img, ModeHalfblock); return err }()},
		{name: "NewImageWithTheme", err: func() error { _, err := NewImageWithTheme(img, ModeQuadblock, loom.ThemeColors{}); return err }()},
		{name: "NewVideo", err: func() error { _, err := NewVideo("a.mp4", ModeSextant, 24); return err }()},
		{name: "NewVideoWithPoster", err: func() error { _, err := NewVideoWithPoster("a.mp4", ModeHalfblock, 24, img); return err }()},
		{name: "MarkupImage", err: func() error { _, err := MarkupImage(loom.MarkupImage{Src: "a.png"}, "."); return err }()},
	}
	for _, tc := range checks {
		if tc.err == nil || !strings.Contains(tc.err.Error(), "-tags cati") {
			t.Fatalf("%s err = %v, want -tags cati error", tc.name, tc.err)
		}
	}

	opts := MarkupOptions("/tmp/doc.tui")
	if opts.BaseDir != "/tmp" || opts.Image == nil {
		t.Fatalf("MarkupOptions = %#v, want BaseDir=/tmp and non-nil Image", opts)
	}

	var w Widget
	w.ApplyTheme(loom.ThemeColors{})
	w.Draw(loom.NewCanvas(4, 4), loom.Rect{W: 4, H: 4})
	w.Pause()
	w.Play()
	w.Tick(time.Now())
	w.Close()
	if w.IsPlaying() || w.TickInterval() != 0 || w.Mode() != "" {
		t.Fatalf("unexpected stub state: playing=%v interval=%v mode=%q", w.IsPlaying(), w.TickInterval(), w.Mode())
	}
	if w.ConsumeKey(loom.KeyEvent{Key: "enter"}).Consumed || w.ConsumeMouse(loom.MouseEvent{}).Consumed {
		t.Fatal("stub widget unexpectedly consumed input")
	}
	if err := w.Restart(); err == nil {
		t.Fatal("Restart() = nil, want error")
	}
}
