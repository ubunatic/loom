// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom_test

import (
	"maps"
	"strings"
	"testing"

	"ubunatic.com/loom"
)

func typeText(s *loom.Settings, text string) {
	for _, r := range text {
		s.ConsumeKey(loom.KeyEvent{Text: string(r)})
	}
}

func TestSettingsMapSummaryAndDeterministicOrder(t *testing.T) {
	empty := map[string]string{}
	aliases := map[string]string{
		"ll": "ls -la",
		"gs": "git status",
		"ga": "git add",
		"gp": "git push",
	}
	s := loom.NewSettings([]loom.Setting{
		{Label: "empty", Kind: loom.KindMap, Map: &empty},
		{Label: "aliases", Kind: loom.KindMap, Map: &aliases},
		{Label: "nilmap", Kind: loom.KindMap, Map: nil},
	})

	c := loom.NewCanvas(70, 3)
	s.Draw(c, c.Bounds())

	if row := rowText(c, 0); !strings.Contains(row, "(empty)") {
		t.Errorf("empty map summary = %q, want (empty)", row)
	}
	row1 := rowText(c, 1)
	if !strings.Contains(row1, "4 entries: ga=git add, gp=git push, gs=git status, …") {
		t.Errorf("aliases summary = %q, want sorted 3-item preview with ellipsis", row1)
	}
	if row := rowText(c, 2); !strings.Contains(row, "(empty)") {
		t.Errorf("nil map summary = %q, want (empty)", row)
	}
}

func TestSettingsMapOpenCloseAndEditingState(t *testing.T) {
	aliases := map[string]string{"gs": "git status"}
	s := loom.NewSettings([]loom.Setting{
		{Label: "aliases", Kind: loom.KindMap, Map: &aliases},
	})

	if s.Editing() {
		t.Fatal("Editing() should be false before opening map")
	}

	res := s.ConsumeKey(loom.KeyEvent{Key: "enter"})
	if res.Quit || !s.Editing() {
		t.Fatalf("Enter on KindMap: quit=%v editing=%v, want false/true", res.Quit, s.Editing())
	}

	// Typing 's' while in map sub-view must be handled without quitting.
	res = s.ConsumeKey(loom.KeyEvent{Text: "s"})
	if res.Quit || !res.Consumed {
		t.Fatalf("'s' in map sub-view: quit=%v consumed=%v, want false/true", res.Quit, res.Consumed)
	}

	// Esc in map sub-view returns cleanly to main Settings list without quitting.
	res = s.ConsumeKey(loom.KeyEvent{Key: "esc"})
	if res.Quit || !res.Consumed || s.Editing() {
		t.Fatalf("Esc from map sub-view: quit=%v consumed=%v editing=%v, want false/true/false", res.Quit, res.Consumed, s.Editing())
	}

	// Esc on main Settings list quits as usual.
	if !s.ConsumeKey(loom.KeyEvent{Key: "esc"}).Quit {
		t.Error("Esc on main Settings list should quit")
	}
}

func TestSettingsMapAddEditRenameDelete(t *testing.T) {
	aliases := map[string]string{
		"ll": "ls -la",
		"gs": "git status",
	}
	s := loom.NewSettings([]loom.Setting{
		{Label: "aliases", Kind: loom.KindMap, Map: &aliases},
	})

	// Open map sub-view.
	s.ConsumeKey(loom.KeyEvent{Key: "enter"})
	if got := s.ContentHeight(); got != 5 { // header + 2 entries + add + hint
		t.Fatalf("ContentHeight = %d, want 5", got)
	}

	c := loom.NewCanvas(60, 6)
	s.Draw(c, c.Bounds())
	if !strings.Contains(rowText(c, 0), "aliases (2 entries)") {
		t.Errorf("header = %q, want aliases (2 entries)", rowText(c, 0))
	}
	if !strings.Contains(rowText(c, 1), "gs") || !strings.Contains(rowText(c, 1), "git status") {
		t.Errorf("row 1 = %q, want gs -> git status first (sorted)", rowText(c, 1))
	}
	if !strings.Contains(rowText(c, 2), "ll") || !strings.Contains(rowText(c, 2), "ls -la") {
		t.Errorf("row 2 = %q, want ll -> ls -la second (sorted)", rowText(c, 2))
	}

	// Edit value of first entry ("gs").
	s.ConsumeKey(loom.KeyEvent{Key: "enter"})
	typeText(s, " -s")
	s.ConsumeKey(loom.KeyEvent{Key: "enter"})
	if aliases["gs"] != "git status -s" {
		t.Errorf("edited value = %q, want %q", aliases["gs"], "git status -s")
	}

	// Cancel value edit restores previous value.
	s.ConsumeKey(loom.KeyEvent{Key: "enter"})
	typeText(s, "X")
	s.ConsumeKey(loom.KeyEvent{Key: "esc"})
	if aliases["gs"] != "git status -s" {
		t.Errorf("cancelled value edit = %q, want %q", aliases["gs"], "git status -s")
	}

	// Rename key of first entry ("gs" -> "st") via left + enter.
	s.ConsumeKey(loom.KeyEvent{Key: "left"})
	s.ConsumeKey(loom.KeyEvent{Key: "enter"})
	s.ConsumeKey(loom.KeyEvent{Key: "backspace"})
	s.ConsumeKey(loom.KeyEvent{Key: "backspace"})
	typeText(s, "st")
	s.ConsumeKey(loom.KeyEvent{Key: "enter"})
	if _, ok := aliases["gs"]; ok {
		t.Error("old key 'gs' should be removed after rename")
	}
	if aliases["st"] != "git status -s" {
		t.Errorf("renamed entry aliases['st'] = %q, want %q", aliases["st"], "git status -s")
	}

	// Add new entry via 'a': key "aa", value "echo hi".
	s.ConsumeKey(loom.KeyEvent{Text: "a"})
	typeText(s, "aa")
	s.ConsumeKey(loom.KeyEvent{Key: "enter"})
	typeText(s, "echo hi")
	s.ConsumeKey(loom.KeyEvent{Key: "enter"})
	if aliases["aa"] != "echo hi" {
		t.Errorf("added entry aliases['aa'] = %q, want %q", aliases["aa"], "echo hi")
	}

	// Cancel add via Esc does not add entry.
	s.ConsumeKey(loom.KeyEvent{Text: "a"})
	typeText(s, "zz")
	s.ConsumeKey(loom.KeyEvent{Key: "esc"})
	if _, ok := aliases["zz"]; ok {
		t.Error("cancelled add should not insert 'zz'")
	}

	// Delete selected entry ("aa" is selected after add).
	s.ConsumeKey(loom.KeyEvent{Text: "d"})
	if _, ok := aliases["aa"]; ok {
		t.Error("deleted entry 'aa' should be removed")
	}

	want := map[string]string{
		"ll": "ls -la",
		"st": "git status -s",
	}
	if !maps.Equal(aliases, want) {
		t.Errorf("final map = %v, want %v", aliases, want)
	}
}

func TestSettingsMapNilInitialMapAndAddRow(t *testing.T) {
	var m map[string]string
	s := loom.NewSettings([]loom.Setting{
		{Label: "env", Kind: loom.KindMap, Map: &m},
	})
	s.ConsumeKey(loom.KeyEvent{Key: "enter"})
	// On an empty map, sel=0 is "+ Add entry"; Enter starts add directly.
	s.ConsumeKey(loom.KeyEvent{Key: "enter"})
	// Empty key Enter is ignored (stays in key step).
	s.ConsumeKey(loom.KeyEvent{Key: "enter"})
	typeText(s, "FOO")
	s.ConsumeKey(loom.KeyEvent{Key: "enter"})
	typeText(s, "bar")
	s.ConsumeKey(loom.KeyEvent{Key: "enter"})
	if m["FOO"] != "bar" {
		t.Errorf("m['FOO'] = %q, want 'bar'", m["FOO"])
	}
}

func TestSettingsMapWideCharsAndScroll(t *testing.T) {
	m := map[string]string{
		"🎉party": "echo 🎉",
		"b":      "2",
		"c":      "3",
		"d":      "4",
	}
	s := loom.NewSettings([]loom.Setting{
		{Label: "unicode", Kind: loom.KindMap, Map: &m},
	})
	if !s.SetEditing(true) || !s.Editing() {
		t.Fatal("SetEditing(true) on KindMap should open map editor")
	}

	// Small height (4 rows: 1 header + 2 body + 1 hint) forces scrolling.
	c := loom.NewCanvas(50, 4)
	s.Draw(c, c.Bounds())
	if !strings.Contains(rowText(c, 1), "b") {
		t.Errorf("top body row = %q, want 'b'", rowText(c, 1))
	}

	// Move down to the wide-char entry at the end ("🎉party").
	s.ConsumeKey(loom.KeyEvent{Key: "down"})
	s.ConsumeKey(loom.KeyEvent{Key: "down"})
	s.ConsumeKey(loom.KeyEvent{Key: "down"})
	s.Draw(c, c.Bounds())
	found := false
	for y := 1; y <= 2; y++ {
		if strings.Contains(rowText(c, y), "🎉party") && strings.Contains(rowText(c, y), "echo 🎉") {
			found = true
		}
	}
	if !found {
		t.Errorf("scrolled canvas did not render wide-char entry: row1=%q row2=%q", rowText(c, 1), rowText(c, 2))
	}

	if !s.SetEditing(false) || s.Editing() {
		t.Fatal("SetEditing(false) should close map editor")
	}
}
