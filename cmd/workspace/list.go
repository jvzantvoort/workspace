package main

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/fatih/color"
	"github.com/jvzantvoort/workspace"
	"github.com/spf13/cobra"
)

func init() {
	var full bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the available workspaces",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			entries, err := manager.List()
			if err != nil {
				return err
			}
			if full {
				return listFull(cmd, entries)
			}
			for _, entry := range entries {
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), entry.Name); err != nil {
					return err
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVarP(&full, "full", "f", false, "Print full")
	rootCmd.AddCommand(cmd)
}

func listFull(cmd *cobra.Command, entries []workspace.Entry) error {
	rows := make([][]string, 0, len(entries))
	for _, entry := range entries {
		state := color.GreenString("ok")
		if errors.Is(entry.Err, fs.ErrNotExist) {
			state = color.RedString("missing")
		} else if entry.Err != nil {
			state = color.RedString("invalid")
		}
		rows = append(rows, []string{entry.Name, state, entry.Config.Template, entry.Dir, entry.Config.Description})
	}
	return printTable(cmd.OutOrStdout(), []string{"Name", "State", "Template", "Directory", "Description"}, rows)
}
