// SPDX-License-Identifier: Apache-2.0

// Package httpbackend embeds the ABAP sources `sapf-cli install --transport http`
// deploys: the shared runner (this folder) and the on-prem/Private handler
// (onprem-private/). The check class (onprem-private/ZCL_SAPFEVER_HTTP_CHECK)
// and the Public handler (public/ZCL_SAPFEVER_MCP_HTTP_PUB) are deliberately
// NOT embedded.
package httpbackend

import _ "embed"

// ToolRunnerSource is ZCL_SAPFEVER_TOOL_RUNNER.
//
//go:embed ZCL_SAPFEVER_TOOL_RUNNER.abap
var ToolRunnerSource string

// OnPremHandlerSource is ZCL_SAPFEVER_MCP_HTTP, the ICF handler.
//
//go:embed onprem-private/ZCL_SAPFEVER_MCP_HTTP.abap
var OnPremHandlerSource string
