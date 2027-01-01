// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/managers"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
)

// currentSystemType is "onprem" or "public" for the connected system. An RFC
// system is always "onprem"; an HTTP session reports what its
// handshake says (a *.s4hana.cloud.sap host is always "public").
func currentSystemType() string {
	if t, ok := conn.(interface{ SystemType() (string, error) }); ok {
		if v, err := t.SystemType(); err == nil && v != "" {
			return v
		}
	}
	return httpconn.SystemOnPrem
}

// recordKind is "class" or "program" (a record with both, or neither, is a
// program: the old records).
func recordKind(info *types.DynamicToolInfo) string {
	if info != nil && info.SAPClass != "" && info.SAPProgram == "" {
		return managers.ToolKindClass
	}
	return managers.ToolKindProgram
}

// checkRecordClash runs the local, machine-wide record checks (the documentation v3.7
// ): the name first, then the class. It sends nothing to SAP.
func checkRecordClash(c managers.RecordClaim, s SystemInfo) error {
	if err := managers.CheckRecordClaim(runtimeManager, c); err != nil {
		if he, ok := httpconn.AsError(err); ok {
			he.System, he.Public = configKey, isPublicSystem(s)
		}
		return err
	}
	return nil
}

// checkSystemType refuses to run or register a class record on a system of
// the other type (SYSTEM_TYPE_MISMATCH). A record without a system type is
// accepted everywhere.
func checkSystemType(name string, info *types.DynamicToolInfo, s SystemInfo) error {
	if info == nil || info.SystemType == "" || recordKind(info) != managers.ToolKindClass {
		return nil
	}
	return checkSystemTypeOf(name, "tool", info.SystemType)
}

// checkSystemTypeOf is SYSTEM_TYPE_MISMATCH for a class record of the given
// object ("tool" or "resource") and system type.
func checkSystemTypeOf(name, object, recType string) error {
	if recType == "" {
		return nil
	}
	cur := currentSystemType()
	if recType == cur {
		return nil
	}
	e := httpconn.NewSystemError(httpconn.CodeSystemTypeMismatch, configKey, cur == httpconn.SystemPublic)
	e.Tool, e.Object = name, object
	return e
}

// initSystemType is the system_type that init writes into a class template,
// with no network call: "onprem" for an RFC or dual entry,
// "public" for a Public host (*.s4hana.cloud.sap), none otherwise (an on-prem
// HTTP entry gets its type from the handshake at create, or none selected).
func initSystemType() string {
	if config == nil || resolveSystemID() != nil {
		return ""
	}
	s, ok := config.Systems[configKey]
	switch {
	case !ok:
		return ""
	case hasRFC(s):
		return httpconn.SystemOnPrem
	case isPublicSystem(s):
		return httpconn.SystemPublic
	}
	return ""
}
