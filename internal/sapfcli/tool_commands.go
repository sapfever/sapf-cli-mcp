// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"github.com/spf13/cobra"
)

// addDynamicToolCommands adds dynamic tool management commands
func addDynamicToolCommands() {
	// Dynamic tool parent command
	dynamicToolCmd := &cobra.Command{
		Use:          "tool",
		Short:        "Manage dynamic tools with complete development workflow",
		SilenceUsage: true,
		Long: `Manage dynamic MCP tools with ABAP backend integration.

Development Workflow:
  init        Initialize new tool templates and ABAP skeletons
  create      Create and deploy tool from template and source
  execute     Execute tool for testing and debugging
  update      Update existing tool (iteration and revision)

Examples:
  # Full development workflow
  sapf-cli tool init customer_lookup --category Business
  # Edit generated files...
  sapf-cli tool create customer_lookup --template-file customer_lookup_template.json --source-file customer_lookup.abap
  sapf-cli tool execute customer_lookup --params '{"customer_id":"12345"}'
  # Make improvements...
  sapf-cli tool update customer_lookup --source-file customer_lookup.abap`,
	}

	// Create tool command
	createCmd := &cobra.Command{
		Use:          "create [name]",
		Short:        "Create a new dynamic tool",
		Long:         createLongHelp("tool", "ZSF_DT_"),
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			// RFC or HTTP follows the target --system's config (transport.go).
			return runCreateDynamicTool(args[0], cmd)
		},
	}

	// Add flags for create command
	createCmd.Flags().StringP("description", "d", "", "Tool description")
	createCmd.Flags().StringP("source-file", "f", "", "ABAP source code file")
	createCmd.Flags().StringP("template-file", "t", "", "JSON template file (alternative to individual parameters)")
	createCmd.Flags().StringP("program", "p", "", "RFC program tools: SAP program name (default ZSF_DT_<NAME>); not used for a class")
	createCmd.Flags().StringP("subroutine", "s", "execute", "RFC program tools: subroutine name; not used for a class")
	createCmd.Flags().String("params", "", "Parameters (format: name:type:required/optional,...)")
	createCmd.Flags().String("author", "", "Tool author")
	createCmd.Flags().String("version", "1.0.0", "Tool version")
	createCmd.Flags().String("dev-class", "$TMP", "SAP package (HTTP systems: only $TMP in this release; RFC programs always use $TMP)")

	// List tools command
	listCmd := &cobra.Command{
		Use:          "list",
		Short:        "List all dynamic tools",
		Long:         "List all dynamic tools with their status and configuration details.",
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runListDynamicTools(cmd)
		},
	}

	// Get tool command
	getCmd := &cobra.Command{
		Use:          "get [name]",
		Short:        "Get details of a specific dynamic tool",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runGetDynamicTool(args[0], cmd)
		},
	}

	// Delete tool command
	deleteCmd := &cobra.Command{
		Use:          "delete [name]",
		Short:        "Delete a dynamic tool",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDeleteDynamicTool(args[0], cmd)
		},
	}
	deleteCmd.Flags().BoolP("force", "f", false, "Force deletion without confirmation")

	// Init tool command
	initCmd := &cobra.Command{
		Use:   "init [tool-name]",
		Short: "Initialize new tool template and ABAP skeleton",
		Long: `Initialize a new dynamic tool development environment with:
- Design-time JSON template with proper structure
- ABAP source skeleton (a FORM program for RFC systems, a class for HTTP systems; --class forces the class form)
- Both files properly linked and structured for development

The generated files provide a starting point for tool development that follows
SAPfever conventions and best practices.`,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			// The skeleton form (FORM program or class) follows the target
			// system's transport; --class forces the class form.
			return runInitDynamicTool(args[0], cmd)
		},
	}

	initCmd.Flags().StringP("description", "d", "", "Tool description")
	initCmd.Flags().String("category", "Business", "Tool category (Business, Technical, Integration)")
	initCmd.Flags().StringP("output-dir", "o", ".", "Output directory for generated files")
	initCmd.Flags().String("params", "", "Parameters (format: name:type:required/optional,...)")
	initCmd.Flags().StringP("program", "p", "", "SAP program name (auto-generated if not provided)")
	initCmd.Flags().StringP("subroutine", "s", "execute", "SAP subroutine name")
	initCmd.Flags().String("author", "", "Tool author")
	initCmd.Flags().String("version", "1.0.0", "Tool version")
	initCmd.Flags().Bool("class", false, "Write a class (ZCL_SF_*) skeleton and template on any system, also on RFC or with no system")

	// Update tool command
	updateCmd := &cobra.Command{
		Use:   "update [name]",
		Short: "Update an existing dynamic tool",
		Long: `Update an existing tool: its ABAP source, its template, or both.

--source-file redeploys the source: a class (ZCL_SF_*) over ADT on an HTTP
system, a program (ZSF_DT_*) through the util on an RFC system. A class on an
RFC system is not updated from sapf-cli (deploy it by hand, then the template
can still be updated here).

--template-file and the field flags (--description, --params, --author,
--version) change the local record: parameters, description and so on. With no
--source-file, nothing is sent to SAP. The class or program always stays the
record's; update never renames it.

Examples:
  sapf-cli tool update my_tool --source-file my_tool.abap --system QAS
  sapf-cli tool update my_tool --template-file my_tool_template.json --system QAS
  sapf-cli tool update my_tool --params "plant:string:required,limit:number" --description "New text"`,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runUpdateDynamicTool(args[0], cmd)
		},
	}

	updateCmd.Flags().StringP("source-file", "f", "", "ABAP source code file (optional when only the template changes)")
	addUpdateTemplateFlags(updateCmd, "tool")
	updateCmd.Flags().String("dev-class", "$TMP", "SAP package (HTTP systems: only $TMP in this release)")

	// Execute tool command
	executeCmd := &cobra.Command{
		Use:   "execute [name]",
		Short: "Execute a dynamic tool for testing and debugging",
		Long: `Execute a dynamic tool for testing and debugging purposes.

This allows you to test tools during development and validate functionality.

PARAMETER FORMATS:

1. Key-Value Format (Recommended):
   Use -p flag multiple times for each parameter:
   sapf-cli tool execute my_tool -p param1=value1 -p param2=value2

2. JSON Format:
   Use --params with JSON string:
   sapf-cli tool execute my_tool --params '{"param1":"value1","param2":"value2"}'

EXAMPLES:

# Query SAP table with key-value parameters
sapf-cli tool execute my_tool -p table=MY_TABLE -p limit=10 -p filter="status='A'"

# Execute custom tool with multiple parameters
sapf-cli tool execute customer_lookup -p customerId=12345 -p includeAddresses=true

# Use JSON format for complex parameters
sapf-cli tool execute data_processor --params '{"source":"MY_TABLE","fields":["ID","NAME"],"limit":100}'

# Execute on specific system
sapf-cli tool execute my_tool -p param=value --system ECC

# Verbose output for development
sapf-cli tool execute my_tool -p param=value --verbose

# Debug mode for troubleshooting
sapf-cli tool execute my_tool -p param=value --debug`,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runExecuteDynamicTool(args[0], cmd)
		},
	}

	executeCmd.Flags().StringArrayP("param", "p", []string{}, "Tool parameters in format name=value (can be used multiple times)")
	executeCmd.Flags().String("params", "", "Tool parameters as JSON string")

	// Tool enable command
	enableToolCmd := &cobra.Command{
		Use:          "enable [name]",
		Short:        "Enable a dynamic tool",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runEnableDynamicTool(args[0], cmd)
		},
	}

	// Tool disable command
	disableToolCmd := &cobra.Command{
		Use:          "disable [name]",
		Short:        "Disable a dynamic tool",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDisableDynamicTool(args[0], cmd)
		},
	}

	// Import command: register a class that is already deployed
	importCmd := &cobra.Command{
		Use:   "import [name]",
		Short: "Register a class tool that is already deployed in SAP",
		Long: `Register a class tool (ZCL_SF_*) that is already deployed in SAP, by hand in ADT or
SE24 or by a colleague. Only the local record is written: nothing is sent to SAP,
and no developer rights are needed.

On an HTTP system the command checks that the class is deployed (the handshake lists
the deployed tool classes). An RFC system has no such list, so that check is skipped.

Example:
  sapf-cli tool import my_tool --system PUB --template-file my_tool_template.json`,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runImportTool(args[0], cmd)
		},
	}
	importCmd.Flags().StringP("template-file", "t", "", "JSON template file of the class tool (sap_class, sap_method)")

	// Add commands to parent
	dynamicToolCmd.AddCommand(initCmd, createCmd, updateCmd, executeCmd, listCmd, getCmd, deleteCmd, enableToolCmd, disableToolCmd, importCmd)
	rootCmd.AddCommand(dynamicToolCmd)
}
