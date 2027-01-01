// SPDX-License-Identifier: Apache-2.0

package managers

import (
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
	"github.com/sapfever/sapf-cli-mcp/internal/sap"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/classauthor"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
)

// CLIManager interface defines operations for CLI-specific tool management
type CLIManager interface {
	// Tool operations
	CreateTool(request *types.ToolCreationRequest) (*types.ToolCreationResponse, error)
	UpdateTool(request *types.ToolUpdateRequest) (*types.ToolUpdateResponse, error)
	DeleteTool(name string, clientType types.ClientType) error
	ListTools(filters *types.ToolListFilters, clientType types.ClientType) (*types.ToolListResponse, error)
	ExecuteTool(request *types.ToolExecutionRequest) (*types.ToolExecutionResponse, error)
	GetDynamicTool(name string, clientType types.ClientType) (*types.DynamicToolInfo, error)

	// Resource operations
	CreateResource(request *types.ResourceCreationRequest) (*types.ResourceCreationResponse, error)
	UpdateResource(request *types.ResourceUpdateRequest) (*types.ResourceUpdateResponse, error)
	ExecuteResource(request *types.ResourceExecutionRequest) (*types.ResourceExecutionResponse, error)
	DeleteResource(name string, clientType types.ClientType) error
	GetDynamicResource(name string, clientType types.ClientType) (*types.DynamicResourceInfo, error)

	// CLI-specific validation operations (ABAP validation for CLI, not MCP)
	ValidateABAPSource(sourceCode string, objectType, objectName string, clientType types.ClientType) (*types.ValidationResult, error)
	DeployABAPSource(sourceCode string, objectType, objectName string, clientType types.ClientType) (*types.DeploymentResult, error)

	// Template operations
	LoadTemplate(filePath string, templateType types.DynamicConfigType) (interface{}, error)
	ValidateTemplate(templateData interface{}, templateType types.DynamicConfigType) (*types.ValidationResult, error)

	// System operations
	GetSystemInfo(clientType types.ClientType) (map[string]interface{}, error)
	TestConnection(clientType types.ClientType) error

	// Configuration operations
	GetConfigFilePath(customPath string) (string, error)
	LoadConfig(configPath string) (map[string]interface{}, error)

	// Connection management operations
	CreateSAPManager(config *sap.ConnectionConfig, verbose, debug bool) (SAPManagerInterface, *sap.Connection, *InfrastructureInfo, error)
	// CreateHTTPSAPManager is the HTTP counterpart: handshake first, a typed
	// error on failure, class authoring over ADT.
	CreateHTTPSAPManager(cfg httpconn.Config, opts classauthor.Options, debug bool) (SAPManagerInterface, SessionConn, *InfrastructureInfo, error)

	// Display formatting operations
	FormatToolExecutionOutput(toolName string, response *types.ToolExecutionResponse, verbose, debug bool) string
	FormatResourceExecutionOutput(resourceName string, response *types.ResourceExecutionResponse, verbose, debug bool) string
}

// cliManager implements the CLIManager interface
type cliManager struct {
	templateManager TemplateManager
	runtimeManager  RuntimeManager
	sapManager      SAPManagerInterface
	config          *CLIConfig
}

// CLIConfig represents configuration for CLI operations
type CLIConfig struct {
	DefaultSystem    string                  `json:"default_system"`
	Systems          map[string]SAPSystem    `json:"systems"`
	ValidationConfig *types.ValidationConfig `json:"validation_config"`
	ConfigDir        string                  `json:"config_dir"`
	LogLevel         string                  `json:"log_level"`
	Debug            bool                    `json:"debug"`
}

// SAPSystem represents SAP system configuration
type SAPSystem struct {
	Host     string `json:"host"`
	Sysnr    string `json:"sysnr"`
	SystemID string `json:"system_id"`
	User     string `json:"user"`
	Pass     string `json:"pass"`
	Lang     string `json:"lang"`
	Client   string `json:"client"`
}

// SAPManager interface is now defined in sap_manager.go as SAPManagerInterface

// NewCLIManager creates a new CLI manager instance
func NewCLIManager(templateManager TemplateManager, runtimeManager RuntimeManager, sapManager SAPManagerInterface, config *CLIConfig) CLIManager {
	if config == nil {
		// Default configuration
		var homeDir string
		if h := os.Getenv("HOME"); h != "" {
			homeDir = h
		} else if h, err := os.UserHomeDir(); err == nil {
			homeDir = h
		} else {
			log.Printf("Warning: failed to get user home directory: %v", err)
			homeDir = "/tmp"
		}

		config = &CLIConfig{
			DefaultSystem: "",
			Systems:       make(map[string]SAPSystem),
			ValidationConfig: &types.ValidationConfig{
				Level:              types.ValidationLevelEnhanced,
				IncludeWarnings:    true,
				StrictMode:         false,
				MaxIssues:          100,
				Timeout:            30,
				BreakOnError:       false,
				CacheResults:       true,
				CacheTTL:           60,
				ParallelValidation: false,
				MaxConcurrency:     4,
				Debug:              false,
				ReportFormat:       "JSON",
				IncludeSource:      true,
				IncludeContext:     true,
				IncludeMetrics:     true,
			},
			ConfigDir: sapfeverdirOrDefault(homeDir),
			LogLevel:  "INFO",
			Debug:     false,
		}
	}

	return &cliManager{
		templateManager: templateManager,
		runtimeManager:  runtimeManager,
		sapManager:      sapManager,
		config:          config,
	}
}

// CreateTool creates a new dynamic tool using the CLI workflow
func (cm *cliManager) CreateTool(request *types.ToolCreationRequest) (*types.ToolCreationResponse, error) {
	if request == nil {
		return nil, fmt.Errorf("creation request cannot be nil")
	}

	// Validate request context
	if request.ExecutionContext == nil {
		return nil, fmt.Errorf("execution context is required")
	}

	// CLI-specific: Validate ABAP source code if provided and SAP manager is available
	// TEMPORARILY DISABLED: Skipping validation to test 3-page deployment issue
	// The validation step has a bug with exactly 3 pages of input
	/*
		if request.SourceCode != "" && cm.sapManager != nil {
			validationResult, err := cm.ValidateABAPSource(
				request.SourceCode,
				request.DeploymentSettings.ObjectType,
				request.DeploymentSettings.ObjectName,
				request.ExecutionContext.ClientType,
			)
			if err != nil {
				return &types.ToolCreationResponse{
					Success:   false,
					Error:     fmt.Sprintf("ABAP validation failed: %v", err),
					RequestID: generateRequestID(),
				}, nil
			}

			if !validationResult.Valid {
				return &types.ToolCreationResponse{
					Success:          false,
					Error:            fmt.Sprintf("ABAP validation failed: %d errors found", validationResult.Summary.ErrorCount),
					ValidationResult: validationResult,
					RequestID:        generateRequestID(),
				}, nil
			}
		}
	*/
	// Temporary: Log that validation is skipped
	if cm.config.Debug {
		log.Println("⚠️ ABAP validation temporarily disabled for debugging 3-page issue")
	}

	// CLI-specific: Deploy ABAP source code if auto-deployment is enabled and SAP manager is available
	var deployedSystemID string
	if request.DeploymentSettings != nil && request.DeploymentSettings.AutoDeploy && request.SourceCode != "" && cm.sapManager != nil {
		debugMode := cm.config.Debug
		deploymentResult, err := cm.sapManager.CreateABAP(
			request.SourceCode,
			request.DeploymentSettings.ObjectType,
			request.DeploymentSettings.ObjectName,
			debugMode,
		)
		if err != nil {
			if userFacing(err) {
				return nil, err
			}
			return &types.ToolCreationResponse{
				Success:   false,
				Error:     fmt.Sprintf("ABAP deployment failed: %v", err),
				RequestID: generateRequestID(),
			}, nil
		}

		if !deploymentResult.Success {
			return &types.ToolCreationResponse{
				Success:          false,
				Error:            fmt.Sprintf("ABAP deployment failed: %s", deploymentResult.Error),
				DeploymentResult: deploymentResult,
				RequestID:        generateRequestID(),
			}, nil
		}

		// Get the configured system ID (for example "DEV")
		if cm.sapManager != nil {
			deployedSystemID = cm.sapManager.GetFullSystemID()
		}
	}

	// Use runtime manager to create the tool
	response, err := cm.runtimeManager.CreateToolRuntime(request)
	if err != nil {
		return nil, err
	}

	// If deployment succeeded, explicitly update deployment status in runtime JSON
	if response.Success && deployedSystemID != "" && request.Template != nil {
		deploymentStatus := types.SystemDeploymentStatus{
			SystemID:       deployedSystemID, // Actual SAP system ID like "DEV"
			User:           request.ExecutionContext.UserID,
			LastDeployment: time.Now(),
			Status:         "DEPLOYED",
			Version:        request.Template.Version,
			ProgramName:    request.Template.SAPProgram,
			DeployedBy:     "cli",
			AutoDeployment: false, // CLI deployment, not MCP auto-deployment
		}

		// Update deployment status in the runtime JSON file
		if updateErr := cm.runtimeManager.UpdateDeploymentStatus(
			request.Template.Name,
			deployedSystemID,
			deploymentStatus,
		); updateErr != nil {
			// Log warning but don't fail the operation
			log.Printf("Warning: failed to update deployment status for %s on %s: %v",
				request.Template.Name, deployedSystemID, updateErr)
		}
	}

	return response, nil
}

// UpdateTool updates an existing dynamic tool
func (cm *cliManager) UpdateTool(request *types.ToolUpdateRequest) (*types.ToolUpdateResponse, error) {
	if request == nil {
		return nil, fmt.Errorf("update request cannot be nil")
	}

	// Validate request context
	if request.ExecutionContext == nil {
		return nil, fmt.Errorf("execution context is required")
	}

	// CLI-specific: Validate ABAP source code if provided
	// TEMPORARILY DISABLED: Skipping validation to test 3-page deployment issue
	/*
		if request.SourceCode != nil && *request.SourceCode != "" {
			validationResult, err := cm.ValidateABAPSource(
				*request.SourceCode,
				request.DeploymentSettings.ObjectType,
				request.DeploymentSettings.ObjectName,
				request.ExecutionContext.ClientType,
			)
			if err != nil {
				return &types.ToolUpdateResponse{
					Success:   false,
					Error:     fmt.Sprintf("ABAP validation failed: %v", err),
					RequestID: generateRequestID(),
				}, nil
			}

			if !validationResult.Valid {
				return &types.ToolUpdateResponse{
					Success:          false,
					Error:            fmt.Sprintf("ABAP validation failed: %d errors found", validationResult.Summary.ErrorCount),
					ValidationResult: validationResult,
					RequestID:        generateRequestID(),
				}, nil
			}
		}
	*/

	// CLI-specific: Deploy ABAP source code if auto-deployment is enabled and SAP manager is available
	var deployedSystemID string
	if request.DeploymentSettings != nil && request.DeploymentSettings.AutoDeploy && request.SourceCode != nil && *request.SourceCode != "" && cm.sapManager != nil {
		// Use UpdateABAP for update operations
		debugMode := cm.config.Debug
		deploymentResult, err := cm.sapManager.UpdateABAP(
			*request.SourceCode,
			request.DeploymentSettings.ObjectType,
			request.DeploymentSettings.ObjectName,
			debugMode,
		)
		if err != nil {
			if userFacing(err) {
				return nil, err
			}
			return &types.ToolUpdateResponse{
				Success:   false,
				Error:     fmt.Sprintf("ABAP deployment failed: %v", err),
				RequestID: generateRequestID(),
			}, nil
		}

		if !deploymentResult.Success {
			return &types.ToolUpdateResponse{
				Success:          false,
				Error:            fmt.Sprintf("ABAP deployment failed: %s", deploymentResult.Error),
				DeploymentResult: deploymentResult,
				RequestID:        generateRequestID(),
			}, nil
		}

		// Get the configured system ID (for example "DEV")
		if cm.sapManager != nil {
			deployedSystemID = cm.sapManager.GetFullSystemID()
		}
	}

	// Use runtime manager to update the tool
	response, err := cm.runtimeManager.UpdateToolRuntime(request)
	if err != nil {
		return nil, err
	}

	// If deployment succeeded, explicitly update deployment status in runtime JSON
	if response.Success && deployedSystemID != "" && request.Template != nil {
		deploymentStatus := types.SystemDeploymentStatus{
			SystemID:       deployedSystemID, // Actual SAP system ID like "DEV"
			User:           request.ExecutionContext.UserID,
			LastDeployment: time.Now(),
			Status:         "DEPLOYED",
			Version:        request.Template.Version,
			ProgramName:    request.Template.SAPProgram,
			DeployedBy:     "cli",
			AutoDeployment: false, // CLI deployment, not MCP auto-deployment
		}

		// Update deployment status in the runtime JSON file
		if updateErr := cm.runtimeManager.UpdateDeploymentStatus(
			request.Name,
			deployedSystemID,
			deploymentStatus,
		); updateErr != nil {
			// Log warning but don't fail the operation
			log.Printf("Warning: failed to update deployment status for %s on %s: %v",
				request.Name, deployedSystemID, updateErr)
		}
	}

	return response, nil
}

// DeleteTool deletes a dynamic tool
func (cm *cliManager) DeleteTool(name string, clientType types.ClientType) error {
	if name == "" {
		return fmt.Errorf("tool name cannot be empty")
	}

	// Use runtime manager to delete the tool
	return cm.runtimeManager.DeleteToolRuntime(name)
}

// ListTools lists dynamic tools with filtering
func (cm *cliManager) ListTools(filters *types.ToolListFilters, clientType types.ClientType) (*types.ToolListResponse, error) {

	// Use runtime manager to list tools
	return cm.runtimeManager.ListToolRuntimes(filters)
}

// ExecuteTool executes a dynamic tool (wrapper that delegates to RuntimeManager + SAPManager)
func (cm *cliManager) ExecuteTool(request *types.ToolExecutionRequest) (*types.ToolExecutionResponse, error) {
	if request == nil {
		return nil, fmt.Errorf("execution request cannot be nil")
	}
	callStart := time.Now()

	// Step 1: Delegate to RuntimeManager for runtime management
	response, err := cm.runtimeManager.ExecuteTool(request)
	if err != nil {
		if userFacing(err) {
			return nil, err
		}
		return nil, fmt.Errorf("runtime manager execution failed: %w", err)
	}

	// If runtime manager failed, return its response
	if !response.Success {
		return response, nil
	}

	// Step 2: Load tool runtime for SAP execution
	toolRuntime, err := cm.runtimeManager.LoadToolRuntime(request.ToolName)
	if err != nil {
		response.Success = false
		response.Error = fmt.Sprintf("Failed to load tool runtime: %v", err)
		return response, nil
	}

	// Step 3: Convert parameters to SAP format
	var sapParams []sap.Parameter
	for name, value := range request.Parameters {
		sapParams = append(sapParams, sap.Parameter{
			Name:  name,
			Value: fmt.Sprintf("%v", value),
		})
	}

	// Step 4: Execute tool using SAPManager
	var sapResult *sap.ZBAPIResponse
	if toolRuntime.Template.SAPProgram != "" && toolRuntime.Template.SAPSubroutine != "" {
		// Use program/subroutine approach
		sapResult, err = cm.sapManager.ExecuteProgram(
			request.ExecutionContext.SystemID,
			toolRuntime.Template.SAPProgram,
			toolRuntime.Template.SAPSubroutine,
			sapParams,
		)
	} else if toolRuntime.Template.SAPClass != "" && toolRuntime.Template.SAPMethod != "" {
		// Use class/method approach
		sapResult, err = cm.sapManager.ExecuteClass(
			request.ExecutionContext.SystemID,
			toolRuntime.Template.SAPClass,
			toolRuntime.Template.SAPMethod,
			sapParams,
		)
	} else {
		response.Success = false
		response.Error = "No valid SAP integration configuration found"
		return response, nil
	}

	// The real duration of the whole call (it used to be the runtime
	response.ExecutionTime = int(time.Since(callStart).Milliseconds())
	response.DebugInfo = map[string]interface{}{"transport": cm.transportLabel()}
	if err != nil {
		if userFacing(err) {
			return nil, err
		}
		response.Success = false
		response.Error = failureText(err)
		return response, nil
	}

	// Step 5: Success - populate response with SAP result
	response.Success = true
	response.Result = sapResult
	response.Message = fmt.Sprintf("Tool '%s' executed successfully", request.ToolName)

	// Include debug information if available
	if sapResult != nil && sapResult.Structured != nil {
		response.DebugInfo["sap_status"] = sapResult.Structured.Status
		response.DebugInfo["tool_name"] = request.ToolName
		response.DebugInfo["parameters"] = request.Parameters
	}

	return response, nil
}

// CreateResource creates a new dynamic resource
func (cm *cliManager) CreateResource(request *types.ResourceCreationRequest) (*types.ResourceCreationResponse, error) {
	if request == nil {
		return nil, fmt.Errorf("creation request cannot be nil")
	}

	// Validate request context
	if request.ExecutionContext == nil {
		return nil, fmt.Errorf("execution context is required")
	}

	// CLI-specific: Validate ABAP source code if provided and SAP manager is available
	if request.SourceCode != "" && cm.sapManager != nil {
		validationResult, err := cm.ValidateABAPSource(
			request.SourceCode,
			request.DeploymentSettings.ObjectType,
			request.DeploymentSettings.ObjectName,
			request.ExecutionContext.ClientType,
		)
		if err != nil {
			return &types.ResourceCreationResponse{
				Success:   false,
				Error:     fmt.Sprintf("ABAP validation failed: %v", err),
				RequestID: generateRequestID(),
			}, nil
		}

		if !validationResult.Valid {
			return &types.ResourceCreationResponse{
				Success:          false,
				Error:            fmt.Sprintf("ABAP validation failed: %d errors found", validationResult.Summary.ErrorCount),
				ValidationResult: validationResult,
				RequestID:        generateRequestID(),
			}, nil
		}
	}

	// CLI-specific: Deploy ABAP source code if auto-deployment is enabled and SAP manager is available
	var deployed *types.DeploymentResult
	if request.DeploymentSettings != nil && request.DeploymentSettings.AutoDeploy && request.SourceCode != "" && cm.sapManager != nil {
		debugMode := cm.config.Debug
		deploymentResult, err := cm.sapManager.CreateABAP(
			request.SourceCode,
			request.DeploymentSettings.ObjectType,
			request.DeploymentSettings.ObjectName,
			debugMode,
		)
		if err != nil {
			if userFacing(err) {
				return nil, err
			}
			return &types.ResourceCreationResponse{
				Success:   false,
				Error:     fmt.Sprintf("ABAP deployment failed: %v", err),
				RequestID: generateRequestID(),
			}, nil
		}

		if !deploymentResult.Success {
			return &types.ResourceCreationResponse{
				Success:          false,
				Error:            fmt.Sprintf("ABAP deployment failed: %s", deploymentResult.Error),
				DeploymentResult: deploymentResult,
				RequestID:        generateRequestID(),
			}, nil
		}
		deployed = deploymentResult
	}

	// Use runtime manager to create the resource; the deployment result goes
	// with the answer so the caller can tell "deployed" from "record only".
	response, err := cm.runtimeManager.CreateResourceRuntime(request)
	if err == nil && response != nil && deployed != nil {
		response.DeploymentResult = deployed
	}
	return response, err
}

// DeleteResource deletes a dynamic resource
func (cm *cliManager) DeleteResource(name string, clientType types.ClientType) error {
	if name == "" {
		return fmt.Errorf("resource name cannot be empty")
	}

	// Use runtime manager to delete the resource
	return cm.runtimeManager.DeleteResourceRuntime(name)
}

// UpdateResource updates an existing dynamic resource (wrapper that delegates to RuntimeManager + SAPManager)
func (cm *cliManager) UpdateResource(request *types.ResourceUpdateRequest) (*types.ResourceUpdateResponse, error) {
	if request == nil {
		return nil, fmt.Errorf("update request cannot be nil")
	}

	// Step 1: Delegate to RuntimeManager for runtime updates
	response, err := cm.runtimeManager.UpdateResourceRuntime(request)
	if err != nil {
		return nil, fmt.Errorf("runtime manager update failed: %w", err)
	}

	// If runtime manager failed, return its response
	if !response.Success {
		return response, nil
	}

	// Step 2: Deploy ABAP source code if provided and auto-deployment is enabled
	if request.DeploymentSettings != nil && request.DeploymentSettings.AutoDeploy && request.SourceCode != nil && *request.SourceCode != "" {
		// First validate the ABAP source code using CLI validation method
		validationResult, err := cm.ValidateABAPSource(
			*request.SourceCode,
			request.DeploymentSettings.ObjectType,
			request.DeploymentSettings.ObjectName,
			request.ExecutionContext.ClientType,
		)
		if err != nil {
			if userFacing(err) {
				return nil, err
			}
			response.Success = false
			response.Error = fmt.Sprintf("ABAP validation failed: %v", err)
			return response, nil
		}

		if !validationResult.Valid {
			response.Success = false
			errorMsg := "ABAP validation failed"
			if validationResult.Summary != nil && validationResult.Summary.ErrorCount > 0 {
				errorMsg = fmt.Sprintf("ABAP validation failed with %d errors", validationResult.Summary.ErrorCount)
			}
			response.Error = errorMsg
			response.ValidationResult = validationResult
			return response, nil
		}

		// Only proceed with update if validation passed
		debugMode := cm.config.Debug
		objectType := request.DeploymentSettings.ObjectType
		if objectType == "" {
			objectType = "PROG"
		}
		deploymentResult, err := cm.sapManager.UpdateABAP(*request.SourceCode, objectType, request.DeploymentSettings.ObjectName, debugMode)
		if err != nil {
			if userFacing(err) {
				return nil, err
			}
			response.Success = false
			response.Error = fmt.Sprintf("ABAP deployment failed: %v", err)
			return response, nil
		}

		if !deploymentResult.Success {
			response.Success = false
			response.Error = fmt.Sprintf("ABAP deployment failed: %s", deploymentResult.Error)
			return response, nil
		}

		response.DeploymentResult = deploymentResult
	}

	return response, nil
}

// ExecuteResource executes a dynamic resource (wrapper that delegates to RuntimeManager + SAPManager)
func (cm *cliManager) ExecuteResource(request *types.ResourceExecutionRequest) (*types.ResourceExecutionResponse, error) {
	if request == nil {
		return nil, fmt.Errorf("execution request cannot be nil")
	}
	callStart := time.Now()

	// Step 1: Delegate to RuntimeManager for runtime management
	response, err := cm.runtimeManager.ExecuteResource(request)
	if err != nil {
		return nil, fmt.Errorf("runtime manager execution failed: %w", err)
	}

	// If runtime manager failed, return its response
	if !response.Success {
		return response, nil
	}

	// Step 2: Load resource runtime for SAP execution
	resourceRuntime, err := cm.runtimeManager.LoadResourceRuntime(request.ResourceName)
	if err != nil {
		response.Success = false
		response.Error = fmt.Sprintf("Failed to load resource runtime: %v", err)
		return response, nil
	}

	// Step 3: Convert parameters to SAP format
	var sapParams []sap.Parameter
	for name, value := range request.Parameters {
		sapParams = append(sapParams, sap.Parameter{
			Name:  name,
			Value: fmt.Sprintf("%v", value),
		})
	}

	// Step 4: Execute resource using SAPManager
	var sapResult *sap.ZBAPIResponse
	if resourceRuntime.Template.SAPProgram != "" && resourceRuntime.Template.SAPSubroutine != "" {
		// Use program/subroutine approach
		sapResult, err = cm.sapManager.ExecuteProgram(
			request.ExecutionContext.SystemID,
			resourceRuntime.Template.SAPProgram,
			resourceRuntime.Template.SAPSubroutine,
			sapParams,
		)
	} else if resourceRuntime.Template.SAPClass != "" && resourceRuntime.Template.SAPMethod != "" {
		// Use class/method approach
		sapResult, err = cm.sapManager.ExecuteClass(
			request.ExecutionContext.SystemID,
			resourceRuntime.Template.SAPClass,
			resourceRuntime.Template.SAPMethod,
			sapParams,
		)
	} else {
		response.Success = false
		response.Error = "No valid SAP integration configuration found"
		return response, nil
	}

	response.ExecutionTime = int(time.Since(callStart).Milliseconds())
	if response.DebugInfo == nil {
		response.DebugInfo = map[string]interface{}{}
	}
	response.DebugInfo["transport"] = cm.transportLabel()
	if err != nil {
		if userFacing(err) {
			return nil, err
		}
		response.Success = false
		response.Error = failureText(err)
		return response, nil
	}

	// Step 5: Success - populate response with SAP result
	response.Success = true
	response.Result = sapResult
	response.Message = fmt.Sprintf("Resource '%s' executed successfully", request.ResourceName)

	// Include debug information if available
	if sapResult != nil && sapResult.Structured != nil {
		response.DebugInfo["sap_status"] = sapResult.Structured.Status
		response.DebugInfo["resource_name"] = request.ResourceName
		response.DebugInfo["parameters"] = request.Parameters
	}

	return response, nil
}

// ValidateABAPSource validates ABAP source code (CLI-specific operation)
func (cm *cliManager) ValidateABAPSource(sourceCode string, objectType, objectName string, clientType types.ClientType) (*types.ValidationResult, error) {
	if sourceCode == "" {
		return nil, fmt.Errorf("source code cannot be empty")
	}

	// Use SAP manager for real validation
	if cm.sapManager == nil {
		return nil, fmt.Errorf("SAP manager not available")
	}

	// Call real SAP validation with debug based on CLI config
	debugMode := cm.config.Debug
	return cm.sapManager.ValidateABAP(sourceCode, objectType, objectName, debugMode)
}

// DeployABAPSource deploys ABAP source code (CLI-specific operation)
func (cm *cliManager) DeployABAPSource(sourceCode string, objectType, objectName string, clientType types.ClientType) (*types.DeploymentResult, error) {
	if sourceCode == "" {
		return nil, fmt.Errorf("source code cannot be empty")
	}

	// Use SAP manager for real deployment
	if cm.sapManager == nil {
		return nil, fmt.Errorf("SAP manager not available")
	}

	// Call real SAP deployment with debug based on CLI config
	debugMode := cm.config.Debug
	return cm.sapManager.CreateABAP(sourceCode, objectType, objectName, debugMode)
}

// LoadTemplate loads a template from file
func (cm *cliManager) LoadTemplate(filePath string, templateType types.DynamicConfigType) (interface{}, error) {
	switch templateType {
	case types.ConfigTypeTool:
		return cm.templateManager.LoadToolTemplate(filePath)
	case types.ConfigTypeResource:
		return cm.templateManager.LoadResourceTemplate(filePath)
	default:
		return nil, fmt.Errorf("unsupported template type: %s", templateType)
	}
}

// ValidateTemplate validates a template
func (cm *cliManager) ValidateTemplate(templateData interface{}, templateType types.DynamicConfigType) (*types.ValidationResult, error) {
	switch templateType {
	case types.ConfigTypeTool:
		if toolTemplate, ok := templateData.(*types.DynamicToolTemplate); ok {
			return cm.templateManager.ValidateToolTemplate(toolTemplate)
		}
		return nil, fmt.Errorf("invalid tool template type")
	case types.ConfigTypeResource:
		if resourceTemplate, ok := templateData.(*types.DynamicResourceTemplate); ok {
			return cm.templateManager.ValidateResourceTemplate(resourceTemplate)
		}
		return nil, fmt.Errorf("invalid resource template type")
	default:
		return nil, fmt.Errorf("unsupported template type: %s", templateType)
	}
}

// GetSystemInfo gets SAP system information
func (cm *cliManager) GetSystemInfo(clientType types.ClientType) (map[string]interface{}, error) {

	// Use SAP manager to get system info
	systemID := cm.config.DefaultSystem
	if systemID == "" {
		return nil, fmt.Errorf("no default system configured")
	}

	return cm.sapManager.GetSystemInfo(systemID)
}

// TestConnection tests SAP connection
func (cm *cliManager) TestConnection(clientType types.ClientType) error {

	// Use SAP manager to test connection
	systemID := cm.config.DefaultSystem
	if systemID == "" {
		return fmt.Errorf("no default system configured")
	}

	return cm.sapManager.TestConnection(systemID)
}

// FormatToolExecutionOutput formats tool execution output for CLI display
func (cm *cliManager) FormatToolExecutionOutput(toolName string, response *types.ToolExecutionResponse, verbose, debug bool) string {
	duration := time.Millisecond * time.Duration(response.ExecutionTime)

	// Debug mode: show raw RFC communication details
	if debug {
		return cm.formatDebugOutput(toolName, response, duration)
	}

	// Smart output logic based on verbose mode and error detection
	if verbose {
		// Verbose mode: show comprehensive output with all metadata
		return cm.formatTabularOutput(toolName, response.Result, duration, response.Success, response.Error, response.OutputMessages)
	}

	// Default mode: check for RESULT content and error messages
	if response.Result != nil {
		if zbapiResp, ok := response.Result.(*sap.ZBAPIResponse); ok && zbapiResp != nil {
			// Check for error messages in ET_MESSAGES
			hasErrorMessages := cm.hasErrorMessages(zbapiResp)

			// Extract RESULT content
			resultContent := cm.extractResultContent(zbapiResp)

			// E, A, X, W and S messages are shown after the result;
			// I, T, D and P only with --debug (the debug block shows them all).
			shown := visibleMessages(zbapiResp.Messages)
			if hasErrorMessages || len(shown) > 0 {
				return cm.formatResultWithMessages(resultContent, shown)
			} else if resultContent != "" {
				// Show clean RESULT content only
				return cm.formatResultOnly(resultContent)
			}
		}
	}

	// Fallback to verbose output if no RESULT found
	return cm.formatTabularOutput(toolName, response.Result, duration, response.Success, response.Error, response.OutputMessages)
}

// hasErrorMessages checks if ET_MESSAGES contains any 'E' type messages
func (cm *cliManager) hasErrorMessages(zbapiResp *sap.ZBAPIResponse) bool {
	for _, msg := range zbapiResp.Messages {
		if msg.Type == "E" {
			return true
		}
	}
	return false
}

// extractResultContent extracts and formats the RESULT parameter content
func (cm *cliManager) extractResultContent(zbapiResp *sap.ZBAPIResponse) string {
	// Check structured data first
	if zbapiResp.Structured != nil && zbapiResp.Structured.Data != nil {
		// Parse the structured data to extract the most relevant field
		var structuredData interface{}
		if err := json.Unmarshal(zbapiResp.Structured.Data, &structuredData); err == nil {
			if dataMap, ok := structuredData.(map[string]interface{}); ok {
				// Check if there's a DATA field with array content (like source code)
				if dataField, exists := dataMap["DATA"]; exists {
					if dataArray, ok := dataField.([]interface{}); ok && len(dataArray) > 0 {
						// Check if it's an array of strings
						if _, isString := dataArray[0].(string); isString {
							// Return just the array as JSON for clean formatting
							if arrayJSON, err := json.Marshal(dataArray); err == nil {
								return string(arrayJSON)
							}
						}
					}
				}
			}
		}
		// Fallback to original behavior
		return string(zbapiResp.Structured.Data)
	}

	// Check decompressed parameter arrays for RESULT
	if zbapiResp.Decompressed != "" {
		var params []sap.Parameter
		if err := json.Unmarshal([]byte(zbapiResp.Decompressed), &params); err == nil {
			for _, param := range params {
				if param.Name == "RESULT" {
					return param.Value
				}
			}
		}
	}

	return ""
}

// formatResultOnly formats clean RESULT content without any decorations
func (cm *cliManager) formatResultOnly(resultContent string) string {
	if resultContent == "" {
		return ""
	}

	// Try to parse as JSON for pretty printing
	var jsonData interface{}
	if err := json.Unmarshal([]byte(resultContent), &jsonData); err == nil {
		// Check if it's an array
		if arr, ok := jsonData.([]interface{}); ok && len(arr) > 0 {
			// Check if it's an array of strings (pre-formatted text)
			if _, ok := arr[0].(string); ok {
				// Format as clean text lines
				return cm.formatStringArray(arr)
			} else {
				// Format as table (array of objects)
				return cm.formatJSONAsTable(arr)
			}
		} else {
			// Format as key-value pairs or simple output
			formatted, _ := json.MarshalIndent(jsonData, "", "  ")
			return string(formatted)
		}
	}

	// If not valid JSON, return as-is
	return resultContent
}

// formatResultWithMessages formats RESULT content along with all messages
func (cm *cliManager) formatResultWithMessages(resultContent string, messages []sap.ZBAPIMessage) string {
	var output strings.Builder

	// Show RESULT content first
	if resultContent != "" {
		resultOutput := cm.formatResultOnly(resultContent)
		if resultOutput != "" {
			output.WriteString(resultOutput)
			output.WriteString("\n")
		}
	}

	// Show messages section
	if len(messages) > 0 {
		output.WriteString("\nMessages:\n")
		for _, msg := range messages {
			msgType := msg.Type
			switch msgType {
			case "E", "A", "X":
				output.WriteString("✗ " + msg.Message + "\n")
			case "W":
				output.WriteString("⚠ " + msg.Message + "\n")
			case "I":
				output.WriteString("ℹ " + msg.Message + "\n")
			case "S":
				output.WriteString("✓ " + msg.Message + "\n")
			default:
				output.WriteString(msg.Message + "\n")
			}
		}
	}

	return output.String()
}

// formatStringArray formats an array of strings as clean text lines
func (cm *cliManager) formatStringArray(data []interface{}) string {
	var output strings.Builder

	for _, item := range data {
		if str, ok := item.(string); ok {
			output.WriteString(str + "\n")
		}
	}

	// Remove trailing newline if present
	result := output.String()
	if len(result) > 0 && result[len(result)-1] == '\n' {
		result = result[:len(result)-1]
	}

	return result
}

// formatJSONAsTable formats an array of objects as a table
func (cm *cliManager) formatJSONAsTable(data []interface{}) string {
	if len(data) == 0 {
		return ""
	}

	// Get column headers from the first object
	firstObj, ok := data[0].(map[string]interface{})
	if !ok {
		// Not an object array, return JSON format
		formatted, _ := json.MarshalIndent(data, "", "  ")
		return string(formatted)
	}

	// Extract column names
	var columns []string
	for key := range firstObj {
		columns = append(columns, key)
	}
	sort.Strings(columns) // Sort for consistent output

	// Create table output
	var output strings.Builder

	// Header row
	output.WriteString(strings.Join(columns, "\t") + "\n")

	// Data rows
	for _, item := range data {
		if obj, ok := item.(map[string]interface{}); ok {
			var row []string
			for _, col := range columns {
				value := ""
				if val, exists := obj[col]; exists && val != nil {
					value = fmt.Sprintf("%v", val)
				}
				row = append(row, value)
			}
			output.WriteString(strings.Join(row, "\t") + "\n")
		}
	}

	return output.String()
}

// FormatResourceExecutionOutput formats resource execution output for CLI display
func (cm *cliManager) FormatResourceExecutionOutput(resourceName string, response *types.ResourceExecutionResponse, verbose, debug bool) string {
	duration := time.Millisecond * time.Duration(response.ExecutionTime)

	// Debug mode: show raw RFC communication details
	if debug {
		return cm.formatDebugResourceOutput(resourceName, response, duration)
	}

	// Smart output logic based on verbose mode and error detection
	if verbose {
		// Verbose mode: show comprehensive output with all metadata
		return cm.formatTabularOutput(resourceName, response.Result, duration, response.Success, response.Error, response.OutputMessages)
	}

	// Default mode: check for RESULT content and error messages
	if response.Result != nil {
		if zbapiResp, ok := response.Result.(*sap.ZBAPIResponse); ok && zbapiResp != nil {
			// Check for error messages in ET_MESSAGES
			hasErrorMessages := cm.hasErrorMessages(zbapiResp)

			// Extract RESULT content
			resultContent := cm.extractResultContent(zbapiResp)

			// E, A, X, W and S messages are shown after the result;
			// I, T, D and P only with --debug (the debug block shows them all).
			shown := visibleMessages(zbapiResp.Messages)
			if hasErrorMessages || len(shown) > 0 {
				return cm.formatResultWithMessages(resultContent, shown)
			} else if resultContent != "" {
				// Show clean RESULT content only
				return cm.formatResultOnly(resultContent)
			}
		}
	}

	// Fallback to verbose output if no RESULT found
	return cm.formatTabularOutput(resourceName, response.Result, duration, response.Success, response.Error, response.OutputMessages)
}

// formatTabularOutput formats ZBAPI response in tabular format with decorations
func (cm *cliManager) formatTabularOutput(name string, result interface{}, duration time.Duration, success bool, errorMsg string, outputMessages []string) string {
	var output strings.Builder

	// Header - clean and professional for verbose mode
	output.WriteString(fmt.Sprintf("Tool: %s\n", name))
	output.WriteString(fmt.Sprintf("Execution Time: %v\n", duration))
	output.WriteString(strings.Repeat("-", 60) + "\n")

	// Extract SAP messages from the result for status determination
	var sapMessages []sap.ZBAPIMessage
	var hasErrors bool

	// Check if result is a ZBAPIResponse (which contains Messages)
	if zbapiResp, ok := result.(*sap.ZBAPIResponse); ok && zbapiResp != nil {
		sapMessages = zbapiResp.Messages

		// Use structured response if available, otherwise try to parse parameter arrays
		if zbapiResp.Structured != nil {
			result = zbapiResp.Structured
		} else if zbapiResp.Decompressed != "" {
			// Try to parse parameter arrays and create a pseudo-structured response
			var params []sap.Parameter
			if err := json.Unmarshal([]byte(zbapiResp.Decompressed), &params); err == nil {
				mainDataRaw, rawData, extractErr := cm.extractMeaningfulDataFromParams(params)
				if extractErr == nil && mainDataRaw != nil {
					// Convert rawData from map[string]interface{} to map[string]string
					rawDataStr := make(map[string]string)
					for key, value := range rawData {
						rawDataStr[key] = fmt.Sprintf("%v", value)
					}

					// Create a pseudo-structured response for consistent display
					pseudoStructured := &sap.ZBAPIStructuredResponse{
						Status:  "success",
						RawData: rawDataStr,
						Data:    mainDataRaw, // Use raw JSON message directly
					}

					result = pseudoStructured
				} else {
					// If parameter extraction fails, set result to nil to force fallback to parameter display
					result = nil
				}
				// Note: Removed fallback to params to ensure we don't fall back to parameter table display
			}
		}
	}

	// Determine status based on ET_MESSAGES
	for _, msg := range sapMessages {
		if msg.Type == "E" {
			hasErrors = true
			break
		}
	}

	// Also check for success field in result data (for tools that don't use ET_MESSAGES)
	var toolFailed bool
	if resultMap, ok := result.(map[string]interface{}); ok {
		if successVal, exists := resultMap["success"]; exists {
			if success, isBool := successVal.(bool); isBool && !success {
				toolFailed = true
			}
		}
	}

	// Check if result is a ZBAPIStructuredResponse
	if zbapi, ok := result.(*sap.ZBAPIStructuredResponse); ok {
		// Status - clean text without icons
		statusText := "SUCCESS"
		if hasErrors {
			statusText = "FAILURE"
		} else if toolFailed {
			statusText = "FAILURE"
		} else if zbapi.Status == "error" {
			statusText = "ERROR"
		} else if zbapi.Status == "paginated" {
			statusText = strings.ToUpper(zbapi.Status)
		}
		output.WriteString(fmt.Sprintf("Status: %s\n", statusText))

		// Result section
		if len(zbapi.Data) > 0 {
			output.WriteString("\nResult:\n")
			output.WriteString(strings.Repeat("-", 40) + "\n")

			// Try to parse data as JSON for better display
			var parsedData interface{}
			if err := json.Unmarshal(zbapi.Data, &parsedData); err == nil {
				// Check if this is a parameter array with a RESULT parameter
				if dataArray, ok := parsedData.([]interface{}); ok {
					// Check if this looks like a parameter array (objects with "name" and "value" fields)
					resultFound := false
					for _, item := range dataArray {
						if itemMap, ok := item.(map[string]interface{}); ok {
							if name, hasName := itemMap["name"]; hasName && name == "RESULT" {
								if valueInterface, hasValue := itemMap["value"]; hasValue {
									if value, ok := valueInterface.(string); ok {
										// Found RESULT parameter - parse and display only its content
										var parsedResult interface{}
										if err := json.Unmarshal([]byte(value), &parsedResult); err == nil {
											// Successfully parsed - format according to data type
											if resultArray, ok := parsedResult.([]interface{}); ok {
												// Array - use tabular formatting for business data
												output.WriteString(cm.formatTabularData(resultArray))
											} else if resultMap, ok := parsedResult.(map[string]interface{}); ok {
												// Object - use field formatting
												if len(resultMap) > 1 {
													output.WriteString(cm.formatMultipleFields(resultMap))
												} else {
													output.WriteString(cm.formatSingleField(resultMap))
												}
											} else {
												// Simple value - display directly
												output.WriteString(fmt.Sprintf("  %v\n", parsedResult))
											}
										} else {
											// Failed to parse as JSON - display as string
											output.WriteString(fmt.Sprintf("  %s\n", value))
										}
										resultFound = true
										break
									}
								}
							}
						}
					}

					// If no RESULT parameter found, treat as regular business data array
					if !resultFound {
						output.WriteString(cm.formatTabularData(dataArray))
					}
				} else if dataMap, ok := parsedData.(map[string]interface{}); ok {
					// Scenario 2: Multiple Fields - Object with multiple key-value pairs
					if len(dataMap) > 1 {
						output.WriteString(cm.formatMultipleFields(dataMap))
					} else {
						// Scenario 3: Single Field - Object with single key-value pair
						output.WriteString(cm.formatSingleField(dataMap))
					}
				} else {
					// Scenario 3: Single Value - Simple string or primitive type
					output.WriteString(cm.formatSingleValue(parsedData))
				}
			} else {
				// Fallback to string representation
				output.WriteString(fmt.Sprintf("  %s\n", string(zbapi.Data)))
			}
		}

		// Raw Result section (renamed from Raw Data)
		if len(zbapi.RawData) > 0 {
			output.WriteString("\nRaw Data:\n")
			output.WriteString(strings.Repeat("-", 40) + "\n")
			for key, value := range zbapi.RawData {
				output.WriteString(fmt.Sprintf("  • %-20s: %s\n", key, value))
			}
		}
	} else {
		// Fallback for non-ZBAPI responses - check if it's a parameter array with RESULT
		if result != nil {
			// Try to detect if this is a parameter array with a RESULT parameter
			if params, ok := result.([]sap.Parameter); ok {
				// Direct parameter array - look for RESULT parameter
				for i := range params {
					if params[i].Name == "RESULT" {
						// Parse and display only the RESULT content
						output.WriteString("\nResult:\n")
						output.WriteString(strings.Repeat("-", 40) + "\n")

						// Try to parse the RESULT value as JSON
						var parsedResult interface{}
						if err := json.Unmarshal([]byte(params[i].Value), &parsedResult); err == nil {
							// Successfully parsed - format according to data type
							if dataArray, ok := parsedResult.([]interface{}); ok {
								// Array - use tabular formatting
								output.WriteString(cm.formatTabularData(dataArray))
							} else if dataMap, ok := parsedResult.(map[string]interface{}); ok {
								// Object - use field formatting
								if len(dataMap) > 1 {
									output.WriteString(cm.formatMultipleFields(dataMap))
								} else {
									output.WriteString(cm.formatSingleField(dataMap))
								}
							} else {
								// Simple value - display directly
								output.WriteString(fmt.Sprintf("  %v\n", parsedResult))
							}
						} else {
							// Failed to parse as JSON - display as string
							output.WriteString(fmt.Sprintf("  %s\n", params[i].Value))
						}
						return output.String()
					}
				}
			} else if dataArray, ok := result.([]interface{}); ok {
				// Check if it's an array of parameter-like objects
				for _, item := range dataArray {
					if itemMap, ok := item.(map[string]interface{}); ok {
						if name, hasName := itemMap["name"]; hasName && name == "RESULT" {
							if valueInterface, hasValue := itemMap["value"]; hasValue {
								if value, ok := valueInterface.(string); ok {
									// Found RESULT parameter in interface{} array format
									output.WriteString("\nResult:\n")
									output.WriteString(strings.Repeat("-", 40) + "\n")

									// Try to parse the RESULT value as JSON
									var parsedResult interface{}
									if err := json.Unmarshal([]byte(value), &parsedResult); err == nil {
										// Successfully parsed - format according to data type
										if dataArray, ok := parsedResult.([]interface{}); ok {
											// Array - use tabular formatting
											output.WriteString(cm.formatTabularData(dataArray))
										} else if dataMap, ok := parsedResult.(map[string]interface{}); ok {
											// Object - use field formatting
											if len(dataMap) > 1 {
												output.WriteString(cm.formatMultipleFields(dataMap))
											} else {
												output.WriteString(cm.formatSingleField(dataMap))
											}
										} else {
											// Simple value - display directly
											output.WriteString(fmt.Sprintf("  %v\n", parsedResult))
										}
									} else {
										// Failed to parse as JSON - display as string
										output.WriteString(fmt.Sprintf("  %s\n", value))
									}
									return output.String()
								}
							}
						}
					}
				}
			}
		}

		// Original fallback for other non-ZBAPI responses
		output.WriteString("\nResult:\n")
		output.WriteString(strings.Repeat("-", 40) + "\n")
		if result != nil {
			jsonBytes, _ := json.MarshalIndent(result, "  ", "  ")
			output.WriteString(fmt.Sprintf("  %s\n", string(jsonBytes)))
		} else {
			output.WriteString("  No content returned\n")
		}
	}

	// Display SAP Messages from ET_MESSAGES
	if len(sapMessages) > 0 {
		output.WriteString("\nSAP Messages:\n")
		output.WriteString(strings.Repeat("-", 40) + "\n")
		for _, msg := range sapMessages {
			// Don't add icon - ABAP messages already include their own emojis
			output.WriteString(fmt.Sprintf("  %s: %s\n", msg.Type, msg.Message))
		}
	}

	// Additional execution info (from outputMessages - if any)
	if len(outputMessages) > 0 {
		output.WriteString("\nAdditional Messages:\n")
		output.WriteString(strings.Repeat("-", 40) + "\n")
		for _, msg := range outputMessages {
			output.WriteString(fmt.Sprintf("  %s\n", msg))
		}
	}

	// Footer
	output.WriteString("\n═" + strings.Repeat("═", 60) + "\n")
	if success {
		output.WriteString("Tool execution completed successfully\n")
	} else {
		output.WriteString(fmt.Sprintf("Tool execution failed: %s\n", errorMsg))
	}

	return output.String()
}

// formatTabularData formats and displays tabular data in a table format (Scenario 1)
func (cm *cliManager) formatTabularData(dataArray []interface{}) string {
	var output strings.Builder

	if len(dataArray) == 0 {
		output.WriteString("  No data available\n")
		return output.String()
	}

	// Extract headers from the first row
	firstRow, ok := dataArray[0].(map[string]interface{})
	if !ok {
		// Check if this is an array of strings (like ABAP source code)
		if _, isString := dataArray[0].(string); isString {
			// Display string array without line numbers (e.g., ABAP source code)
			for _, item := range dataArray {
				output.WriteString(fmt.Sprintf("  %v\n", item))
			}
		} else {
			// Not a proper table structure, display as numbered list
			for i, item := range dataArray {
				output.WriteString(fmt.Sprintf("  [%d] %v\n", i+1, item))
			}
		}
		return output.String()
	}

	// Get column headers
	var headers []string
	for key := range firstRow {
		headers = append(headers, key)
	}

	// Sort headers for consistent display
	sort.Strings(headers)

	// Calculate column widths
	colWidths := make(map[string]int)
	for _, header := range headers {
		colWidths[header] = len(header)
	}

	// Check all rows to determine max width for each column
	for _, item := range dataArray {
		if row, ok := item.(map[string]interface{}); ok {
			for _, header := range headers {
				if value, exists := row[header]; exists {
					valueStr := fmt.Sprintf("%v", value)
					if len(valueStr) > colWidths[header] {
						colWidths[header] = len(valueStr)
					}
				}
			}
		}
	}

	// Print table header
	output.WriteString("  ")
	for i, header := range headers {
		if i > 0 {
			output.WriteString(" | ")
		}
		output.WriteString(fmt.Sprintf("%-*s", colWidths[header], header))
	}
	output.WriteString("\n")

	// Print header separator
	output.WriteString("  ")
	for i, header := range headers {
		if i > 0 {
			output.WriteString("-+-")
		}
		output.WriteString(strings.Repeat("-", colWidths[header]))
	}
	output.WriteString("\n")

	// Print table rows
	for _, item := range dataArray {
		if row, ok := item.(map[string]interface{}); ok {
			output.WriteString("  ")
			for i, header := range headers {
				if i > 0 {
					output.WriteString(" | ")
				}
				value := ""
				if val, exists := row[header]; exists {
					value = fmt.Sprintf("%v", val)
				}
				output.WriteString(fmt.Sprintf("%-*s", colWidths[header], value))
			}
			output.WriteString("\n")
		}
	}

	return output.String()
}

// formatMultipleFields formats objects with multiple key-value pairs (Scenario 2)
func (cm *cliManager) formatMultipleFields(dataMap map[string]interface{}) string {
	var output strings.Builder

	// Sort keys for consistent display
	var keys []string
	for key := range dataMap {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	// Display as formatted key-value pairs
	for _, key := range keys {
		value := dataMap[key]

		// Check if value is an array that needs special formatting
		if valueArray, ok := value.([]interface{}); ok {
			// Check if it's an array of strings (like source code)
			if len(valueArray) > 0 {
				if _, isString := valueArray[0].(string); isString {
					// Format as multi-line string array
					output.WriteString(fmt.Sprintf("  • %-20s:\n", key))
					for _, item := range valueArray {
						output.WriteString(fmt.Sprintf("    %v\n", item))
					}
					continue
				}
			}
			// For other arrays, display as table
			output.WriteString(fmt.Sprintf("  • %-20s: [%d items]\n", key, len(valueArray)))
		} else {
			// Regular value formatting
			output.WriteString(fmt.Sprintf("  • %-20s: %v\n", key, value))
		}
	}

	return output.String()
}

// formatSingleField formats objects with single key-value pair (Scenario 3a)
func (cm *cliManager) formatSingleField(dataMap map[string]interface{}) string {
	var output strings.Builder

	// Extract the single key-value pair
	for key, value := range dataMap {
		// For single fields, display value more prominently
		if key == "message" || key == "result" || key == "data" || key == "value" {
			// Common single-value keys - display just the value
			output.WriteString(fmt.Sprintf("  %v\n", value))
		} else {
			// Other single fields - display as key-value
			output.WriteString(fmt.Sprintf("  %s: %v\n", key, value))
		}
		break // Only process the first (and only) key
	}

	return output.String()
}

// formatSingleValue formats simple strings or primitive values (Scenario 3b)
func (cm *cliManager) formatSingleValue(data interface{}) string {
	var output strings.Builder

	// Handle different primitive types
	switch v := data.(type) {
	case string:
		if v == "" {
			output.WriteString("  (empty string)\n")
		} else {
			output.WriteString(fmt.Sprintf("  %s\n", v))
		}
	case nil:
		output.WriteString("  (null)\n")
	default:
		output.WriteString(fmt.Sprintf("  %v\n", v))
	}

	return output.String()
}

// formatDebugOutput formats tool execution output for debug mode with raw RFC details
func (cm *cliManager) formatDebugOutput(toolName string, response *types.ToolExecutionResponse, duration time.Duration) string {
	var output strings.Builder

	// Debug header with timestamp
	output.WriteString("[DEBUG] ========================================\n")
	output.WriteString(fmt.Sprintf("[DEBUG] Tool Execution: %s\n", toolName))
	if t, ok := response.DebugInfo["transport"].(string); ok && t != "" {
		output.WriteString(fmt.Sprintf("[DEBUG] Transport: %s\n", t))
	}
	output.WriteString(fmt.Sprintf("[DEBUG] Timestamp: %s\n", time.Now().Format(time.RFC3339)))
	output.WriteString(fmt.Sprintf("[DEBUG] Duration: %v (whole call, measured by sapf-cli)\n", duration))
	output.WriteString("[DEBUG] ========================================\n\n")

	// Raw response data
	if response.Result != nil {
		output.WriteString("[DEBUG] Raw Response Type: ")
		output.WriteString(fmt.Sprintf("%T\n", response.Result))

		// Show raw ZBAPI response if available
		if zbapiResp, ok := response.Result.(*sap.ZBAPIResponse); ok && zbapiResp != nil {
			output.WriteString("[DEBUG] ZBAPI Response Details:\n")

			// Show decompressed parameters
			if zbapiResp.Decompressed != "" {
				output.WriteString("[DEBUG] --- Parameter Arrays (Decompressed) ---\n")
				output.WriteString(zbapiResp.Decompressed)
				output.WriteString("\n")
			}

			// Show structured response
			if zbapiResp.Structured != nil {
				output.WriteString("[DEBUG] --- Structured Response ---\n")
				if structJSON, err := json.MarshalIndent(zbapiResp.Structured, "[DEBUG] ", "  "); err == nil {
					output.WriteString(string(structJSON))
					output.WriteString("\n")
				}
			}

			// Show all messages (including debug ones)
			if len(zbapiResp.Messages) > 0 {
				output.WriteString("[DEBUG] --- All ET_MESSAGES ---\n")
				for _, msg := range zbapiResp.Messages {
					output.WriteString(fmt.Sprintf("[DEBUG] [%s] %s: %s\n", msg.Type, msg.ID, msg.Message))
				}
			}
		} else {
			// Show raw result as JSON
			if resultJSON, err := json.MarshalIndent(response.Result, "[DEBUG] ", "  "); err == nil {
				output.WriteString("[DEBUG] --- Raw Result ---\n")
				output.WriteString(string(resultJSON))
				output.WriteString("\n")
			}
		}
	}

	// Show execution status
	output.WriteString("\n[DEBUG] --- Execution Status ---\n")
	output.WriteString(fmt.Sprintf("[DEBUG] Success: %v\n", response.Success))
	if response.Error != "" {
		output.WriteString(fmt.Sprintf("[DEBUG] Error: %s\n", response.Error))
	}

	// Show output messages
	if len(response.OutputMessages) > 0 {
		output.WriteString("[DEBUG] --- Output Messages ---\n")
		for _, msg := range response.OutputMessages {
			output.WriteString(fmt.Sprintf("[DEBUG] %s\n", msg))
		}
	}

	output.WriteString("[DEBUG] ========================================\n")

	return output.String()
}

// formatDebugResourceOutput formats resource execution output for debug mode
func (cm *cliManager) formatDebugResourceOutput(resourceName string, response *types.ResourceExecutionResponse, duration time.Duration) string {
	var output strings.Builder

	// Debug header with timestamp
	output.WriteString("[DEBUG] ========================================\n")
	output.WriteString(fmt.Sprintf("[DEBUG] Resource Execution: %s\n", resourceName))
	output.WriteString(fmt.Sprintf("[DEBUG] Timestamp: %s\n", time.Now().Format(time.RFC3339)))
	if t, ok := response.DebugInfo["transport"].(string); ok && t != "" {
		output.WriteString(fmt.Sprintf("[DEBUG] Transport: %s\n", t))
	}
	output.WriteString(fmt.Sprintf("[DEBUG] Duration: %v (whole call, measured by sapf-cli)\n", duration))
	output.WriteString("[DEBUG] ========================================\n\n")

	// Raw response data
	if response.Result != nil {
		output.WriteString("[DEBUG] Raw Response Type: ")
		output.WriteString(fmt.Sprintf("%T\n", response.Result))

		// Show raw ZBAPI response if available
		if zbapiResp, ok := response.Result.(*sap.ZBAPIResponse); ok && zbapiResp != nil {
			output.WriteString("[DEBUG] ZBAPI Response Details:\n")

			// Show decompressed parameters
			if zbapiResp.Decompressed != "" {
				output.WriteString("[DEBUG] --- Parameter Arrays (Decompressed) ---\n")
				output.WriteString(zbapiResp.Decompressed)
				output.WriteString("\n")
			}

			// Show structured response
			if zbapiResp.Structured != nil {
				output.WriteString("[DEBUG] --- Structured Response ---\n")
				if structJSON, err := json.MarshalIndent(zbapiResp.Structured, "[DEBUG] ", "  "); err == nil {
					output.WriteString(string(structJSON))
					output.WriteString("\n")
				}
			}

			// Show all messages (including debug ones)
			if len(zbapiResp.Messages) > 0 {
				output.WriteString("[DEBUG] --- All ET_MESSAGES ---\n")
				for _, msg := range zbapiResp.Messages {
					output.WriteString(fmt.Sprintf("[DEBUG] [%s] %s: %s\n", msg.Type, msg.ID, msg.Message))
				}
			}
		} else {
			// Show raw result as JSON
			if resultJSON, err := json.MarshalIndent(response.Result, "[DEBUG] ", "  "); err == nil {
				output.WriteString("[DEBUG] --- Raw Result ---\n")
				output.WriteString(string(resultJSON))
				output.WriteString("\n")
			}
		}
	}

	// Show execution status
	output.WriteString("\n[DEBUG] --- Execution Status ---\n")
	output.WriteString(fmt.Sprintf("[DEBUG] Success: %v\n", response.Success))
	if response.Error != "" {
		output.WriteString(fmt.Sprintf("[DEBUG] Error: %s\n", response.Error))
	}

	// Show output messages
	if len(response.OutputMessages) > 0 {
		output.WriteString("[DEBUG] --- Output Messages ---\n")
		for _, msg := range response.OutputMessages {
			output.WriteString(fmt.Sprintf("[DEBUG] %s\n", msg))
		}
	}

	output.WriteString("[DEBUG] ========================================\n")

	return output.String()
}

// GetConfigFilePath returns the config file path, using custom path if provided or default
func (cm *cliManager) GetConfigFilePath(customPath string) (string, error) {
	if customPath != "" {
		return customPath, nil
	}

	var homeDir string
	if h := os.Getenv("HOME"); h != "" {
		homeDir = h
	} else if h, err := os.UserHomeDir(); err == nil {
		homeDir = h
	} else {
		return "", fmt.Errorf("could not get user home directory: %w", err)
	}

	return filepath.Join(homeDir, ".sapfever-cli.json"), nil
}

// LoadConfig loads the CLI configuration from file and returns as map
func (cm *cliManager) LoadConfig(configPath string) (map[string]interface{}, error) {
	// Check if config file exists
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		return nil, fmt.Errorf("configuration file not found: %s\n\nCreate a config file at $HOME/.sapfever-cli.json with:\n{\n  \"systems\": {\n    \"SAP\": {\n      \"host\": \"sap-server.company.com\",\n      \"sysnr\": \"00\",\n      \"system_id\": \"SAP\",\n      \"user\": \"username\",\n      \"pass\": \"password\",\n      \"lang\": \"EN\"\n    }\n  },\n  \"default_system\": \"SAP\"\n}", configPath)
	}

	// Read and parse config file
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("could not read config file: %w", err)
	}

	var config map[string]interface{}
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("could not parse config file: %w", err)
	}

	// Validate basic structure
	if config["systems"] == nil {
		return nil, fmt.Errorf("no SAP systems defined in config file.\n\nCreate a config file at $HOME/sapfever-cli.json with:\n{\n  \"systems\": {\n    \"SAP\": {\n      \"host\": \"sap-server.company.com\",\n      \"sysnr\": \"00\",\n      \"system_id\": \"SAP\",\n      \"user\": \"username\",\n      \"pass\": \"password\",\n      \"lang\": \"EN\"\n    }\n  },\n  \"default_system\": \"SAP\"\n}")
	}

	return config, nil
}

// CreateSAPManager creates a SAP Manager and connection following the manager chain delegation pattern
func (cm *cliManager) CreateSAPManager(config *sap.ConnectionConfig, verbose, debug bool) (SAPManagerInterface, *sap.Connection, *InfrastructureInfo, error) {
	if config == nil {
		return nil, nil, nil, fmt.Errorf("connection config cannot be nil")
	}

	// Create SAP Manager without connection first
	sapManager := NewSAPManager(nil)

	// Let SAP Manager create its own connection
	conn, infraInfo, err := sapManager.CreateConnection(config, verbose, debug)
	if err != nil {
		return nil, nil, nil, err
	}

	return sapManager, conn, infraInfo, nil
}

// SessionConn is what the command layer keeps of an open SAP session,
// whichever transport carries it: closing it and reading the live identity.
type SessionConn interface {
	Close()
	GetSystemID() string
	GetClient() string
	GetUser() string
}

// CreateHTTPSAPManager creates a SAP Manager over the HTTP service. The typed
// httpconn error of a failed handshake is returned as it is.
func (cm *cliManager) CreateHTTPSAPManager(cfg httpconn.Config, opts classauthor.Options, debug bool) (SAPManagerInterface, SessionConn, *InfrastructureInfo, error) {
	sm, system, info, err := CreateSAPManagerAndHTTPConnection(cfg, opts, debug)
	if err != nil {
		return nil, nil, nil, err
	}
	return sm, system, info, nil
}

// GetDynamicTool retrieves detailed information about a dynamic tool
func (cm *cliManager) GetDynamicTool(name string, clientType types.ClientType) (*types.DynamicToolInfo, error) {
	// Load the runtime configuration using runtime manager
	runtime, err := cm.runtimeManager.GetToolRuntime(name)
	if err != nil {
		return nil, fmt.Errorf("failed to get tool runtime: %w", err)
	}

	if runtime.Template == nil {
		return nil, fmt.Errorf("tool runtime %s has no template", name)
	}

	// Convert DynamicToolRuntime to DynamicToolInfo
	toolInfo := &types.DynamicToolInfo{
		Name:          runtime.Template.Name,
		Description:   runtime.Template.Description,
		Version:       runtime.Template.Version,
		Author:        runtime.Template.Author,
		SAPProgram:    runtime.Template.SAPProgram,
		SAPSubroutine: runtime.Template.SAPSubroutine,
		SAPClass:      runtime.Template.SAPClass,
		SAPMethod:     runtime.Template.SAPMethod,
		SystemType:    runtime.Template.SystemType,
		Category:      runtime.Template.Category,
		Tags:          runtime.Template.Tags,
		Parameters:    runtime.Template.Parameters, // Direct copy - no conversion needed
		Enabled:       runtime.Enabled,
		CreatedAt:     runtime.CreatedAt,
		UpdatedAt:     runtime.UpdatedAt,
	}

	// Copy deployment status (already in correct format)
	if runtime.DeploymentStatus != nil {
		toolInfo.DeploymentStatus = make(map[string]types.SystemDeploymentStatus)
		for sys, status := range runtime.DeploymentStatus {
			toolInfo.DeploymentStatus[sys] = status // Direct copy - already correct type
		}
	}

	return toolInfo, nil
}

// GetDynamicResource retrieves detailed information about a dynamic resource
func (cm *cliManager) GetDynamicResource(name string, clientType types.ClientType) (*types.DynamicResourceInfo, error) {
	// Load the runtime configuration using runtime manager
	runtime, err := cm.runtimeManager.GetResourceRuntime(name)
	if err != nil {
		return nil, fmt.Errorf("failed to get resource runtime: %w", err)
	}

	if runtime.Template == nil {
		return nil, fmt.Errorf("resource runtime %s has no template", name)
	}

	// Convert DynamicResourceRuntime to DynamicResourceInfo
	resourceInfo := &types.DynamicResourceInfo{
		Name:          runtime.Template.Name,
		Description:   runtime.Template.Description,
		Version:       runtime.Template.Version,
		Author:        runtime.Template.Author,
		URI:           runtime.URI,                 // From runtime, not template
		MimeType:      runtime.MIMEType,            // From runtime, not template
		Parameters:    runtime.Template.Parameters, // Copy parameters for validation
		SAPProgram:    runtime.Template.SAPProgram,
		SAPSubroutine: runtime.Template.SAPSubroutine,
		SAPClass:      runtime.Template.SAPClass,
		SAPMethod:     runtime.Template.SAPMethod,
		SystemType:    runtime.Template.SystemType,
		Category:      runtime.Template.Category,
		Tags:          runtime.Template.Tags,
		Enabled:       runtime.Enabled,
		CreatedAt:     runtime.CreatedAt,
		UpdatedAt:     runtime.UpdatedAt,
	}

	// Copy deployment status (already in correct format)
	if runtime.DeploymentStatus != nil {
		resourceInfo.DeploymentStatus = make(map[string]types.SystemDeploymentStatus)
		for sys, status := range runtime.DeploymentStatus {
			resourceInfo.DeploymentStatus[sys] = status // Direct copy - already correct type
		}
	}

	return resourceInfo, nil
}

// extractMeaningfulDataFromParams extracts meaningful data from ZBAPI parameter arrays
// This handles tools that return data in parameter format (like my_source) instead of structured format
func (cm *cliManager) extractMeaningfulDataFromParams(params []sap.Parameter) (json.RawMessage, map[string]interface{}, error) {
	var mainDataRaw json.RawMessage
	rawData := make(map[string]interface{})

	// Look for parameters that contain the main result data
	for _, param := range params {
		switch param.Name {
		case "RESULT":
			// Store the RESULT parameter as raw JSON message for direct use
			// This avoids double JSON encoding issues
			mainDataRaw = json.RawMessage(param.Value)
		default:
			// Other parameters go to raw data
			rawData[param.Name] = param.Value
		}
	}

	// If no RESULT parameter found, create JSON from parameter array
	if mainDataRaw == nil && len(params) > 0 {
		// Convert all parameters to a structured format
		paramMap := make(map[string]interface{})
		for _, param := range params {
			paramMap[param.Name] = param.Value
		}

		// Convert to JSON raw message
		if jsonBytes, err := json.Marshal(paramMap); err == nil {
			mainDataRaw = json.RawMessage(jsonBytes)
		} else {
			return nil, rawData, err
		}
	}

	return mainDataRaw, rawData, nil
}

// transportLabel names the route of a call for --debug: "RFC
// (ZBAPI_SAPFEVER_MCP_RFC)" or "HTTP (<service path>)".
func (cm *cliManager) transportLabel() string {
	sm, ok := cm.sapManager.(*sapManager)
	if !ok || sm == nil || sm.conn == nil {
		return ""
	}
	return TransportLabel(sm.conn)
}

// TransportLabel is the route of a connection: an HTTP session reports its
// service path; anything else is the RFC function module.
func TransportLabel(conn sap.ConnectionInterface) string {
	if h, ok := conn.(interface{ ServicePath() string }); ok {
		p := h.ServicePath()
		if p == "" {
			p = "service path not chosen yet"
		}
		if e, ok := conn.(interface{ Edition() string }); ok && e.Edition() != "" {
			p = e.Edition() + ", " + p
		}
		return "HTTP (" + p + ")"
	}
	return "RFC (ZBAPI_SAPFEVER_MCP_RFC)"
}

// visibleMessages keeps the message types shown without --debug:
// E, A, X, W and S.
func visibleMessages(msgs []sap.ZBAPIMessage) []sap.ZBAPIMessage {
	var out []sap.ZBAPIMessage
	for _, m := range msgs {
		switch strings.ToUpper(m.Type) {
		case "E", "A", "X", "W", "S":
			out = append(out, m)
		}
	}
	return out
}

// sapfeverdirOrDefault is the records folder: SAPFEVER_DIR, else <home>/.sapfever.
func sapfeverdirOrDefault(homeDir string) string {
	if d, err := sapfeverdir.Dir(); err == nil {
		return d
	}
	return filepath.Join(homeDir, ".sapfever")
}
