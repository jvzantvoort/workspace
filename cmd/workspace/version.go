package main

import (
	"fmt"

	"github.com/jvzantvoort/workspace/update"
	"github.com/jvzantvoort/workspace/version"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Report the version of the package",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), version.GetVersion())
			return err
		},
	})

	var force bool
	upgradeCmd := &cobra.Command{
		Use:   "upgrade",
		Short: "Upgrade the package if a newer version exists",
		Long: `Download the latest release from GitHub, verify its checksum and replace the
installed binaries. Development builds are only replaced with --force.`,
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return update.Updater{
				Owner:   "jvzantvoort",
				Repo:    "workspace",
				Current: version.GetVersion().Short(),
			}.Execute(force)
		},
	}
	upgradeCmd.Flags().BoolVarP(&force, "force", "f", false, "Upgrade even if already up to date")
	rootCmd.AddCommand(upgradeCmd)
}
