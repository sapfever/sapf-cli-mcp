// SPDX-License-Identifier: Apache-2.0

package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/sapfever/sapf-cli-mcp/internal/cliconfig"
)

// Session represents a CLI authentication session
type Session struct {
	Token      string    `json:"token"`
	ExpiresAt  time.Time `json:"expires_at"`
	Email      string    `json:"email"`
	UserID     int       `json:"user_id"`
	APIBaseURL string    `json:"api_base_url,omitempty"` // Store the API URL used for login
}

// Config represents the complete ~/.sapfever-cli.json structure
type Config struct {
	Systems json.RawMessage `json:"systems,omitempty"`
	Session *Session        `json:"session,omitempty"`
}

const configFile = ".sapfever-cli.json"

// homeDir returns the user's home directory, respecting the HOME env var.
func homeDir() (string, error) {
	if h := os.Getenv("HOME"); h != "" {
		return h, nil
	}
	return os.UserHomeDir()
}

// GetConfigFilePath returns the path to the CLI config file
func GetConfigFilePath() (string, error) {
	homeDir, err := homeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get home directory: %w", err)
	}
	return filepath.Join(homeDir, configFile), nil
}

// LoadConfig loads the complete config file
func LoadConfig() (*Config, error) {
	path, err := GetConfigFilePath()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// File doesn't exist yet, return empty config
			return &Config{}, nil
		}
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var config Config
	err = json.Unmarshal(data, &config)
	if err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	return &config, nil
}

// SaveSession stores the session under the "session" key. Every other key in
// the file (systems, default_system, cli, anything unknown) is
// kept: the file is edited, not re-marshalled from a struct.
func SaveSession(sess *Session) error {
	path, err := GetConfigFilePath()
	if err != nil {
		return err
	}
	return cliconfig.Update(path, func(top *cliconfig.Doc) error {
		return top.Set("session", sess)
	})
}

// LoadSession loads the session from the config file
func LoadSession() (*Session, error) {
	config, err := LoadConfig()
	if err != nil {
		return nil, err
	}

	if config.Session == nil {
		return nil, fmt.Errorf("not logged in (no session found)")
	}

	// Check if expired
	if time.Now().After(config.Session.ExpiresAt) {
		return nil, fmt.Errorf("session expired, please login again")
	}

	return config.Session, nil
}

// DeleteSession removes the "session" key and nothing else.
func DeleteSession() error {
	path, err := GetConfigFilePath()
	if err != nil {
		return err
	}
	return cliconfig.Update(path, func(top *cliconfig.Doc) error {
		top.Delete("session")
		return nil
	})
}

// IsValid checks if the session is still valid
func (s *Session) IsValid() bool {
	return time.Now().Before(s.ExpiresAt)
}
