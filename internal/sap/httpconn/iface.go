// SPDX-License-Identifier: Apache-2.0

package httpconn

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/sapfever/sapf-cli-mcp/internal/sap"
)

var _ sap.ConnectionInterface = (*Conn)(nil)

const (
	defaultClassPrefix = "ZCL_SF_"
	createViaADT       = "adt"
	createViaManual    = "manual" // Public: a developer creates tools in ADT
	utilClass          = "ZCL_SAPFEVER_MCP_UTIL"
)

// Authoring operations. They run over ADT, not over this protocol; the
// connection only answers whether the system allows them (CheckAuthoring).
const (
	AuthorCreate   = "create"
	AuthorUpdate   = "update"
	AuthorValidate = "validate"
	AuthorDelete   = "delete"
)

func marshalHandshake(cfg Config) ([]byte, error) {
	return json.Marshal(handshakeRequest{
		Op:              opHandshake,
		ProtocolVersion: MaxProtocol,
		Client:          clientInfo{Name: cfg.ClientName, Version: cfg.ClientVersion, ProtocolVersion: MaxProtocol},
	})
}

// ensure performs the handshake once. Concurrent callers wait for the same
// call (single flight). A failure is not cached, so a later call retries.
func (c *Conn) ensure() (*Handshake, *Error) {
	c.hsMu.Lock()
	defer c.hsMu.Unlock()
	if c.hs != nil {
		return c.hs, nil
	}
	payload, err := marshalHandshake(c.cfg)
	if err != nil {
		e := c.newErr(CodeBadRequest)
		e.Detail = "cannot encode the handshake"
		e.Cause = err
		return nil, e
	}
	var last *Error
	for i, p := range c.paths {
		env, e := c.exchange(p, payload, c.cfg.HandshakeTimeout, "", defaultMaxResponseKB,
			fmt.Sprintf("op=handshake (candidate path %d of %d)", i+1, len(c.paths)))
		if e != nil {
			last = e
			if c.cfg.Debug || c.cfg.Logf != nil {
				next := "no candidate left"
				if e.Code == CodeServiceNotFound && i < len(c.paths)-1 {
					next = "trying the next candidate path"
				}
				c.logf("[HTTP-DEBUG] handshake on %s failed: %s%s; %s", p, e.Code, reasonSuffix(e), next)
			}
			if e.Code == CodeServiceNotFound && i < len(c.paths)-1 {
				continue // try the next candidate path
			}
			return nil, e
		}
		hs, he := c.parseHandshake(env)
		if he != nil {
			return nil, he
		}
		c.hs, c.path = hs, p
		if c.cfg.Debug || c.cfg.Logf != nil {
			c.logf("[HTTP-DEBUG] handshake OK on %s: %s-%s, system type %s, protocol %d, %s", p, hs.SID, hs.Client, editionName(c.effectiveType(hs)), hs.ProtocolVersion, toolClassesSummary(hs))
		}
		return hs, nil
	}
	return nil, last
}

func (c *Conn) parseHandshake(env *envelope) (*Handshake, *Error) {
	bad := func(detail string) *Error {
		e := c.newErr(CodeBackendError)
		e.Status = 200
		e.RequestID = env.RequestID
		e.Detail = detail
		return e
	}
	if !bool(env.Success) {
		return nil, bad("handshake refused")
	}
	var w handshakeWire
	if len(env.Data) == 0 || json.Unmarshal(env.Data, &w) != nil {
		return nil, bad("handshake carries no data")
	}
	hs := w.toHandshake()
	hs.ProtocolVersion = int(*env.ProtocolVersion)
	if hs.SystemType != SystemOnPrem && hs.SystemType != SystemPublic {
		return nil, bad(fmt.Sprintf("unknown system_type %q", w.SystemType))
	}
	if hs.SID == "" || hs.Client == "" {
		return nil, bad("handshake carries no system id or client")
	}
	if hs.Limits.MaxRequestKB <= 0 {
		hs.Limits.MaxRequestKB = defaultMaxRequestKB
	}
	if hs.Limits.MaxResponseKB <= 0 {
		hs.Limits.MaxResponseKB = defaultMaxResponseKB
	}
	if hs.Namespaces.ClassPrefix == "" {
		hs.Namespaces.ClassPrefix = defaultClassPrefix
	}
	if hs.CreateVia == "" {
		hs.CreateVia = createViaADT // a missing field means ADT
	}
	return hs, nil
}

// Handshake returns the cached handshake, performing it on first use.
func (c *Conn) Handshake() (*Handshake, error) {
	hs, e := c.ensure()
	if e != nil {
		return nil, e
	}
	cp := *hs
	return &cp, nil
}

// SystemType is the effective system type: a *.s4hana.cloud.sap host is always
// public, otherwise the handshake decides.
func (c *Conn) SystemType() (string, error) {
	hs, e := c.ensure()
	if e != nil {
		return "", e
	}
	return c.effectiveType(hs), nil
}

func (c *Conn) effectiveType(hs *Handshake) string {
	if c.public {
		return SystemPublic
	}
	return hs.SystemType
}

// CheckAuthoring tells whether this system lets sapf-cli author classes
// . It performs the handshake if needed and
// sends nothing else. On Public, create, update and delete are refused with
// PUBLIC_MANUAL_DEPLOY and validate with CAPABILITY_UNAVAILABLE, whatever the
// handshake says. On-prem, authoring needs a backend that offers the ADT route.
// delete is a local-only operation and passes everywhere except Public.
func (c *Conn) CheckAuthoring(op, tool string) error {
	hs, e := c.ensure()
	if e != nil {
		return e
	}
	mk := func(code string) *Error {
		x := c.newErr(code)
		x.Tool, x.Operation = tool, op
		return x
	}
	if c.effectiveType(hs) == SystemPublic {
		// create, update, delete and validate are all refused on Public,
		// by system type, whatever create_via says.
		return mk(CodePublicManualDeploy)
	}
	if op != AuthorDelete && hs.CreateVia != createViaADT {
		x := mk(CodeCapabilityNA)
		x.Reason = "this backend offers no authoring route"
		return x
	}
	return nil
}

// CheckClassName checks a class name against the backend's prefix (ZCL_SF_*),
// before any request, for execute and for every authoring call.
func (c *Conn) CheckClassName(name, tool, op string) error {
	hs, e := c.ensure()
	if e != nil {
		return e
	}
	if !strings.HasPrefix(strings.ToUpper(name), strings.ToUpper(hs.Namespaces.ClassPrefix)) {
		x := c.newErr(CodeTargetNotAllowed)
		x.Tool, x.Name, x.Operation = tool, strings.ToUpper(name), op
		return x
	}
	return nil
}

// ---- sap.ConnectionInterface -------------------------------------------

// Connect performs the handshake.
func (c *Conn) Connect() error {
	if _, e := c.ensure(); e != nil {
		return e
	}
	return nil
}

// IsConnected reports whether the handshake has succeeded.
func (c *Conn) IsConnected() bool {
	c.hsMu.Lock()
	defer c.hsMu.Unlock()
	return c.hs != nil
}

// Disconnect releases idle connections. The next call handshakes again.
func (c *Conn) Disconnect() error {
	c.Close()
	return nil
}

// Close releases idle connections and forgets the handshake.
func (c *Conn) Close() {
	c.hsMu.Lock()
	c.hs = nil
	c.hsMu.Unlock()
	c.hc.CloseIdleConnections()
}

// GetSystemID returns the SID: live after the handshake, the configured ID before.
func (c *Conn) GetSystemID() string {
	c.hsMu.Lock()
	defer c.hsMu.Unlock()
	if c.hs != nil {
		return c.hs.SID
	}
	return c.cfg.SystemID
}

// GetClient returns the SAP client reported by the handshake.
func (c *Conn) GetClient() string {
	c.hsMu.Lock()
	defer c.hsMu.Unlock()
	if c.hs != nil {
		return c.hs.Client
	}
	return ""
}

// GetUser returns the SAP user reported by the handshake, else the configured one.
func (c *Conn) GetUser() string {
	c.hsMu.Lock()
	defer c.hsMu.Unlock()
	if c.hs != nil && c.hs.SAPUser != "" {
		return c.hs.SAPUser
	}
	return c.cfg.User
}

func constraintsOf(hs *Handshake) sap.SystemConstraints {
	return sap.SystemConstraints{
		MaxInputKB:            hs.Limits.MaxRequestKB,
		MaxOutputKB:           hs.Limits.MaxResponseKB,
		PagingInputThreshold:  hs.Limits.MaxRequestKB * 1024, // no paging over HTTP: the limit itself
		PagingOutputThreshold: hs.Limits.MaxResponseKB * 1024,
		PayloadType:           "JSON",
	}
}

// methodStatusOf reports the authoring route in the old util vocabulary the
// manager still reads. It says "success" whenever the route is ADT, also on
// Public: the typed refusal then comes from CheckAuthoring, not from a
// misleading "method not available".
func methodStatusOf(hs *Handshake) sap.MethodStatus {
	st := "missing"
	if hs.CreateVia == createViaADT || hs.CreateVia == createViaManual {
		st = "success"
	}
	return sap.MethodStatus{ValidateProgramStatus: st, CreateProgramStatus: st, UpdateProgramStatus: st}
}

func (c *Conn) systemInfoOf(hs *Handshake) sap.SystemInfo {
	return sap.SystemInfo{
		SystemID:    hs.SID,
		Client:      hs.Client,
		ABAPRelease: hs.ABAPRelease,
		CurrentUser: hs.SAPUser,
		Language:    c.cfg.Language,
	}
}

// ValidateSAPDeployment answers from the handshake.
func (c *Conn) ValidateSAPDeployment(debug bool) (sap.SystemInfo, *sap.MethodStatus, sap.SystemConstraints, error) {
	hs, e := c.ensure()
	if e != nil {
		return sap.SystemInfo{}, nil, sap.SystemConstraints{}, e
	}
	ms := methodStatusOf(hs)
	return c.systemInfoOf(hs), &ms, constraintsOf(hs), nil
}

// ExecuteCommand supports only VALIDATE_SAP_DEPLOYMENT, synthesised from the
// handshake in the exact shape sapManager.ensureInfrastructureCache parses.
func (c *Conn) ExecuteCommand(command string, params []sap.Parameter, debug bool) (*sap.ZBAPIResponse, error) {
	if !strings.EqualFold(command, "VALIDATE_SAP_DEPLOYMENT") {
		return nil, fmt.Errorf("command %q is not available over HTTP", command)
	}
	hs, e := c.ensure()
	if e != nil {
		return nil, e
	}
	ms := methodStatusOf(hs)
	data := sap.ValidationData{
		Status: "success",
		Data: sap.ValidationDataPayload{
			OverallStatus: "success",
			SystemInfo:    c.systemInfoOf(hs),
			Constraints:   constraintsOf(hs),
			MethodStatus:  ms,
		},
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	return &sap.ZBAPIResponse{
		Structured: &sap.ZBAPIStructuredResponse{
			Status: "success",
			Data:   raw,
			RawData: map[string]string{
				"UTIL_VALIDATE_PROGRAM_STATUS": ms.ValidateProgramStatus,
				"UTIL_CREATE_PROGRAM_STATUS":   ms.CreateProgramStatus,
				"UTIL_UPDATE_PROGRAM_STATUS":   ms.UpdateProgramStatus,
			},
			DebugInfo: sap.ZBAPIDebugInfo{CommandCalled: "VALIDATE_SAP_DEPLOYMENT"},
		},
		DebugMode: debug,
	}, nil
}

// ExecuteABAPProgramSubroutine is not available over HTTP: FORM programs are
// RFC-only. The refusal comes from the handshake capabilities, so a later
// backend that runs programs needs no client change.
func (c *Conn) ExecuteABAPProgramSubroutine(programName, subroutineName string, params []sap.Parameter, debug bool) (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
	programName = strings.ToUpper(strings.TrimSpace(programName))
	subroutineName = strings.ToUpper(strings.TrimSpace(subroutineName))
	resp, err := c.run(&target{Kind: "program", Name: programName, Subroutine: subroutineName}, params, debug)
	if err != nil {
		return nil, nil, err
	}
	return resp, resp.Messages, nil
}

// ExecuteABAPClassMethod runs a class tool. The util's lifecycle methods are
// not available over HTTP (classes are authored over ADT); GET_SYSTEM_INFO is
// answered from the handshake.
func (c *Conn) ExecuteABAPClassMethod(className, methodName string, params []sap.Parameter, debug bool) (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
	className = strings.ToUpper(strings.TrimSpace(className))
	methodName = strings.ToUpper(strings.TrimSpace(methodName))

	if className == utilClass {
		if methodName == "GET_SYSTEM_INFO" {
			return c.systemInfoResponse()
		}
		return nil, nil, fmt.Errorf("%s.%s is not available over HTTP: classes are authored over ADT", utilClass, methodName)
	}
	if methodName != "" && methodName != "EXECUTE" && methodName != "ZIF_SAPFEVER_TOOL~EXECUTE" {
		e := c.newErr(CodeBadRequest)
		e.Detail = fmt.Sprintf("class tools over HTTP always run ZIF_SAPFEVER_TOOL~EXECUTE, not %s", methodName)
		return nil, nil, e
	}
	resp, err := c.run(&target{Kind: "class", Name: className}, params, debug)
	if err != nil {
		return nil, nil, err
	}
	return resp, resp.Messages, nil
}

func (c *Conn) systemInfoResponse() (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
	hs, e := c.ensure()
	if e != nil {
		return nil, nil, e
	}
	raw, err := json.Marshal(map[string]string{
		"system_id": hs.SID, "client": hs.Client, "abap_release": hs.ABAPRelease, "current_user": hs.SAPUser,
	})
	if err != nil {
		return nil, nil, err
	}
	return &sap.ZBAPIResponse{Structured: &sap.ZBAPIStructuredResponse{Status: "success", Data: raw, RawData: map[string]string{}}}, nil, nil
}

// run is the execute path: handshake, client-side gates, send, convert.
func (c *Conn) run(tgt *target, params []sap.Parameter, debug bool) (*sap.ZBAPIResponse, error) {
	hs, e := c.ensure()
	if e != nil {
		return nil, e
	}
	name := tgt.Name
	tool := toolFromName(name)
	if ge := c.gate(hs, tool, name, tgt); ge != nil {
		return nil, ge
	}

	req := request{Op: opExecute, ProtocolVersion: MaxProtocol, Debug: debug, Target: tgt, Params: make([]param, 0, len(params))}
	for _, p := range params {
		req.Params = append(req.Params, param{Name: p.Name, Value: p.Value})
	}
	payload, err := json.Marshal(req)
	if err != nil {
		be := c.newErr(CodeBadRequest)
		be.Detail = "cannot encode the request"
		be.Cause = err
		return nil, be
	}
	if kb := (len(payload) + 1023) / 1024; kb > hs.Limits.MaxRequestKB {
		te := c.newErr(CodeRequestTooLarge)
		te.Tool, te.SizeKB, te.MaxKB = tool, kb, hs.Limits.MaxRequestKB
		return nil, te
	}

	c.hsMu.Lock()
	path := c.path
	c.hsMu.Unlock()
	env, ex := c.exchange(path, payload, c.cfg.RequestTimeout, tool, hs.Limits.MaxResponseKB, targetLabel(tgt))
	if ex != nil {
		fillTarget(ex, name, tool, opExecute)
		return nil, ex
	}
	return toZBAPI(env, opExecute, tgt, debug), nil
}

// targetLabel is the op and target of an execute request, for the debug line
// and the client-side command label. A class always runs
// ZIF_SAPFEVER_TOOL~EXECUTE on the service.
func targetLabel(tgt *target) string {
	if tgt == nil {
		return "op=execute"
	}
	if tgt.Kind == "class" {
		return fmt.Sprintf("op=execute class=%s method=ZIF_SAPFEVER_TOOL~EXECUTE", tgt.Name)
	}
	return fmt.Sprintf("op=execute %s=%s subroutine=%s", tgt.Kind, tgt.Name, tgt.Subroutine)
}

func fillTarget(e *Error, name, tool, op string) {
	if e.Name == "" {
		e.Name = name
	}
	if e.Tool == "" {
		e.Tool = tool
	}
	if e.Operation == "" {
		e.Operation = op
	}
	if e.Code == CodeResponseTooLarge && e.MaxKB == 0 {
		e.MaxKB = defaultMaxResponseKB
	}
}

// gate runs the checks that need no request: the capability for the target
// kind (R-5) and, for classes, the name prefix (R-7). Which kinds a backend
// runs is the backend's call, not tied to the system type.
func (c *Conn) gate(hs *Handshake, tool, name string, tgt *target) *Error {
	mk := func(code string) *Error {
		e := c.newErr(code)
		e.Tool, e.Name, e.Operation = tool, name, opExecute
		return e
	}
	// A program tool on an HTTP system is the wrong transport, a local
	// check. A class tool that the backend says it cannot run is an old backend:
	// CAPABILITY_UNAVAILABLE.
	if tgt.Kind == "program" && !hs.Capabilities.ExecuteProgram {
		e := mk(CodeToolWrongTransport)
		e.Kind = tgt.Kind
		return e
	}
	if tgt.Kind == "class" && !hs.Capabilities.ExecuteClass {
		e := mk(CodeCapabilityNA)
		e.Kind = tgt.Kind
		return e
	}
	if tgt.Kind == "class" && !strings.HasPrefix(strings.ToUpper(name), strings.ToUpper(hs.Namespaces.ClassPrefix)) {
		return mk(CodeTargetNotAllowed)
	}
	return nil
}

// toolFromName guesses the tool name from a class name: ZCL_SF_MY_TOOL
// becomes my_tool. The caller may overwrite Error.Tool with the real one.
func toolFromName(name string) string {
	n := strings.ToUpper(name)
	for _, p := range []string{"ZCL_SF_", "ZSF_DT_", "ZSF_DR_", "ZSF_"} {
		if strings.HasPrefix(n, p) {
			return strings.ToLower(n[len(p):])
		}
	}
	return strings.ToLower(name)
}

// toZBAPI converts an envelope to the shape the RFC path returns, so the
// managers need no transport awareness.
func toZBAPI(env *envelope, op string, tgt *target, debug bool) *sap.ZBAPIResponse {
	status := "success"
	if !bool(env.Success) {
		status = "error"
	}
	st := &sap.ZBAPIStructuredResponse{Status: status, RawData: map[string]string{}}
	result := ""
	for _, r := range env.Result {
		if r.Name == "RESULT" {
			result = r.Value
			if json.Valid([]byte(r.Value)) {
				st.Data = json.RawMessage(r.Value)
			} else {
				b, _ := json.Marshal(r.Value)
				st.Data = b
			}
			continue
		}
		st.RawData[r.Name] = r.Value
	}
	// The service sends no command name: this one is the client's own label,
	// and says so (it must not look like an answer from SAP).
	cmd := op
	if tgt != nil {
		cmd = tgt.Name
		if tgt.Subroutine != "" {
			cmd += ":" + tgt.Subroutine
		} else if tgt.Kind == "class" {
			cmd += "->ZIF_SAPFEVER_TOOL~EXECUTE"
		}
	}
	cmd += " (client-side label; HTTP op " + op + ")"
	processing := "not reported by the service"
	if env.ProcessingMS > 0 {
		processing = fmt.Sprintf("%dms (reported by the service)", int(env.ProcessingMS))
	}
	st.DebugInfo = sap.ZBAPIDebugInfo{CommandCalled: cmd, ParamCount: len(env.Result), ResultType: "http", ProcessingTime: processing}

	resp := &sap.ZBAPIResponse{Structured: st, Decompressed: result, DebugMode: debug, ProcessingTime: st.DebugInfo.ProcessingTime}
	for _, m := range env.Messages {
		resp.Messages = append(resp.Messages, sap.ZBAPIMessage{Type: strings.ToUpper(m.Type), ID: m.ID, Number: m.Number, Message: m.Text})
	}
	return resp
}

// ErrNotSupported marks calls the HTTP service has no equivalent for.
var ErrNotSupported = errors.New("not available over HTTP")

// reasonSuffix adds the classified reason or status of a failure for the debug
// line (never a body or a credential).
func reasonSuffix(e *Error) string {
	switch {
	case e.Reason != "":
		return " (" + e.Reason + ")"
	case e.Status != 0:
		return fmt.Sprintf(" (HTTP %d)", e.Status)
	}
	return ""
}

// editionName is the system type as the user reads it.
func editionName(systemType string) string {
	if systemType == SystemPublic {
		return "Public Edition"
	}
	return "on-prem"
}

func toolClassesSummary(hs *Handshake) string {
	if !hs.ToolClassesKnown {
		return "tool_classes not listed"
	}
	s := fmt.Sprintf("%d tool_classes listed", len(hs.ToolClasses))
	if hs.ToolClassesTruncated {
		s += " (truncated)"
	}
	return s
}

// Edition is "Public Edition" or "on-prem" once the handshake is done, ""
// before it. It sends nothing.
func (c *Conn) Edition() string {
	c.hsMu.Lock()
	defer c.hsMu.Unlock()
	if c.hs == nil {
		return ""
	}
	return editionName(c.effectiveType(c.hs))
}
