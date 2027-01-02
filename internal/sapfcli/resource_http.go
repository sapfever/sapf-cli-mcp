// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/managers"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
	"github.com/spf13/cobra"
)

// HTTP resources: a resource is a class
// ZCL_SF_<NAME> implementing ZIF_SAPFEVER_TOOL, authored over ADT in $TMP on an
// on-prem HTTP system, registered by hand (resource import) on Public, and
// run on RFC and HTTP like a class tool. Every text is the tool text with
// "tool" replaced by "resource" (httpconn.Error.Object).

// asResourceErr turns the object of a typed error into "resource", so a text
// that comes from the connection or the class author (CLASS_EXISTS,
// PUBLIC_MANUAL_DEPLOY, ...) names the resource and the resource commands.
func asResourceErr(err error) error {
	if he, ok := httpconn.AsError(err); ok && he.Object == "" {
		he.Object = "resource"
	}
	return err
}

func wrongTransportResource(name string, s SystemInfo) error {
	e := httpconn.NewSystemError(httpconn.CodeToolWrongTransport, configKey, isPublicSystem(s))
	e.Tool, e.Kind, e.Object = name, "program", "resource"
	return e
}

func publicManualDeploy(name, op string) error {
	e := httpconn.NewSystemError(httpconn.CodePublicManualDeploy, configKey, true)
	e.Tool, e.Operation, e.Object = name, op, "resource"
	return e
}

// deployedOn names the systems a local record says the class is deployed on
// (the record's own deployment status, not default_system); without any it
// falls back to the selected system.
func deployedOn(status map[string]types.SystemDeploymentStatus) string {
	var ids []string
	for id := range status {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if len(ids) > 0 {
		return strings.Join(ids, "', '")
	}
	if configKey != "" {
		return configKey
	}
	return systemID
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// checkResourceRunnable refuses, before any request, a resource that cannot
// run on the current system: a program on HTTP (TOOL_WRONG_TRANSPORT) or a
// class of the other system type (SYSTEM_TYPE_MISMATCH).
func checkResourceRunnable(name string, info *types.DynamicResourceInfo) error {
	sysInfo := config.Systems[configKey]
	t, err := selectTransport(sysInfo)
	if err != nil {
		return nil
	}
	isClass := info.SAPClass != "" && info.SAPProgram == ""
	if t == TransportHTTP && !isClass && info.SAPProgram != "" {
		return wrongTransportResource(name, sysInfo)
	}
	if isClass {
		return checkSystemTypeOf(name, "resource", info.SystemType)
	}
	return nil
}

// createHTTPResource authors a resource class over ADT ($TMP only) and writes
// its record. Order: transport (program refused), class name, system type
// (Public refused), then the record checks, then the ADT calls.
func createHTTPResource(name string, template *types.DynamicResourceTemplate, sourceFile, configFile string, cmd *cobra.Command, sysInfo SystemInfo) error {
	devClass, _ := cmd.Flags().GetString("dev-class")
	if devClass != "" && devClass != "$TMP" {
		e := httpconn.NewSystemError(httpconn.CodePackageNotSupported, configKey, isPublicSystem(sysInfo))
		e.Package, e.Tool, e.Object = devClass, name, "resource"
		return e
	}
	if template.SAPProgram != "" && template.SAPClass == "" {
		return wrongTransportResource(name, sysInfo)
	}
	if template.SAPClass == "" {
		c, cerr := classNameFor(name)
		if cerr != nil {
			return cerr
		}
		template.SAPClass = c
	}
	template.SAPClass = strings.ToUpper(strings.TrimSpace(template.SAPClass))
	if !strings.HasPrefix(template.SAPClass, "ZCL_SF_") || len(template.SAPClass) > 30 {
		e := httpconn.NewSystemError(httpconn.CodeTargetNotAllowed, configKey, isPublicSystem(sysInfo))
		e.Name = template.SAPClass
		return e
	}
	if template.SAPMethod == "" {
		template.SAPMethod = managers.ToolMethod
	}
	template.SAPProgram, template.SAPSubroutine = "", ""
	template.SystemType = currentSystemType()
	if template.SystemType == httpconn.SystemPublic {
		return publicManualDeploy(name, "create")
	}
	defaultResourceURI(template)
	if err := checkRecordClash(managers.ResourceClaim(name, template), sysInfo); err != nil {
		return err
	}

	sourceCode, err := os.ReadFile(sourceFile)
	if err != nil {
		return fmt.Errorf("failed to read source file: %w", err)
	}
	request := &types.ResourceCreationRequest{
		Template:   template,
		SourceCode: string(sourceCode),
		SourceFile: sourceFile,
		ConfigFile: configFile,
		DeploymentSettings: &types.DeploymentSettings{
			AutoDeploy: true,
			ObjectType: "CLAS",
			ObjectName: template.SAPClass,
			DevClass:   "$TMP",
		},
		ExecutionContext: &types.ExecutionContext{
			ClientType: types.ClientTypeCustomer,
			SystemID:   systemID,
			UserID:     "customer",
		},
	}
	response, err := cliManager.CreateResource(request)
	if err != nil {
		if managers.IsUserFacing(err) {
			return asResourceErr(err)
		}
		return fmt.Errorf("failed to create resource: %w", err)
	}
	if !response.Success {
		return fmt.Errorf("resource creation failed: %s", firstNonEmpty(response.Error, response.Message))
	}
	markResourceDeployed(name, template, "cli")
	fmt.Printf("Resource '%s' created successfully!\n", name)
	fmt.Printf("Class %s created and activated in $TMP on system '%s'.\n", template.SAPClass, configKey)
	return nil
}

// defaultResourceURI fills uri and mime_type the way the record loader would
// (an RFC 6570 template when the resource has parameters), so a new record is
// complete and no "legacy resource" line is logged on its first load.
func defaultResourceURI(t *types.DynamicResourceTemplate) {
	if t.URI == "" {
		if len(t.Parameters) > 0 {
			t.URI = managers.GenerateRFC6570Template("sap://"+t.Name, t.Parameters)
		} else {
			t.URI = "sap://" + t.Name
		}
	}
	if t.MIMEType == "" {
		t.MIMEType = "application/json"
	}
}

// markResourceDeployed records the class as deployed on the connected system,
// so the MCP server registers it there.
func markResourceDeployed(name string, template *types.DynamicResourceTemplate, by string) {
	if runtimeManager == nil || systemID == "" {
		return
	}
	status := types.SystemDeploymentStatus{
		SystemID:       systemID,
		User:           "customer",
		LastDeployment: time.Now(),
		Status:         "DEPLOYED",
		Version:        template.Version,
		ProgramName:    template.SAPClass,
		DeployedBy:     by,
	}
	if err := runtimeManager.UpdateDeploymentStatus(name, systemID, status); err != nil && verbose {
		fmt.Printf("Warning: deployment record for '%s' not saved: %v\n", name, err)
	}
}

// runImportResource registers a resource class that is already deployed (by
// hand in ADT, the only route on Public). It writes the local record only.
func runImportResource(name string, cmd *cobra.Command) error {
	templateFile, _ := cmd.Flags().GetString("template-file")
	if templateFile == "" {
		return fmt.Errorf("--template-file is required for resource import")
	}
	template, err := templateManager.LoadResourceTemplate(templateFile)
	if err != nil {
		return fmt.Errorf("failed to load template: %w", err)
	}
	if template.SAPClass == "" {
		return fmt.Errorf("resource import registers class resources: the template needs sap_class (a program resource is created with 'resource create')")
	}
	return registerImportedResource(name, template)
}

// registerImportedResource is the twin of registerImportedTool. Checks, in
// order, with no SAP write: class name (ZCL_SF_*, 30 characters); system type;
// name and class; the class is deployed, if the handshake lists the
// deployed classes.
func registerImportedResource(name string, template *types.DynamicResourceTemplate) error {
	template.Name = name
	template.Type = types.ConfigTypeResource
	defaultResourceURI(template)
	template.SAPClass = strings.ToUpper(strings.TrimSpace(template.SAPClass))
	template.SAPProgram, template.SAPSubroutine = "", ""
	if template.SAPMethod == "" {
		template.SAPMethod = managers.ToolMethod
	}
	if !strings.HasPrefix(template.SAPClass, "ZCL_SF_") || len(template.SAPClass) > 30 {
		e := httpconn.NewSystemError(httpconn.CodeTargetNotAllowed, configKey, false)
		e.Name = template.SAPClass
		return e
	}
	sysInfo := config.Systems[configKey]
	cur := currentSystemType()
	if template.SystemType == "" {
		template.SystemType = cur
	} else if template.SystemType != cur {
		e := httpconn.NewSystemError(httpconn.CodeSystemTypeMismatch, configKey, cur == httpconn.SystemPublic)
		e.Tool, e.Object = name, "resource"
		return e
	}
	if err := checkRecordClash(managers.ResourceClaim(name, template), sysInfo); err != nil {
		return err
	}

	if hsr, ok := conn.(interface {
		Handshake() (*httpconn.Handshake, error)
	}); ok {
		hs, herr := hsr.Handshake()
		if herr != nil {
			return asResourceErr(herr)
		}
		deployed, known := hs.ClassDeployed(template.SAPClass)
		switch {
		case known && deployed:
			fmt.Printf("Deployed check: %s is listed in the handshake's tool_classes (%d classes listed) on system '%s'.\n", template.SAPClass, len(hs.ToolClasses), configKey)
		case known && !deployed:
			e := httpconn.NewSystemError(httpconn.CodeToolNotDeployed, configKey, cur == httpconn.SystemPublic)
			e.Tool, e.Name, e.Object = name, template.SAPClass, "resource"
			return e
		case !known:
			fmt.Printf("Note: system '%s' does not list its tool classes, so the check that %s is deployed was skipped.\n", configKey, template.SAPClass)
		}
	} else {
		fmt.Printf("Note: system '%s' uses RFC, which has no list of deployed classes, so the check that %s is deployed was skipped.\n", configKey, template.SAPClass)
	}

	request := &types.ResourceCreationRequest{
		Template:           template,
		DeploymentSettings: &types.DeploymentSettings{AutoDeploy: false},
		ExecutionContext: &types.ExecutionContext{
			ClientType: importClientType,
			SystemID:   systemID,
			UserID:     "customer",
		},
	}
	response, err := cliManager.CreateResource(request)
	if err != nil {
		return fmt.Errorf("failed to register resource: %w", err)
	}
	if !response.Success {
		return fmt.Errorf("failed to register resource: %s", firstNonEmpty(response.Error, response.Message))
	}
	markResourceDeployed(name, template, "cli-import")
	edition := "on-prem"
	if template.SystemType == httpconn.SystemPublic {
		edition = "Public Edition"
	}
	fmt.Printf("Imported resource '%s' for system '%s' (class %s, %s).\n", name, configKey, template.SAPClass, edition)
	return nil
}

// executionFailed is the one error of a failed tool or resource call:
// TOOL_EXECUTION_FAILED with SAP's lines (printed once; JSON with --json).
func executionFailed(name, object, text string) error {
	s := config.Systems[configKey]
	e := httpconn.NewSystemError(httpconn.CodeToolExecutionFailed, configKey, isPublicSystem(s))
	e.Tool, e.Object, e.Detail = name, object, text
	return e
}

// createClientType is the client type of a create; tests use "internal".
var createClientType = types.ClientTypeCustomer

// createRFCResource deploys a program resource through the util (PROG, $TMP)
// and writes its record, as `tool create` does on RFC. It fails when the
// deployment or the generation fails; nothing is reported as created then.
// (Before 2026-11-13 it wrote only the local record and never deployed.)
func createRFCResource(name string, template *types.DynamicResourceTemplate, source, sourceFile, configFile string) error {
	if template.SAPProgram == "" {
		template.SAPProgram = "ZSF_DR_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
	}
	if template.SAPSubroutine == "" {
		template.SAPSubroutine = "execute"
	}
	defaultResourceURI(template)
	request := &types.ResourceCreationRequest{
		Template:   template,
		SourceCode: source,
		SourceFile: sourceFile,
		ConfigFile: configFile,
		DeploymentSettings: &types.DeploymentSettings{
			AutoDeploy: true,
			ObjectType: "PROG",
			ObjectName: template.SAPProgram,
			DevClass:   "$TMP",
		},
		ExecutionContext: &types.ExecutionContext{
			ClientType: createClientType,
			SystemID:   systemID,
			UserID:     "customer",
		},
	}
	response, err := cliManager.CreateResource(request)
	if err != nil {
		if managers.IsUserFacing(err) {
			return asResourceErr(err)
		}
		return fmt.Errorf("failed to create resource: %w", err)
	}
	if !response.Success {
		if response.ValidationResult != nil {
			for _, issue := range response.ValidationResult.Issues {
				fmt.Printf("   - %s: %s\n", issue.Severity, issue.Message)
			}
		}
		return fmt.Errorf("resource creation failed: %s", firstNonEmpty(response.Error, response.Message))
	}
	if response.DeploymentResult == nil {
		// CreateResource deploys only with a SAP connection: no result means
		// nothing reached SAP, which must not be reported as created.
		return fmt.Errorf("resource creation failed: program %s was not deployed (no SAP connection for system '%s')", template.SAPProgram, configKey)
	}
	markResourceDeployed(name, template, "cli")
	fmt.Printf("Resource '%s' created successfully!\n", name)
	fmt.Printf("Program %s deployed in $TMP on system '%s'.\n", template.SAPProgram, configKey)
	return nil
}
