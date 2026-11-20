// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

// WidgetChildren is implemented by widgets that hold child widgets. Pane walks
// the tree through it to bind host hooks (clipboard, invalidation, ticker
// reset) to every widget that needs one. Nil entries are skipped.
type WidgetChildren interface {
	ChildWidgets() []Widget
}

// walkWidgetTree calls visit for the innermost widget under root and then for
// each descendant reached through WidgetChildren, depth first.
func walkWidgetTree(root Widget, visit func(Widget)) {
	root = UnwrapWidget(root)
	if root == nil {
		return
	}
	visit(root)
	children, ok := root.(WidgetChildren)
	if !ok {
		return
	}
	for _, child := range children.ChildWidgets() {
		walkWidgetTree(child, visit)
	}
}

// ChildWidgets returns the tab widgets.
func (t *Tabs) ChildWidgets() []Widget {
	children := make([]Widget, 0, len(t.Tabs))
	for _, tab := range t.Tabs {
		children = append(children, tab.Widget)
	}
	return children
}

// ChildWidgets returns the stacked children.
func (s *Stack) ChildWidgets() []Widget { return s.Children }

// ChildWidgets returns the grid cells.
func (g *Grid) ChildWidgets() []Widget { return g.Children }

// ChildWidgets returns the child of each frame box.
func (f *Frame) ChildWidgets() []Widget {
	children := make([]Widget, 0, len(f.Boxes))
	for _, box := range f.Boxes {
		children = append(children, box.Child)
	}
	return children
}

// ChildWidgets returns the first and second panes.
func (s *Split) ChildWidgets() []Widget { return []Widget{s.First, s.Second} }

// ChildWidgets returns the popup's inner widget.
func (p *Popup) ChildWidgets() []Widget { return []Widget{p.Inner} }

// ChildWidgets returns the scrolled child.
func (v *Viewport) ChildWidgets() []Widget { return []Widget{v.Child} }

// ChildWidgets returns the box's child.
func (b *Box) ChildWidgets() []Widget { return []Widget{b.Child} }
