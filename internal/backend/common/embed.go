// SPDX-License-Identifier: Apache-2.0

package common

import _ "embed"

// ZMCPParamDDL is the real, live DDL source of the shared structure ZMCP_PARAM,
// captured from a deployed object (the single source
// of truth; `value` is `stringval`). The table type ZTT_ZMCP_PARAMS has no DDL
// source: ZTT_ZMCP_PARAMS.ttyp.txt documents it and a drift test in
// internal/installer keeps it equal to what the installer sends.
//
//go:embed ZMCP_PARAM.ddl.txt
var ZMCPParamDDL string

// ToolInterfaceSource is ZIF_SAPFEVER_TOOL, the contract of every class tool.
// Shared: the RFC install and the HTTP install both deploy it (decision
// of 2026-11-08), with the same signature on both transports.
//
//go:embed ZIF_SAPFEVER_TOOL.abap
var ToolInterfaceSource string

// ZTTZMCPParamsTTYP is the reference definition of the table type
// ZTT_ZMCP_PARAMS (a table type has no DDL source).
//
//go:embed ZTT_ZMCP_PARAMS.ttyp.txt
var ZTTZMCPParamsTTYP string
