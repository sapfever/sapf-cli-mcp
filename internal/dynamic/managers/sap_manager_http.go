// SPDX-License-Identifier: Apache-2.0

package managers

import (
	"fmt"
	"strings"
	"time"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/sapfever/sapf-cli-mcp/internal/sap"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/classauthor"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
)

// userFacing reports an error whose text is already the final user message
// . Such errors travel up the manager chain unwrapped, so the
// first line the user sees is the pinned one.
func userFacing(err error) bool {
	_, ok := httpconn.AsError(err)
	return ok
}

// IsUserFacing is the exported form for the cmd layer and the other managers.
func IsUserFacing(err error) bool { return userFacing(err) }

// isClassType reports the object type of a class tool. Classes are authored
// over ADT; everything else (programs) goes through the util over RFC.
func isClassType(objectType string) bool {
	return strings.EqualFold(strings.TrimSpace(objectType), "CLAS")
}

// classAuthor returns the connection's class author, if it has one.
func (sm *sapManager) classAuthor() (sap.ClassAuthor, bool) {
	a, ok := sm.conn.(sap.ClassAuthor)
	return a, ok
}

// authorClass creates or updates a class through the connection's author and
// reads the answer exactly like a program deployment.
func (sm *sapManager) authorClass(update bool, source, name string, debug bool) (*types.DeploymentResult, error) {
	author, ok := sm.classAuthor()
	if !ok {
		return nil, sm.classNotAuthored(name)
	}
	var (
		resp *sap.ZBAPIResponse
		msgs []sap.ZBAPIMessage
		err  error
	)
	if update {
		resp, msgs, err = author.UpdateClass(name, source, debug)
	} else {
		resp, msgs, err = author.CreateClass(name, source, debug)
	}
	if err != nil {
		if userFacing(err) {
			return nil, err // keep the pinned message intact
		}
		verb := "create"
		if update {
			verb = "update"
		}
		return &types.DeploymentResult{
			Success:    false,
			Error:      fmt.Sprintf("SAP %s class failed: %v", verb, err),
			DeployedAt: time.Now(),
		}, nil
	}
	return sm.parseDeploymentResult(resp, msgs)
}

// classNotAuthored is CLASS_NOT_AUTHORED_OVER_RFC: this connection has no class
// author (RFC authors programs only; classes are deployed by hand and imported).
func (sm *sapManager) classNotAuthored(name string) error {
	sm.cacheMutex.RLock()
	id := sm.configSystemID
	sm.cacheMutex.RUnlock()
	e := httpconn.NewSystemError(httpconn.CodeClassNotAuthoredOverRFC, id, false)
	e.Tool = name
	return e
}

// validateClass validates a class source through the connection's author.
func (sm *sapManager) validateClass(source, name string, debug bool) (*types.ValidationResult, error) {
	author, ok := sm.classAuthor()
	if !ok {
		return nil, sm.classNotAuthored(name)
	}
	resp, msgs, err := author.ValidateClass(name, source, debug)
	if err != nil {
		if userFacing(err) {
			return nil, err
		}
		return nil, fmt.Errorf("SAP validation failed: %w", err)
	}
	return validationFromResponse(resp, msgs), nil
}

// CreateSAPManagerAndHTTPConnection builds a SAP manager over the HTTP
// service, the counterpart of CreateSAPManagerAndConnection for RFC. The
// handshake runs first and its failure is returned as the typed httpconn
// error, before any infrastructure parsing can reword it. The returned system
// runs tools over HTTP and authors classes over ADT.
func CreateSAPManagerAndHTTPConnection(cfg httpconn.Config, opts classauthor.Options, debug bool) (SAPManagerInterface, *classauthor.System, *InfrastructureInfo, error) {
	conn, err := httpconn.New(cfg)
	if err != nil {
		return nil, nil, nil, err
	}
	if err := conn.Connect(); err != nil {
		return nil, nil, nil, err
	}
	system, err := classauthor.NewSystem(conn, opts)
	if err != nil {
		return nil, nil, nil, err
	}

	sm := &sapManager{conn: system}
	sm.cacheMutex.Lock()
	sm.configSystemID = cfg.SystemID
	sm.cacheMutex.Unlock()

	if err := sm.ensureInfrastructureCache(debug); err != nil {
		return nil, nil, nil, err
	}
	sm.cacheMutex.RLock()
	info := &InfrastructureInfo{
		SystemInfo:   *sm.systemInfo,
		MethodStatus: sm.methodStatus,
		Constraints:  *sm.constraints,
	}
	sm.cacheMutex.RUnlock()
	return sm, system, info, nil
}

// ClassNameForTool derives the class of an HTTP tool from its name:
// ZCL_SF_<NAME>, at most 30 characters in total.
func ClassNameForTool(tool string) (string, error) {
	n := "ZCL_SF_" + strings.ToUpper(strings.ReplaceAll(tool, "-", "_"))
	if len(n) > 30 {
		return "", fmt.Errorf("tool name '%s' is too long for a class tool: %s has %d characters, the limit is 30 (ZCL_SF_ plus at most 23 for the name)", tool, n, len(n))
	}
	return n, nil
}

// Tool kinds. A program tool has sap_program, a class tool has sap_class.
const (
	ToolKindProgram = "program"
	ToolKindClass   = "class"
)

// ToolKindOf reports the kind of a tool template. A template with both, or
// neither, is a program (the old records).
func ToolKindOf(t *types.DynamicToolTemplate) string {
	if t != nil && t.SAPClass != "" && t.SAPProgram == "" {
		return ToolKindClass
	}
	return ToolKindProgram
}

// ToolMethod is the qualified method every class tool runs: the interface
// method. A class that also declares the alias EXECUTE can be called with
// "EXECUTE"; that is still accepted at run time.
const ToolMethod = "ZIF_SAPFEVER_TOOL~EXECUTE"
