// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"

	"github.com/spf13/cobra"
	"ubunatic.com/loom"
	"ubunatic.com/loom/internal/monitor"
)

func monitorCommand() *cobra.Command {
	var themeName string
	cmd := &cobra.Command{
		Use:   "monitor",
		Short: "Show every decoded key, touchpad and mouse event live",
		Long: "Show the keyboard with the keys and modifiers held, the touchpad wheel burst, " +
			"the mouse buttons and 0-based pointer, and an event log of every input event loom decodes. " +
			"PgUp, PgDn, Home and End, or the wheel over the log, scroll the log. " +
			"Press Ctrl+Q or F10 twice within a second to quit.",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if cmd.Flags().Changed("theme") && !loom.ThemeExists(themeName) {
				return fmt.Errorf("unknown theme %q", themeName)
			}
			pane, err := loom.New(1 << 16)
			if err != nil {
				return err
			}
			defer pane.Close()
			pane.MaxCols = 0
			pane.Resizeable = true

			model := monitor.NewModel(monitor.Options{
				QuitKeys:   loom.SpeccedDefaults.QuitKeys,
				QuitWindow: loom.SpeccedDefaults.Monitor.QuitWindow,
				MaxEvents:  loom.SpeccedDefaults.Monitor.MaxEvents,
			})
			root := monitor.NewRoot(model)
			root.ApplyTheme(loom.Theme(themeName))
			return pane.Run(root)
		},
	}
	cmd.Flags().StringVarP(&themeName, "theme", "t", "", "color theme name")
	return cmd
}
