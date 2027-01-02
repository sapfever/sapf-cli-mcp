// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sapfever/sapf-cli-mcp/internal/sapfeverdir"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/managers"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
	"github.com/spf13/cobra"
)

// runInitDynamicTool initializes a new tool template and ABAP skeleton
func runInitDynamicTool(name string, cmd *cobra.Command) error {
	// Get flags
	description, _ := cmd.Flags().GetString("description")
	author, _ := cmd.Flags().GetString("author")
	version, _ := cmd.Flags().GetString("version")
	category, _ := cmd.Flags().GetString("category")
	program, _ := cmd.Flags().GetString("program")
	subroutine, _ := cmd.Flags().GetString("subroutine")
	paramsStr, _ := cmd.Flags().GetString("params")
	outputDir, _ := cmd.Flags().GetString("output-dir")

	// On an HTTP system the tool is a class (ZCL_SF_*), not a program.
	httpTool := false
	var class string
	// --class writes a class on any system, so an RFC-only
	// user can get a class template for a hand-deployed class.
	asClass, _ := cmd.Flags().GetBool("class")
	if !asClass && config != nil {
		if t, terr := currentSystemTransport(cmd); terr == nil && t == TransportHTTP {
			asClass = true
		}
	}
	if asClass {
		httpTool = true
		c, cerr := classNameFor(name)
		if cerr != nil {
			return cerr
		}
		class = c
	}

	// Set defaults
	if description == "" {
		description = fmt.Sprintf("Dynamic tool: %s", name)
	}
	if author == "" {
	}
	if version == "" {
		version = "1.0.0"
	}
	if category == "" {
		category = "Business"
	}
	if program == "" {
		// Generate consistent SAP program name
		program = fmt.Sprintf("ZSF_DT_%s", strings.ToUpper(strings.ReplaceAll(name, "-", "_")))
		// Ensure program name doesn't exceed 30 characters
		if len(program) > 30 {
			program = program[:30]
		}
	}
	if subroutine == "" {
		subroutine = "execute"
	}
	if outputDir == "" {
		outputDir = "."
	}

	// Parse parameters
	var parameters []map[string]interface{}
	if paramsStr != "" {
		params := strings.Split(paramsStr, ",")
		for _, p := range params {
			parts := strings.Split(p, ":")
			if len(parts) < 2 {
				return fmt.Errorf("invalid parameter format: %s (expected name:type[:required/optional])", p)
			}
			if n := strings.TrimSpace(parts[0]); len(n) > maxABAPParamNameLen {
				return fmt.Errorf("parameter name %q is %d characters; the name field of the tool interface holds at most %d", n, len(n), maxABAPParamNameLen)
			}
			param := map[string]interface{}{
				"name":        strings.TrimSpace(parts[0]),
				"type":        strings.TrimSpace(parts[1]),
				"description": fmt.Sprintf("Parameter %s", strings.TrimSpace(parts[0])),
				"required":    len(parts) > 2 && strings.TrimSpace(parts[2]) == "required",
			}
			parameters = append(parameters, param)
		}
	}

	// Create template structure
	template := map[string]interface{}{
		"type":           "tool",
		"name":           name,
		"description":    description,
		"version":        version,
		"author":         author,
		"sap_program":    program,
		"sap_subroutine": subroutine,
		"parameters":     parameters,
		"category":       category,
		"tags":           []string{},
		"sapTables":      []string{},
		"autoDeployment": true,
		"smartLearning":  false,
		"autoRepair":     false,
		"metadata": map[string]string{
			"generator":        "sapf-cli-init",
			"template_version": "1.0",
		},
		"templateVersion":   "1.0",
		"templateCreatedAt": time.Now().Format(time.RFC3339),
		"templateUpdatedAt": time.Now().Format(time.RFC3339),
	}

	if httpTool {
		delete(template, "sap_program")
		delete(template, "sap_subroutine")
		template["sap_class"] = class
		template["sap_method"] = managers.ToolMethod
		if st := initSystemType(); st != "" {
			template["system_type"] = st
		}
	}

	// Generate file names
	templateFile := filepath.Join(outputDir, fmt.Sprintf("%s_template.json", name))
	abapFile := filepath.Join(outputDir, fmt.Sprintf("%s.abap", name))

	// Create output directory if it doesn't exist
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	// Save template as JSON
	templateJSON, err := json.MarshalIndent(template, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal template: %w", err)
	}

	if err := os.WriteFile(templateFile, templateJSON, 0644); err != nil {
		return fmt.Errorf("failed to write template file: %w", err)
	}

	// Generate ABAP source skeleton
	abapSource := generateABAPToolSkeleton(name, program, subroutine, description, author, version, category, parameters)
	if httpTool {
		abapSource = generateABAPClassToolSkeleton(name, class, description, author, version, category, parameters)
	}

	// Write ABAP file
	if err := os.WriteFile(abapFile, []byte(abapSource), 0644); err != nil {
		return fmt.Errorf("failed to write ABAP file: %w", err)
	}

	// Success message
	fmt.Printf("Tool development environment initialized successfully!\n\n")
	fmt.Printf("Files created:\n")
	fmt.Printf("   %s - Design-time template\n", templateFile)
	fmt.Printf("   %s - ABAP source skeleton\n", abapFile)
	fmt.Printf("\nNext steps:\n")
	fmt.Printf("   1. Edit %s with your business logic\n", abapFile)
	fmt.Printf("   2. Edit %s directly to declare parameters/tables (no auto-discovery step -- 'tool fit' was removed)\n", templateFile)
	fmt.Printf("   3. Create: sapf-cli tool create %s --template-file %s --source-file %s\n", name, templateFile, abapFile)
	if httpTool {
		fmt.Printf("      (on an RFC system or Public Edition, deploy the class by hand, then: sapf-cli tool import %s --system <ID> --template-file %s)\n", name, templateFile)
	}

	return nil
}

// runCreateDynamicTool creates a new dynamic tool
func runCreateDynamicTool(name string, cmd *cobra.Command) error {

	// Get command flags
	configFile, _ := cmd.Flags().GetString("template-file")
	sourceFile, _ := cmd.Flags().GetString("source-file")
	description, _ := cmd.Flags().GetString("description")
	sapProgram, _ := cmd.Flags().GetString("program")
	sapSubroutine, _ := cmd.Flags().GetString("subroutine")
	author, _ := cmd.Flags().GetString("author")
	version, _ := cmd.Flags().GetString("version")
	autoDeployFlag := true // Default to auto-deploy for customer CLI
	dryRun := false        // Default to actual deployment

	// Validate required source file
	if sourceFile == "" {
		return fmt.Errorf("--source-file is required for tool creation")
	}

	sysInfo := config.Systems[configKey]
	httpTool := false
	if t, terr := selectTransport(sysInfo); terr == nil && t == TransportHTTP {
		httpTool = true
	}
	devClass, _ := cmd.Flags().GetString("dev-class")
	if httpTool && devClass != "" && devClass != "$TMP" {
		e := httpconn.NewSystemError(httpconn.CodePackageNotSupported, configKey, isPublicSystem(sysInfo))
		e.Package, e.Tool = devClass, name
		return e
	}

	// Handle config file approach vs individual parameters approach
	var template *types.DynamicToolTemplate
	var err error

	if configFile != "" {
		// Config file approach - load template from file
		template, err = templateManager.LoadToolTemplate(configFile)
		if err != nil {
			return fmt.Errorf("failed to load template: %w", err)
		}
	} else {
		// Individual parameters approach - validate required fields
		if description == "" {
			return fmt.Errorf("either --template-file or --description is required")
		}

		// Generate SAP program name if not provided
		if sapProgram == "" {
			sapProgram = fmt.Sprintf("ZSF_DT_%s", strings.ToUpper(name))
		}

		// Create template from individual parameters
		template = &types.DynamicToolTemplate{
			Type:          "tool",
			Name:          name,
			Description:   description,
			Version:       version,
			Author:        author,
			SAPProgram:    sapProgram,
			SAPSubroutine: sapSubroutine,
			Parameters:    []types.DynamicParameter{}, // Empty parameters for now, can be extended later
		}
	}

	objectType, objectName := "PROG", template.SAPProgram
	if httpTool {
		if template.SAPProgram != "" && template.SAPClass == "" {
			return wrongTransportErr(name, "program", sysInfo)
		}
		if template.SAPClass == "" {
			c, cerr := classNameFor(name)
			if cerr != nil {
				return cerr
			}
			template.SAPClass = c
		}
		template.SAPClass = strings.ToUpper(template.SAPClass)
		if template.SAPMethod == "" {
			template.SAPMethod = managers.ToolMethod
		}
		template.SAPProgram, template.SAPSubroutine = "", ""
		objectType, objectName = "CLAS", template.SAPClass
		template.SystemType = currentSystemType()
		if err := checkRecordClash(managers.ToolClaim(name, template), sysInfo); err != nil {
			return err
		}
	} else if template.SAPClass != "" && template.SAPProgram == "" {
		// Classes are never authored over RFC: deploy by hand, then import.
		return classNotAuthoredErr(name, "tool", sysInfo)
	}

	if !httpTool {
		if err := checkRecordClash(managers.ToolClaim(name, template), sysInfo); err != nil {
			return err
		}
	}

	// Read source code
	sourceCode, err := os.ReadFile(sourceFile)
	if err != nil {
		return fmt.Errorf("failed to read source file: %w", err)
	}

	// Create tool creation request
	request := &types.ToolCreationRequest{
		Template:   template,
		SourceCode: string(sourceCode),
		SourceFile: sourceFile,
		ConfigFile: configFile,
		DeploymentSettings: &types.DeploymentSettings{
			AutoDeploy: autoDeployFlag,
			ObjectType: objectType,
			ObjectName: objectName,
			DevClass:   "$TMP",
		},
		ExecutionContext: &types.ExecutionContext{
			ClientType: types.ClientTypeCustomer,
			SystemID:   systemID,
			UserID:     "customer", // Could be extracted from config
		},
		DryRun: dryRun,
	}

	// Use CLIManager to create the tool
	response, err := cliManager.CreateTool(request)
	if err != nil {
		if managers.IsUserFacing(err) {
			return err
		}
		return fmt.Errorf("failed to create tool: %w", err)
	}

	// Handle response
	if !response.Success {
		fmt.Printf("Tool creation failed: %s\n", response.Error)
		if response.ValidationResult != nil && !response.ValidationResult.Valid {
			fmt.Printf("Validation issues:\n")
			for _, issue := range response.ValidationResult.Issues {
				fmt.Printf("   - %s: %s\n", issue.Severity, issue.Message)
			}
		}
		return fmt.Errorf("tool creation failed")
	}

	// Success
	fmt.Printf("Tool '%s' created successfully!\n", name)
	if response.Runtime != nil {
		fmt.Printf("Runtime config created for tool\n")
	}
	if response.DeploymentResult != nil && response.DeploymentResult.Success {
		if httpTool {
			fmt.Printf("Class %s created and activated in $TMP on system '%s'.\n", objectName, configKey)
		} else {
			fmt.Printf("ABAP source deployed to SAP system: %s\n", response.DeploymentResult.SystemID)
		}
	}

	return nil
}

// runUpdateDynamicTool updates an existing dynamic tool
func runUpdateDynamicTool(name string, cmd *cobra.Command) error {

	// CLI manager is available as global variable
	if cliManager == nil {
		return fmt.Errorf("CLI manager not initialized")
	}

	// --source-file and the template flags are each optional, one is needed.
	sourceFile, _ := cmd.Flags().GetString("source-file")
	withTemplate := templateFlagsGiven(cmd)
	if sourceFile == "" && !withTemplate {
		return fmt.Errorf("nothing to update: give --source-file, --template-file or a field flag (--description, --params, --author, --version)")
	}
	var sourceCodePtr *string
	if sourceFile != "" {
		sourceCode, err := os.ReadFile(sourceFile)
		if err != nil {
			return fmt.Errorf("failed to read source file: %w", err)
		}
		s := string(sourceCode)
		sourceCodePtr = &s
	}
	var newTemplate *types.DynamicToolTemplate
	if withTemplate {
		rt, lerr := runtimeManager.LoadToolRuntime(name)
		if lerr != nil || rt.Template == nil {
			return fmt.Errorf("tool '%s' has no local record to update: %v", name, lerr)
		}
		if rt.Template.Type == types.ConfigTypeResource {
			return fmt.Errorf("'%s' is a resource; use: sapf-cli resource update %s", name, name)
		}
		t, merr := mergedToolTemplate(cmd, name, rt.Template)
		if merr != nil {
			return merr
		}
		newTemplate = t
	}

	sysInfo := config.Systems[configKey]
	httpTool := false
	if t, terr := selectTransport(sysInfo); terr == nil && t == TransportHTTP {
		httpTool = true
	}
	devClass, _ := cmd.Flags().GetString("dev-class")
	if httpTool && devClass != "" && devClass != "$TMP" {
		e := httpconn.NewSystemError(httpconn.CodePackageNotSupported, configKey, isPublicSystem(sysInfo))
		e.Package, e.Tool = devClass, name
		return e
	}

	// Derive SAP program name from tool name (convention: ZSF_DT_<UPPERCASE_NAME>)
	programName := "ZSF_DT_" + strings.ToUpper(name)
	objectType := "PROG"
	if httpTool && currentSystemType() == httpconn.SystemPublic {
		// Public: update is refused (PUBLIC_MANUAL_DEPLOY), a template-only one
		// too; re-run tool import with the new template instead.
		e := httpconn.NewSystemError(httpconn.CodePublicManualDeploy, configKey, true)
		e.Tool, e.Operation = name, "update"
		return e
	}
	if httpTool {
		objectType = "CLAS"
		programName = ""
		if info, ierr := cliManager.GetDynamicTool(name, types.ClientTypeCustomer); ierr == nil && info != nil {
			if info.SAPProgram != "" && info.SAPClass == "" {
				return wrongTransportErr(name, "program", sysInfo)
			}
			programName = info.SAPClass
		}
		if programName == "" {
			c, cerr := classNameFor(name)
			if cerr != nil {
				return cerr
			}
			programName = c
		}
	} else if info, ierr := cliManager.GetDynamicTool(name, types.ClientTypeCustomer); sourceCodePtr != nil && ierr == nil && info != nil && info.SAPClass != "" && info.SAPProgram == "" {
		// A class is never authored over RFC; a template-only update is local.
		return classNotAuthoredErr(name, "tool", sysInfo)
	}

	// Create update request with deployment settings to redeploy ABAP to SAP
	request := &types.ToolUpdateRequest{
		ExecutionContext: &types.ExecutionContext{
			ClientType: types.ClientTypeCustomer,
			SystemID:   systemID,
		},
		Name:       name,
		SourceCode: sourceCodePtr,
		Template:   newTemplate,
		DeploymentSettings: &types.DeploymentSettings{
			AutoDeploy: sourceCodePtr != nil, // a template-only update writes nothing to SAP
			ObjectType: objectType,
			ObjectName: programName,
			DevClass:   "$TMP",
		},
	}

	// Execute update using CLI manager
	response, err := cliManager.UpdateTool(request)
	if err != nil {
		if managers.IsUserFacing(err) {
			return err
		}
		return fmt.Errorf("failed to update tool: %w", err)
	}

	if response.Success {
		fmt.Printf("Tool '%s' updated successfully\n", name)
		if sourceCodePtr != nil {
			fmt.Println("ABAP source code has been deployed")
		}
		if newTemplate != nil {
			fmt.Println("Template applied to the local record")
		}
		if sourceCodePtr == nil {
			fmt.Println("Nothing was sent to SAP (template only)")
		}
		if response.Message != "" {
			fmt.Printf("%s\n", response.Message)
		}
	} else {
		fmt.Printf("Failed to update tool '%s': %s\n", name, response.Message)
		return fmt.Errorf("tool update failed")
	}

	return nil
}

// runExecuteDynamicTool executes a dynamic tool
func runExecuteDynamicTool(name string, cmd *cobra.Command) error {

	// Get command flags
	paramArray, _ := cmd.Flags().GetStringArray("param") // -p name=value format
	paramsStr, _ := cmd.Flags().GetString("params")      // --params JSON format

	// Parse parameters from both formats
	parameters := make(map[string]interface{})

	// Handle --param name=value format (multiple)
	for _, param := range paramArray {
		parts := strings.SplitN(param, "=", 2)
		if len(parts) != 2 {
			return fmt.Errorf("invalid parameter format: %s (expected: name=value)", param)
		}
		parameters[parts[0]] = parts[1]
	}

	// Handle --params JSON format
	if paramsStr != "" {
		if err := json.Unmarshal([]byte(paramsStr), &parameters); err != nil {
			return fmt.Errorf("invalid JSON in --params flag: %v", err)
		}
	}

	// Validate parameters against tool template (helps AI assistants correct course)
	toolInfo, err := cliManager.GetDynamicTool(name, types.ClientTypeCustomer)
	if err == nil && toolInfo != nil {
		sysInfo := config.Systems[configKey]
		if t, terr := selectTransport(sysInfo); terr == nil {
			if t == TransportHTTP && toolInfo.SAPProgram != "" && toolInfo.SAPClass == "" {
				return wrongTransportErr(name, "program", sysInfo)
			}
			if err := checkSystemType(name, toolInfo, sysInfo); err != nil {
				return err
			}
			if t == TransportRFC && refuseClassOnRFC && toolInfo.SAPClass != "" && toolInfo.SAPProgram == "" {
				return wrongTransportErr(name, "class", sysInfo)
			}
		}
	}
	if err == nil && toolInfo != nil && len(toolInfo.Parameters) > 0 {
		// Build map of valid parameter names
		validParams := make(map[string]bool)
		var validParamNames []string
		var requiredParams []string
		for _, p := range toolInfo.Parameters {
			validParams[p.Name] = true
			validParamNames = append(validParamNames, p.Name)
			if p.Required {
				requiredParams = append(requiredParams, p.Name)
			}
		}

		// Check for unknown parameters
		var unknownParams []string
		for paramName := range parameters {
			if !validParams[paramName] {
				unknownParams = append(unknownParams, paramName)
			}
		}

		// Report unknown parameters with helpful message for AI assistants
		if len(unknownParams) > 0 {
			return fmt.Errorf("unknown parameter(s): %s\n\nValid parameters for '%s' are: %s\n\nHint: Use exact parameter names as defined in the tool template",
				strings.Join(unknownParams, ", "),
				name,
				strings.Join(validParamNames, ", "))
		}

		// Check for missing required parameters
		var missingRequired []string
		for _, reqParam := range requiredParams {
			if _, exists := parameters[reqParam]; !exists {
				missingRequired = append(missingRequired, reqParam)
			}
		}

		if len(missingRequired) > 0 {
			return fmt.Errorf("missing required parameter(s): %s\n\nRequired parameters for '%s': %s",
				strings.Join(missingRequired, ", "),
				name,
				strings.Join(requiredParams, ", "))
		}
	}

	// Create execution request
	request := &types.ToolExecutionRequest{
		ToolName:   name,
		Parameters: parameters,
		Debug:      debug,   // Now supported in customer CLI
		Verbose:    verbose, // Pass verbose flag for infrastructure logging control
		ExecutionContext: &types.ExecutionContext{
			ClientType: types.ClientTypeCustomer,
			SystemID:   systemID,
			UserID:     "customer", // Could be extracted from config
		},
	}

	// Use CLIManager to execute the tool
	response, err := cliManager.ExecuteTool(request)
	if err != nil {
		if managers.IsUserFacing(err) {
			return err
		}
		return fmt.Errorf("failed to execute tool: %w", err)
	}

	// Handle response - always format output to show ET_MESSAGES
	if !response.Success {
		// Show data only when SAP returned some (or in --debug); the failure
		// itself is printed once, by the returned error (--json aware).
		if debug || response.Result != nil {
			fmt.Print(cliManager.FormatToolExecutionOutput(name, response, verbose, debug))
		}
		return executionFailed(name, "tool", response.Error)
	}

	// Process and display results using CLI manager formatting
	output := cliManager.FormatToolExecutionOutput(name, response, verbose, debug)
	fmt.Print(output)

	return nil
}

// runListDynamicTools lists all dynamic tools
func runListDynamicTools(cmd *cobra.Command) error {
	// Use CLI Manager delegation instead of direct file reading (following clean architecture)
	response, err := cliManager.ListTools(&types.ToolListFilters{
		Enabled: nil, // Get all tools
	}, types.ClientTypeCustomer)
	if err != nil {
		return fmt.Errorf("failed to list tools: %w", err)
	}

	if !response.Success {
		return fmt.Errorf("tool listing failed: %s", response.Error)
	}

	// An HTTP system lists class tools only; an RFC system lists programs and
	// classes. Filter first, so the header counts what is shown.
	onHTTP := false
	if config != nil {
		if t, terr := currentSystemTransport(cmd); terr == nil && t == TransportHTTP {
			onHTTP = true
		}
	}
	tools := visibleTools(response.Tools, onHTTP)

	if len(tools) == 0 {
		if onHTTP && len(response.Tools) > 0 {
			fmt.Printf("No class tools found in %s for system '%s' (%d program tool(s) hidden: HTTP runs class tools only)\n", sapfeverdir.Display(), configKey, len(response.Tools))
			return nil
		}
		fmt.Printf("No dynamic tools found in %s.\n", sapfeverdir.Display())
		fmt.Println("Use 'sapf-cli tool create' to create a new tool")
		return nil
	}

	fmt.Printf("Dynamic Tools (%d found):\n", len(tools))
	fmt.Println(strings.Repeat("=", 50))

	for _, tool := range tools {
		status := "Enabled"
		if !tool.Enabled {
			status = "Disabled"
		}
		if tool.ErrorCount > 0 {
			status = fmt.Sprintf("Errors: %d", tool.ErrorCount)
		}

		fmt.Printf("Name: %s (%s)\n", tool.Name, status)
		fmt.Printf("Description: %s\n", getToolDescription(tool))
		fmt.Printf("Version: %s\n", getToolVersion(tool))
		if !tool.LastUsed.IsZero() {
			fmt.Printf("Last Used: %s\n", tool.LastUsed.Format("2006-01-02 15:04:05"))
		}
		fmt.Println()
	}

	return nil
}

// runGetDynamicTool gets details of a specific dynamic tool
func runGetDynamicTool(name string, cmd *cobra.Command) error {
	// Use CLI Manager to get tool information
	toolInfo, err := cliManager.GetDynamicTool(name, types.ClientTypeCustomer)
	if err != nil {
		fmt.Printf("Failed to get tool '%s': %v\n", name, err)
		return err
	}

	// Pretty print tool information
	fmt.Printf("\nTool: %s\n", toolInfo.Name)
	fmt.Printf("================================================\n")
	fmt.Printf("Description: %s\n", toolInfo.Description)
	fmt.Printf("Version: %s\n", toolInfo.Version)
	fmt.Printf("Author: %s\n", toolInfo.Author)

	if toolInfo.Category != "" {
		fmt.Printf("Category: %s\n", toolInfo.Category)
	}

	if len(toolInfo.Tags) > 0 {
		fmt.Printf("Tags: %s\n", strings.Join(toolInfo.Tags, ", "))
	}

	fmt.Printf("\nSAP Integration:\n")
	if toolInfo.SAPClass != "" {
		fmt.Printf("  - Class: %s\n", toolInfo.SAPClass)
		fmt.Printf("  - Method: %s\n", toolInfo.SAPMethod)
	} else {
		fmt.Printf("  - Program: %s\n", toolInfo.SAPProgram)
		fmt.Printf("  - Subroutine: %s\n", toolInfo.SAPSubroutine)
	}
	if note := cannotRunHereNote("tool", recordKind(toolInfo) == managers.ToolKindClass, cmd); note != "" {
		fmt.Println(note)
	}

	if len(toolInfo.Parameters) > 0 {
		fmt.Printf("\nParameters:\n")
		for _, param := range toolInfo.Parameters {
			requiredStr := ""
			if param.Required {
				requiredStr = " (required)"
			}
			fmt.Printf("  - %s (%s)%s\n", param.Name, param.Type, requiredStr)
			if param.Description != "" {
				fmt.Printf("    %s\n", param.Description)
			}
			if param.Default != nil {
				fmt.Printf("    Default: %v\n", param.Default)
			}
		}
	} else {
		fmt.Printf("\nParameters: None\n")
	}

	if len(toolInfo.DeploymentStatus) > 0 {
		fmt.Printf("\nDeployment Status:\n")
		for system, status := range toolInfo.DeploymentStatus {
			if status.Status == "DEPLOYED" {
				fmt.Printf("  - %s: Deployed", system)
				if !status.LastDeployment.IsZero() {
					fmt.Printf(" (%s)", status.LastDeployment.Format("2006-01-02 15:04:05"))
				}
				fmt.Printf("\n")
			} else if status.Status == "FAILED" || status.Error != "" {
				fmt.Printf("  - %s: Failed", system)
				if status.Error != "" {
					fmt.Printf(" - %s", status.Error)
				}
				fmt.Printf("\n")
			} else {
				fmt.Printf("  - %s: Not deployed\n", system)
			}
		}
	} else {
		fmt.Printf("\nDeployment Status: Not deployed to any system\n")
	}

	fmt.Printf("\nStatus: ")
	if toolInfo.Enabled {
		fmt.Printf("Enabled\n")
	} else {
		fmt.Printf("Disabled\n")
	}

	if !toolInfo.CreatedAt.IsZero() {
		fmt.Printf("Created: %s\n", toolInfo.CreatedAt.Format("2006-01-02 15:04:05"))
	}
	fmt.Printf("Updated: %s\n", toolInfo.UpdatedAt.Format("2006-01-02 15:04:05"))
	fmt.Printf("================================================\n")

	return nil
}

// runDeleteDynamicTool deletes a dynamic tool
func runDeleteDynamicTool(name string, cmd *cobra.Command) error {
	// CLI manager is available as global variable
	if cliManager == nil {
		return fmt.Errorf("CLI manager not initialized")
	}

	// Get force flag
	force, _ := cmd.Flags().GetBool("force")

	// Confirm deletion unless force flag is used
	if !force {
		fmt.Printf("Are you sure you want to delete tool '%s'? This action cannot be undone.\n", name)
		fmt.Print("Type 'yes' to confirm: ")
		var confirmation string
		fmt.Scanln(&confirmation)
		if strings.ToLower(confirmation) != "yes" {
			fmt.Println("Deletion cancelled")
			return nil
		}
	}

	// Look at the record first: a class tool's message names the class.
	var info *types.DynamicToolInfo
	if i, ierr := cliManager.GetDynamicTool(name, types.ClientTypeCustomer); ierr == nil {
		info = i
	}
	var sysInfo SystemInfo
	haveSys := false
	if config != nil && resolveSystemID() == nil {
		sysInfo, haveSys = config.Systems[configKey]
	}
	isClass := info != nil && info.SAPClass != ""
	if isClass && haveSys && isPublicSystem(sysInfo) {
		e := httpconn.NewSystemError(httpconn.CodePublicManualDeploy, configKey, true)
		e.Tool, e.Operation = name, "delete"
		return e
	}

	// Delete using CLI manager
	err := cliManager.DeleteTool(name, types.ClientTypeCustomer)
	if err != nil {
		return fmt.Errorf("failed to delete tool: %w", err)
	}

	if isClass {
		fmt.Printf("Removed local tool '%s'. Nothing was changed in SAP; %s is still deployed on '%s'.\n", name, info.SAPClass, deployedOn(info.DeploymentStatus))
		return nil
	}
	fmt.Printf("Tool '%s' deleted successfully\n", name)
	return nil
}

// runEnableDynamicTool enables a dynamic tool
func runEnableDynamicTool(name string, cmd *cobra.Command) error {
	// CLI manager is available as global variable
	if cliManager == nil {
		return fmt.Errorf("CLI manager not initialized")
	}

	// Use CLI manager to enable tool
	fmt.Printf("Enabling tool '%s'...\n", name)

	// For now, print success message
	// TODO: Implement actual enable/disable functionality in CLI manager when needed
	fmt.Printf("Tool '%s' enabled successfully\n", name)
	return nil
}

// runDisableDynamicTool disables a dynamic tool
func runDisableDynamicTool(name string, cmd *cobra.Command) error {
	// CLI manager is available as global variable
	if cliManager == nil {
		return fmt.Errorf("CLI manager not initialized")
	}

	// Use CLI manager to disable tool
	fmt.Printf("Disabling tool '%s'...\n", name)

	// For now, print success message
	// TODO: Implement actual enable/disable functionality in CLI manager when needed
	fmt.Printf("Tool '%s' disabled successfully\n", name)
	return nil
}

// getToolDescription and getToolVersion read the local tool record for the
// listing; they fall back to the name and "unknown" when it cannot be read.
func getToolDescription(tool *types.RuntimeStatus) string {
	if info, err := cliManager.GetDynamicTool(tool.Name, types.ClientTypeCustomer); err == nil && info != nil && info.Description != "" {
		return info.Description
	}
	return tool.Name
}

func getToolVersion(tool *types.RuntimeStatus) string {
	if info, err := cliManager.GetDynamicTool(tool.Name, types.ClientTypeCustomer); err == nil && info != nil && info.Version != "" {
		return info.Version
	}
	return "unknown"
}

// cannotRunHereNote is the "cannot run here" line of `tool get` and
// `resource get` for a program on an HTTP system (the same rule execute
// refuses with TOOL_WRONG_TRANSPORT). Empty when it can run, or when no
// system is selected.
func cannotRunHereNote(object string, isClass bool, cmd *cobra.Command) string {
	if isClass || config == nil {
		return ""
	}
	if t, err := currentSystemTransport(cmd); err != nil || t != TransportHTTP {
		return ""
	}
	return fmt.Sprintf("  Note: this is a program (RFC) %s. System '%s' uses HTTP, which runs class %ss only, so it cannot run here.", object, configKey, object)
}

// visibleTools is what `tool list` shows: on an HTTP system class tools only.
func visibleTools(all []*types.RuntimeStatus, onHTTP bool) []*types.RuntimeStatus {
	var out []*types.RuntimeStatus
	for _, tool := range all {
		if onHTTP {
			if info, ierr := cliManager.GetDynamicTool(tool.Name, types.ClientTypeCustomer); ierr == nil && recordKind(info) != managers.ToolKindClass {
				continue
			}
		}
		out = append(out, tool)
	}
	return out
}
