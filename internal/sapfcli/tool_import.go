// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"fmt"
	"strings"
	"time"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/managers"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
	"github.com/spf13/cobra"
)

// runImportTool registers a class tool that is already deployed (by hand in
// ADT or SE24, or by a colleague). It writes the local record only: no SAP
// write, no ADT, no developer rights.
//
// Checks, in order: the template is a class tool with a valid ZCL_SF_* name;
// the class's system type fits the system (SYSTEM_TYPE_MISMATCH); the name and
// the class are free (TOOL_NAME_CLASH, CLASS_NAME_CLASH); the class is deployed, if the system can say
// (an HTTP handshake lists the deployed tool classes; RFC has no list, so that
// check is skipped and the command says so).
func runImportTool(name string, cmd *cobra.Command) error {
	templateFile, _ := cmd.Flags().GetString("template-file")
	if templateFile == "" {
		return fmt.Errorf("--template-file is required for tool import")
	}
	template, err := templateManager.LoadToolTemplate(templateFile)
	if err != nil {
		return fmt.Errorf("failed to load template: %w", err)
	}
	if template.SAPClass == "" {
		return fmt.Errorf("tool import registers class tools: the template needs sap_class (a program tool is created with 'tool create')")
	}
	return registerImportedTool(name, template)
}

// importClientType is the client type of an import; tests use "internal".
var importClientType = types.ClientTypeCustomer

// registerImportedTool runs the import checks and writes the record.
func registerImportedTool(name string, template *types.DynamicToolTemplate) error {
	template.Name = name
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
		e.Tool = name
		return e
	}

	// Record checks: name, then class; local, before the deployed check.
	if err := checkRecordClash(managers.ToolClaim(name, template), sysInfo); err != nil {
		return err
	}

	// Is the class deployed? Only a handshake can tell.
	if hsr, ok := conn.(interface {
		Handshake() (*httpconn.Handshake, error)
	}); ok {
		hs, herr := hsr.Handshake()
		if herr != nil {
			return herr
		}
		deployed, known := hs.ClassDeployed(template.SAPClass)
		switch {
		case known && deployed:
			fmt.Printf("Deployed check: %s is listed in the handshake's tool_classes (%d classes listed) on system '%s'.\n", template.SAPClass, len(hs.ToolClasses), configKey)
		case known && !deployed:
			e := httpconn.NewSystemError(httpconn.CodeToolNotDeployed, configKey, cur == httpconn.SystemPublic)
			e.Tool, e.Name = name, template.SAPClass
			return e
		case !known:
			fmt.Printf("Note: system '%s' does not list its tool classes, so the check that %s is deployed was skipped.\n", configKey, template.SAPClass)
		}
	} else {
		fmt.Printf("Note: system '%s' uses RFC, which has no list of deployed classes, so the check that %s is deployed was skipped.\n", configKey, template.SAPClass)
	}

	request := &types.ToolCreationRequest{
		Template:           template,
		DeploymentSettings: &types.DeploymentSettings{AutoDeploy: false},
		ExecutionContext: &types.ExecutionContext{
			ClientType: importClientType,
			SystemID:   systemID,
			UserID:     "customer",
		},
	}
	response, err := cliManager.CreateTool(request)
	if err != nil {
		return fmt.Errorf("failed to register tool: %w", err)
	}
	if !response.Success {
		return fmt.Errorf("failed to register tool: %s", response.Error)
	}
	status := types.SystemDeploymentStatus{
		SystemID:       systemID,
		User:           "customer",
		LastDeployment: time.Now(),
		Status:         "DEPLOYED",
		Version:        template.Version,
		ProgramName:    template.SAPClass,
		DeployedBy:     "cli-import",
	}
	if err := runtimeManager.UpdateDeploymentStatus(name, systemID, status); err != nil {
		return fmt.Errorf("tool registered, but its deployment record could not be saved: %w", err)
	}
	fmt.Printf("Registered tool '%s' (class %s) on system '%s'. Nothing was sent to SAP.\n", name, template.SAPClass, configKey)
	return nil
}
