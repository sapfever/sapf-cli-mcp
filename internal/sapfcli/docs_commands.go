// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"fmt"
	"strings"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/docs"
	"github.com/spf13/cobra"
)

// addDocumentationCommands adds embedded documentation commands
func addDocumentationCommands() {
	var raw, asJSON, listSources bool

	docsCmd := &cobra.Command{
		Use:          "docs",
		Short:        "Access embedded documentation system",
		SilenceUsage: true,
		Long: `Access the documentation built into sapf-cli. It works offline.

Categories:
  - protocols: communication and pagination protocols
  - cli: command-line reference, flags and output formats
  - development: tool and resource development guides
  - deployment: deployment tracking

Install topics (manual install of the SAP-side backend):
  install-rfc, install-http-onprem, install-http-public

Examples:
  sapf-cli docs list                          # List all documents and topics
  sapf-cli docs list --json                   # The same, for scripts and agents
  sapf-cli docs show cli/OUTPUT_FORMATS       # View a document
  sapf-cli docs show install-rfc              # View an install topic
  sapf-cli docs show install-rfc --raw        # Plain Markdown, for pipes and agents
  sapf-cli docs source --list                 # List the embedded ABAP/DDIC sources
  sapf-cli docs source ZCL_SAPFEVER_MCP_UTIL  # Print one source for copy and paste
  sapf-cli docs search "pagination"           # Search documentation`,
	}

	listCmd := &cobra.Command{
		Use:          "list [category]",
		Short:        "List available documentation",
		Long:         "List all documentation categories and topics, or the documents in one category. With --json the list is machine readable: slug, category, title, kind and the command that shows it.",
		Args:         cobra.MaximumNArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if asJSON {
				out, err := docs.EntriesJSON()
				if err != nil {
					return err
				}
				fmt.Print(out)
				return nil
			}
			if len(args) == 0 {
				rendered, _ := docs.RenderMarkdown(docs.RenderDocTree())
				fmt.Print(rendered)
				return nil
			}
			output, err := docs.RenderCategoryDocs(docs.DocCategory(args[0]))
			if err != nil {
				return err
			}
			rendered, _ := docs.RenderMarkdown(output)
			fmt.Print(rendered)
			return nil
		},
	}
	listCmd.Flags().BoolVar(&asJSON, "json", false, "print the list as JSON")

	showCmd := &cobra.Command{
		Use:          "show <category>/<document> | <topic>",
		Short:        "Show specific documentation",
		SilenceUsage: true,
		Long: `Display a documentation file or an install topic.

Examples:
  sapf-cli docs show cli/OUTPUT_FORMATS
  sapf-cli docs show development/TOOL_DEVELOPMENT
  sapf-cli docs show install-http-onprem
  sapf-cli docs show install-rfc --raw      # plain Markdown, no terminal formatting`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var md string
			var err error
			if _, isTopic := docs.FindTopic(args[0]); isTopic {
				md, err = docs.TopicMarkdown(args[0])
			} else {
				md, err = docs.GetDocByPath(args[0])
			}
			if err != nil {
				return fmt.Errorf("%w\nUse 'sapf-cli docs list' to see available documentation", err)
			}
			if raw {
				fmt.Print(md)
				return nil
			}
			rendered, err := docs.RenderMarkdown(md)
			if err != nil {
				return err
			}
			fmt.Print(rendered)
			return nil
		},
	}
	showCmd.Flags().BoolVar(&raw, "raw", false, "print plain Markdown without terminal formatting")

	sourceCmd := &cobra.Command{
		Use:          "source [OBJECT]",
		Short:        "Print the exact source of a SAP-side backend object",
		SilenceUsage: true,
		Long: `Print the ABAP or DDIC source of a backend object, exactly as sapf-cli install
deploys it, for copy and paste into ADT, SE11, SE24 or SE37. Use --list to see
the object keys. The install topics (docs list) say which objects a system needs.

Examples:
  sapf-cli docs source --list
  sapf-cli docs source ZCL_SAPFEVER_MCP_UTIL > ZCL_SAPFEVER_MCP_UTIL.abap`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if listSources || len(args) == 0 {
				fmt.Print(docs.SourceList())
				return nil
			}
			src, err := docs.Source(strings.TrimSpace(args[0]))
			if err != nil {
				return err
			}
			fmt.Print(src)
			return nil
		},
	}
	sourceCmd.Flags().BoolVar(&listSources, "list", false, "list the object keys")

	searchCmd := &cobra.Command{
		Use:          "search <query>",
		Short:        "Search documentation",
		Long:         "Search all documentation for a specific term or phrase.",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			results, err := docs.SearchDocs(args[0])
			if err != nil {
				return fmt.Errorf("search failed: %w", err)
			}
			rendered, _ := docs.RenderMarkdown(docs.RenderSearchResults(args[0], results))
			fmt.Print(rendered)
			return nil
		},
	}

	docsCmd.AddCommand(listCmd, showCmd, sourceCmd, searchCmd)
	rootCmd.AddCommand(docsCmd)
}
