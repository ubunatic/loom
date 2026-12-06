//go:build !cati

// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package media provides a loom widget backed by cati's terminal-cell renderers.
package media

import (
	"errors"
	"image"
	"path/filepath"
	"time"

	"ubunatic.com/loom"
)

var errCatiDisabled = errors.New("media: built without -tags cati")

// Mode selects cati's cell geometry for media rendering.
type Mode string

const (
	ModeHalfblock Mode = "halfblock"
	ModeQuadblock Mode = "quadblock"
	ModeSextant   Mode = "sextant"
)

// Widget renders a still image or video frame inside the rectangle supplied by
// loom.
type Widget struct {
	mode Mode
}

// LoadImage decodes a PNG, JPEG, or SVG image using cati's image loader.
func LoadImage(path string, mode Mode) (*Widget, error) {
	return nil, errCatiDisabled
}

// NewImage creates a still-image widget using mode. A zero mode selects
// half-block rendering.
func NewImage(src image.Image, mode Mode) (*Widget, error) {
	return nil, errCatiDisabled
}

// NewImageWithTheme creates a still-image widget using the supplied theme.
func NewImageWithTheme(src image.Image, mode Mode, theme loom.ThemeColors) (*Widget, error) {
	return nil, errCatiDisabled
}

// NewVideo opens a cati video frame stream. A non-positive fps uses the spec's
// media.default_fps; ffprobe and ffmpeg must be available on PATH.
func NewVideo(path string, mode Mode, fps float64) (*Widget, error) {
	return nil, errCatiDisabled
}

// NewVideoWithPoster opens a video stream and displays poster until its first
// decoded frame arrives.
func NewVideoWithPoster(path string, mode Mode, fps float64, poster image.Image) (*Widget, error) {
	return nil, errCatiDisabled
}

// MarkupOptions returns options with BaseDir and Image set for the .tui file
// at path, so that ParseMarkupWith renders [image] tags with cati.
func MarkupOptions(path string) loom.MarkupOptions {
	return loom.MarkupOptions{BaseDir: filepath.Dir(path), Image: MarkupImage}
}

// MarkupImage renders a .tui [image] tag with cati. A relative src is
// resolved against baseDir. Without width and height the image keeps its
// native size in cells, capped by loom.MarkupImageMaxSize; otherwise it fits
// inside the given width and height, keeping its aspect ratio. SVG files need
// rsvg-convert on PATH.
func MarkupImage(img loom.MarkupImage, baseDir string) ([]loom.RichLine, error) {
	return nil, errCatiDisabled
}

// ApplyTheme updates the theme used for media status indicators.
func (w *Widget) ApplyTheme(theme loom.ThemeColors) {}

// Close stops the video process and releases its frame stream. It is safe to
// call more than once.
func (w *Widget) Close() {}

// ConsumeKey applies media keyboard controls.
func (w *Widget) ConsumeKey(e loom.KeyEvent) loom.EventResult {
	return loom.Ignored()
}

// ConsumeMouse uses child-local 0-based coordinates for the control bar and
// image.
func (w *Widget) ConsumeMouse(e loom.MouseEvent) loom.EventResult {
	return loom.Ignored()
}

// Draw paints a cati-rendered image, clipped to r.
func (w *Widget) Draw(c *loom.Canvas, r loom.Rect) {}

// IsPlaying reports whether the video stream is advancing.
func (w *Widget) IsPlaying() bool { return false }

// Mode returns the widget's selected renderer mode.
func (w *Widget) Mode() Mode {
	if w == nil {
		return ""
	}
	return w.mode
}

// Pause stops frame advancement and preserves the current image and stream
// queue. Play resumes consuming frames buffered while paused.
func (w *Widget) Pause() {}

// Play resumes a paused stream or starts a completed stream from the
// beginning. A closed widget cannot be restarted.
func (w *Widget) Play() {}

// Restart closes any active stream and opens a fresh stream from the
// beginning.
func (w *Widget) Restart() error { return errCatiDisabled }

// Tick advances a video widget to the newest available frame.
func (w *Widget) Tick(time.Time) {}

// TickInterval is zero for still images and finished or closed videos.
func (w *Widget) TickInterval() time.Duration { return 0 }
