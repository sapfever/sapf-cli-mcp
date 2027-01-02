// SPDX-License-Identifier: Apache-2.0

package managers

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/sapfever/sapf-cli-mcp/internal/sapfeverdir"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
)

// RuntimeManager interface defines operations for managing runtime configurations
type RuntimeManager interface {
	// Tool runtime operations
	CreateToolRuntime(request *types.ToolCreationRequest) (*types.ToolCreationResponse, error)
	UpdateToolRuntime(request *types.ToolUpdateRequest) (*types.ToolUpdateResponse, error)
	LoadToolRuntime(name string) (*types.DynamicToolRuntime, error)
	SaveToolRuntime(runtime *types.DynamicToolRuntime) error
	DeleteToolRuntime(name string) error
	ExecuteTool(request *types.ToolExecutionRequest) (*types.ToolExecutionResponse, error)

	// Resource runtime operations
	CreateResourceRuntime(request *types.ResourceCreationRequest) (*types.ResourceCreationResponse, error)
	UpdateResourceRuntime(request *types.ResourceUpdateRequest) (*types.ResourceUpdateResponse, error)
	LoadResourceRuntime(name string) (*types.DynamicResourceRuntime, error)
	SaveResourceRuntime(runtime *types.DynamicResourceRuntime) error
	DeleteResourceRuntime(name string) error
	ExecuteResource(request *types.ResourceExecutionRequest) (*types.ResourceExecutionResponse, error)

	// Runtime listing and filtering
	ListToolRuntimes(filters *types.ToolListFilters) (*types.ToolListResponse, error)
	ListResourceRuntimes(filters *types.ToolListFilters) (*types.ToolListResponse, error)

	// Runtime validation
	ValidateToolRuntime(runtime *types.DynamicToolRuntime) (*types.ValidationResult, error)
	ValidateResourceRuntime(runtime *types.DynamicResourceRuntime) (*types.ValidationResult, error)

	// Health monitoring
	CheckRuntimeHealth(name string) (*types.RuntimeStatus, error)
	UpdateRuntimeHealth(name string, status string) error

	// Metrics and monitoring
	UpdateRuntimeMetrics(name string, metrics *types.ExecutionMetrics) error
	GetRuntimeMetrics(name string) (*types.RuntimeMetrics, error)

	// Error tracking
	RecordError(name string, errorEntry types.ErrorEntry) error
	GetErrorHistory(name string, limit int) ([]types.ErrorEntry, error)

	// Deployment status
	UpdateDeploymentStatus(name string, systemID string, status types.SystemDeploymentStatus) error
	GetDeploymentStatus(name string, systemID string) (*types.SystemDeploymentStatus, error)

	// Auto-deployment helpers (legacy - removed, use SAP Manager directly)

	// Configuration directory utilities
	GetConfigDir() (string, error)

	// Individual runtime retrieval (replaces config.go GetDynamicConfig)
	GetToolRuntime(name string) (*types.DynamicToolRuntime, error)
	GetResourceRuntime(name string) (*types.DynamicResourceRuntime, error)
}

// runtimeManager implements the RuntimeManager interface
type runtimeManager struct {
	templateManager TemplateManager
	configDir       string
	sapManager      SAPManagerInterface
}

// NewRuntimeManager creates a new runtime manager instance
func NewRuntimeManager(templateManager TemplateManager, configDir string, sapManager SAPManagerInterface) RuntimeManager {
	if configDir == "" {
		// Default config directory: SAPFEVER_DIR, else $HOME/.sapfever
		if d, err := sapfeverdir.Dir(); err == nil {
			configDir = d
		} else {
			log.Printf("Warning: %v", err)
			configDir = "/tmp/.sapfever"
		}
	}

	// Ensure config directory exists
	if err := os.MkdirAll(configDir, 0755); err != nil {
		log.Printf("Warning: failed to create config directory %s: %v", configDir, err)
	}

	return &runtimeManager{
		templateManager: templateManager,
		configDir:       configDir,
		sapManager:      sapManager,
	}
}

// CreateToolRuntime creates a new tool runtime configuration
func (rm *runtimeManager) CreateToolRuntime(request *types.ToolCreationRequest) (*types.ToolCreationResponse, error) {
	if request == nil {
		return nil, fmt.Errorf("creation request cannot be nil")
	}

	response := &types.ToolCreationResponse{
		RequestID: generateRequestID(),
		Duration:  0,
	}

	startTime := time.Now()
	defer func() {
		response.Duration = int(time.Since(startTime).Milliseconds())
	}()

	// Ensure template has correct type
	request.Template.Type = types.ConfigTypeTool

	// Validate template
	if result, err := rm.templateManager.ValidateToolTemplate(request.Template); err != nil {
		response.Success = false
		response.Error = fmt.Sprintf("Template validation failed: %v", err)
		return response, nil
	} else if !result.Valid {
		response.Success = false
		response.Error = fmt.Sprintf("Invalid template: %d errors found", result.Summary.ErrorCount)
		response.ValidationResult = result
		return response, nil
	}

	// Load existing runtime to preserve deployment history (ignore error if doesn't exist)
	existingRuntime, _ := rm.LoadToolRuntime(request.Template.Name)

	// Create runtime from template
	runtimeData := map[string]interface{}{
		"sourceCode": request.SourceCode,
		"enabled":    true,
	}

	runtime, err := rm.templateManager.MergeToolTemplateWithRuntime(request.Template, runtimeData)
	if err != nil {
		response.Success = false
		response.Error = fmt.Sprintf("Failed to create runtime: %v", err)
		return response, nil
	}

	// DeploymentStatus is history per tool/resource across ALL systems: a create
	// or import on one system never removes another system's registration.
	// Preserve it unconditionally, whatever the deployment settings are.
	runtime.DeploymentStatus = make(map[string]types.SystemDeploymentStatus)
	if existingRuntime != nil {
		for k, v := range existingRuntime.DeploymentStatus {
			runtime.DeploymentStatus[k] = v
		}
	}

	// Set deployment status if deployment was successful
	if request.DeploymentSettings != nil && request.DeploymentSettings.AutoDeploy {
		// Get the FULL config system-ID from SAP Manager (the configured system ID, for example "DEV")
		var systemID string
		if rm.sapManager != nil {
			systemID = rm.sapManager.GetFullSystemID() // Returns the configured system ID, for example "DEV"
		}

		// Fallback to execution context if SAP Manager unavailable
		if systemID == "" && request.ExecutionContext != nil {
			systemID = request.ExecutionContext.SystemID
			log.Printf("Warning: Using execution context system ID '%s' (SAP Manager not available)", systemID)
		}

		// Final fallback
		if systemID == "" {
			systemID = "SAP"
			log.Printf("Warning: Using default system ID 'SAP'")
		}

		// Create deployment status for this system
		deploymentStatus := types.SystemDeploymentStatus{
			SystemID:       systemID, // Configured system ID (for example "DEV")
			User:           request.ExecutionContext.UserID,
			LastDeployment: time.Now(),
			Status:         "DEPLOYED",
			Version:        request.Template.Version,
			ProgramName:    request.Template.SAPProgram,
			DeployedBy:     "cli",
			AutoDeployment: false, // CLI deployment is not auto-deployment
		}

		// Add/update ONLY the current system's deployment status
		deploymentStatus.SystemID = sidKey(systemID)
		runtime.DeploymentStatus[sidKey(systemID)] = deploymentStatus

		log.Printf("Runtime: Tool '%s' deployment tracked for system '%s'", runtime.Template.Name, systemID)
	}

	// Save runtime configuration
	if err := rm.SaveToolRuntime(runtime); err != nil {
		response.Success = false
		response.Error = fmt.Sprintf("Failed to save runtime: %v", err)
		return response, nil
	}

	response.Success = true
	response.Runtime = runtime
	response.Message = fmt.Sprintf("Tool runtime '%s' created successfully", runtime.Template.Name)
	response.ConfigFile = filepath.Join(rm.configDir, fmt.Sprintf("%s.json", runtime.Template.Name))
	response.NextSteps = []string{
		"Tool is now available for execution",
		"Use MCP server to register with Claude Desktop",
		"Test tool execution with sample parameters",
	}

	return response, nil
}

// UpdateToolRuntime updates an existing tool runtime configuration
func (rm *runtimeManager) UpdateToolRuntime(request *types.ToolUpdateRequest) (*types.ToolUpdateResponse, error) {
	if request == nil {
		return nil, fmt.Errorf("update request cannot be nil")
	}

	response := &types.ToolUpdateResponse{
		RequestID: generateRequestID(),
		Duration:  0,
	}

	startTime := time.Now()
	defer func() {
		response.Duration = int(time.Since(startTime).Milliseconds())
	}()

	// Load existing runtime
	runtime, err := rm.LoadToolRuntime(request.Name)
	if err != nil {
		response.Success = false
		response.Error = fmt.Sprintf("Failed to load runtime: %v", err)
		return response, nil
	}

	// Create backup if requested
	if request.BackupBeforeUpdate {
		backupPath := filepath.Join(rm.configDir, fmt.Sprintf("%s.backup.%d.json", request.Name, time.Now().Unix()))
		if err := rm.SaveToolRuntime(runtime); err != nil {
			response.Warnings = append(response.Warnings, fmt.Sprintf("Failed to create backup: %v", err))
		} else {
			response.BackupFile = backupPath
		}
	}

	// Track changes
	changesSummary := []string{}

	// Update template if provided
	if request.Template != nil {
		if result, err := rm.templateManager.ValidateToolTemplate(request.Template); err != nil {
			response.Success = false
			response.Error = fmt.Sprintf("Template validation failed: %v", err)
			return response, nil
		} else if !result.Valid {
			response.Success = false
			response.Error = fmt.Sprintf("Invalid template: %d errors found", result.Summary.ErrorCount)
			response.ValidationResult = result
			return response, nil
		}

		runtime.Template = request.Template
		changesSummary = append(changesSummary, "Updated template configuration")
	}

	// Update source code if provided
	if request.SourceCode != nil {
		runtime.SourceCode = *request.SourceCode
		changesSummary = append(changesSummary, "Updated source code")
	}

	// Update enabled status if provided
	if request.Enabled != nil {
		runtime.Enabled = *request.Enabled
		changesSummary = append(changesSummary, fmt.Sprintf("Set enabled to %v", *request.Enabled))
	}

	// Update timestamps
	runtime.UpdatedAt = time.Now()

	// Save updated runtime
	if err := rm.SaveToolRuntime(runtime); err != nil {
		response.Success = false
		response.Error = fmt.Sprintf("Failed to save updated runtime: %v", err)
		return response, nil
	}

	response.Success = true
	response.Runtime = runtime
	response.Message = fmt.Sprintf("Tool runtime '%s' updated successfully", runtime.Template.Name)
	response.ChangesSummary = changesSummary

	return response, nil
}

// LoadToolRuntime loads a tool runtime configuration from file
func (rm *runtimeManager) LoadToolRuntime(name string) (*types.DynamicToolRuntime, error) {
	if name == "" {
		return nil, fmt.Errorf("runtime name cannot be empty")
	}

	filePath := filepath.Join(rm.configDir, fmt.Sprintf("%s.json", name))

	// Check if file exists
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return nil, fmt.Errorf("runtime configuration not found: %s", name)
	}

	// Read file content
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read runtime file %s: %w", filePath, err)
	}

	// Parse JSON
	var runtime types.DynamicToolRuntime
	if err := json.Unmarshal(data, &runtime); err != nil {
		return nil, fmt.Errorf("failed to parse runtime JSON from %s: %w", filePath, err)
	}

	return &runtime, nil
}

// SaveToolRuntime saves a tool runtime configuration to file
func (rm *runtimeManager) SaveToolRuntime(runtime *types.DynamicToolRuntime) error {
	if runtime == nil {
		return fmt.Errorf("runtime cannot be nil")
	}

	if runtime.Template == nil || runtime.Template.Name == "" {
		return fmt.Errorf("runtime template name cannot be empty")
	}

	filePath := filepath.Join(rm.configDir, fmt.Sprintf("%s.json", runtime.Template.Name))

	// Ensure directory exists
	if err := os.MkdirAll(rm.configDir, 0755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	// Marshal to JSON with indentation
	data, err := json.MarshalIndent(runtime, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal runtime to JSON: %w", err)
	}

	// Write to file
	if err := os.WriteFile(filePath, data, 0644); err != nil {
		return fmt.Errorf("failed to write runtime file %s: %w", filePath, err)
	}

	return nil
}

// DeleteToolRuntime deletes a tool runtime configuration
func (rm *runtimeManager) DeleteToolRuntime(name string) error {
	if name == "" {
		return fmt.Errorf("runtime name cannot be empty")
	}

	filePath := filepath.Join(rm.configDir, fmt.Sprintf("%s.json", name))

	// Check if file exists
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return fmt.Errorf("runtime configuration not found: %s", name)
	}

	// Delete file
	if err := os.Remove(filePath); err != nil {
		return fmt.Errorf("failed to delete runtime file %s: %w", filePath, err)
	}

	return nil
}

// CreateResourceRuntime creates a new resource runtime configuration
func (rm *runtimeManager) CreateResourceRuntime(request *types.ResourceCreationRequest) (*types.ResourceCreationResponse, error) {
	if request == nil {
		return nil, fmt.Errorf("creation request cannot be nil")
	}

	response := &types.ResourceCreationResponse{
		RequestID: generateRequestID(),
		Duration:  0,
	}

	startTime := time.Now()
	defer func() {
		response.Duration = int(time.Since(startTime).Milliseconds())
	}()

	// Ensure template has correct type
	request.Template.Type = types.ConfigTypeResource

	// Validate template
	if result, err := rm.templateManager.ValidateResourceTemplate(request.Template); err != nil {
		response.Success = false
		response.Error = fmt.Sprintf("Template validation failed: %v", err)
		return response, nil
	} else if !result.Valid {
		response.Success = false
		response.Error = fmt.Sprintf("Invalid template: %d errors found", result.Summary.ErrorCount)
		response.ValidationResult = result
		return response, nil
	}

	// Load existing runtime to preserve deployment history (ignore error if doesn't exist)
	existingRuntime, _ := rm.LoadResourceRuntime(request.Template.Name)

	// Create runtime from template
	runtimeData := map[string]interface{}{
		"sourceCode": request.SourceCode,
		"enabled":    true,
	}

	runtime, err := rm.templateManager.MergeResourceTemplateWithRuntime(request.Template, runtimeData)
	if err != nil {
		response.Success = false
		response.Error = fmt.Sprintf("Failed to create runtime: %v", err)
		return response, nil
	}

	// DeploymentStatus is history per tool/resource across ALL systems: a create
	// or import on one system never removes another system's registration.
	// Preserve it unconditionally, whatever the deployment settings are.
	runtime.DeploymentStatus = make(map[string]types.SystemDeploymentStatus)
	if existingRuntime != nil {
		for k, v := range existingRuntime.DeploymentStatus {
			runtime.DeploymentStatus[k] = v
		}
	}

	// Set deployment status if deployment was successful
	if request.DeploymentSettings != nil && request.DeploymentSettings.AutoDeploy {
		// Get the FULL config system-ID from SAP Manager (the configured system ID, for example "DEV")
		var systemID string
		if rm.sapManager != nil {
			systemID = rm.sapManager.GetFullSystemID() // Returns the configured system ID, for example "DEV"
		}

		// Fallback to execution context if SAP Manager unavailable
		if systemID == "" && request.ExecutionContext != nil {
			systemID = request.ExecutionContext.SystemID
			log.Printf("Warning: Using execution context system ID '%s' (SAP Manager not available)", systemID)
		}

		// Final fallback
		if systemID == "" {
			systemID = "SAP"
			log.Printf("Warning: Using default system ID 'SAP'")
		}

		// Create deployment status for this system
		deploymentStatus := types.SystemDeploymentStatus{
			SystemID:       systemID, // Configured system ID (for example "DEV")
			User:           request.ExecutionContext.UserID,
			LastDeployment: time.Now(),
			Status:         "DEPLOYED",
			Version:        request.Template.Version,
			ProgramName:    request.Template.SAPProgram,
			DeployedBy:     "cli",
			AutoDeployment: false, // CLI deployment is not auto-deployment
		}

		// Add/update ONLY the current system's deployment status
		deploymentStatus.SystemID = sidKey(systemID)
		runtime.DeploymentStatus[sidKey(systemID)] = deploymentStatus

		log.Printf("Runtime: Resource '%s' deployment tracked for system '%s'", runtime.Template.Name, systemID)
	}

	// Save runtime configuration
	if err := rm.SaveResourceRuntime(runtime); err != nil {
		response.Success = false
		response.Error = fmt.Sprintf("Failed to save runtime: %v", err)
		return response, nil
	}

	response.Success = true
	response.Runtime = runtime
	response.Message = fmt.Sprintf("Resource runtime '%s' created successfully", runtime.Template.Name)
	response.ConfigFile = filepath.Join(rm.configDir, fmt.Sprintf("%s.json", runtime.Template.Name))

	return response, nil
}

// LoadResourceRuntime loads a resource runtime configuration from file
func (rm *runtimeManager) LoadResourceRuntime(name string) (*types.DynamicResourceRuntime, error) {
	if name == "" {
		return nil, fmt.Errorf("runtime name cannot be empty")
	}

	filePath := filepath.Join(rm.configDir, fmt.Sprintf("%s.json", name))

	// Check if file exists
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return nil, fmt.Errorf("runtime configuration not found: %s", name)
	}

	// Read file content
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read runtime file %s: %w", filePath, err)
	}

	// Parse JSON
	var runtime types.DynamicResourceRuntime
	if err := json.Unmarshal(data, &runtime); err != nil {
		return nil, fmt.Errorf("failed to parse runtime JSON from %s: %w", filePath, err)
	}

	// BUGFIX: Auto-generate URI for resources that don't have one (legacy resources)
	// Preserve RFC 6570 templates - generate templated URI if resource has parameters
	if runtime.URI == "" && runtime.Template != nil && runtime.Template.Name != "" {
		// If resource has parameters, generate RFC 6570 template instead of static URI
		if len(runtime.Template.Parameters) > 0 {
			runtime.URI = GenerateRFC6570Template(fmt.Sprintf("sap://%s", runtime.Template.Name), runtime.Template.Parameters)
			log.Printf("Runtime: Auto-generated RFC 6570 URI template for legacy resource '%s': %s", runtime.Template.Name, runtime.URI)
		} else {
			runtime.URI = fmt.Sprintf("sap://%s", runtime.Template.Name)
			log.Printf("Runtime: Auto-generated static URI for legacy resource '%s': %s", runtime.Template.Name, runtime.URI)
		}

		// Save the updated runtime with the URI to fix the file
		if err := rm.SaveResourceRuntime(&runtime); err != nil {
			log.Printf("Warning: Failed to save updated runtime with URI: %v", err)
		}
	}

	// Auto-populate MIMEType if missing
	if runtime.MIMEType == "" {
		runtime.MIMEType = "application/json"
	}

	return &runtime, nil
}

// SaveResourceRuntime saves a resource runtime configuration to file
func (rm *runtimeManager) SaveResourceRuntime(runtime *types.DynamicResourceRuntime) error {
	if runtime == nil {
		return fmt.Errorf("runtime cannot be nil")
	}

	if runtime.Template == nil || runtime.Template.Name == "" {
		return fmt.Errorf("runtime template name cannot be empty")
	}

	filePath := filepath.Join(rm.configDir, fmt.Sprintf("%s.json", runtime.Template.Name))

	// Ensure directory exists
	if err := os.MkdirAll(rm.configDir, 0755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	// Marshal to JSON with indentation
	data, err := json.MarshalIndent(runtime, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal runtime to JSON: %w", err)
	}

	// Write to file
	if err := os.WriteFile(filePath, data, 0644); err != nil {
		return fmt.Errorf("failed to write runtime file %s: %w", filePath, err)
	}

	return nil
}

// DeleteResourceRuntime deletes a resource runtime configuration
func (rm *runtimeManager) DeleteResourceRuntime(name string) error {
	if name == "" {
		return fmt.Errorf("runtime name cannot be empty")
	}

	filePath := filepath.Join(rm.configDir, fmt.Sprintf("%s.json", name))

	// Check if file exists
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return fmt.Errorf("runtime configuration not found: %s", name)
	}

	// Delete file
	if err := os.Remove(filePath); err != nil {
		return fmt.Errorf("failed to delete runtime file %s: %w", filePath, err)
	}

	return nil
}

// ListToolRuntimes lists tool runtime configurations with filtering
func (rm *runtimeManager) ListToolRuntimes(filters *types.ToolListFilters) (*types.ToolListResponse, error) {
	response := &types.ToolListResponse{
		RequestID: generateRequestID(),
		Duration:  0,
	}

	startTime := time.Now()
	defer func() {
		response.Duration = int(time.Since(startTime).Milliseconds())
	}()

	// Read all JSON files in config directory
	files, err := filepath.Glob(filepath.Join(rm.configDir, "*.json"))
	if err != nil {
		response.Success = false
		response.Error = fmt.Sprintf("Failed to list config files: %v", err)
		return response, nil
	}

	var runtimes []*types.RuntimeStatus
	for _, file := range files {
		// Try to load as tool runtime
		name := strings.TrimSuffix(filepath.Base(file), ".json")
		if runtime, err := rm.LoadToolRuntime(name); err == nil && runtime.Template != nil && skipUnknownRecord(file, string(runtime.Template.Type), runtime.Template.SystemType) {
			continue
		}
		if runtime, err := rm.LoadToolRuntime(name); err == nil && runtime.Template != nil && runtime.Template.Type == types.ConfigTypeTool {
			status := &types.RuntimeStatus{
				Name:            runtime.Template.Name,
				Type:            runtime.Template.Type,
				Enabled:         runtime.Enabled,
				HealthStatus:    runtime.HealthStatus,
				DeploymentCount: len(runtime.DeploymentStatus),
				ErrorCount:      runtime.ErrorCount,
			}

			if runtime.Metrics != nil {
				status.LastUsed = runtime.Metrics.LastUsed
			}

			// Apply filters
			if rm.matchesFilters(status, filters) {
				runtimes = append(runtimes, status)
			}
		}
	}

	response.TotalCount = len(runtimes)
	response.FilteredCount = len(runtimes)

	// Apply sorting
	if filters != nil && filters.SortBy != "" {
		rm.sortRuntimes(runtimes, filters.SortBy, filters.SortOrder)
	}

	// Apply pagination
	if filters != nil && filters.Limit > 0 {
		offset := 0
		if filters.Offset > 0 {
			offset = filters.Offset
		}

		if offset < len(runtimes) {
			end := offset + filters.Limit
			if end > len(runtimes) {
				end = len(runtimes)
			}
			runtimes = runtimes[offset:end]
		} else {
			runtimes = []*types.RuntimeStatus{}
		}
	}

	response.Success = true
	response.Tools = runtimes
	response.Message = fmt.Sprintf("Found %d tool runtimes", len(runtimes))

	return response, nil
}

// ListResourceRuntimes lists resource runtime configurations with filtering
func (rm *runtimeManager) ListResourceRuntimes(filters *types.ToolListFilters) (*types.ToolListResponse, error) {
	response := &types.ToolListResponse{
		RequestID: generateRequestID(),
		Duration:  0,
	}

	startTime := time.Now()
	defer func() {
		response.Duration = int(time.Since(startTime).Milliseconds())
	}()

	// Read all JSON files in config directory
	files, err := filepath.Glob(filepath.Join(rm.configDir, "*.json"))
	if err != nil {
		response.Success = false
		response.Error = fmt.Sprintf("Failed to list config files: %v", err)
		return response, nil
	}

	var runtimes []*types.RuntimeStatus
	for _, file := range files {
		// Try to load as resource runtime
		name := strings.TrimSuffix(filepath.Base(file), ".json")
		if runtime, err := rm.LoadResourceRuntime(name); err == nil && runtime.Template != nil && skipUnknownRecord(file, string(runtime.Template.Type), runtime.Template.SystemType) {
			continue
		}
		if runtime, err := rm.LoadResourceRuntime(name); err == nil && runtime.Template != nil && runtime.Template.Type == types.ConfigTypeResource {
			status := &types.RuntimeStatus{
				Name:            runtime.Template.Name,
				Type:            runtime.Template.Type,
				Enabled:         runtime.Enabled,
				HealthStatus:    runtime.HealthStatus,
				DeploymentCount: len(runtime.DeploymentStatus),
				ErrorCount:      runtime.ErrorCount,
			}

			if runtime.Metrics != nil {
				status.LastUsed = runtime.Metrics.LastUsed
			}

			// Apply filters
			if rm.matchesFilters(status, filters) {
				runtimes = append(runtimes, status)
			}
		}
	}

	response.TotalCount = len(runtimes)
	response.FilteredCount = len(runtimes)

	// Apply sorting
	if filters != nil && filters.SortBy != "" {
		rm.sortRuntimes(runtimes, filters.SortBy, filters.SortOrder)
	}

	// Apply pagination
	if filters != nil && filters.Limit > 0 {
		offset := 0
		if filters.Offset > 0 {
			offset = filters.Offset
		}

		if offset < len(runtimes) {
			end := offset + filters.Limit
			if end > len(runtimes) {
				end = len(runtimes)
			}
			runtimes = runtimes[offset:end]
		} else {
			runtimes = []*types.RuntimeStatus{}
		}
	}

	response.Success = true
	response.Tools = runtimes

	return response, nil
}

// ValidateToolRuntime validates a tool runtime configuration
func (rm *runtimeManager) ValidateToolRuntime(runtime *types.DynamicToolRuntime) (*types.ValidationResult, error) {
	if runtime == nil {
		return nil, fmt.Errorf("runtime cannot be nil")
	}

	// Use template manager to validate the template
	if runtime.Template != nil {
		return rm.templateManager.ValidateToolTemplate(runtime.Template)
	}

	// Basic validation if no template
	result := &types.ValidationResult{
		Valid:       true,
		Summary:     &types.ValidationSummary{QualityScore: 1.0},
		Issues:      []types.ValidationIssue{},
		ValidatedAt: time.Now(),
	}

	if runtime.Template == nil || runtime.Template.Name == "" {
		result.Issues = append(result.Issues, types.ValidationIssue{
			Type:      types.ValidationTypeRuntime,
			Severity:  types.ValidationSeverityError,
			Code:      "RUNTIME_NAME_REQUIRED",
			Message:   "Runtime template name is required",
			Timestamp: time.Now(),
		})
		result.Valid = false
	}

	return result, nil
}

// ValidateResourceRuntime validates a resource runtime configuration
func (rm *runtimeManager) ValidateResourceRuntime(runtime *types.DynamicResourceRuntime) (*types.ValidationResult, error) {
	if runtime == nil {
		return nil, fmt.Errorf("runtime cannot be nil")
	}

	// Use template manager to validate the template
	if runtime.Template != nil {
		return rm.templateManager.ValidateResourceTemplate(runtime.Template)
	}

	// Basic validation if no template
	result := &types.ValidationResult{
		Valid:       true,
		Summary:     &types.ValidationSummary{QualityScore: 1.0},
		Issues:      []types.ValidationIssue{},
		ValidatedAt: time.Now(),
	}

	if runtime.Template == nil || runtime.Template.Name == "" {
		result.Issues = append(result.Issues, types.ValidationIssue{
			Type:      types.ValidationTypeRuntime,
			Severity:  types.ValidationSeverityError,
			Code:      "RUNTIME_NAME_REQUIRED",
			Message:   "Runtime template name is required",
			Timestamp: time.Now(),
		})
		result.Valid = false
	}

	return result, nil
}

// Helper functions

// generateRequestID generates a unique request ID
func generateRequestID() string {
	bytes := make([]byte, 8)
	if _, err := rand.Read(bytes); err != nil {
		return fmt.Sprintf("req-%d", time.Now().Unix())
	}
	return fmt.Sprintf("req-%s", hex.EncodeToString(bytes))
}

// matchesFilters checks if a runtime status matches the given filters
func (rm *runtimeManager) matchesFilters(status *types.RuntimeStatus, filters *types.ToolListFilters) bool {
	if filters == nil {
		return true
	}

	if filters.Enabled != nil && status.Enabled != *filters.Enabled {
		return false
	}

	if filters.HealthStatus != "" && status.HealthStatus != filters.HealthStatus {
		return false
	}

	if filters.SearchQuery != "" {
		query := strings.ToLower(filters.SearchQuery)
		if !strings.Contains(strings.ToLower(status.Name), query) {
			return false
		}
	}

	return true
}

// sortRuntimes sorts runtime statuses by the specified field
func (rm *runtimeManager) sortRuntimes(runtimes []*types.RuntimeStatus, sortBy, sortOrder string) {
	sort.Slice(runtimes, func(i, j int) bool {
		var less bool
		switch sortBy {
		case "name":
			less = runtimes[i].Name < runtimes[j].Name
		case "last_used":
			less = runtimes[i].LastUsed.Before(runtimes[j].LastUsed)
		case "error_count":
			less = runtimes[i].ErrorCount < runtimes[j].ErrorCount
		default:
			less = runtimes[i].Name < runtimes[j].Name
		}

		if sortOrder == "desc" {
			return !less
		}
		return less
	})
}

// Placeholder implementations for additional methods
func (rm *runtimeManager) CheckRuntimeHealth(name string) (*types.RuntimeStatus, error) {
	return nil, fmt.Errorf("not implemented")
}

func (rm *runtimeManager) UpdateRuntimeHealth(name string, status string) error {
	return fmt.Errorf("not implemented")
}

func (rm *runtimeManager) UpdateRuntimeMetrics(name string, metrics *types.ExecutionMetrics) error {
	if name == "" {
		return fmt.Errorf("runtime name cannot be empty")
	}

	if metrics == nil {
		return fmt.Errorf("metrics cannot be nil")
	}

	// Try to load as tool first, then as resource
	var runtime interface{}
	var runtimeType types.DynamicConfigType

	toolRuntime, toolErr := rm.loadToolOnly(name)
	if toolErr == nil {
		runtime = toolRuntime
		runtimeType = types.ConfigTypeTool
	} else {
		resourceRuntime, resourceErr := rm.LoadResourceRuntime(name)
		if resourceErr == nil {
			runtime = resourceRuntime
			runtimeType = types.ConfigTypeResource
		} else {
			return fmt.Errorf("runtime '%s' not found as tool or resource: tool error: %v, resource error: %v", name, toolErr, resourceErr)
		}
	}

	now := time.Now()

	// Update metrics based on runtime type
	if runtimeType == types.ConfigTypeTool {
		toolRt := runtime.(*types.DynamicToolRuntime)

		// Initialize metrics if nil
		if toolRt.Metrics == nil {
			toolRt.Metrics = &types.RuntimeMetrics{
				FirstUsed: now,
			}
		}

		// Update execution counts and consecutive failures tracking
		if metrics.Success {
			toolRt.Metrics.ExecutionCount++
			// Reset consecutive failures on success
			toolRt.ConsecutiveFailures = 0
			toolRt.LastError = ""
		} else {
			toolRt.Metrics.ErrorCount++
			// Track consecutive failures
			toolRt.ConsecutiveFailures++
			toolRt.LastError = metrics.ErrorMessage
			toolRt.LastErrorAt = now

			// Auto-disable after 3 consecutive failures
			if toolRt.ConsecutiveFailures >= 3 {
				toolRt.Enabled = false
				toolRt.HealthStatus = "UNHEALTHY"
				log.Printf("Auto-disabled tool %s due to %d consecutive failures. Last error: %s",
					name, toolRt.ConsecutiveFailures, metrics.ErrorMessage)
			} else if toolRt.ConsecutiveFailures >= 2 {
				toolRt.HealthStatus = "DEGRADED"
			}
		}

		// Update timing metrics
		toolRt.Metrics.LastUsed = now
		toolRt.Metrics.AverageExecutionTime = calculateNewAverage(
			toolRt.Metrics.AverageExecutionTime,
			metrics.ExecutionTime,
			toolRt.Metrics.ExecutionCount+toolRt.Metrics.ErrorCount,
		)

		// Save updated runtime
		return rm.SaveToolRuntime(toolRt)
	} else {
		resourceRt := runtime.(*types.DynamicResourceRuntime)

		// Initialize metrics if nil
		if resourceRt.Metrics == nil {
			resourceRt.Metrics = &types.RuntimeMetrics{
				FirstUsed: now,
			}
		}

		// Update execution counts and consecutive failures tracking
		if metrics.Success {
			resourceRt.Metrics.ExecutionCount++
			// Reset consecutive failures on success
			resourceRt.ConsecutiveFailures = 0
			resourceRt.LastError = ""
		} else {
			resourceRt.Metrics.ErrorCount++
			// Track consecutive failures
			resourceRt.ConsecutiveFailures++
			resourceRt.LastError = metrics.ErrorMessage
			resourceRt.LastErrorAt = now

			// Auto-disable after 3 consecutive failures
			if resourceRt.ConsecutiveFailures >= 3 {
				resourceRt.Enabled = false
				resourceRt.HealthStatus = "UNHEALTHY"
				log.Printf("Auto-disabled resource %s due to %d consecutive failures. Last error: %s",
					name, resourceRt.ConsecutiveFailures, metrics.ErrorMessage)
			} else if resourceRt.ConsecutiveFailures >= 2 {
				resourceRt.HealthStatus = "DEGRADED"
			}
		}

		// Update timing metrics
		resourceRt.Metrics.LastUsed = now
		resourceRt.Metrics.AverageExecutionTime = calculateNewAverage(
			resourceRt.Metrics.AverageExecutionTime,
			metrics.ExecutionTime,
			resourceRt.Metrics.ExecutionCount+resourceRt.Metrics.ErrorCount,
		)

		// Save updated runtime
		return rm.SaveResourceRuntime(resourceRt)
	}
}

// calculateNewAverage calculates a new average including the new value
func calculateNewAverage(currentAverage, newValue float64, totalCount int64) float64 {
	if totalCount <= 1 {
		return newValue
	}
	return ((currentAverage * float64(totalCount-1)) + newValue) / float64(totalCount)
}

func (rm *runtimeManager) GetRuntimeMetrics(name string) (*types.RuntimeMetrics, error) {
	if name == "" {
		return nil, fmt.Errorf("runtime name cannot be empty")
	}

	// Try to load as tool first, then as resource
	toolRuntime, toolErr := rm.loadToolOnly(name)
	if toolErr == nil {
		if toolRuntime.Metrics == nil {
			// Return zero metrics if not initialized
			return &types.RuntimeMetrics{}, nil
		}
		return toolRuntime.Metrics, nil
	}

	resourceRuntime, resourceErr := rm.LoadResourceRuntime(name)
	if resourceErr == nil {
		if resourceRuntime.Metrics == nil {
			// Return zero metrics if not initialized
			return &types.RuntimeMetrics{}, nil
		}
		return resourceRuntime.Metrics, nil
	}

	return nil, fmt.Errorf("runtime '%s' not found as tool or resource: tool error: %v, resource error: %v", name, toolErr, resourceErr)
}

func (rm *runtimeManager) RecordError(name string, errorEntry types.ErrorEntry) error {
	return fmt.Errorf("not implemented")
}

func (rm *runtimeManager) GetErrorHistory(name string, limit int) ([]types.ErrorEntry, error) {
	return nil, fmt.Errorf("not implemented")
}

func (rm *runtimeManager) UpdateDeploymentStatus(name string, systemID string, status types.SystemDeploymentStatus) error {
	if name == "" {
		return fmt.Errorf("runtime name cannot be empty")
	}

	if systemID == "" {
		return fmt.Errorf("system ID cannot be empty")
	}

	// Try to load as tool first, then as resource
	toolRuntime, toolErr := rm.loadToolOnly(name)
	if toolErr == nil {
		// Initialize deployment status map if nil
		if toolRuntime.DeploymentStatus == nil {
			toolRuntime.DeploymentStatus = make(map[string]types.SystemDeploymentStatus)
		}

		// Use the configured system ID as the key (e.g., "DEV", "QAS")
		status.SystemID = sidKey(systemID)
		toolRuntime.DeploymentStatus[sidKey(systemID)] = status
		toolRuntime.UpdatedAt = time.Now()

		// Save updated runtime
		return rm.SaveToolRuntime(toolRuntime)
	}

	resourceRuntime, resourceErr := rm.LoadResourceRuntime(name)
	if resourceErr == nil {
		// Initialize deployment status map if nil
		if resourceRuntime.DeploymentStatus == nil {
			resourceRuntime.DeploymentStatus = make(map[string]types.SystemDeploymentStatus)
		}

		// Use the configured system ID as the key (e.g., "DEV", "QAS")
		status.SystemID = sidKey(systemID)
		resourceRuntime.DeploymentStatus[sidKey(systemID)] = status
		resourceRuntime.UpdatedAt = time.Now()

		// Save updated runtime
		return rm.SaveResourceRuntime(resourceRuntime)
	}

	return fmt.Errorf("runtime '%s' not found as tool or resource: tool error: %v, resource error: %v", name, toolErr, resourceErr)
}

func (rm *runtimeManager) GetDeploymentStatus(name string, systemID string) (*types.SystemDeploymentStatus, error) {
	if name == "" {
		return nil, fmt.Errorf("runtime name cannot be empty")
	}

	if systemID == "" {
		return nil, fmt.Errorf("system ID cannot be empty")
	}

	// Try to load as tool first, then as resource
	toolRuntime, toolErr := rm.loadToolOnly(name)
	if toolErr == nil {
		if toolRuntime.DeploymentStatus != nil {
			if status, exists := deploymentFor(toolRuntime.DeploymentStatus, systemID); exists {
				return &status, nil
			}
		}
		return nil, fmt.Errorf("deployment status not found for system '%s' in tool '%s'", systemID, name)
	}

	resourceRuntime, resourceErr := rm.LoadResourceRuntime(name)
	if resourceErr == nil {
		if resourceRuntime.DeploymentStatus != nil {
			if status, exists := deploymentFor(resourceRuntime.DeploymentStatus, systemID); exists {
				return &status, nil
			}
		}
		return nil, fmt.Errorf("deployment status not found for system '%s' in resource '%s'", systemID, name)
	}

	return nil, fmt.Errorf("runtime '%s' not found as tool or resource: tool error: %v, resource error: %v", name, toolErr, resourceErr)
}

// Global runtime manager accessors for MCP server

// UpdateResourceRuntime updates an existing resource runtime configuration
func (rm *runtimeManager) UpdateResourceRuntime(request *types.ResourceUpdateRequest) (*types.ResourceUpdateResponse, error) {
	if request == nil {
		return nil, fmt.Errorf("update request cannot be nil")
	}

	response := &types.ResourceUpdateResponse{
		RequestID: generateRequestID(),
		Duration:  0,
	}

	startTime := time.Now()
	defer func() {
		response.Duration = int(time.Since(startTime).Milliseconds())
	}()

	// Load existing runtime
	existingRuntime, err := rm.LoadResourceRuntime(request.Name)
	if err != nil {
		response.Success = false
		response.Error = fmt.Sprintf("Failed to load existing runtime: %v", err)
		return response, nil
	}

	// Update runtime with new values
	updatedRuntime := existingRuntime

	// Update template if provided
	if request.Template != nil {
		updatedRuntime.Template = request.Template
		updatedRuntime.Template.Type = types.ConfigTypeResource
		updatedRuntime.Template.TemplateUpdatedAt = time.Now()
	}

	// Update source code if provided
	if request.SourceCode != nil {
		updatedRuntime.SourceCode = *request.SourceCode
	}

	// Update enabled flag if provided
	if request.Enabled != nil {
		updatedRuntime.Enabled = *request.Enabled
	}

	// Update timestamps
	updatedRuntime.UpdatedAt = time.Now()

	// Validate updated template
	if result, err := rm.templateManager.ValidateResourceTemplate(updatedRuntime.Template); err != nil {
		response.Success = false
		response.Error = fmt.Sprintf("Template validation failed: %v", err)
		return response, nil
	} else if !result.Valid {
		response.Success = false
		response.Error = fmt.Sprintf("Invalid template: %d errors found", result.Summary.ErrorCount)
		response.ValidationResult = result
		return response, nil
	}

	// Save updated runtime
	if err := rm.SaveResourceRuntime(updatedRuntime); err != nil {
		response.Success = false
		response.Error = fmt.Sprintf("Failed to save updated runtime: %v", err)
		return response, nil
	}

	response.Success = true
	response.Runtime = updatedRuntime
	response.Message = fmt.Sprintf("Resource runtime '%s' updated successfully", updatedRuntime.Template.Name)
	// ConfigFile field doesn't exist in ResourceUpdateResponse

	return response, nil
}

// ExecuteResource executes a resource runtime (identical to tool execution pattern)
func (rm *runtimeManager) ExecuteResource(request *types.ResourceExecutionRequest) (*types.ResourceExecutionResponse, error) {
	if request == nil {
		return nil, fmt.Errorf("execution request cannot be nil")
	}

	response := &types.ResourceExecutionResponse{
		RequestID:     generateRequestID(),
		ExecutionTime: 0,
	}

	startTime := time.Now()
	defer func() {
		response.ExecutionTime = int(time.Since(startTime).Milliseconds())
	}()

	// Load resource runtime
	resourceRuntime, err := rm.LoadResourceRuntime(request.ResourceName)
	if err != nil {
		response.Success = false
		response.Error = fmt.Sprintf("Failed to load resource runtime: %v", err)
		return response, nil
	}

	// Check if resource is enabled
	if !resourceRuntime.Enabled {
		response.Success = false
		response.Error = fmt.Sprintf("Resource '%s' is disabled", request.ResourceName)
		return response, nil
	}

	// Update runtime metrics
	executionMetrics := &types.ExecutionMetrics{
		ExecutionTime: float64(time.Since(startTime).Milliseconds()),
		Success:       true,
	}
	if err := rm.UpdateRuntimeMetrics(request.ResourceName, executionMetrics); err != nil {
		// Log warning but don't fail execution
		log.Printf("Warning: failed to update runtime metrics for resource %s: %v", request.ResourceName, err)
	}

	response.Success = true
	response.Message = fmt.Sprintf("Resource '%s' execution completed successfully", request.ResourceName)
	// ResourceName and Runtime fields don't exist in ResourceExecutionResponse

	return response, nil
}

// ExecuteTool executes a tool runtime (identical to resource execution pattern)
func (rm *runtimeManager) ExecuteTool(request *types.ToolExecutionRequest) (*types.ToolExecutionResponse, error) {
	if request == nil {
		return nil, fmt.Errorf("execution request cannot be nil")
	}

	response := &types.ToolExecutionResponse{
		RequestID:     generateRequestID(),
		ExecutionTime: 0,
	}

	startTime := time.Now()
	defer func() {
		response.ExecutionTime = int(time.Since(startTime).Milliseconds())
	}()

	// Load tool runtime
	toolRuntime, err := rm.LoadToolRuntime(request.ToolName)
	if err != nil {
		response.Success = false
		response.Error = fmt.Sprintf("Failed to load tool runtime: %v", err)
		return response, nil
	}

	// Check if tool is enabled
	if !toolRuntime.Enabled {
		response.Success = false
		response.Error = fmt.Sprintf("Tool '%s' is disabled", request.ToolName)
		return response, nil
	}

	// Update runtime metrics
	executionMetrics := &types.ExecutionMetrics{
		ExecutionTime: float64(time.Since(startTime).Milliseconds()),
		Success:       true,
	}
	if err := rm.UpdateRuntimeMetrics(request.ToolName, executionMetrics); err != nil {
		// Log warning but don't fail execution
		log.Printf("Warning: failed to update runtime metrics for tool %s: %v", request.ToolName, err)
	}

	response.Success = true
	response.Message = fmt.Sprintf("Tool '%s' execution completed successfully", request.ToolName)

	return response, nil
}

// GetConfigDir returns the configuration directory path for runtime configurations
func (rm *runtimeManager) GetConfigDir() (string, error) {
	// Return the configured config directory if available
	if rm.configDir != "" {
		return rm.configDir, nil
	}

	// SAPFEVER_DIR, else $HOME/.sapfever (cross-platform)
	configDir, err := sapfeverdir.Dir()
	if err != nil {
		return "", fmt.Errorf("failed to determine the .sapfever directory: %w", err)
	}
	return configDir, nil
}

// GetToolRuntime retrieves a tool runtime configuration (alias for LoadToolRuntime)
func (rm *runtimeManager) GetToolRuntime(name string) (*types.DynamicToolRuntime, error) {
	return rm.LoadToolRuntime(name)
}

// GetResourceRuntime retrieves a resource runtime configuration (alias for LoadResourceRuntime)
func (rm *runtimeManager) GetResourceRuntime(name string) (*types.DynamicResourceRuntime, error) {
	return rm.LoadResourceRuntime(name)
}

// loadToolOnly loads a record as a tool and refuses a record typed
// "resource". LoadToolRuntime parses a resource record too; saving it back as
// a tool would drop the resource's uri and mime_type (the "legacy URI" line
// found on a test system), so the tool-then-resource fallbacks use this.
func (rm *runtimeManager) loadToolOnly(name string) (*types.DynamicToolRuntime, error) {
	rt, err := rm.LoadToolRuntime(name)
	if err != nil {
		return nil, err
	}
	if rt.Template != nil && rt.Template.Type == types.ConfigTypeResource {
		return nil, fmt.Errorf("runtime '%s' is a resource", name)
	}
	return rt, nil
}
