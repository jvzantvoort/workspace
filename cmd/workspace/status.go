package main

import (
	"fmt"
	"strings"

	"github.com/fatih/color"
	"github.com/jvzantvoort/workspace"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(&cobra.Command{
		Use:     "status [<name>]",
		Aliases: []string{"st"},
		Short:   "Report the status of a workspace",
		Long: `Report the status of the repositories of a workspace, by default the active
one.

The remotes are not contacted: ahead and behind are as of the last fetch.`,
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: completeNames,
		RunE: func(cmd *cobra.Command, args []string) error {
			ws, err := manager.Resolve(firstArg(args))
			if err != nil {
				return err
			}
			statuses, err := manager.Status(cmd.Context(), ws)
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s (%s)\n", ws.Name, ws.Dir); err != nil {
				return err
			}
			if len(statuses) == 0 {
				return nil
			}
			rows := make([][]string, 0, len(statuses))
			for _, status := range statuses {
				rows = append(rows, []string{status.Path, branchText(status), stateText(status)})
			}
			return printTable(cmd.OutOrStdout(), []string{"Repository", "Branch", "Status"}, rows)
		},
	})
}

func branchText(status workspace.RepoStatus) string {
	if status.Branch == "" && !status.Missing && status.Err == nil {
		return "(detached)"
	}
	return status.Branch
}

func stateText(status workspace.RepoStatus) string {
	switch {
	case status.Missing:
		return color.RedString("missing")
	case status.Err != nil:
		return color.RedString(status.Err.Error())
	}
	var states []string
	if status.Dirty {
		states = append(states, "dirty")
	}
	if status.Ahead > 0 {
		states = append(states, fmt.Sprintf("ahead %d", status.Ahead))
	}
	if status.Behind > 0 {
		states = append(states, fmt.Sprintf("behind %d", status.Behind))
	}
	if status.Branch != "" && status.Upstream == "" {
		states = append(states, "no upstream")
	}
	if len(states) == 0 {
		return color.GreenString("clean")
	}
	return color.YellowString(strings.Join(states, ", "))
}
