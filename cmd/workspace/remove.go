package main

import (
	"github.com/jvzantvoort/workspace"
	"github.com/spf13/cobra"
)

func init() {
	var backup, yes bool
	cmd := &cobra.Command{
		Use:   "remove <workspace>",
		Short: "Remove a workspace",
		Long: `Remove a workspace: its workspace directory and its registration file.

The paths to be removed are listed first and you are asked to confirm, unless
--yes is given. Use --backup to create <directory>.tar.gz before anything is
removed.`,
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeNames,
		RunE: func(cmd *cobra.Command, args []string) error {
			ws, err := manager.Get(args[0])
			if err != nil {
				return err
			}
			opts := workspace.RemoveOptions{Backup: backup}
			if !yes {
				opts.Confirm = newPrompter(cmd.Context()).confirmRemove
			}
			return manager.Remove(cmd.Context(), ws, opts)
		},
	}
	cmd.Flags().BoolVarP(&backup, "backup", "b", false, "Backup the workspace before removal")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Do not ask for confirmation")
	rootCmd.AddCommand(cmd)
}
