// SPDX-License-Identifier: Apache-2.0

package httpconn

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// Wire types for the SAPFEVER HTTP service. The contract is
// docs/backend.md.

// Protocol versions this client understands. A backend
// reporting a lower number is too old, a higher one means this client is.
const (
	MinProtocol = 1
	MaxProtocol = 1
)

// Operation names: the service has only these two.
// Class authoring (create, update, validate) runs over ADT, not over this protocol.
const (
	opHandshake = "handshake"
	opExecute   = "execute"
)

// System types reported by the handshake.
const (
	SystemOnPrem = "onprem"
	SystemPublic = "public"
)

// flexBool accepts true/false, "true", "X", "x" and "1". Public handlers built
// on the ABAP JSON serialiser may render ABAP booleans in either form.
type flexBool bool

func (b *flexBool) UnmarshalJSON(data []byte) error {
	s := strings.Trim(strings.TrimSpace(string(data)), `"`)
	switch strings.ToLower(s) {
	case "true", "x", "1":
		*b = true
	default:
		*b = false
	}
	return nil
}

// flexInt accepts a JSON number or a numeric string.
type flexInt int

func (n *flexInt) UnmarshalJSON(data []byte) error {
	s := strings.Trim(strings.TrimSpace(string(data)), `"`)
	if s == "" || s == "null" {
		*n = 0
		return nil
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		f, ferr := strconv.ParseFloat(s, 64)
		if ferr != nil {
			return err
		}
		v = int(f)
	}
	*n = flexInt(v)
	return nil
}

type clientInfo struct {
	Name            string `json:"name"`
	Version         string `json:"version"`
	ProtocolVersion int    `json:"protocol_version"`
}

type handshakeRequest struct {
	Op              string     `json:"op"`
	ProtocolVersion int        `json:"protocol_version"`
	Client          clientInfo `json:"client"`
}

type target struct {
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Subroutine string `json:"subroutine,omitempty"`
}

type param struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type request struct {
	Op              string  `json:"op"`
	ProtocolVersion int     `json:"protocol_version"`
	Debug           bool    `json:"debug"`
	Target          *target `json:"target,omitempty"`
	Params          []param `json:"params"`
}

type row struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type message struct {
	Type   string `json:"type"`
	Text   string `json:"text"`
	ID     string `json:"id"`
	Number string `json:"number"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// envelope is the response shape of every answer from our handler. Go's
// encoding/json matches keys case-insensitively, so UPPER-case keys (Public,
// the ABAP JSON serialiser) decode the same as lower-case ones.
type envelope struct {
	Success         flexBool        `json:"success"`
	ProtocolVersion *flexInt        `json:"protocol_version"`
	RequestID       string          `json:"request_id"`
	Result          []row           `json:"result"`
	Messages        []message       `json:"messages"`
	Data            json.RawMessage `json:"data"`
	Error           *errorBody      `json:"error"`
	ProcessingMS    flexInt         `json:"processing_ms"`
}

// parseEnvelope decodes body. ok is false when the body is not a JSON object
// or carries no protocol_version, i.e. it did not come from our handler.
func parseEnvelope(body []byte) (env *envelope, ok bool) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, false
	}
	var e envelope
	if err := json.Unmarshal(trimmed, &e); err != nil {
		return nil, false
	}
	if e.ProtocolVersion == nil {
		return nil, false
	}
	return &e, true
}

// Handshake is the decoded handshake data.
type Handshake struct {
	ProtocolVersion int
	BackendVersion  string
	SystemType      string
	SID             string
	Client          string
	SAPUser         string
	ABAPRelease     string
	TenantID        string
	TenantHost      string
	CreateVia       string // "adt": classes are authored over ADT
	// ToolClasses is the optional list of deployed tool classes (ZCL_SF_* that
	// implement the interface). ToolClassesKnown is false when the handler did
	// not send it or sent null: that means "cannot tell", never "none deployed".
	ToolClasses          []string
	ToolClassesKnown     bool
	ToolClassesTruncated bool
	Capabilities         Capabilities
	Limits               Limits
	Namespaces           Namespaces
}

// Capabilities says what the backend runs. execute_program is false on every
// backend of this release: FORM programs are RFC-only.
type Capabilities struct {
	ExecuteProgram      bool
	ExecuteClass        bool
	Delete              bool
	CreateBlockedReason string
}

// Limits are the handler's size limits in KB.
type Limits struct {
	MaxRequestKB  int
	MaxResponseKB int
}

// Namespaces is the name prefix the backend accepts for execute.
type Namespaces struct {
	ClassPrefix string
}

type handshakeWire struct {
	ProtocolVersion  flexInt   `json:"protocol_version"`
	BackendVersion   string    `json:"backend_version"`
	SystemType       string    `json:"system_type"`
	SID              string    `json:"sid"`
	Client           string    `json:"client"`
	SAPUser          string    `json:"sap_user"`
	ABAPRelease      string    `json:"abap_release"`
	TenantID         string    `json:"tenant_id"`
	TenantHost       string    `json:"tenant_host"`
	CreateVia        string    `json:"create_via"`
	ToolClasses      *[]string `json:"tool_classes"`
	ToolClassesTrunc flexBool  `json:"tool_classes_truncated"`
	Capabilities     struct {
		ExecuteProgram      flexBool `json:"execute_program"`
		ExecuteClass        flexBool `json:"execute_class"`
		Delete              flexBool `json:"delete"`
		CreateVia           string   `json:"create_via"` // the handler nests it here
		CreateBlockedReason string   `json:"create_blocked_reason"`
	} `json:"capabilities"`
	Limits struct {
		MaxRequestKB  flexInt `json:"max_request_kb"`
		MaxResponseKB flexInt `json:"max_response_kb"`
	} `json:"limits"`
	Namespaces struct {
		ClassPrefix string `json:"class_prefix"`
	} `json:"namespaces"`
}

func (w handshakeWire) toHandshake() *Handshake {
	h := &Handshake{
		ProtocolVersion: int(w.ProtocolVersion),
		BackendVersion:  w.BackendVersion,
		SystemType:      strings.ToLower(strings.TrimSpace(w.SystemType)),
		SID:             strings.ToUpper(strings.TrimSpace(w.SID)),
		Client:          strings.TrimSpace(w.Client),
		SAPUser:         w.SAPUser,
		ABAPRelease:     w.ABAPRelease,
		TenantID:        w.TenantID,
		TenantHost:      w.TenantHost,
		CreateVia:       strings.ToLower(strings.TrimSpace(w.CreateVia)),
	}
	if w.ToolClasses != nil {
		h.ToolClassesKnown = true
		for _, c := range *w.ToolClasses {
			h.ToolClasses = append(h.ToolClasses, strings.ToUpper(strings.TrimSpace(c)))
		}
		h.ToolClassesTruncated = bool(w.ToolClassesTrunc)
	}
	if h.CreateVia == "" { // the implemented handler puts create_via inside capabilities
		h.CreateVia = strings.ToLower(strings.TrimSpace(w.Capabilities.CreateVia))
	}
	h.Capabilities = Capabilities{
		ExecuteProgram:      bool(w.Capabilities.ExecuteProgram),
		ExecuteClass:        bool(w.Capabilities.ExecuteClass),
		Delete:              bool(w.Capabilities.Delete),
		CreateBlockedReason: w.Capabilities.CreateBlockedReason,
	}
	h.Limits = Limits{MaxRequestKB: int(w.Limits.MaxRequestKB), MaxResponseKB: int(w.Limits.MaxResponseKB)}
	h.Namespaces = Namespaces{ClassPrefix: w.Namespaces.ClassPrefix}
	return h
}

// ClassDeployed answers "is this tool class deployed on the system?" from the
// handshake list. There is one list, tool_classes, and it includes resource
// classes: the client tells a tool from a resource by its record. known is false when the list is absent or null, or when it
// was cut off and the class is not in it: the caller must not read that as "not
// deployed" (tool import then says it could not check).
func (h *Handshake) ClassDeployed(name string) (deployed, known bool) {
	if !h.ToolClassesKnown {
		return false, false
	}
	name = strings.ToUpper(strings.TrimSpace(name))
	for _, c := range h.ToolClasses {
		if c == name {
			return true, true
		}
	}
	return false, !h.ToolClassesTruncated
}
