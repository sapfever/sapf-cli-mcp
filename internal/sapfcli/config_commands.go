// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/sapfever/sapf-cli-mcp/internal/sap"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// Config command group
var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage CLI configuration",
	Long: `Commands to manage SAP systems, defaults, and CLI settings.

Available commands:
  add-system     Add a new SAP system configuration
  remove-system  Remove an SAP system configuration
  list-systems   List all configured SAP systems
  set-default    Set the default SAP system
  show           Show the current configuration (passwords redacted)`,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		// Try to load existing config (ignore error if file doesn't exist)
		_ = loadConfigForConfigCommands()
		return nil
	},
}

// Add system command flags
var (
	sysName        string
	sysHost        string
	sysSysnr       string
	sysSystemID    string
	sysClient      string
	sysUser        string
	sysPass        string
	sysLang        string
	sysSaprouter   string
	sysDescription string
	sysSetDefault  bool
)

// addSystemCmd adds a new SAP system configuration
var addSystemCmd = &cobra.Command{
	Use:   "add-system",
	Short: "Add a new SAP system configuration",
	Long: `Add a new SAP system to the configuration file.

Supports two modes:
1. Interactive: Run without flags to be prompted for each value
2. Inline: Provide all required values via flags

Required fields: name, host, sysnr, system-id, user, pass

Examples:
  # Interactive mode
  sapf-cli config add-system

  # Inline mode
  sapf-cli config add-system \
    --name ECC \
    --host sap-server.company.com \
    --sysnr 00 \
    --system-id DEV \
    --client 100 \
    --user USERNAME \
    --pass PASSWORD \
    --set-default`,
	SilenceUsage: true,
	RunE:         runAddSystem,
}

// listSystemsCmd lists all configured SAP systems
var listSystemsCmd = &cobra.Command{
	Use:          "list-systems",
	Short:        "List configured SAP systems",
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		ensureConfig()

		if len(config.Systems) == 0 {
			fmt.Println("No SAP systems configured.")
			fmt.Println("\nAdd one with: sapf-cli config add-system")
			return nil
		}

		fmt.Printf("Configured SAP Systems:\n\n")
		for name, sys := range config.Systems {
			defaultMarker := ""
			if name == config.DefaultSystem {
				defaultMarker = " (default)"
			}
			fmt.Printf("  %s%s\n", name, defaultMarker)
			fmt.Printf("    Host:      %s\n", sys.Host)
			fmt.Printf("    Sysnr:     %s\n", sys.Sysnr)
			fmt.Printf("    System ID: %s\n", sys.SystemID)
			if sys.Client != "" {
				fmt.Printf("    Client:    %s\n", sys.Client)
			} else if lc := sap.LegacyClient(sys.SystemID); lc != "" {
				fmt.Printf("    Client:    %s (read from the system ID; set \"client\" to say it explicitly)\n", lc)
			}
			fmt.Printf("    User:      %s\n", sys.User)
			if sys.SAProuter != "" {
				fmt.Printf("    SAProuter: %s\n", sys.SAProuter)
			}
			if sys.Description != "" {
				fmt.Printf("    Description: %s\n", sys.Description)
			}
			fmt.Println()
		}
		return nil
	},
}

// removeSystemCmd removes an SAP system configuration
var removeSystemCmd = &cobra.Command{
	Use:          "remove-system [name]",
	Short:        "Remove an SAP system configuration",
	Args:         cobra.ExactArgs(1),
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		ensureConfig()

		name := args[0]
		if _, exists := config.Systems[name]; !exists {
			return fmt.Errorf("system '%s' not found", name)
		}

		delete(config.Systems, name)
		if config.DefaultSystem == name {
			config.DefaultSystem = ""
		}

		if err := persistRemoveSystem(name); err != nil {
			return fmt.Errorf("failed to save config: %w", err)
		}

		fmt.Printf("System '%s' removed.\n", name)
		return nil
	},
}

// setDefaultCmd sets the default SAP system
var setDefaultCmd = &cobra.Command{
	Use:          "set-default [name]",
	Short:        "Set the default SAP system",
	Args:         cobra.ExactArgs(1),
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		ensureConfig()

		name := args[0]
		if _, exists := config.Systems[name]; !exists {
			return fmt.Errorf("system '%s' not found", name)
		}

		config.DefaultSystem = name
		if err := persistDefaultSystem(name); err != nil {
			return fmt.Errorf("failed to save config: %w", err)
		}

		fmt.Printf("Default system set to '%s'.\n", name)
		return nil
	},
}

// showConfigCmd shows the current configuration
var showConfigCmd = &cobra.Command{
	Use:          "show",
	Short:        "Show the current configuration",
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		ensureConfig()

		// Create a copy with redacted passwords
		displayConfig := CLIConfig{
			Systems:       make(map[string]SystemInfo),
			DefaultSystem: config.DefaultSystem,
			CLI:           config.CLI,
		}

		for name, sys := range config.Systems {
			displayConfig.Systems[name] = SystemInfo{
				Host:        sys.Host,
				Sysnr:       sys.Sysnr,
				SystemID:    sys.SystemID,
				User:        sys.User,
				Pass:        "********",
				Lang:        sys.Lang,
				SAProuter:   sys.SAProuter,
				Description: sys.Description,
			}
		}

		data, _ := json.MarshalIndent(displayConfig, "", "  ")
		fmt.Println(string(data))
		return nil
	},
}

func init() {
	// Add system flags
	addSystemCmd.Flags().StringVar(&sysName, "name", "", "Config name (e.g., ECC)")
	addSystemCmd.Flags().StringVar(&sysHost, "host", "", "SAP host address")
	addSystemCmd.Flags().StringVar(&sysSysnr, "sysnr", "", "System number (00-99)")
	addSystemCmd.Flags().StringVar(&sysSystemID, "system-id", "", "SAP system ID (the SID, for example DEV)")
	addSystemCmd.Flags().StringVar(&sysClient, "client", "", "SAP client to log on to, for example 100 (optional; without it the system's default logon client applies)")
	addSystemCmd.Flags().StringVar(&sysUser, "user", "", "SAP username")
	addSystemCmd.Flags().StringVar(&sysPass, "pass", "", "SAP password")
	addSystemCmd.Flags().StringVar(&sysLang, "lang", "EN", "Language")
	addSystemCmd.Flags().StringVar(&sysSaprouter, "saprouter", "", "SAProuter string (optional)")
	addSystemCmd.Flags().StringVar(&sysDescription, "description", "", "Description (optional)")
	addSystemCmd.Flags().BoolVar(&sysSetDefault, "set-default", false, "Set as default system")
}

// addConfigCommands adds all config commands to the root command
func addConfigCommands() {
	configCmd.AddCommand(addSystemCmd)
	configCmd.AddCommand(listSystemsCmd)
	configCmd.AddCommand(removeSystemCmd)
	configCmd.AddCommand(setDefaultCmd)
	configCmd.AddCommand(showConfigCmd)
	rootCmd.AddCommand(configCmd)
}

func runAddSystem(cmd *cobra.Command, args []string) error {
	ensureConfig()

	reader := bufio.NewReader(os.Stdin)

	// Check if any required flags are provided (inline mode detection)
	inlineMode := cmd.Flags().Changed("name") || cmd.Flags().Changed("host") ||
		cmd.Flags().Changed("sysnr") || cmd.Flags().Changed("system-id") ||
		cmd.Flags().Changed("user") || cmd.Flags().Changed("pass")

	// Interactive prompts for missing required fields
	if sysName == "" {
		sysName = promptString(reader, "Config Name (e.g., ECC)")
	}
	if sysHost == "" {
		sysHost = promptString(reader, "SAP Host")
	}
	if sysSysnr == "" {
		sysSysnr = promptString(reader, "System Number (00-99)")
	}
	if sysSystemID == "" {
		sysSystemID = promptString(reader, "System ID, the SID (e.g., DEV)")
	}
	if sysUser == "" {
		sysUser = promptString(reader, "Username")
	}
	if sysPass == "" {
		sysPass = promptPassword("Password")
	}
	if sysLang == "" || sysLang == "EN" && !cmd.Flags().Changed("lang") && !inlineMode {
		sysLang = promptStringDefault(reader, "Language", "EN")
	}

	// Optional fields only in interactive mode
	if !inlineMode {
		if !cmd.Flags().Changed("client") {
			sysClient = promptStringOptional(reader, "Client (optional, e.g. 100; empty = the system's default)")
		}
		if !cmd.Flags().Changed("saprouter") {
			sysSaprouter = promptStringOptional(reader, "SAProuter (optional)")
		}
		if !cmd.Flags().Changed("description") {
			sysDescription = promptStringOptional(reader, "Description (optional)")
		}
		if !cmd.Flags().Changed("set-default") {
			sysSetDefault = promptYesNo(reader, "Set as default?", len(config.Systems) == 0)
		}
	}

	// Validate required fields
	if sysName == "" || sysHost == "" || sysSysnr == "" || sysSystemID == "" || sysUser == "" || sysPass == "" {
		return fmt.Errorf("missing required fields: name, host, sysnr, system-id, user, and pass are required")
	}

	// Check for duplicates
	if _, exists := config.Systems[sysName]; exists {
		return fmt.Errorf("system '%s' already exists. Use a different name or remove it first with: sapf-cli config remove-system %s", sysName, sysName)
	}

	// Add system
	config.Systems[sysName] = SystemInfo{
		Host:        sysHost,
		Sysnr:       sysSysnr,
		SystemID:    sysSystemID,
		Client:      strings.TrimSpace(sysClient),
		User:        sysUser,
		Pass:        sysPass,
		Lang:        sysLang,
		SAProuter:   sysSaprouter,
		Description: sysDescription,
	}

	makeDefault := sysSetDefault || config.DefaultSystem == ""
	if makeDefault {
		config.DefaultSystem = sysName
	}

	// Save config: only this entry (and default_system), every other key stays.
	if err := persistAddSystem(sysName, config.Systems[sysName], makeDefault); err != nil {
		return fmt.Errorf("failed to save config: %w", err)
	}

	fmt.Printf("\nSystem '%s' added successfully!\n", sysName)
	if config.DefaultSystem == sysName {
		fmt.Println("Set as default system.")
	}

	// Reset flags for next invocation
	resetAddSystemFlags()

	return nil
}

// Helper functions

// loadConfigForConfigCommands loads the existing config file for config commands
// This is separate from the main loadConfig to avoid errors when the file doesn't exist
func loadConfigForConfigCommands() error {
	// Determine config file path
	configPath := cfgFile
	if configPath == "" {
		homeDir, err := userHomeDir()
		if err != nil {
			return fmt.Errorf("could not get user home directory: %w", err)
		}
		configPath = filepath.Join(homeDir, ".sapfever-cli.json")
	}

	// Check if file exists
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		// File doesn't exist, that's OK - ensureConfig will create empty config
		return nil
	}

	// Read and parse config
	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("could not read config file: %w", err)
	}

	config = &CLIConfig{}
	if err := json.Unmarshal(data, config); err != nil {
		return fmt.Errorf("could not parse config file: %w", err)
	}

	return nil
}

func ensureConfig() {
	if config == nil {
		config = &CLIConfig{
			Systems: make(map[string]SystemInfo),
		}
	}
	if config.Systems == nil {
		config.Systems = make(map[string]SystemInfo)
	}
}

func promptString(reader *bufio.Reader, prompt string) string {
	fmt.Printf("%s: ", prompt)
	input, _ := reader.ReadString('\n')
	return strings.TrimSpace(input)
}

func promptStringDefault(reader *bufio.Reader, prompt, defaultVal string) string {
	fmt.Printf("%s [%s]: ", prompt, defaultVal)
	input, _ := reader.ReadString('\n')
	input = strings.TrimSpace(input)
	if input == "" {
		return defaultVal
	}
	return input
}

func promptStringOptional(reader *bufio.Reader, prompt string) string {
	fmt.Printf("%s: ", prompt)
	input, _ := reader.ReadString('\n')
	return strings.TrimSpace(input)
}

func promptPassword(prompt string) string {
	fmt.Printf("%s: ", prompt)
	password, err := term.ReadPassword(int(syscall.Stdin))
	fmt.Println() // Print newline after password input
	if err != nil {
		return ""
	}
	return string(password)
}

func promptYesNo(reader *bufio.Reader, prompt string, defaultVal bool) bool {
	defaultStr := "y/N"
	if defaultVal {
		defaultStr = "Y/n"
	}
	fmt.Printf("%s [%s]: ", prompt, defaultStr)
	input, _ := reader.ReadString('\n')
	input = strings.ToLower(strings.TrimSpace(input))
	if input == "" {
		return defaultVal
	}
	return input == "y" || input == "yes"
}

func resetAddSystemFlags() {
	sysName = ""
	sysHost = ""
	sysSysnr = ""
	sysSystemID = ""
	sysClient = ""
	sysUser = ""
	sysPass = ""
	sysLang = "EN"
	sysSaprouter = ""
	sysDescription = ""
	sysSetDefault = false
}
