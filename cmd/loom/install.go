// SPDX-FileCopyrightText: 2026 Uwe Jugel
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"

	"github.com/spf13/cobra"
	"ubunatic.com/goself"
)

func installCommand() *cobra.Command {
	var strategy, dir, version string
	var allowDirty, noShell bool
	cmd := &cobra.Command{
		Use:          "install [host]",
		Short:        "Install loom locally or on a remote host over ssh",
		Args:         cobra.MaximumNArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := goself.ParseStrategy(strategy)
			if err != nil {
				return err
			}
			t := goself.Target{Dir: dir, Name: "loom"}
			if len(args) == 1 {
				t.Runner = goself.SSH(args[0])
			}
			res, err := goself.New(goself.Options{
				Strategy:       s,
				Package:        "ubunatic.com/loom/cmd/loom",
				SourceDir:      "cmd/loom",
				Version:        version,
				AllowDirty:     allowDirty,
				SkipShellSetup: noShell,
				Release: goself.ReleaseSource{
					BaseURL:   "https://codeberg.org/ubunatic/loom/releases/download/v{version}",
					LatestURL: "https://codeberg.org/api/v1/repos/ubunatic/loom/releases/latest",
				},
			}).Deploy(cmd.Context(), t)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "installed %s (%s, %s)\n", res.Path, res.Platform, res.Strategy)
			for _, w := range res.Warnings {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", w)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&strategy, "strategy", "auto", "auto, self, build, release or go")
	cmd.Flags().StringVar(&dir, "dir", "~/.local/bin", "install directory on the target")
	cmd.Flags().StringVar(&version, "version", "", "version for the release and go strategies")
	cmd.Flags().BoolVar(&allowDirty, "allow-dirty", false, "allow build from uncommitted changes for a remote target")
	cmd.Flags().BoolVar(&noShell, "no-shell", false, "skip PATH and shell completion setup")
	return cmd
}
