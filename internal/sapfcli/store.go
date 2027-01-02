// SPDX-License-Identifier: Apache-2.0

package sapfcli

import "github.com/spf13/cobra"

var storeCmd = &cobra.Command{
	Use:               "store",
	Short:             "Tool store client (EXPERIMENTAL)",
	PersistentPreRunE: storeGuard,
	SilenceUsage:      true,
	Long: `EXPERIMENTAL in v0.1. Publish, download and manage tools and resources in a tool store.

The store server is not part of this project. By default the client talks to
https://app.sapfever.com, where you create an account and buy tools; set
SAPF_API_URL to use another store. Only "store" subcommands contact it: every
other command works without an account and without that network.
Signing in from the command line is not available yet.
Anything the store returns is untrusted: review it before you deploy it.

Commands:
  download <id or @developer/name>  Download a tool or resource
  list                              List your items and the items you published
  search <query>                    Search the store
  browse                            Browse available items
  publish                           Publish a tool or resource
  delete <item_id>                  Delete pending item or version
  status                            Check your publication status
  auth                              Authentication commands

Examples:
  sapf-cli store download 123
  sapf-cli store download @johndoe/my_stock_tool
  sapf-cli store list
  sapf-cli store search "stock"
  sapf-cli store publish -t template.json -s source.abap
  sapf-cli store delete 123                     # Delete pending item
  sapf-cli store delete 123 --version-id 456   # Delete specific pending version`,
}
