// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package loom

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"
	"gopkg.in/yaml.v3"
)

//go:embed spec/schemas/editor.schema.json
var editorSchemaJSON []byte

var (
	editorSchemaOnce sync.Once
	editorSchema     *jsonschema.Resolved
	editorSchemaErr  error
)

// EditorConfig holds preferences loaded from editor.yaml or spec defaults.
type EditorConfig struct {
	Theme     string        `yaml:"theme" json:"theme"`
	MouseGrab bool          `yaml:"mousegrab" json:"mousegrab"`
	AltScreen bool          `yaml:"altscreen" json:"altscreen"`
	Clipboard ClipboardMode `yaml:"clipboard" json:"clipboard"`
	Primary   PrimaryMode   `yaml:"primary" json:"primary"`
}

// UnmarshalYAML reads a clipboard mode name: terminal, system or both.
func (m *ClipboardMode) UnmarshalYAML(value *yaml.Node) error {
	var name string
	if err := value.Decode(&name); err != nil {
		return err
	}
	mode, err := ParseClipboardMode(name)
	if err != nil {
		return err
	}
	*m = mode
	return nil
}

// DefaultEditorConfigPath returns the XDG config path for editor.yaml (~/.config/loom/editor.yaml).
func DefaultEditorConfigPath() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, SpeccedDefaults.Editor.ConfigDirectory, SpeccedDefaults.Editor.ConfigFile)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(SpeccedDefaults.Editor.ConfigFallbackDirectory, SpeccedDefaults.Editor.ConfigDirectory, SpeccedDefaults.Editor.ConfigFile)
	}
	return filepath.Join(home, SpeccedDefaults.Editor.ConfigFallbackDirectory, SpeccedDefaults.Editor.ConfigDirectory, SpeccedDefaults.Editor.ConfigFile)
}

// LoadEditorConfig loads, parses, and validates editor preferences.
// If path is empty, DefaultEditorConfigPath() is checked. Missing default path returns spec defaults.
func LoadEditorConfig(path string) (EditorConfig, error) {
	mode, err := ParseClipboardMode(SpeccedDefaults.Editor.Clipboard)
	if err != nil {
		return EditorConfig{}, fmt.Errorf("spec editor.clipboard: %w", err)
	}
	primary, err := ParsePrimaryMode(SpeccedDefaults.Editor.Primary)
	if err != nil {
		return EditorConfig{}, fmt.Errorf("spec editor.primary: %w", err)
	}
	defaults := EditorConfig{
		Theme:     SpeccedDefaults.Editor.Theme,
		MouseGrab: SpeccedDefaults.Editor.MouseGrab,
		AltScreen: SpeccedDefaults.Editor.AltScreen,
		Clipboard: mode,
		Primary:   primary,
	}

	explicitPath := path != ""
	if path == "" {
		path = DefaultEditorConfigPath()
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) && !explicitPath {
			return defaults, nil
		}
		return defaults, fmt.Errorf("editor config %s: %w", path, err)
	}

	if err := ValidateEditorConfigYAML(data); err != nil {
		return defaults, fmt.Errorf("editor config %s: %w", path, err)
	}

	cfg := defaults
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return defaults, fmt.Errorf("editor config %s: parse yaml: %w", path, err)
	}

	if cfg.Theme != "" && !ThemeExists(cfg.Theme) {
		return defaults, fmt.Errorf("editor config %s: unknown theme %q", path, cfg.Theme)
	}

	return cfg, nil
}

// ValidateEditorConfigYAML validates raw YAML bytes against spec/schemas/editor.schema.json.
func ValidateEditorConfigYAML(data []byte) error {
	editorSchemaOnce.Do(func() {
		var schema jsonschema.Schema
		if err := json.Unmarshal(editorSchemaJSON, &schema); err != nil {
			editorSchemaErr = fmt.Errorf("parse editor schema: %w", err)
			return
		}
		resolved, err := schema.Resolve(nil)
		if err != nil {
			editorSchemaErr = fmt.Errorf("resolve editor schema: %w", err)
			return
		}
		editorSchema = resolved
	})
	if editorSchemaErr != nil {
		return editorSchemaErr
	}

	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var node yaml.Node
	if err := decoder.Decode(&node); err != nil {
		return fmt.Errorf("invalid YAML syntax: %w", err)
	}

	var rawValue any
	if err := node.Decode(&rawValue); err != nil {
		return fmt.Errorf("invalid YAML structure: %w", err)
	}

	jsonData, err := json.Marshal(rawValue)
	if err != nil {
		return fmt.Errorf("convert YAML to JSON: %w", err)
	}

	var document map[string]any
	if err := json.Unmarshal(jsonData, &document); err != nil {
		return fmt.Errorf("convert JSON to map: %w", err)
	}

	if err := editorSchema.Validate(document); err != nil {
		return fmt.Errorf("schema validation failed: %w", err)
	}

	return nil
}
