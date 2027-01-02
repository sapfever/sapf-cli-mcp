// SPDX-License-Identifier: Apache-2.0

// Command sapf-cli builds, deploys and runs tools on SAP systems.
package main

import (
	"os"

	"github.com/sapfever/sapf-cli-mcp/internal/sapfcli"
)

func main() {
	os.Exit(sapfcli.Run(os.Args[1:]))
}
