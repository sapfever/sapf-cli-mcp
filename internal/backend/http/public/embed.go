// SPDX-License-Identifier: Apache-2.0

// Package httppublic embeds the Public Edition variant of the HTTP backend.
// `sapf-cli install` never deploys these: a Public Edition tenant is set up by
// hand in ADT (see `sapf-cli docs show install-http-public`).
package httppublic

import _ "embed"

// HandlerSource is ZCL_SAPFEVER_MCP_HTTP_PUB, the HTTP service handler.
//
//go:embed ZCL_SAPFEVER_MCP_HTTP_PUB.abap
var HandlerSource string

// ZMCPParamDDL is the Public Edition definition of the structure ZMCP_PARAM.
//
//go:embed ZMCP_PARAM.public.ddl.txt
var ZMCPParamDDL string
