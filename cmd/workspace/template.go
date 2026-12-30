package main

import (
	"fmt"
	"os"

	"github.com/fatih/color"
	"github.com/jvzantvoort/workspace"
	"github.com/spf13/cobra"
)

func init() {
	templateCmd := &cobra.Command{
		Use:   "template",
		Short: "Manage the templates",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}

	var yes bool
	importCmd := &cobra.Command{
		Use:   "import <url> [<name>]",
		Short: "Import a template from git",
		Long: `Import a template from git.

Templates can contain tasks and shell code, that is executed with your
permissions. Its source and these files are shown for you to confirm.`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			prompt := newPrompter(cmd.Context())
			confirm := func(pending workspace.TemplateImport) (bool, error) {
				showImport(pending)
				if yes {
					return true, nil
				}
				return prompt.confirm("Import this template?")
			}
			tmpl, err := manager.ImportTemplate(cmd.Context(), args[0], firstArg(args[1:]), confirm)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Imported template %s\n", tmpl.Name)
			return err
		},
	}
	importCmd.Flags().BoolVarP(&yes, "yes", "y", false, "Do not ask for confirmation")

	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List the available templates",
		Args:  cobra.NoArgs,
		RunE:  listTemplates,
	}

	templateCmd.AddCommand(importCmd, listCmd)
	rootCmd.AddCommand(templateCmd)
}

// showImport quotes what the template controls, as it is not trusted yet
func showImport(pending workspace.TemplateImport) {
	show := func(format string, args ...any) { _, _ = fmt.Fprintf(os.Stderr, format+"\n", args...) }
	show("Template:    %s", pending.Name)
	show("Source:      %s", pending.URL)
	show("Commit:      %s", pending.Commit)
	show("Description: %q", pending.Config.Description)
	if pending.Config.Root != "" {
		show("Root:        %q", pending.Config.Root)
	}
	show("Checkout:    %s", pending.Dir)
	if len(pending.Code) == 0 {
		show("It contains no tasks or shell code.")
		return
	}
	show("Files that can be executed in your workspaces:")
	for _, name := range pending.Code {
		show("  %q", name)
	}
}

func listTemplates(cmd *cobra.Command, _ []string) error {
	entries, err := manager.Templates()
	if err != nil {
		return err
	}
	rows := make([][]string, 0, len(entries))
	for _, entry := range entries {
		description := entry.Config.Description
		if entry.Err != nil {
			description = color.RedString(entry.Err.Error())
		}
		source := entry.Source
		if source == "" && entry.Err == nil {
			source = "(embedded)"
		}
		rows = append(rows, []string{entry.Name, entry.Config.Version, source, description})
	}
	return printTable(cmd.OutOrStdout(), []string{"Name", "Version", "Source", "Description"}, rows)
}
