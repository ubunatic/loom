// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ubunatic.com/loom"
)

func TestLoadEditorConfigDefaults(t *testing.T) {
	// Loading non-existent default path gives spec defaults
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := loom.LoadEditorConfig("")
	if err != nil {
		t.Fatalf("LoadEditorConfig(\"\"): %v", err)
	}
	if cfg.Theme != loom.SpeccedDefaults.Editor.Theme {
		t.Errorf("Theme = %q, want %q", cfg.Theme, loom.SpeccedDefaults.Editor.Theme)
	}
	if cfg.MouseGrab != loom.SpeccedDefaults.Editor.MouseGrab {
		t.Errorf("MouseGrab = %v, want %v", cfg.MouseGrab, loom.SpeccedDefaults.Editor.MouseGrab)
	}
	if cfg.AltScreen != loom.SpeccedDefaults.Editor.AltScreen {
		t.Errorf("AltScreen = %v, want %v", cfg.AltScreen, loom.SpeccedDefaults.Editor.AltScreen)
	}
}

func TestLoadEditorConfigValidFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "editor.yaml")
	content := "theme: mc-dark\nmousegrab: true\naltscreen: false\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := loom.LoadEditorConfig(path)
	if err != nil {
		t.Fatalf("LoadEditorConfig(%s): %v", path, err)
	}
	if cfg.Theme != "mc-dark" {
		t.Errorf("Theme = %q, want mc-dark", cfg.Theme)
	}
	if !cfg.MouseGrab {
		t.Errorf("MouseGrab = %v, want true", cfg.MouseGrab)
	}
	if cfg.AltScreen {
		t.Errorf("AltScreen = %v, want false", cfg.AltScreen)
	}
}

func TestLoadEditorConfigClipboardDefault(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := loom.LoadEditorConfig("")
	if err != nil {
		t.Fatalf("LoadEditorConfig(\"\"): %v", err)
	}
	want, err := loom.ParseClipboardMode(loom.SpeccedDefaults.Editor.Clipboard)
	if err != nil {
		t.Fatalf("spec clipboard: %v", err)
	}
	if cfg.Clipboard != want {
		t.Fatalf("Clipboard = %v, want spec default %v", cfg.Clipboard, want)
	}
}

func TestLoadEditorConfigClipboardModes(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name    string
		content string
		want    loom.ClipboardMode
	}{
		{"terminal", "clipboard: terminal\n", loom.ClipboardTerminal},
		{"system", "clipboard: system\n", loom.ClipboardSystem},
		{"both", "clipboard: both\n", loom.ClipboardBoth},
	}
	for _, tc := range cases {
		path := filepath.Join(dir, tc.name+".yaml")
		if err := os.WriteFile(path, []byte(tc.content), 0600); err != nil {
			t.Fatal(err)
		}
		cfg, err := loom.LoadEditorConfig(path)
		if err != nil {
			t.Fatalf("%s: LoadEditorConfig: %v", tc.name, err)
		}
		if cfg.Clipboard != tc.want {
			t.Fatalf("%s: Clipboard = %v, want %v", tc.name, cfg.Clipboard, tc.want)
		}
	}
}

func TestLoadEditorConfigRejectsBadClipboard(t *testing.T) {
	dir := t.TempDir()

	// Unknown mode name
	badMode := filepath.Join(dir, "bad_mode.yaml")
	_ = os.WriteFile(badMode, []byte("clipboard: sometimes\n"), 0600)
	if _, err := loom.LoadEditorConfig(badMode); err == nil || !strings.Contains(err.Error(), "schema validation failed") {
		t.Fatalf("clipboard: sometimes error = %v, want schema validation failed", err)
	}

	// The helper limits are spec-only and not user-configurable
	limits := filepath.Join(dir, "limits.yaml")
	_ = os.WriteFile(limits, []byte("clipboard_timeout: 2s\n"), 0600)
	if _, err := loom.LoadEditorConfig(limits); err == nil || !strings.Contains(err.Error(), "schema validation failed") {
		t.Fatalf("clipboard_timeout error = %v, want schema validation failed", err)
	}
}

func TestLoadEditorConfigInvalidFile(t *testing.T) {
	dir := t.TempDir()

	// Missing explicit path
	missing := filepath.Join(dir, "missing.yaml")
	if _, err := loom.LoadEditorConfig(missing); err == nil {
		t.Fatal("LoadEditorConfig on missing explicit path succeeded, want error")
	}

	// Unknown property
	unknownProp := filepath.Join(dir, "unknown.yaml")
	_ = os.WriteFile(unknownProp, []byte("theme: mc-dark\nunknown_field: 123\n"), 0600)
	if _, err := loom.LoadEditorConfig(unknownProp); err == nil || !strings.Contains(err.Error(), "schema validation failed") {
		t.Fatalf("unknown property error = %v, want schema validation failed", err)
	}

	// Invalid type
	invalidType := filepath.Join(dir, "invalid_type.yaml")
	_ = os.WriteFile(invalidType, []byte("mousegrab: \"yes\"\n"), 0600)
	if _, err := loom.LoadEditorConfig(invalidType); err == nil || !strings.Contains(err.Error(), "schema validation failed") {
		t.Fatalf("invalid type error = %v, want schema validation failed", err)
	}

	// Unknown theme
	unknownTheme := filepath.Join(dir, "unknown_theme.yaml")
	_ = os.WriteFile(unknownTheme, []byte("theme: non_existent_theme\n"), 0600)
	if _, err := loom.LoadEditorConfig(unknownTheme); err == nil || !strings.Contains(err.Error(), "unknown theme") {
		t.Fatalf("unknown theme error = %v, want unknown theme error", err)
	}
}

// TestLoadEditorConfigPrimary covers the issue 489 setting: the spec default,
// both names, and a rejected unknown value.
func TestLoadEditorConfigPrimary(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := loom.LoadEditorConfig("")
	if err != nil {
		t.Fatalf("LoadEditorConfig(\"\"): %v", err)
	}
	if want, _ := loom.ParsePrimaryMode(loom.SpeccedDefaults.Editor.Primary); cfg.Primary != want || want != loom.PrimaryBoth {
		t.Fatalf("Primary = %v, want spec default both", cfg.Primary)
	}
	dir := t.TempDir()
	for name, want := range map[string]loom.PrimaryMode{"off": loom.PrimaryOff, "internal": loom.PrimaryInternal, "system": loom.PrimarySystem, "both": loom.PrimaryBoth} {
		path := filepath.Join(dir, name+".yaml")
		if err := os.WriteFile(path, []byte("primary: "+name+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		cfg, err := loom.LoadEditorConfig(path)
		if err != nil || cfg.Primary != want {
			t.Fatalf("primary: %s gives %v, %v; want %v", name, cfg.Primary, err, want)
		}
	}
	bad := filepath.Join(dir, "bad.yaml")
	_ = os.WriteFile(bad, []byte("primary: sometimes\n"), 0600)
	if _, err := loom.LoadEditorConfig(bad); err == nil || !strings.Contains(err.Error(), "schema validation failed") {
		t.Fatalf("primary: sometimes error = %v, want schema validation failed", err)
	}
}
