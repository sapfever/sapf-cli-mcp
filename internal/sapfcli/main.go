// SPDX-License-Identifier: Apache-2.0

// Package sapfcli is the implementation of the sapf-cli command. The binary in
// cmd/sapf-cli is a thin main around Run.
package sapfcli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/managers"
	"github.com/sapfever/sapf-cli-mcp/internal/mock"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
	"github.com/sapfever/sapf-cli-mcp/internal/sapfeverdir"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var (
	cfgFile    string
	verbose    bool
	debug      bool
	mockMode   bool   // --mock: fixtures instead of a SAP system
	configKey  string // User's config key input (e.g., "SND", "DEV-ALICE")
	systemID   string // Actual SAP system ID (e.g., "DEV", "PRD")
	config     *CLIConfig
	conn       managers.SessionConn
	jsonErrors bool
	// Managers for dynamic functionality
	templateManager managers.TemplateManager
	runtimeManager  managers.RuntimeManager
	cliManager      managers.CLIManager

	mockSession *mock.Session
)

// rootCmd represents the base command
var rootCmd = &cobra.Command{
	Use:           "sapf-cli",
	Short:         "sapf-cli - build, deploy and run tools on SAP systems",
	SilenceUsage:  true,
	SilenceErrors: true, // Handle errors manually in Run()
	Long: `sapf-cli - build, deploy and run custom tools on SAP systems.

Key features:
  - Create custom tools that run directly in SAP
  - Query tables, execute BAPIs, and automate transactions
  - Works with AI assistants through the companion sapf-mcp-server

Quick start (no SAP system needed):
  sapf-cli --mock tool list
  sapf-cli --mock tool execute demo_query_table -p table=DEMO_CLIENTS

Connect to a system:
  sapf-cli config add-system --name MY-SAP --host sap.example.com --sysnr 00 \
      --system-id DEV --user MYUSER --pass MYPASSWORD
  sapf-cli tool execute <tool> -p param1=value1

Documentation: sapf-cli docs list

These tools write ABAP to SAP systems and execute code there. Use them with
care: try everything on a development system first (see the README).

Environment:
  SAPFEVER_DIR   absolute path of the folder where sapf-cli keeps its tool and
                 resource records (default: .sapfever in your home folder). Set it
                 to keep the records outside a temporary home folder. It does not
                 move .sapfever-cli.json (use --config).`,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		// help, version, docs, config, store and install need no system.
		if isNoSystemCommand(cmd) {
			return nil
		}

		if mockMode {
			if err := setupMock(); err != nil {
				return err
			}
		} else if isInitCommand(cmd) && loadConfig() != nil {
			// `tool init` and `resource init` only write local files: they work
			// with no configuration file (a program skeleton is written).
			config = nil
			return nil
		} else {
			if err := loadConfig(); err != nil {
				return fmt.Errorf("failed to load configuration: %w", err)
			}
			// Resolve system ID for commands that need it
			if isConnectionCommand(cmd) || cmd.Name() == "system-info" {
				if err := resolveSystemID(); err != nil {
					return err
				}
			}
		}

		// Initialize managers for dynamic functionality
		templateManager = managers.NewTemplateManager(nil) // Use default validation config
		runtimeManager = managers.NewRuntimeManager(templateManager, "", nil)

		cliManagerConfig := &managers.CLIConfig{
			DefaultSystem: systemID,
			Systems:       make(map[string]managers.SAPSystem),
		}
		if systemInfo, exists := config.Systems[configKey]; exists {
			cliManagerConfig.Systems[systemID] = managers.SAPSystem{
				Host:     systemInfo.Host,
				Sysnr:    systemInfo.Sysnr,
				SystemID: systemInfo.SystemID,
				User:     systemInfo.User,
				Pass:     systemInfo.Pass,
				Lang:     systemInfo.Lang,
				Client:   clientOf(systemInfo),
			}
		}
		cliManager = managers.NewCLIManager(templateManager, runtimeManager, nil, cliManagerConfig)

		// Initialize SAP connection and get infrastructure info for connection-based commands
		if isConnectionCommand(cmd) {
			if err := refuseBeforeConnect(cmd, args); err != nil {
				return err
			}
			if err := initSAPConnection(); err != nil {
				return fmt.Errorf("failed to initialize SAP connection: %w", err)
			}
		}

		if verbose {
			target := systemID
			if target == "" && config != nil && config.DefaultSystem != "" {
				target = config.DefaultSystem + " (default)"
			}
			if target == "" {
				target = "None configured"
			}
			fmt.Printf("Target System: %s\n", target)
		}

		return nil
	},
	PersistentPostRun: func(cmd *cobra.Command, args []string) {
		// Close SAP connection if it was established
		if conn != nil {
			conn.Close()
		}
	},
}

// setupMock prepares mock mode: a fake one-system config and a private,
// throw-away records folder seeded from the bundled fixtures. Nothing under
// the user's home folder is read or written.
func setupMock() error {
	sess, err := mock.NewSession()
	if err != nil {
		return err
	}
	mockSession = sess
	config = &CLIConfig{
		Systems: map[string]SystemInfo{
			mock.ConfigKey: {
				Host:        "mock.invalid",
				Sysnr:       "00",
				SystemID:    mock.SystemID,
				User:        "MOCK",
				Lang:        "EN",
				Description: "Mock system (bundled fixtures, no SAP)",
			},
		},
		DefaultSystem: mock.ConfigKey,
	}
	configKey = mock.ConfigKey
	systemID = mock.SystemID
	return nil
}

// Run executes sapf-cli with args (without the program name) and returns the
// process exit code. It is not safe for concurrent use: the command tree keeps
// package-level state, which Run resets on entry so it can be called more than
// once in a test process.
func Run(args []string) int {
	resetState()
	defer cleanup()

	// SAPFEVER_DIR: refuse a relative or unusable value before any command (and any SAP call) runs.
	if sapfeverdir.Overridden() {
		if _, err := sapfeverdir.Ensure(); err != nil {
			fmt.Fprintln(os.Stderr, "Error: "+err.Error())
			return 1
		}
	}
	rootCmd.SetArgs(args)
	if err := rootCmd.Execute(); err != nil {
		var ce *cliError
		if errors.As(err, &ce) {
			if ce.msg != "" {
				printError(ce.msg)
			}
			return ce.exitCode()
		}
		var he *httpconn.Error
		if jsonErrors && errors.As(err, &he) {
			fmt.Fprintln(os.Stderr, string(he.JSON()))
		} else if errors.As(err, &he) {
			fmt.Fprintln(os.Stderr, "Error: "+he.Error())
		} else {
			printError(err.Error())
		}
		return 1
	}
	return 0
}

// resetState puts the command tree and the package state back to their
// defaults so Run can be called repeatedly.
func resetState() {
	config, conn, mockSession = nil, nil, nil
	templateManager, runtimeManager, cliManager = nil, nil, nil
	configKey, systemID = "", ""
	var reset func(c *cobra.Command)
	reset = func(c *cobra.Command) {
		for _, fs := range []*pflag.FlagSet{c.Flags(), c.PersistentFlags()} {
			fs.VisitAll(func(f *pflag.Flag) {
				if sv, ok := f.Value.(pflag.SliceValue); ok {
					_ = sv.Replace(nil)
				} else {
					_ = f.Value.Set(f.DefValue)
				}
				f.Changed = false
			})
		}
		for _, sc := range c.Commands() {
			reset(sc)
		}
	}
	reset(rootCmd)
}

// cleanup releases what a run left open.
func cleanup() {
	if conn != nil {
		conn.Close()
		conn = nil
	}
	if mockSession != nil {
		mockSession.Close()
		mockSession = nil
	}
}

func init() {
	// Global flags
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $HOME/.sapfever-cli.json)")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")
	rootCmd.PersistentFlags().BoolVar(&debug, "debug", false, "enable debug mode with detailed SAP operation tracing")
	rootCmd.PersistentFlags().BoolVar(&jsonErrors, "json", false, "print errors from HTTP systems as JSON")
	rootCmd.PersistentFlags().StringVar(&configKey, "system", "", "config key from ~/.sapfever-cli.json")
	rootCmd.PersistentFlags().BoolVar(&mockMode, "mock", false, "use bundled synthetic fixtures instead of a SAP system (no SAP, no SDK, no network)")

	// Add dynamic tool management commands
	addDynamicToolCommands()
	addDynamicResourceCommands()

	// Add utility commands (version, system-info)
	addUtilityCommands()
	addDocumentationCommands()

	// Add config management commands
	addConfigCommands()

	// Add store commands (experimental)
	addStoreCommands()

	// Add the install command (deploys the SAP-side backend)
	addInstallCommands()

}

// addStoreCommands adds the store (store) client commands. The store
// client is EXPERIMENTAL in v0.1 and hidden from --help: its server side is not
// open source and its sign-in endpoints are not final.
func addStoreCommands() {
	storeCmd.AddCommand(storeAuthCmd)
	// Unified store item commands are added in store_items.go init()
	storeCmd.Hidden = true
	rootCmd.AddCommand(storeCmd)
}

// cliError is a failure with a pinned text (printed with the "Error: " prefix)
// and/or its own exit code (3: install finished but needs a manual step).
type cliError struct {
	msg  string
	code int
}

func (e *cliError) Error() string { return e.msg }

func (e *cliError) exitCode() int {
	if e.code == 0 {
		return 1
	}
	return e.code
}

// printError writes an error to stderr: plain text, or with --json the same
// object shape as the HTTP transport errors: {"error":{"code","message"}}.
func printError(msg string) {
	if jsonErrors {
		first := msg
		if i := strings.Index(first, "\n"); i >= 0 {
			first = first[:i]
		}
		b, _ := json.Marshal(map[string]interface{}{"error": map[string]string{"code": "ERROR", "message": first}})
		fmt.Fprintln(os.Stderr, string(b))
		return
	}
	fmt.Fprintln(os.Stderr, "Error: "+msg)
}
