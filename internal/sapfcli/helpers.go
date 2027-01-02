// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"github.com/spf13/cobra"
)

// isConnectionCommand checks if a command requires SAP connection
func isConnectionCommand(cmd *cobra.Command) bool {
	// install is deliberately NOT treated as a connection command here --
	// it takes its own --url/--user/--password flags directly (no
	// ~/.sapfever-cli.json system entry required) and builds its own ADT
	// REST client in runInstall, so it must skip resolveSystemID/
	// initSAPConnection (which require a config-file system lookup).
	connectionCommands := map[string]bool{
		"init":    false, // Initialization is local (generates templates)
		"create":  true,  // Create requires SAP connection (deploys to system)
		"update":  true,  // Update requires SAP connection (modifies deployed tools)
		"execute": true,  // Execute requires SAP connection (runs on SAP system)
		"list":    true,  // List connects to SAP to get actual system info (like internal CLI)
		"get":     true,  // Get connects to SAP to show complete tool info
		"delete":  false, // Deleting is local operation
		"import":  true,  // Import checks the deployed class through the handshake
	}

	// Check if this is a sub-command of tool or resource
	parent := cmd.Parent()
	if parent != nil && (parent.Name() == "tool" || parent.Name() == "resource") {
		if requiresConnection, exists := connectionCommands[cmd.Name()]; exists {
			return requiresConnection
		}
	}

	return false
}

// isNoSystemCommand returns true for commands that need neither a system
// config nor a SAP connection: help, docs, version, config management, the
// store client and the top-level install command.
func isNoSystemCommand(cmd *cobra.Command) bool {
	cmdName := cmd.Name()

	// Allow help and documentation commands
	if cmdName == "help" || cmdName == "completion" || cmdName == "version" || cmdName == "docs" ||
		cmdName == "workflows" || cmdName == "zbapi" || cmdName == "troubleshooting" ||
		cmdName == "examples" || cmdName == "mcp" || cmdName == "overview" {
		return true
	}

	// "sapf-cli install" (top-level only) takes every input from its own flags
	// (--url/--user/--password/...) and never touches ~/.sapfever-cli.json or a
	// system entry, so it must run on a machine that has no config file yet
	// (the backend is installed BEFORE a system is configured).
	if cmdName == "install" && cmd.Parent() != nil && cmd.Parent().Parent() == nil {
		return true
	}

	// Allow config management commands (users need to add systems before using the CLI)
	if cmdName == "config" || cmdName == "add-system" || cmdName == "remove-system" ||
		cmdName == "list-systems" || cmdName == "set-default" || cmdName == "show" {
		return true
	}

	// The store client works without a system.
	if cmdName == "store" || cmdName == "auth" || cmdName == "login" || cmdName == "logout" || cmdName == "whoami" {
		return true
	}

	// Subcommands of config, store and store auth
	for parent := cmd.Parent(); parent != nil; parent = parent.Parent() {
		if parent.Name() == "config" || parent.Name() == "auth" || parent.Name() == "store" || parent.Name() == "docs" {
			return true
		}
	}

	return false
}

// isInitCommand reports whether cmd is `tool init` or `resource init`.
func isInitCommand(cmd *cobra.Command) bool {
	p := cmd.Parent()
	return cmd.Name() == "init" && p != nil && (p.Name() == "tool" || p.Name() == "resource")
}
