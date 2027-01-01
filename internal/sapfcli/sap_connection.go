// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"fmt"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/managers"
	"github.com/sapfever/sapf-cli-mcp/internal/sap"
)

// initSAPConnection initializes SAP connection and gets infrastructure information
func initSAPConnection() error {
	if configKey == "" || systemID == "" {
		return fmt.Errorf("no system configuration available")
	}

	// Get system info from config using config key
	systemInfo, exists := config.Systems[configKey]
	if !exists {
		return fmt.Errorf("config key '%s' not found in ~/.sapfever-cli.json", configKey)
	}

	if mockMode {
		return initMockConnection(systemInfo)
	}

	transport, err := selectTransport(systemInfo)
	if err != nil {
		return err
	}
	if transport == TransportHTTP {
		return initHTTPConnection(systemInfo)
	}

	// Create connection config
	connConfig := &sap.ConnectionConfig{
		Host:         systemInfo.Host,
		SystemNumber: systemInfo.Sysnr,
		SystemID:     systemInfo.SystemID,
		Client:       clientOf(systemInfo),
		Username:     systemInfo.User,
		Password:     systemInfo.Pass,
		Language:     systemInfo.Lang,
		SAPRouter:    systemInfo.SAProuter,
	}

	// Use CLI Manager to create SAP Manager and connection (following manager chain delegation)
	sapManager, sapConn, infraInfo, err := cliManager.CreateSAPManager(connConfig, verbose, debug)
	if err != nil {
		return fmt.Errorf("failed to connect to SAP: %w", err)
	}

	// Store connection for cleanup
	conn = sapConn

	if err := wireManagers(sapManager, systemInfo); err != nil {
		return err
	}

	// Show infrastructure info in verbose mode
	if verbose && infraInfo != nil {
		logInfrastructureInfo(infraInfo)
	}

	if verbose {
		fmt.Printf("SAP connection established successfully\n")
		fmt.Printf("Using SAP protocol with pagination (debug mode: %v)\n", debug)
	}

	return nil
}

// logInfrastructureInfo formats and displays infrastructure information in verbose mode
func logInfrastructureInfo(info *managers.InfrastructureInfo) {
	if info == nil {
		return
	}

	// Log system constraints
	fmt.Printf("SAP System Constraints:\n")
	fmt.Printf("   Max Input: %d KB, Max Output: %d KB\n",
		info.Constraints.MaxInputKB, info.Constraints.MaxOutputKB)
	fmt.Printf("   Pagination Thresholds: Input %d chars, Output %d chars\n",
		info.Constraints.PagingInputThreshold, info.Constraints.PagingOutputThreshold)
	fmt.Printf("   Cache TTL: %d minutes, Max Parallel: %d calls\n",
		info.Constraints.PagingTTLMinutes, info.Constraints.MaxParallelCalls)

	// Log infrastructure validation status
	fmt.Printf("SAP Infrastructure validation: success\n")
	fmt.Printf("System: %s, Client: %s, Release: %s\n",
		info.SystemInfo.SystemID,
		info.SystemInfo.Client,
		info.SystemInfo.ABAPRelease)

	// Log method status
	if info.MethodStatus != nil {
		fmt.Printf("SAP Method Status:\n")
		fmt.Printf("   INTERNAL_VALIDATE_PROGRAM: %s\n", info.MethodStatus.ValidateProgramStatus)
		fmt.Printf("   INTERNAL_CREATE_PROGRAM: %s\n", info.MethodStatus.CreateProgramStatus)
		fmt.Printf("   INTERNAL_UPDATE_PROGRAM: %s\n", info.MethodStatus.UpdateProgramStatus)
	}
}

// initHTTPConnection opens the HTTP session of a base_url-only system: the
// handshake first (a typed error on failure), then the same identity check
// and manager wiring as RFC.
func initHTTPConnection(systemInfo SystemInfo) error {
	sapManager, sess, infraInfo, err := cliManager.CreateHTTPSAPManager(httpConfigFor(configKey, systemInfo), httpAuthorOptions(), debug)
	if err != nil {
		return err // typed httpconn errors are already the final message
	}
	conn = sess

	if err := wireManagers(sapManager, systemInfo); err != nil {
		return err
	}
	if verbose && infraInfo != nil {
		logInfrastructureInfo(infraInfo)
	}
	if verbose {
		fmt.Printf("SAP connection established over HTTP\n")
	}
	return nil
}

// wireManagers installs the SAP manager into the runtime and CLI managers.
func wireManagers(sapManager managers.SAPManagerInterface, systemInfo SystemInfo) error {
	// Update runtime manager with the SAP Manager
	runtimeManager = managers.NewRuntimeManager(templateManager, "", sapManager)

	// Update CLI Manager with the complete manager chain
	cliManagerConfig := &managers.CLIConfig{
		DefaultSystem: systemID,
		Systems:       make(map[string]managers.SAPSystem),
	}

	// Add current system to config
	cliManagerConfig.Systems[systemID] = managers.SAPSystem{
		Host:     systemInfo.Host,
		Sysnr:    systemInfo.Sysnr,
		SystemID: systemInfo.SystemID,
		User:     systemInfo.User,
		Pass:     systemInfo.Pass,
		Lang:     systemInfo.Lang,
		Client:   clientOf(systemInfo),
	}

	cliManager = managers.NewCLIManager(templateManager, runtimeManager, sapManager, cliManagerConfig)
	return nil
}
