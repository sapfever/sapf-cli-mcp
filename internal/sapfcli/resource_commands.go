// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"github.com/spf13/cobra"
)

// addDynamicResourceCommands adds dynamic resource management commands
func addDynamicResourceCommands() {
	// Dynamic resource parent command
	dynamicResourceCmd := &cobra.Command{
		Use:          "resource",
		Short:        "Manage dynamic resources with complete development workflow",
		SilenceUsage: true,
		Long: `Create and manage dynamic MCP resources for configuration and data management.

Development Workflow:
  init        Initialize new resource templates and ABAP skeletons
  create      Create and deploy resource from template and source
  execute     Execute resource for testing and debugging
  update      Update existing resource (iteration and revision)
  import      Register a resource class deployed by hand (HTTP systems; Public Edition)

On an HTTP system (base_url, no host/sysnr) a resource is a class ZCL_SF_<NAME>
implementing ZIF_SAPFEVER_TOOL, created over ADT in $TMP. On Public Edition,
resources are deployed by hand and registered with 'resource import'.

Examples:
  # Full development workflow
  sapf-cli resource init data_export --mime-type "application/json"
  # Edit generated files...
  sapf-cli resource create data_export --template-file data_export_template.json --source-file data_export.abap
  sapf-cli resource execute data_export --params '{"table":"MY_TABLE","limit":100}'
  # Make improvements...
  sapf-cli resource update data_export --source-file data_export.abap`,
	}

	// Create resource command
	createCmd := &cobra.Command{
		Use:          "create [name]",
		Short:        "Create a new dynamic resource",
		Long:         createLongHelp("resource", "ZSF_DR_"),
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCreateDynamicResource(args[0], cmd)
		},
	}

	createCmd.Flags().StringP("description", "d", "", "Resource description")
	createCmd.Flags().StringP("source-file", "f", "", "ABAP source code file (required)")
	createCmd.Flags().StringP("template-file", "t", "", "JSON template file (alternative to individual parameters)")
	createCmd.Flags().StringP("program", "p", "", "RFC program resources: SAP program name (default ZSF_DR_<NAME>); not used for a class")
	createCmd.Flags().StringP("subroutine", "s", "execute", "RFC program resources: subroutine name; not used for a class")
	createCmd.Flags().String("mime-type", "application/json", "Resource MIME type")
	createCmd.Flags().String("author", "", "Resource author")
	createCmd.Flags().String("version", "1.0.0", "Resource version")
	createCmd.Flags().String("dev-class", "$TMP", "Package for an HTTP resource class ($TMP only in this release)")
	createCmd.MarkFlagRequired("source-file")

	// List resources command
	listCmd := &cobra.Command{
		Use:          "list",
		Short:        "List all dynamic resources",
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runListDynamicResources(cmd)
		},
	}

	// Init resource command
	initResourceCmd := &cobra.Command{
		Use:   "init [resource-name]",
		Short: "Initialize new resource template and ABAP skeleton",
		Long: `Initialize a new dynamic resource development environment with:
- Design-time JSON template with proper structure
- ABAP source skeleton (a FORM program for RFC systems, a class for HTTP systems; --class forces the class form)
- Both files properly linked and structured for development

The generated files provide a starting point for resource development that follows
SAPfever conventions and best practices.`,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runInitDynamicResource(args[0], cmd)
		},
	}

	initResourceCmd.Flags().StringP("description", "d", "", "Resource description")
	initResourceCmd.Flags().StringP("output-dir", "o", ".", "Output directory for generated files")
	initResourceCmd.Flags().String("mime-type", "application/json", "Resource MIME type")
	initResourceCmd.Flags().StringP("program", "p", "", "SAP program name (auto-generated if not provided)")
	initResourceCmd.Flags().StringP("subroutine", "s", "execute", "SAP subroutine name")
	initResourceCmd.Flags().String("author", "", "Resource author")
	initResourceCmd.Flags().String("version", "1.0.0", "Resource version")
	initResourceCmd.Flags().String("category", "Business", "Resource category (Business, Technical, Integration, Analytics, Reports)")
	initResourceCmd.Flags().Bool("class", false, "Write a class (ZCL_SF_*) skeleton and template on any system, also on RFC or with no system")

	// Update resource command
	updateResourceCmd := &cobra.Command{
		Use:   "update [name]",
		Short: "Update an existing dynamic resource",
		Long: `Update an existing dynamic resource with new configuration or source code.

This command allows you to modify resources after initial creation for iterative development.`,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runUpdateDynamicResource(args[0], cmd)
		},
	}

	updateResourceCmd.Flags().StringP("source-file", "f", "", "ABAP source code file (optional when only the template changes)")
	addUpdateTemplateFlags(updateResourceCmd, "resource")
	updateResourceCmd.Flags().String("dev-class", "$TMP", "Package for an HTTP resource class ($TMP only in this release)")

	// Import resource command: register a resource class deployed by hand.
	importResourceCmd := &cobra.Command{
		Use:   "import [name]",
		Short: "Register a resource class that is already deployed (the only route on Public Edition)",
		Long: `Register a resource class (ZCL_SF_*, implementing ZIF_SAPFEVER_TOOL) that a
developer deployed by hand in ADT. Writes the local record only: nothing is sent
to SAP, no developer rights are needed.`,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runImportResource(args[0], cmd)
		},
	}
	importResourceCmd.Flags().StringP("template-file", "t", "", "JSON template file with sap_class (required)")

	// Execute resource command
	executeResourceCmd := &cobra.Command{
		Use:   "execute [name]",
		Short: "Execute a dynamic resource for testing and debugging",
		Long: `Execute a dynamic resource for testing and debugging purposes.

This allows you to test resources during development and validate functionality.`,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runExecuteDynamicResource(args[0], cmd)
		},
	}

	executeResourceCmd.Flags().StringArrayP("param", "p", []string{}, "Resource parameters in format name=value")
	executeResourceCmd.Flags().String("params", "", "Resource parameters (JSON format)")
	executeResourceCmd.Flags().BoolP("debug", "d", false, "Enable debug output")

	// Get resource command
	getResourceCmd := &cobra.Command{
		Use:          "get [name]",
		Short:        "Get details of a specific dynamic resource",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGetDynamicResource(args[0], cmd)
		},
	}

	// Delete resource command
	deleteResourceCmd := &cobra.Command{
		Use:          "delete [name]",
		Short:        "Delete a dynamic resource",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDeleteDynamicResource(args[0], cmd)
		},
	}
	deleteResourceCmd.Flags().BoolP("force", "f", false, "Force deletion without confirmation")

	// Resource enable command
	enableResourceCmd := &cobra.Command{
		Use:          "enable [name]",
		Short:        "Enable a dynamic resource",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runEnableDynamicResource(args[0], cmd)
		},
	}

	// Resource disable command
	disableResourceCmd := &cobra.Command{
		Use:          "disable [name]",
		Short:        "Disable a dynamic resource",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDisableDynamicResource(args[0], cmd)
		},
	}

	// Add commands to parent
	dynamicResourceCmd.AddCommand(initResourceCmd, createCmd, updateResourceCmd, importResourceCmd, executeResourceCmd, listCmd, getResourceCmd, deleteResourceCmd, enableResourceCmd, disableResourceCmd)
	rootCmd.AddCommand(dynamicResourceCmd)
}
