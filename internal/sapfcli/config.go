// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// userHomeDir returns the user's home directory, respecting the HOME env var.
func userHomeDir() (string, error) {
	if home := os.Getenv("HOME"); home != "" {
		return home, nil
	}
	return os.UserHomeDir()
}

// loadConfig loads the CLI configuration from file using shared CLI manager
func loadConfig() error {
	// Determine config file path (fallback if manager not initialized)
	var configPath string
	if cliManager != nil {
		path, err := cliManager.GetConfigFilePath(cfgFile)
		if err != nil {
			return fmt.Errorf("could not determine config file path: %w", err)
		}
		configPath = path
	} else {
		// Fallback for early initialization
		if cfgFile != "" {
			configPath = cfgFile
		} else {
			homeDir, err := userHomeDir()
			if err != nil {
				return fmt.Errorf("could not get user home directory: %w", err)
			}
			configPath = filepath.Join(homeDir, ".sapfever-cli.json")
		}
	}

	// Load config using shared method or fallback
	var configData map[string]interface{}
	if cliManager != nil {
		data, err := cliManager.LoadConfig(configPath)
		if err != nil {
			return err
		}
		configData = data
	} else {
		// Fallback config loading
		if _, err := os.Stat(configPath); os.IsNotExist(err) {
			return fmt.Errorf("configuration file not found: %s\n\nCreate a config file at $HOME/.sapfever-cli.json with:\n{\n  \"systems\": {\n    \"SAP\": {\n      \"host\": \"sap-server.company.com\",\n      \"sysnr\": \"00\",\n      \"system_id\": \"SAP\",\n      \"user\": \"username\",\n      \"pass\": \"password\",\n      \"lang\": \"EN\"\n    }\n  },\n  \"default_system\": \"SAP\"\n}", configPath)
		}

		data, err := os.ReadFile(configPath)
		if err != nil {
			return fmt.Errorf("could not read config file: %w", err)
		}

		if err := json.Unmarshal(data, &configData); err != nil {
			return fmt.Errorf("could not parse config file: %w", err)
		}

		if configData["systems"] == nil {
			return fmt.Errorf("no SAP systems defined in config file.\n\nCreate a config file at $HOME/.sapfever-cli.json with:\n{\n  \"systems\": {\n    \"SAP\": {\n      \"host\": \"sap-server.company.com\",\n      \"sysnr\": \"00\",\n      \"system_id\": \"SAP\",\n      \"user\": \"username\",\n      \"pass\": \"password\",\n      \"lang\": \"EN\"\n    }\n  },\n  \"default_system\": \"SAP\"\n}")
		}
	}

	// Convert map back to CLIConfig struct
	configBytes, err := json.Marshal(configData)
	if err != nil {
		return fmt.Errorf("could not marshal config data: %w", err)
	}

	config = &CLIConfig{}
	if err := json.Unmarshal(configBytes, config); err != nil {
		return fmt.Errorf("could not parse config into CLIConfig struct: %w", err)
	}

	return nil
}

// resolveSystemID resolves the system ID from command line or config
func resolveSystemID() error {
	// If config key provided via command line, resolve to actual system ID
	if configKey != "" {
		if systemInfo, exists := config.Systems[configKey]; exists {
			systemID = systemInfo.SystemID
			return nil
		}
		return fmt.Errorf("config key '%s' not found in ~/.sapfever-cli.json", configKey)
	}

	// Try to use default system from config
	if config.DefaultSystem != "" {
		if systemInfo, exists := config.Systems[config.DefaultSystem]; exists {
			configKey = config.DefaultSystem
			systemID = systemInfo.SystemID
			return nil
		}
	}

	return fmt.Errorf(`no default SAP system configured.

Add to ~/.sapfever-cli.json:
{
  "systems": {
    "DEV": {
      "host": "your-sap-host",
      "sysnr": "00",
      "system_id": "DEV",
      "user": "your-username",
      "pass": "your-password",
      "lang": "EN"
    }
  },
  "default_system": "DEV"
}

Or use: --system DEV`)
}
