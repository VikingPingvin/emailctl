package cmd

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
	"github.com/vikingpingvin/emailctl/config"
	imapprovider "github.com/vikingpingvin/emailctl/provider/imap"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"golang.org/x/term"
)

var configureCmd = &cobra.Command{
	Use:   "configure",
	Short: "Authenticate an email account and save credentials",
	Long: `Runs the OAuth2 flow for the given account type, then saves the
refresh token to ~/.config/emailctl/config.json.

Example:
  emailctl configure --account personal --type gmail`,
	RunE: runConfigure,
}

var providerTypeFlag string

func init() {
	configureCmd.Flags().StringVar(&providerTypeFlag, "type", "gmail", "provider type (gmail, imap)")
	rootCmd.AddCommand(configureCmd)
}

func runConfigure(cmd *cobra.Command, args []string) error {
	accountName := accountFlag
	if accountName == "" {
		accountName = "personal"
	}

	switch providerTypeFlag {
	case "gmail":
		return configureGmail(accountName)
	case "imap":
		return configureIMAP(accountName)
	default:
		return fmt.Errorf("unsupported provider type %q — supported types: gmail, imap", providerTypeFlag)
	}
}

func configureGmail(accountName string) error {
	scanner := bufio.NewScanner(os.Stdin)

	fmt.Print("Client ID: ")
	clientID := readLine(scanner)

	clientSecret, err := readSecret("Client Secret: ")
	if err != nil {
		return fmt.Errorf("reading secret: %w", err)
	}

	oauthCfg := &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Scopes:       []string{"https://www.googleapis.com/auth/gmail.readonly"},
		Endpoint:     google.Endpoint,
		RedirectURL:  "urn:ietf:wg:oauth:2.0:oob", // out-of-band: user pastes the code
	}

	authURL := oauthCfg.AuthCodeURL("state", oauth2.AccessTypeOffline)
	fmt.Printf("\nOpening browser to:\n  %s\n\n", authURL)
	openBrowser(authURL)

	code, err := readSecret("Paste the authorisation code here: ")
	if err != nil {
		return fmt.Errorf("reading secret: %w", err)
	}

	token, err := oauthCfg.Exchange(context.Background(), code)
	if err != nil {
		return fmt.Errorf("token exchange failed: %w", err)
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	cfg.UpsertAccount(config.Account{
		Name: accountName,
		Type: "gmail",
		Credentials: map[string]string{
			"client_id":     clientID,
			"client_secret": clientSecret,
			"refresh_token": token.RefreshToken,
		},
	})

	if cfg.DefaultAccount == "" {
		cfg.DefaultAccount = accountName
	}

	if err := config.Save(cfg); err != nil {
		return fmt.Errorf("save config: %w", err)
	}

	fmt.Printf("✓ Account %q configured and saved.\n", accountName)
	return nil
}

func configureIMAP(accountName string) error {
	scanner := bufio.NewScanner(os.Stdin)

	fmt.Print("IMAP Host (default: imap.gmail.com): ")
	host := readLine(scanner)
	if host == "" {
		host = "imap.gmail.com"
	}

	fmt.Print("IMAP Port (default: 993): ")
	port := readLine(scanner)
	if port == "" {
		port = "993"
	}

	fmt.Print("Email address: ")
	email := readLine(scanner)

	if strings.Contains(host, "gmail") {
		fmt.Println("Hint: use an App Password from myaccount.google.com/apppasswords")
	}
	password, err := readSecret("Password (App Password for Gmail): ")
	if err != nil {
		return fmt.Errorf("reading secret: %w", err)
	}

	creds := map[string]string{
		"host":     host,
		"port":     port,
		"email":    email,
		"password": password,
	}

	// Test connection before saving.
	_, err = imapprovider.New(context.Background(), creds)
	if err != nil {
		return fmt.Errorf("connection test failed: %w", err)
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	cfg.UpsertAccount(config.Account{
		Name:        accountName,
		Type:        "imap",
		Credentials: creds,
	})

	if cfg.DefaultAccount == "" {
		cfg.DefaultAccount = accountName
	}

	if err := config.Save(cfg); err != nil {
		return fmt.Errorf("save config: %w", err)
	}

	fmt.Printf("✓ Account %q configured and saved.\n", accountName)
	return nil
}

func readLine(s *bufio.Scanner) string {
	s.Scan()
	return strings.TrimSpace(s.Text())
}

func readSecret(prompt string) (string, error) {
	fmt.Fprint(os.Stderr, prompt)
	b, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr) // newline after hidden input
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	default:
		// Windows / other: just print
		fmt.Printf("Please open: %s\n", url)
		return
	}
	_ = cmd.Start() // best-effort; ignore error
}
