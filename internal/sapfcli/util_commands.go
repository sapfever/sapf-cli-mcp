// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"fmt"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/managers"
	"github.com/sapfever/sapf-cli-mcp/internal/version"
	"github.com/spf13/cobra"
)

// addUtilityCommands adds the version and system-info commands.
func addUtilityCommands() {
	versionCmd := &cobra.Command{
		Use:          "version",
		Short:        "Show version information",
		SilenceUsage: true,
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("sapf-cli %s\n", version.Version)
			fmt.Printf("Commit: %s\n", version.Commit)
			fmt.Printf("Build Time: %s\n", version.BuildTime)
			fmt.Printf("Build: %s\n", version.BuildTags())
			fmt.Printf("RFC: %s\n", version.SDKStatus())
		},
	}
	rootCmd.AddCommand(versionCmd, systemInfoCmd)
}

// initMockConnection wires the managers to the fixture connection of mock mode.
func initMockConnection(systemInfo SystemInfo) error {
	if mockSession == nil {
		return fmt.Errorf("mock mode is not initialised")
	}
	sapManager := managers.NewSAPManager(mockSession.Conn)
	conn = mockSession.Conn
	if verbose {
		fmt.Println("Mock mode: answering from bundled synthetic fixtures; no SAP system is contacted")
	}
	return wireManagers(sapManager, systemInfo)
}
