// Package main provides the workspace command. Every command is in a file of
// its own, that adds it to rootCmd.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/fatih/color"
	"github.com/jvzantvoort/workspace"
	"github.com/jvzantvoort/workspace/version"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

var (
	verbose bool
	manager *workspace.Manager
)

var rootCmd = &cobra.Command{
	Use:   "workspace",
	Short: "Create and maintain workspaces",
	Long: `Create and maintain workspaces: directories holding the repositories and
configuration needed to focus on one task.

Activate a workspace with:

  source <directory>/.workspace/bin/activate`,
	SilenceUsage:  true,
	SilenceErrors: true,
	PersistentPreRunE: func(_ *cobra.Command, _ []string) error {
		if verbose {
			log.SetLevel(log.DebugLevel)
		}
		var err error
		if manager, err = workspace.New(); err != nil {
			return err
		}
		manager.Version = version.GetVersion().Short()
		return nil
	},
}

func init() {
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "Verbose logging")
	log.SetOutput(os.Stderr)
	log.SetFormatter(&log.TextFormatter{DisableTimestamp: true, DisableLevelTruncation: true})
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := rootCmd.ExecuteContext(ctx)
	stop()
	if err != nil {
		if errors.Is(err, context.Canceled) {
			err = workspace.ErrAborted
		}
		fmt.Fprintln(os.Stderr, color.RedString("Error:"), err)
		os.Exit(1)
	}
}

// completeNames completes the first argument with the names of workspaces
func completeNames(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	var names []string
	mgr, err := workspace.New() // completion does not call PersistentPreRunE
	if err == nil && len(args) == 0 {
		entries, _ := mgr.List()
		for _, entry := range entries {
			names = append(names, entry.Name)
		}
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}

// firstArg returns the first argument, or an empty string
func firstArg(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}
