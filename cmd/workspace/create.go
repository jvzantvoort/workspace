package main

import (
	"fmt"

	"github.com/jvzantvoort/workspace"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

func init() {
	var opts workspace.CreateOptions
	cmd := &cobra.Command{
		Use:   "create <name> [<destination>]",
		Short: "Create a workspace",
		Long: `Create a workspace from a template.

The default destination is <base_dir>/<name>, where base_dir is set by the
template and defaults to ` + workspace.DefaultBaseDir + `.`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Name = args[0]
			opts.Destination = firstArg(args[1:])
			opts.Ask = newPrompter(cmd.Context()).ask
			ws, err := manager.Create(cmd.Context(), opts)
			if err != nil && ws.Name != "" {
				log.Warnf("workspace %s is created in %s, but not completely set up", ws.Name, ws.Dir)
			}
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Created %s. Activate it with:\n\n  source %q\n",
				ws.Name, ws.MetaPath("bin", "activate"))
			return err
		},
	}
	cmd.Flags().StringVarP(&opts.Description, "description", "d", "", "Description of the workspace")
	cmd.Flags().StringVarP(&opts.Template, "template", "t", workspace.DefaultTemplate, "Template of project")
	rootCmd.AddCommand(cmd)
}
