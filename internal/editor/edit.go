// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package editor

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"ubunatic.com/loom"
	"ubunatic.com/loom/media"
)

type editFocus int

const (
	focusEditor editFocus = iota
	focusBrowser
	focusSearch
)

type searchMatch struct {
	line   int
	start  int
	length int
}

func configureEditPane(pane *loom.Pane, cfg loom.EditorConfig) {
	pane.MaxCols = loom.SpeccedDefaults.Editor.MaxCols
	pane.Resizeable = loom.SpeccedDefaults.Editor.Resizeable
	pane.ResizeConfig.FullAlt = cfg.AltScreen
	if cfg.MouseGrab {
		pane.EnableMouse()
	} else {
		pane.DisableMouse()
	}
	if cfg.AltScreen {
		pane.SetScreenMode(loom.ScreenAlt)
	} else {
		pane.SetScreenMode(loom.ScreenInline)
	}
}

// configureClipboard gives the editor its clipboard mode and the system helper
// found on this host, and its middle-click paste mode. Without a helper, system
// and both fall back to terminal so that copy still reaches the terminal as
// OSC 52.
func configureClipboard(edit *loom.RichTextEdit, cfg loom.EditorConfig) {
	defs := loom.SpeccedDefaults.Editor
	backend := loom.DetectSystemClipboard(defs.ClipboardTimeout, defs.ClipboardMaxBytes)
	mode := cfg.Clipboard
	if backend == nil {
		mode = loom.ClipboardTerminal
	}
	edit.SetClipboard(mode, backend)
	edit.SetPrimary(cfg.Primary)
}

type editView struct {
	edit          *loom.RichTextEdit
	filePath      string
	config        loom.EditorConfig
	focused       editFocus
	showSidePanel bool
	filePicker    *loom.FilePicker
	showSearch    bool
	searchBar     *loom.SearchBar
	searchQuery   string
	regexMode     bool
	searchMatches []searchMatch
	searchIndex   int
	searchErr     string
	searchStale   bool // matches are older than the document or the query
	searchKey     bool // the current key was consumed by the search panel
	unsavedDialog *loom.Dialog
	pendingAction func()
	quit          func()
	lastRect      loom.Rect
	editorRect    loom.Rect
	browserRect   loom.Rect
	searchRect    loom.Rect
	searchModes   *loom.HintBar
	statusMessage string
	hints         *loom.HintBar
	indicators    *loom.HintBar
	indicatorRect loom.Rect
	pane          *loom.Pane
	modalMouse    loom.ModalMouseCapture
}

func newEditView(edit *loom.RichTextEdit, path string, cfg loom.EditorConfig) (*editView, error) {
	return newEditViewWith(edit, path, cfg, Options{})
}

func newEditViewWith(edit *loom.RichTextEdit, path string, cfg loom.EditorConfig, opts Options) (*editView, error) {
	dir := opts.Dir
	if dir == "" {
		dir = filepath.Dir(path)
		if dir == "" || dir == "." {
			dir, _ = filepath.Abs(".")
		}
	}

	v := &editView{
		edit:          edit,
		filePath:      path,
		config:        cfg,
		focused:       focusEditor,
		showSidePanel: loom.SpeccedDefaults.Editor.ShowSidePanel || opts.ShowFiles,
		regexMode:     loom.SpeccedDefaults.Editor.SearchRegex,
	}
	if opts.ShowFiles {
		v.focused = focusBrowser
	}

	v.bindEdit()

	picker, err := loom.NewFilePicker(dir, loom.FilePickerOptions{
		Mode: loom.FilePickerFiles,
		OnSelect: func(selectedPath string) {
			if v.filePicker != nil {
				v.filePicker.Reset()
			}
			v.guardUnsaved(func() { v.reportError(v.openFile(selectedPath)) })
		},
		OnCancel: func() {
			if v.filePicker != nil {
				v.filePicker.Reset()
			}
			v.showSidePanel = false
			v.focused = focusEditor
		},
	})
	if err != nil {
		return nil, err
	}
	v.filePicker = picker

	sb := loom.NewSearchBar()
	sb.Prompt = loom.SpeccedDefaults.Editor.SearchPrompt
	sb.Placeholder = loom.SpeccedDefaults.Editor.SearchPlaceholder
	v.searchBar = sb

	if theme := loom.Theme(cfg.Theme); cfg.Theme != "" {
		v.edit.ApplyTheme(theme)
		v.filePicker.ApplyTheme(theme)
	}

	return v, nil
}

// bindEdit subscribes the host status line to the editor's document state,
// which is the single source of the Saved/Modified indicator.
func (v *editView) bindEdit() {
	configureClipboard(v.edit, v.config)
	// The popover captures clicks above the search panel, so it is painted last.
	v.edit.DeferPopover = true
	v.edit.AddHelpSection(helpSection())
	v.edit.OnStateChange = func(state loom.DocState) {
		switch state {
		case loom.DocStateSaved:
			v.statusMessage = loom.SpeccedDefaults.Editor.SavedPrefix + v.edit.FilePath
			v.filePath = v.edit.FilePath
		case loom.DocStateModified:
			v.statusMessage = ""
		}
	}
	v.edit.OnOpenRequest = v.showFileBrowser
	v.edit.OnCloseRequest = func() { v.guardUnsaved(v.closeDocument) }
}

// showFileBrowser opens the side panel and focuses it; unlike F2 it never hides it.
func (v *editView) showFileBrowser() {
	v.showSidePanel = true
	v.focused = focusBrowser
}

// closeDocument resets to an empty Untitled document. Callers guard unsaved changes first.
func (v *editView) closeDocument() {
	v.edit.Close()
	v.filePath = ""
	v.statusMessage = ""
	v.invalidateSearch()
	v.syncSearch()
}

// guardUnsaved runs action now when the buffer is clean, otherwise after the
// user chose Save or Discard in the unsaved-changes dialog.
func (v *editView) guardUnsaved(action func()) {
	if !v.edit.IsModified() {
		action()
		return
	}
	v.pendingAction = action
	_ = v.showUnsavedDialog()
}

func (v *editView) openFile(path string) error {
	edit, err := loom.NewRichTextEditFromFileWith(path, media.MarkupOptions(path))
	if err != nil {
		return err
	}
	v.edit = edit
	v.filePath = path
	v.edit.ShowFileBar = loom.SpeccedDefaults.Editor.ShowFileBar
	v.bindEdit()
	if theme := loom.Theme(v.config.Theme); v.config.Theme != "" {
		v.edit.ApplyTheme(theme)
	}
	v.invalidateSearch()
	v.syncSearch()
	return nil
}

// helpSection describes the loom edit keys for the RichTextEdit F1 help.
func helpSection() loom.HelpSection {
	d := loom.SpeccedDefaults.Editor
	return loom.HelpSection{Title: loom.SpeccedDefaults.Editor.Title, Entries: []loom.HelpEntry{
		{Cap: d.HotkeyFilesKey, Label: d.HotkeyFilesLabel},
		{Cap: d.HotkeySearchKey, Label: d.HotkeySearchLabel},
		{Keys: []string{d.HotkeyBoxBinding}, Label: d.HotkeyBoxLabel},
		{Keys: []string{d.HotkeyScreenshotBinding}, Label: d.HotkeyScreenshotLabel},
		{Cap: d.HotkeyMouseGrabKey, Label: d.HotkeyMouseGrabLabel},
	}}
}

func (v *editView) hotkeyBar() *loom.HintBar {
	theme := loom.Theme(v.config.Theme)
	style := theme.HintBarStyle()
	editorDefs := loom.SpeccedDefaults.Editor
	richDefs := loom.SpeccedDefaults.RichTextEdit

	entries := []loom.HintEntry{
		{Key: editorDefs.HotkeyFilesKey, Binding: editorDefs.HotkeyFilesBinding, Label: editorDefs.HotkeyFilesLabel, Action: func() loom.EventResult {
			v.toggleSidePanel()
			return loom.Handled()
		}},
		{Key: editorDefs.HotkeySearchKey, Binding: editorDefs.HotkeySearchBinding, Label: editorDefs.HotkeySearchLabel, Action: func() loom.EventResult {
			v.toggleSearch()
			return loom.Handled()
		}},
		{Key: editorDefs.HotkeySaveKey, Binding: richDefs.HotkeySaveBinding, Label: richDefs.HotkeySaveLabel, Action: func() loom.EventResult {
			v.reportError(v.edit.Save())
			return loom.Handled()
		}},
		{Binding: richDefs.HotkeyHelpBinding, Label: richDefs.HotkeyHelpLabel, Action: func() loom.EventResult {
			return v.edit.ConsumeKey(loom.KeyEvent{Key: richDefs.HotkeyHelpBinding})
		}},
		{Key: editorDefs.HotkeyBoxKey, Binding: editorDefs.HotkeyBoxBinding, Label: editorDefs.HotkeyBoxLabel, DropPriority: editorDefs.BoxDropPriority, Action: func() loom.EventResult {
			return v.edit.ConsumeKey(loom.KeyEvent{Key: editorDefs.HotkeyBoxBinding})
		}},
		{Binding: editorDefs.HotkeyScreenshotBinding, Label: editorDefs.HotkeyScreenshotLabel, DropPriority: editorDefs.ScreenshotDropPriority, Action: func() loom.EventResult {
			v.reportError(v.captureScreenshot())
			return loom.Handled()
		}},
		{Key: editorDefs.HotkeyMouseGrabKey, Binding: editorDefs.HotkeyMouseGrabBinding, Label: editorDefs.HotkeyMouseGrabLabel, DropPriority: editorDefs.MouseGrabDropPriority, Action: v.toggleMouseGrab},
		// No Binding: the Pane owns the quit keys; this entry only serves the mouse.
		{Key: loom.KeyCap(richDefs.HotkeyQuitBinding), Label: richDefs.HotkeyQuitLabel, Action: func() loom.EventResult {
			if v.closeRequest(loom.CloseReasonQuitKey) == loom.CloseAllow {
				v.doQuit()
				return loom.Quit()
			}
			return loom.Handled()
		}},
	}

	if !v.edit.StyledFile() {
		// Text files have no box mode, so the box hint is not shown (issue 488 M1).
		entries = slices.DeleteFunc(entries, func(entry loom.HintEntry) bool {
			return entry.Binding == editorDefs.HotkeyBoxBinding
		})
	}
	bar := &loom.HintBar{Entries: entries, Style: style}
	return bar
}

// attach hands close control to the pane: quit keys and signals ask the
// view first, so unsaved changes always get the Save/Discard/Cancel dialog.
func (v *editView) attach(pane *loom.Pane) {
	v.pane = pane
	v.quit = pane.Quit
	pane.OnCloseRequest = v.closeRequest
}

func (v *editView) doQuit() {
	if v.quit != nil {
		v.quit()
	}
}

// closeRequest allows closing a clean buffer and vetoes it behind the unsaved
// changes dialog otherwise.
func (v *editView) closeRequest(loom.CloseReason) loom.CloseDecision {
	if !v.edit.IsModified() {
		return loom.CloseAllow
	}
	v.guardUnsaved(v.doQuit)
	return loom.CloseVeto
}

func (v *editView) showUnsavedDialog() loom.EventResult {
	name := loom.SpeccedDefaults.RichTextEdit.UntitledName
	if v.filePath != "" {
		name = filepath.Base(v.filePath)
	}
	dialog := loom.NewDialog(loom.SpeccedDefaults.Editor.UnsavedTitle, fmt.Sprintf(loom.SpeccedDefaults.Editor.UnsavedMessage, name), loom.SpeccedDefaults.Editor.SaveLabel, loom.SpeccedDefaults.Editor.DiscardLabel, loom.SpeccedDefaults.Editor.CancelLabel)
	dialog.OnSelect = func(button string) {
		action := v.pendingAction
		v.pendingAction = nil
		switch button {
		case loom.SpeccedDefaults.Editor.SaveLabel:
			if err := v.edit.Save(); err != nil {
				v.reportError(err)
			} else if action != nil && v.edit.FilePath != "" {
				// Save to an associated file completed synchronously. A pathless
				// buffer only opens the picker, so it must remain open.
				action()
			}
		case loom.SpeccedDefaults.Editor.DiscardLabel:
			if action != nil {
				action()
			}
		}
	}
	v.unsavedDialog = dialog
	return loom.Handled()
}

func (v *editView) toggleSidePanel() {
	v.showSidePanel = !v.showSidePanel
	if v.showSidePanel {
		v.focused = focusBrowser
	} else if v.focused == focusBrowser {
		v.focused = focusEditor
	}
}

func (v *editView) toggleSearch() {
	v.showSearch = !v.showSearch
	if v.showSearch {
		v.focused = focusSearch
		v.searchBar.SetFocused(true)
		// The document may have changed while the panel was closed.
		v.invalidateSearch()
		v.syncSearch()
	} else {
		if v.focused == focusSearch {
			v.focused = focusEditor
		}
		v.edit.Highlights = nil
	}
}

// invalidateSearch marks the matches as older than the document or the query.
func (v *editView) invalidateSearch() { v.searchStale = true }

// syncSearch brings stale matches and the highlight up to date. A closed
// search stays stale until it reopens, so editing costs nothing meanwhile,
// and never leaves a highlight behind.
func (v *editView) syncSearch() {
	if !v.showSearch {
		v.edit.Highlights = nil
		return
	}
	if v.searchStale {
		v.refreshSearchMatches()
		v.paintSearchHighlight()
	}
}

// updateSearchMatches refreshes the matches and paints the current one.
func (v *editView) updateSearchMatches() {
	v.refreshSearchMatches()
	v.paintSearchHighlight()
}

// refreshSearchMatches recomputes the matches for the current query and
// document and clamps the current index. It never touches the editor.
func (v *editView) refreshSearchMatches() {
	v.searchStale = false
	v.searchMatches = nil
	v.searchErr = ""
	if v.searchQuery == "" {
		return
	}

	lines := v.edit.Document.Lines
	if v.regexMode {
		re, err := regexp.Compile(v.regexQuery())
		if err != nil {
			v.searchErr = loom.SpeccedDefaults.Editor.InvalidRegex
			return
		}
		for lineIdx, line := range lines {
			plainText := richLinePlainText(line)
			locs := re.FindAllStringIndex(plainText, -1)
			for _, loc := range locs {
				startRune := len([]rune(plainText[:loc[0]]))
				matchRunes := len([]rune(plainText[loc[0]:loc[1]]))
				v.searchMatches = append(v.searchMatches, searchMatch{
					line:   lineIdx,
					start:  startRune,
					length: matchRunes,
				})
			}
		}
	} else {
		queryRunes := len([]rune(v.searchQuery))
		for lineIdx, line := range lines {
			plainText := richLinePlainText(line)
			for _, startRune := range findRuneMatchesWithCase(plainText, v.searchQuery, loom.SpeccedDefaults.Editor.SearchCaseInsensitive) {
				v.searchMatches = append(v.searchMatches, searchMatch{
					line:   lineIdx,
					start:  startRune,
					length: queryRunes,
				})
			}
		}
	}

	if v.searchIndex >= len(v.searchMatches) || v.searchIndex < 0 {
		v.searchIndex = 0
	}
}

// paintSearchHighlight shows the current match as a display-only highlight,
// and nothing while the panel is closed or has no match. The editor keeps the
// match in view while unfocused (Reveal); the editing cursor never moves.
func (v *editView) paintSearchHighlight() {
	if !v.showSearch || len(v.searchMatches) == 0 {
		v.edit.Highlights = nil
		return
	}
	m := v.searchMatches[v.searchIndex]
	from := loom.RichPosition{Line: m.line, Offset: m.start}
	to := loom.RichPosition{Line: m.line, Offset: m.start + m.length}
	v.edit.Highlights = []loom.RichTextHighlight{{From: from, To: to, Style: v.edit.SelectionStyle, Reveal: true}}
}

func (v *editView) Draw(canvas *loom.Canvas, rect loom.Rect) {
	v.lastRect = rect
	v.hints, v.indicators = nil, nil
	// Hit regions exist only for what this draw painted; a hidden panel or a
	// skipped draw must not keep swallowing clicks through last frame's rects.
	v.editorRect, v.browserRect, v.searchRect, v.searchModes = loom.Rect{}, loom.Rect{}, loom.Rect{}, nil
	if rect.W <= 0 || rect.H <= 0 {
		return
	}

	theme := loom.Theme(v.config.Theme)
	boxStyle := theme.BoxStyle()
	normalStyle := theme.ChoiceStyle().Normal
	dimStyle := loom.Style{Dim: true, FG: normalStyle.FG, BG: normalStyle.BG}

	outer := loom.Box{Title: loom.SpeccedDefaults.Editor.Title, Style: boxStyle, Border: loom.BoxBorder{TitlePrefix: loom.SpeccedDefaults.Editor.TitlePrefix, TitleSuffix: loom.SpeccedDefaults.Editor.TitleSuffix}}
	outer.Draw(canvas, rect)
	v.edit.SetFocus(v.focused == focusEditor)
	v.searchBar.SetFocused(v.showSearch && v.focused == focusSearch)

	innerW := max(0, rect.W-2)
	innerX := rect.X + 1

	// 3. Line Y=H-3: Divider, Line Y=H-2: Status, Line Y=H-1: Hotkeys
	if rect.H >= loom.SpeccedDefaults.Editor.FooterMinHeight {
		// Y=H-3
		canvas.WriteDefault(innerX, rect.Y+rect.H-4, strings.Repeat(loom.SpeccedDefaults.Editor.DividerGlyph, innerW), boxStyle.Border)

		// Y=H-2
		absPath := loom.SpeccedDefaults.RichTextEdit.UntitledName
		if v.filePath != "" {
			absPath = v.filePath
			if abs, err := filepath.Abs(v.filePath); err == nil {
				absPath = abs
			}
		}
		if v.statusMessage != "" {
			absPath = v.statusMessage
		}
		curLine := v.edit.Cursor.Line + 1
		curCol := v.edit.Cursor.Offset + 1
		posStr := fmt.Sprintf(loom.SpeccedDefaults.Editor.PositionFormat, curLine, curCol)
		indicators := loom.NewEditorStatusBar(v.config)
		v.indicators = indicators
		indicators.Entries[0].Action = v.cycleTheme
		indicators.Entries[1].Action = v.toggleMouseGrab
		indicators.Entries[2].Action = v.toggleAltScreen
		indicatorW := min(innerW, indicators.ContentWidth())
		statusW := max(0, innerW-indicatorW-1)
		leftW := max(0, statusW-loom.StringWidth(posStr)-2)
		left := loom.TruncateText(absPath, leftW, loom.SpeccedDefaults.Editor.Truncation)
		statusLine := " " + left + strings.Repeat(" ", max(0, leftW-loom.StringWidth(left))) + " " + posStr
		canvas.WriteDefault(innerX, rect.Y+rect.H-3, loom.TruncateText(statusLine, statusW, ""), normalStyle)
		v.indicatorRect = loom.Rect{X: innerX + innerW - indicatorW, Y: rect.Y + rect.H - 3, W: indicatorW, H: 1}
		if loom.SpeccedDefaults.Editor.ShowStatusBar {
			indicators.Draw(canvas, v.indicatorRect)
		} else {
			canvas.Fill(loom.Rect{X: innerX, Y: rect.Y + rect.H - 3, W: innerW, H: 1}, loom.Cell{Text: " ", Style: normalStyle})
			v.indicators = nil
		}

		// Y=H-1
		if loom.SpeccedDefaults.Editor.ShowHints {
			v.hints = v.hotkeyBar()
			v.hints.Draw(canvas, loom.Rect{X: innerX, Y: rect.Y + rect.H - 2, W: innerW, H: 1})
		}
	}

	contentY := rect.Y + 1
	contentH := max(0, rect.H-4)
	if rect.H < loom.SpeccedDefaults.Editor.FooterMinHeight {
		contentH = max(0, rect.H-2)
	}

	if contentH > 0 && innerW > 0 {
		if v.showSidePanel {
			browserW := min(loom.SpeccedDefaults.Editor.BrowserMaxWidth, innerW/loom.SpeccedDefaults.Editor.BrowserWidthDivisor)
			if browserW < loom.SpeccedDefaults.Editor.BrowserMinWidth {
				browserW = innerW / loom.SpeccedDefaults.Editor.BrowserNarrowDivisor
			}
			v.browserRect = loom.Rect{X: innerX, Y: contentY, W: browserW, H: contentH}

			// Render Browser Panel
			v.filePicker.Draw(canvas, v.browserRect)

			// Vertical separator line
			sepX := innerX + browserW
			if sepX < innerX+innerW {
				for y := contentY; y < contentY+contentH; y++ {
					canvas.Set(sepX, y, loom.Cell{Text: loom.SpeccedDefaults.Editor.BrowserDividerGlyph, Style: boxStyle.Border})
				}
			}

			editorX := sepX + 1
			editorW := max(0, innerX+innerW-editorX)
			v.editorRect = loom.Rect{X: editorX, Y: contentY, W: editorW, H: contentH}
		} else {
			v.browserRect = loom.Rect{}
			v.editorRect = loom.Rect{X: innerX, Y: contentY, W: innerW, H: contentH}
		}

		v.edit.Draw(canvas, v.editorRect)

		// Search Panel Overlay
		if v.showSearch {
			sWidth := min(loom.SpeccedDefaults.Editor.SearchMaxWidth, v.editorRect.W)
			sHeight := min(loom.SpeccedDefaults.Editor.SearchMaxHeight, contentH)
			sX := max(v.editorRect.X, v.editorRect.X+v.editorRect.W-sWidth)
			sY := v.editorRect.Y
			searchRect := loom.Rect{X: sX, Y: sY, W: sWidth, H: sHeight}

			if sWidth > 4 && sHeight > 2 {
				v.searchRect = searchRect
				searchBox := loom.Box{Title: loom.SpeccedDefaults.Editor.SearchTitle, Style: boxStyle}
				searchBox.Draw(canvas, searchRect)

				// Find input line
				v.searchBar.MaxWidth = max(1, sWidth-4)
				v.searchBar.Draw(canvas, loom.Rect{X: sX + 2, Y: sY + 1, W: max(1, sWidth-4), H: 1})

				if sHeight > 3 {
					v.searchModes = v.modeBar()
					v.searchModes.Draw(canvas, loom.Rect{X: sX + 1, Y: sY + 2, W: sWidth - 2, H: 1})
				}

				// Match counter line
				if sHeight > 4 {
					matchStr := loom.SpeccedDefaults.Editor.NoMatches
					if v.searchErr != "" {
						matchStr = v.searchErr
					} else if len(v.searchMatches) > 0 {
						matchStr = fmt.Sprintf(loom.SpeccedDefaults.Editor.MatchFormat, v.searchIndex+1, len(v.searchMatches))
					}
					canvas.WriteDefault(sX+2, sY+3, loom.TruncateText(matchStr, sWidth-4, ""), dimStyle)
				}

				// Nav hints
				if sHeight > 5 {
					canvas.WriteDefault(sX+2, sY+4, loom.TruncateText(loom.SpeccedDefaults.Editor.SearchNavigationHint, sWidth-4, ""), dimStyle)
				}
			}
		}

		v.edit.DrawPopover(canvas, v.editorRect)
	}

	// Unsaved Changes Dialog Overlay
	if v.unsavedDialog != nil && v.unsavedDialog.Open {
		v.unsavedDialog.Draw(canvas, rect)
	}
}

// ConsumeKey routes a key and then keeps the search matches current: any key
// the search panel did not own may have edited the document, whichever panel
// had focus, so the matches are marked stale and refreshed while search is open.
func (v *editView) ConsumeKey(key loom.KeyEvent) loom.EventResult {
	v.searchKey = false
	res := v.consumeKey(key)
	if res.Consumed && !v.searchKey {
		v.invalidateSearch()
	}
	v.syncSearch()
	return res
}

// ConsumePaste routes a paste the way keys are routed: an unsaved-changes dialog
// swallows it, a modal editor overlay takes it, and otherwise only the editor
// focus accepts it. The search panel and file browser take no paste yet.
func (v *editView) ConsumePaste(event loom.PasteEvent) loom.EventResult {
	if v.unsavedDialog != nil && v.unsavedDialog.Open {
		return loom.Handled()
	}
	if !v.edit.ModalOpen() && v.focused != focusEditor {
		return loom.Ignored()
	}
	res := v.edit.ConsumePaste(event)
	if res.Consumed {
		v.invalidateSearch()
	}
	v.syncSearch()
	return res
}

func (v *editView) consumeKey(key loom.KeyEvent) loom.EventResult {
	// This app-level binding stays available when a dialog or editor overlay owns
	// input, so users can always restore mouse reporting from mouse-off mode.
	if key.Is(loom.SpeccedDefaults.Editor.HotkeyMouseGrabBinding) {
		return v.toggleMouseGrab()
	}
	if key.Is(loom.SpeccedDefaults.Editor.HotkeyScreenshotBinding) {
		v.reportError(v.captureScreenshot())
		return loom.Handled()
	}

	if v.unsavedDialog != nil && v.unsavedDialog.Open {
		_ = v.unsavedDialog.ConsumeKey(key)
		if !v.unsavedDialog.Open {
			v.unsavedDialog = nil
		}
		return loom.Handled()
	}
	if v.edit.ModalOpen() {
		return v.edit.ConsumeKey(key)
	}

	if v.focused == focusEditor && (key.Is(v.edit.PopoverDefaults.MenuFocusKey, v.edit.PopoverDefaults.PopupOpenKey) || (v.edit.HasSelection && key.Is(loom.SpeccedDefaults.RichTextEdit.Bindings["selection_italic"]...))) {
		if result := v.edit.ConsumeKey(key); result.Consumed {
			return result
		}
	}
	editorDefs := loom.SpeccedDefaults.Editor

	// Save works whichever panel has focus; the editor reports the new state.
	if key.Is(loom.SpeccedDefaults.RichTextEdit.HotkeySaveBinding) {
		v.reportError(v.edit.Save())
		return loom.Handled()
	}

	// Close works whichever panel has focus; the editor owns the action.
	if key.Is(loom.SpeccedDefaults.RichTextEdit.HotkeyCloseBinding) {
		v.edit.RequestClose()
		return loom.Handled()
	}

	if key.Is(editorDefs.HotkeyFilesBinding, editorDefs.HotkeyFilesSecondaryBinding) {
		v.toggleSidePanel()
		return loom.Handled()
	}

	if key.Is(editorDefs.HotkeySearchBinding, editorDefs.HotkeySearchSecondaryBinding) {
		v.toggleSearch()
		return loom.Handled()
	}

	if key.Is(loom.SpeccedDefaults.RichTextEdit.Bindings["focus"]...) && (v.showSearch || v.showSidePanel) {
		focuses := []editFocus{focusEditor}
		if v.showSidePanel {
			focuses = append(focuses, focusBrowser)
		}
		if v.showSearch {
			focuses = append(focuses, focusSearch)
		}
		for i, focus := range focuses {
			if focus == v.focused {
				step := 1
				if key.Is(loom.SpeccedDefaults.RichTextEdit.Bindings["reverse_tab"]...) {
					step = -1
				}
				v.focused = focuses[(i+step+len(focuses))%len(focuses)]
				break
			}
		}
		return loom.Handled()
	}

	if key.Is(loom.SpeccedDefaults.RichTextEdit.HotkeyHelpBinding, editorDefs.HotkeyBoxBinding) {
		return v.edit.ConsumeKey(key)
	}

	if v.showSearch && v.focused == focusSearch {
		v.searchKey = true // the panel refreshes its own matches below
		if key.Is(loom.SpeccedDefaults.RichTextEdit.Bindings["cancel"]...) {
			v.toggleSearch()
			return loom.Handled()
		}
		if key.Is(loom.SpeccedDefaults.RichTextEdit.Bindings["search_next"]...) {
			if len(v.searchMatches) > 0 {
				v.searchIndex = (v.searchIndex + 1) % len(v.searchMatches)
				v.paintSearchHighlight()
			}
			return loom.Handled()
		}
		if key.Is(loom.SpeccedDefaults.RichTextEdit.Bindings["search_previous"]...) {
			if len(v.searchMatches) > 0 {
				v.searchIndex = (v.searchIndex - 1 + len(v.searchMatches)) % len(v.searchMatches)
				v.paintSearchHighlight()
			}
			return loom.Handled()
		}
		if key.Is(loom.SpeccedDefaults.RichTextEdit.Bindings["regex"]...) {
			v.regexMode = !v.regexMode
			v.searchIndex = 0
			v.updateSearchMatches()
			return loom.Handled()
		}
		// Search mode toggle or input
		res := v.searchBar.ConsumeKey(key)
		if v.searchBar.Query != v.searchQuery {
			v.searchQuery = v.searchBar.Query
			v.searchIndex = 0
			v.updateSearchMatches()
		}
		if res.Quit {
			// The search bar aborts on quit keys; leave them to the Pane.
			return loom.Ignored()
		}
		return res
	}

	if v.showSidePanel && v.focused == focusBrowser {
		res := v.filePicker.ConsumeKey(key)
		if res.Quit {
			return loom.Ignored()
		}
		return res
	}

	if res := v.hotkeyBar().ConsumeKey(key); res.Consumed {
		return res
	}

	wasBoxMode := v.edit.BoxMode
	res := v.edit.ConsumeKey(key)
	if res.Quit {
		return loom.Ignored()
	}
	if key.Is(loom.SpeccedDefaults.RichTextEdit.Bindings["cancel"]...) && v.focused == focusEditor && v.edit.HasSelection && !wasBoxMode {
		v.edit.ClearSelection()
		return loom.Handled()
	}
	return res
}

func (v *editView) reportError(err error) {
	if err != nil {
		v.statusMessage = err.Error()
	}
}

func (v *editView) modeBar() *loom.HintBar {
	normal, regex := loom.SpeccedDefaults.Editor.NormalLabel, loom.SpeccedDefaults.Editor.RegexLabel
	if v.regexMode {
		regex += loom.SpeccedDefaults.Editor.ModeMarker
	} else {
		normal += loom.SpeccedDefaults.Editor.ModeMarker
	}
	bar := loom.NewHintBar(
		loom.HintEntry{Key: "", Label: normal, Action: func() loom.EventResult {
			v.regexMode = false
			v.searchIndex = 0
			v.updateSearchMatches()
			return loom.Handled()
		}},
		loom.HintEntry{Key: loom.SpeccedDefaults.Editor.RegexKeyCap, Binding: loom.SpeccedDefaults.RichTextEdit.Bindings["regex"][0], Label: regex, Action: func() loom.EventResult {
			v.regexMode = true
			v.searchIndex = 0
			v.updateSearchMatches()
			return loom.Handled()
		}},
	)
	bar.ApplyTheme(loom.Theme(v.config.Theme))
	return bar
}

func (v *editView) captureScreenshot() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(append([]string{home}, loom.SpeccedDefaults.Editor.ScreenshotDirectory...)...)
	if err := os.MkdirAll(dir, os.FileMode(loom.SpeccedDefaults.Editor.ScreenshotDirectoryMode)); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	num := loom.SpeccedDefaults.Editor.ScreenshotFirstNumber
	for _, entry := range entries {
		prefix, _, ok := strings.Cut(entry.Name(), loom.SpeccedDefaults.Editor.ScreenshotMarker)
		if ok {
			if n, err := strconv.Atoi(prefix); err == nil && n >= num {
				num = n + 1
			}
		}
	}
	details := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(loom.SpeccedDefaults.Editor.ScreenshotSafeCharacters, r) {
			return r
		}
		return []rune(loom.SpeccedDefaults.Editor.ScreenshotReplacement)[0]
	}, filepath.Base(v.filePath))
	if details == "" || details == "." {
		details = loom.SpeccedDefaults.Editor.ScreenshotUntitled
	}
	w, h := v.lastRect.W, v.lastRect.H
	if w <= 0 || h <= 0 {
		w, h = loom.SpeccedDefaults.Editor.ScreenshotWidth, loom.SpeccedDefaults.Editor.ScreenshotHeight
	}
	content := strings.Join(loom.Render(v, w, h), "\n") + "\n"
	for {
		path := filepath.Join(dir, fmt.Sprintf("%0*d%s%s%s", loom.SpeccedDefaults.Editor.ScreenshotNumberWidth, num, loom.SpeccedDefaults.Editor.ScreenshotMarker, details, loom.SpeccedDefaults.Editor.ScreenshotExtension))
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, os.FileMode(loom.SpeccedDefaults.Editor.ScreenshotFileMode))
		if os.IsExist(err) {
			num++
			continue
		}
		if err != nil {
			return err
		}
		_, writeErr := file.WriteString(content)
		closeErr := file.Close()
		if writeErr != nil {
			return writeErr
		}
		if closeErr != nil {
			return closeErr
		}
		v.statusMessage = loom.SpeccedDefaults.Editor.ScreenshotSavedPrefix + path
		return nil
	}
}

func (v *editView) regexQuery() string {
	if loom.SpeccedDefaults.Editor.SearchCaseInsensitive {
		return "(?i)" + v.searchQuery
	}
	return v.searchQuery
}

func findRuneMatches(line string, query string) []int {
	return findRuneMatchesWithCase(line, query, loom.SpeccedDefaults.Editor.SearchCaseInsensitive)
}

func findRuneMatchesWithCase(line, query string, insensitive bool) []int {
	lineRunes := []rune(line)
	queryRunes := []rune(query)
	if len(queryRunes) == 0 || len(lineRunes) < len(queryRunes) {
		return nil
	}
	var matches []int
	for i := 0; i <= len(lineRunes)-len(queryRunes); i++ {
		match := true
		for j := 0; j < len(queryRunes); j++ {
			r1, r2 := lineRunes[i+j], queryRunes[j]
			if insensitive {
				r1, r2 = unicode.ToLower(r1), unicode.ToLower(r2)
			}
			if r1 != r2 {
				match = false
				break
			}
		}
		if match {
			matches = append(matches, i)
		}
	}
	return matches
}

func richLinePlainText(line loom.RichLine) string {
	var sb strings.Builder
	for _, span := range line.Spans {
		sb.WriteString(span.Text)
	}
	return sb.String()
}

// ChildWidgets lists the RichTextEdit so that host hooks (clipboard writer,
// invalidation, ticker reset) reach it through the library's tree walks.
func (v *editView) ChildWidgets() []loom.Widget {
	return []loom.Widget{v.edit}
}

// ModalMouseTarget exposes overlays in visual order to the library dispatcher.
func (v *editView) ModalMouseTarget() (loom.Widget, loom.Rect) {
	if v.unsavedDialog != nil && v.unsavedDialog.Open {
		return v.unsavedDialog, loom.Rect{}
	}
	target, origin := loom.ActiveModalMouse(v.edit)
	if target != nil {
		origin.X += v.editorRect.X - v.lastRect.X
		origin.Y += v.editorRect.Y - v.lastRect.Y
	}
	return target, origin
}

// ModalMousePassThrough lets a press on the search panel dismiss a popover and
// then reach the panel's controls. Other backdrop presses stay consumed.
func (v *editView) ModalMousePassThrough(mouse loom.MouseEvent) bool {
	return v.showSearch && v.searchRect.Contains(mouse.X, mouse.Y)
}

func (v *editView) ConsumeMouse(mouse loom.MouseEvent) loom.EventResult {
	// Popover actions and editor clicks can edit the document, so refresh the
	// matches once the event is routed.
	defer v.syncSearch()
	if result, captured := v.modalMouse.Dispatch(v, mouse); captured {
		if v.unsavedDialog != nil && !v.unsavedDialog.Open {
			v.unsavedDialog = nil
		}
		v.invalidateSearch()
		return result
	}

	if v.hints != nil && v.lastRect.H >= loom.SpeccedDefaults.Editor.FooterMinHeight && mouse.Y == v.lastRect.Y+v.lastRect.H-2 {
		mouseLocal := mouse
		mouseLocal.Y = 0
		mouseLocal.X -= v.lastRect.X + 1
		return v.hints.ConsumeMouse(mouseLocal)
	}

	if v.indicators != nil && v.indicatorRect.Contains(mouse.X, mouse.Y) {
		mouse.X -= v.indicatorRect.X
		mouse.Y -= v.indicatorRect.Y
		return v.indicators.ConsumeMouse(mouse)
	}

	// Click in search panel
	if v.showSearch && v.searchRect.Contains(mouse.X, mouse.Y) {
		if mouse.Action == loom.MousePress {
			v.focused = focusSearch
			v.searchBar.SetFocused(true)
		}
		if mouse.Y == v.searchRect.Y+2 && v.searchModes != nil {
			local := mouse
			local.X -= v.searchRect.X + 1
			local.Y = 0
			_ = v.searchModes.ConsumeMouse(local)
			return loom.Handled()
		}
		if mouse.Y != v.searchRect.Y+1 {
			return loom.Handled()
		}

		mouseLocal := mouse
		mouseLocal.X -= v.searchRect.X + 2
		mouseLocal.Y -= v.searchRect.Y + 1
		_ = v.searchBar.ConsumeMouse(mouseLocal)
		return loom.Handled()
	}

	// Click in side panel
	if v.showSidePanel && v.browserRect.Contains(mouse.X, mouse.Y) {
		if mouse.Action == loom.MousePress {
			v.focused = focusBrowser
		}
		mouseLocal := mouse
		mouseLocal.X -= v.browserRect.X
		mouseLocal.Y -= v.browserRect.Y
		return v.filePicker.ConsumeMouse(mouseLocal)
	}

	// Click in editor area
	if v.editorRect.Contains(mouse.X, mouse.Y) {
		if mouse.Action == loom.MousePress {
			v.focused = focusEditor
		}
		mouseLocal := mouse
		mouseLocal.X -= v.editorRect.X
		mouseLocal.Y -= v.editorRect.Y
		v.invalidateSearch()
		return v.edit.ConsumeMouse(mouseLocal)
	}

	return loom.Ignored()
}

func (v *editView) cycleTheme() loom.EventResult {
	names := loom.ThemeNames()
	for i, name := range names {
		if name == v.config.Theme {
			v.config.Theme = names[(i+1)%len(names)]
			break
		}
	}
	theme := loom.Theme(v.config.Theme)
	v.edit.ApplyTheme(theme)
	v.filePicker.ApplyTheme(theme)
	return loom.Handled()
}

func (v *editView) toggleMouseGrab() loom.EventResult {
	v.config.MouseGrab = !v.config.MouseGrab
	if v.pane != nil {
		if v.config.MouseGrab {
			v.pane.EnableMouse()
		} else {
			v.pane.DisableMouse()
		}
	}
	return loom.Handled()
}

func (v *editView) toggleAltScreen() loom.EventResult {
	v.config.AltScreen = !v.config.AltScreen
	if v.pane != nil {
		v.pane.ResizeConfig.FullAlt = v.config.AltScreen
		if v.config.AltScreen {
			v.pane.SetScreenMode(loom.ScreenAlt)
		} else {
			v.pane.SetScreenMode(loom.ScreenInline)
		}
	}
	return loom.Handled()
}
