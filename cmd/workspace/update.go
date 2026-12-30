package main

import (
	"github.com/fatih/color"
	"github.com/jvzantvoort/workspace"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(&cobra.Command{
		Use:   "update [<name>]",
		Short: "Update a workspace",
		Long: `Update a workspace, by default the active one.

Missing repositories are cloned, the others are fast-forwarded. Dirty and
diverged repositories are skipped. After that the update tasks are executed.`,
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: completeNames,
		RunE: func(cmd *cobra.Command, args []string) error {
			ws, err := manager.Resolve(firstArg(args))
			if err != nil {
				return err
			}
			results, err := manager.Update(cmd.Context(), ws)
			if len(results) > 0 {
				if perr := printResults(cmd, results); perr != nil {
					return perr
				}
			}
			return err
		},
	})
}

func printResults(cmd *cobra.Command, results []workspace.RepoResult) error {
	rows := make([][]string, 0, len(results))
	for _, result := range results {
		action := string(result.Action)
		reason := result.Reason
		switch result.Action {
		case workspace.ActionFailed:
			action = color.RedString(action)
			reason = "" // part of the error
		case workspace.ActionSkipped:
			action = color.YellowString(action)
		default:
			action = color.GreenString(action)
		}
		rows = append(rows, []string{result.Path, action, reason})
	}
	return printTable(cmd.OutOrStdout(), []string{"Repository", "Result", "Reason"}, rows)
}
