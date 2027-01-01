// SPDX-License-Identifier: Apache-2.0

package httpconn

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
)

// Error codes. These are the `--json` codes of and the
// client-side classification of the wire contract
const (
	CodeAuthFailed         = "AUTH_FAILED"
	CodeAuthForbidden      = "AUTH_FORBIDDEN"
	CodeAuthRedirect       = "AUTH_REDIRECT"
	CodeServiceNotFound    = "HTTP_SERVICE_NOT_FOUND"
	CodeBackendTooOld      = "BACKEND_TOO_OLD"
	CodeClientTooOld       = "CLIENT_TOO_OLD"
	CodeTargetNotAllowed   = "TARGET_NOT_ALLOWED"
	CodeToolNotDeployed    = "TOOL_NOT_DEPLOYED"
	CodePublicManualDeploy = "PUBLIC_MANUAL_DEPLOY"
	CodeCapabilityNA       = "CAPABILITY_UNAVAILABLE"
	CodeRequestTooLarge    = "REQUEST_TOO_LARGE"
	CodeResponseTooLarge   = "RESPONSE_TOO_LARGE"
	CodeUnreachable        = "HTTP_UNREACHABLE"
	CodeTimeout            = "HTTP_TIMEOUT"
	CodeBadRequest         = "HTTP_BAD_REQUEST"
	CodeBackendError       = "HTTP_BACKEND_ERROR"

	// Class authoring over ADT.
	CodeAuthoringUnavailable = "AUTHORING_UNAVAILABLE"
	CodeClassExists          = "CLASS_EXISTS"
	CodeClassNotFound        = "CLASS_NOT_FOUND"
	CodeActivationFailed     = "ACTIVATION_FAILED"
	CodeClassLocked          = "CLASS_LOCKED"
	CodeClassSourceInvalid   = "CLASS_SOURCE_INVALID"

	// .
	CodeToolWrongTransport  = "TOOL_WRONG_TRANSPORT"
	CodeNotDeveloper        = "NOT_DEVELOPER"
	CodeToolNameClash       = "TOOL_NAME_CLASH"
	CodePackageNotSupported = "PACKAGE_NOT_SUPPORTED"
	CodeSystemTypeMismatch  = "SYSTEM_TYPE_MISMATCH"

	// .
	CodeClassNotAuthoredOverRFC = "CLASS_NOT_AUTHORED_OVER_RFC"

	// a tool and a resource may not share a class.
	CodeClassNameClash = "CLASS_NAME_CLASH"

	// store publish of a class needs an explicit --system
	// (the same string as the store server's 422).
	CodePublishClassNeedsSystem = "PUBLISH_CLASS_NEEDS_SYSTEM"

	// a class item needs a complete class
	// file (the same string as the store server's 422).
	CodePublishNotAClassFile = "PUBLISH_NOT_A_CLASS_FILE"

	// A tool or resource call that SAP answered with an error (E, A or X
	// messages, or an error answer).
	CodeToolExecutionFailed = "TOOL_EXECUTION_FAILED"
)

// Finding is one compiler message of a class activation.
type Finding struct {
	Severity string // E, W or I
	Line     int
	Column   int
	Text     string
}

// Reasons for CodeUnreachable.
const (
	ReasonNameNotFound = "name not found"
	ReasonRefused      = "connection refused"
	ReasonTLS          = "TLS certificate not trusted"
	ReasonNetwork      = "network unreachable"
)

// PublicGuideLink is the link in the Public Edition messages. It is a stand-in
// (the website) until the Public Edition guide has its own address.
const PublicGuideLink = "https://github.com/sapfever/sapf-cli-mcp/blob/main/docs/backend.md"

// Error is a classified failure of the HTTP service. Error() returns the user
// text WITHOUT the "Error: " prefix: cobra, and the mcp-server's fatal path,
// add it. The text of each code is pinned in
type Error struct {
	Code      string
	Status    int    // HTTP status, 0 if none
	Detail    string // server text or technical detail, never a secret
	RequestID string
	Cause     error

	// Context filled in by the connection.
	System      string // config key, the <ID> of the messages
	BaseURL     string
	Version     string // sapf-cli / sapf-mcp-server version
	QueryParams map[string]string
	Public      bool // the host is a *.s4hana.cloud.sap host

	// Per-error fields.
	Tool            string
	Name            string // program or class name
	Operation       string // create, update, delete, validate, execute
	Reason          string
	Kind            string // program or class
	SizeKB, MaxKB   int
	Seconds         int
	Host            string
	BackendProtocol int
	NotSAPFEVER     bool // a 2xx that is not one of our responses
	DialogHint      bool // the dump looks like dialog or list output

	// Class authoring.
	Findings      []Finding // activation errors, in order
	Declared      string    // class name declared in the source (CLASS_SOURCE_INVALID)
	LockedBy      string    // user holding the lock, if SAP says
	CleanupFailed bool      // a half-created class could not be removed again
	Hint          string    // one extra line before the state line (ACTIVATION_FAILED)
	NotStored     bool      // the save was refused: nothing was written (ACTIVATION_FAILED)

	User         string // the config user (NOT_DEVELOPER)
	Package      string // the refused package (PACKAGE_NOT_SUPPORTED)
	Object       string // "tool" or "resource": the object of the message; empty means tool
	ExistingKind string // "program (RFC)", "class (on-prem HTTP)" or "class (Public Edition)" (TOOL_NAME_CLASH)
	ExistingType string // "tool" or "resource": the type of the record that holds the name or class; empty for a same-type clash
	Other        string // name of the record that holds the class (CLASS_NAME_CLASH)
	NoDeleteHint bool   // the existing record is a Public class, which cannot be deleted
}

func (e *Error) Error() string { return e.Message() }

// Unwrap exposes the underlying network error, if any.
func (e *Error) Unwrap() error { return e.Cause }

// FirstLine is the `--json` message.
func (e *Error) FirstLine() string {
	m := e.Message()
	if i := strings.IndexByte(m, '\n'); i >= 0 {
		return m[:i]
	}
	return m
}

// JSON renders the `--json` form of .
func (e *Error) JSON() []byte {
	body := struct {
		Error struct {
			Code    string `json:"code"`
			System  string `json:"system"`
			Message string `json:"message"`
		} `json:"error"`
	}{}
	body.Error.Code = e.Code
	body.Error.System = e.System
	body.Error.Message = e.FirstLine()
	b, _ := json.Marshal(body)
	return b
}

// AsError returns the *Error in err's chain, if any.
func AsError(err error) (*Error, bool) {
	var he *Error
	if errors.As(err, &he) {
		return he, true
	}
	return nil, false
}

// QueryParamFlags expands the entry's query_params into the install command's
// ` --query-param k=v` arguments, sorted, or the empty string.
func QueryParamFlags(q map[string]string) string {
	if len(q) == 0 {
		return ""
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(" --query-param ")
		b.WriteString(k)
		b.WriteString("=")
		b.WriteString(q[k])
	}
	return b.String()
}

// NewSystemError returns an Error for a check made without a connection (an
// RFC system, or a refusal before any request). system is the config key shown
// as <ID>; public marks a *.s4hana.cloud.sap host.
func NewSystemError(code, system string, public bool) *Error {
	return &Error{Code: code, System: system, Public: public}
}
