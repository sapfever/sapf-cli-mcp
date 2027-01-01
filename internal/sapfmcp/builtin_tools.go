// SPDX-License-Identifier: Apache-2.0

package sapfmcp

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/managers"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/templates"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
)

// registerBuiltinCustomerMCPTools registers only the built-in MCP tools for customer version (dynamic tools handled via auto-deployment)
// httpClassToolHelp is the sap_create_tool description on an HTTP system,
// where a tool is a class, not a program.
const httpClassToolHelp = `Create new dynamic SAP tools for MCP access (HTTP system)

An HTTP tool is an ABAP class named ZCL_SF_<TOOL_NAME> (30 characters at most) that implements ZIF_SAPFEVER_TOOL. Use built-in types only. No FORM, REPORT or PARAMETERS statements.

REQUIRED PATTERN:
CLASS zcl_sf_tool_name DEFINITION PUBLIC FINAL CREATE PUBLIC.
  PUBLIC SECTION.
    INTERFACES zif_sapfever_tool.
ENDCLASS.

CLASS zcl_sf_tool_name IMPLEMENTATION.
  METHOD zif_sapfever_tool~execute.
    " it_params: name/value pairs in. et_result: name/value pairs out, the tool's JSON in a row named RESULT.
    " et_messages: lines starting with E: W: S: or I:; any E: line fails the call.
  ENDMETHOD.
ENDCLASS.

The class is created in $TMP over ADT and activated.`

// httpClassResourceHelp is the sap_create_resource description on an HTTP
// system: a resource is a class implementing the same interface as a tool.
const httpClassResourceHelp = `Create new dynamic SAP resources for MCP access (HTTP system)

An HTTP resource is an ABAP class named ZCL_SF_<RESOURCE_NAME> (30 characters at most) that implements ZIF_SAPFEVER_TOOL, exactly like a tool. Built-in types only. A resource reads data and must not change it.

The class is created in $TMP over ADT and activated.`

func registerBuiltinCustomerMCPTools(mcpServer *server.MCPServer, mcpManager managers.MCPManager, runtimeManager managers.RuntimeManager, httpMode bool) error {
	toolsRegistered := 0

	// Register the built-in MCP tools.

	// sap_validate_abap - ABAP validation for MCP workflow
	validateTool := mcp.NewTool(
		"sap_validate_abap",
		mcp.WithDescription("Validate ABAP source code syntax and structure for MCP workflow"),
		mcp.WithString("sourceCode", mcp.Description("ABAP source code to validate"), mcp.Required()),
		mcp.WithString("objectType", mcp.Description("ABAP object type (PROG, CLAS, FUNC, etc.)"), mcp.Required()),
		mcp.WithString("objectName", mcp.Description("ABAP object name"), mcp.Required()),
		mcp.WithString("systemID", mcp.Description("Target SAP system ID (e.g., DEV)")),
		mcp.WithBoolean("debug", mcp.Description("Enable debug mode for detailed validation")),
	)

	validateHandler := func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		// Extract parameters from request
		args, ok := request.Params.Arguments.(map[string]interface{})
		if !ok {
			return mcp.NewToolResultError("Invalid request parameters"), nil
		}

		// Convert MCP request to ABAP validation request
		validationRequest := &types.ABAPValidationRequest{
			ValidationLevel: types.ValidationLevelEnhanced,
		}

		if sourceCode, ok := args["sourceCode"].(string); ok {
			validationRequest.SourceCode = sourceCode
		}

		if objectType, ok := args["objectType"].(string); ok {
			validationRequest.ObjectType = objectType
		}

		if objectName, ok := args["objectName"].(string); ok {
			validationRequest.ObjectName = objectName
		}

		if systemID, ok := args["systemID"].(string); ok {
			validationRequest.SystemID = systemID
		}

		if debug, ok := args["debug"].(bool); ok {
			validationRequest.Debug = debug
		}

		// Set execution context with customer client type
		validationRequest.ExecutionContext = &types.ExecutionContext{
			ClientType: types.ClientTypeCustomer,
			SystemID:   validationRequest.SystemID,
			UserID:     "mcp-customer",
			Debug:      validationRequest.Debug,
		}

		// Call MCP Manager to validate ABAP
		result, err := mcpManager.ValidateABAP(ctx, validationRequest)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("ABAP validation failed: %v", err)), nil
		}

		// Convert validation result to JSON
		resultJSON, err := json.Marshal(result)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to serialize validation result: %v", err)), nil
		}

		return mcp.NewToolResultText(string(resultJSON)), nil
	}

	mcpServer.AddTool(validateTool, validateHandler)
	toolsRegistered++

	// sap_create_tool - Create new dynamic tools
	createToolDescription := `Create new dynamic SAP tools for MCP access

CRITICAL: ONLY USE ZBAPI FRAMEWORK - NO FUNCTION, CLASS, or PARAMETERS statements!

REQUIRED PATTERN:
*& Report ZSF_DT_TOOL_NAME
REPORT ZSF_DT_TOOL_NAME.

FORM execute USING it_params TYPE ztt_zmcp_params
             CHANGING ct_result TYPE ztt_zmcp_params
                      ct_messages TYPE bapiret2_t.
  DATA: ls_param TYPE zmcp_param.  " Note: zmcp_param (singular) not zmcp_params

  READ TABLE it_params INTO ls_param WITH KEY name = 'PARAM_NAME'.
  IF sy-subrc = 0.
    " Use ls_param-value
  ENDIF.

  " Build JSON and append to ct_result with name = 'RESULT'
ENDFORM.

FORBIDDEN: FUNCTION/CLASS/PARAMETERS statements will fail deployment!`
	createSourceDescription := "ABAP source code following ZBAPI framework (REPORT + FORM execute)"
	if httpMode {
		createToolDescription = httpClassToolHelp
		createSourceDescription = "ABAP source of the tool class ZCL_SF_<TOOL_NAME> implementing ZIF_SAPFEVER_TOOL"
	}
	createToolTool := mcp.NewTool(
		"sap_create_tool",
		mcp.WithDescription(createToolDescription),
		mcp.WithString("name", mcp.Description("Tool name"), mcp.Required()),
		mcp.WithString("description", mcp.Description("Tool description"), mcp.Required()),
		mcp.WithString("sourceCode", mcp.Description(createSourceDescription), mcp.Required()),
		mcp.WithString("systemID", mcp.Description("Target SAP system ID (e.g., DEV)"), mcp.Required()),
		mcp.WithString("category", mcp.Description("Tool category")),
		mcp.WithString("parameters", mcp.Description("Tool parameters as JSON array (optional, will auto-extract from ABAP if not provided)")),
		mcp.WithBoolean("debug", mcp.Description("Enable debug mode")),
	)

	createToolHandler := func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		// Extract parameters from request
		args, ok := request.Params.Arguments.(map[string]interface{})
		if !ok {
			return mcp.NewToolResultError("Invalid request parameters"), nil
		}

		// Check if all required parameters are present
		name, hasName := args["name"].(string)
		description, hasDescription := args["description"].(string)
		sourceCode, hasSourceCode := args["sourceCode"].(string)
		systemID, hasSystemID := args["systemID"].(string)

		// If not all parameters are present, return interactive guidance
		if !hasName || !hasDescription || !hasSourceCode || !hasSystemID ||
			name == "" || description == "" || sourceCode == "" || systemID == "" {
			// Initialize validation guidance
			vg := &templates.ValidationGuidance{}

			// Create interactive guided tool creation workflow
			guidance := map[string]interface{}{
				"status":  "interactive_guidance",
				"message": "I'll help you create a dynamic SAP tool through an interactive process.",
				"workflow": map[string]interface{}{
					"step":        "analysis",
					"description": "Let's analyze your requirements and create the tool step by step.",
					"recommended_steps": []string{
						"1. First, I'll help you design the ABAP code for your tool",
						"2. Then we'll validate the ABAP syntax using sap_validate_abap",
						"3. We'll create the tool configuration and deploy it to your SAP system",
						"4. Finally, we'll test the tool to ensure it works correctly",
					},
					"available_tools": []string{
						"sap_validate_abap - Validate ABAP code syntax and structure",
						"sap_query_table - Query SAP tables to understand data structure",
						"sap_manage_config - Check current tool configurations",
					},
				},
				"zbapi_compliance":           vg.GetZBAPIComplianceGuidance(),
				"json_response_guide":        vg.GetJSONResponseGuidance(),
				"naming_conventions":         vg.GetNamingConventionGuidance(),
				"parameter_definition_guide": vg.GetParameterDefinitionGuidance(),
				"missing_parameters": map[string]bool{
					"name":        !hasName || name == "",
					"description": !hasDescription || description == "",
					"sourceCode":  !hasSourceCode || sourceCode == "",
					"systemID":    !hasSystemID || systemID == "",
				},
				"next_action": "Please provide all required parameters to create the tool.",
			}

			// Convert guidance to JSON
			guidanceJSON, err := json.Marshal(guidance)
			if err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("Failed to serialize guidance: %v", err)), nil
			}

			return mcp.NewToolResultText(string(guidanceJSON)), nil
		}

		// Extract optional parameters
		category, _ := args["category"].(string)
		if category == "" {
			category = "Business"
		}

		debug, _ := args["debug"].(bool)
		parametersJSON, _ := args["parameters"].(string)

		// Parse or auto-extract parameters
		var toolParameters []types.DynamicParameter
		var parameterSource string

		if parametersJSON != "" {
			// Explicit parameters provided - parse JSON
			if err := json.Unmarshal([]byte(parametersJSON), &toolParameters); err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("Invalid parameters JSON: %v", err)), nil
			}
			parameterSource = "explicit"
		} else {
			// Auto-extract from ABAP source code
			toolParameters = managers.ExtractParametersFromABAP(sourceCode)
			parameterSource = "auto-extracted"
		}

		// Create the tool creation request
		toolTemplate := &types.DynamicToolTemplate{
			Name:        name,
			Description: description,
			Category:    category,
			Version:     "1.0.0", // Default version
			Parameters:  toolParameters,
			// SAP integration details - will be auto-generated
			SAPProgram:    fmt.Sprintf("ZSF_DT_%s", strings.ToUpper(strings.ReplaceAll(name, "-", "_"))),
			SAPSubroutine: "execute",
		}
		if httpMode {
			// An HTTP tool is a class, deployed over ADT.
			class, cerr := managers.ClassNameForTool(name)
			if cerr != nil {
				return mcp.NewToolResultError(cerr.Error()), nil
			}
			toolTemplate.SAPProgram, toolTemplate.SAPSubroutine = "", ""
			toolTemplate.SAPClass, toolTemplate.SAPMethod = class, managers.ToolMethod
			toolTemplate.SystemType = httpSystemType
		}
		creationRequest := &types.ToolCreationRequest{
			Template:   toolTemplate,
			SourceCode: sourceCode,
			ExecutionContext: &types.ExecutionContext{
				ClientType: types.ClientTypeCustomer,
				SystemID:   systemID,
				UserID:     "mcp-customer",
				Debug:      debug,
			},
		}

		// Create tool via MCPManager (which handles both RuntimeManager and SAPManager)
		response, err := mcpManager.CreateTool(creationRequest)
		if err != nil {
			if managers.IsUserFacing(err) {
				return mcp.NewToolResultError(managers.MCPErrorText(err)), nil
			}
			return mcp.NewToolResultError(fmt.Sprintf("Failed to create tool: %v", err)), nil
		}

		// Check if creation was successful
		if !response.Success {
			if httpMode {
				return mcp.NewToolResultError(response.Error), nil
			}
			return mcp.NewToolResultError(fmt.Sprintf("Failed to create tool: %s", response.Error)), nil
		}

		// Use the runtime from the response
		toolRuntime := response.Runtime
		if toolRuntime == nil {
			return mcp.NewToolResultError("Tool created but runtime not returned"), nil
		}

		// Prepare success response with parameter information
		result := map[string]interface{}{
			"status":  "success",
			"message": fmt.Sprintf("Tool '%s' created successfully", name),
			"tool": map[string]interface{}{
				"name":            name,
				"description":     description,
				"category":        category,
				"enabled":         true,
				"createdAt":       response.Runtime.CreatedAt,
				"parameters":      toolParameters,
				"parameterSource": parameterSource,
			},
			"execution": map[string]interface{}{
				"validationResult": response.ValidationResult,
				"deploymentResult": response.DeploymentResult,
				"duration":         response.Duration,
			},
		}

		// Add warning if parameters were auto-extracted
		if parameterSource == "auto-extracted" && len(toolParameters) > 0 {
			result["warning"] = "Parameters were auto-extracted from ABAP code and marked as optional. Provide explicit parameters JSON for better control."
		}

		// Convert result to JSON
		resultJSON, err := json.Marshal(result)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to serialize result: %v", err)), nil
		}

		return mcp.NewToolResultText(string(resultJSON)), nil
	}

	mcpServer.AddTool(createToolTool, createToolHandler)
	toolsRegistered++

	// sap_create_resource - Create new dynamic resources
	createResourceDescription := `Create new dynamic SAP resources for MCP access

CRITICAL: ONLY USE ZBAPI FRAMEWORK - NO FUNCTION, CLASS, or PARAMETERS statements!

REQUIRED PATTERN:
*& Report ZSF_DR_RESOURCE_NAME
REPORT ZSF_DR_RESOURCE_NAME.

FORM execute USING it_params TYPE ztt_zmcp_params
             CHANGING ct_result TYPE ztt_zmcp_params
                      ct_messages TYPE bapiret2_t.
  DATA: ls_param TYPE zmcp_param.  " Note: zmcp_param (singular) not zmcp_params

  READ TABLE it_params INTO ls_param WITH KEY name = 'PARAM_NAME'.
  IF sy-subrc = 0.
    " Use ls_param-value
  ENDIF.

  " Build JSON and append to ct_result with name = 'RESULT'
ENDFORM.

FORBIDDEN: FUNCTION/CLASS/PARAMETERS statements will fail deployment!`
	createResourceSource := "ABAP source code following ZBAPI framework (REPORT + FORM execute)"
	if httpMode {
		createResourceDescription = httpClassResourceHelp
		createResourceSource = "ABAP source of the resource class ZCL_SF_<RESOURCE_NAME> implementing ZIF_SAPFEVER_TOOL"
	}
	createResourceTool := mcp.NewTool(
		"sap_create_resource",
		mcp.WithDescription(createResourceDescription),
		mcp.WithString("name", mcp.Description("Resource name"), mcp.Required()),
		mcp.WithString("description", mcp.Description("Resource description"), mcp.Required()),
		mcp.WithString("sourceCode", mcp.Description(createResourceSource), mcp.Required()),
		mcp.WithString("systemID", mcp.Description("Target SAP system ID (e.g., DEV)"), mcp.Required()),
		mcp.WithString("mimeType", mcp.Description("Resource MIME type")),
		mcp.WithString("parameters", mcp.Description("Resource parameters as JSON array (optional, will auto-extract from ABAP if not provided)")),
		mcp.WithBoolean("debug", mcp.Description("Enable debug mode")),
	)

	createResourceHandler := func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		// Extract parameters from request
		args, ok := request.Params.Arguments.(map[string]interface{})
		if !ok {
			return mcp.NewToolResultError("Invalid request parameters"), nil
		}

		// Check if all required parameters are present
		name, hasName := args["name"].(string)
		description, hasDescription := args["description"].(string)
		sourceCode, hasSourceCode := args["sourceCode"].(string)
		systemID, hasSystemID := args["systemID"].(string)

		// If not all parameters are present, return interactive guidance
		if !hasName || !hasDescription || !hasSourceCode || !hasSystemID ||
			name == "" || description == "" || sourceCode == "" || systemID == "" {
			// Initialize validation guidance
			vg := &templates.ValidationGuidance{}

			// Create interactive guided resource creation workflow
			guidance := map[string]interface{}{
				"status":  "interactive_guidance",
				"message": "I'll help you create a dynamic SAP resource through an interactive process.",
				"workflow": map[string]interface{}{
					"step":        "analysis",
					"description": "Let's analyze your requirements and create the resource step by step.",
					"recommended_steps": []string{
						"1. First, I'll help you design the ABAP code for your resource",
						"2. Then we'll validate the ABAP syntax using sap_validate_abap",
						"3. We'll create the resource configuration and deploy it to your SAP system",
						"4. Finally, we'll test the resource to ensure it works correctly",
					},
					"available_tools": []string{
						"sap_validate_abap - Validate ABAP code syntax and structure",
						"sap_query_table - Query SAP tables to understand data structure",
						"sap_manage_config - Check current resource configurations",
					},
				},
				"zbapi_compliance":           vg.GetZBAPIComplianceGuidance(),
				"json_response_guide":        vg.GetJSONResponseGuidance(),
				"naming_conventions":         vg.GetNamingConventionGuidance(),
				"parameter_definition_guide": vg.GetParameterDefinitionGuidance(),
				"resource_guidance":          vg.GetCLIResourceGuidanceSummary(),
				"missing_parameters": map[string]bool{
					"name":        !hasName || name == "",
					"description": !hasDescription || description == "",
					"sourceCode":  !hasSourceCode || sourceCode == "",
					"systemID":    !hasSystemID || systemID == "",
				},
				"next_action": "Please provide all required parameters to create the resource.",
			}

			// Convert guidance to JSON
			guidanceJSON, err := json.Marshal(guidance)
			if err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("Failed to serialize guidance: %v", err)), nil
			}

			return mcp.NewToolResultText(string(guidanceJSON)), nil
		}

		// Extract optional parameters
		mimeType, _ := args["mimeType"].(string)
		if mimeType == "" {
			mimeType = "application/json"
		}

		debug, _ := args["debug"].(bool)
		parametersJSON, _ := args["parameters"].(string)

		// Parse or auto-extract parameters
		var resourceParameters []types.DynamicParameter
		var parameterSource string

		if parametersJSON != "" {
			// Explicit parameters provided - parse JSON
			if err := json.Unmarshal([]byte(parametersJSON), &resourceParameters); err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("Invalid parameters JSON: %v", err)), nil
			}
			parameterSource = "explicit"
		} else {
			// Auto-extract from ABAP source code
			resourceParameters = managers.ExtractParametersFromABAP(sourceCode)
			parameterSource = "auto-extracted"
		}

		// Create the resource creation request
		resourceTemplate := &types.DynamicResourceTemplate{
			Name:        name,
			Description: description,
			URI:         fmt.Sprintf("sap://resource/%s", name),
			Version:     "1.0.0", // Default version
			Parameters:  resourceParameters,
			// SAP integration details - will be auto-generated
			SAPProgram:    fmt.Sprintf("ZSF_DR_%s", strings.ToUpper(strings.ReplaceAll(name, "-", "_"))),
			SAPSubroutine: "execute",
		}
		if httpMode {
			// An HTTP resource is a class, deployed over ADT.
			class, cerr := managers.ClassNameForTool(name)
			if cerr != nil {
				return mcp.NewToolResultError(cerr.Error()), nil
			}
			resourceTemplate.SAPProgram, resourceTemplate.SAPSubroutine = "", ""
			resourceTemplate.SAPClass, resourceTemplate.SAPMethod = class, managers.ToolMethod
			resourceTemplate.SystemType = httpSystemType
		}
		creationRequest := &types.ResourceCreationRequest{
			Template:   resourceTemplate,
			SourceCode: sourceCode,
			ExecutionContext: &types.ExecutionContext{
				ClientType: types.ClientTypeCustomer,
				SystemID:   systemID,
				UserID:     "mcp-customer",
				Debug:      debug,
			},
		}

		// Create resource via MCPManager (which handles both RuntimeManager and SAPManager)
		response, err := mcpManager.CreateResource(creationRequest)
		if err != nil {
			if managers.IsUserFacing(err) {
				return mcp.NewToolResultError(managers.MCPErrorText(err)), nil
			}
			return mcp.NewToolResultError(fmt.Sprintf("Failed to create resource: %v", err)), nil
		}

		// Check if creation was successful
		if !response.Success {
			if httpMode {
				return mcp.NewToolResultError(response.Error), nil
			}
			return mcp.NewToolResultError(fmt.Sprintf("Failed to create resource: %s", response.Error)), nil
		}

		// Use the runtime from the response
		resourceRuntime := response.Runtime
		if resourceRuntime == nil {
			return mcp.NewToolResultError("Resource created but runtime not returned"), nil
		}

		// Prepare success response with parameter information
		result := map[string]interface{}{
			"status":  "success",
			"message": fmt.Sprintf("Resource '%s' created successfully", name),
			"resource": map[string]interface{}{
				"name":            name,
				"description":     description,
				"mimeType":        mimeType,
				"enabled":         true,
				"uri":             resourceRuntime.URI,
				"parameters":      resourceParameters,
				"parameterSource": parameterSource,
			},
			"execution": map[string]interface{}{
				"runtime":  response.Runtime.Template.Name,
				"duration": response.Duration,
			},
		}

		// Add warning if parameters were auto-extracted
		if parameterSource == "auto-extracted" && len(resourceParameters) > 0 {
			result["warning"] = "Parameters were auto-extracted from ABAP code and marked as optional. Provide explicit parameters JSON for better control."
		}

		// Convert result to JSON
		resultJSON, err := json.Marshal(result)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to serialize result: %v", err)), nil
		}

		return mcp.NewToolResultText(string(resultJSON)), nil
	}

	mcpServer.AddTool(createResourceTool, createResourceHandler)
	toolsRegistered++

	// sap_update_tool - Update existing dynamic tools
	updateToolTool := mcp.NewTool(
		"sap_update_tool",
		mcp.WithDescription("Update existing dynamic SAP tool"),
		mcp.WithString("name", mcp.Description("Tool name"), mcp.Required()),
		mcp.WithString("sourceCode", mcp.Description("Updated ABAP source code")),
		mcp.WithString("description", mcp.Description("Updated tool description")),
		mcp.WithString("systemID", mcp.Description("Target SAP system ID")),
		mcp.WithBoolean("debug", mcp.Description("Enable debug mode")),
	)

	updateToolHandler := func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		// Extract parameters from request
		args, ok := request.Params.Arguments.(map[string]interface{})
		if !ok {
			return mcp.NewToolResultError("Invalid request parameters"), nil
		}

		name, ok := args["name"].(string)
		if !ok || name == "" {
			return mcp.NewToolResultError("Missing required parameter: name"), nil
		}

		// Load existing tool
		toolRuntime, err := runtimeManager.LoadToolRuntime(name)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Tool '%s' not found: %v", name, err)), nil
		}

		// Create update request
		updateRequest := &types.ToolUpdateRequest{
			Name: name,
			ExecutionContext: &types.ExecutionContext{
				ClientType: types.ClientTypeCustomer,
				UserID:     "mcp-customer",
			},
		}

		// Update fields if provided
		hasUpdate := false

		if sourceCode, ok := args["sourceCode"].(string); ok && sourceCode != "" {
			updateRequest.SourceCode = &sourceCode
			hasUpdate = true
		}

		if description, ok := args["description"].(string); ok && description != "" {
			if toolRuntime.Template != nil {
				toolRuntime.Template.Description = description
				hasUpdate = true
			}
		}

		if systemID, ok := args["systemID"].(string); ok && systemID != "" {
			updateRequest.ExecutionContext.SystemID = systemID
		}

		if debug, ok := args["debug"].(bool); ok {
			updateRequest.ExecutionContext.Debug = debug
		}

		if !hasUpdate {
			return mcp.NewToolResultError("No update parameters provided"), nil
		}

		// A tool of the other kind is not this server's to update.
		if httpMode && managers.ToolKindOf(toolRuntime.Template) != managers.ToolKindClass {
			return mcp.NewToolResultError(wrongKindMessage(name, managers.ToolKindOf(toolRuntime.Template))), nil
		}

		// Update tool via MCP Manager (class tools are redeployed first)
		response, err := mcpManager.UpdateTool(updateRequest)
		if err != nil {
			if managers.IsUserFacing(err) {
				return mcp.NewToolResultError(managers.MCPErrorText(err)), nil
			}
			return mcp.NewToolResultError(fmt.Sprintf("Failed to update tool: %v", err)), nil
		}
		if response == nil || !response.Success || response.Runtime == nil {
			msg := "update failed"
			if response != nil && response.Error != "" {
				msg = response.Error
			}
			return mcp.NewToolResultError(fmt.Sprintf("Failed to update tool: %s", msg)), nil
		}

		// Re-register with MCP Manager to update registration
		if err := mcpManager.UpdateToolRegistration(response.Runtime); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to update tool registration: %v", err)), nil
		}

		// Prepare success response
		result := map[string]interface{}{
			"status":  "success",
			"message": fmt.Sprintf("Tool '%s' updated successfully", name),
			"tool": map[string]interface{}{
				"name":        name,
				"description": response.Runtime.Template.Description,
				"enabled":     response.Runtime.Enabled,
				"updatedAt":   response.Runtime.UpdatedAt,
			},
			"execution": map[string]interface{}{
				"validationResult": response.ValidationResult,
				"deploymentResult": response.DeploymentResult,
				"changesSummary":   response.ChangesSummary,
				"duration":         response.Duration,
			},
		}

		// Convert result to JSON
		resultJSON, err := json.Marshal(result)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to serialize result: %v", err)), nil
		}

		return mcp.NewToolResultText(string(resultJSON)), nil
	}

	mcpServer.AddTool(updateToolTool, updateToolHandler)
	toolsRegistered++

	// sap_update_resource - Update existing dynamic resources
	updateResourceTool := mcp.NewTool(
		"sap_update_resource",
		mcp.WithDescription("Update existing dynamic SAP resource"),
		mcp.WithString("name", mcp.Description("Resource name"), mcp.Required()),
		mcp.WithString("sourceCode", mcp.Description("Updated ABAP source code")),
		mcp.WithString("description", mcp.Description("Updated resource description")),
		mcp.WithString("systemID", mcp.Description("Target SAP system ID")),
		mcp.WithBoolean("debug", mcp.Description("Enable debug mode")),
	)

	updateResourceHandler := func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		// Extract parameters from request
		args, ok := request.Params.Arguments.(map[string]interface{})
		if !ok {
			return mcp.NewToolResultError("Invalid request parameters"), nil
		}

		name, ok := args["name"].(string)
		if !ok || name == "" {
			return mcp.NewToolResultError("Missing required parameter: name"), nil
		}

		// Load existing resource
		resourceRuntime, err := runtimeManager.LoadResourceRuntime(name)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Resource '%s' not found: %v", name, err)), nil
		}

		// Create update request
		updateRequest := &types.ResourceUpdateRequest{
			Name: name,
			ExecutionContext: &types.ExecutionContext{
				ClientType: types.ClientTypeCustomer,
				UserID:     "mcp-customer",
			},
		}

		// Update fields if provided
		hasUpdate := false

		if sourceCode, ok := args["sourceCode"].(string); ok && sourceCode != "" {
			updateRequest.SourceCode = &sourceCode
			hasUpdate = true
		}

		if description, ok := args["description"].(string); ok && description != "" {
			if resourceRuntime.Template != nil {
				resourceRuntime.Template.Description = description
				hasUpdate = true
			}
		}

		if systemID, ok := args["systemID"].(string); ok && systemID != "" {
			updateRequest.ExecutionContext.SystemID = systemID
		}

		if debug, ok := args["debug"].(bool); ok {
			updateRequest.ExecutionContext.Debug = debug
		}

		if !hasUpdate {
			return mcp.NewToolResultError("No update parameters provided"), nil
		}

		// Update resource via RuntimeManager
		response, err := mcpManager.UpdateResource(updateRequest)
		if err != nil {
			if managers.IsUserFacing(err) {
				return mcp.NewToolResultError(managers.MCPErrorText(err)), nil
			}
			return mcp.NewToolResultError(fmt.Sprintf("Failed to update resource: %v", err)), nil
		}
		if response == nil || !response.Success || response.Runtime == nil {
			msg := "update failed"
			if response != nil && response.Error != "" {
				msg = response.Error
			}
			return mcp.NewToolResultError(fmt.Sprintf("Failed to update resource: %s", msg)), nil
		}

		// Re-register with MCP Manager to update registration
		if err := mcpManager.UpdateResourceRegistration(response.Runtime); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to update resource registration: %v", err)), nil
		}

		// Prepare success response
		result := map[string]interface{}{
			"status":  "success",
			"message": fmt.Sprintf("Resource '%s' updated successfully", name),
			"resource": map[string]interface{}{
				"name":        name,
				"description": response.Runtime.Template.Description,
				"enabled":     response.Runtime.Enabled,
				"uri":         response.Runtime.URI,
				"mimeType":    response.Runtime.MIMEType,
			},
			"execution": map[string]interface{}{
				"runtime":  response.Runtime.Template.Name,
				"duration": response.Duration,
			},
		}

		// Convert result to JSON
		resultJSON, err := json.Marshal(result)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to serialize result: %v", err)), nil
		}

		return mcp.NewToolResultText(string(resultJSON)), nil
	}

	mcpServer.AddTool(updateResourceTool, updateResourceHandler)
	toolsRegistered++

	// sap_manage_config - Manage MCP configurations
	manageConfigTool := mcp.NewTool(
		"sap_manage_config",
		mcp.WithDescription("Manage MCP server configurations and tool settings"),
		mcp.WithString("operation", mcp.Description("Operation: list, enable, disable, delete"), mcp.Required()),
		mcp.WithString("name", mcp.Description("Tool/resource name for specific operations")),
		mcp.WithString("systemID", mcp.Description("Target SAP system ID (e.g., DEV)")),
	)

	manageConfigHandler := func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := request.Params.Arguments.(map[string]interface{})
		if !ok {
			return mcp.NewToolResultError("Invalid request parameters"), nil
		}

		operation, ok := args["operation"].(string)
		if !ok {
			return mcp.NewToolResultError("Missing required parameter: operation"), nil
		}

		switch operation {
		case "list":
			// List all registered tools and resources - token-efficient summaries
			toolSummaries, err := mcpManager.GetRegisteredToolsSummary()
			if err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("Failed to get registered tools: %v", err)), nil
			}

			resourceSummaries, err := mcpManager.GetRegisteredResourcesSummary()
			if err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("Failed to get registered resources: %v", err)), nil
			}

			configInfo := map[string]interface{}{
				"tools":        len(toolSummaries),
				"resources":    len(resourceSummaries),
				"toolList":     toolSummaries,     // Returns concise summaries only
				"resourceList": resourceSummaries, // Returns concise summaries only
				"version":      "customer",
			}

			configJSON, err := json.Marshal(configInfo)
			if err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("Failed to serialize config info: %v", err)), nil
			}

			return mcp.NewToolResultText(string(configJSON)), nil

		case "enable":
			// Enable a tool or resource
			name, ok := args["name"].(string)
			if !ok || name == "" {
				return mcp.NewToolResultError("Missing required parameter: name"), nil
			}

			// Try to load and enable the tool
			toolRuntime, err := runtimeManager.LoadToolRuntime(name)
			if err == nil {
				// It's a tool - enable it
				toolRuntime.Enabled = true
				if err := runtimeManager.SaveToolRuntime(toolRuntime); err != nil {
					return mcp.NewToolResultError(fmt.Sprintf("Failed to enable tool '%s': %v", name, err)), nil
				}

				// Re-register with MCP Manager
				if err := mcpManager.UpdateToolRegistration(toolRuntime); err != nil {
					return mcp.NewToolResultError(fmt.Sprintf("Failed to update tool registration '%s': %v", name, err)), nil
				}

				return mcp.NewToolResultText(fmt.Sprintf("Tool '%s' has been enabled successfully", name)), nil
			}

			// Try to load and enable the resource
			resourceRuntime, err := runtimeManager.LoadResourceRuntime(name)
			if err == nil {
				// It's a resource - enable it
				resourceRuntime.Enabled = true
				if err := runtimeManager.SaveResourceRuntime(resourceRuntime); err != nil {
					return mcp.NewToolResultError(fmt.Sprintf("Failed to enable resource '%s': %v", name, err)), nil
				}

				// Re-register with MCP Manager
				if err := mcpManager.UpdateResourceRegistration(resourceRuntime); err != nil {
					return mcp.NewToolResultError(fmt.Sprintf("Failed to update resource registration '%s': %v", name, err)), nil
				}

				return mcp.NewToolResultText(fmt.Sprintf("Resource '%s' has been enabled successfully", name)), nil
			}

			return mcp.NewToolResultError(fmt.Sprintf("Tool or resource '%s' not found", name)), nil

		case "disable":
			// Disable a tool or resource
			name, ok := args["name"].(string)
			if !ok || name == "" {
				return mcp.NewToolResultError("Missing required parameter: name"), nil
			}

			// Try to load and disable the tool
			toolRuntime, err := runtimeManager.LoadToolRuntime(name)
			if err == nil {
				// It's a tool - disable it
				toolRuntime.Enabled = false
				if err := runtimeManager.SaveToolRuntime(toolRuntime); err != nil {
					return mcp.NewToolResultError(fmt.Sprintf("Failed to disable tool '%s': %v", name, err)), nil
				}

				// Unregister from MCP Manager
				if err := mcpManager.UnregisterTool(name); err != nil {
					// Log but don't fail - tool is already disabled
					log.Printf("Warning: Failed to unregister tool '%s': %v", name, err)
				}

				return mcp.NewToolResultText(fmt.Sprintf("Tool '%s' has been disabled successfully", name)), nil
			}

			// Try to load and disable the resource
			resourceRuntime, err := runtimeManager.LoadResourceRuntime(name)
			if err == nil {
				// It's a resource - disable it
				resourceRuntime.Enabled = false
				if err := runtimeManager.SaveResourceRuntime(resourceRuntime); err != nil {
					return mcp.NewToolResultError(fmt.Sprintf("Failed to disable resource '%s': %v", name, err)), nil
				}

				// Unregister from MCP Manager
				if err := mcpManager.UnregisterResource(name); err != nil {
					// Log but don't fail - resource is already disabled
					log.Printf("Warning: Failed to unregister resource '%s': %v", name, err)
				}

				return mcp.NewToolResultText(fmt.Sprintf("Resource '%s' has been disabled successfully", name)), nil
			}

			return mcp.NewToolResultError(fmt.Sprintf("Tool or resource '%s' not found", name)), nil

		case "delete":
			// Delete a tool or resource configuration
			name, ok := args["name"].(string)
			if !ok || name == "" {
				return mcp.NewToolResultError("Missing required parameter: name"), nil
			}

			// Try to delete as tool first via MCP Manager (follows manager chain pattern)
			if err := mcpManager.DeleteTool(name); err == nil {
				return mcp.NewToolResultText(fmt.Sprintf("Tool '%s' has been deleted successfully", name)), nil
			}

			// Try to delete as resource via MCP Manager
			if err := mcpManager.DeleteResource(name); err == nil {
				return mcp.NewToolResultText(fmt.Sprintf("Resource '%s' has been deleted successfully", name)), nil
			}

			return mcp.NewToolResultError(fmt.Sprintf("Tool or resource '%s' not found", name)), nil

		default:
			return mcp.NewToolResultText(fmt.Sprintf("Configuration operation '%s' not supported. Supported operations: list, enable, disable, delete", operation)), nil
		}
	}

	mcpServer.AddTool(manageConfigTool, manageConfigHandler)
	toolsRegistered++

	log.Printf("MCP: Registered %d framework tools (developer_user)", toolsRegistered)

	// Dynamic tools and resources are registered via auto-deployment in MCP Manager
	// This function only registers built-in tools with the MCP server

	return nil
}

// wrongKindMessage is the plain refusal of a tool of the other kind on this
// server (the typed TOOL_WRONG_TRANSPORT text needs the config key, which the
// MCP server does not have).
func wrongKindMessage(name, kind string) string {
	if kind == managers.ToolKindProgram {
		return fmt.Sprintf("tool '%s' is a program (RFC) tool, and this server uses HTTP, which runs class tools only.", name)
	}
	return fmt.Sprintf("tool '%s' is a class (HTTP) tool, and this server uses RFC, which runs program tools only.", name)
}

// httpSystemType is the connected system type, stamped on new class records.
var httpSystemType = "onprem"
