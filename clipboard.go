// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"encoding/base64"
	"io"
)

// WriteOSC52 writes an OSC 52 clipboard request containing text to w.
func WriteOSC52(w io.Writer, text string) error {
	return WriteOSC52Selection(w, "c", text)
}

// WriteOSC52Selection writes an OSC 52 request for selection ("c" for
// clipboard, "p" for primary) containing text to w.
func WriteOSC52Selection(w io.Writer, selection, text string) error {
	encoded := base64.StdEncoding.EncodeToString([]byte(text))
	_, err := io.WriteString(w, "\x1b]52;"+selection+";"+encoded+"\x07")
	return err
}

// PrimaryAware widgets accept a callback that writes text to the terminal's
// primary selection (OSC 52 "p", middle-click paste). Pane binds this
// automatically for every matching widget in the tree.
type PrimaryAware interface {
	SetPrimaryWriter(func(string))
}

// primarySink is the unexported form of PrimaryAware, for widgets whose
// exported method set is fixed by their API (issue 489).
type primarySink interface{ setPrimaryWriter(func(string)) }

// bindPrimaryTree gives every primary-aware widget under root the write
// callback, reaching widgets through WidgetChildren.
func bindPrimaryTree(root Widget, write func(string)) {
	walkWidgetTree(root, func(w Widget) {
		if aware, ok := w.(PrimaryAware); ok {
			aware.SetPrimaryWriter(write)
		}
		if sink, ok := w.(primarySink); ok {
			sink.setPrimaryWriter(write)
		}
	})
}

// ClipboardAware widgets accept a callback that writes text to the terminal's
// clipboard (OSC 52 "c"). Pane binds this automatically for every matching
// widget in the tree.
type ClipboardAware interface {
	SetClipboardWriter(func(string))
}

// clipboardSink is the unexported form of ClipboardAware, for widgets whose
// exported method set is fixed by their API (TextEntry).
type clipboardSink interface{ setClipboardWriter(func(string)) }

// bindClipboardTree gives every clipboard-aware widget under root the write
// callback, reaching widgets through WidgetChildren.
func bindClipboardTree(root Widget, write func(string)) {
	walkWidgetTree(root, func(w Widget) {
		if aware, ok := w.(ClipboardAware); ok {
			aware.SetClipboardWriter(write)
		}
		if sink, ok := w.(clipboardSink); ok {
			sink.setClipboardWriter(write)
		}
	})
}
