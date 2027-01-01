// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"encoding/json"
	"fmt"
	"log"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/spf13/cobra"
)

// systemInfoCmd represents the system-info command
var systemInfoCmd = &cobra.Command{
	Use:          "system-info",
	Short:        "Show information about the connected SAP system",
	SilenceUsage: true,
	Long: `Retrieve system information from SAP.

This command shows:
  - System ID (SID) - The 3-character SAP system identifier
  - Client - The SAP client number
  - Client - The SAP client logged on to
  - User information
  - System metadata

Use it to verify that the connection settings in your config point at the
system you expect.

Example:
  sapf-cli system-info
  sapf-cli system-info --system DEV`,
	RunE: func(cmd *cobra.Command, args []string) error {
		// Initialize SAP connection for system info
		if err := initSAPConnection(); err != nil {
			return fmt.Errorf("failed to connect to SAP: %w", err)
		}

		if verbose {
			log.Println("Getting SAP system information")
		}

		// Execute system info using CLI Manager
		systemInfoMap, err := cliManager.GetSystemInfo(types.ClientTypeCustomer)
		if err != nil {
			return fmt.Errorf("system info failed: %w", err)
		}

		jsonBytes, err := json.MarshalIndent(systemInfoMap, "", "  ")
		if err != nil {
			return fmt.Errorf("failed to format system info: %w", err)
		}
		fmt.Println("SAP System Information:")
		fmt.Println(string(jsonBytes))

		if verbose {
			log.Println("System information retrieved successfully")
		}
		return nil
	},
}

func init() {
	// System info command will be added in main.go's init
	// This prevents initialization order issues
}
