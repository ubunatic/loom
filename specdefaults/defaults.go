// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package specdefaults loads and validates Loom's runtime configuration independently of the root package.
package specdefaults

import (
	"fmt"
	"reflect"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	"ubunatic.com/loom/measure"
	"ubunatic.com/loom/spec"
)

var defaultsYAML = func() []byte {
	data, err := spec.DefaultsYAML()
	if err != nil {
		panic(fmt.Sprintf("loom: read spec/defaults.yaml: %v", err))
	}
	return data
}()

// LibDefaults represents specced runtime defaults loaded from spec/defaults.yaml.
type LibDefaults struct {
	KeyCaps        KeyCapDefaults       `yaml:"keycaps"`
	QuitKeys       []string             `yaml:"quit_keys"`
	EscapeQuits    bool                 `yaml:"escape_quits"`
	Pane           PaneDefaults         `yaml:"pane"`
	TextEntry      TextEntryDefaults    `yaml:"text_entry"`
	Scrollbar      ScrollbarDefaults    `yaml:"scrollbar"`
	Mouse          MouseDefaults        `yaml:"mouse"`
	Monitor        MonitorDefaults      `yaml:"monitor"`
	Splash         SplashDefaults       `yaml:"splash"`
	Spinner        SpinnerDefaults      `yaml:"spinner"`
	Graph          spec.GraphDefaults   `yaml:"graph"`
	ProgressBar    ProgressBarDefaults  `yaml:"progress_bar"`
	Media          MediaDefaults        `yaml:"media"`
	Clock          ClockDefaults        `yaml:"clock"`
	PaintCanvas    PaintCanvasDefaults  `yaml:"paint_canvas"`
	Editor         EditorDefaults       `yaml:"editor"`
	SearchBar      SearchBarDefaults    `yaml:"search_bar"`
	ColorPicker    ColorPickerDefaults  `yaml:"color_picker"`
	RichTextEdit   RichTextEditDefaults `yaml:"rich_text_edit"`
	NumberInput    NumberInputDefaults  `yaml:"number_input"`
	Toggle         ToggleDefaults       `yaml:"toggle"`
	Paginator      PaginatorDefaults    `yaml:"paginator"`
	Tree           TreeDefaults         `yaml:"tree"`
	Split          SplitDefaults        `yaml:"split"`
	Choice         ChoiceDefaults       `yaml:"choice"`
	Table          TableDefaults        `yaml:"table"`
	Tabs           TabsDefaults         `yaml:"tabs"`
	View           ViewDefaults         `yaml:"view"`
	Menu           MenuDefaults         `yaml:"menu"`
	KeyHelp        KeyHelpDefaults      `yaml:"key_help"`
	Form           FormDefaults         `yaml:"form"`
	Settings       SettingsDefaults     `yaml:"settings"`
	Session        SessionDefaults      `yaml:"session"`
	KeyConventions []KeyConvention      `yaml:"key_conventions"`
}

// ColorPickerDefaults defines the ColorPicker's palette, marker color, labels, glyphs and keys.
type ColorPickerDefaults struct {
	Palette          []int               `yaml:"palette"`
	InitialTarget    string              `yaml:"initial_target"`
	SwatchWidth      int                 `yaml:"swatch_width"`
	LeadingPadding   int                 `yaml:"leading_padding"`
	PreviewPadding   int                 `yaml:"preview_padding"`
	PreviewWidth     int                 `yaml:"preview_width"`
	TrailingPadding  int                 `yaml:"trailing_padding"`
	InactiveMarkerFG int                 `yaml:"inactive_marker_fg"`
	ShowPreview      bool                `yaml:"show_preview"`
	Labels           ColorPickerLabels   `yaml:"labels"`
	Glyphs           ColorPickerGlyphs   `yaml:"glyphs"`
	Bindings         map[string][]string `yaml:"bindings"`
}

type ColorPickerLabels struct {
	Preview string `yaml:"preview"`
}

type ColorPickerGlyphs struct {
	Swatch    string `yaml:"swatch"`
	Reset     string `yaml:"reset"`
	EdgeLower string `yaml:"edge_lower"`
	EdgeUpper string `yaml:"edge_upper"`
}

// Validate checks the configured defaults.
func (d ColorPickerDefaults) Validate() error {
	if len(d.Palette) == 0 || len(d.Palette) > 256 || d.SwatchWidth < 1 || d.LeadingPadding < 0 || d.TrailingPadding < 0 || d.PreviewPadding < 0 || d.PreviewWidth < 1 || d.InactiveMarkerFG < 0 || d.InactiveMarkerFG > 255 {
		return fmt.Errorf("color_picker palette, widths and padding must be valid")
	}
	seen := make(map[int]bool, len(d.Palette))
	for _, color := range d.Palette {
		if color < 0 || color > 255 || seen[color] {
			return fmt.Errorf("color_picker palette values must be unique indexes from 0 to 255")
		}
		seen[color] = true
	}
	if d.InitialTarget != "fg" && d.InitialTarget != "bg" {
		return fmt.Errorf("color_picker.initial_target must be fg or bg")
	}
	if d.ShowPreview && d.Labels.Preview == "" {
		return fmt.Errorf("color_picker preview label must not be empty when preview is enabled")
	}
	if d.ShowPreview && d.PreviewWidth < measure.StringWidth(d.Labels.Preview)+2*d.PreviewPadding {
		return fmt.Errorf("color_picker preview_width must fit the label and its horizontal padding")
	}
	if d.Glyphs.Swatch == "" || d.Glyphs.Reset == "" || d.Glyphs.EdgeLower == "" || d.Glyphs.EdgeUpper == "" || measure.StringWidth(d.Glyphs.Swatch) != d.SwatchWidth || measure.StringWidth(d.Glyphs.Reset) != d.SwatchWidth || measure.StringWidth(d.Glyphs.EdgeLower) != 1 || measure.StringWidth(d.Glyphs.EdgeUpper) != 1 {
		return fmt.Errorf("color_picker swatches must match swatch_width and edge glyphs must be one display cell")
	}
	for _, name := range []string{"apply", "select", "row_bg", "row_fg", "close", "left", "right", "home"} {
		if len(d.Bindings[name]) == 0 {
			return fmt.Errorf("color_picker.bindings.%s must not be empty", name)
		}
	}
	return nil
}

// KeyCapDefaults defines the modifier glyphs KeyCap renders, in display order.
type KeyCapDefaults struct {
	Modifiers []KeyCapModifier `yaml:"modifiers"`
}

// KeyCapModifier maps a binding modifier name (shift, ctrl, alt) to its glyph.
type KeyCapModifier struct {
	Name  string `yaml:"name"`
	Glyph string `yaml:"glyph"`
}

// EditorDefaults defines specced defaults for the Loom editor.
type EditorDefaults struct {
	SearchRegex              bool   `yaml:"search_regex"`
	SearchCaseInsensitive    bool   `yaml:"search_case_insensitive"`
	ScreenshotFirstNumber    int    `yaml:"screenshot_first_number"`
	ScreenshotSafeCharacters string `yaml:"screenshot_safe_characters"`
	ScreenshotReplacement    string `yaml:"screenshot_replacement"`
	ConfigDirectory          string `yaml:"config_directory"`
	ConfigFile               string `yaml:"config_file"`
	ConfigFallbackDirectory  string `yaml:"config_fallback_directory"`

	Title                   string   `yaml:"title"`
	InitialHeight           int      `yaml:"initial_height"`
	MaxCols                 int      `yaml:"max_cols"`
	Resizeable              bool     `yaml:"resizeable"`
	ShowFileBar             bool     `yaml:"show_file_bar"`
	ShowSidePanel           bool     `yaml:"show_side_panel"`
	BrowserMaxWidth         int      `yaml:"browser_max_width"`
	BrowserWidthDivisor     int      `yaml:"browser_width_divisor"`
	BrowserMinWidth         int      `yaml:"browser_min_width"`
	BrowserNarrowDivisor    int      `yaml:"browser_narrow_divisor"`
	SearchMaxWidth          int      `yaml:"search_max_width"`
	SearchMaxHeight         int      `yaml:"search_max_height"`
	FooterMinHeight         int      `yaml:"footer_min_height"`
	ShowStatusBar           bool     `yaml:"show_status_bar"`
	ShowHints               bool     `yaml:"show_hints"`
	TitlePrefix             string   `yaml:"title_prefix"`
	TitleSuffix             string   `yaml:"title_suffix"`
	DividerGlyph            string   `yaml:"divider_glyph"`
	BrowserDividerGlyph     string   `yaml:"browser_divider_glyph"`
	PositionFormat          string   `yaml:"position_format"`
	Truncation              string   `yaml:"truncation"`
	SavedPrefix             string   `yaml:"saved_prefix"`
	UnsavedTitle            string   `yaml:"unsaved_title"`
	UnsavedMessage          string   `yaml:"unsaved_message"`
	SaveLabel               string   `yaml:"save_label"`
	DiscardLabel            string   `yaml:"discard_label"`
	CancelLabel             string   `yaml:"cancel_label"`
	SearchTitle             string   `yaml:"search_title"`
	InvalidRegex            string   `yaml:"invalid_regex"`
	NoMatches               string   `yaml:"no_matches"`
	MatchFormat             string   `yaml:"match_format"`
	SearchNavigationHint    string   `yaml:"search_navigation_hint"`
	NormalLabel             string   `yaml:"normal_label"`
	RegexLabel              string   `yaml:"regex_label"`
	ModeMarker              string   `yaml:"mode_marker"`
	RegexKeyCap             string   `yaml:"regex_key_cap"`
	ScreenshotDirectory     []string `yaml:"screenshot_directory"`
	ScreenshotMarker        string   `yaml:"screenshot_marker"`
	ScreenshotNumberWidth   int      `yaml:"screenshot_number_width"`
	ScreenshotExtension     string   `yaml:"screenshot_extension"`
	ScreenshotUntitled      string   `yaml:"screenshot_untitled"`
	ScreenshotWidth         int      `yaml:"screenshot_width"`
	ScreenshotHeight        int      `yaml:"screenshot_height"`
	ScreenshotDirectoryMode uint32   `yaml:"screenshot_directory_mode"`
	ScreenshotFileMode      uint32   `yaml:"screenshot_file_mode"`
	ScreenshotSavedPrefix   string   `yaml:"screenshot_saved_prefix"`
	BoxDropPriority         int      `yaml:"box_drop_priority"`
	ScreenshotDropPriority  int      `yaml:"screenshot_drop_priority"`

	StatusIcons                  EditorStatusIcons `yaml:"status_icons"`
	Theme                        string            `yaml:"theme"`
	MouseGrab                    bool              `yaml:"mousegrab"`
	AltScreen                    bool              `yaml:"altscreen"`
	Clipboard                    string            `yaml:"clipboard"`
	ClipboardTimeout             time.Duration     `yaml:"clipboard_timeout"`
	ClipboardMaxBytes            int               `yaml:"clipboard_max_bytes"`
	Primary                      string            `yaml:"primary"`
	HotkeySaveKey                string            `yaml:"hotkey_save_key"`
	HotkeyFilesKey               string            `yaml:"hotkey_files_key"`
	HotkeyFilesSecondaryBinding  string            `yaml:"hotkey_files_secondary_binding"`
	HotkeySearchSecondaryBinding string            `yaml:"hotkey_search_secondary_binding"`
	HotkeyBoxKey                 string            `yaml:"hotkey_box_key"`
	HotkeyFilesBinding           string            `yaml:"hotkey_files_binding"`
	HotkeyFilesLabel             string            `yaml:"hotkey_files_label"`
	HotkeySearchKey              string            `yaml:"hotkey_search_key"`
	HotkeySearchBinding          string            `yaml:"hotkey_search_binding"`
	HotkeySearchLabel            string            `yaml:"hotkey_search_label"`
	HotkeyBoxBinding             string            `yaml:"hotkey_box_binding"`
	HotkeyBoxLabel               string            `yaml:"hotkey_box_label"`
	HotkeyMouseGrabKey           string            `yaml:"hotkey_mousegrab_key"`
	HotkeyMouseGrabBinding       string            `yaml:"hotkey_mousegrab_binding"`
	HotkeyMouseGrabLabel         string            `yaml:"hotkey_mousegrab_label"`
	MouseGrabDropPriority        int               `yaml:"mousegrab_drop_priority"`
	SearchPrompt                 string            `yaml:"search_prompt"`
	SearchPlaceholder            string            `yaml:"search_placeholder"`
	HotkeyScreenshotBinding      string            `yaml:"hotkey_screenshot_binding"`
	HotkeyScreenshotLabel        string            `yaml:"hotkey_screenshot_label"`
}

// EditorStatusIcons defines compact editor status caps and their colors.
type EditorStatusIcons struct {
	Theme    string `yaml:"theme"`
	MouseOn  string `yaml:"mouse_on"`
	MouseOff string `yaml:"mouse_off"`
	AltOn    string `yaml:"alt_on"`
	AltOff   string `yaml:"alt_off"`
	FG       int    `yaml:"fg"`
	BG       int    `yaml:"bg"`
}

// RichTextEditDefaults defines selection and popover presentation defaults.
type RichTextEditDefaults struct {
	Bindings               map[string][]string `yaml:"bindings"`
	UndoLimit              int                 `yaml:"undo_limit"`
	MultiClickWindow       time.Duration       `yaml:"multi_click_window"`
	ShowCursor             bool                `yaml:"show_cursor"`
	ShowPopover            bool                `yaml:"show_popover"`
	HelpTitle              string              `yaml:"help_title"`
	HelpMaxWidth           int                 `yaml:"help_max_width"`
	HelpMaxHeight          int                 `yaml:"help_max_height"`
	HelpPageStep           int                 `yaml:"help_page_step"`
	HelpFooter             string              `yaml:"help_footer"`
	SaveTitle              string              `yaml:"save_title"`
	ConvertTitle           string              `yaml:"convert_title"`
	ConvertBody            string              `yaml:"convert_body"`
	ConvertMarkdownOmitted string              `yaml:"convert_markdown_omitted"`
	ConvertKeepMarkdown    string              `yaml:"convert_keep_markdown"`
	ConvertKeepANSI        string              `yaml:"convert_keep_ansi"`
	ConvertKeepTUI         string              `yaml:"convert_keep_tui"`
	ConvertClear           string              `yaml:"convert_clear"`
	ConvertOverwriteTitle  string              `yaml:"convert_overwrite_title"`
	ConvertOverwriteBody   string              `yaml:"convert_overwrite_body"`
	ConvertOverwriteButton string              `yaml:"convert_overwrite_button"`
	FileMode               uint32              `yaml:"file_mode"`
	FinalNewline           bool                `yaml:"final_newline"`
	CreateMissingFile      bool                `yaml:"create_missing_file"`
	FileTypes              FileTypesDefaults   `yaml:"file_types"`
	ViewLabel              string              `yaml:"view_label"`
	EditLabel              string              `yaml:"edit_label"`
	UntitledName           string              `yaml:"untitled_name"`
	UntitledFileName       string              `yaml:"untitled_file_name"`
	BoxHint                string              `yaml:"box_hint"`
	StatusSeparator        string              `yaml:"status_separator"`
	StatusTruncation       string              `yaml:"status_truncation"`
	PopoverMinWidth        int                 `yaml:"popover_min_width"`

	ActionClosesMenu          bool   `yaml:"action_closes_menu"`
	MenuFocusKey              string `yaml:"menu_focus_key"`
	ArrowsCancelUnfocusedMenu bool   `yaml:"arrows_cancel_unfocused_menu"`
	UnselectAfterAction       bool   `yaml:"unselect_after_action"`
	UnselectOnCancel          bool   `yaml:"unselect_on_cancel"`
	PopupOpenKey              string `yaml:"popup_open_key"`
	AutoPopupOnSelection      bool   `yaml:"auto_popup_on_selection"`
	PopupOpenDelayMS          int    `yaml:"popup_open_delay_ms"`
	CycleNavigation           bool   `yaml:"cycle_navigation"`
	PositionPreference        string `yaml:"position_preference"`
	DismissOnScroll           bool   `yaml:"dismiss_on_scroll"`
	MouseHoverFocus           bool   `yaml:"mouse_hover_focus"`

	ToolbarFG               int           `yaml:"toolbar_fg"`
	ToolbarBG               int           `yaml:"toolbar_bg"`
	SeparatorGlyph          string        `yaml:"separator_glyph"`
	SeparatorFG             int           `yaml:"separator_fg"`
	SeparatorBG             int           `yaml:"separator_bg"`
	PointerUpGlyph          string        `yaml:"pointer_up_glyph"`
	PointerDownGlyph        string        `yaml:"pointer_down_glyph"`
	PointerFG               int           `yaml:"pointer_fg"`
	BoxDrawLabel            string        `yaml:"box_draw_label"`
	PopoverLabels           []string      `yaml:"popover_labels"`
	PopoverHotkeys          []string      `yaml:"popover_hotkeys"`
	PopoverHotkeyIndices    []int         `yaml:"popover_hotkey_indices"`
	PopoverHamburgerLabel   string        `yaml:"popover_hamburger_label"`
	PopoverHamburgerItems   []string      `yaml:"popover_hamburger_items"`
	PopoverHamburgerActions []string      `yaml:"popover_hamburger_actions"`
	BoxStyleLabels          []string      `yaml:"box_style_labels"`
	BoxStyleDefault         string        `yaml:"box_style_default"`
	GhostCursorEnabled      bool          `yaml:"ghost_cursor_enabled"`
	PopoverFocusFG          int           `yaml:"popover_focus_fg"`
	LinkFG                  int           `yaml:"link_fg"`
	LinkUnderline           bool          `yaml:"link_underline"`
	SavePopupMaxWidth       int           `yaml:"save_popup_max_width"`
	SavePopupMaxHeight      int           `yaml:"save_popup_max_height"`
	StateUntitledLabel      string        `yaml:"state_untitled_label"`
	StateSavedLabel         string        `yaml:"state_saved_label"`
	StateModifiedLabel      string        `yaml:"state_modified_label"`
	StateErrorLabel         string        `yaml:"state_error_label"`
	FileMenuTitle           string        `yaml:"file_menu_title"`
	FileMenuMnemonic        string        `yaml:"file_menu_mnemonic"`
	HotkeyHelpBinding       string        `yaml:"hotkey_help_binding"`
	HotkeyHelpLabel         string        `yaml:"hotkey_help_label"`
	HotkeySaveBinding       string        `yaml:"hotkey_save_binding"`
	HotkeySaveLabel         string        `yaml:"hotkey_save_label"`
	HotkeySaveAsLabel       string        `yaml:"hotkey_save_as_label"`
	HotkeyOpenBinding       string        `yaml:"hotkey_open_binding"`
	HotkeyOpenLabel         string        `yaml:"hotkey_open_label"`
	HotkeyCloseBinding      string        `yaml:"hotkey_close_binding"`
	HotkeyCloseLabel        string        `yaml:"hotkey_close_label"`
	HotkeyViewEditBinding   string        `yaml:"hotkey_view_edit_binding"`
	HotkeyQuitBinding       string        `yaml:"hotkey_quit_binding"`
	HotkeyQuitLabel         string        `yaml:"hotkey_quit_label"`
	HelpSections            []HelpSection `yaml:"help_sections"`
}

// HelpEntry is one row of a help section. Keys are bindings rendered with
// KeyCap; Cap overrides the rendered keycap text; Ref names a
// RichTextEditDefaults hotkey (e.g. "HotkeySave") whose binding and label fill
// the row.
type HelpEntry struct {
	Keys  []string `yaml:"keys"`
	Cap   string   `yaml:"cap"`
	Ref   string   `yaml:"ref"`
	Label string   `yaml:"label"`
}

// HelpSection is a titled group of help entries.
type HelpSection struct {
	Title   string      `yaml:"title"`
	Entries []HelpEntry `yaml:"entries"`
}

// HelpRef resolves a HelpEntry.Ref such as "HotkeySave" to its binding and label.
func (d RichTextEditDefaults) HelpRef(ref string) (binding, label string, ok bool) {
	v := reflect.ValueOf(d)
	b, l := v.FieldByName(ref+"Binding"), v.FieldByName(ref+"Label")
	if !b.IsValid() || !l.IsValid() || b.Kind() != reflect.String || l.Kind() != reflect.String {
		return "", "", false
	}
	return b.String(), l.String(), true
}

// Validate checks the configured defaults.
func (d RichTextEditDefaults) Validate() error {
	if d.UndoLimit < 1 || d.MultiClickWindow <= 0 || d.HelpPageStep < 1 || d.HelpMaxWidth < 1 || d.HelpMaxHeight < 1 || d.PopoverMinWidth < 1 {
		return fmt.Errorf("rich_text_edit limits and timings must be positive")
	}
	for name, keys := range d.Bindings {
		if len(keys) == 0 {
			return fmt.Errorf("rich_text_edit.bindings.%s must not be empty", name)
		}
	}

	if d.PopupOpenKey == "" {
		return fmt.Errorf("rich_text_edit popup_open_key must not be empty")
	}
	if d.PopupOpenDelayMS < 0 {
		return fmt.Errorf("rich_text_edit.popup_open_delay_ms must be nonnegative")
	}
	switch d.PositionPreference {
	case "above", "below", "smart":
	default:
		return fmt.Errorf("rich_text_edit.position_preference must be above, below or smart")
	}
	if len(d.HelpSections) == 0 {
		return fmt.Errorf("rich_text_edit.help_sections must not be empty")
	}
	for _, section := range d.HelpSections {
		if section.Title == "" || len(section.Entries) == 0 {
			return fmt.Errorf("rich_text_edit.help_sections need a title and entries")
		}
		for _, entry := range section.Entries {
			if _, _, ok := d.HelpRef(entry.Ref); entry.Ref != "" && !ok {
				return fmt.Errorf("rich_text_edit.help_sections: unknown ref %q", entry.Ref)
			}
			if entry.Ref == "" && (entry.Label == "" || (len(entry.Keys) == 0 && entry.Cap == "")) {
				return fmt.Errorf("rich_text_edit.help_sections %q: entry needs label and keys or cap", section.Title)
			}
		}
	}
	for _, color := range []struct {
		name  string
		value int
	}{
		{"toolbar_fg", d.ToolbarFG}, {"toolbar_bg", d.ToolbarBG},
		{"separator_fg", d.SeparatorFG}, {"separator_bg", d.SeparatorBG}, {"pointer_fg", d.PointerFG}, {"popover_focus_fg", d.PopoverFocusFG}, {"link_fg", d.LinkFG},
	} {
		if color.value < 0 || color.value > 255 {
			return fmt.Errorf("rich_text_edit.%s must be between 0 and 255", color.name)
		}
	}
	if d.SeparatorGlyph == "" || d.PointerUpGlyph == "" || d.PointerDownGlyph == "" {
		return fmt.Errorf("rich_text_edit glyphs must not be empty")
	}
	if len(d.PopoverLabels) != 7 {
		return fmt.Errorf("rich_text_edit.popover_labels must contain 7 labels")
	}
	if len(d.PopoverHotkeys) != len(d.PopoverLabels)+1 || len(d.PopoverHotkeyIndices) != len(d.PopoverHotkeys) {
		return fmt.Errorf("rich_text_edit popover hotkeys and indices must match toolbar items")
	}
	for i, hotkey := range d.PopoverHotkeys {
		if hotkey != "" && (len([]rune(hotkey)) != 1 || d.PopoverHotkeyIndices[i] < 0 || d.PopoverHotkeyIndices[i] >= len([]rune(append(append([]string(nil), d.PopoverLabels...), d.PopoverHamburgerLabel)[i]))) {
			return fmt.Errorf("rich_text_edit.popover_hotkeys item %d has invalid key or rune index", i)
		}
		if hotkey == "" && d.PopoverHotkeyIndices[i] != -1 {
			return fmt.Errorf("rich_text_edit.popover_hotkey_indices item %d must be -1 without a hotkey", i)
		}
	}
	if d.PopoverHamburgerLabel == "" || len(d.PopoverHamburgerItems) == 0 || len(d.PopoverHamburgerItems) != len(d.PopoverHamburgerActions) {
		return fmt.Errorf("rich_text_edit hamburger label and items must not be empty")
	}
	for i, action := range d.PopoverHamburgerActions {
		if action != "select_all" || d.PopoverHamburgerItems[i] == "" {
			return fmt.Errorf("rich_text_edit hamburger item %d has invalid label or action", i)
		}
	}
	if d.BoxDrawLabel == "" {
		return fmt.Errorf("rich_text_edit.box_draw_label must not be empty")
	}
	if len(d.BoxStyleLabels) != 2 || d.BoxStyleLabels[0] == "" || d.BoxStyleLabels[1] == "" {
		return fmt.Errorf("rich_text_edit.box_style_labels must contain two non-empty labels")
	}
	if d.BoxStyleDefault != "plain" && d.BoxStyleDefault != "rounded" {
		return fmt.Errorf("rich_text_edit.box_style_default must be plain or rounded")
	}
	if d.StateUntitledLabel == "" || d.StateSavedLabel == "" || d.StateModifiedLabel == "" || d.StateErrorLabel == "" {
		return fmt.Errorf("rich_text_edit state labels must be non-empty")
	}
	if d.SavePopupMaxWidth < 8 || d.SavePopupMaxHeight < 7 {
		return fmt.Errorf("rich_text_edit save popup dimensions must fit a bordered picker")
	}
	for _, label := range []string{d.ConvertTitle, d.ConvertBody, d.ConvertMarkdownOmitted, d.ConvertKeepMarkdown, d.ConvertKeepANSI, d.ConvertKeepTUI, d.ConvertClear, d.ConvertOverwriteTitle, d.ConvertOverwriteBody, d.ConvertOverwriteButton, d.UntitledFileName} {
		if label == "" {
			return fmt.Errorf("rich_text_edit save prompt labels and untitled_file_name must not be empty")
		}
	}
	for _, label := range d.PopoverLabels {
		if label == "" {
			return fmt.Errorf("rich_text_edit.popover_labels must not contain empty labels")
		}
	}
	return d.FileTypes.validate()
}

// FileTypesDefaults maps file names to the edit modes of rich_text_edit.
// Extensions start with a dot; plain_names match a whole base name.
type FileTypesDefaults struct {
	Default      string   `yaml:"default"`
	ANSI         []string `yaml:"ansi"`
	TUI          []string `yaml:"tui"`
	Markdown     []string `yaml:"markdown"`
	Plain        []string `yaml:"plain"`
	PlainNames   []string `yaml:"plain_names"`
	ControlGlyph string   `yaml:"control_glyph"`
	// TabStop is the column width between tab stops in text files.
	TabStop int `yaml:"tab_stop"`
	// StylingHelpTitle names the help section that lists colour, box and
	// style keys; text files hide it.
	StylingHelpTitle string `yaml:"styling_help_title"`
	// MarkdownHelpHidden lists label prefixes of help rows that Markdown files hide.
	MarkdownHelpHidden []string `yaml:"markdown_help_hidden"`
	// StyleRefusedNotice is the status shown when a Markdown style action would not read back.
	StyleRefusedNotice string `yaml:"style_refused_notice"`
}

func (t FileTypesDefaults) validate() error {
	switch t.Default {
	case "ansi", "tui", "markdown", "plain":
	default:
		return fmt.Errorf("rich_text_edit.file_types.default must be ansi, tui, markdown or plain")
	}
	if t.StylingHelpTitle == "" {
		return fmt.Errorf("rich_text_edit.file_types.styling_help_title must not be empty")
	}
	if t.StyleRefusedNotice == "" {
		return fmt.Errorf("rich_text_edit.file_types.style_refused_notice must not be empty")
	}
	for _, group := range []struct {
		name string
		exts []string
	}{{"ansi", t.ANSI}, {"tui", t.TUI}, {"markdown", t.Markdown}, {"plain", t.Plain}} {
		if len(group.exts) == 0 {
			return fmt.Errorf("rich_text_edit.file_types.%s must list at least one extension", group.name)
		}
		for _, ext := range group.exts {
			if len(ext) < 2 || !strings.HasPrefix(ext, ".") || strings.ContainsAny(ext, `/\`) {
				return fmt.Errorf("rich_text_edit.file_types.%s has invalid extension %q", group.name, ext)
			}
		}
	}
	if len(t.PlainNames) == 0 {
		return fmt.Errorf("rich_text_edit.file_types.plain_names must list at least one name")
	}
	for _, name := range t.PlainNames {
		if name == "" || strings.ContainsAny(name, `/\`) {
			return fmt.Errorf("rich_text_edit.file_types.plain_names has invalid name %q", name)
		}
	}
	if t.TabStop < 1 || t.TabStop > 64 {
		return fmt.Errorf("rich_text_edit.file_types.tab_stop must be between 1 and 64")
	}
	if t.ControlGlyph == "" {
		return fmt.Errorf("rich_text_edit.file_types.control_glyph must not be empty")
	}
	return nil
}

// NumberInputDefaults defines specced defaults for NumberInput.
type NumberInputDefaults struct {
	Step         float64 `yaml:"step"`
	LeftGlyph    string  `yaml:"left_glyph"`
	RightGlyph   string  `yaml:"right_glyph"`
	InvalidError string  `yaml:"invalid_error"`
	BelowMinFmt  string  `yaml:"below_min_fmt"`
	AboveMaxFmt  string  `yaml:"above_max_fmt"`
}

// Validate checks the configured defaults.
func (d NumberInputDefaults) Validate() error {
	if d.Step <= 0 {
		return fmt.Errorf("number_input.step must be positive")
	}
	if d.LeftGlyph == "" || d.RightGlyph == "" {
		return fmt.Errorf("number_input glyphs must not be empty")
	}
	if d.InvalidError == "" || d.BelowMinFmt == "" || d.AboveMaxFmt == "" {
		return fmt.Errorf("number_input error formats must not be empty")
	}
	return nil
}

// ToggleDefaults defines specced defaults for Toggle.
type ToggleDefaults struct {
	OnMark  string `yaml:"on_mark"`
	OffMark string `yaml:"off_mark"`
}

// Validate checks the configured defaults.
func (d ToggleDefaults) Validate() error {
	if d.OnMark == "" || d.OffMark == "" {
		return fmt.Errorf("toggle marks must not be empty")
	}
	return nil
}

// PaginatorDefaults defines specced defaults for Paginator.
type PaginatorDefaults struct {
	ActiveDot     string `yaml:"active_dot"`
	InactiveDot   string `yaml:"inactive_dot"`
	NumericFormat string `yaml:"numeric_format"`
}

// Validate checks the configured defaults.
func (d PaginatorDefaults) Validate() error {
	if d.ActiveDot == "" || d.InactiveDot == "" || d.NumericFormat == "" {
		return fmt.Errorf("paginator defaults must not be empty")
	}
	return nil
}

// TreeDefaults defines specced defaults for Tree.
type TreeDefaults struct {
	CollapsedMarker string              `yaml:"collapsed_marker"`
	ExpandedMarker  string              `yaml:"expanded_marker"`
	LeafMarker      string              `yaml:"leaf_marker"`
	Bindings        map[string][]string `yaml:"bindings"`
}

// Validate checks the configured defaults.
func (d TreeDefaults) Validate() error {
	if d.CollapsedMarker == "" || d.ExpandedMarker == "" {
		return fmt.Errorf("tree markers must not be empty")
	}
	for _, action := range []string{"up", "down", "expand_or_enter", "collapse_or_parent", "toggle_or_activate", "page_down", "page_up", "home", "end"} {
		if len(d.Bindings[action]) == 0 {
			return fmt.Errorf("tree.bindings.%s must not be empty", action)
		}
	}
	return nil
}

// SplitDefaults defines specced defaults for Split.
type SplitDefaults struct {
	VerticalDivider   string              `yaml:"vertical_divider"`
	HorizontalDivider string              `yaml:"horizontal_divider"`
	DefaultRatio      float64             `yaml:"default_ratio"`
	DefaultGap        int                 `yaml:"default_gap"`
	Bindings          map[string][]string `yaml:"bindings"`
}

// Validate checks the configured defaults.
func (d SplitDefaults) Validate() error {
	if d.VerticalDivider == "" || d.HorizontalDivider == "" {
		return fmt.Errorf("split dividers must not be empty")
	}
	if d.DefaultRatio < 0 || d.DefaultRatio > 1 {
		return fmt.Errorf("split.default_ratio must be between 0 and 1")
	}
	if d.DefaultGap < 0 {
		return fmt.Errorf("split.default_gap must not be negative")
	}
	for _, action := range []string{"next", "previous", "shrink", "grow"} {
		if len(d.Bindings[action]) == 0 {
			return fmt.Errorf("split.bindings.%s must not be empty", action)
		}
	}
	return nil
}

// ChoiceDefaults defines specced defaults for Choice.
type ChoiceDefaults struct {
	DefaultPlaceholder string              `yaml:"default_placeholder"`
	SelectionMarker    string              `yaml:"selection_marker"`
	UnselectedMarker   string              `yaml:"unselected_marker"`
	CheckedMarker      string              `yaml:"checked_marker"`
	UncheckedMarker    string              `yaml:"unchecked_marker"`
	Bindings           map[string][]string `yaml:"bindings"`
}

// TableDefaults defines sort chrome for Table.
type TableDefaults struct {
	SortAscGlyph    string              `yaml:"sort_asc_glyph"`
	SortDescGlyph   string              `yaml:"sort_desc_glyph"`
	ControlsHintFmt string              `yaml:"controls_hint_fmt"`
	Bindings        map[string][]string `yaml:"bindings"`
}

// Validate checks the configured defaults.
func (d ChoiceDefaults) Validate() error {
	if d.SelectionMarker == "" || d.CheckedMarker == "" || d.UncheckedMarker == "" {
		return fmt.Errorf("choice markers must not be empty")
	}
	for _, action := range []string{"up", "down", "page_up", "page_down", "home", "end", "select", "toggle", "quit", "backspace"} {
		if len(d.Bindings[action]) == 0 {
			return fmt.Errorf("choice.bindings.%s must not be empty", action)
		}
	}
	return nil
}

// Validate checks the configured defaults.
func (d TableDefaults) Validate() error {
	if d.SortAscGlyph == "" || d.SortDescGlyph == "" || d.ControlsHintFmt == "" {
		return fmt.Errorf("table sort glyphs and controls hint format must not be empty")
	}
	for _, action := range []string{"page_up", "page_down", "up", "down", "left", "right", "select", "sort_cycle", "sort_flip", "quit", "backspace"} {
		if len(d.Bindings[action]) == 0 {
			return fmt.Errorf("table.bindings.%s must not be empty", action)
		}
	}
	return nil
}

// TabsKeys configures keyboard navigation for a Tabs widget. Previous, Next,
// and Cycle each name one key. Select maps keys to tab indexes by position.
// Bindings match either KeyEvent.Key or KeyEvent.Text.
type TabsKeys struct {
	Previous string   `yaml:"previous"`
	Next     string   `yaml:"next"`
	Cycle    string   `yaml:"cycle"`
	Select   []string `yaml:"select"`
}

// TabsDefaults defines specced navigation defaults for Tabs.
type TabsDefaults struct {
	Keys TabsKeys `yaml:"keys"`
}

// Validate checks the configured defaults.
func (d TabsDefaults) Validate() error {
	if d.Keys.Previous == "" || d.Keys.Next == "" {
		return fmt.Errorf("tabs.keys.previous and tabs.keys.next must not be empty")
	}
	return nil
}

// ViewDefaults defines specced navigation defaults for View.
type ViewDefaults struct {
	Bindings map[string][]string `yaml:"bindings"`
}

// Validate checks the configured defaults.
func (d ViewDefaults) Validate() error {
	for _, action := range []string{"up", "down", "left", "right", "page_down", "page_up", "half_page_down", "half_page_up", "home", "end", "quit"} {
		if len(d.Bindings[action]) == 0 {
			return fmt.Errorf("view.bindings.%s must not be empty", action)
		}
	}
	return nil
}

// MenuDefaults defines specced navigation and accelerator defaults for Menu and MenuBar.
type MenuDefaults struct {
	CheckedMarker   string              `yaml:"checked_marker"`
	UncheckedMarker string              `yaml:"unchecked_marker"`
	Bindings        map[string][]string `yaml:"bindings"`
}

// KeyHelpDefaults defines the compact key help line shared by KeyHelp.
type KeyHelpDefaults struct {
	Separator string `yaml:"separator"`
}

// Validate checks the configured defaults.
func (d MenuDefaults) Validate() error {
	if d.CheckedMarker == "" || d.UncheckedMarker == "" {
		return fmt.Errorf("menu checked_marker and unchecked_marker must not be empty")
	}
	for _, action := range []string{"open_bar", "cancel", "up", "down", "left", "right", "activate"} {
		if len(d.Bindings[action]) == 0 {
			return fmt.Errorf("menu.bindings.%s must not be empty", action)
		}
	}
	return nil
}

// FormDefaults defines specced navigation defaults for Form.
type FormDefaults struct {
	Bindings map[string][]string `yaml:"bindings"`
}

// Validate checks the configured defaults.
func (d FormDefaults) Validate() error {
	for _, action := range []string{"next", "previous", "cancel", "submit"} {
		if len(d.Bindings[action]) == 0 {
			return fmt.Errorf("form.bindings.%s must not be empty", action)
		}
	}
	return nil
}

// SettingsDefaults defines specced navigation and editing defaults for Settings.
type SettingsDefaults struct {
	Bindings map[string][]string `yaml:"bindings"`
}

// Validate checks the configured defaults.
func (d SettingsDefaults) Validate() error {
	for _, action := range []string{"quit", "up", "down", "activate", "previous", "step_minus", "step_plus", "search"} {
		if len(d.Bindings[action]) == 0 {
			return fmt.Errorf("settings.bindings.%s must not be empty", action)
		}
	}
	return nil
}

// SessionDefaults defines specced defaults for the Loom session command.
type SessionDefaults struct {
	Mouse           string                `yaml:"mouse"`
	Bar             string                `yaml:"bar"`
	ScrollbackLines int                   `yaml:"scrollback_lines"`
	BarLabels       SessionBarLabels      `yaml:"bar_labels"`
	Prefix          string                `yaml:"prefix"`
	Bindings        SessionBindings       `yaml:"bindings"`
	PrefixBindings  SessionPrefixBindings `yaml:"prefix_bindings"`
	Search          SessionSearchDefaults `yaml:"search"`
}

// SessionBarLabels defines the text and glyphs shown in the Loom session bar.
type SessionBarLabels struct {
	Tools       string   `yaml:"tools"`
	Help        string   `yaml:"help"`
	Quit        string   `yaml:"quit"`
	Screenshot  string   `yaml:"screenshot"`
	MouseIcon   string   `yaml:"mouse_icon"`
	Separator   string   `yaml:"separator"`
	NewTab      string   `yaml:"new_tab"`
	NextTab     string   `yaml:"next_tab"`
	PreviousTab string   `yaml:"previous_tab"`
	CloseTab    string   `yaml:"close_tab"`
	SendPrefix  string   `yaml:"send_prefix"`
	ToggleMouse string   `yaml:"toggle_mouse"`
	Search      string   `yaml:"search"`
	Detach      string   `yaml:"detach"`
	DropOrder   []string `yaml:"drop_order"`
}

type SessionBindings struct {
	Screenshot []string `yaml:"screenshot"`
	Quit       []string `yaml:"quit"`
	NewTab     []string `yaml:"new_tab"`
	SelectTab  []string `yaml:"select_tab"`
	Search     []string `yaml:"search"`
}

type SessionPrefixBindings struct {
	Screenshot  []string `yaml:"screenshot"`
	Quit        []string `yaml:"quit"`
	SendPrefix  []string `yaml:"send_prefix"`
	NewTab      []string `yaml:"new_tab"`
	NextTab     []string `yaml:"next_tab"`
	PreviousTab []string `yaml:"previous_tab"`
	CloseTab    []string `yaml:"close_tab"`
	SelectTab   []string `yaml:"select_tab"`
	Help        []string `yaml:"help"`
	ToggleMouse []string `yaml:"toggle_mouse"`
	Search      []string `yaml:"search"`
	Detach      []string `yaml:"detach"`
}

type SessionSearchDefaults struct {
	Prompt       string                `yaml:"prompt"`
	Placeholder  string                `yaml:"placeholder"`
	NoMatch      string                `yaml:"no_match"`
	NextHint     string                `yaml:"next_hint"`
	PreviousHint string                `yaml:"previous_hint"`
	CloseHint    string                `yaml:"close_hint"`
	Bindings     SessionSearchBindings `yaml:"bindings"`
}

type SessionSearchBindings struct {
	Next     []string `yaml:"next"`
	Previous []string `yaml:"previous"`
	Close    []string `yaml:"close"`
}

// Validate checks the configured defaults.
func (d SessionDefaults) Validate() error {
	if d.Mouse != "safe" {
		return fmt.Errorf("session.mouse must be 'safe'")
	}
	if d.Bar != "always" && d.Bar != "tabs" {
		return fmt.Errorf("session.bar must be 'always' or 'tabs'")
	}
	if d.BarLabels.Tools == "" || d.BarLabels.Help == "" || d.BarLabels.Quit == "" || d.BarLabels.Screenshot == "" || d.BarLabels.MouseIcon == "" || d.BarLabels.Separator == "" || d.BarLabels.NewTab == "" || d.BarLabels.NextTab == "" || d.BarLabels.PreviousTab == "" || d.BarLabels.CloseTab == "" || d.BarLabels.SendPrefix == "" || d.BarLabels.ToggleMouse == "" || d.BarLabels.Search == "" || d.BarLabels.Detach == "" || len(d.BarLabels.DropOrder) != 5 {
		return fmt.Errorf("session.bar_labels must configure all labels, glyphs, and five hint drop priorities")
	}
	dropNames := map[string]bool{"tools": true, "help": true, "screenshot": true, "quit": true, "search": true}
	for _, name := range d.BarLabels.DropOrder {
		if !dropNames[name] {
			return fmt.Errorf("session.bar_labels.drop_order contains unknown or duplicate hint %q", name)
		}
		delete(dropNames, name)
	}
	if d.Prefix == "" {
		return fmt.Errorf("session.prefix must not be empty")
	}
	if d.ScrollbackLines < 0 {
		return fmt.Errorf("session.scrollback_lines must not be negative")
	}
	if len(d.Bindings.Screenshot) == 0 || len(d.Bindings.Quit) == 0 || len(d.Bindings.NewTab) == 0 || len(d.Bindings.SelectTab) == 0 || len(d.Bindings.Search) == 0 {
		return fmt.Errorf("session.bindings must configure screenshot, quit, new_tab, select_tab, and search")
	}
	if len(d.PrefixBindings.Screenshot) == 0 || len(d.PrefixBindings.Quit) == 0 || len(d.PrefixBindings.SendPrefix) == 0 ||
		len(d.PrefixBindings.NewTab) == 0 || len(d.PrefixBindings.NextTab) == 0 || len(d.PrefixBindings.PreviousTab) == 0 ||
		len(d.PrefixBindings.CloseTab) == 0 || len(d.PrefixBindings.SelectTab) == 0 || len(d.PrefixBindings.Help) == 0 || len(d.PrefixBindings.ToggleMouse) == 0 || len(d.PrefixBindings.Search) == 0 || len(d.PrefixBindings.Detach) == 0 {
		return fmt.Errorf("session.prefix_bindings must configure screenshot, quit, send_prefix, new_tab, next_tab, previous_tab, close_tab, select_tab, help, toggle_mouse, search, and detach")
	}
	if d.Search.Prompt == "" || d.Search.Placeholder == "" || d.Search.NoMatch == "" || d.Search.NextHint == "" || d.Search.PreviousHint == "" || d.Search.CloseHint == "" ||
		len(d.Search.Bindings.Next) == 0 || len(d.Search.Bindings.Previous) == 0 || len(d.Search.Bindings.Close) == 0 {
		return fmt.Errorf("session.search must configure prompt, labels and navigation bindings")
	}
	return nil
}

// KeyConvention documents a default key convention across library widgets.
type KeyConvention struct {
	Action   string `yaml:"action"`
	Keys     string `yaml:"keys"`
	Applies  string `yaml:"applies"`
	Conflict string `yaml:"conflict"`
}

// SearchBarDefaults defines specced defaults for the SearchBar widget.
type SearchBarDefaults struct {
	Prompt      string `yaml:"prompt"`
	Placeholder string `yaml:"placeholder"`
}

// PaintCanvasDefaults defines stroke tuning controls.
type PaintCanvasDefaults struct {
	TuneLabel       string `yaml:"tune_label"`
	SmoothingLabel  string `yaml:"smoothing_label"`
	SmoothingLevels []int  `yaml:"smoothing_levels"`
}

// ClockDefaults defines the labels for timer and stopwatch controls.
type ClockDefaults struct {
	TickInterval time.Duration `yaml:"tick_interval"`
	Start        string        `yaml:"start"`
	Stop         string        `yaml:"stop"`
	Reset        string        `yaml:"reset"`
}

// MediaDefaults defines user-facing media status and rendering timing defaults.
type MediaDefaults struct {
	PlayLabel        string              `yaml:"play_label"`
	PauseLabel       string              `yaml:"pause_label"`
	DefaultFPS       float64             `yaml:"default_fps"`
	LoadingLabel     string              `yaml:"loading_label"`
	RenderErrorLabel string              `yaml:"render_error_label"`
	LoadingThreshold time.Duration       `yaml:"loading_threshold"`
	LoadingBarWidth  int                 `yaml:"loading_bar_width"`
	ZoomFactor       float64             `yaml:"zoom_factor"`
	PanStep          float64             `yaml:"pan_step"`
	Bindings         map[string][]string `yaml:"bindings"`
	Labels           map[string]string   `yaml:"labels"`
}

// Validate checks the configured defaults.
func (d MediaDefaults) Validate() error {
	if d.LoadingLabel == "" || d.RenderErrorLabel == "" || d.PlayLabel == "" || d.PauseLabel == "" {
		return fmt.Errorf("media labels must not be empty")
	}
	if d.DefaultFPS <= 0 {
		return fmt.Errorf("media.default_fps must be positive")
	}
	if d.LoadingThreshold <= 0 {
		return fmt.Errorf("media.loading_threshold must be positive")
	}
	if d.LoadingBarWidth <= 0 {
		return fmt.Errorf("media.loading_bar_width must be positive")
	}
	if d.ZoomFactor <= 1.0 {
		return fmt.Errorf("media.zoom_factor must be greater than 1")
	}
	if d.PanStep <= 0 {
		return fmt.Errorf("media.pan_step must be positive")
	}
	for _, action := range []string{"play", "zoom_in", "zoom_out", "pan", "reset"} {
		if len(d.Bindings[action]) == 0 {
			return fmt.Errorf("media.bindings.%s must not be empty", action)
		}
		if d.Labels[action] == "" {
			return fmt.Errorf("media.labels.%s must not be empty", action)
		}
	}
	return nil
}

// MouseDefaults defines specced defaults for mouse gestures.
type MouseDefaults struct {
	DoubleClickInterval time.Duration `yaml:"double_click_interval"`
	MovementTolerance   int           `yaml:"movement_tolerance"`
}

// MonitorDefaults configures `loom monitor` (spec/defaults.yaml monitor).
type MonitorDefaults struct {
	QuitWindow time.Duration `yaml:"quit_window"`
	MaxEvents  int           `yaml:"max_events"`
}

// Validate checks the configured defaults.
func (d MouseDefaults) Validate() error {
	if d.DoubleClickInterval <= 0 {
		return fmt.Errorf("mouse.double_click_interval must be positive")
	}
	if d.MovementTolerance < 0 {
		return fmt.Errorf("mouse.movement_tolerance must not be negative")
	}
	return nil
}

// TextEntryDefaults holds the recommended TextEntry prompt, its row bounds and
// the send button label.
type TextEntryDefaults struct {
	Prompt               string `yaml:"prompt"`
	Height               int    `yaml:"height"`
	MinHeight            int    `yaml:"min_height"`
	MaxHeightPercent     int    `yaml:"max_height_percent"`
	FallbackTerminalRows int    `yaml:"fallback_terminal_rows"`
	SendLabel            string `yaml:"send_label"`
}

// Validate requires a non-empty prompt and send label and positive row bounds.
func (d TextEntryDefaults) Validate() error {
	if strings.TrimSpace(d.Prompt) == "" {
		return fmt.Errorf("text_entry.prompt must not be blank")
	}
	if strings.TrimSpace(d.SendLabel) == "" {
		return fmt.Errorf("text_entry.send_label must not be blank")
	}
	if d.Height < 1 || d.MinHeight < 1 || d.FallbackTerminalRows < 1 {
		return fmt.Errorf("text_entry.height, min_height and fallback_terminal_rows must be at least 1")
	}
	if d.MaxHeightPercent < 1 || d.MaxHeightPercent > 100 {
		return fmt.Errorf("text_entry.max_height_percent must be in 1..100")
	}
	return nil
}

// ScrollbarMode controls when a widget displays its scrollbar.
type ScrollbarMode string

const (
	// ScrollbarAuto displays a scrollbar only when content overflows.
	ScrollbarAuto ScrollbarMode = "auto"
	// ScrollbarAlways displays a scrollbar regardless of overflow.
	ScrollbarAlways ScrollbarMode = "always"
	// ScrollbarNever hides the scrollbar and does not reserve its column.
	ScrollbarNever ScrollbarMode = "never"
)

// ScrollbarDefaults defines scrollbar visibility and its one-cell glyphs.
type ScrollbarDefaults struct {
	Mode           ScrollbarMode `yaml:"mode"`
	ForegroundChar string        `yaml:"foreground_char"`
	BackgroundChar string        `yaml:"background_char"`
}

// Validate checks the configured defaults.
func (d ScrollbarDefaults) Validate() error {
	if d.Mode != ScrollbarAuto && d.Mode != ScrollbarAlways && d.Mode != ScrollbarNever {
		return fmt.Errorf("scrollbar.mode must be %q, %q, or %q", ScrollbarAuto, ScrollbarAlways, ScrollbarNever)
	}
	for _, field := range []struct{ name, glyph string }{
		{"foreground_char", d.ForegroundChar},
		{"background_char", d.BackgroundChar},
	} {
		if len(measure.Clusters(field.glyph)) != 1 || measure.StringWidth(field.glyph) != 1 || strings.TrimSpace(field.glyph) == "" {
			return fmt.Errorf("scrollbar.%s must be one visible terminal cell", field.name)
		}
	}
	return nil
}

// PaneDefaults defines specced defaults for Pane.
type PaneDefaults struct {
	MaxCols       int               `yaml:"max_cols"`
	EscKeyTimeout time.Duration     `yaml:"esc_key_timeout"`
	GuardDuration time.Duration     `yaml:"guard_duration"`
	ViewPanStep   int               `yaml:"view_pan_step"`
	KittyKeyboard bool              `yaml:"kitty_keyboard"`
	MinHeight     int               `yaml:"min_height"`
	MaxHeight     int               `yaml:"max_height"`
	Wheel         PaneWheelDefaults `yaml:"wheel"`
}

// PaneWheelDefaults holds the mouse-wheel acceleration curve (issue 451). The
// values are unverified starting points; Pane reads them, Go holds no copy.
type PaneWheelDefaults struct {
	// BurstGapMS is the longest gap, in milliseconds, between same-direction
	// wheel reports that still counts as one burst.
	BurstGapMS int `yaml:"burst_gap_ms"`
	// RampAfter is how many reports a burst may hold at gain 1.
	RampAfter int `yaml:"ramp_after"`
	// RampStep is how many further reports raise the gain by one.
	RampStep int `yaml:"ramp_step"`
	// MaxGain caps how many times one wheel report is delivered.
	MaxGain int `yaml:"max_gain"`
}

// Validate checks the configured defaults.
func (d PaneDefaults) Validate() error {
	if d.MinHeight <= 0 || d.MaxHeight <= 0 {
		return fmt.Errorf("pane.min_height and pane.max_height must be positive")
	}
	if d.MinHeight > d.MaxHeight {
		return fmt.Errorf("pane.min_height must not exceed pane.max_height")
	}
	return d.Wheel.Validate()
}

// Validate checks the wheel curve.
func (d PaneWheelDefaults) Validate() error {
	if d.BurstGapMS <= 0 || d.RampAfter <= 0 || d.RampStep <= 0 || d.MaxGain <= 0 {
		return fmt.Errorf("pane.wheel burst_gap_ms, ramp_after, ramp_step and max_gain must be positive")
	}
	return nil
}

// SplashDefaults defines specced defaults for splash lifecycle and widgets.
type SplashDefaults struct {
	BracketWidth int           `yaml:"bracket_width"`
	PillGap      int           `yaml:"pill_gap"`
	FooterText   string        `yaml:"footer_text"`
	StepText     string        `yaml:"step_text"`
	TickInterval time.Duration `yaml:"tick_interval"`
	HoldDuration time.Duration `yaml:"hold_duration"`
}

// ProgressBarDefaults defines specced defaults for the ProgressBar widget.
type ProgressBarDefaults struct {
	FallbackInterval time.Duration `yaml:"fallback_interval"`
	Width            int           `yaml:"width"`
	DonePattern      string        `yaml:"done_pattern"`
	DemoInterval     time.Duration `yaml:"demo_interval"`
	DemoStep         float64       `yaml:"demo_step"`
}

// SpinnerDefaults defines specced animation timing for Spinner.
type SpinnerDefaults struct {
	TickInterval time.Duration `yaml:"tick_interval"`
}

// Validate checks the configured defaults.
func (d KeyHelpDefaults) Validate() error {
	if d.Separator == "" {
		return fmt.Errorf("key_help.separator must not be empty")
	}
	return nil
}

// Validate checks the configured defaults.
func (d ClockDefaults) Validate() error {
	if d.TickInterval <= 0 {
		return fmt.Errorf("clock.tick_interval must be positive")
	}
	return nil
}

// Validate checks the configured defaults.
func (d ProgressBarDefaults) Validate() error {
	if d.FallbackInterval <= 0 {
		return fmt.Errorf("progress_bar.fallback_interval must be positive")
	}
	return nil
}

// Validate checks the configured defaults.
func (d SpinnerDefaults) Validate() error {
	if d.TickInterval <= 0 {
		return fmt.Errorf("spinner.tick_interval must be positive")
	}
	return nil
}

// Validate checks the clipboard settings. The mode names mirror the
// ClipboardMode and PrimaryMode names of the loom package.
func (d EditorDefaults) Validate() error {
	switch d.Clipboard {
	case "terminal", "system", "both":
	default:
		return fmt.Errorf("editor.clipboard %q must be terminal, system or both", d.Clipboard)
	}
	if d.ClipboardTimeout <= 0 {
		return fmt.Errorf("editor.clipboard_timeout must be positive")
	}
	if d.ClipboardMaxBytes <= 0 {
		return fmt.Errorf("editor.clipboard_max_bytes must be positive")
	}
	switch d.Primary {
	case "off", "internal", "system", "both":
	default:
		return fmt.Errorf("editor.primary %q must be off, internal, system or both", d.Primary)
	}
	return nil
}

// SpeccedDefaults holds the loaded immutable defaults from spec/defaults.yaml.
var SpeccedDefaults = func() LibDefaults {
	var defs LibDefaults
	if err := yaml.Unmarshal(defaultsYAML, &defs); err != nil {
		panic(fmt.Sprintf("loom: parse spec/defaults.yaml: %v", err))
	}
	if err := defs.Editor.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.Pane.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.TextEntry.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.Scrollbar.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.Mouse.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.ColorPicker.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.RichTextEdit.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.NumberInput.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.Toggle.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.Paginator.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.Tree.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.Split.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.Choice.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.Table.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.Tabs.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.View.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.Menu.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.Form.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.Settings.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.Media.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.Session.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.KeyHelp.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.Clock.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.ProgressBar.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if err := defs.Spinner.Validate(); err != nil {
		panic(fmt.Sprintf("loom: spec/defaults.yaml: %v", err))
	}
	if len(defs.KeyConventions) == 0 {
		panic("loom: spec/defaults.yaml: key_conventions must not be empty")
	}
	for _, conv := range defs.KeyConventions {
		if conv.Action == "" || conv.Keys == "" || conv.Applies == "" {
			panic("loom: spec/defaults.yaml: key_conventions entries must have action, keys, and applies")
		}
	}
	return defs
}()
