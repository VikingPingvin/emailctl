package cmd

import (
	"os"

	"github.com/spf13/cobra"
)

// accountFlag holds the --account flag value shared across subcommands.
var accountFlag string

var rootCmd = &cobra.Command{
	Use:   "emailctl",
	Short: "Fetch and manage emails from the command line",
	Long: `emailctl is a CLI tool for AI agents and power users to fetch,
filter, and manage emails via a structured JSON interface.

Supported providers: gmail, imap`,
}

// Execute is the entry point called from main.go.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVar(
		&accountFlag,
		"account", "",
		"account name to use (defaults to default_account in config)",
	)
}
