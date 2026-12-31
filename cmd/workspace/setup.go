package main

import (
	"errors"
	"fmt"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(&cobra.Command{
		Use:   "setup",
		Short: "Create the directories and files to start using workspace",
		Long: `Create the directories and files to start using workspace:

  - the directory in which workspaces are registered
  - the template directory, with a default template for you to change
  - the directory in which the default template creates workspaces

What already exists is not changed, so this can be repeated safely.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			paths, err := manager.Setup()
			for _, path := range paths {
				state := "exists "
				if path.Created {
					state = color.GreenString("created")
				}
				_, printErr := fmt.Fprintf(cmd.OutOrStdout(), "%s  %s\n", state, path.Path)
				err = errors.Join(err, printErr)
			}
			if err != nil {
				return err
			}
			_, err = fmt.Fprint(cmd.OutOrStdout(), "\nCreate a workspace with:\n\n  workspace create <name>\n")
			return err
		},
	})
}
