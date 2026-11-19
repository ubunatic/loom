// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"slices"
	"testing"
)

// Issue 488 M1 fix-up: text files drop the formatting section and every row
// bound to the box key; the other spec rows keep their order.
func TestTextFileHelpSectionsDropStylingAndBox(t *testing.T) {
	styling := SpeccedDefaults.RichTextEdit.FileTypes.StylingHelpTitle
	box := SpeccedDefaults.Editor.HotkeyBoxBinding
	all := richTextEditHelpSections(nil)
	if !slices.ContainsFunc(all, func(s HelpSection) bool { return s.Title == styling }) {
		t.Fatalf("spec help has no %q section to filter", styling)
	}
	if !slices.ContainsFunc(all, func(s HelpSection) bool {
		return slices.ContainsFunc(s.Entries, func(e HelpEntry) bool { return slices.Contains(e.Keys, box) })
	}) {
		t.Fatalf("spec help has no %q row to filter", box)
	}
	text := textFileHelpSections(all)
	if len(text) == 0 {
		t.Fatal("text file help is empty")
	}
	for _, section := range text {
		if section.Title == styling {
			t.Fatalf("text file help keeps the %q section", styling)
		}
		if len(section.Entries) == 0 {
			t.Fatalf("text file help keeps empty section %q", section.Title)
		}
		for _, entry := range section.Entries {
			if slices.Contains(entry.Keys, box) {
				t.Fatalf("text file help keeps the box row %q", entry.Label)
			}
		}
	}
	if got := textFileHelpSections(nil); got != nil {
		t.Fatalf("filtering no sections gave %v, want nil", got)
	}
}
