// SPDX-License-Identifier: Apache-2.0

// Command sapf-mcp-server serves SAP tools and resources to MCP clients over
// stdio (local use only: it opens no network port).
package main

import (
	"os"

	"github.com/sapfever/sapf-cli-mcp/internal/sapfmcp"
)

func main() {
	os.Exit(sapfmcp.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
