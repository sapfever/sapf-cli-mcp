// SPDX-License-Identifier: Apache-2.0

package managers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/sapfever/sapf-cli-mcp/internal/sap"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/classauthor"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
)

// The real sapManager must run unchanged over the HTTP service (handshake and
// execute). Class authoring goes over ADT and is tested with the authoring
// component, not here.

type httpMock struct {
	mu   sync.Mutex
	ops  []string
	body map[string]string
	srv  *httptest.Server
}

func newHTTPMock(t *testing.T, systemType string) *httpMock {
	t.Helper()
	m := &httpMock{body: map[string]string{}}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		op := "?"
		if i := strings.Index(string(b), `"op":"`); i >= 0 {
			rest := string(b)[i+6:]
			op = rest[:strings.Index(rest, `"`)]
		}
		m.mu.Lock()
		m.ops = append(m.ops, op)
		m.body[op] = string(b)
		m.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch op {
		case "handshake":
			reason := "null"
			if systemType == "public" {
				reason = `"COMM_USER_NO_S_DEVELOP"`
			}
			io.WriteString(w, `{"success":true,"protocol_version":1,"data":{"protocol_version":1,"backend_version":"1.0.0","system_type":"`+systemType+`","sid":"DEV","client":"801","sap_user":"TESTER","abap_release":"754","create_via":"adt","capabilities":{"execute_class":true,"execute_program":false,"delete":false,"create_blocked_reason":`+reason+`},"limits":{"max_request_kb":2000,"max_response_kb":15360},"namespaces":{"class_prefix":"ZCL_SF_"}}}`)
		default:
			io.WriteString(w, `{"success":true,"protocol_version":1,"result":[{"name":"RESULT","value":"{\"rows\":3}"}],"messages":[{"type":"S","text":"ok"}]}`)
		}
	}))
	t.Cleanup(m.srv.Close)
	return m
}

func (m *httpMock) cfg() httpconn.Config {
	return httpconn.Config{Name: "PUB", SystemID: "DEV", BaseURL: m.srv.URL, User: "tester", Pass: "pw", ClientVersion: "t"}
}

func TestSAPManagerOverHTTP(t *testing.T) {
	m := newHTTPMock(t, "onprem")
	sm, conn, info, err := CreateSAPManagerAndHTTPConnection(m.cfg(), classauthor.Options{}, false)
	if err != nil {
		t.Fatalf("CreateSAPManagerAndHTTPConnection: %v", err)
	}
	defer conn.Close()

	// Identity and infrastructure come from the handshake alone.
	if info.SystemInfo.SystemID != "DEV" || info.SystemInfo.Client != "801" || info.Constraints.MaxInputKB != 2000 {
		t.Errorf("infra %+v", info)
	}
	if info.MethodStatus.CreateProgramStatus != "success" || info.MethodStatus.ValidateProgramStatus != "success" {
		t.Errorf("method status %+v", info.MethodStatus)
	}
	if sm.GetSystemID() != "DEV" || sm.GetFullSystemID() != "DEV" {
		t.Errorf("ids %s %s", sm.GetSystemID(), sm.GetFullSystemID())
	}
	sysInfo, err := sm.GetSystemInfo("DEV")
	if err != nil || sysInfo["system_id"] != "DEV" || sysInfo["client"] != "801" {
		t.Errorf("system info %v %v", sysInfo, err)
	}
	if err := sm.TestConnection("DEV"); err != nil {
		t.Errorf("TestConnection: %v", err)
	}
	if !sm.IsCreateProgramAvailable() || !sm.IsUpdateProgramAvailable() {
		t.Error("the authoring route is ADT, so create and update must be reported available")
	}

	// execute a class tool through the manager
	resp, err := sm.ExecuteClass("DEV", "ZCL_SF_X", "EXECUTE", []sap.Parameter{{Name: "a", Value: "1"}})
	if err != nil || string(resp.Structured.Data) != `{"rows":3}` || len(resp.Messages) != 1 {
		t.Fatalf("execute: %v %+v", err, resp)
	}
	if !strings.Contains(m.body["execute"], `"kind":"class"`) || !strings.Contains(m.body["execute"], `"name":"ZCL_SF_X"`) {
		t.Errorf("request %s", m.body["execute"])
	}
	// Programs are RFC-only: the manager gets the typed refusal, nothing is sent.
	if _, err := sm.ExecuteProgram("DEV", "ZSF_DT_X", "EXECUTE", nil); err == nil {
		t.Error("a program tool must be refused over HTTP")
	} else if he, ok := httpconn.AsError(err); !ok || he.Code != httpconn.CodeToolWrongTransport {
		t.Errorf("want TOOL_WRONG_TRANSPORT, got %v", err)
	}
}

// A typed HTTP error from the connection reaches the caller unwrapped, so the
// pinned first line is kept. The manager's three authoring entry
// points and execute all pass it through.
func TestUserFacingErrorsPassThroughUnwrapped(t *testing.T) {
	m := newHTTPMock(t, "onprem")
	real, err := httpconn.New(m.cfg())
	if err != nil {
		t.Fatal(err)
	}
	defer real.Close()
	sm := NewSAPManager(failingAuthoring{real})

	// The program-shaped source passes the manager's local REPORT check, so each
	// call reaches the connection; the class branch arrives with the authoring component.
	src := "REPORT zcl_sf_new.\n"
	wantNamePrefix := "'ZCL_SF_NEW' cannot run over HTTP on system 'PUB'"
	for name, call := range map[string]func() error{
		"create":   func() error { _, e := sm.CreateABAP(src, "PROG", "ZCL_SF_NEW", false); return e },
		"update":   func() error { _, e := sm.UpdateABAP(src, "PROG", "ZCL_SF_NEW", false); return e },
		"validate": func() error { _, e := sm.ValidateABAP(src, "PROG", "ZCL_SF_NEW", false); return e },
	} {
		err := call()
		he, ok := httpconn.AsError(err)
		if !ok || he.Code != httpconn.CodeTargetNotAllowed {
			t.Errorf("%s: want the typed TARGET_NOT_ALLOWED error, got %v", name, err)
			continue
		}
		if !strings.HasPrefix(err.Error(), wantNamePrefix) {
			t.Errorf("%s: message was reworded: %s", name, err.Error())
		}
	}
	// execute passes through too (real connection, name outside the prefix)
	_, err = sm.ExecuteClass("DEV", "ZCL_CUSTOM", "EXECUTE", nil)
	if he, ok := httpconn.AsError(err); !ok || he.Code != httpconn.CodeTargetNotAllowed {
		t.Errorf("execute: %v", err)
	}
	if m.body["execute"] != "" {
		t.Error("a name outside ZCL_SF_* must never be sent")
	}
}

// failingAuthoring answers the util's lifecycle methods with a typed error, as
// the ADT authoring component will, and delegates everything else.
type failingAuthoring struct{ *httpconn.Conn }

func (f failingAuthoring) ExecuteABAPClassMethod(class, method string, params []sap.Parameter, debug bool) (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
	if strings.EqualFold(class, utilClassName) && strings.HasPrefix(strings.ToUpper(method), "INTERNAL_") {
		return nil, nil, &httpconn.Error{Code: httpconn.CodeTargetNotAllowed, System: "PUB", Name: "ZCL_SF_NEW"}
	}
	return f.Conn.ExecuteABAPClassMethod(class, method, params, debug)
}

const utilClassName = "ZCL_SAPFEVER_MCP_UTIL"

func TestHandshakeFailureIsTyped(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(404)
		io.WriteString(w, "<html>Not Found</html>")
	}))
	defer srv.Close()
	_, _, _, err := CreateSAPManagerAndHTTPConnection(httpconn.Config{Name: "PUB", BaseURL: srv.URL, User: "u", ClientVersion: "t"}, classauthor.Options{}, false)
	he, ok := httpconn.AsError(err)
	if !ok || he.Code != httpconn.CodeServiceNotFound {
		t.Fatalf("want HTTP_SERVICE_NOT_FOUND, got %v", err)
	}
	if !strings.HasPrefix(err.Error(), "system 'PUB' has no SAPFEVER HTTP service at ") {
		t.Errorf("message was reworded: %s", err.Error())
	}
}

// stubAuthor is a connection that also authors classes, with canned answers.
type stubAuthor struct {
	*httpconn.Conn
	calls  []string
	create func() (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error)
	update func() (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error)
	check  func() (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error)
}

func (s *stubAuthor) CreateClass(name, source string, debug bool) (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
	s.calls = append(s.calls, "create "+name)
	return s.create()
}
func (s *stubAuthor) UpdateClass(name, source string, debug bool) (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
	s.calls = append(s.calls, "update "+name)
	return s.update()
}
func (s *stubAuthor) ValidateClass(name, source string, debug bool) (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
	s.calls = append(s.calls, "validate "+name)
	return s.check()
}

func okAnswer(msgs ...sap.ZBAPIMessage) func() (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
	return func() (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
		return &sap.ZBAPIResponse{Structured: &sap.ZBAPIStructuredResponse{Status: "success", RawData: map[string]string{}}, Messages: msgs}, msgs, nil
	}
}

// CLAS goes to the author, not to the util: create and update succeed from the
// answer, validate turns an E message into an invalid result, a typed error
// passes through unwrapped, and a program is not touched by any of this.
func TestClassToolsAreAuthoredNotSentToTheUtil(t *testing.T) {
	m := newHTTPMock(t, "onprem")
	real, err := httpconn.New(m.cfg())
	if err != nil {
		t.Fatal(err)
	}
	defer real.Close()
	stub := &stubAuthor{Conn: real}
	stub.create = okAnswer(sap.ZBAPIMessage{Type: "S", Message: "created"})
	stub.update = okAnswer(sap.ZBAPIMessage{Type: "S", Message: "updated"})
	stub.check = okAnswer(sap.ZBAPIMessage{Type: "W", Message: "line 3: careful"})
	sm := NewSAPManager(stub)

	r, err := sm.CreateABAP("CLASS zcl_sf_x DEFINITION.", "CLAS", "ZCL_SF_X", false)
	if err != nil || !r.Success {
		t.Fatalf("create: %v %+v", err, r)
	}
	r, err = sm.UpdateABAP("CLASS zcl_sf_x DEFINITION.", "clas", "ZCL_SF_X", false)
	if err != nil || !r.Success {
		t.Fatalf("update: %v %+v", err, r)
	}
	v, err := sm.ValidateABAP("CLASS zcl_sf_x DEFINITION.", "CLAS", "ZCL_SF_X", false)
	if err != nil || !v.Valid || v.Summary.WarningCount != 1 {
		t.Fatalf("validate: %v %+v", err, v)
	}
	if strings.Join(stub.calls, ",") != "create ZCL_SF_X,update ZCL_SF_X,validate ZCL_SF_X" {
		t.Errorf("calls %v", stub.calls)
	}
	if m.body["create"] != "" || m.body["update"] != "" || m.body["validate"] != "" {
		t.Error("nothing may be sent to the HTTP service")
	}

	// an error message makes the validation invalid
	stub.check = func() (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
		msgs := []sap.ZBAPIMessage{{Type: "E", Message: "line 8: boom", Row: 8}}
		return &sap.ZBAPIResponse{Structured: &sap.ZBAPIStructuredResponse{Status: "error", RawData: map[string]string{}}, Messages: msgs}, msgs, nil
	}
	v, err = sm.ValidateABAP("CLASS zcl_sf_x DEFINITION.", "CLAS", "ZCL_SF_X", false)
	if err != nil || v.Valid || v.Summary.ErrorCount != 1 || !strings.Contains(v.Issues[0].Message, "line 8: boom") {
		t.Fatalf("invalid validation: %v %+v", err, v)
	}

	// a failed deployment answer is a failed result, not a Go error
	stub.create = func() (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
		msgs := []sap.ZBAPIMessage{{Type: "E", Message: "line 8: boom"}}
		return &sap.ZBAPIResponse{Structured: &sap.ZBAPIStructuredResponse{Status: "error", RawData: map[string]string{}}, Messages: msgs}, msgs, nil
	}
	r, err = sm.CreateABAP("CLASS zcl_sf_x DEFINITION.", "CLAS", "ZCL_SF_X", false)
	if err != nil || r.Success {
		t.Fatalf("a failed deploy must not be a success: %v %+v", err, r)
	}

	// a typed error passes through unwrapped
	typed := &httpconn.Error{Code: httpconn.CodeClassExists, System: "PUB", Name: "ZCL_SF_X", Tool: "x"}
	stub.create = func() (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) { return nil, nil, typed }
	_, err = sm.CreateABAP("CLASS zcl_sf_x DEFINITION.", "CLAS", "ZCL_SF_X", false)
	if err != typed {
		t.Errorf("the typed error must pass through unchanged, got %v", err)
	}
	// an untyped error becomes a failed deployment with context
	stub.update = func() (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) { return nil, nil, io.ErrUnexpectedEOF }
	r, err = sm.UpdateABAP("CLASS zcl_sf_x DEFINITION.", "CLAS", "ZCL_SF_X", false)
	if err != nil || r.Success || !strings.Contains(r.Error, "update class failed") {
		t.Errorf("%v %+v", err, r)
	}
}

// A connection without an author cannot deploy a class.
func TestClassWithoutAnAuthorIsRefused(t *testing.T) {
	m := newHTTPMock(t, "onprem")
	real, err := httpconn.New(m.cfg())
	if err != nil {
		t.Fatal(err)
	}
	defer real.Close()
	sm := NewSAPManager(real)
	for name, call := range map[string]func() error{
		"create": func() error { _, e := sm.CreateABAP("CLASS zcl_sf_x DEFINITION.", "CLAS", "ZCL_SF_X", false); return e },
		"update": func() error { _, e := sm.UpdateABAP("CLASS zcl_sf_x DEFINITION.", "CLAS", "ZCL_SF_X", false); return e },
		"validate": func() error {
			_, e := sm.ValidateABAP("CLASS zcl_sf_x DEFINITION.", "CLAS", "ZCL_SF_X", false)
			return e
		},
	} {
		if he, ok := httpconn.AsError(call()); !ok || he.Code != httpconn.CodeClassNotAuthoredOverRFC {
			t.Errorf("%s without an author: want CLASS_NOT_AUTHORED_OVER_RFC, got %v", name, call())
		}
	}
}
