// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"encoding/base64"
	"io"
)

// WriteOSC52 writes an OSC 52 clipboard request containing text to w.
func WriteOSC52(w io.Writer, text string) error {
	return writeOSC52Selection(w, "c", text)
}

// writeOSC52Selection writes an OSC 52 request for selection c (clipboard) or
// p (primary).
func writeOSC52Selection(w io.Writer, selection, text string) error {
	encoded := base64.StdEncoding.EncodeToString([]byte(text))
	_, err := io.WriteString(w, "\x1b]52;"+selection+";"+encoded+"\x07")
	return err
}

// primarySink receives text for the primary selection (issue 489).
type primarySink interface{ setPrimaryWriter(func(string)) }

// bindPrimaryTree gives every primary-aware widget under root the write
// callback.
func bindPrimaryTree(root Widget, write func(string)) {
	walkWidgetTree(root, func(w Widget) {
		if sink, ok := w.(primarySink); ok {
			sink.setPrimaryWriter(write)
		}
	})
}

type clipboardAware interface{ SetClipboardWriter(func(string)) }

// clipboardSink is the unexported form of clipboardAware, for widgets whose
// exported method set is fixed by their API (TextEntry).
type clipboardSink interface{ setClipboardWriter(func(string)) }

// bindClipboardTree gives every clipboard-aware widget under root the write
// callback, reaching widgets through WidgetChildren.
func bindClipboardTree(root Widget, write func(string)) {
	walkWidgetTree(root, func(w Widget) {
		if aware, ok := w.(clipboardAware); ok {
			aware.SetClipboardWriter(write)
		}
		if sink, ok := w.(clipboardSink); ok {
			sink.setClipboardWriter(write)
		}
	})
}
