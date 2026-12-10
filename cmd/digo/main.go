// Command digo is the terminal entry point.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/MPCodeWriter21/digo-tui/internal/app"
	"github.com/MPCodeWriter21/digo-tui/internal/version"
)

func main() {
	if err := newRootCommand().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "digo:", err)
		os.Exit(1)
	}
}

func newRootCommand() *cobra.Command {
	var configPath string

	command := &cobra.Command{
		Use:           "digo [path]",
		Short:         "Analyze and manage the files on your disk",
		Long:          "Digo is a terminal UI for exploring files, finding duplicates and useless files, and seeing what takes space.",
		Args:          cobra.MaximumNArgs(1),
		Version:       version.String(),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(_ *cobra.Command, args []string) error {
			path := "."
			if len(args) == 1 {
				path = args[0]
			}
			return app.Run(app.Options{Path: path, ConfigPath: configPath})
		},
	}

	command.Flags().StringVar(&configPath, "config", "", "path to a TOML config file")
	command.SetVersionTemplate("{{.Version}}\n")

	return command
}
