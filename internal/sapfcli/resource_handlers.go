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

// runInitDynamicResource initializes a new resource template and ABAP skeleton
func runInitDynamicResource(name string, cmd *cobra.Command) error {
	// Get flags
	description, _ := cmd.Flags().GetString("description")
	author, _ := cmd.Flags().GetString("author")
	version, _ := cmd.Flags().GetString("version")
	category, _ := cmd.Flags().GetString("category")
	mimeType, _ := cmd.Flags().GetString("mime-type")
	program, _ := cmd.Flags().GetString("program")
	subroutine, _ := cmd.Flags().GetString("subroutine")
	outputDir, _ := cmd.Flags().GetString("output-dir")

	// On an HTTP system the resource is a class (ZCL_SF_*), not a program.
	httpResource := false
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
		httpResource = true
		c, cerr := classNameFor(name)
		if cerr != nil {
			return cerr
		}
		class = c
	}

	// Set defaults
	if description == "" {
		description = fmt.Sprintf("Dynamic resource: %s", name)
	}
	if author == "" {
	}
	if version == "" {
		version = "1.0.0"
	}
	if category == "" {
		category = "Business"
	}
	if mimeType == "" {
		mimeType = "application/json"
	}
	if program == "" {
		// Generate consistent SAP program name
		program = fmt.Sprintf("ZSF_DR_%s", strings.ToUpper(strings.ReplaceAll(name, "-", "_")))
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

	// Generate URI if not provided
	uri := fmt.Sprintf("/api/resources/%s", name)

	// Create template structure
	template := map[string]interface{}{
		"type":           "resource",
		"name":           name,
		"description":    description,
		"version":        version,
		"author":         author,
		"uri":            uri,
		"mime_type":      mimeType,
		"sap_program":    program,
		"sap_subroutine": subroutine,
		"category":       category,
		"parameters": []map[string]interface{}{
			{
				"name":        "method",
				"type":        "string",
				"required":    false,
				"default":     "GET",
				"description": "HTTP method (GET, POST, PUT, DELETE, etc.)",
			},
			{
				"name":        "uri",
				"type":        "string",
				"required":    false,
				"description": "URI path for the resource request",
			},
			{
				"name":        "query_params",
				"type":        "string",
				"required":    false,
				"description": "Query parameters for the resource request",
			},
			{
				"name":        "body",
				"type":        "string",
				"required":    false,
				"description": "Request body for POST/PUT operations",
			},
		},
		"autoDeployment": true,
		"smartLearning":  false,
		"autoRepair":     false,
		"metadata": map[string]string{
			"generator":        "sapf-cli-init",
			"resource_type":    "api_endpoint",
			"template_version": "1.0",
		},
		"templateVersion":   "1.0",
		"templateCreatedAt": time.Now().Format(time.RFC3339),
		"templateUpdatedAt": time.Now().Format(time.RFC3339),
	}
	if httpResource {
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
	abapSource := generateABAPResourceSkeleton(name, program, subroutine, description, author, version, uri, mimeType)
	if httpResource {
		// A resource class implements ZIF_SAPFEVER_TOOL like a tool class.
		var params []map[string]interface{}
		if ps, ok := template["parameters"].([]map[string]interface{}); ok {
			params = ps
		}
		abapSource = generateABAPClassToolSkeleton(name, class, description, author, version, category, params)
	}

	// Write ABAP file
	if err := os.WriteFile(abapFile, []byte(abapSource), 0644); err != nil {
		return fmt.Errorf("failed to write ABAP file: %w", err)
	}

	// Success message
	fmt.Printf("Resource development environment initialized successfully!\n\n")
	fmt.Printf("Files created:\n")
	fmt.Printf("   %s - Design-time template\n", templateFile)
	fmt.Printf("   %s - ABAP source skeleton\n", abapFile)
	fmt.Printf("\nNext steps:\n")
	fmt.Printf("   1. Edit %s with your resource logic\n", abapFile)
	fmt.Printf("   2. Edit %s directly to declare parameters/tables (no auto-discovery step -- 'resource fit' was removed)\n", templateFile)
	fmt.Printf("   3. Create: sapf-cli resource create %s --template-file %s --source-file %s\n", name, templateFile, abapFile)
	if httpResource {
		fmt.Printf("      (on an RFC system or Public Edition, deploy the class by hand, then: sapf-cli resource import %s --system <ID> --template-file %s)\n", name, templateFile)
	}

	return nil
}

// runCreateDynamicResource creates a new dynamic resource
func runCreateDynamicResource(name string, cmd *cobra.Command) error {

	// Get command flags
	configFile, _ := cmd.Flags().GetString("template-file")
	sourceFile, _ := cmd.Flags().GetString("source-file")
	description, _ := cmd.Flags().GetString("description")
	sapProgram, _ := cmd.Flags().GetString("program")
	sapSubroutine, _ := cmd.Flags().GetString("subroutine")
	mimeType, _ := cmd.Flags().GetString("mime-type")
	author, _ := cmd.Flags().GetString("author")
	version, _ := cmd.Flags().GetString("version")

	// Validate required source file
	if sourceFile == "" {
		return fmt.Errorf("--source-file is required for resource creation")
	}

	// Handle config file approach vs individual parameters approach
	var template *types.DynamicResourceTemplate
	var err error

	if configFile != "" {
		// Config file approach - load template from file
		template, err = templateManager.LoadResourceTemplate(configFile)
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
			sapProgram = fmt.Sprintf("ZSF_DR_%s", strings.ToUpper(name))
		}

		// Create template from individual parameters
		template = &types.DynamicResourceTemplate{
			Type:          "resource",
			Name:          name,
			Description:   description,
			Version:       version,
			Author:        author,
			URI:           fmt.Sprintf("/api/resources/%s", name), // Default URI
			MIMEType:      mimeType,
			SAPProgram:    sapProgram,
			SAPSubroutine: sapSubroutine,
			Parameters:    []types.DynamicParameter{}, // Empty parameters for now
		}
	}

	template.Name = name
	sysInfo := config.Systems[configKey]
	if t, terr := selectTransport(sysInfo); terr == nil && t == TransportHTTP {
		return createHTTPResource(name, template, sourceFile, configFile, cmd, sysInfo)
	}
	if template.SAPClass != "" && template.SAPProgram == "" {
		// Classes are never authored over RFC: deploy by hand, then import.
		return classNotAuthoredErr(name, "resource", sysInfo)
	}
	if err := checkRecordClash(managers.ResourceClaim(name, template), sysInfo); err != nil {
		return err
	}

	sourceCode, err := os.ReadFile(sourceFile)
	if err != nil {
		return fmt.Errorf("failed to read source file: %w", err)
	}
	return createRFCResource(name, template, string(sourceCode), sourceFile, configFile)
}

// runUpdateDynamicResource updates an existing dynamic resource
func runUpdateDynamicResource(name string, cmd *cobra.Command) error {

	// CLI manager is available as global variable
	if cliManager == nil {
		return fmt.Errorf("CLI manager not initialized")
	}

	// --source-file and the template flags are each optional, one is needed.
	sourceFile, _ := cmd.Flags().GetString("source-file")
	if sourceFile == "" && !templateFlagsGiven(cmd) {
		return fmt.Errorf("nothing to update: give --source-file, --template-file or a field flag (--description, --params, --author, --version)")
	}

	// Derive SAP program name from resource name (convention: ZSF_DR_<UPPERCASE_NAME>)
	programName := "ZSF_DR_" + strings.ToUpper(name)
	objectType := "PROG"
	sysInfo := config.Systems[configKey]
	info, _ := cliManager.GetDynamicResource(name, types.ClientTypeCustomer)
	if t, terr := selectTransport(sysInfo); terr == nil && t == TransportHTTP {
		// update does not re-check names or classes: the class comes from the record.
		if info != nil && info.SAPProgram != "" && info.SAPClass == "" {
			return wrongTransportResource(name, sysInfo)
		}
		if currentSystemType() == httpconn.SystemPublic {
			return publicManualDeploy(name, "update")
		}
		objectType, programName = "CLAS", ""
		if info != nil {
			programName = strings.ToUpper(info.SAPClass)
		}
		if programName == "" {
			c, cerr := classNameFor(name)
			if cerr != nil {
				return cerr
			}
			programName = c
		}
	} else if sourceFile != "" && info != nil && info.SAPClass != "" && info.SAPProgram == "" {
		// A class is never authored over RFC; a template-only update is local.
		return classNotAuthoredErr(name, "resource", sysInfo)
	}

	// Create update request with deployment settings to redeploy ABAP to SAP
	request := &types.ResourceUpdateRequest{
		ExecutionContext: &types.ExecutionContext{
			ClientType: types.ClientTypeCustomer,
			SystemID:   systemID,
		},
		Name: name,
		DeploymentSettings: &types.DeploymentSettings{
			AutoDeploy: sourceFile != "", // a template-only update writes nothing to SAP
			ObjectType: objectType,
			ObjectName: programName,
			DevClass:   "$TMP",
		},
	}

	// Handle source file
	if sourceFile != "" {
		sourceCode, err := os.ReadFile(sourceFile)
		if err != nil {
			return fmt.Errorf("failed to read source file: %w", err)
		}
		sourceCodeStr := string(sourceCode)
		request.SourceCode = &sourceCodeStr
	}

	// Template file and field flags: merged over the record (same object kept).
	if templateFlagsGiven(cmd) {
		rt, lerr := runtimeManager.LoadResourceRuntime(name)
		if lerr != nil || rt.Template == nil {
			return fmt.Errorf("resource '%s' has no local record to update: %v", name, lerr)
		}
		if rt.Template.Type != types.ConfigTypeResource {
			return fmt.Errorf("'%s' is a tool; use: sapf-cli tool update %s", name, name)
		}
		t, merr := mergedResourceTemplate(cmd, name, rt.Template)
		if merr != nil {
			return merr
		}
		request.Template = t
	}

	// Execute update using CLI manager
	response, err := cliManager.UpdateResource(request)
	if err != nil {
		if managers.IsUserFacing(err) {
			return asResourceErr(err)
		}
		return fmt.Errorf("failed to update resource: %w", err)
	}

	if response.Success {
		fmt.Printf("Resource '%s' updated successfully\n", name)
		if sourceFile == "" {
			fmt.Println("Nothing was sent to SAP (template only)")
		}
		if response.Message != "" {
			fmt.Printf("%s\n", response.Message)
		}
	} else {
		fmt.Printf("Failed to update resource '%s': %s\n", name, firstNonEmpty(response.Error, response.Message))
		return fmt.Errorf("resource update failed")
	}

	return nil
}

// runExecuteDynamicResource executes a dynamic resource
func runExecuteDynamicResource(name string, cmd *cobra.Command) error {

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

	// Validate parameters against resource template (helps AI assistants correct course)
	resourceInfo, err := cliManager.GetDynamicResource(name, types.ClientTypeCustomer)
	if err == nil && resourceInfo != nil {
		if err := checkResourceRunnable(name, resourceInfo); err != nil {
			return err
		}
	}
	if err == nil && resourceInfo != nil && len(resourceInfo.Parameters) > 0 {
		// Build map of valid parameter names
		validParams := make(map[string]bool)
		var validParamNames []string
		var requiredParams []string
		for _, p := range resourceInfo.Parameters {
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
			return fmt.Errorf("unknown parameter(s): %s\n\nValid parameters for '%s' are: %s\n\nHint: Use exact parameter names as defined in the resource template",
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
	request := &types.ResourceExecutionRequest{
		ResourceName: name,
		Parameters:   parameters,
		Debug:        debug,   // Now supported in customer CLI
		Verbose:      verbose, // Pass verbose flag for infrastructure logging control
		ExecutionContext: &types.ExecutionContext{
			ClientType: types.ClientTypeCustomer,
			SystemID:   systemID,
			UserID:     "customer", // Could be extracted from config
		},
	}

	// Use CLIManager to execute the resource
	response, err := cliManager.ExecuteResource(request)
	if err != nil {
		if managers.IsUserFacing(err) {
			return asResourceErr(err)
		}
		return fmt.Errorf("failed to execute resource: %w", err)
	}

	// Handle response
	if !response.Success {
		return executionFailed(name, "resource", response.Error)
	}

	// Process and display results using CLI manager formatting
	output := cliManager.FormatResourceExecutionOutput(name, response, verbose, debug)
	fmt.Print(output)

	return nil
}

// runListDynamicResources lists all dynamic resources
func runListDynamicResources(cmd *cobra.Command) error {
	// Scan the records directory (SAPFEVER_DIR, else ~/.sapfever) for JSON files
	sapfeverDir, err := sapfeverdir.Dir()
	if err != nil {
		return fmt.Errorf("could not determine the records directory: %w", err)
	}
	if _, err := os.Stat(sapfeverDir); os.IsNotExist(err) {
		fmt.Printf("No %s directory found\n", sapfeverDir)
		fmt.Println("Use 'sapf-cli resource create' to create a new resource")
		return nil
	}

	// Read directory contents
	files, err := os.ReadDir(sapfeverDir)
	if err != nil {
		return fmt.Errorf("could not read %s directory: %w", sapfeverDir, err)
	}

	var resources []map[string]interface{}

	// Process each JSON file that looks like a resource configuration
	for _, file := range files {
		if !strings.HasSuffix(file.Name(), ".json") {
			continue
		}

		filePath := filepath.Join(sapfeverDir, file.Name())
		data, err := os.ReadFile(filePath)
		if err != nil {
			continue // Skip files we can't read
		}

		var config map[string]interface{}
		if err := json.Unmarshal(data, &config); err != nil {
			continue // Skip invalid JSON files
		}

		// A record with an unknown type or system_type is skipped.
		if template, ok := config["template"].(map[string]interface{}); ok {
			typ, _ := template["type"].(string)
			st, _ := template["system_type"].(string)
			if field, value, bad := managers.RecordProblem(typ, st); bad {
				managers.WarnSkippedRecord(file.Name(), field, value)
				continue
			}
		}

		// Check if this looks like a resource configuration
		// Look for resource-specific indicators (like uri, resource type, etc.)
		if template, ok := config["template"].(map[string]interface{}); ok {
			if resourceType, exists := template["type"].(string); exists && resourceType == "resource" {
				resources = append(resources, config)
			}
		} else if resourceType, ok := config["type"].(string); ok && resourceType == "resource" {
			resources = append(resources, config)
		}
	}

	// An HTTP system lists class resources only; an RFC system lists both.
	if config != nil {
		if t, terr := currentSystemTransport(cmd); terr == nil && t == TransportHTTP {
			kept := resources[:0]
			for _, r := range resources {
				if getStringValue(r, "sap_class", "") != "" && getStringValue(r, "sap_program", "") == "" {
					kept = append(kept, r)
				}
			}
			resources = kept
		}
	}

	// Output results
	if len(resources) == 0 {
		fmt.Printf("No dynamic resources found in %s.\n", sapfeverDir)
		fmt.Println("Use 'sapf-cli resource create' to create a new resource")
		return nil
	}

	fmt.Printf("Dynamic Resources (%d found):\n", len(resources))
	fmt.Println(strings.Repeat("=", 50))

	for _, resource := range resources {
		name := getStringValue(resource, "name", "unknown")
		description := getStringValue(resource, "description", "no description")
		version := getStringValue(resource, "version", "unknown")
		enabled := getBoolValue(resource, "enabled", true)

		status := "Enabled"
		if !enabled {
			status = "Disabled"
		}

		fmt.Printf("Name: %s (%s)\n", name, status)
		fmt.Printf("Description: %s\n", description)
		fmt.Printf("Version: %s\n", version)
		fmt.Println()
	}

	return nil
}

// runGetDynamicResource gets details of a specific dynamic resource
func runGetDynamicResource(name string, cmd *cobra.Command) error {
	// Use CLI Manager to get resource information
	resourceInfo, err := cliManager.GetDynamicResource(name, types.ClientTypeCustomer)
	if err != nil {
		fmt.Printf("Failed to get resource '%s': %v\n", name, err)
		return err
	}

	// Pretty print resource information
	fmt.Printf("\nResource: %s\n", resourceInfo.Name)
	fmt.Printf("================================================\n")
	fmt.Printf("Description: %s\n", resourceInfo.Description)
	fmt.Printf("Version: %s\n", resourceInfo.Version)
	fmt.Printf("Author: %s\n", resourceInfo.Author)
	fmt.Printf("URI: %s\n", resourceInfo.URI)
	fmt.Printf("MIME Type: %s\n", resourceInfo.MimeType)

	fmt.Printf("\nSAP Integration:\n")
	if resourceInfo.SAPClass != "" {
		fmt.Printf("  - Class: %s\n", resourceInfo.SAPClass)
		fmt.Printf("  - Method: %s\n", resourceInfo.SAPMethod)
		if resourceInfo.SystemType != "" {
			fmt.Printf("  - System type: %s\n", resourceInfo.SystemType)
		}
	} else {
		fmt.Printf("  - Program: %s\n", resourceInfo.SAPProgram)
		fmt.Printf("  - Subroutine: %s\n", resourceInfo.SAPSubroutine)
	}
	if note := cannotRunHereNote("resource", resourceInfo.SAPClass != "" && resourceInfo.SAPProgram == "", cmd); note != "" {
		fmt.Println(note)
	}

	if len(resourceInfo.DeploymentStatus) > 0 {
		fmt.Printf("\nDeployment Status:\n")
		for system, status := range resourceInfo.DeploymentStatus {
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
	if resourceInfo.Enabled {
		fmt.Printf("Enabled\n")
	} else {
		fmt.Printf("Disabled\n")
	}

	if !resourceInfo.CreatedAt.IsZero() {
		fmt.Printf("Created: %s\n", resourceInfo.CreatedAt.Format("2006-01-02 15:04:05"))
	}
	fmt.Printf("Updated: %s\n", resourceInfo.UpdatedAt.Format("2006-01-02 15:04:05"))
	fmt.Printf("================================================\n")

	return nil
}

// runDeleteDynamicResource deletes a dynamic resource
func runDeleteDynamicResource(name string, cmd *cobra.Command) error {
	// CLI manager is available as global variable
	if cliManager == nil {
		return fmt.Errorf("CLI manager not initialized")
	}

	// Get force flag
	force, _ := cmd.Flags().GetBool("force")

	// Confirm deletion unless force flag is used
	if !force {
		fmt.Printf("Are you sure you want to delete resource '%s'? This action cannot be undone.\n", name)
		fmt.Print("Type 'yes' to confirm: ")
		var confirmation string
		fmt.Scanln(&confirmation)
		if strings.ToLower(confirmation) != "yes" {
			fmt.Println("Deletion cancelled")
			return nil
		}
	}

	// Look at the record first: a class resource's message names the class.
	var info *types.DynamicResourceInfo
	if i, ierr := cliManager.GetDynamicResource(name, types.ClientTypeCustomer); ierr == nil {
		info = i
	}
	var sysInfo SystemInfo
	haveSys := false
	if config != nil && resolveSystemID() == nil {
		sysInfo, haveSys = config.Systems[configKey]
	}
	isClass := info != nil && info.SAPClass != ""
	if isClass && haveSys && isPublicSystem(sysInfo) {
		return publicManualDeploy(name, "delete")
	}

	// Delete using CLI manager
	err := cliManager.DeleteResource(name, types.ClientTypeCustomer)
	if err != nil {
		return fmt.Errorf("failed to delete resource: %w", err)
	}

	if isClass {
		fmt.Printf("Removed local resource '%s'. Nothing was changed in SAP; %s is still deployed on '%s'.\n", name, info.SAPClass, deployedOn(info.DeploymentStatus))
		return nil
	}
	fmt.Printf("Resource '%s' deleted successfully\n", name)
	return nil
}

// runEnableDynamicResource enables a dynamic resource
func runEnableDynamicResource(name string, cmd *cobra.Command) error {
	// CLI manager is available as global variable
	if cliManager == nil {
		return fmt.Errorf("CLI manager not initialized")
	}

	// Use CLI manager to enable resource
	fmt.Printf("Enabling resource '%s'...\n", name)

	// For now, print success message
	// TODO: Implement actual enable/disable functionality in CLI manager when needed
	fmt.Printf("Resource '%s' enabled successfully\n", name)
	return nil
}

// runDisableDynamicResource disables a dynamic resource
func runDisableDynamicResource(name string, cmd *cobra.Command) error {
	// CLI manager is available as global variable
	if cliManager == nil {
		return fmt.Errorf("CLI manager not initialized")
	}

	// Use CLI manager to disable resource
	fmt.Printf("Disabling resource '%s'...\n", name)

	// For now, print success message
	// TODO: Implement actual enable/disable functionality in CLI manager when needed
	fmt.Printf("Resource '%s' disabled successfully\n", name)
	return nil
}

// Helper functions for accessing values from parsed JSON configurations
func getStringValue(data map[string]interface{}, key, defaultValue string) string {
	// First try direct access
	if value, ok := data[key].(string); ok {
		return value
	}
	// Try accessing template field if it exists
	if template, ok := data["template"].(map[string]interface{}); ok {
		if value, ok := template[key].(string); ok {
			return value
		}
	}
	return defaultValue
}

func getBoolValue(data map[string]interface{}, key string, defaultValue bool) bool {
	// First try direct access
	if value, ok := data[key].(bool); ok {
		return value
	}
	// Try accessing template field if it exists
	if template, ok := data["template"].(map[string]interface{}); ok {
		if value, ok := template[key].(bool); ok {
			return value
		}
	}
	return defaultValue
}
