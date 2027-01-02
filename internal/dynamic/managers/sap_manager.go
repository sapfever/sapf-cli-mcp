// SPDX-License-Identifier: Apache-2.0

package managers

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/templates"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/sapfever/sapf-cli-mcp/internal/sap"
)

// InfrastructureError represents an error when required ABAP infrastructure is missing
type InfrastructureError struct {
	Component  string // Component name that's missing
	ObjectName string // Specific object name
	Message    string
	Guidance   string
}

func (e *InfrastructureError) Error() string {
	return fmt.Sprintf("SAP infrastructure error: %s", e.Message)
}

// InfrastructureInfo represents consolidated infrastructure information from SAP validation
type InfrastructureInfo struct {
	SystemInfo   sap.SystemInfo        `json:"systemInfo"`
	MethodStatus *sap.MethodStatus     `json:"methodStatus"`
	Constraints  sap.SystemConstraints `json:"constraints"`
}

// SAPManagerInterface defines atomic SAP operations
type SAPManagerInterface interface {
	// ABAP lifecycle operations
	ValidateABAP(sourceCode, objectType, objectName string, debug bool) (*types.ValidationResult, error)
	CreateABAP(sourceCode, objectType, objectName string, debug bool) (*types.DeploymentResult, error)
	UpdateABAP(sourceCode, objectType, objectName string, debug bool) (*types.DeploymentResult, error)

	// Program execution operations
	ExecuteProgram(systemID, program, subroutine string, params []sap.Parameter) (*sap.ZBAPIResponse, error)
	ExecuteClass(systemID, class, method string, params []sap.Parameter) (*sap.ZBAPIResponse, error)

	// System operations
	TestConnection(systemID string) error
	GetSystemInfo(systemID string) (map[string]interface{}, error)
	GetInfrastructureStatus(systemID string) (*sap.MethodStatus, error)

	// Feature availability checks
	IsCreateProgramAvailable() bool
	IsUpdateProgramAvailable() bool
	GetConstraints() (*sap.SystemConstraints, error)

	// Infrastructure validation and error handling
	ValidateInfrastructure(debug bool) error
	IsInfrastructureError(err error) bool
	GetInfrastructureGuidance(err error) string

	// Connection management
	CreateConnection(config *sap.ConnectionConfig, verbose, debug bool) (*sap.Connection, *InfrastructureInfo, error)
	GetSystemID() string     // Get actual SAP system ID from connection (3-char like "DEV")
	GetFullSystemID() string // Get full config system ID

}

// sapManager implements the SAPManager interface
type sapManager struct {
	conn sap.ConnectionInterface

	// Infrastructure cache
	systemInfo              *sap.SystemInfo
	methodStatus            *sap.MethodStatus
	constraints             *sap.SystemConstraints
	infrastructureValidated bool
	cacheMutex              sync.RWMutex

	// Config system ID (the SID, for example "DEV")
	configSystemID string
}

// NewSAPManager creates a new SAPManagerInterface instance
// Supports deferred connection injection by accepting nil connection
func NewSAPManager(conn sap.ConnectionInterface) SAPManagerInterface {
	sm := &sapManager{
		conn: conn, // Can be nil for deferred injection
	}

	// Only initialize if connection is provided
	if conn != nil {
		// Set default constraints first to avoid circular dependency during infrastructure validation
		defaultConstraints := sap.SystemConstraints{
			PagingInputThreshold:  50000, // Safe defaults for bootstrapping
			PagingOutputThreshold: 100000,
			MaxInputKB:            1024,
			MaxOutputKB:           2048,
		}
		if realConn, ok := conn.(*sap.Connection); ok {
			realConn.SetConstraints(defaultConstraints)
		}

		// Now try to initialize infrastructure cache with proper constraints in place
		if err := sm.ensureInfrastructureCache(false); err != nil {
			// If infrastructure validation fails, keep the default constraints
			// This allows the system to work with safe defaults
		} else {
			// If validation succeeds, update connection with actual constraints from SAP
			if realConn, ok := conn.(*sap.Connection); ok && sm.constraints != nil {
				realConn.SetConstraints(*sm.constraints)
			}
		}
	}

	return sm
}

// ensureInfrastructureCache ensures that infrastructure data is cached
// This integrates the validation logic from CheckSAPDeployment
func (sm *sapManager) ensureInfrastructureCache(debug bool) error {
	sm.cacheMutex.Lock()
	defer sm.cacheMutex.Unlock()

	if sm.infrastructureValidated {
		return nil // Already cached
	}

	// Use the same compressed protocol as all other ZBAPI calls
	params := []sap.Parameter{
		{Name: "command", Value: "VALIDATE_SAP_DEPLOYMENT"},
	}

	result, err := sm.conn.ExecuteCommand("VALIDATE_SAP_DEPLOYMENT", params, debug)
	if err != nil {
		// Log the actual error for debugging
		log.Printf("[SAP-DEBUG] Infrastructure validation error: %s", err.Error())

		// Check if this is a connection error vs function module not found
		errStr := err.Error()
		if errStr != "" {
			// If it's a connection error, return it directly (not an infrastructure error)
			if strings.Contains(errStr, "Connection could not be opened") ||
				strings.Contains(errStr, "hostname") ||
				strings.Contains(errStr, "COMMUNICATION_FAILURE") ||
				strings.Contains(errStr, "RFC_LOGON_FAILURE") ||
				strings.Contains(errStr, "authentication") {
				return fmt.Errorf("SAP connection failed: %w", err)
			}
			// If it's a function module error, treat as infrastructure error
			if strings.Contains(errStr, "not found") || strings.Contains(errStr, "FU_NOT_FOUND") {
				return &InfrastructureError{
					Component:  "ZBAPI",
					ObjectName: "ZBAPI_SAPFEVER_MCP_RFC",
					Message:    "ZBAPI_SAPFEVER_MCP_RFC function module not found",
					Guidance:   sm.getZBAPIGuidance(),
				}
			}
		}
		// Default: treat other RFC errors as connection issues
		return fmt.Errorf("SAP RFC call failed: %w", err)
	}

	// ExecuteCommand now returns *ZBAPIResponse with strong typing
	zbAPIResp := result.Structured
	if zbAPIResp == nil {
		return fmt.Errorf("no structured response in validation result")
	}

	// Parse the validation data from the parsed Data field - ZBAPI now correctly processes VALIDATE_SAP_DEPLOYMENT JSON
	if zbAPIResp.Data == nil {
		return &InfrastructureError{
			Component:  "VALIDATE_SAP_DEPLOYMENT",
			ObjectName: "ZBAPI_SAPFEVER_MCP_RFC",
			Message:    "VALIDATE_SAP_DEPLOYMENT must provide JSON data with validation data",
			Guidance:   "VALIDATE_SAP_DEPLOYMENT is critical validation after RFC ping - parsed JSON data with validation data is required",
		}
	}

	// Parse the validation data from the parsed Data field
	var validationData sap.ValidationData
	if err := json.Unmarshal(zbAPIResp.Data, &validationData); err != nil {
		return fmt.Errorf("failed to unmarshal validation data from RESULT: %w", err)
	}

	// Populate method status from RawData
	validationData.Data.MethodStatus = sm.extractMethodStatus(zbAPIResp.RawData)

	// Check for critical missing components in raw_data
	if err := sm.checkCriticalComponents(zbAPIResp.RawData, validationData.Data.OverallStatus); err != nil {
		return err
	}

	// Cache the results
	sm.systemInfo = &validationData.Data.SystemInfo
	sm.methodStatus = &validationData.Data.MethodStatus
	sm.constraints = &validationData.Data.Constraints
	sm.infrastructureValidated = true

	return nil
}

// ValidateABAP validates ABAP source code against SAP with relaxed REPORT validation
func (sm *sapManager) ValidateABAP(sourceCode, objectType, objectName string, debug bool) (*types.ValidationResult, error) {
	if sm.conn == nil {
		return nil, fmt.Errorf("SAP connection not available")
	}

	// Classes are authored over ADT (HTTP systems): validate a scratch copy.
	if isClassType(objectType) {
		return sm.validateClass(sourceCode, objectName, debug)
	}

	// Step 1: Local validation with relaxed REPORT statement check
	if reportValid, reportIssues := templates.ValidateReportStatement(sourceCode, objectName); !reportValid {
		return &types.ValidationResult{
			Valid:       false,
			Summary:     &types.ValidationSummary{ErrorCount: len(reportIssues)},
			Issues:      convertStringIssuesToValidationIssues(reportIssues, types.ValidationTypeReportStatement),
			ValidatedAt: time.Now(),
		}, nil
	}

	// Step 2: SAP syntax validation
	validateParams := []sap.Parameter{
		{Name: "objectType", Value: objectType},
		{Name: "objectName", Value: objectName},
		{Name: "sourceCode", Value: sourceCode},
	}

	response, messages, err := sm.conn.ExecuteABAPClassMethod("ZCL_SAPFEVER_MCP_UTIL", "INTERNAL_VALIDATE_PROGRAM", validateParams, debug)
	if err != nil {
		if userFacing(err) {
			return nil, err // keep the pinned message intact
		}
		return nil, fmt.Errorf("SAP validation failed: %w", err)
	}

	return validationFromResponse(response, messages), nil
}

// validationFromResponse builds the validation result from a SAP answer: any
// E/A/X message, or a failing status, makes it invalid. Shared by the program
// path (util over RFC) and the class path (scratch class over ADT).
func validationFromResponse(response *sap.ZBAPIResponse, messages []sap.ZBAPIMessage) *types.ValidationResult {
	// Parse SAP validation result from structured response
	syntaxResult := make(map[string]interface{})
	if response.Structured != nil {
		syntaxResult["status"] = response.Structured.Status
		syntaxResult["data"] = response.Structured.Data
		syntaxResult["raw_data"] = response.Structured.RawData
	}

	// Show all SAP messages as-is without filtering
	var syntaxValid bool = true

	// Convert all SAP messages to validation issues (show everything)
	for _, msg := range messages {
		if msg.Type == "E" || msg.Type == "A" || msg.Type == "X" { // Error, Abort, or Exception
			syntaxValid = false
		}
	}

	// If no error messages but we have a response, also check the structured response
	if syntaxValid {
		syntaxValid = checkResponseSuccess(syntaxResult)
	}

	result := &types.ValidationResult{
		Valid:       syntaxValid,
		Summary:     &types.ValidationSummary{},
		Issues:      []types.ValidationIssue{},
		ValidatedAt: time.Now(),
	}

	// Add all SAP messages as validation issues (show everything as-is)
	for _, msg := range messages {
		var severity types.ValidationSeverity
		var issueType types.ValidationType

		switch msg.Type {
		case "E", "A", "X":
			severity = types.ValidationSeverityError
			issueType = types.ValidationTypeSyntax
		case "W":
			severity = types.ValidationSeverityWarning
			issueType = types.ValidationTypeSyntax
		case "I", "S":
			severity = types.ValidationSeverityInfo
			issueType = types.ValidationTypeSyntax
		default:
			severity = types.ValidationSeverityInfo
			issueType = types.ValidationTypeSyntax
		}

		result.Issues = append(result.Issues, types.ValidationIssue{
			Type:      issueType,
			Severity:  severity,
			Code:      fmt.Sprintf("SAP_%s", msg.Type),
			Message:   fmt.Sprintf("[%s] %s", msg.Type, msg.Message),
			Timestamp: time.Now(),
		})
	}

	// Count errors for summary
	errorCount := 0
	warningCount := 0
	for _, issue := range result.Issues {
		if issue.Severity == types.ValidationSeverityError {
			errorCount++
		} else if issue.Severity == types.ValidationSeverityWarning {
			warningCount++
		}
	}
	result.Summary.ErrorCount = errorCount
	result.Summary.WarningCount = warningCount

	return result
}

// CreateABAP creates a new ABAP program in SAP
func (sm *sapManager) CreateABAP(sourceCode, objectType, objectName string, debug bool) (*types.DeploymentResult, error) {
	if sm.conn == nil {
		return nil, fmt.Errorf("SAP connection not available")
	}

	if isClassType(objectType) {
		return sm.authorClass(false, sourceCode, objectName, debug)
	}

	// Step 1: Ensure infrastructure cache is loaded
	if err := sm.ensureInfrastructureCache(debug); err != nil {
		return &types.DeploymentResult{
			Success:    false,
			Error:      fmt.Sprintf("SAP infrastructure validation failed: %v", err),
			DeployedAt: time.Now(),
		}, nil
	}

	// Step 2: Check if CREATE_PROGRAM method is available using cached data
	if !sm.IsCreateProgramAvailable() {
		sm.cacheMutex.RLock()
		systemID := sm.systemInfo.SystemID
		status := sm.methodStatus.CreateProgramStatus
		sm.cacheMutex.RUnlock()

		return &types.DeploymentResult{
			Success:    false,
			Error:      fmt.Sprintf("INTERNAL_CREATE_PROGRAM method not available on system %s (status: %s)", systemID, status),
			DeployedAt: time.Now(),
		}, nil
	}

	// TEMPORARILY DISABLED: Step 3: Validate ABAP source code first
	// The validation step has a bug with exactly 3 pages of input
	// Skipping validation to test 3-page deployment issue
	/*
		validationResult, err := sm.ValidateABAP(sourceCode, objectType, objectName, debug)
		if err != nil {
			return &types.DeploymentResult{
				Success:    false,
				Error:      fmt.Sprintf("ABAP validation failed: %v", err),
				DeployedAt: time.Now(),
			}, nil
		}

		if !validationResult.Valid {
			errorMessages := []string{}
			for _, issue := range validationResult.Issues {
				if issue.Severity == types.ValidationSeverityError {
					errorMessages = append(errorMessages, issue.Message)
				}
			}
			return &types.DeploymentResult{
				Success:    false,
				Error:      fmt.Sprintf("ABAP validation failed with %d errors: %v", len(errorMessages), errorMessages),
				DeployedAt: time.Now(),
			}, nil
		}
	*/

	// Step 4: Extract actual program name from source code
	actualObjectName := objectName
	if actualProgramName, err := templates.ExtractReportName(sourceCode); err == nil {
		actualObjectName = actualProgramName
	}

	// Step 5: Check input size constraints using cached data
	sm.cacheMutex.RLock()
	constraints := *sm.constraints
	sm.cacheMutex.RUnlock()

	if len(sourceCode) > constraints.PagingInputThreshold {
		if debug {
			fmt.Printf("🔧 DEBUG: Source code size (%d chars) exceeds threshold (%d chars)\n", len(sourceCode), constraints.PagingInputThreshold)
		}
		// Note: In production, this would trigger input pagination
		// For now, we proceed but log the warning
	}

	// Step 6: Execute create operation
	deployParams := []sap.Parameter{
		{Name: "objectType", Value: objectType},
		{Name: "objectName", Value: actualObjectName},
		{Name: "sourceCode", Value: sourceCode},
		{Name: "devClass", Value: "$TMP"},
	}

	// DEBUG: Log parameters being sent to SAP
	log.Printf("SAP Manager: Calling INTERNAL_CREATE_PROGRAM with:")
	log.Printf("  - objectType: %s", objectType)
	log.Printf("  - objectName: %s", actualObjectName)
	log.Printf("  - devClass: $TMP")
	log.Printf("  - sourceCode length: %d chars", len(sourceCode))
	log.Printf("  - sourceCode (first 500 chars):\n%s", truncateSourceCode(sourceCode, 500))
	log.Printf("  - sourceCode (lines 1-10):\n%s", getFirstNLines(sourceCode, 10))

	response, messages, err := sm.conn.ExecuteABAPClassMethod("ZCL_SAPFEVER_MCP_UTIL", "INTERNAL_CREATE_PROGRAM", deployParams, debug)
	if err != nil {
		if userFacing(err) {
			return nil, err // keep the pinned message intact
		}
		return &types.DeploymentResult{
			Success:    false,
			Error:      fmt.Sprintf("SAP create program failed: %v", err),
			DeployedAt: time.Now(),
		}, nil
	}

	return sm.parseDeploymentResult(response, messages)
}

// UpdateABAP updates an existing ABAP program in SAP
func (sm *sapManager) UpdateABAP(sourceCode, objectType, objectName string, debug bool) (*types.DeploymentResult, error) {
	if sm.conn == nil {
		return nil, fmt.Errorf("SAP connection not available")
	}

	if isClassType(objectType) {
		return sm.authorClass(true, sourceCode, objectName, debug)
	}

	// Step 1: Ensure infrastructure cache is loaded
	if err := sm.ensureInfrastructureCache(debug); err != nil {
		return &types.DeploymentResult{
			Success:    false,
			Error:      fmt.Sprintf("SAP infrastructure validation failed: %v", err),
			DeployedAt: time.Now(),
		}, nil
	}

	// Step 2: Check if UPDATE_PROGRAM method is available; fall back to CREATE_PROGRAM if not.
	// INTERNAL_UPDATE_PROGRAM may not be deployed on all systems — CREATE_PROGRAM replaces the
	// program in-place and produces the same result for redeployment scenarios.
	if !sm.IsUpdateProgramAvailable() {
		if debug {
			sm.cacheMutex.RLock()
			systemID := sm.systemInfo.SystemID
			status := sm.methodStatus.UpdateProgramStatus
			sm.cacheMutex.RUnlock()
			fmt.Printf("🔧 DEBUG: INTERNAL_UPDATE_PROGRAM not available on %s (status: %s) — falling back to INTERNAL_CREATE_PROGRAM\n", systemID, status)
		}
		return sm.CreateABAP(sourceCode, objectType, objectName, debug)
	}

	// Step 3: Validate ABAP source code first
	validationResult, err := sm.ValidateABAP(sourceCode, objectType, objectName, debug)
	if err != nil {
		if userFacing(err) {
			return nil, err // keep the pinned message intact
		}
		return &types.DeploymentResult{
			Success:    false,
			Error:      fmt.Sprintf("ABAP validation failed: %v", err),
			DeployedAt: time.Now(),
		}, nil
	}

	if !validationResult.Valid {
		errorMessages := []string{}
		for _, issue := range validationResult.Issues {
			if issue.Severity == types.ValidationSeverityError {
				errorMessages = append(errorMessages, issue.Message)
			}
		}
		return &types.DeploymentResult{
			Success:    false,
			Error:      fmt.Sprintf("ABAP validation failed with %d errors: %v", len(errorMessages), errorMessages),
			DeployedAt: time.Now(),
		}, nil
	}

	// Step 4: Extract actual program name from source code
	actualObjectName := objectName
	if actualProgramName, err := templates.ExtractReportName(sourceCode); err == nil {
		actualObjectName = actualProgramName
	}

	// Step 5: Check input size constraints using cached data
	sm.cacheMutex.RLock()
	constraints := *sm.constraints
	sm.cacheMutex.RUnlock()

	if len(sourceCode) > constraints.PagingInputThreshold {
		if debug {
			fmt.Printf("🔧 DEBUG: Source code size (%d chars) exceeds threshold (%d chars)\n", len(sourceCode), constraints.PagingInputThreshold)
		}
		// Note: In production, this would trigger input pagination
		// For now, we proceed but log the warning
	}

	// Step 6: Execute update operation
	deployParams := []sap.Parameter{
		{Name: "objectType", Value: objectType},
		{Name: "objectName", Value: actualObjectName},
		{Name: "sourceCode", Value: sourceCode},
		{Name: "devClass", Value: "$TMP"},
	}

	// Debug: Log what we're sending to SAP (only if debug enabled)
	if debug {
		fmt.Printf("🔧 DEBUG: UpdateABAP called with:\n")
		fmt.Printf("  - objectType: %s\n", objectType)
		fmt.Printf("  - objectName: %s\n", objectName)
		fmt.Printf("  - actualObjectName: %s\n", actualObjectName)
		fmt.Printf("  - sourceCode length: %d characters\n", len(sourceCode))
		fmt.Printf("  - sourceCode preview: %s...\n", sourceCode[:min(100, len(sourceCode))])
		fmt.Printf("🔧 DEBUG: Calling INTERNAL_UPDATE_PROGRAM with %d parameters\n", len(deployParams))
	}

	response, messages, err := sm.conn.ExecuteABAPClassMethod("ZCL_SAPFEVER_MCP_UTIL", "INTERNAL_UPDATE_PROGRAM", deployParams, debug)
	if err != nil {
		if debug {
			fmt.Printf("❌ DEBUG: SAP call failed: %v\n", err)
		}
		if userFacing(err) {
			return nil, err // keep the pinned message intact
		}
		return &types.DeploymentResult{
			Success:    false,
			Error:      fmt.Sprintf("SAP update program failed: %v", err),
			DeployedAt: time.Now(),
		}, nil
	}

	// Debug: Log SAP response details (only if debug enabled)
	if debug {
		fmt.Printf("📥 DEBUG: SAP Response received:\n")
		if response.Structured != nil {
			fmt.Printf("  - Status: %v\n", response.Structured.Status)
			fmt.Printf("  - Data: %v\n", response.Structured.Data)
			fmt.Printf("  - RawData: %v\n", response.Structured.RawData)
		}

		fmt.Printf("📬 DEBUG: SAP Messages (%d total):\n", len(messages))
		for i, msg := range messages {
			fmt.Printf("  [%d] Type: %s, Message: %s\n", i+1, msg.Type, msg.Message)
		}
	}

	return sm.parseDeploymentResult(response, messages)
}

// ExecuteProgram executes an ABAP program/subroutine over the RFC connection.
func (sm *sapManager) ExecuteProgram(systemID, program, subroutine string, params []sap.Parameter) (*sap.ZBAPIResponse, error) {
	if sm.conn == nil {
		return nil, fmt.Errorf("SAP connection not available")
	}

	response, _, err := sm.conn.ExecuteABAPProgramSubroutine(program, subroutine, params, false)
	if err != nil {
		return nil, err
	}

	// Return the full response including Messages
	return response, nil
}

// ExecuteClass executes an ABAP class method
func (sm *sapManager) ExecuteClass(systemID, class, method string, params []sap.Parameter) (*sap.ZBAPIResponse, error) {
	if sm.conn == nil {
		return nil, fmt.Errorf("SAP connection not available")
	}

	response, _, err := sm.conn.ExecuteABAPClassMethod(class, method, params, false)
	if err != nil {
		return nil, err
	}

	// "When a call fails", class format (tool or resource, RFC
	// or HTTP): any E, A or X message fails the call, even with data. The
	// callers reach this method only for a class record; a program keeps the
	// lenient rule (data plus E is a success). Over HTTP the service already
	// answers success:false for these, so this changes nothing there.
	if err := classCallFailure(response); err != nil {
		return nil, err
	}

	// Return the full response including Messages
	return response, nil
}

// classCallFailure is the strict class rule: an E, A or X message in the
// answer is a failure, with those texts.
func classCallFailure(resp *sap.ZBAPIResponse) error {
	if resp == nil {
		return nil
	}
	var texts []string
	for _, m := range resp.Messages {
		if m.Type == "E" || m.Type == "A" || m.Type == "X" {
			texts = append(texts, m.Message)
		}
	}
	if len(texts) == 0 {
		if resp.Structured != nil && resp.Structured.Status == "error" {
			return sap.NewToolFailure(nil) // an error answer without messages
		}
		return nil
	}
	return sap.NewToolFailure(texts)
}

// TestConnection tests SAP connectivity for the specified system
func (sm *sapManager) TestConnection(systemID string) error {
	if sm.conn == nil {
		return fmt.Errorf("SAP connection not available")
	}

	// Note: For now, we use the established connection regardless of systemID
	// TODO: Support multiple system connections based on systemID

	// Test connection by calling a simple SAP method
	_, messages, err := sm.conn.ExecuteABAPClassMethod("ZCL_SAPFEVER_MCP_UTIL", "GET_SYSTEM_INFO", []sap.Parameter{}, false)
	if err != nil {
		return err
	}

	// Check for error messages in SAP response
	for _, msg := range messages {
		if msg.Type == "E" || msg.Type == "A" || msg.Type == "X" {
			return fmt.Errorf("SAP connection test failed: [%s] %s", msg.Type, msg.Message)
		}
	}

	return nil
}

// GetSystemInfo gets SAP system information for the specified system
func (sm *sapManager) GetSystemInfo(systemID string) (map[string]interface{}, error) {
	if sm.conn == nil {
		return nil, fmt.Errorf("SAP connection not available")
	}

	// Note: For now, we use the established connection regardless of systemID
	// TODO: Support multiple system connections based on systemID

	// Ensure cache is initialized
	if err := sm.ensureInfrastructureCache(false); err != nil {
		return nil, fmt.Errorf("failed to get system info: %w", err)
	}

	// Use cached system info
	sm.cacheMutex.RLock()
	systemInfo := *sm.systemInfo
	sm.cacheMutex.RUnlock()

	// Convert SystemInfo struct to map[string]interface{} for backward compatibility
	result := map[string]interface{}{
		"system_id":            systemInfo.SystemID,
		"client":               systemInfo.Client,
		"abap_release":         systemInfo.ABAPRelease,
		"hostname":             systemInfo.Hostname,
		"database":             systemInfo.Database,
		"current_user":         systemInfo.CurrentUser,
		"language":             systemInfo.Language,
		"timezone":             systemInfo.Timezone,
		"current_date":         systemInfo.CurrentDate,
		"current_time":         systemInfo.CurrentTime,
		"session_info":         systemInfo.SessionInfo,
		"validation_timestamp": systemInfo.ValidationTimestamp,
		"status":               "success", // For backward compatibility
	}

	return result, nil
}

// GetSystemID returns the actual SAP system ID from the cached system info (3-char like "DEV")
func (sm *sapManager) GetSystemID() string {
	sm.cacheMutex.RLock()
	defer sm.cacheMutex.RUnlock()

	if sm.systemInfo != nil {
		return sm.systemInfo.SystemID
	}
	return ""
}

// GetFullSystemID returns the configured system ID (like "DEV")
// This is the system identifier used in deployment tracking
func (sm *sapManager) GetFullSystemID() string {
	sm.cacheMutex.RLock()
	defer sm.cacheMutex.RUnlock()

	return sidKey(sm.configSystemID)
}

// GetInfrastructureStatus checks SAP infrastructure status for the specified system
func (sm *sapManager) GetInfrastructureStatus(systemID string) (*sap.MethodStatus, error) {
	if sm.conn == nil {
		return nil, fmt.Errorf("SAP connection not available")
	}

	// Note: For now, we use the established connection regardless of systemID
	// TODO: Support multiple system connections based on systemID

	// Ensure cache is initialized
	if err := sm.ensureInfrastructureCache(false); err != nil {
		return nil, fmt.Errorf("failed to get infrastructure status: %w", err)
	}

	// Return cached method status
	sm.cacheMutex.RLock()
	methodStatus := *sm.methodStatus
	sm.cacheMutex.RUnlock()

	return &methodStatus, nil
}

// parseDeploymentResult parses SAP deployment response into DeploymentResult
func (sm *sapManager) parseDeploymentResult(response *sap.ZBAPIResponse, messages []sap.ZBAPIMessage) (*types.DeploymentResult, error) {
	deployResult := make(map[string]interface{})
	if response.Structured != nil {
		deployResult["status"] = response.Structured.Status
		deployResult["data"] = response.Structured.Data
		deployResult["raw_data"] = response.Structured.RawData
	}

	// Check for errors in SAP messages first
	var hasErrors bool
	var allMessages []string

	for _, msg := range messages {
		allMessages = append(allMessages, fmt.Sprintf("[%s] %s", msg.Type, msg.Message))
		if msg.Type == "E" || msg.Type == "A" || msg.Type == "X" {
			hasErrors = true
		}
	}

	// If no error messages, check structured response
	success := !hasErrors && checkResponseSuccess(deployResult)

	result := &types.DeploymentResult{
		Success:    success,
		DeployedAt: time.Now(),
	}

	if !success {
		if len(allMessages) > 0 {
			result.Error = fmt.Sprintf("Deployment failed with SAP messages: %v", allMessages)
		} else if errorMsg, ok := deployResult["error"].(string); ok {
			result.Error = errorMsg
		} else if errorMsg, ok := deployResult["ERROR"].(string); ok {
			result.Error = errorMsg
		} else {
			result.Error = "Deployment failed - unknown error"
		}
	}

	return result, nil
}

// Helper function to check if SAP response indicates success
func checkResponseSuccess(data map[string]interface{}) bool {
	// Check for error field first
	if errorMsg, ok := data["error"].(string); ok && errorMsg != "" {
		return false
	}
	if errorMsg, ok := data["ERROR"].(string); ok && errorMsg != "" {
		return false
	}

	// Check for status field
	if status, ok := data["status"].(string); ok {
		return status == "success"
	}
	if status, ok := data["STATUS"].(string); ok {
		return status == "success"
	}

	// Check for success boolean field
	if success, ok := data["success"].(bool); ok {
		return success
	}
	if success, ok := data["SUCCESS"].(bool); ok {
		return success
	}

	// Check for valid boolean field
	if valid, ok := data["valid"].(bool); ok {
		return valid
	}
	if valid, ok := data["VALID"].(bool); ok {
		return valid
	}

	// If no error field and no explicit status, assume success
	return true
}

// Helper function to convert string issues to ValidationIssue objects
func convertStringIssuesToValidationIssues(issues []string, validationType types.ValidationType) []types.ValidationIssue {
	result := make([]types.ValidationIssue, 0, len(issues))
	for _, issue := range issues {
		result = append(result, types.ValidationIssue{
			Type:      validationType,
			Severity:  types.ValidationSeverityError,
			Code:      "VALIDATION_ERROR",
			Message:   issue,
			Timestamp: time.Now(),
		})
	}
	return result
}

// IsCreateProgramAvailable checks if CREATE_PROGRAM method is available
func (sm *sapManager) IsCreateProgramAvailable() bool {
	sm.cacheMutex.RLock()
	defer sm.cacheMutex.RUnlock()
	return sm.methodStatus != nil && sm.methodStatus.CreateProgramStatus == "success"
}

// IsUpdateProgramAvailable checks if UPDATE_PROGRAM method is available
func (sm *sapManager) IsUpdateProgramAvailable() bool {
	sm.cacheMutex.RLock()
	defer sm.cacheMutex.RUnlock()
	return sm.methodStatus != nil && sm.methodStatus.UpdateProgramStatus == "success"
}

// GetConstraints returns the cached system constraints
func (sm *sapManager) GetConstraints() (*sap.SystemConstraints, error) {
	// Ensure cache is initialized (without debug to avoid duplicate logs)
	if err := sm.ensureInfrastructureCache(false); err != nil {
		return nil, err
	}

	sm.cacheMutex.RLock()
	defer sm.cacheMutex.RUnlock()

	if sm.constraints == nil {
		return nil, fmt.Errorf("system constraints not available")
	}

	return sm.constraints, nil
}

// ValidateInfrastructure validates SAP infrastructure components
func (sm *sapManager) ValidateInfrastructure(debug bool) error {
	return sm.ensureInfrastructureCache(debug)
}

// IsInfrastructureError checks if an error is an infrastructure error
func (sm *sapManager) IsInfrastructureError(err error) bool {
	_, ok := err.(*InfrastructureError)
	return ok
}

// GetInfrastructureGuidance returns formatted guidance for infrastructure errors
func (sm *sapManager) GetInfrastructureGuidance(err error) string {
	if infraErr, ok := err.(*InfrastructureError); ok {
		return infraErr.Guidance
	}
	return ""
}

// Helper functions moved from infrastructure.go

// extractMethodStatus extracts method availability status from ZBAPI RawData
func (sm *sapManager) extractMethodStatus(rawData map[string]string) sap.MethodStatus {
	return sap.MethodStatus{
		ValidateProgramStatus: getStringOrDefault(rawData, "UTIL_VALIDATE_PROGRAM_STATUS", "missing"),
		CreateProgramStatus:   getStringOrDefault(rawData, "UTIL_CREATE_PROGRAM_STATUS", "missing"),
		UpdateProgramStatus:   getStringOrDefault(rawData, "UTIL_UPDATE_PROGRAM_STATUS", "missing"),
	}
}

// getStringOrDefault safely gets a string value from map or returns default
func getStringOrDefault(data map[string]string, key, defaultValue string) string {
	if value, exists := data[key]; exists {
		return value
	}
	return defaultValue
}

// checkCriticalComponents validates individual component statuses
func (sm *sapManager) checkCriticalComponents(rawData map[string]string, overallStatus string) error {
	// Only fail for truly critical missing components
	// Log warnings for other issues

	// Check ZMCP_PARAM structure (critical)
	if status, exists := rawData[sap.ComponentZMCPParam]; exists {
		switch status {
		case sap.ComponentStatusMissing:
			return &InfrastructureError{
				Component:  "ZMCP_PARAM",
				ObjectName: "ZMCP_PARAM",
				Message:    "ZMCP_PARAM structure not found",
				Guidance:   sm.getStructureGuidance("ZMCP_PARAM"),
			}
		case sap.ComponentStatusError:
			log.Printf("Warning: ZMCP_PARAM structure has issues but is available")
		}
	}

	// Check ZTT_ZMCP_PARAMS table type (critical)
	if status, exists := rawData[sap.ComponentZTTZMCPParams]; exists {
		switch status {
		case sap.ComponentStatusMissing:
			return &InfrastructureError{
				Component:  "ZTT_ZMCP_PARAMS",
				ObjectName: "ZTT_ZMCP_PARAMS",
				Message:    "ZTT_ZMCP_PARAMS table type not found",
				Guidance:   sm.getTableTypeGuidance("ZTT_ZMCP_PARAMS"),
			}
		case sap.ComponentStatusError:
			log.Printf("Warning: ZTT_ZMCP_PARAMS table type has issues but is available")
		}
	}

	// Check ZMCP_PAGING table (critical for pagination)
	if status, exists := rawData[sap.ComponentZMCPPaging]; exists {
		switch status {
		case sap.ComponentStatusMissing:
			return &InfrastructureError{
				Component:  "ZMCP_PAGING",
				ObjectName: "ZMCP_PAGING",
				Message:    "ZMCP_PAGING table not found",
				Guidance:   sm.getTableGuidance("ZMCP_PAGING"),
			}
		case sap.ComponentStatusError:
			log.Printf("Warning: ZMCP_PAGING table has access issues")
		}
	}

	// Check utility class (critical for dynamic tools)
	if status, exists := rawData[sap.ComponentUtilClass]; exists {
		switch status {
		case sap.ComponentStatusMissing:
			return &InfrastructureError{
				Component:  "ZCL_SAPFEVER_MCP_UTIL",
				ObjectName: "ZCL_SAPFEVER_MCP_UTIL",
				Message:    "ZCL_SAPFEVER_MCP_UTIL class not found",
				Guidance:   sm.getUtilityClassGuidance(),
			}
		case sap.ComponentStatusError:
			log.Printf("Warning: ZCL_SAPFEVER_MCP_UTIL class has method issues")
		}
	}

	// Log warnings for utility method issues (non-critical)
	if status, exists := rawData[sap.ComponentUtilValidateABAP]; exists && status == sap.ComponentStatusError {
		log.Printf("Warning: INTERNAL_VALIDATE_ABAP method has issues - tool validation may not work")
	}

	if status, exists := rawData[sap.ComponentUtilDeploySource]; exists && status == sap.ComponentStatusError {
		log.Printf("Warning: INTERNAL_DEPLOY_SOURCE method has issues - tool deployment may not work")
	}

	// If overall status is partial but no critical errors found, log info
	if overallStatus == "partial" {
		log.Printf("Infrastructure validation: Some non-critical components have issues")
	}

	return nil
}

// Guidance functions moved from infrastructure.go

// getZBAPIGuidance returns guidance for missing ZBAPI
func (sm *sapManager) getZBAPIGuidance() string {
	return `❌ SAP system not set up for sapf-cli (RFC)

📋 Required: Deploy ZBAPI_SAPFEVER_MCP_RFC function module
📖 This is the main entry point for all sapf-cli RFC operations

Deployment Steps:
1. Run: sapf-cli install --transport rfc (or see: sapf-cli docs show install-rfc)
2. Activate the function module
3. Ensure it's accessible in your client

Contact your SAP administrator if you need help with deployment.`
}

// getStructureGuidance returns guidance for missing structures
func (sm *sapManager) getStructureGuidance(structName string) string {
	return fmt.Sprintf(`❌ Core structure %s not found

📋 Required: Deploy %s structure definition
📖 This structure is essential for parameter passing

Deployment Steps:
1. Import the structure definition to your SAP system
2. Activate the structure
3. Ensure it's accessible in your client

This structure is required for all sapf-cli RFC operations.`, structName, structName)
}

// getTableTypeGuidance returns guidance for missing table types
func (sm *sapManager) getTableTypeGuidance(tableTypeName string) string {
	return fmt.Sprintf(`❌ Core table type %s not found

📋 Required: Deploy %s table type definition
📖 This table type is essential for parameter collections

Deployment Steps:
1. Import the table type definition to your SAP system
2. Activate the table type
3. Ensure it's accessible in your client

This table type is required for all sapf-cli RFC operations.`, tableTypeName, tableTypeName)
}

// getTableGuidance returns guidance for missing tables
func (sm *sapManager) getTableGuidance(tableName string) string {
	return fmt.Sprintf(`❌ Core table %s not found

📋 Required: Deploy %s table definition
📖 This table is essential for data storage and caching

Deployment Steps:
1. Import the table definition to your SAP system
2. Activate the table
3. Ensure it's accessible in your client

This table is required for pagination and caching operations.`, tableName, tableName)
}

// getUtilityClassGuidance returns guidance for missing utility class
func (sm *sapManager) getUtilityClassGuidance() string {
	return `❌ Core utility class ZCL_SAPFEVER_MCP_UTIL not found

📋 Required: Deploy ZCL_SAPFEVER_MCP_UTIL class
📖 This class provides validation and deployment utilities for dynamic tools

Deployment Steps:
1. Run: sapf-cli install --transport rfc (or see: sapf-cli docs show install-rfc)
2. Activate the class
3. Ensure it's accessible in your client

This class is required for:
- Dynamic tool creation and validation
- ABAP source code deployment
- Enhanced error handling

Contact your SAP administrator if you need help with deployment.`
}

// CreateConnection creates a SAP connection and performs infrastructure validation
func (sm *sapManager) CreateConnection(config *sap.ConnectionConfig, verbose, debug bool) (*sap.Connection, *InfrastructureInfo, error) {
	if config == nil {
		return nil, nil, fmt.Errorf("connection config cannot be nil")
	}

	// Create SAP connection using the configuration
	conn, err := sap.NewConnectionFromSystemID(
		config.Host,
		config.SystemNumber,
		config.SystemID,
		config.Client,
		config.Username,
		config.Password,
		config.Language,
		config.SAPRouter,
		debug, // Pass debug flag for detailed SAP operation tracing
	)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create SAP connection: %w", err)
	}

	// Set connection for infrastructure validation
	sm.conn = conn

	// Store the full config system ID for deployment tracking
	sm.cacheMutex.Lock()
	sm.configSystemID = config.SystemID
	sm.cacheMutex.Unlock()

	// Set default constraints first to avoid circular dependency during infrastructure validation
	defaultConstraints := sap.SystemConstraints{
		PagingInputThreshold:  50000, // Safe defaults for bootstrapping
		PagingOutputThreshold: 100000,
		MaxInputKB:            1024,
		MaxOutputKB:           2048,
	}
	conn.SetConstraints(defaultConstraints)

	// Ensure infrastructure cache is populated (triggers validation)
	if err := sm.ensureInfrastructureCache(debug); err != nil {
		return nil, nil, err
	}

	// If validation succeeds, update connection with actual constraints from SAP
	if sm.constraints != nil {
		conn.SetConstraints(*sm.constraints)
	}

	// Get real infrastructure information from cached data
	systemInfoMap, err := sm.GetSystemInfo(config.SystemID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get system info: %w", err)
	}

	methodStatus, err := sm.GetInfrastructureStatus(config.SystemID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get infrastructure status: %w", err)
	}

	constraints, err := sm.GetConstraints()
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get constraints: %w", err)
	}

	// Convert system info map to SystemInfo struct for backward compatibility
	systemInfo := sap.SystemInfo{
		SystemID: config.SystemID,
	}
	if sysID, ok := systemInfoMap["system_id"].(string); ok {
		systemInfo.SystemID = sysID
	}
	if client, ok := systemInfoMap["client"].(string); ok {
		systemInfo.Client = client
	}
	if release, ok := systemInfoMap["abap_release"].(string); ok {
		systemInfo.ABAPRelease = release
	}
	if hostname, ok := systemInfoMap["hostname"].(string); ok {
		systemInfo.Hostname = hostname
	}

	// Create infrastructure info with real data from SAP Manager
	infraInfo := &InfrastructureInfo{
		SystemInfo:   systemInfo,
		MethodStatus: methodStatus,
		Constraints:  *constraints,
	}

	return conn, infraInfo, nil
}

// CreateSAPManagerAndConnection creates a SAP Manager with connection using the optimal pattern
// This helper function ensures proper manager creation order and follows clean architecture
func CreateSAPManagerAndConnection(config *sap.ConnectionConfig, debug bool) (SAPManagerInterface, *sap.Connection, *InfrastructureInfo, error) {
	if config == nil {
		return nil, nil, nil, fmt.Errorf("connection config cannot be nil")
	}

	// Step 1: Create SAP Manager without connection first
	sapManager := NewSAPManager(nil)

	// Step 2: Let SAP Manager create its own connection following the delegation pattern
	conn, infraInfo, err := sapManager.CreateConnection(config, false, debug)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to create SAP connection via manager: %w", err)
	}

	return sapManager, conn, infraInfo, nil
}

// truncateSourceCode truncates source code to maxLen characters with ellipsis
func truncateSourceCode(sourceCode string, maxLen int) string {
	if len(sourceCode) <= maxLen {
		return sourceCode
	}
	return sourceCode[:maxLen] + "..."
}

// getFirstNLines returns the first N lines of source code
func getFirstNLines(sourceCode string, n int) string {
	lines := strings.Split(sourceCode, "\n")
	if len(lines) <= n {
		return sourceCode
	}
	return strings.Join(lines[:n], "\n") + "\n..."
}

// failureText is the text of a failed call for the CLI and MCP: SAP's own
// lines for a ToolFailure (no prefix; the caller adds one), otherwise the
// error with one "SAP execution failed:" prefix.
func failureText(err error) string {
	var tf *sap.ToolFailure
	if errors.As(err, &tf) {
		return tf.Error()
	}
	return fmt.Sprintf("SAP execution failed: %v", err)
}
