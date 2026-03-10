package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// Account holds the provider type and credentials for one email account.
type Account struct {
	Name        string            `json:"name"`
	Type        string            `json:"type"`
	Credentials map[string]string `json:"credentials"`
}

// Config is the in-memory representation of ~/.config/emailctl/config.json.
type Config struct {
	DefaultAccount string    `json:"default_account"`
	Accounts       []Account `json:"accounts"`
}

// Load reads the config file from disk. Returns an empty Config (not an error)
// when the file does not yet exist.
func Load() (*Config, error) {
	dir, err := configDir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "config.json")

	raw, err := loadRaw(path)
	if os.IsNotExist(err) {
		return &Config{}, nil
	}
	if err != nil {
		return nil, err
	}

	cfg := &Config{DefaultAccount: raw.DefaultAccount}
	for _, a := range raw.Accounts {
		cfg.Accounts = append(cfg.Accounts, Account{
			Name:        a.Name,
			Type:        a.Type,
			Credentials: a.Credentials,
		})
	}
	return cfg, nil
}

// Save writes the config back to disk.
func Save(cfg *Config) error {
	dir, err := configDir()
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "config.json")

	raw := &rawConfig{DefaultAccount: cfg.DefaultAccount}
	for _, a := range cfg.Accounts {
		raw.Accounts = append(raw.Accounts, rawAccount{
			Name:        a.Name,
			Type:        a.Type,
			Credentials: a.Credentials,
		})
	}
	return saveRaw(path, raw)
}

// GetAccount returns the named account or an error if not found.
func (c *Config) GetAccount(name string) (*Account, error) {
	for i := range c.Accounts {
		if c.Accounts[i].Name == name {
			return &c.Accounts[i], nil
		}
	}
	return nil, fmt.Errorf("account %q not configured — run: emailctl configure --account %s", name, name)
}

// UpsertAccount adds or replaces an account entry.
func (c *Config) UpsertAccount(a Account) {
	for i, existing := range c.Accounts {
		if existing.Name == a.Name {
			c.Accounts[i] = a
			return
		}
	}
	c.Accounts = append(c.Accounts, a)
}
