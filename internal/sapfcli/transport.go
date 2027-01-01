// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/sapfever/sapf-cli-mcp/internal/sap"

	"github.com/sapfever/sapf-cli-mcp/internal/version"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/managers"

	"github.com/sapfever/sapf-cli-mcp/internal/sap/classauthor"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
	"github.com/spf13/cobra"
)

// Transport identifies how a system is reached. It is a per-SYSTEM choice:
// host+sysnr means RFC, a base_url alone means HTTP. A system with both uses
// RFC.
type Transport string

const (
	TransportRFC  Transport = "rfc"
	TransportHTTP Transport = "http"
)

func hasRFC(s SystemInfo) bool  { return s.Host != "" && s.Sysnr != "" }
func hasHTTP(s SystemInfo) bool { return s.BaseURL != "" }

// selectTransport picks RFC when it is configured (also when base_url is
// there too) and HTTP otherwise.
func selectTransport(s SystemInfo) (Transport, error) {
	switch {
	case hasRFC(s):
		return TransportRFC, nil
	case hasHTTP(s):
		return TransportHTTP, nil
	}
	return "", fmt.Errorf("system has neither RFC (host and sysnr) nor HTTP (base_url) settings in ~/.sapfever-cli.json")
}

// currentSystemTransport resolves --system (or the default system) to its
// transport.
func currentSystemTransport(cmd *cobra.Command) (Transport, error) {
	if err := resolveSystemID(); err != nil {
		return "", err
	}
	systemInfo, exists := config.Systems[configKey]
	if !exists {
		return "", fmt.Errorf("config key '%s' not found in ~/.sapfever-cli.json", configKey)
	}
	return selectTransport(systemInfo)
}

// clientOf is the SAP client of a config entry: the "client" setting, or, for a
// file written by an older release that has none, the client that an old-style
// system ID carries ("DEV"). Empty means: send no client, the system's
// default logon client applies.
func clientOf(s SystemInfo) string {
	if c := strings.TrimSpace(s.Client); c != "" {
		return c
	}
	return sap.LegacyClient(s.SystemID)
}

// queryParamsWithClient adds sap-client=<client> to the HTTP query parameters
// unless the entry already sets it.
func queryParamsWithClient(s SystemInfo) map[string]string {
	c := clientOf(s)
	if c == "" {
		return s.QueryParams
	}
	if _, ok := s.QueryParams["sap-client"]; ok {
		return s.QueryParams
	}
	out := make(map[string]string, len(s.QueryParams)+1)
	for k, v := range s.QueryParams {
		out[k] = v
	}
	out["sap-client"] = c
	return out
}

// httpConfigFor builds the HTTP connection settings of a config entry.
func httpConfigFor(key string, s SystemInfo) httpconn.Config {
	return httpconn.Config{
		Name:          key,
		SystemID:      s.SystemID,
		BaseURL:       s.BaseURL,
		User:          s.User,
		Pass:          s.Pass,
		AuthMethod:    s.AuthMethod,
		QueryParams:   queryParamsWithClient(s),
		Language:      s.Lang,
		ClientName:    "sapf-cli",
		ClientVersion: version.Version,
		Debug:         debug,
	}
}

// httpAuthorOptions are the class authoring options: $TMP only in this release.
func httpAuthorOptions() classauthor.Options {
	return classauthor.Options{Package: "$TMP"}
}

// isPublicSystem reports whether a config entry points at a Public Edition host.
func isPublicSystem(s SystemInfo) bool { return httpconn.IsPublicHost(s.BaseURL) }

// classNameFor derives the tool class name from a tool name: ZCL_SF_<NAME>.
func classNameFor(tool string) (string, error) { return managers.ClassNameForTool(tool) }

// refuseClassOnRFC is the single switch for "a class tool does not run on an
// RFC system" (TOOL_WRONG_TRANSPORT, kind class). It is OFF since the
// compatibility proof passed on a test system : a ZCL_SF_* class runs
// over RFC as CLASS->EXECUTE through ZBAPI_SAPFEVER_MCP_RFC. Setting it to true
// brings the refusal back at the three call sites in tool_handlers.go
// (execute only; create and update of a class on RFC are CLASS_NOT_AUTHORED_OVER_RFC,
// a separate and permanent rule).
const refuseClassOnRFC = false

// classNotAuthoredErr is CLASS_NOT_AUTHORED_OVER_RFC: create, update or validate
// of a class on an RFC or dual entry. It is permanent (authoring follows the
// transport) and not part of the refuseClassOnRFC switch, which only governs
// running a class.
func classNotAuthoredErr(tool, object string, s SystemInfo) error {
	e := httpconn.NewSystemError(httpconn.CodeClassNotAuthoredOverRFC, configKey, isPublicSystem(s))
	e.Tool, e.Object = tool, object
	return e
}

// wrongTransportErr is TOOL_WRONG_TRANSPORT for a tool whose kind does not
// match the system: kind is "class" (a class tool on an RFC system) or
// "program" (a program tool on an HTTP system).
func wrongTransportErr(tool, kind string, s SystemInfo) error {
	e := httpconn.NewSystemError(httpconn.CodeToolWrongTransport, configKey, isPublicSystem(s))
	e.Tool, e.Kind = tool, kind
	return e
}

// refuseBeforeConnect rejects, before any request is made, what can be
// decided locally: a package other than $TMP for tool or resource create and
// update on an HTTP system (PACKAGE_NOT_SUPPORTED), then the record checks of
// create and import, so
// they hold even when the SAP host is unreachable.
func refuseBeforeConnect(cmd *cobra.Command, args []string) error {
	if config == nil || cmd.Parent() == nil {
		return nil
	}
	parent := cmd.Parent().Name()
	if parent != "tool" && parent != "resource" {
		return nil
	}
	if err := resolveSystemID(); err != nil {
		return nil // initSAPConnection reports it
	}
	s, ok := config.Systems[configKey]
	if !ok {
		return nil
	}
	t, err := selectTransport(s)
	if err != nil {
		return nil
	}
	name := ""
	if len(args) > 0 {
		name = args[0]
	}
	if t == TransportHTTP && (cmd.Name() == "create" || cmd.Name() == "update") {
		if dc, _ := cmd.Flags().GetString("dev-class"); dc != "" && dc != "$TMP" {
			e := httpconn.NewSystemError(httpconn.CodePackageNotSupported, configKey, isPublicSystem(s))
			e.Package, e.Tool, e.Object = dc, name, parent
			return e
		}
	}
	if cmd.Name() == "create" && isPublicSystem(s) {
		return nil // PUBLIC_MANUAL_DEPLOY comes first, in the handler
	}
	if c := localClaim(cmd, parent, name, t); c != nil {
		return checkRecordClash(*c, s)
	}
	return nil
}

// localClaim is the record a create or import will write, as far as it can be
// known before connecting: the kind follows the transport and the template,
// the class comes from the template or the name (ZCL_SF_<NAME>). It returns
// nil when the command will be refused anyway by a transport or class-name
// check of its handler, which come first, or when nothing can
// be known yet.
func localClaim(cmd *cobra.Command, object, name string, t Transport) *managers.RecordClaim {
	if name == "" || (cmd.Name() != "create" && cmd.Name() != "import") {
		return nil
	}
	var tpl struct {
		SAPClass   string `json:"sap_class"`
		SAPProgram string `json:"sap_program"`
		SystemType string `json:"system_type"`
	}
	if f, _ := cmd.Flags().GetString("template-file"); f != "" {
		data, err := os.ReadFile(f)
		if err != nil || json.Unmarshal(data, &tpl) != nil {
			return nil // the handler reports the file
		}
	}
	isClass := tpl.SAPClass != "" && tpl.SAPProgram == ""
	c := &managers.RecordClaim{Type: object, Name: name, SystemType: tpl.SystemType}
	switch {
	case cmd.Name() == "import":
		class := strings.ToUpper(strings.TrimSpace(tpl.SAPClass))
		if class == "" || !strings.HasPrefix(class, "ZCL_SF_") || len(class) > 30 {
			return nil
		}
		c.Kind, c.Class = managers.ToolKindClass, class
	case t == TransportHTTP:
		if tpl.SAPProgram != "" && tpl.SAPClass == "" {
			return nil // TOOL_WRONG_TRANSPORT in the handler
		}
		class := tpl.SAPClass
		if class == "" {
			derived, err := classNameFor(name)
			if err != nil {
				return nil
			}
			class = derived
		}
		c.Kind, c.Class = managers.ToolKindClass, strings.ToUpper(class)
	default: // RFC create authors programs
		if isClass {
			return nil // CLASS_NOT_AUTHORED_OVER_RFC in the handler
		}
		c.Kind = managers.ToolKindProgram
	}
	return c
}
