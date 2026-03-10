package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// CredentialStore abstracts where account credentials are persisted.
// Implementations: FileCredentialStore, KeychainStore (future), EnvStore (future).
type CredentialStore interface {
	Get(account string) (map[string]string, error)
	Set(account string, creds map[string]string) error
}

// FileCredentialStore reads/writes credentials inside ~/.config/emailctl/config.json.
type FileCredentialStore struct {
	path string // full path to config.json
}

// NewFileCredentialStore returns a store backed by the default config file location.
func NewFileCredentialStore() (*FileCredentialStore, error) {
	dir, err := configDir()
	if err != nil {
		return nil, err
	}
	return &FileCredentialStore{path: filepath.Join(dir, "config.json")}, nil
}

// Get returns stored credentials for the named account.
func (s *FileCredentialStore) Get(account string) (map[string]string, error) {
	cfg, err := loadRaw(s.path)
	if err != nil {
		return nil, err
	}
	for _, a := range cfg.Accounts {
		if a.Name == account {
			return a.Credentials, nil
		}
	}
	return nil, fmt.Errorf("account %q not found", account)
}

// Set saves (or replaces) credentials for the named account.
func (s *FileCredentialStore) Set(account string, creds map[string]string) error {
	cfg, err := loadRaw(s.path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if cfg == nil {
		cfg = &rawConfig{}
	}

	for i, a := range cfg.Accounts {
		if a.Name == account {
			cfg.Accounts[i].Credentials = creds
			return saveRaw(s.path, cfg)
		}
	}
	// New account entry — type will be set by the configure command later.
	cfg.Accounts = append(cfg.Accounts, rawAccount{
		Name:        account,
		Credentials: creds,
	})
	return saveRaw(s.path, cfg)
}

// ── internal helpers ────────────────────────────────────────────────────────

type rawAccount struct {
	Name        string            `json:"name"`
	Type        string            `json:"type"`
	Credentials map[string]string `json:"credentials"`
}

type rawConfig struct {
	DefaultAccount string       `json:"default_account"`
	Accounts       []rawAccount `json:"accounts"`
}

func loadRaw(path string) (*rawConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg rawConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &cfg, nil
}

func saveRaw(path string, cfg *rawConfig) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

func configDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "emailctl"), nil
}
