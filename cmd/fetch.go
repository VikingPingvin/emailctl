package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/vikingpingvin/emailctl/config"
	"github.com/vikingpingvin/emailctl/provider"
	"github.com/vikingpingvin/emailctl/provider/gmail"
	imailprovider "github.com/vikingpingvin/emailctl/provider/imap"
)

var (
	queryFlag  string
	limitFlag  int
	offsetFlag int
)

var fetchCmd = &cobra.Command{
	Use:   "fetch",
	Short: "Fetch emails and print JSON to stdout",
	Long: `Fetches emails from the configured account and prints a JSON envelope
to stdout. Pipe the output into jq or any other JSON processor.

Examples:
  emailctl fetch --query "is:unread" --limit 20
  emailctl fetch --query "from:boss@co.com" --account work
  emailctl fetch --query "has:attachment" --limit 5 --offset 20 | jq '.emails[].subject'`,
	RunE: runFetch,
}

func init() {
	fetchCmd.Flags().StringVar(&queryFlag, "query", "", "search query (Gmail query syntax)")
	fetchCmd.Flags().IntVar(&limitFlag, "limit", 20, "maximum number of emails to return")
	fetchCmd.Flags().IntVar(&offsetFlag, "offset", 0, "number of emails to skip (pagination)")
	rootCmd.AddCommand(fetchCmd)
}

// output is the JSON envelope written to stdout.
type output struct {
	Account string           `json:"account"`
	Query   string           `json:"query"`
	Total   int              `json:"total"`
	Emails  []provider.Email `json:"emails"`
}

func runFetch(cmd *cobra.Command, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	accountName := accountFlag
	if accountName == "" {
		accountName = cfg.DefaultAccount
	}
	if accountName == "" {
		return fmt.Errorf("no account specified and no default_account set — run: emailctl configure")
	}

	acct, err := cfg.GetAccount(accountName)
	if err != nil {
		return err
	}

	ctx := context.Background()

	var p provider.Provider
	switch acct.Type {
	case "gmail":
		p, err = gmail.New(ctx, acct.Credentials)
		if err != nil {
			return fmt.Errorf("init gmail provider: %w", err)
		}
	case "imap":
		p, err = imailprovider.New(ctx, acct.Credentials)
		if err != nil {
			return fmt.Errorf("init imap provider: %w", err)
		}
	default:
		return fmt.Errorf("unsupported account type %q", acct.Type)
	}

	emails, err := p.Fetch(ctx, provider.FetchOptions{
		Query:  queryFlag,
		Limit:  limitFlag,
		Offset: offsetFlag,
	})
	if err != nil {
		return fmt.Errorf("fetch: %w", err)
	}

	if emails == nil {
		emails = []provider.Email{}
	}

	result := output{
		Account: accountName,
		Query:   queryFlag,
		Total:   len(emails),
		Emails:  emails,
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(result)
}
