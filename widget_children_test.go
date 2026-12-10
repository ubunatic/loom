// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import "testing"

// walkLeaf is a widget that records the host hooks the tree walks bind to it.
type walkLeaf struct {
	clipboard func(string)
	primary   func(string)
	invalid   func()
	reset     func()
}

func (l *walkLeaf) Draw(*Canvas, Rect) {}

func (l *walkLeaf) ConsumeKey(KeyEvent) EventResult { return Ignored() }

func (l *walkLeaf) ConsumeMouse(MouseEvent) EventResult { return Ignored() }

func (l *walkLeaf) SetClipboardWriter(write func(string)) { l.clipboard = write }

func (l *walkLeaf) SetPrimaryWriter(write func(string)) { l.primary = write }

func (l *walkLeaf) SetInvalidate(invalidate func()) { l.invalid = invalidate }

func (l *walkLeaf) SetResetTick(reset func()) { l.reset = reset }

// walkTree nests the leaf under every container kind the walks must descend
// through, with nil children that the walks must skip.
func walkTree(leaf Widget) Widget {
	deep := &Popup{Inner: &Viewport{Child: &Box{Child: leaf}}}
	return &Split{
		First: &Stack{Children: []Widget{
			&Grid{Children: []Widget{
				&Tabs{Tabs: []Tab{{Title: "a", Widget: &Frame{Boxes: []Box{{Child: deep}}}}}},
				nil,
			}},
		}},
		Second: nil,
	}
}

func TestWalksReachEveryContainerChild(t *testing.T) {
	leaf := &walkLeaf{}
	root := walkTree(leaf)

	var clipped string
	bindClipboardTree(root, func(s string) { clipped = s })
	if leaf.clipboard == nil {
		t.Fatal("clipboard walk did not reach the leaf below Split, Popup, Viewport and Box")
	}
	leaf.clipboard("copied")
	if clipped != "copied" {
		t.Fatalf("clipboard writer = %q, want the walk's writer", clipped)
	}

	var primary string
	bindPrimaryTree(root, func(s string) { primary = s })
	if leaf.primary == nil {
		t.Fatal("primary walk did not reach the leaf below Split, Popup, Viewport and Box")
	}
	leaf.primary("selected")
	if primary != "selected" {
		t.Fatalf("primary writer = %q, want the walk's writer", primary)
	}

	invalidated := false
	bindInvalidationTree(root, func() { invalidated = true })
	if leaf.invalid == nil {
		t.Fatal("invalidation walk did not reach the leaf")
	}
	leaf.invalid()
	if !invalidated {
		t.Fatal("invalidation writer did not reach the walk's callback")
	}

	reset := false
	bindTickerControlTree(root, func() { reset = true })
	if leaf.reset == nil {
		t.Fatal("ticker walk did not reach the leaf")
	}
	leaf.reset()
	if !reset {
		t.Fatal("ticker reset did not reach the walk's callback")
	}
}

func TestWalkSkipsNilRoot(t *testing.T) {
	bindClipboardTree(nil, func(string) { t.Fatal("nil root must bind nothing") })
	bindPrimaryTree(nil, func(string) { t.Fatal("nil root must bind nothing") })
	bindInvalidationTree(nil, func() {})
	bindTickerControlTree(nil, func() {})
}
