package main

import (
	"fmt"

	"github.com/jvzantvoort/workspace"
	"github.com/spf13/cobra"
)

func init() {
	var output string
	var remove bool
	cmd := &cobra.Command{
		Use:               "backup <name>",
		Short:             "Create a TAR backup of a workspace",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeNames,
		RunE: func(cmd *cobra.Command, args []string) error {
			ws, err := manager.Get(args[0])
			if err != nil {
				return err
			}
			archive, err := manager.Backup(cmd.Context(), ws, output)
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Created %s\n", archive); err != nil {
				return err
			}
			if !remove {
				return nil
			}
			return manager.Remove(cmd.Context(), ws, workspace.RemoveOptions{
				Confirm: newPrompter(cmd.Context()).confirmRemove,
			})
		},
	}
	cmd.Flags().StringVarP(&output, "output", "o", "", `Archive file (default "<directory>.tar.gz")`)
	cmd.Flags().BoolVarP(&remove, "remove", "r", false, "Remove the workspace after")
	rootCmd.AddCommand(cmd)
}
