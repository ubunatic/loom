// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import "testing"

// TextEntry takes its copy, cut and paste keys from the shared spec bindings,
// so the Insert and Delete variants work as they do in RichTextEdit.
func TestTextEntryClipboardAliasKeys(t *testing.T) {
	var clip []string
	e := NewTextEntry(TextEntryOptions{})
	bindTextEntryClipboardForTest(e, func(text string) { clip = append(clip, text) })
	typeEntryText(e, "abc")

	entryKey(e, "ctrl-a")
	if r := entryKey(e, "ctrl-insert"); !r.Consumed {
		t.Fatal("ctrl-insert with a selection must copy")
	}
	if r := entryKey(e, "shift-delete"); !r.Consumed {
		t.Fatal("shift-delete with a selection must cut")
	}
	if e.Value() != "" {
		t.Fatalf("cut left %q", e.Value())
	}
	if r := entryKey(e, "shift-insert"); !r.Consumed {
		t.Fatal("shift-insert with a clipboard must paste")
	}
	if e.Value() != "abc" {
		t.Fatalf("paste gave %q, want abc", e.Value())
	}
	if want := []string{"abc", "abc"}; len(clip) != 2 || clip[0] != want[0] || clip[1] != want[1] {
		t.Fatalf("host clipboard writes = %q, want %q", clip, want)
	}
}

func TestTextEntryClipboardAliasKeysWithoutSelectionAreIgnored(t *testing.T) {
	var clip []string
	e := NewTextEntry(TextEntryOptions{})
	bindTextEntryClipboardForTest(e, func(text string) { clip = append(clip, text) })
	typeEntryText(e, "abc")

	if r := entryKey(e, "ctrl-insert"); r.Consumed {
		t.Fatal("ctrl-insert without a selection must be left to the host")
	}
	if r := entryKey(e, "shift-delete"); r.Consumed {
		t.Fatal("shift-delete without a selection must be left to the host")
	}
	if r := entryKey(e, "shift-insert"); r.Consumed {
		t.Fatal("shift-insert with an empty clipboard must be left to the host")
	}
	if e.Value() != "abc" || len(clip) != 0 {
		t.Fatalf("value %q, host writes %q; both must be unchanged", e.Value(), clip)
	}
}
