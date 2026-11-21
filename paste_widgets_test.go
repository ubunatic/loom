// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import "testing"

// batchFourPaste is the 458 batch 4 payload: Ctrl+C, CR, ESC, Tab, CRLF and NEL.
const batchFourPaste = "a\x03b\rc\x1bd\te\r\nf\u0085g"

// Every text widget that consumes paste stores the payload without C0/C1
// controls. The route is DispatchPasteEvent, the same one Pane uses.
func TestTextWidgetsStorePastePayloadWithoutControls(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func() (EventResult, string)
		want string
	}{
		{
			name: "TextInput folds line breaks and tabs to spaces",
			run: func() (EventResult, string) {
				in := NewTextInput("")
				return DispatchPasteEvent(in, PasteEvent{Text: batchFourPaste}), in.Value()
			},
			want: "ab cd e f g",
		},
		{
			name: "TextArea keeps line breaks and tabs",
			run: func() (EventResult, string) {
				ta := NewTextArea("")
				return DispatchPasteEvent(ta, PasteEvent{Text: batchFourPaste}), ta.Value()
			},
			want: "ab\ncd\te\nf\ng",
		},
		{
			name: "TextEntry keeps line breaks and expands tabs",
			run: func() (EventResult, string) {
				e := NewTextEntry(TextEntryOptions{})
				e.SetFocus(true)
				return DispatchPasteEvent(e, PasteEvent{Text: batchFourPaste}), e.Value()
			},
			want: "ab\ncd    e\nf\ng",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, got := tc.run()
			if !res.Consumed {
				t.Fatal("paste was not consumed")
			}
			if got != tc.want {
				t.Fatalf("value = %q, want %q", got, tc.want)
			}
		})
	}
}
