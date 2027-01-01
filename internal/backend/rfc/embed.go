// SPDX-License-Identifier: Apache-2.0

package rfc

import _ "embed"

// ZBAPISapfeverMCPRFCSource is the real, current source of
// ZBAPI_SAPFEVER_MCP_RFC (see ZBAPI_SAPFEVER_MCP_RFC.abap in this
// directory), kept in the classic SE37 "text representation" -- a
// `*"----...` / `*"*"Local Interface:` pseudo-comment header wrapping the
// body -- which is the correct offline/version-control shape for this
// object but NOT the shape ADT REST accepts for source/main (that modern
// dialect rejects pseudo-comment parameter blocks outright).
// internal/installer parses this classic header and re-renders it as the
// modern IMPORTING/EXPORTING/TABLES/EXCEPTIONS block before deploying, so
// this file stays the single source of truth for the real signature and
// body without hand-duplicating either.
//
//go:embed ZBAPI_SAPFEVER_MCP_RFC.abap
var ZBAPISapfeverMCPRFCSource string

// ZCLSapfeverMCPUtilSource is the real, current source of ZCL_SAPFEVER_MCP_UTIL
// (see ZCL_SAPFEVER_MCP_UTIL.abap in this directory). RFC only: the HTTP backend never uses it. Embedded so
// internal/installer deploys the exact source this repo maintains.
//
//go:embed ZCL_SAPFEVER_MCP_UTIL.abap
var ZCLSapfeverMCPUtilSource string

// ZMCPDataExchangeDDL and ZMCPPagingDDL are the real, live DDL source of the
// RFC-only structure ZMCP_DATA_EXCHANGE and table ZMCP_PAGING (captured from the
// deployed objects on 2026-09-04). They moved here from backend/common on
// 2026-11-08 with the util: the HTTP backend does not use them.
//
//go:embed ZMCP_DATA_EXCHANGE.ddl.txt
var ZMCPDataExchangeDDL string

//go:embed ZMCP_PAGING.ddl.txt
var ZMCPPagingDDL string

// ZTTZMCPDataExchangeTTYP is the reference definition of the table type
// ZTT_ZMCP_DATA_EXCHANGE (a table type has no DDL source).
//
//go:embed ZTT_ZMCP_DATA_EXCHANGE.ttyp.txt
var ZTTZMCPDataExchangeTTYP string
