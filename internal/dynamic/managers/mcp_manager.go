// SPDX-License-Identifier: Apache-2.0

package managers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/sapfever/sapf-cli-mcp/internal/sap"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
)

// MCPManager interface defines operations for MCP-specific tool management
type MCPManager interface {
	// Tool creation and management (following manager chain pattern)
	CreateTool(request *types.ToolCreationRequest) (*types.ToolCreationResponse, error)
	DeleteTool(name string) error

	// Resource creation and management (following manager chain pattern)
	CreateResource(request *types.ResourceCreationRequest) (*types.ResourceCreationResponse, error)
	UpdateResource(request *types.ResourceUpdateRequest) (*types.ResourceUpdateResponse, error)
	DeleteResource(name string) error

	// Tool registration and management
	RegisterTool(runtime *types.DynamicToolRuntime) error
	UnregisterTool(name string) error
	GetRegisteredTools() ([]*types.DynamicToolRuntime, error)
	GetRegisteredToolsSummary() ([]map[string]interface{}, error)
	UpdateToolRegistration(runtime *types.DynamicToolRuntime) error

	// Resource registration and management
	RegisterResource(runtime *types.DynamicResourceRuntime) error
	UnregisterResource(name string) error
	GetRegisteredResources() ([]*types.DynamicResourceRuntime, error)
	GetRegisteredResourcesSummary() ([]map[string]interface{}, error)
	UpdateResourceRegistration(runtime *types.DynamicResourceRuntime) error

	// MCP tool execution (no ABAP validation, relies on pre-deployed tools)
	ExecuteTool(ctx context.Context, request *types.ToolExecutionRequest) (*mcp.CallToolResult, error)

	// MCP resource execution (reads resource data via SAP)
	ExecuteResource(ctx context.Context, request *types.ResourceExecutionRequest) (string, error)

	// MCP protocol handlers (handle raw MCP requests with proper parameter extraction)
	HandleResourceRead(ctx context.Context, resourceName string, mcpRequest mcp.ReadResourceRequest, clientType types.ClientType, userID string, systemID string) (string, error)

	// MCP tool definition generation
	GetToolDefinition(runtime *types.DynamicToolRuntime) mcp.Tool
	GetResourceDefinition(runtime *types.DynamicResourceRuntime) mcp.Resource
	GetResourceBaseURI(runtime *types.DynamicResourceRuntime) string

	// MCP server integration
	LoadAllConfigurations(clientType types.ClientType) error
	RegisterAllTools(clientType types.ClientType) error
	RegisterAllResources(clientType types.ClientType) error

	// Health monitoring
	CheckToolHealth(name string) (*types.RuntimeStatus, error)
	CheckResourceHealth(name string) (*types.RuntimeStatus, error)

	// ABAP validation for MCP workflow
	ValidateABAP(ctx context.Context, request *types.ABAPValidationRequest) (*types.ValidationResult, error)
	UpdateTool(request *types.ToolUpdateRequest) (*types.ToolUpdateResponse, error)

	// Infrastructure validation
	ValidateInfrastructure(clientType types.ClientType) error
	GetInfrastructureStatus(clientType types.ClientType) (*sap.MethodStatus, error)

	// SAP Manager creation for proper manager chain delegation
	CreateSAPManager(config *sap.ConnectionConfig, debug bool) (SAPManagerInterface, *sap.Connection, *InfrastructureInfo, error)
}

// mcpManager implements the MCPManager interface
type mcpManager struct {
	runtimeManager      RuntimeManager
	sapManager          SAPManagerInterface
	registeredTools     map[string]*types.DynamicToolRuntime
	registeredResources map[string]*types.DynamicResourceRuntime
	config              *MCPConfig
}

// MCPConfig represents configuration for MCP operations
type MCPConfig struct {
	SystemID            string               `json:"system_id"`
	DefaultSystem       string               `json:"default_system"`
	Systems             map[string]SAPSystem `json:"systems"`
	MaxConcurrency      int                  `json:"max_concurrency"`
	RequestTimeout      int                  `json:"request_timeout"` // in seconds
	CacheResults        bool                 `json:"cache_results"`
	CacheTTL            int                  `json:"cache_ttl"` // in minutes
	Debug               bool                 `json:"debug"`
	LogLevel            string               `json:"log_level"`
	AutoRegister        bool                 `json:"auto_register"`         // Auto-register tools on startup
	HealthCheckInterval int                  `json:"health_check_interval"` // in minutes

	// ToolKind, when set ("program" or "class"), limits RegisterAllTools to
	// records of that kind. The server sets "class" over HTTP and "program"
	// over RFC. Empty registers every kind.
	ToolKind string `json:"tool_kind,omitempty"`

	// SystemType ("onprem" or "public") is the type of the connected system.
	// A class record built for the other type is not registered
	// (SYSTEM_TYPE_MISMATCH). Empty skips the check.
	SystemType string `json:"system_type,omitempty"`
}

// NewMCPManager creates a new MCP manager instance
func NewMCPManager(runtimeManager RuntimeManager, sapManager SAPManagerInterface, config *MCPConfig) MCPManager {
	if config == nil {
		config = &MCPConfig{
			DefaultSystem:       "",
			Systems:             make(map[string]SAPSystem),
			MaxConcurrency:      10,
			RequestTimeout:      60,
			CacheResults:        true,
			CacheTTL:            30,
			Debug:               false,
			LogLevel:            "INFO",
			AutoRegister:        true,
			HealthCheckInterval: 30,
		}
	}

	return &mcpManager{
		runtimeManager:      runtimeManager,
		sapManager:          sapManager,
		registeredTools:     make(map[string]*types.DynamicToolRuntime),
		registeredResources: make(map[string]*types.DynamicResourceRuntime),
		config:              config,
	}
}

// RegisterTool registers a dynamic tool for MCP access
func (mm *mcpManager) RegisterTool(runtime *types.DynamicToolRuntime) error {
	if runtime == nil {
		return fmt.Errorf("runtime cannot be nil")
	}

	if runtime.Template == nil || runtime.Template.Name == "" {
		return fmt.Errorf("runtime template name cannot be empty")
	}

	// Check if tool is enabled
	if !runtime.Enabled {
		return fmt.Errorf("tool '%s' is disabled", runtime.Template.Name)
	}

	// Validate tool runtime
	if mm.runtimeManager == nil {
		return fmt.Errorf("runtime manager is not initialized")
	}
	if result, err := mm.runtimeManager.ValidateToolRuntime(runtime); err != nil {
		return fmt.Errorf("tool validation failed: %w", err)
	} else if !result.Valid {
		return fmt.Errorf("invalid tool runtime: %d errors found", result.Summary.ErrorCount)
	}

	// Check if tool has valid SAP integration
	if runtime.Template == nil {
		return fmt.Errorf("tool template is required")
	}

	hasClassMethod := runtime.Template.SAPClass != "" && runtime.Template.SAPMethod != ""
	hasProgramSubroutine := runtime.Template.SAPProgram != "" && runtime.Template.SAPSubroutine != ""

	if !hasClassMethod && !hasProgramSubroutine {
		return fmt.Errorf("tool must have either class/method or program/subroutine configuration")
	}

	// Register the tool
	mm.registeredTools[runtime.Template.Name] = runtime

	log.Printf("MCP: Registered tool '%s' with SAP integration", runtime.Template.Name)

	return nil
}

// UnregisterTool unregisters a dynamic tool from MCP access
func (mm *mcpManager) UnregisterTool(name string) error {
	if name == "" {
		return fmt.Errorf("tool name cannot be empty")
	}

	if _, exists := mm.registeredTools[name]; !exists {
		return fmt.Errorf("tool '%s' is not registered", name)
	}

	delete(mm.registeredTools, name)

	log.Printf("MCP: Unregistered tool '%s'", name)

	return nil
}

// GetRegisteredTools returns all registered tools
func (mm *mcpManager) GetRegisteredTools() ([]*types.DynamicToolRuntime, error) {
	var tools []*types.DynamicToolRuntime

	for _, runtime := range mm.registeredTools {
		tools = append(tools, runtime)
	}

	return tools, nil
}

// GetRegisteredToolsSummary returns concise summaries of registered tools (token-efficient)
func (mm *mcpManager) GetRegisteredToolsSummary() ([]map[string]interface{}, error) {
	tools, err := mm.GetRegisteredTools()
	if err != nil {
		return nil, err
	}

	summaries := make([]map[string]interface{}, 0, len(tools))
	for _, tool := range tools {
		// Extract only essential parameter fields
		paramSummaries := make([]map[string]interface{}, 0, len(tool.Template.Parameters))
		for _, param := range tool.Template.Parameters {
			paramSummaries = append(paramSummaries, map[string]interface{}{
				"name":        param.Name,
				"type":        param.Type,
				"required":    param.Required,
				"description": param.Description,
			})
		}

		summaries = append(summaries, map[string]interface{}{
			"name":        tool.Template.Name,
			"description": tool.Template.Description,
			"enabled":     tool.Enabled,
			"parameters":  paramSummaries,
		})
	}

	return summaries, nil
}

// UpdateToolRegistration updates a registered tool
func (mm *mcpManager) UpdateToolRegistration(runtime *types.DynamicToolRuntime) error {
	if runtime == nil {
		return fmt.Errorf("runtime cannot be nil")
	}

	if runtime.Template.Name == "" {
		return fmt.Errorf("runtime name cannot be empty")
	}

	// Check if tool is currently registered
	if _, exists := mm.registeredTools[runtime.Template.Name]; !exists {
		return fmt.Errorf("tool '%s' is not registered", runtime.Template.Name)
	}

	// Validate and re-register
	if err := mm.RegisterTool(runtime); err != nil {
		return fmt.Errorf("failed to update tool registration: %w", err)
	}

	return nil
}

// RegisterResource registers a dynamic resource for MCP access
func (mm *mcpManager) RegisterResource(runtime *types.DynamicResourceRuntime) error {
	if runtime == nil {
		return fmt.Errorf("runtime cannot be nil")
	}

	if runtime.Template.Name == "" {
		return fmt.Errorf("runtime name cannot be empty")
	}

	// Check if resource is enabled
	if !runtime.Enabled {
		return fmt.Errorf("resource '%s' is disabled", runtime.Template.Name)
	}

	// Validate resource runtime
	if result, err := mm.runtimeManager.ValidateResourceRuntime(runtime); err != nil {
		return fmt.Errorf("resource validation failed: %w", err)
	} else if !result.Valid {
		return fmt.Errorf("invalid resource runtime: %d errors found", result.Summary.ErrorCount)
	}

	// Register the resource
	mm.registeredResources[runtime.Template.Name] = runtime

	log.Printf("MCP: Registered resource '%s'", runtime.Template.Name)

	return nil
}

// UnregisterResource unregisters a dynamic resource from MCP access
func (mm *mcpManager) UnregisterResource(name string) error {
	if name == "" {
		return fmt.Errorf("resource name cannot be empty")
	}

	if _, exists := mm.registeredResources[name]; !exists {
		return fmt.Errorf("resource '%s' is not registered", name)
	}

	delete(mm.registeredResources, name)

	log.Printf("MCP: Unregistered resource '%s'", name)

	return nil
}

// GetRegisteredResources returns all registered resources
func (mm *mcpManager) GetRegisteredResources() ([]*types.DynamicResourceRuntime, error) {
	var resources []*types.DynamicResourceRuntime

	for _, runtime := range mm.registeredResources {
		resources = append(resources, runtime)
	}

	return resources, nil
}

// GetRegisteredResourcesSummary returns concise summaries of registered resources (token-efficient)
func (mm *mcpManager) GetRegisteredResourcesSummary() ([]map[string]interface{}, error) {
	resources, err := mm.GetRegisteredResources()
	if err != nil {
		return nil, err
	}

	summaries := make([]map[string]interface{}, 0, len(resources))
	for _, resource := range resources {
		// Extract only essential parameter fields
		paramSummaries := make([]map[string]interface{}, 0, len(resource.Template.Parameters))
		for _, param := range resource.Template.Parameters {
			paramSummaries = append(paramSummaries, map[string]interface{}{
				"name":        param.Name,
				"type":        param.Type,
				"required":    param.Required,
				"description": param.Description,
			})
		}

		summaries = append(summaries, map[string]interface{}{
			"name":        resource.Template.Name,
			"description": resource.Template.Description,
			"enabled":     resource.Enabled,
			"uri":         resource.URI,
			"mimeType":    resource.MIMEType,
			"parameters":  paramSummaries,
		})
	}

	return summaries, nil
}

// UpdateResourceRegistration updates a registered resource
func (mm *mcpManager) UpdateResourceRegistration(runtime *types.DynamicResourceRuntime) error {
	if runtime == nil {
		return fmt.Errorf("runtime cannot be nil")
	}

	if runtime.Template.Name == "" {
		return fmt.Errorf("runtime name cannot be empty")
	}

	// Check if resource is currently registered
	if _, exists := mm.registeredResources[runtime.Template.Name]; !exists {
		return fmt.Errorf("resource '%s' is not registered", runtime.Template.Name)
	}

	// Validate and re-register
	if err := mm.RegisterResource(runtime); err != nil {
		return fmt.Errorf("failed to update resource registration: %w", err)
	}

	return nil
}

// ExecuteTool executes a dynamic tool via MCP (no ABAP validation, relies on pre-deployed tools)
func (mm *mcpManager) ExecuteTool(ctx context.Context, request *types.ToolExecutionRequest) (*mcp.CallToolResult, error) {
	callStart := time.Now()
	if request == nil {
		return nil, fmt.Errorf("execution request cannot be nil")
	}

	// Check if tool is registered
	runtime, exists := mm.registeredTools[request.ToolName]
	if !exists {
		return mcp.NewToolResultError(fmt.Sprintf("Tool '%s' is not registered", request.ToolName)), nil
	}

	// Check if tool is enabled
	if !runtime.Enabled {
		return mcp.NewToolResultError(fmt.Sprintf("Tool '%s' is disabled", request.ToolName)), nil
	}

	// Validate parameters against tool template (helps AI assistants correct course)
	if len(runtime.Template.Parameters) > 0 {
		// Build map of valid parameter names
		validParams := make(map[string]bool)
		var validParamNames []string
		var requiredParams []string
		for _, p := range runtime.Template.Parameters {
			validParams[p.Name] = true
			validParamNames = append(validParamNames, p.Name)
			if p.Required {
				requiredParams = append(requiredParams, p.Name)
			}
		}

		// Check for unknown parameters
		var unknownParams []string
		for paramName := range request.Parameters {
			if !validParams[paramName] {
				unknownParams = append(unknownParams, paramName)
			}
		}

		// Report unknown parameters with helpful message for AI assistants
		if len(unknownParams) > 0 {
			return mcp.NewToolResultError(fmt.Sprintf(
				"Unknown parameter(s): %s. Valid parameters for '%s' are: %s. Hint: Use exact parameter names as defined in the tool template.",
				strings.Join(unknownParams, ", "),
				request.ToolName,
				strings.Join(validParamNames, ", "))), nil
		}

		// Check for missing required parameters
		var missingRequired []string
		for _, reqParam := range requiredParams {
			if _, exists := request.Parameters[reqParam]; !exists {
				missingRequired = append(missingRequired, reqParam)
			}
		}

		if len(missingRequired) > 0 {
			return mcp.NewToolResultError(fmt.Sprintf(
				"Missing required parameter(s): %s. Required parameters for '%s': %s.",
				strings.Join(missingRequired, ", "),
				request.ToolName,
				strings.Join(requiredParams, ", "))), nil
		}
	}

	if err := checkParamTypes(runtime.Template.Parameters, request.Parameters); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	// Convert parameters to SAP format
	var sapParams []sap.Parameter
	for name, value := range request.Parameters {
		sapParams = append(sapParams, sap.Parameter{
			Name:  name,
			Value: fmt.Sprintf("%v", value),
		})
	}

	// Execute tool using SAP manager
	var sapResult *sap.ZBAPIResponse
	var err error

	// SAP manager is now guaranteed to be available due to optimal architecture

	if runtime.Template.SAPProgram != "" && runtime.Template.SAPSubroutine != "" {
		// Use program/subroutine approach
		sapResult, err = mm.sapManager.ExecuteProgram(
			request.ExecutionContext.SystemID,
			runtime.Template.SAPProgram,
			runtime.Template.SAPSubroutine,
			sapParams,
		)
	} else if runtime.Template.SAPClass != "" && runtime.Template.SAPMethod != "" {
		// Class/method approach: a class tool runs over HTTP
		sapResult, err = mm.sapManager.ExecuteClass(
			request.ExecutionContext.SystemID,
			runtime.Template.SAPClass,
			runtime.Template.SAPMethod,
			sapParams,
		)
	} else {
		return mcp.NewToolResultError("No valid SAP integration configuration found"), nil
	}

	if err != nil && userFacing(err) {
		// A typed HTTP error is already the final message.
		return mcp.NewToolResultError(err.Error()), nil
	}
	if err != nil {
		// Record error in runtime
		errorEntry := types.ErrorEntry{
			Timestamp:    time.Now(),
			ErrorType:    "EXECUTION_ERROR",
			ErrorCode:    "SAP_EXECUTION_FAILED",
			ErrorMessage: err.Error(),
			Context:      fmt.Sprintf("Tool: %s, System: %s", request.ToolName, request.ExecutionContext.SystemID),
			SystemID:     request.ExecutionContext.SystemID,
			UserID:       request.ExecutionContext.UserID,
		}
		mm.runtimeManager.RecordError(request.ToolName, errorEntry)

		return mcp.NewToolResultError(failureText(err)), nil
	}

	// Update runtime metrics
	executionTime := float64(time.Since(callStart).Milliseconds())
	metrics := &types.ExecutionMetrics{
		ToolName:      request.ToolName,
		ExecutionTime: executionTime,
		Success:       true,
		ErrorMessage:  "",
		Timestamp:     time.Now(),
		ClientType:    string(types.ClientTypeMCP),
		SystemID:      request.ExecutionContext.SystemID,
	}
	mm.runtimeManager.UpdateRuntimeMetrics(request.ToolName, metrics)

	// Return optimized result for LLM consumption (60-70% token reduction)
	// Includes: business data + SAP messages + status
	// Excludes: debug info, wrappers, metadata
	if sapResult != nil {
		optimizedJSON, err := buildOptimizedLLMResponse(sapResult)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to format result: %v", err)), nil
		}
		return mcp.NewToolResultText(optimizedJSON), nil
	}
	return mcp.NewToolResultText("{}"), nil
}

// ExecuteResource executes a dynamic resource via MCP (reads resource data via SAP)
func (mm *mcpManager) ExecuteResource(ctx context.Context, request *types.ResourceExecutionRequest) (string, error) {
	callStart := time.Now()
	if request == nil {
		return "", fmt.Errorf("execution request cannot be nil")
	}

	// Check if resource is registered
	runtime, exists := mm.registeredResources[request.ResourceName]
	if !exists {
		return "", fmt.Errorf("resource '%s' is not registered", request.ResourceName)
	}

	// Check if resource is enabled
	if !runtime.Enabled {
		return "", fmt.Errorf("resource '%s' is disabled", request.ResourceName)
	}

	// Validate parameters against resource template (helps AI assistants correct course)
	if len(runtime.Template.Parameters) > 0 {
		// Build map of valid parameter names
		validParams := make(map[string]bool)
		var validParamNames []string
		var requiredParams []string
		for _, p := range runtime.Template.Parameters {
			validParams[p.Name] = true
			validParamNames = append(validParamNames, p.Name)
			if p.Required {
				requiredParams = append(requiredParams, p.Name)
			}
		}

		// Check for unknown parameters
		var unknownParams []string
		for paramName := range request.Parameters {
			if !validParams[paramName] {
				unknownParams = append(unknownParams, paramName)
			}
		}

		// Report unknown parameters with helpful message for AI assistants
		if len(unknownParams) > 0 {
			return "", fmt.Errorf(
				"unknown parameter(s): %s. Valid parameters for '%s' are: %s. Hint: Use exact parameter names as defined in the resource template",
				strings.Join(unknownParams, ", "),
				request.ResourceName,
				strings.Join(validParamNames, ", "))
		}

		// Check for missing required parameters
		var missingRequired []string
		for _, reqParam := range requiredParams {
			if _, exists := request.Parameters[reqParam]; !exists {
				missingRequired = append(missingRequired, reqParam)
			}
		}

		if len(missingRequired) > 0 {
			return "", fmt.Errorf(
				"missing required parameter(s): %s. Required parameters for '%s': %s",
				strings.Join(missingRequired, ", "),
				request.ResourceName,
				strings.Join(requiredParams, ", "))
		}
	}

	if err := checkParamTypes(runtime.Template.Parameters, request.Parameters); err != nil {
		return "", err
	}

	// Convert parameters to SAP format
	var sapParams []sap.Parameter
	for name, value := range request.Parameters {
		sapParams = append(sapParams, sap.Parameter{
			Name:  name,
			Value: fmt.Sprintf("%v", value),
		})
	}

	// Execute resource using SAP manager (same as tools - uses FORM subroutine)
	var sapResult *sap.ZBAPIResponse
	var err error

	if runtime.Template.SAPProgram != "" && runtime.Template.SAPSubroutine != "" {
		// Use program/subroutine approach (same as tools)
		sapResult, err = mm.sapManager.ExecuteProgram(
			request.ExecutionContext.SystemID,
			runtime.Template.SAPProgram,
			runtime.Template.SAPSubroutine,
			sapParams,
		)
	} else if runtime.Template.SAPClass != "" && runtime.Template.SAPMethod != "" {
		// A resource class runs exactly like a tool class (same interface)
		sapResult, err = mm.sapManager.ExecuteClass(
			request.ExecutionContext.SystemID,
			runtime.Template.SAPClass,
			runtime.Template.SAPMethod,
			sapParams,
		)
	} else {
		return "", fmt.Errorf("no valid SAP integration configuration found")
	}

	if err != nil && userFacing(err) {
		return "", err // a typed HTTP error is already the final message
	}
	if err != nil {
		// Record error in runtime
		errorEntry := types.ErrorEntry{
			Timestamp:    time.Now(),
			ErrorType:    "EXECUTION_ERROR",
			ErrorCode:    "SAP_EXECUTION_FAILED",
			ErrorMessage: err.Error(),
			Context:      fmt.Sprintf("Resource: %s, System: %s", request.ResourceName, request.ExecutionContext.SystemID),
			SystemID:     request.ExecutionContext.SystemID,
			UserID:       request.ExecutionContext.UserID,
		}
		mm.runtimeManager.RecordError(request.ResourceName, errorEntry)

		return "", fmt.Errorf("%s", failureText(err))
	}

	// Update runtime metrics
	executionTime := float64(time.Since(callStart).Milliseconds())
	metrics := &types.ExecutionMetrics{
		ToolName:      request.ResourceName,
		ExecutionTime: executionTime,
		Success:       true,
		ErrorMessage:  "",
		Timestamp:     time.Now(),
		ClientType:    string(types.ClientTypeMCP),
		SystemID:      request.ExecutionContext.SystemID,
	}
	mm.runtimeManager.UpdateRuntimeMetrics(request.ResourceName, metrics)

	// Return optimized result for LLM consumption (same optimization as tools)
	if sapResult != nil {
		optimizedJSON, err := buildOptimizedLLMResponse(sapResult)
		if err != nil {
			return "", fmt.Errorf("failed to format result: %v", err)
		}
		return optimizedJSON, nil
	}
	return "{}", nil
}

// HandleResourceRead handles an MCP ReadResourceRequest with proper parameter extraction
func (mm *mcpManager) HandleResourceRead(ctx context.Context, resourceName string, mcpRequest mcp.ReadResourceRequest, clientType types.ClientType, userID string, systemID string) (string, error) {
	// Extract parameters from URI query string
	parameters := make(map[string]interface{})

	// Check if mcpRequest.Params.Arguments has parameters (from MCP SDK v2)
	// Arguments is already map[string]any, so directly iterate
	for k, v := range mcpRequest.Params.Arguments {
		parameters[k] = v
	}

	// Also parse query parameters from URI if present (e.g., "sap://inventory/stock?plant=1000&maxRows=100")
	if mcpRequest.Params.URI != "" {
		// Split URI into base and query string
		if idx := strings.Index(mcpRequest.Params.URI, "?"); idx >= 0 {
			queryString := mcpRequest.Params.URI[idx+1:]
			// Parse query parameters (simple implementation)
			pairs := strings.Split(queryString, "&")
			for _, pair := range pairs {
				if kv := strings.SplitN(pair, "=", 2); len(kv) == 2 {
					key := kv[0]
					value := kv[1]
					// URL decode if needed (basic implementation)
					// For now, store as string - ZBAPI will handle type conversion
					parameters[key] = value
					log.Printf("MCP: Extracted query parameter from URI: %s=%s", key, value)
				}
			}
		}
	}

	log.Printf("MCP: HandleResourceRead - Resource: %s, Parameters: %v, URI: %s",
		resourceName, parameters, mcpRequest.Params.URI)

	// Convert MCP request to ResourceExecutionRequest with extracted parameters
	executionRequest := &types.ResourceExecutionRequest{
		ResourceName: resourceName,
		Parameters:   parameters, // Use extracted parameters (from Arguments + URI query string)
		ExecutionContext: &types.ExecutionContext{
			ClientType: clientType,
			UserID:     userID,
			SystemID:   systemID,
			Debug:      false,
		},
	}

	// Delegate to ExecuteResource
	return mm.ExecuteResource(ctx, executionRequest)
}

// GetToolDefinition generates MCP tool definition from runtime
func (mm *mcpManager) GetToolDefinition(runtime *types.DynamicToolRuntime) mcp.Tool {
	if runtime == nil || runtime.Template == nil {
		return mcp.Tool{}
	}

	// Generate tool description - use ONLY Description (short) for LLM context optimization
	// LongDescription is for store page display only, not for LLM consumption
	description := runtime.Template.Description

	// Add business context to description
	if runtime.Template.BusinessDomain != "" {
		description += fmt.Sprintf(" (Business Domain: %s)", runtime.Template.BusinessDomain)
	}

	// Build MCP tool using the NewTool pattern with all parameters
	toolName := fmt.Sprintf("sap_%s", runtime.Template.Name) // All tools use sap_ prefix

	// Collect all parameter specifications first
	var toolOptions []mcp.ToolOption
	toolOptions = append(toolOptions, mcp.WithDescription(description))

	// Add parameters using the WithString/WithNumber/WithBoolean pattern
	for _, param := range runtime.Template.Parameters {
		paramDesc := param.Description
		if param.HelpText != "" {
			paramDesc = param.HelpText
		}

		switch param.Type {
		case "string":
			if param.Required {
				toolOptions = append(toolOptions, mcp.WithString(param.Name, mcp.Description(paramDesc), mcp.Required()))
			} else {
				toolOptions = append(toolOptions, mcp.WithString(param.Name, mcp.Description(paramDesc)))
			}
		case "number":
			if param.Required {
				toolOptions = append(toolOptions, mcp.WithNumber(param.Name, mcp.Description(paramDesc), mcp.Required()))
			} else {
				toolOptions = append(toolOptions, mcp.WithNumber(param.Name, mcp.Description(paramDesc)))
			}
		case "boolean":
			if param.Required {
				toolOptions = append(toolOptions, mcp.WithBoolean(param.Name, mcp.Description(paramDesc), mcp.Required()))
			} else {
				toolOptions = append(toolOptions, mcp.WithBoolean(param.Name, mcp.Description(paramDesc)))
			}
		default:
			// Default to string type
			if param.Required {
				toolOptions = append(toolOptions, mcp.WithString(param.Name, mcp.Description(paramDesc), mcp.Required()))
			} else {
				toolOptions = append(toolOptions, mcp.WithString(param.Name, mcp.Description(paramDesc)))
			}
		}
	}

	// Create the tool once with all parameters
	tool := mcp.NewTool(toolName, toolOptions...)

	return tool
}

// GetResourceDefinition generates MCP resource definition from runtime
func (mm *mcpManager) GetResourceDefinition(runtime *types.DynamicResourceRuntime) mcp.Resource {
	if runtime == nil || runtime.Template == nil {
		return mcp.Resource{}
	}

	// Generate resource description - use ONLY Description (short) for LLM context optimization
	// LongDescription is for store page display only, not for LLM consumption
	description := runtime.Template.Description

	// Add business context to description
	if runtime.Template.BusinessDomain != "" {
		description += fmt.Sprintf(" (Business Domain: %s)", runtime.Template.BusinessDomain)
	}

	// Generate RFC 6570 URI template if needed
	uri := runtime.URI
	if len(runtime.Template.Parameters) > 0 {
		// Check if URI is already templated (contains template variables)
		if !strings.Contains(uri, "{") {
			// Generate RFC 6570 template using discovered parameters
			templatedURI := GenerateRFC6570Template(uri, runtime.Template.Parameters)

			// Validate the generated template
			if err := ValidateRFC6570Template(templatedURI); err != nil {
				// Log warning but don't fail registration - use original URI as fallback
				log.Printf("MCP: Generated URI template failed validation for resource '%s', using original URI '%s': %v",
					runtime.Template.Name, uri, err)
			} else {
				// Use the templated URI
				uri = templatedURI
				log.Printf("MCP: Generated RFC 6570 URI template for resource '%s': %s → %s",
					runtime.Template.Name, runtime.URI, uri)
			}
		} else {
			// URI already contains templates - validate it
			if err := ValidateRFC6570Template(uri); err != nil {
				log.Printf("MCP: Existing URI template has validation warnings for resource '%s' (%s): %v",
					runtime.Template.Name, uri, err)
			}
		}
	}

	// Build MCP resource using the NewResource pattern
	resourceName := fmt.Sprintf("sap_%s", runtime.Template.Name) // All resources use sap_ prefix
	resource := mcp.NewResource(
		uri, // Use potentially templated URI
		resourceName,
		mcp.WithResourceDescription(description),
		mcp.WithMIMEType(runtime.MIMEType),
	)

	return resource
}

// GetResourceBaseURI extracts the base URI (without query template) from a resource runtime
// This is used for registration with MCP-Go library which requires exact URI matching
// Example: "sap://inventory/stock{?material,plant}" → "sap://inventory/stock"
func (mm *mcpManager) GetResourceBaseURI(runtime *types.DynamicResourceRuntime) string {
	if runtime == nil {
		return ""
	}

	baseURI := runtime.URI
	if idx := strings.Index(baseURI, "{?"); idx >= 0 {
		baseURI = baseURI[:idx]
	}
	return baseURI
}

// LoadAllConfigurations loads all runtime configurations from storage
func (mm *mcpManager) LoadAllConfigurations(clientType types.ClientType) error {
	if mm.runtimeManager == nil {
		return fmt.Errorf("runtime manager is not initialized")
	}

	// Load tool runtimes
	toolResponse, err := mm.runtimeManager.ListToolRuntimes(&types.ToolListFilters{
		Enabled: &[]bool{true}[0], // Only enabled tools
	})
	if err != nil {
		return fmt.Errorf("failed to load tool runtimes: %w", err)
	}

	// Load resource runtimes
	resourceResponse, err := mm.runtimeManager.ListResourceRuntimes(&types.ToolListFilters{
		Enabled: &[]bool{true}[0], // Only enabled resources
	})
	if err != nil {
		return fmt.Errorf("failed to load resource runtimes: %w", err)
	}

	log.Printf("MCP: Loaded %d tool runtimes and %d resource runtimes",
		len(toolResponse.Tools), len(resourceResponse.Tools))

	return nil
}

// RegisterAllTools registers tools deployed to this system for MCP access
func (mm *mcpManager) RegisterAllTools(clientType types.ClientType) error {
	if mm.runtimeManager == nil {
		return fmt.Errorf("runtime manager is not initialized")
	}

	// Load tool runtimes
	toolResponse, err := mm.runtimeManager.ListToolRuntimes(&types.ToolListFilters{
		Enabled: &[]bool{true}[0], // Only enabled tools
	})
	if err != nil {
		return fmt.Errorf("failed to load tool runtimes: %w", err)
	}

	// Get ACTUAL system-ID from config (e.g., "DEV", not a free-form config key)
	actualSystemID := mm.config.SystemID
	if actualSystemID == "" {
		log.Printf("MCP: Warning - SystemID not configured, no tools will be registered")
		return nil
	}

	// Process each tool
	registered := 0
	skipped := 0

	for _, toolStatus := range toolResponse.Tools {
		// Load full runtime
		runtime, err := mm.runtimeManager.LoadToolRuntime(toolStatus.Name)
		if err != nil {
			log.Printf("MCP: Warning - failed to load tool runtime '%s': %v", toolStatus.Name, err)
			continue
		}

		// A system only sees the tools of its own kind (program tools over
		// RFC, class tools over HTTP).
		if mm.config != nil && mm.config.ToolKind != "" && ToolKindOf(runtime.Template) != mm.config.ToolKind {
			log.Printf("MCP: Skipping %s tool '%s' (this server registers %s tools only)",
				ToolKindOf(runtime.Template), runtime.Template.Name, mm.config.ToolKind)
			skipped++
			continue
		}

		// A class built for the other system type is not offered here.
		if mm.config != nil && mm.config.SystemType != "" && ToolKindOf(runtime.Template) == ToolKindClass &&
			runtime.Template.SystemType != "" && runtime.Template.SystemType != mm.config.SystemType {
			log.Printf("MCP: Skipping tool '%s': it was built for a %s system and this one is %s",
				runtime.Template.Name, runtime.Template.SystemType, mm.config.SystemType)
			skipped++
			continue
		}

		// STRICT: Check deployment status for THIS system
		if runtime.DeploymentStatus == nil {
			log.Printf("MCP: Skipping tool '%s' - no deployment tracking", runtime.Template.Name)
			skipped++
			continue
		}

		deployStatus, exists := deploymentFor(runtime.DeploymentStatus, actualSystemID)
		if !exists {
			log.Printf("MCP: Skipping tool '%s' - not deployed to system '%s'",
				runtime.Template.Name, actualSystemID)
			skipped++
			continue
		}

		if deployStatus.Status != "DEPLOYED" {
			log.Printf("MCP: Skipping tool '%s' - deployment status is '%s' for system '%s'",
				runtime.Template.Name, deployStatus.Status, actualSystemID)
			skipped++
			continue
		}

		// Tool is deployed to this system - register it
		if err := mm.RegisterTool(runtime); err != nil {
			log.Printf("MCP: Warning - failed to register tool '%s': %v", runtime.Template.Name, err)
			continue
		}

		registered++
		log.Printf("MCP: Registered tool '%s' (deployed to %s on %s)",
			runtime.Template.Name, actualSystemID, deployStatus.LastDeployment.Format("2006-01-02"))
	}

	log.Printf("MCP: Registered %d tools, skipped %d tools (not deployed to %s)",
		registered, skipped, actualSystemID)

	return nil
}

// RegisterAllResources registers resources deployed to this system for MCP access
func (mm *mcpManager) RegisterAllResources(clientType types.ClientType) error {
	if mm.runtimeManager == nil {
		return fmt.Errorf("runtime manager is not initialized")
	}

	// Load resource runtimes
	resourceResponse, err := mm.runtimeManager.ListResourceRuntimes(&types.ToolListFilters{
		Enabled: &[]bool{true}[0], // Only enabled resources
	})
	if err != nil {
		return fmt.Errorf("failed to load resource runtimes: %w", err)
	}

	// Get ACTUAL system-ID from config (e.g., "DEV", not a free-form config key)
	actualSystemID := mm.config.SystemID
	if actualSystemID == "" {
		log.Printf("MCP: Warning - SystemID not configured, no resources will be registered")
		return nil
	}

	// Process each resource
	registered := 0
	skipped := 0

	for _, resourceStatus := range resourceResponse.Tools {
		// Load full runtime
		runtime, err := mm.runtimeManager.LoadResourceRuntime(resourceStatus.Name)
		if err != nil {
			log.Printf("MCP: Warning - failed to load resource runtime '%s': %v", resourceStatus.Name, err)
			continue
		}

		// A system only sees the resources of its own kind and system type.
		isClass := runtime.Template.SAPClass != "" && runtime.Template.SAPProgram == ""
		kind := ToolKindProgram
		if isClass {
			kind = ToolKindClass
		}
		if mm.config != nil && mm.config.ToolKind != "" && kind != mm.config.ToolKind {
			log.Printf("MCP: Skipping %s resource '%s' (this server registers %s only)", kind, runtime.Template.Name, mm.config.ToolKind)
			skipped++
			continue
		}
		if mm.config != nil && mm.config.SystemType != "" && isClass &&
			runtime.Template.SystemType != "" && runtime.Template.SystemType != mm.config.SystemType {
			log.Printf("MCP: Skipping resource '%s': built for a %s system, this one is %s",
				runtime.Template.Name, runtime.Template.SystemType, mm.config.SystemType)
			skipped++
			continue
		}

		// STRICT: Check deployment status for THIS system
		if runtime.DeploymentStatus == nil {
			log.Printf("MCP: Skipping resource '%s' - no deployment tracking", runtime.Template.Name)
			skipped++
			continue
		}

		deployStatus, exists := deploymentFor(runtime.DeploymentStatus, actualSystemID)
		if !exists {
			log.Printf("MCP: Skipping resource '%s' - not deployed to system '%s'",
				runtime.Template.Name, actualSystemID)
			skipped++
			continue
		}

		if deployStatus.Status != "DEPLOYED" {
			log.Printf("MCP: Skipping resource '%s' - deployment status is '%s' for system '%s'",
				runtime.Template.Name, deployStatus.Status, actualSystemID)
			skipped++
			continue
		}

		// Resource is deployed to this system - register it
		if err := mm.RegisterResource(runtime); err != nil {
			log.Printf("MCP: Warning - failed to register resource '%s': %v", runtime.Template.Name, err)
			continue
		}

		registered++
		log.Printf("MCP: Registered resource '%s' (deployed to %s on %s)",
			runtime.Template.Name, actualSystemID, deployStatus.LastDeployment.Format("2006-01-02"))
	}

	log.Printf("MCP: Registered %d resources, skipped %d resources (not deployed to %s)",
		registered, skipped, actualSystemID)

	return nil
}

// CheckToolHealth checks the health of a registered tool
func (mm *mcpManager) CheckToolHealth(name string) (*types.RuntimeStatus, error) {
	runtime, exists := mm.registeredTools[name]
	if !exists {
		return nil, fmt.Errorf("tool '%s' is not registered", name)
	}

	// Use runtime manager to check health
	return mm.runtimeManager.CheckRuntimeHealth(runtime.Template.Name)
}

// CheckResourceHealth checks the health of a registered resource
func (mm *mcpManager) CheckResourceHealth(name string) (*types.RuntimeStatus, error) {
	runtime, exists := mm.registeredResources[name]
	if !exists {
		return nil, fmt.Errorf("resource '%s' is not registered", name)
	}

	// Use runtime manager to check health
	return mm.runtimeManager.CheckRuntimeHealth(runtime.Template.Name)
}

// ValidateInfrastructure validates SAP infrastructure for create/update operations
func (mm *mcpManager) ValidateInfrastructure(clientType types.ClientType) error {
	if mm.sapManager == nil {
		return fmt.Errorf("SAP manager not available")
	}

	// Get default system
	systemID := mm.config.DefaultSystem
	if systemID == "" {
		return fmt.Errorf("no default system configured")
	}

	// Use SAP manager to validate infrastructure
	return mm.sapManager.TestConnection(systemID)
}

// GetInfrastructureStatus returns the method availability status for create/update operations
func (mm *mcpManager) GetInfrastructureStatus(clientType types.ClientType) (*sap.MethodStatus, error) {
	if mm.sapManager == nil {
		return nil, fmt.Errorf("SAP manager not available")
	}

	// Get default system
	systemID := mm.config.DefaultSystem
	if systemID == "" {
		return nil, fmt.Errorf("no default system configured")
	}

	// Use the SAP manager to get method status through infrastructure validation
	return mm.sapManager.GetInfrastructureStatus(systemID)
}

// CreateSAPManager creates a SAP Manager and connection following the manager chain delegation pattern
func (mm *mcpManager) CreateSAPManager(config *sap.ConnectionConfig, debug bool) (SAPManagerInterface, *sap.Connection, *InfrastructureInfo, error) {
	if config == nil {
		return nil, nil, nil, fmt.Errorf("connection config cannot be nil")
	}

	// Create SAP Manager without connection first
	sapManager := NewSAPManager(nil)

	// Let SAP Manager create its own connection (verbose=false for MCP)
	conn, infraInfo, err := sapManager.CreateConnection(config, false, debug)
	if err != nil {
		return nil, nil, nil, err
	}

	return sapManager, conn, infraInfo, nil
}

// ValidateABAP validates ABAP source code for MCP workflow (no deployment, validation only)
func (mm *mcpManager) ValidateABAP(ctx context.Context, request *types.ABAPValidationRequest) (*types.ValidationResult, error) {
	if request == nil {
		return nil, fmt.Errorf("validation request cannot be nil")
	}

	if request.SourceCode == "" {
		return nil, fmt.Errorf("source code cannot be empty")
	}

	if request.ObjectType == "" || request.ObjectName == "" {
		return nil, fmt.Errorf("object type and name are required")
	}

	// Use SAP manager for ABAP validation (independent of CLI Manager)
	if mm.sapManager == nil {
		return nil, fmt.Errorf("SAP manager not available")
	}

	// Get system ID from request or use default
	systemID := request.SystemID
	if systemID == "" {
		systemID = mm.config.DefaultSystem
	}
	if systemID == "" {
		return nil, fmt.Errorf("no system ID provided or configured")
	}

	// Use SAP manager's validation capabilities
	// Note: This is MCP-specific validation, independent of CLI Manager
	debugMode := request.Debug
	if request.ExecutionContext != nil {
		debugMode = request.ExecutionContext.Debug
	}

	// Validate ABAP source using SAP manager's atomic validation method
	sapResult, err := mm.sapManager.ValidateABAP(
		request.SourceCode,
		request.ObjectType,
		request.ObjectName,
		debugMode,
	)
	if err != nil {
		return &types.ValidationResult{
			Valid: false,
			Summary: &types.ValidationSummary{
				TotalIssues:  1,
				ErrorCount:   1,
				QualityScore: 0.0,
			},
			Issues: []types.ValidationIssue{{
				Type:      types.ValidationTypeABAP,
				Severity:  types.ValidationSeverityError,
				Code:      "SAP_VALIDATION_FAILED",
				Message:   fmt.Sprintf("SAP validation failed: %v", err),
				Timestamp: time.Now(),
			}},
			ValidatedAt: time.Now(),
			ValidatedBy: "MCP-Manager",
		}, nil
	}

	// SAP Manager already returns ValidationResult, just add MCP-specific metadata
	if sapResult != nil {
		sapResult.ValidatedBy = "MCP-Manager"
		if sapResult.Context == nil {
			sapResult.Context = &types.ValidationContext{}
		}
		sapResult.Context.ClientType = types.ClientTypeMCP
		sapResult.Context.SystemID = systemID
	}

	return sapResult, nil
}

// CreateTool creates a new dynamic tool with MCP-specific error guidance
// This method follows the manager chain pattern: MCP Manager → Runtime Manager → SAP Manager
func (mm *mcpManager) CreateTool(request *types.ToolCreationRequest) (*types.ToolCreationResponse, error) {
	if request == nil {
		return nil, fmt.Errorf("creation request cannot be nil")
	}

	// Validate request context
	if request.ExecutionContext == nil {
		return nil, fmt.Errorf("execution context is required")
	}

	// Record checks: name, then class; local, machine-wide,
	// before any SAP or ADT request.
	if err := mm.checkRecordClaim(ToolClaim(request.Template.Name, request.Template)); err != nil {
		return nil, err
	}

	// Set deployment settings for auto-deployment
	defType, defName := "PROG", request.Template.SAPProgram
	if ToolKindOf(request.Template) == ToolKindClass {
		defType, defName = "CLAS", request.Template.SAPClass
	}
	if request.DeploymentSettings == nil {
		request.DeploymentSettings = &types.DeploymentSettings{
			AutoDeploy: true, // Default to auto-deploy for MCP
			ObjectType: defType,
			ObjectName: defName,
			DevClass:   "$TMP", // Default to local package
		}
	} else {
		// Ensure auto-deploy is enabled for MCP
		request.DeploymentSettings.AutoDeploy = true
		if request.DeploymentSettings.ObjectName == "" {
			request.DeploymentSettings.ObjectName = defName
		}
		if request.DeploymentSettings.ObjectType == "" {
			request.DeploymentSettings.ObjectType = defType
		}
	}

	// Deploy ABAP source code if SAP manager is available
	var deploymentResult *types.DeploymentResult
	if request.SourceCode != "" && mm.sapManager != nil {
		log.Printf("MCP: Attempting ABAP deployment for tool '%s' (Program: %s)",
			request.Template.Name, request.DeploymentSettings.ObjectName)

		// Fix common ABAP issues (lowercase REPORT, etc.); a class is sent as it is
		fixedSourceCode := request.SourceCode
		if !isClassType(request.DeploymentSettings.ObjectType) {
			fixedSourceCode = FixCommonABAPIssues(request.SourceCode)
		}

		debugMode := false
		if request.ExecutionContext != nil {
			debugMode = request.ExecutionContext.Debug
		}

		var err error
		deploymentResult, err = mm.sapManager.CreateABAP(
			fixedSourceCode,
			request.DeploymentSettings.ObjectType,
			request.DeploymentSettings.ObjectName,
			debugMode,
		)
		if err != nil {
			log.Printf("MCP: ABAP deployment failed for tool '%s': %v",
				request.Template.Name, err)
			errText := fmt.Sprintf("ABAP deployment failed: %v", err)
			if userFacing(err) {
				errText = err.Error() // a typed HTTP error is already the final message
			}
			return &types.ToolCreationResponse{
				Success:   false,
				Error:     errText,
				RequestID: generateRequestID(),
				NextSteps: []string{
					"Validate ABAP syntax using 'sap_validate_abap'",
					"Verify SAP system connectivity",
					"Check if program name already exists in SAP",
					"Review ABAP error messages for specific issues",
				},
			}, nil
		}

		if !deploymentResult.Success {
			log.Printf("MCP: ABAP deployment validation failed for tool '%s': %s",
				request.Template.Name, deploymentResult.Error)

			// Start with the actual ABAP error messages
			nextSteps := []string{
				"🔴 ABAP DEPLOYMENT ERRORS:",
				"",
			}

			// Add the actual error message from SAP
			if deploymentResult.Error != "" {
				// Split the error message by lines if it contains multiple errors
				errorLines := strings.Split(deploymentResult.Error, "] [")
				for _, line := range errorLines {
					// Clean up the line
					line = strings.TrimSpace(line)
					line = strings.TrimPrefix(line, "[")
					line = strings.TrimSuffix(line, "]")
					if line != "" {
						nextSteps = append(nextSteps, fmt.Sprintf("  • %s", line))
					}
				}
				nextSteps = append(nextSteps, "")
			}

			// Provide better guidance based on common errors
			errorMsg := deploymentResult.Error

			if strings.Contains(errorMsg, "FUNCTION") || strings.Contains(errorMsg, "FUNCTION-POOL") {
				nextSteps = append(nextSteps,
					"💡 GUIDANCE:",
					"❌ WRONG: Do not use FUNCTION modules - Use FORM subroutines instead",
					"✅ CORRECT: Use 'REPORT ZSF_DT_MY_LOOKUP.' followed by 'FORM execute...'",
					"")
			}

			if strings.Contains(errorMsg, "REPORT/PROGRAM statement is missing") || strings.Contains(errorMsg, "CLASS") {
				nextSteps = append(nextSteps,
					"💡 GUIDANCE:",
					"❌ WRONG: Do not use standalone CLASS definitions",
					"✅ CORRECT: Start with 'REPORT ZSF_DT_MY_LOOKUP.' then use FORM/ENDFORM",
					"")
			}

			if strings.Contains(errorMsg, "Generation error") || strings.Contains(errorMsg, "sy-subrc=8") {
				nextSteps = append(nextSteps,
					"💡 GUIDANCE:",
					"⚠️ The ABAP code structure is incorrect for ZBAPI framework",
					"")
			}

			// Always provide the correct template structure
			nextSteps = append(nextSteps,
				"📝 CORRECT ZBAPI STRUCTURE (for my_lookup tool):",
				"```abap",
				"REPORT ZSF_DT_MY_LOOKUP.",
				"",
				"FORM execute USING it_params TYPE ztt_zmcp_params",
				"             CHANGING ct_result TYPE ztt_zmcp_params",
				"                      ct_messages TYPE bapiret2_t.",
				"",
				"  \" Clear output parameters",
				"  CLEAR: ct_result, ct_messages.",
				"  ",
				"  \" Read input parameters",
				"  DATA: lv_table_name TYPE string,",
				"        lv_where_clause TYPE string,",
				"        lv_max_rows TYPE i VALUE 100.",
				"  ",
				"  READ TABLE it_params INTO DATA(ls_param) WITH KEY name = 'table_name'.",
				"  IF sy-subrc = 0.",
				"    lv_table_name = ls_param-value.",
				"  ENDIF.",
				"  ",
				"  READ TABLE it_params INTO ls_param WITH KEY name = 'where_clause'.",
				"  IF sy-subrc = 0.",
				"    lv_where_clause = ls_param-value.",
				"  ENDIF.",
				"  ",
				"  READ TABLE it_params INTO ls_param WITH KEY name = 'max_rows'.",
				"  IF sy-subrc = 0.",
				"    lv_max_rows = ls_param-value.",
				"  ENDIF.",
				"  ",
				"  \" Dynamic query implementation",
				"  DATA: lr_data TYPE REF TO data.",
				"  FIELD-SYMBOLS: <fs_table> TYPE STANDARD TABLE.",
				"  ",
				"  TRY.",
				"      CREATE DATA lr_data TYPE STANDARD TABLE OF (lv_table_name).",
				"      ASSIGN lr_data->* TO <fs_table>.",
				"      ",
				"      IF lv_where_clause IS NOT INITIAL.",
				"        SELECT * FROM (lv_table_name)",
				"          INTO TABLE <fs_table>",
				"          UP TO lv_max_rows ROWS",
				"          WHERE (lv_where_clause).",
				"      ELSE.",
				"        SELECT * FROM (lv_table_name)",
				"          INTO TABLE <fs_table>",
				"          UP TO lv_max_rows ROWS.",
				"      ENDIF.",
				"      ",
				"      \" Build JSON response",
				"      DATA: lv_json TYPE string.",
				"      lv_json = '{\"status\": \"success\", \"row_count\": ' && lines( <fs_table> ) && '}'.",
				"      ",
				"      \" Return result",
				"      APPEND VALUE #( name = 'RESULT' value = lv_json ) TO ct_result.",
				"      ",
				"    CATCH cx_root INTO DATA(lx_error).",
				"      DATA(lv_error_json) = '{\"status\": \"error\", \"message\": \"' && lx_error->get_text( ) && '\"}'.",
				"      APPEND VALUE #( name = 'RESULT' value = lv_error_json ) TO ct_result.",
				"  ENDTRY.",
				"  ",
				"ENDFORM.",
				"```")

			return &types.ToolCreationResponse{
				Success:          false,
				Error:            fmt.Sprintf("ABAP deployment failed: %s", deploymentResult.Error),
				DeploymentResult: deploymentResult,
				RequestID:        generateRequestID(),
				NextSteps:        nextSteps,
			}, nil
		}
		log.Printf("MCP: ABAP deployment successful for tool '%s' (Program: %s)",
			request.Template.Name, request.DeploymentSettings.ObjectName)
	} else if request.SourceCode != "" {
		log.Printf("MCP: WARNING - ABAP source provided but SAP Manager is nil for tool '%s'",
			request.Template.Name)
	} else if request.SourceCode == "" {
		log.Printf("MCP: No ABAP source code provided for tool '%s'", request.Template.Name)
	}

	// Create tool runtime configuration using RuntimeManager
	response, err := mm.runtimeManager.CreateToolRuntime(request)
	if err != nil {
		return &types.ToolCreationResponse{
			Success:   false,
			Error:     fmt.Sprintf("Failed to create tool runtime: %v", err),
			RequestID: generateRequestID(),
			NextSteps: []string{
				"Verify tool name doesn't conflict with existing tools",
				"Check file system permissions for ~/.sapfever/",
				"Ensure valid tool template structure",
			},
		}, nil
	}

	// Check if runtime creation was successful
	if !response.Success {
		return response, nil // Return as-is, RuntimeManager already provides error details
	}

	// Register tool with MCP
	if response.Runtime != nil {
		if err := mm.RegisterTool(response.Runtime); err != nil {
			// Try to clean up the created tool
			_ = mm.runtimeManager.DeleteToolRuntime(response.Runtime.Template.Name)

			return &types.ToolCreationResponse{
				Success:   false,
				Error:     fmt.Sprintf("Failed to register tool with MCP: %v", err),
				RequestID: generateRequestID(),
				NextSteps: []string{
					"Restart MCP server to reload configurations",
					"Check MCP server logs for registration errors",
					"Manually register using 'sap_manage_config'",
				},
			}, nil
		}
	}

	// Add deployment result to response if available
	if deploymentResult != nil {
		response.DeploymentResult = deploymentResult

		// Update the runtime's deployment status if deployment was successful
		if response.Runtime != nil && deploymentResult.Success && request.Template != nil {
			// Get ACTUAL SAP system ID (e.g., "DEV"), not config key
			actualSystemID := mm.config.SystemID
			if actualSystemID == "" {
				actualSystemID = mm.config.DefaultSystem
			}

			if actualSystemID != "" {
				deploymentStatus := types.SystemDeploymentStatus{
					SystemID:       actualSystemID,
					User:           request.ExecutionContext.UserID,
					LastDeployment: time.Now(),
					Status:         "DEPLOYED",
					Version:        request.Template.Version,
					ProgramName:    request.DeploymentSettings.ObjectName,
					DeployedBy:     "mcp",
					AutoDeployment: false, // This is MCP create_tool, not auto-deployment
				}

				// Use runtime manager's UpdateDeploymentStatus method
				if updateErr := mm.runtimeManager.UpdateDeploymentStatus(
					request.Template.Name,
					actualSystemID,
					deploymentStatus,
				); updateErr != nil {
					log.Printf("MCP: Warning - Failed to update deployment status for tool '%s' on %s: %v",
						request.Template.Name, actualSystemID, updateErr)
				} else {
					log.Printf("MCP: Deployment status updated for tool '%s' on system '%s'",
						request.Template.Name, actualSystemID)
				}
			}
		}
	}

	// Add success next steps
	if response.NextSteps == nil {
		response.NextSteps = []string{
			"⚠️  IMPORTANT: Restart your MCP client (Claude Desktop) to register this new tool",
			"   • MCP clients cache the tool list on startup",
			"   • New tools won't appear until you restart the client",
			"   • After restart, the tool will be available in your tool list",
			"",
			fmt.Sprintf("After restart, test the tool using: sap_%s", request.Template.Name),
			"View tool configuration: sap_manage_config operation=list",
			"Update if needed: sap_update_tool",
		}
	}
	response.Message = fmt.Sprintf("Tool '%s' created and deployed successfully. Restart your MCP client to use it.", request.Template.Name)

	return response, nil
}

// UpdateTool updates an existing dynamic tool
func (mm *mcpManager) UpdateTool(request *types.ToolUpdateRequest) (*types.ToolUpdateResponse, error) {
	if request == nil {
		return nil, fmt.Errorf("update request cannot be nil")
	}

	// A class tool with new source is redeployed first through the SAP
	// manager (over ADT, a new session per call, so an execute afterwards runs
	// the new version); a program tool is updated locally exactly as before.
	if mm.runtimeManager == nil {
		return nil, fmt.Errorf("runtime manager is not initialized")
	}
	if request.SourceCode != nil && *request.SourceCode != "" {
		rt, err := mm.runtimeManager.LoadToolRuntime(request.Name)
		if err == nil && rt.Template != nil && ToolKindOf(rt.Template) == ToolKindClass {
			if mm.sapManager == nil {
				return &types.ToolUpdateResponse{Success: false, Error: "SAP manager not available", RequestID: generateRequestID()}, nil
			}
			debug := request.ExecutionContext != nil && request.ExecutionContext.Debug
			res, derr := mm.sapManager.UpdateABAP(*request.SourceCode, "CLAS", rt.Template.SAPClass, debug)
			if derr != nil {
				if userFacing(derr) {
					return nil, derr
				}
				return &types.ToolUpdateResponse{Success: false, Error: fmt.Sprintf("ABAP deployment failed: %v", derr), RequestID: generateRequestID()}, nil
			}
			if res != nil && !res.Success {
				return &types.ToolUpdateResponse{Success: false, Error: fmt.Sprintf("ABAP deployment failed: %s", res.Error), DeploymentResult: res, RequestID: generateRequestID()}, nil
			}
		}
	}
	// Update tool via RuntimeManager
	response, err := mm.runtimeManager.UpdateToolRuntime(request)
	if err != nil {
		return nil, err
	}

	// If update was successful and runtime is returned, update registration
	if response.Success && response.Runtime != nil {
		if err := mm.UpdateToolRegistration(response.Runtime); err != nil {
			response.Warnings = append(response.Warnings,
				fmt.Sprintf("Tool updated but MCP registration update failed: %v", err))
		}
	}

	return response, nil
}

// CreateResource creates a new dynamic resource with MCP-specific error guidance
// This method follows the manager chain pattern: MCP Manager → Runtime Manager → SAP Manager
func (mm *mcpManager) CreateResource(request *types.ResourceCreationRequest) (*types.ResourceCreationResponse, error) {
	if request == nil {
		return nil, fmt.Errorf("creation request cannot be nil")
	}

	// Validate request context
	if request.ExecutionContext == nil {
		return nil, fmt.Errorf("execution context is required")
	}

	// Record checks, as for tools.
	if err := mm.checkRecordClaim(ResourceClaim(request.Template.Name, request.Template)); err != nil {
		return nil, err
	}

	// Set deployment settings for auto-deployment
	defType, defName := "PROG", request.Template.SAPProgram
	if request.Template.SAPClass != "" && request.Template.SAPProgram == "" {
		defType, defName = "CLAS", request.Template.SAPClass
	}
	if request.DeploymentSettings == nil {
		request.DeploymentSettings = &types.DeploymentSettings{
			AutoDeploy: true, // Default to auto-deploy for MCP
			ObjectType: defType,
			ObjectName: defName,
			DevClass:   "$TMP", // Default to local package
		}
	} else {
		// Ensure auto-deploy is enabled for MCP
		request.DeploymentSettings.AutoDeploy = true
		if request.DeploymentSettings.ObjectName == "" {
			request.DeploymentSettings.ObjectName = defName
		}
		if request.DeploymentSettings.ObjectType == "" {
			request.DeploymentSettings.ObjectType = defType
		}
	}

	// Deploy ABAP source code if SAP manager is available
	var deploymentResult *types.DeploymentResult
	if request.SourceCode != "" && mm.sapManager != nil {
		// Fix common ABAP issues (lowercase REPORT, etc.)
		fixedSourceCode := request.SourceCode
		if !isClassType(request.DeploymentSettings.ObjectType) {
			fixedSourceCode = FixCommonABAPIssues(request.SourceCode)
		}

		debugMode := false
		if request.ExecutionContext != nil {
			debugMode = request.ExecutionContext.Debug
		}

		var err error
		deploymentResult, err = mm.sapManager.CreateABAP(
			fixedSourceCode,
			request.DeploymentSettings.ObjectType,
			request.DeploymentSettings.ObjectName,
			debugMode,
		)
		if err != nil {
			if userFacing(err) {
				return &types.ResourceCreationResponse{Success: false, Error: err.Error(), RequestID: generateRequestID()}, nil
			}
			return &types.ResourceCreationResponse{
				Success:   false,
				Error:     fmt.Sprintf("ABAP deployment failed: %v", err),
				RequestID: generateRequestID(),
				NextSteps: []string{
					"Validate ABAP syntax using 'sap_validate_abap'",
					"Verify SAP system connectivity",
					"Check if program name already exists in SAP",
					"Review ABAP error messages for specific issues",
				},
			}, nil
		}

		if !deploymentResult.Success {
			return &types.ResourceCreationResponse{
				Success:          false,
				Error:            fmt.Sprintf("ABAP deployment failed: %s", deploymentResult.Error),
				DeploymentResult: deploymentResult,
				RequestID:        generateRequestID(),
				NextSteps: []string{
					"Fix ABAP syntax errors indicated in the deployment result",
					"Ensure all required SAP objects and dependencies exist",
					"Try deploying with debug mode enabled for more details",
				},
			}, nil
		}
	}

	// Create resource runtime configuration using RuntimeManager
	response, err := mm.runtimeManager.CreateResourceRuntime(request)
	if err != nil {
		return &types.ResourceCreationResponse{
			Success:   false,
			Error:     fmt.Sprintf("Failed to create resource runtime: %v", err),
			RequestID: generateRequestID(),
			NextSteps: []string{
				"Verify resource name doesn't conflict with existing resources",
				"Check file system permissions for ~/.sapfever/",
				"Ensure valid resource template structure",
			},
		}, nil
	}

	// Check if runtime creation was successful
	if !response.Success {
		return response, nil // Return as-is, RuntimeManager already provides error details
	}

	// Register resource with MCP
	if response.Runtime != nil {
		if err := mm.RegisterResource(response.Runtime); err != nil {
			// Try to clean up the created resource
			_ = mm.runtimeManager.DeleteResourceRuntime(response.Runtime.Template.Name)

			return &types.ResourceCreationResponse{
				Success:   false,
				Error:     fmt.Sprintf("Failed to register resource with MCP: %v", err),
				RequestID: generateRequestID(),
				NextSteps: []string{
					"Restart MCP server to reload configurations",
					"Check MCP server logs for registration errors",
					"Manually register using 'sap_manage_config'",
				},
			}, nil
		}
	}

	// Add deployment result to response if available
	if deploymentResult != nil {
		response.DeploymentResult = deploymentResult

		// Update the runtime's deployment status if deployment was successful
		if response.Runtime != nil && deploymentResult.Success && request.Template != nil {
			// Get ACTUAL SAP system ID (e.g., "DEV"), not config key
			actualSystemID := mm.config.SystemID
			if actualSystemID == "" {
				actualSystemID = mm.config.DefaultSystem
			}

			if actualSystemID != "" {
				deploymentStatus := types.SystemDeploymentStatus{
					SystemID:       actualSystemID,
					User:           request.ExecutionContext.UserID,
					LastDeployment: time.Now(),
					Status:         "DEPLOYED",
					Version:        request.Template.Version,
					ProgramName:    request.DeploymentSettings.ObjectName,
					DeployedBy:     "mcp",
					AutoDeployment: false, // This is MCP create_resource, not auto-deployment
				}

				// Use runtime manager's UpdateDeploymentStatus method
				if updateErr := mm.runtimeManager.UpdateDeploymentStatus(
					request.Template.Name,
					actualSystemID,
					deploymentStatus,
				); updateErr != nil {
					log.Printf("MCP: Warning - Failed to update deployment status for resource '%s' on %s: %v",
						request.Template.Name, actualSystemID, updateErr)
				} else {
					log.Printf("MCP: Deployment status updated for resource '%s' on system '%s'",
						request.Template.Name, actualSystemID)
				}
			}
		}
	}

	// Add success next steps
	if response.NextSteps == nil {
		response.NextSteps = []string{
			"⚠️  IMPORTANT: Restart your MCP client (Claude Desktop) to register this new resource",
			"   • MCP clients cache the resource list on startup",
			"   • New resources won't appear until you restart the client",
			"   • After restart, the resource will be available in your resource list",
			"",
			fmt.Sprintf("After restart, access the resource: %s", request.Template.URI),
			"View resource configuration: sap_manage_config operation=list",
			"Update if needed: sap_update_resource",
		}
	}
	response.Message = fmt.Sprintf("Resource '%s' created and deployed successfully. Restart your MCP client to use it.", request.Template.Name)

	return response, nil
}

// UpdateResource updates an existing dynamic resource
func (mm *mcpManager) UpdateResource(request *types.ResourceUpdateRequest) (*types.ResourceUpdateResponse, error) {
	if request == nil {
		return nil, fmt.Errorf("update request cannot be nil")
	}

	// A class resource with new source is redeployed first through the SAP
	// manager (over ADT); a program resource is updated locally as before.
	if request.SourceCode != nil && *request.SourceCode != "" && mm.runtimeManager != nil {
		rt, lerr := mm.runtimeManager.LoadResourceRuntime(request.Name)
		if lerr == nil && rt.Template != nil && rt.Template.SAPClass != "" && rt.Template.SAPProgram == "" {
			if mm.sapManager == nil {
				return &types.ResourceUpdateResponse{Success: false, Error: "SAP manager not available", RequestID: generateRequestID()}, nil
			}
			debug := request.ExecutionContext != nil && request.ExecutionContext.Debug
			res, derr := mm.sapManager.UpdateABAP(*request.SourceCode, "CLAS", rt.Template.SAPClass, debug)
			if derr != nil {
				if userFacing(derr) {
					return nil, derr
				}
				return &types.ResourceUpdateResponse{Success: false, Error: fmt.Sprintf("ABAP deployment failed: %v", derr), RequestID: generateRequestID()}, nil
			}
			if res != nil && !res.Success {
				return &types.ResourceUpdateResponse{Success: false, Error: fmt.Sprintf("ABAP deployment failed: %s", res.Error), RequestID: generateRequestID()}, nil
			}
		}
	}

	// Update resource via RuntimeManager
	response, err := mm.runtimeManager.UpdateResourceRuntime(request)
	if err != nil {
		return nil, err
	}

	// If update was successful and runtime is returned, update registration
	if response.Success && response.Runtime != nil {
		if err := mm.UpdateResourceRegistration(response.Runtime); err != nil {
			response.Warnings = append(response.Warnings,
				fmt.Sprintf("Resource updated but MCP registration update failed: %v", err))
		}
	}

	return response, nil
}

// DeleteTool deletes a tool following the manager chain pattern
// MCP Manager → Runtime Manager (file deletion)
func (mm *mcpManager) DeleteTool(name string) error {
	if name == "" {
		return fmt.Errorf("tool name cannot be empty")
	}

	// Unregister from MCP Manager first
	if err := mm.UnregisterTool(name); err != nil {
		log.Printf("Warning: Failed to unregister tool '%s': %v", name, err)
	}

	// Delete via Runtime Manager (deletes configuration file)
	if err := mm.runtimeManager.DeleteToolRuntime(name); err != nil {
		return fmt.Errorf("failed to delete tool '%s': %w", name, err)
	}

	log.Printf("MCP Manager: Tool '%s' deleted successfully", name)
	return nil
}

// DeleteResource deletes a resource following the manager chain pattern
// MCP Manager → Runtime Manager (file deletion)
func (mm *mcpManager) DeleteResource(name string) error {
	if name == "" {
		return fmt.Errorf("resource name cannot be empty")
	}

	// Unregister from MCP Manager first
	if err := mm.UnregisterResource(name); err != nil {
		log.Printf("Warning: Failed to unregister resource '%s': %v", name, err)
	}

	// Delete via Runtime Manager (deletes configuration file)
	if err := mm.runtimeManager.DeleteResourceRuntime(name); err != nil {
		return fmt.Errorf("failed to delete resource '%s': %w", name, err)
	}

	log.Printf("MCP Manager: Resource '%s' deleted successfully", name)
	return nil
}

// buildOptimizedLLMResponse creates a compact JSON response for LLM consumption
// Reduces token usage by 70-80% while preserving essential business data and SAP messages
//
// ZBAPI Response Structure (from ABAP):
//
//	{"STATUS":"success","DATA":<RESULT_VALUE>,"RAW_DATA":{...},"DEBUG_INFO":{...}}
//
// Optimizations:
// - Removes STRUCTURED wrapper (saves ~30 tokens)
// - Removes DEBUG_INFO metadata (saves ~40 tokens)
// - Removes STATUS field (saves ~5 tokens)
// - Removes DECOMPRESSED/RAW_DATA when empty (saves ~20 tokens)
// - Compacts SAP messages to type+text only (saves ~15 tokens per message)
// - Uses lowercase field names for readability
// - **NEW**: Detects if RESULT itself contains full structure and extracts inner DATA only
//
// Example output:
//
//	{
//	  "data": {"month": "01", "year": "2025", "revenue": 5000000},
//	  "messages": [
//	    {"type": "S", "text": "Query executed successfully"},
//	    {"type": "W", "text": "Performance could be improved"}
//	  ]
//	}
func buildOptimizedLLMResponse(sapResult *sap.ZBAPIResponse) (string, error) {
	if sapResult == nil {
		return "{}", nil
	}

	// Build compact response structure
	response := make(map[string]interface{})

	// 1. Extract business data from STRUCTURED (status removed for token optimization)
	if sapResult.Structured != nil {
		// Add business data (unmarshal from RawMessage)
		if len(sapResult.Structured.Data) > 0 {
			var data interface{}
			if err := json.Unmarshal(sapResult.Structured.Data, &data); err == nil {
				// CRITICAL FIX: Check if RESULT parameter itself contains the full ZBAPI structure
				// This happens when tools return {"STATUS":"...", "DATA":..., "RAW_DATA":..., "DEBUG_INFO":...}
				if dataMap, ok := data.(map[string]interface{}); ok {
					// Check if this is a nested ZBAPI structure (has STATUS, DATA, RAW_DATA, DEBUG_INFO)
					if _, hasStatus := dataMap["STATUS"]; hasStatus {
						if innerData, hasData := dataMap["DATA"]; hasData {
							// Extract only the inner DATA field, skip STATUS/RAW_DATA/DEBUG_INFO
							response["data"] = innerData
						} else {
							// Has STATUS but no DATA - use as-is (error case)
							response["data"] = data
						}
					} else {
						// Not a nested structure - use as-is (normal case)
						response["data"] = data
					}
				} else {
					// Not a map (array or primitive) - use as-is
					response["data"] = data
				}
			}
		}

		// Include RAW_DATA only if non-empty (additional parameters beyond RESULT)
		// Note: This is RAW_DATA from the outer ZBAPI response, not from nested structure
		if len(sapResult.Structured.RawData) > 0 {
			response["raw_data"] = sapResult.Structured.RawData
		}
	}

	// 2. Compact SAP messages (type + text only, drop ID/NUMBER/extended fields)
	if len(sapResult.Messages) > 0 {
		compactMessages := make([]map[string]string, 0, len(sapResult.Messages))
		for _, msg := range sapResult.Messages {
			compactMessages = append(compactMessages, map[string]string{
				"type": msg.Type, // E=Error, W=Warning, S=Success, I=Info
				"text": msg.Message,
			})
		}
		response["messages"] = compactMessages
	}

	// Marshal to JSON
	jsonBytes, err := json.Marshal(response)
	if err != nil {
		return "", fmt.Errorf("failed to marshal optimized response: %w", err)
	}

	return string(jsonBytes), nil
}

// checkRecordClaim runs CheckRecordClaim against this server's record
// directory and fills in the connected system.
func (mm *mcpManager) checkRecordClaim(c RecordClaim) error {
	err := CheckRecordClaim(mm.runtimeManager, c)
	if he, ok := httpconn.AsError(err); ok && mm.config != nil {
		he.System = mm.config.SystemID
	}
	return err
}

// MCPErrorText is the MCP error text of a typed error: for the record checks
// (TOOL_NAME_CLASH, CLASS_NAME_CLASH) the code and the first line;
// otherwise the full message.
func MCPErrorText(err error) string {
	if he, ok := httpconn.AsError(err); ok && (he.Code == httpconn.CodeToolNameClash || he.Code == httpconn.CodeClassNameClash) {
		return he.Code + ": " + he.FirstLine()
	}
	return err.Error()
}

// checkParamTypes refuses an argument whose JSON type does not fit the
// declared parameter type, instead of silently turning it into text. A number
// or boolean may also arrive as a string that reads as one (the CLI sends text).
func checkParamTypes(params []types.DynamicParameter, args map[string]interface{}) error {
	for _, p := range params {
		v, ok := args[p.Name]
		if !ok || v == nil {
			continue
		}
		var bad bool
		switch strings.ToLower(p.Type) {
		case "string":
			_, isStr := v.(string)
			bad = !isStr
		case "number", "integer", "int":
			switch n := v.(type) {
			case float64:
				bad = strings.ToLower(p.Type) != "number" && n != float64(int64(n))
			case int, int64, json.Number:
			case string:
				f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
				bad = err != nil || (strings.ToLower(p.Type) != "number" && f != float64(int64(f)))
			default:
				bad = true
			}
		case "boolean", "bool":
			switch b := v.(type) {
			case bool:
			case string:
				bb := strings.ToLower(strings.TrimSpace(b))
				bad = bb != "true" && bb != "false"
			default:
				bad = true
			}
		}
		if bad {
			return fmt.Errorf("invalid argument '%s': expected %s, got %T (%v)", p.Name, p.Type, v, v)
		}
	}
	return nil
}
