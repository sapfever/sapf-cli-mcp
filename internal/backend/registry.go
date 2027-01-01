// SPDX-License-Identifier: Apache-2.0

// Package backend is the registry of the SAP-side framework sources that
// ship with sapf-cli. The sources are embedded once (in the sub-packages) and
// are the single source of truth for `sapf-cli install` and for
// `sapf-cli docs source`.
//
// Only the framework is here: the RFC function module and its utility class,
// the HTTP runner and handlers, and the shared DDIC types and tool interface.
// No tool is ever part of it.
package backend

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/sapfever/sapf-cli-mcp/internal/backend/common"
	httpbackend "github.com/sapfever/sapf-cli-mcp/internal/backend/http"
	httppublic "github.com/sapfever/sapf-cli-mcp/internal/backend/http/public"
	"github.com/sapfever/sapf-cli-mcp/internal/backend/rfc"
)

// Install targets.
const (
	TargetRFC        = "rfc"
	TargetHTTPOnPrem = "http-onprem"
	TargetHTTPPublic = "http-public"
)

// Targets lists the install targets in documentation order.
var Targets = []string{TargetRFC, TargetHTTPOnPrem, TargetHTTPPublic}

// Object is one framework source file.
type Object struct {
	// Key is what `docs source` takes: the SAP object name, with a suffix
	// where two files define the same object.
	Key string
	// Name is the SAP object name.
	Name string
	// Kind is a human label: "DDIC structure", "Table type", "Interface",
	// "Global class", "Function module", "DDIC table".
	Kind string
	// Path is the repository path of the source file (the manifest key).
	Path string
	// Source is the exact embedded content.
	Source string
	// Targets are the install targets that use the object.
	Targets []string
	// Note is a short remark shown in the object table.
	Note string
}

// SHA256 is the hex digest of the embedded source.
func (o Object) SHA256() string {
	h := sha256.Sum256([]byte(o.Source))
	return hex.EncodeToString(h[:])
}

// Lines is the number of lines of the source.
func (o Object) Lines() int { return strings.Count(o.Source, "\n") + 1 }

// UsedBy reports whether target uses the object.
func (o Object) UsedBy(target string) bool {
	for _, t := range o.Targets {
		if t == target {
			return true
		}
	}
	return false
}

const base = "internal/backend/"

var all = []Object{
	{Key: "ZMCP_PARAM", Name: "ZMCP_PARAM", Kind: "DDIC structure", Path: base + "common/ZMCP_PARAM.ddl.txt", Source: common.ZMCPParamDDL,
		Targets: []string{TargetRFC, TargetHTTPOnPrem}, Note: "on-premise definition (VALUE is STRINGVAL)"},
	{Key: "ZMCP_PARAM_PUBLIC", Name: "ZMCP_PARAM", Kind: "DDIC structure", Path: base + "http/public/ZMCP_PARAM.public.ddl.txt", Source: httppublic.ZMCPParamDDL,
		Targets: []string{TargetHTTPPublic}, Note: "Public Edition definition (VALUE is a string)"},
	{Key: "ZTT_ZMCP_PARAMS", Name: "ZTT_ZMCP_PARAMS", Kind: "Table type", Path: base + "common/ZTT_ZMCP_PARAMS.ttyp.txt", Source: common.ZTTZMCPParamsTTYP,
		Targets: []string{TargetRFC, TargetHTTPOnPrem, TargetHTTPPublic}, Note: "settings to enter; a table type has no source"},
	{Key: "ZIF_SAPFEVER_TOOL", Name: "ZIF_SAPFEVER_TOOL", Kind: "Interface", Path: base + "common/ZIF_SAPFEVER_TOOL.abap", Source: common.ToolInterfaceSource,
		Targets: []string{TargetRFC, TargetHTTPOnPrem, TargetHTTPPublic}},
	{Key: "ZMCP_DATA_EXCHANGE", Name: "ZMCP_DATA_EXCHANGE", Kind: "DDIC structure", Path: base + "rfc/ZMCP_DATA_EXCHANGE.ddl.txt", Source: rfc.ZMCPDataExchangeDDL,
		Targets: []string{TargetRFC}},
	{Key: "ZTT_ZMCP_DATA_EXCHANGE", Name: "ZTT_ZMCP_DATA_EXCHANGE", Kind: "Table type", Path: base + "rfc/ZTT_ZMCP_DATA_EXCHANGE.ttyp.txt", Source: rfc.ZTTZMCPDataExchangeTTYP,
		Targets: []string{TargetRFC}, Note: "settings to enter; a table type has no source"},
	{Key: "ZMCP_PAGING", Name: "ZMCP_PAGING", Kind: "DDIC table", Path: base + "rfc/ZMCP_PAGING.ddl.txt", Source: rfc.ZMCPPagingDDL,
		Targets: []string{TargetRFC}},
	{Key: "ZCL_SAPFEVER_MCP_UTIL", Name: "ZCL_SAPFEVER_MCP_UTIL", Kind: "Global class", Path: base + "rfc/ZCL_SAPFEVER_MCP_UTIL.abap", Source: rfc.ZCLSapfeverMCPUtilSource,
		Targets: []string{TargetRFC}},
	{Key: "ZBAPI_SAPFEVER_MCP_RFC", Name: "ZBAPI_SAPFEVER_MCP_RFC", Kind: "Function module", Path: base + "rfc/ZBAPI_SAPFEVER_MCP_RFC.abap", Source: rfc.ZBAPISapfeverMCPRFCSource,
		Targets: []string{TargetRFC}, Note: "classic SE37 text; see the guide for the ADT form"},
	{Key: "ZCL_SAPFEVER_TOOL_RUNNER", Name: "ZCL_SAPFEVER_TOOL_RUNNER", Kind: "Global class", Path: base + "http/ZCL_SAPFEVER_TOOL_RUNNER.abap", Source: httpbackend.ToolRunnerSource,
		Targets: []string{TargetHTTPOnPrem, TargetHTTPPublic}},
	{Key: "ZCL_SAPFEVER_MCP_HTTP", Name: "ZCL_SAPFEVER_MCP_HTTP", Kind: "Global class", Path: base + "http/onprem-private/ZCL_SAPFEVER_MCP_HTTP.abap", Source: httpbackend.OnPremHandlerSource,
		Targets: []string{TargetHTTPOnPrem}, Note: "ICF handler (IF_HTTP_EXTENSION)"},
	{Key: "ZCL_SAPFEVER_MCP_HTTP_PUB", Name: "ZCL_SAPFEVER_MCP_HTTP_PUB", Kind: "Global class", Path: base + "http/public/ZCL_SAPFEVER_MCP_HTTP_PUB.abap", Source: httppublic.HandlerSource,
		Targets: []string{TargetHTTPPublic}, Note: "HTTP service handler (IF_HTTP_SERVICE_EXTENSION)"},
}

// Objects returns every framework object, in install-documentation order.
func Objects() []Object { return append([]Object(nil), all...) }

// ForTarget returns the objects an install target uses.
func ForTarget(target string) []Object {
	var out []Object
	for _, o := range all {
		if o.UsedBy(target) {
			out = append(out, o)
		}
	}
	return out
}

// Find looks an object up by key (case-insensitive).
func Find(key string) (Object, bool) {
	for _, o := range all {
		if strings.EqualFold(o.Key, key) {
			return o, true
		}
	}
	return Object{}, false
}
