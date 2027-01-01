package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const DefaultAPIURL = "https://api.dilmune.com"

type UserInfo struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

const accountSeparator = " · "

func (u UserInfo) HasDisplayName() bool {
	return strings.TrimSpace(u.Name) != ""
}

func (u UserInfo) DisplayName() string {
	if u.HasDisplayName() {
		return u.Name
	}
	return u.Email
}

func (u UserInfo) AccountLine() string {
	if u.HasDisplayName() {
		return u.Name + accountSeparator + u.Email
	}
	return u.Email
}

type ProjectConfig struct {
	ServerID   string `json:"server_id"`
	ServerName string `json:"server_name"`
	SiteID     string `json:"site_id"`
	SiteDomain string `json:"site_domain"`
}

type ProjectSyntaxError struct {
	Line   int
	Column int
}

func (e *ProjectSyntaxError) Error() string {
	return fmt.Sprintf("invalid JSON at line %d, column %d", e.Line, e.Column)
}

func projectSyntaxErrorAt(data []byte, offset int64) *ProjectSyntaxError {
	read := data[:max(0, min(int(offset)-1, len(data)))]
	return &ProjectSyntaxError{
		Line:   bytes.Count(read, []byte("\n")) + 1,
		Column: len(read) - bytes.LastIndexByte(read, '\n'),
	}
}

type Config struct {
	APIURL          string    `json:"api_url"`
	APIKey          string    `json:"api_key"`
	User            *UserInfo `json:"user,omitempty"`
	DefaultServerID string    `json:"default_server_id,omitempty"`
	UseKeychain     bool      `json:"use_keychain,omitempty"`
	envAPIURL       string
	envAPIKey       string
}

func (c *Config) ActiveAPIURL() string {
	if c.envAPIURL != "" {
		return c.envAPIURL
	}
	return c.APIURL
}

func (c *Config) ActiveAPIKey() string {
	if c.envAPIKey != "" {
		return c.envAPIKey
	}
	return c.APIKey
}

func (c *Config) KeyFromEnvironment() bool {
	return c.envAPIKey != ""
}

func (c *Config) URLFromEnvironment() bool {
	return c.envAPIURL != ""
}

func (c *Config) IsSavedServerActive() bool {
	return strings.TrimRight(c.ActiveAPIURL(), "/") == strings.TrimRight(c.APIURL, "/")
}

func (c *Config) IsSavedAccountActive() bool {
	return !c.KeyFromEnvironment() && c.IsSavedServerActive()
}

func Load() *Config {
	cfg := &Config{
		APIURL: DefaultAPIURL,
	}

	data, err := os.ReadFile(FilePath())
	if err == nil {
		if err := json.Unmarshal(data, cfg); err != nil {
			fmt.Fprintf(os.Stderr, "warning: failed to parse config file: %v\n", err)
		}
	}

	if cfg.UseKeychain && cfg.APIKey == "" {
		if key, err := LoadFromKeychain(); err == nil {
			cfg.APIKey = key
		}
	}

	cfg.envAPIKey = os.Getenv("DCS_API_KEY")
	cfg.envAPIURL = os.Getenv("DCS_API_URL")

	return cfg
}

func (c *Config) Save() error {
	dir := Dir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	toSave := *c
	if c.UseKeychain && c.APIKey != "" {
		if err := SaveToKeychain(c.APIKey); err != nil {
			return fmt.Errorf("save to keychain: %w", err)
		}
		toSave.APIKey = ""
	}

	data, err := json.MarshalIndent(&toSave, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}

	if err := os.WriteFile(FilePath(), data, 0600); err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	return nil
}

func (c *Config) IsAuthenticated() bool {
	return c.ActiveAPIKey() != ""
}

func LoadProjectConfig(dir string) (*ProjectConfig, error) {
	data, err := os.ReadFile(ProjectFilePath(dir))
	if err != nil {
		return nil, fmt.Errorf("read project config: %w", err)
	}
	var pc ProjectConfig
	if err := json.Unmarshal(data, &pc); err != nil {
		var syntax *json.SyntaxError
		if errors.As(err, &syntax) {
			err = projectSyntaxErrorAt(data, syntax.Offset)
		}
		return nil, fmt.Errorf("parse .dcs.json: %w", err)
	}
	return &pc, nil
}

func SaveProjectConfig(dir string, pc *ProjectConfig) error {
	data, err := json.MarshalIndent(pc, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal .dcs.json: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".dcs.json"), data, 0600); err != nil {
		return fmt.Errorf("save project config: %w", err)
	}
	return nil
}
