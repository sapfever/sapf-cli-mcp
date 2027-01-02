// SPDX-License-Identifier: Apache-2.0

package httpconn

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sapfever/sapf-cli-mcp/internal/sap"
)

func wantCode(t *testing.T, err error, code string) *Error {
	t.Helper()
	if err == nil {
		t.Fatalf("want error %s, got nil", code)
	}
	he, ok := AsError(err)
	if !ok {
		t.Fatalf("want *Error %s, got %T: %v", code, err, err)
	}
	if he.Code != code {
		t.Fatalf("want code %s, got %s (%s)", code, he.Code, he.Message())
	}
	return he
}

// ---- URL, headers, first request --------------------------------------

func TestURLIsStableAndComplete(t *testing.T) {
	c, err := New(Config{Name: "X", BaseURL: "https://host.example.com/", User: "u",
		QueryParams: map[string]string{"saml2": "disabled", "sap-client": "801"}, Language: "EN"})
	if err != nil {
		t.Fatal(err)
	}
	got := c.serviceURL("/sap/bc/http/sap/zsapfever_mcp")
	want := "https://host.example.com/sap/bc/http/sap/zsapfever_mcp?saml2=disabled&sap-client=801&sap-language=EN"
	if got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
}

func TestBaseURLNormalising(t *testing.T) {
	for in, want := range map[string]string{
		"https://h.example.com":                "https://h.example.com/p",
		"https://h.example.com/":               "https://h.example.com/p",
		"https://h.example.com/prefix/":        "https://h.example.com/prefix/p",
		"https://h.example.com?saml2=disabled": "https://h.example.com/p?saml2=disabled",
	} {
		c, err := New(Config{Name: "X", BaseURL: in, User: "u"})
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if got := c.serviceURL("/p"); got != want {
			t.Errorf("%s:\n got %s\nwant %s", in, got, want)
		}
	}
	for _, bad := range []string{"", "host.example.com", "ftp://h", "https://"} {
		if _, err := New(Config{Name: "X", BaseURL: bad, User: "u"}); err == nil {
			t.Errorf("base_url %q should be refused", bad)
		}
	}
	if _, err := New(Config{Name: "X", BaseURL: "https://h", User: "u", AuthMethod: "oauth"}); err == nil {
		t.Error("auth_method oauth should be refused")
	}
	if _, err := New(Config{Name: "X", BaseURL: "https://h", User: ""}); err == nil {
		t.Error("an empty user should be refused")
	}
}

func TestIsPublicHost(t *testing.T) {
	for host, want := range map[string]bool{
		"https://my300000-api.s4hana.cloud.sap": true,
		"https://MY300000.S4HANA.CLOUD.SAP:443": true,
		"https://sap.example.com":               false,
		"https://s4hana.cloud.sap.evil.com":     false,
		"https://notcloud.sap":                  false,
	} {
		if got := IsPublicHost(host); got != want {
			t.Errorf("%s: got %v want %v", host, got, want)
		}
	}
}

// the handshake is the first request, headers and body are right.
func TestHandshakeFirstThenExecute(t *testing.T) {
	srv := newTestServer(t, onPrem)
	c := newConn(t, srv, nil)
	resp, _, err := c.ExecuteABAPClassMethod("zcl_sf_my_tool", "execute", []sap.Parameter{{Name: "tableName", Value: "T000"}}, false)
	if err != nil {
		t.Fatal(err)
	}
	reqs := srv.requests()
	if len(reqs) != 2 || reqs[0].Op != "handshake" || reqs[1].Op != "execute" {
		t.Fatalf("want handshake then execute, got %+v", reqs)
	}
	for _, r := range reqs {
		if r.Method != http.MethodPost {
			t.Errorf("method %s", r.Method)
		}
		if r.Path != "/sap/zsapfever_mcp" {
			t.Errorf("path %s", r.Path)
		}
		if r.Query != "saml2=disabled&sap-client=801&sap-language=EN" {
			t.Errorf("query %s", r.Query)
		}
		if !strings.HasPrefix(r.Hdr.Get("Authorization"), "Basic ") {
			t.Errorf("no Basic auth: %q", r.Hdr.Get("Authorization"))
		}
		if r.Hdr.Get("Content-Type") != "application/json; charset=utf-8" || r.Hdr.Get("Accept") != "application/json" {
			t.Errorf("content headers: %v", r.Hdr)
		}
		if r.Hdr.Get("X-SAPF-Request-Id") == "" {
			t.Error("no request id")
		}
	}
	var body struct {
		Op     string `json:"op"`
		Target struct {
			Kind, Name, Subroutine string
		} `json:"target"`
		Params []struct{ Name, Value string } `json:"params"`
		Debug  bool                           `json:"debug"`
	}
	if err := json.Unmarshal([]byte(reqs[1].Body), &body); err != nil {
		t.Fatal(err)
	}
	if body.Target.Kind != "class" || body.Target.Name != "ZCL_SF_MY_TOOL" || body.Target.Subroutine != "" {
		t.Errorf("target %+v", body.Target)
	}
	if len(body.Params) != 1 || body.Params[0].Name != "tableName" || body.Params[0].Value != "T000" {
		t.Errorf("params %+v (names must keep their case)", body.Params)
	}
	if string(resp.Structured.Data) != `{"ok":true}` || resp.Structured.Status != "success" {
		t.Errorf("response %+v data %s", resp.Structured, resp.Structured.Data)
	}
	if got := c.GetSystemID(); got != "DEV" {
		t.Errorf("system id %s", got)
	}
	if c.GetClient() != "801" || c.GetUser() != "TESTER" {
		t.Errorf("identity %s %s", c.GetClient(), c.GetUser())
	}
	if typ, _ := c.SystemType(); typ != SystemOnPrem {
		t.Errorf("type %s", typ)
	}
}

// ---- results, messages, tool failures ---------------------------------

// a tool that reports failure is a normal response, not a Go error.
func TestToolFailureIsAResponse(t *testing.T) {
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		if r.Op == "handshake" {
			writeJSON(w, 200, handshakeEnv(SystemOnPrem, nil))
			return
		}
		writeJSON(w, 200, envJSON(map[string]any{
			"success": false, "protocol_version": 1,
			"result":   []map[string]string{{"name": "RESULT", "value": `{"success":false,"error":"no auth"}`}, {"name": "EXTRA", "value": "x"}},
			"messages": []map[string]string{{"type": "E", "text": "No authorization"}},
		}))
	})
	c := newConn(t, srv, nil)
	resp, msgs, err := c.ExecuteABAPClassMethod("ZCL_SF_X", "EXECUTE", nil, false)
	if err != nil {
		t.Fatalf("a tool failure must not be a Go error: %v", err)
	}
	if resp.Structured.Status != "error" || len(msgs) != 1 || msgs[0].Type != "E" || msgs[0].Message != "No authorization" {
		t.Errorf("resp %+v msgs %+v", resp.Structured, msgs)
	}
	if resp.Structured.RawData["EXTRA"] != "x" || !strings.Contains(string(resp.Structured.Data), "no auth") {
		t.Errorf("rows not split into Data and RawData: %+v", resp.Structured)
	}
}

// RESULT that is not JSON is kept as a JSON string, not dropped.
func TestResultThatIsNotJSON(t *testing.T) {
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		if r.Op == "handshake" {
			writeJSON(w, 200, handshakeEnv(SystemOnPrem, nil))
			return
		}
		writeJSON(w, 200, execEnv([]map[string]string{{"name": "RESULT", "value": "plain text"}}, nil))
	})
	c := newConn(t, srv, nil)
	resp, _, err := c.ExecuteABAPClassMethod("ZCL_SF_X", "EXECUTE", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.Structured.Data) != `"plain text"` {
		t.Errorf("data %s", resp.Structured.Data)
	}
}

// UPPER-case keys, as the ABAP JSON serialiser writes them.
func TestUpperCaseKeys(t *testing.T) {
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		if r.Op == "handshake" {
			up := strings.NewReplacer(`"success"`, `"SUCCESS"`, `"protocol_version"`, `"PROTOCOL_VERSION"`, `"data"`, `"DATA"`,
				`"system_type"`, `"SYSTEM_TYPE"`, `"sid"`, `"SID"`, `"client"`, `"CLIENT"`, `"capabilities"`, `"CAPABILITIES"`,
				`"execute_program"`, `"EXECUTE_PROGRAM"`).Replace(handshakeEnv(SystemOnPrem, nil))
			writeJSON(w, 200, up)
			return
		}
		writeJSON(w, 200, `{"SUCCESS":true,"PROTOCOL_VERSION":1,"RESULT":[{"NAME":"RESULT","VALUE":"{\"a\":1}"}],"MESSAGES":[{"TYPE":"S","TEXT":"done"}]}`)
	})
	c := newConn(t, srv, nil)
	resp, msgs, err := c.ExecuteABAPClassMethod("ZCL_SF_X", "EXECUTE", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.Structured.Data) != `{"a":1}` || len(msgs) != 1 || msgs[0].Message != "done" {
		t.Errorf("upper-case keys not parsed: %s %+v", resp.Structured.Data, msgs)
	}
}

// a 10 KB parameter comes back byte for byte.
func TestLargeParameterRoundTrip(t *testing.T) {
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		if r.Op == "handshake" {
			writeJSON(w, 200, handshakeEnv(SystemOnPrem, nil))
			return
		}
		var in struct {
			Params []struct{ Name, Value string } `json:"params"`
		}
		_ = json.Unmarshal([]byte(r.Body), &in)
		writeJSON(w, 200, execEnv([]map[string]string{{"name": "RESULT", "value": in.Params[0].Value}}, nil))
	})
	c := newConn(t, srv, nil)
	val := strings.Repeat("0123456789abcdef", 640) // 10 KB
	resp, _, err := c.ExecuteABAPClassMethod("ZCL_SF_X", "EXECUTE", []sap.Parameter{{Name: "payload", Value: `"` + val + `"`}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.Structured.Data) != `"`+val+`"` || resp.Decompressed != `"`+val+`"` {
		t.Errorf("value changed on the way (len %d)", len(resp.Structured.Data))
	}
}

// ---- lifecycle ----------------------------------------------------------

// v0.2: the util's lifecycle methods are not HTTP ops, they never reach the server.
func TestUtilLifecycleMethodsAreNotHTTP(t *testing.T) {
	srv := newTestServer(t, onPrem)
	c := newConn(t, srv, nil)
	for _, m := range []string{"INTERNAL_CREATE_PROGRAM", "INTERNAL_UPDATE_PROGRAM", "INTERNAL_VALIDATE_PROGRAM", "OTHER"} {
		_, _, err := c.ExecuteABAPClassMethod("zcl_sapfever_mcp_util", m, []sap.Parameter{{Name: "objectName", Value: "ZCL_SF_NEW"}}, false)
		if err == nil || !strings.Contains(err.Error(), "authored over ADT") {
			t.Errorf("%s: want a not-available error, got %v", m, err)
		}
		if _, ok := AsError(err); ok {
			t.Errorf("%s: this is not a user-facing HTTP error", m)
		}
	}
	for _, op := range []string{"create", "update", "validate"} {
		if srv.count(op) != 0 {
			t.Errorf("%s must never be sent", op)
		}
	}
	if len(srv.requests()) != 0 {
		t.Errorf("not even the handshake is needed: %d requests", len(srv.requests()))
	}
}

func TestGetSystemInfoNeedsNoExtraRequest(t *testing.T) {
	srv := newTestServer(t, onPrem)
	c := newConn(t, srv, nil)
	resp, _, err := c.ExecuteABAPClassMethod("ZCL_SAPFEVER_MCP_UTIL", "GET_SYSTEM_INFO", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, string(resp.Structured.Data), `"system_id":"DEV"`, `"client":"801"`)
	if len(srv.requests()) != 1 {
		t.Errorf("only the handshake expected, got %d requests", len(srv.requests()))
	}
}

func TestValidateSAPDeploymentShape(t *testing.T) {
	srv := newTestServer(t, onPrem)
	c := newConn(t, srv, nil)
	resp, err := c.ExecuteCommand("VALIDATE_SAP_DEPLOYMENT", []sap.Parameter{{Name: "command", Value: "VALIDATE_SAP_DEPLOYMENT"}}, false)
	if err != nil {
		t.Fatal(err)
	}
	var vd sap.ValidationData
	if err := json.Unmarshal(resp.Structured.Data, &vd); err != nil {
		t.Fatal(err)
	}
	if vd.Data.SystemInfo.SystemID != "DEV" || vd.Data.SystemInfo.Client != "801" || vd.Data.OverallStatus != "success" {
		t.Errorf("%+v", vd.Data)
	}
	if vd.Data.Constraints.MaxInputKB != 2000 || vd.Data.Constraints.MaxOutputKB != 15360 || vd.Data.Constraints.PayloadType != "JSON" {
		t.Errorf("constraints %+v", vd.Data.Constraints)
	}
	for _, k := range []string{"UTIL_VALIDATE_PROGRAM_STATUS", "UTIL_CREATE_PROGRAM_STATUS", "UTIL_UPDATE_PROGRAM_STATUS"} {
		if resp.Structured.RawData[k] != "success" {
			t.Errorf("%s = %q", k, resp.Structured.RawData[k])
		}
	}
	if _, err := c.ExecuteCommand("PAGE_DATA", nil, false); err == nil {
		t.Error("other commands are not available over HTTP")
	}
	si, ms, cons, err := c.ValidateSAPDeployment(false)
	if err != nil || si.SystemID != "DEV" || ms.CreateProgramStatus != "success" || cons.MaxOutputKB != 15360 {
		t.Errorf("ValidateSAPDeployment: %+v %+v %+v %v", si, ms, cons, err)
	}
}

// ---- client-side gates (nothing is sent) --------------------------------

// on Public, authoring is refused before any request; only the handshake is sent.
func TestPublicAuthoringRefusedWithoutARequest(t *testing.T) {
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		writeJSON(w, 200, handshakeEnv(SystemPublic, nil))
	})
	c := publicConn(t, srv)
	for _, op := range []string{AuthorCreate, AuthorUpdate, AuthorDelete} {
		he := wantCode(t, c.CheckAuthoring(op, "hello"), CodePublicManualDeploy)
		if he.Tool != "hello" || he.Operation != op {
			t.Errorf("%s: tool %q op %q", op, he.Tool, he.Operation)
		}
	}
	// validate is refused on Public too, with the same code.
	he := wantCode(t, c.CheckAuthoring(AuthorValidate, "hello"), CodePublicManualDeploy)
	if he.Operation != AuthorValidate {
		t.Errorf("operation %q", he.Operation)
	}
	if n := len(srv.requests()); n != 1 {
		t.Errorf("only the handshake may reach the server, got %d requests", n)
	}
	if typ, _ := c.SystemType(); typ != SystemPublic {
		t.Errorf("type %s", typ)
	}
}

// On-prem: authoring is allowed when the backend offers the ADT route; a
// backend that does not is refused; delete is local and always passes.
func TestOnPremAuthoringChecks(t *testing.T) {
	srv := newTestServer(t, onPrem)
	c := newConn(t, srv, nil)
	for _, op := range []string{AuthorCreate, AuthorUpdate, AuthorValidate, AuthorDelete} {
		if err := c.CheckAuthoring(op, "x"); err != nil {
			t.Errorf("%s: %v", op, err)
		}
	}
	noRoute := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		writeJSON(w, 200, handshakeEnv(SystemOnPrem, func(m map[string]any) { m["create_via"] = "none" }))
	})
	c2 := newConn(t, noRoute, nil)
	for _, op := range []string{AuthorCreate, AuthorUpdate, AuthorValidate} {
		wantCode(t, c2.CheckAuthoring(op, "x"), CodeCapabilityNA)
	}
	if err := c2.CheckAuthoring(AuthorDelete, "x"); err != nil {
		t.Errorf("delete is local and must pass: %v", err)
	}
}

// a handshake without create_via means ADT.
func TestCreateViaDefaultsToADT(t *testing.T) {
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		writeJSON(w, 200, handshakeEnv(SystemOnPrem, func(m map[string]any) { delete(m, "create_via") }))
	})
	c := newConn(t, srv, nil)
	hs, err := c.Handshake()
	if err != nil || hs.CreateVia != "adt" {
		t.Fatalf("create_via %q err %v", hs.CreateVia, err)
	}
	if err := c.CheckAuthoring(AuthorCreate, "x"); err != nil {
		t.Error(err)
	}
}

// a class tool runs on Public; a program tool is refused locally.
func TestPublicClassToolRuns(t *testing.T) {
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		if r.Op == "handshake" {
			writeJSON(w, 200, handshakeEnv(SystemPublic, nil))
			return
		}
		writeJSON(w, 200, execEnv([]map[string]string{{"name": "RESULT", "value": `{"hello":"x"}`}}, []map[string]string{{"type": "I", "text": "line"}}))
	})
	c := publicConn(t, srv)
	resp, msgs, err := c.ExecuteABAPClassMethod("zcl_sf_hello", "EXECUTE", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.Structured.Data) != `{"hello":"x"}` || len(msgs) != 1 {
		t.Errorf("%s %+v", resp.Structured.Data, msgs)
	}
	var tgt struct {
		Target struct{ Kind, Name, Method string } `json:"target"`
	}
	for _, r := range srv.requests() {
		if r.Op == "execute" {
			_ = json.Unmarshal([]byte(r.Body), &tgt)
		}
	}
	if tgt.Target.Kind != "class" || tgt.Target.Name != "ZCL_SF_HELLO" || tgt.Target.Method != "" {
		t.Errorf("target %+v", tgt.Target)
	}
	_, _, err = c.ExecuteABAPClassMethod("ZCL_SF_HELLO", "OTHER", nil, false)
	wantCode(t, err, CodeBadRequest)
}

// a program target is refused locally on every system, with no execute request.
func TestProgramTargetsAreRFCOnly(t *testing.T) {
	for name, srv := range map[string]*testServer{
		"on-prem": newTestServer(t, onPrem),
		"public": newTestServer(t, func(w http.ResponseWriter, r *rec) {
			writeJSON(w, 200, handshakeEnv(SystemPublic, nil))
		}),
	} {
		c := newConn(t, srv, nil)
		_, _, err := c.ExecuteABAPProgramSubroutine("ZSF_DT_X", "EXECUTE", nil, false)
		he := wantCode(t, err, CodeToolWrongTransport) //
		if he.Kind != "program" || he.Tool != "x" {
			t.Errorf("%s: kind %q tool %q", name, he.Kind, he.Tool)
		}
		if srv.count("execute") != 0 {
			t.Errorf("%s: nothing may be sent", name)
		}
	}
	// A backend that (in future) runs programs is believed; the server's 501 maps to the same code.
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		if r.Op == "handshake" {
			writeJSON(w, 200, handshakeEnv(SystemOnPrem, func(m map[string]any) {
				m["capabilities"].(map[string]any)["execute_program"] = true
			}))
			return
		}
		writeJSON(w, 501, errEnv("TARGET_KIND_NOT_SUPPORTED", "no programs here"))
	})
	c := newConn(t, srv, nil)
	_, _, err := c.ExecuteABAPProgramSubroutine("ZSF_DT_X", "EXECUTE", nil, false)
	wantCode(t, err, CodeCapabilityNA)
	if srv.count("execute") != 1 {
		t.Error("the request is sent when the handshake allows it")
	}
}

// On-prem runs class tools too (v0.2): same path, same checks as Public.
func TestOnPremRunsClassTools(t *testing.T) {
	srv := newTestServer(t, onPrem)
	c := newConn(t, srv, nil)
	if _, _, err := c.ExecuteABAPClassMethod("ZCL_SF_X", "EXECUTE", nil, false); err != nil {
		t.Fatal(err)
	}
	if srv.count("execute") != 1 {
		t.Error("execute must be sent")
	}
}

// Host override: a *.s4hana.cloud.sap host is Public whatever the handshake says.
func TestHostOverrideBeatsTheHandshake(t *testing.T) {
	srv := newTestServer(t, onPrem) // answers "onprem"
	c := publicConn(t, srv)
	if typ, err := c.SystemType(); err != nil || typ != SystemPublic {
		t.Fatalf("type %q err %v", typ, err)
	}
	wantCode(t, c.CheckAuthoring(AuthorCreate, "x"), CodePublicManualDeploy)
}

// The class prefix is checked before sending, for execute and for authoring.
func TestNamePrefixCheckedLocally(t *testing.T) {
	srv := newTestServer(t, onPrem)
	c := newConn(t, srv, nil)
	_, _, err := c.ExecuteABAPClassMethod("zcl_custom", "EXECUTE", nil, false)
	he := wantCode(t, err, CodeTargetNotAllowed)
	if he.Name != "ZCL_CUSTOM" {
		t.Errorf("name %q", he.Name)
	}
	he = wantCode(t, c.CheckClassName("myclass", "my", AuthorCreate), CodeTargetNotAllowed)
	if he.Name != "MYCLASS" || he.Tool != "my" {
		t.Errorf("%+v", he)
	}
	if err := c.CheckClassName("zcl_sf_ok", "ok", AuthorCreate); err != nil {
		t.Errorf("a ZCL_SF_ name must pass: %v", err)
	}
	if srv.count("execute") != 0 {
		t.Error("nothing may be sent")
	}
}

func TestRequestTooLargeLocally(t *testing.T) {
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		writeJSON(w, 200, handshakeEnv(SystemOnPrem, func(m map[string]any) {
			m["limits"] = map[string]any{"max_request_kb": 1, "max_response_kb": 15360}
		}))
	})
	c := newConn(t, srv, nil)
	_, _, err := c.ExecuteABAPClassMethod("ZCL_SF_X", "EXECUTE", []sap.Parameter{{Name: "p", Value: strings.Repeat("a", 5000)}}, false)
	he := wantCode(t, err, CodeRequestTooLarge)
	if he.SizeKB < 5 || he.MaxKB != 1 {
		t.Errorf("size %d max %d", he.SizeKB, he.MaxKB)
	}
	if len(srv.requests()) != 1 {
		t.Error("only the handshake may be sent")
	}
}

// ---- server and ICF errors ---------------------------------------------

type errCase struct {
	name   string
	status int
	html   bool
	body   string
	hdr    map[string]string
	code   string
}

// how each answer is classified.
func TestErrorClassification(t *testing.T) {
	cases := []errCase{
		{"target not found", 404, false, errEnv("TARGET_NOT_FOUND", "program ZSF_DT_X does not exist"), nil, CodeToolNotDeployed},
		{"target not allowed", 403, false, errEnv("TARGET_NOT_ALLOWED", "outside ZSF_*"), nil, CodeTargetNotAllowed},
		{"not authorised", 403, false, errEnv("NOT_AUTHORISED", "S_DEVELOP"), nil, CodeAuthForbidden},
		{"capability", 501, false, errEnv("CAPABILITY_UNAVAILABLE", "no"), nil, CodeCapabilityNA},
		{"kind not supported", 501, false, errEnv("TARGET_KIND_NOT_SUPPORTED", "no"), nil, CodeCapabilityNA},
		{"bad request", 400, false, errEnv("BAD_REQUEST", "missing op"), nil, CodeBadRequest},
		{"unknown op", 400, false, errEnv("UNKNOWN_OP", "x"), nil, CodeBadRequest},
		{"method not allowed", 405, false, errEnv("METHOD_NOT_ALLOWED", "x"), nil, CodeBadRequest},
		{"request too large", 413, false, errEnv("REQUEST_TOO_LARGE", "x"), nil, CodeRequestTooLarge},
		{"response too large", 422, false, errEnv("RESPONSE_TOO_LARGE", "x"), nil, CodeResponseTooLarge},
		{"internal error", 500, false, errEnv("INTERNAL_ERROR", "boom"), nil, CodeBackendError},
		{"unknown server code", 500, false, errEnv("WHAT_IS_THIS", "x"), nil, CodeBackendError},
		{"no service", 404, true, "<html>Not Found</html>", nil, CodeServiceNotFound},
		{"bad credentials", 401, true, "<html>Unauthorized</html>", map[string]string{"WWW-Authenticate": "Basic realm=SAP"}, CodeAuthFailed},
		{"forbidden at ICF", 403, true, "<html>Forbidden</html>", nil, CodeAuthForbidden},
		{"SAML redirect", 302, true, "", map[string]string{"Location": "https://idp.example.com/saml?x=1"}, CodeAuthRedirect},
		{"dump", 500, true, "<html>ABAP runtime error</html>", nil, CodeBackendError},
		{"login page with 200", 200, true, `<html><form><input type="password"></form> SAMLRequest</html>`, nil, CodeAuthRedirect},
		{"200 but not ours", 200, true, "<html>hello</html>", nil, CodeBackendError},
		{"200 JSON without protocol_version", 200, false, `{"success":true}`, nil, CodeBackendError},
		{"418 odd status", 418, true, "teapot", nil, CodeBackendError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
				if r.Op == "handshake" {
					writeJSON(w, 200, handshakeEnv(SystemOnPrem, nil))
					return
				}
				for k, v := range tc.hdr {
					w.Header().Set(k, v)
				}
				if tc.html {
					writeHTML(w, tc.status, tc.body)
				} else {
					writeJSON(w, tc.status, tc.body)
				}
			})
			c := newConn(t, srv, nil)
			_, _, err := c.ExecuteABAPClassMethod("ZCL_SF_X", "EXECUTE", nil, false)
			he := wantCode(t, err, tc.code)
			if he.System != "PUB" {
				t.Errorf("system %q", he.System)
			}
		})
	}
}

// The same answers on the handshake itself (the first thing a command does).
func TestHandshakeErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		html   bool
		body   string
		hdr    map[string]string
		code   string
	}{
		"no service":      {404, true, "<html>Not Found</html>", nil, CodeServiceNotFound},
		"bad credentials": {401, true, "no", nil, CodeAuthFailed},
		"redirect":        {302, true, "", map[string]string{"Location": "https://idp/x"}, CodeAuthRedirect},
		"dump":            {500, true, "<html>dump</html>", nil, CodeBackendError},
		"success false":   {200, false, errEnv("X", "y"), nil, CodeBackendError},
		"bad system type": {200, false, handshakeEnv("cloud", nil), nil, CodeBackendError},
		"no sid":          {200, false, handshakeEnv(SystemOnPrem, func(m map[string]any) { m["sid"] = "" }), nil, CodeBackendError},
		"no data":         {200, false, `{"success":true,"protocol_version":1}`, nil, CodeBackendError},
	} {
		t.Run(name, func(t *testing.T) {
			srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
				for k, v := range tc.hdr {
					w.Header().Set(k, v)
				}
				if tc.html {
					writeHTML(w, tc.status, tc.body)
				} else {
					writeJSON(w, tc.status, tc.body)
				}
			})
			c := newConn(t, srv, nil)
			wantCode(t, c.Connect(), tc.code)
			if c.IsConnected() {
				t.Error("a failed handshake must not count as connected")
			}
		})
	}
}

// a redirect is not followed.
func TestRedirectIsNeverFollowed(t *testing.T) {
	var follows int32
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&follows, 1)
	}))
	defer idp.Close()
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		w.Header().Set("Location", idp.URL+"/login")
		w.WriteHeader(302)
	})
	c := newConn(t, srv, nil)
	wantCode(t, c.Connect(), CodeAuthRedirect)
	if atomic.LoadInt32(&follows) != 0 {
		t.Error("the redirect target was contacted")
	}
	if len(srv.requests()) != 1 {
		t.Errorf("want exactly one request, got %d", len(srv.requests()))
	}
}

// protocol versions, on the handshake and on a later answer.
func TestProtocolVersions(t *testing.T) {
	for version, code := range map[int]string{0: CodeBackendTooOld, 2: CodeClientTooOld} {
		srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
			writeJSON(w, 200, strings.Replace(handshakeEnv(SystemOnPrem, nil), `"protocol_version":1,"request_id"`, fmt.Sprintf(`"protocol_version":%d,"request_id"`, version), 1))
		})
		c := newConn(t, srv, nil)
		he := wantCode(t, c.Connect(), code)
		if he.BackendProtocol != version {
			t.Errorf("backend protocol %d", he.BackendProtocol)
		}
	}
	// A backend that changes version after the handshake is caught too, before tool work.
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		if r.Op == "handshake" {
			writeJSON(w, 200, handshakeEnv(SystemOnPrem, nil))
			return
		}
		writeJSON(w, 200, `{"success":true,"protocol_version":2,"result":[]}`)
	})
	c := newConn(t, srv, nil)
	_, _, err := c.ExecuteABAPClassMethod("ZCL_SF_X", "EXECUTE", nil, false)
	wantCode(t, err, CodeClientTooOld)
	// A string version number is accepted.
	srv = newTestServer(t, func(w http.ResponseWriter, r *rec) {
		writeJSON(w, 200, strings.Replace(handshakeEnv(SystemOnPrem, nil), `"protocol_version":1,"request_id"`, `"protocol_version":"1","request_id"`, 1))
	})
	if err := newConn(t, srv, nil).Connect(); err != nil {
		t.Errorf("string protocol_version: %v", err)
	}
}

// Candidate paths: a 404 from ICF on the first path tries the next one.
func TestServicePathFallback(t *testing.T) {
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		if r.Path != "/sap/bc/http/sap/zsapfever_mcp" {
			writeHTML(w, 404, "<html>Not Found</html>")
			return
		}
		onPrem(w, r)
	})
	c := newConn(t, srv, nil) // the default candidates
	if _, _, err := c.ExecuteABAPClassMethod("ZCL_SF_X", "EXECUTE", nil, false); err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, r := range srv.requests() {
		paths = append(paths, r.Path+":"+r.Op)
	}
	want := "/sap/zsapfever_mcp:handshake,/sap/bc/http/sap/zsapfever_mcp:handshake,/sap/bc/http/sap/zsapfever_mcp:execute"
	if strings.Join(paths, ",") != want {
		t.Errorf("\n got %v\nwant %s", paths, want)
	}
	// Both missing: service not found.
	srv2 := newTestServer(t, func(w http.ResponseWriter, r *rec) { writeHTML(w, 404, "no") })
	c2 := newConn(t, srv2, func(cfg *Config) { cfg.ServicePaths = []string{"/a", "/b"} })
	wantCode(t, c2.Connect(), CodeServiceNotFound)
	if len(srv2.requests()) != 2 {
		t.Errorf("want 2 probes, got %d", len(srv2.requests()))
	}
}

// An authentication failure on the first path does not probe the second.
func TestNoProbeOnAuthFailure(t *testing.T) {
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) { writeHTML(w, 401, "no") })
	c := newConn(t, srv, func(cfg *Config) { cfg.ServicePaths = []string{"/a", "/b"} })
	wantCode(t, c.Connect(), CodeAuthFailed)
	if len(srv.requests()) != 1 {
		t.Errorf("want 1 request, got %d", len(srv.requests()))
	}
}

// a 403 asking for a CSRF token is retried once with a fetched token.
func TestCSRFRetryOnce(t *testing.T) {
	var executes int32
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		switch {
		case r.Op == "handshake" && r.Hdr.Get("X-CSRF-Token") == "Fetch":
			w.Header().Set("X-CSRF-Token", "tok-123")
			writeJSON(w, 200, handshakeEnv(SystemOnPrem, nil))
		case r.Op == "handshake":
			writeJSON(w, 200, handshakeEnv(SystemOnPrem, nil))
		default:
			atomic.AddInt32(&executes, 1)
			if r.Hdr.Get("X-CSRF-Token") != "tok-123" {
				w.Header().Set("X-CSRF-Token", "Required")
				writeHTML(w, 403, "CSRF token validation failed")
				return
			}
			writeJSON(w, 200, execEnv([]map[string]string{{"name": "RESULT", "value": `{"ok":1}`}}, nil))
		}
	})
	c := newConn(t, srv, nil)
	resp, _, err := c.ExecuteABAPClassMethod("ZCL_SF_X", "EXECUTE", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.Structured.Data) != `{"ok":1}` || atomic.LoadInt32(&executes) != 2 {
		t.Errorf("data %s executes %d", resp.Structured.Data, executes)
	}
	// Still refused after the retry: no second retry loop.
	srv2 := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		if r.Op == "handshake" {
			w.Header().Set("X-CSRF-Token", "tok")
			writeJSON(w, 200, handshakeEnv(SystemOnPrem, nil))
			return
		}
		w.Header().Set("X-CSRF-Token", "Required")
		writeHTML(w, 403, "no")
	})
	c2 := newConn(t, srv2, nil)
	_, _, err = c2.ExecuteABAPClassMethod("ZCL_SF_X", "EXECUTE", nil, false)
	wantCode(t, err, CodeAuthForbidden)
	if n := srv2.count("execute"); n != 2 {
		t.Errorf("want exactly one retry (2 executes), got %d", n)
	}
}

// ---- network ------------------------------------------------------------

// a slow server times out, once, with no retry.
func TestTimeoutAndNoRetry(t *testing.T) {
	release := make(chan struct{})
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		if r.Op == "handshake" {
			writeJSON(w, 200, handshakeEnv(SystemOnPrem, nil))
			return
		}
		select {
		case <-release:
		case <-time.After(5 * time.Second):
		}
	})
	defer close(release)
	c := newConn(t, srv, func(cfg *Config) { cfg.RequestTimeout = 300 * time.Millisecond })
	start := time.Now()
	_, _, err := c.ExecuteABAPClassMethod("ZCL_SF_X", "EXECUTE", nil, false)
	he := wantCode(t, err, CodeTimeout)
	if time.Since(start) > 3*time.Second {
		t.Errorf("took %s", time.Since(start))
	}
	if srv.count("execute") != 1 {
		t.Errorf("execute must not be retried, got %d", srv.count("execute"))
	}
	if he.Seconds != 0 {
		t.Logf("seconds %d (sub-second timeout in this test)", he.Seconds)
	}
}

func TestConnectionRefused(t *testing.T) {
	srv := newTestServer(t, onPrem)
	cfg := baseConfig(srv)
	srv.srv.Close()
	c, _ := New(cfg)
	start := time.Now()
	he := wantCode(t, c.Connect(), CodeUnreachable)
	if he.Reason != ReasonRefused {
		t.Errorf("reason %q", he.Reason)
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("took %s", time.Since(start))
	}
}

func TestUntrustedCertificate(t *testing.T) {
	tls := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer tls.Close()
	c, err := New(Config{Name: "T", BaseURL: tls.URL, User: "u", HandshakeTimeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	he := wantCode(t, c.Connect(), CodeUnreachable)
	if he.Reason != ReasonTLS {
		t.Errorf("reason %q", he.Reason)
	}
}

// ---- concurrency, logging ----------------------------------------------

// H-15: ten concurrent calls, each gets its own result, one handshake.
func TestConcurrentCalls(t *testing.T) {
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		if r.Op == "handshake" {
			time.Sleep(50 * time.Millisecond) // make the single flight visible
			writeJSON(w, 200, handshakeEnv(SystemOnPrem, nil))
			return
		}
		var in struct {
			Params []struct{ Name, Value string } `json:"params"`
		}
		_ = json.Unmarshal([]byte(r.Body), &in)
		writeJSON(w, 200, execEnv([]map[string]string{{"name": "RESULT", "value": fmt.Sprintf(`{"id":%q}`, in.Params[0].Value)}}, nil))
	})
	c := newConn(t, srv, nil)
	var wg sync.WaitGroup
	errs := make(chan string, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := fmt.Sprintf("call-%d", i)
			resp, _, err := c.ExecuteABAPClassMethod("ZCL_SF_X", "EXECUTE", []sap.Parameter{{Name: "id", Value: id}}, false)
			if err != nil {
				errs <- err.Error()
				return
			}
			if string(resp.Structured.Data) != fmt.Sprintf(`{"id":%q}`, id) {
				errs <- fmt.Sprintf("call %d got %s", i, resp.Structured.Data)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	if srv.count("handshake") != 1 || srv.count("execute") != 10 {
		t.Errorf("handshakes %d executes %d", srv.count("handshake"), srv.count("execute"))
	}
}

// H-10: neither the password nor the Authorization value appears in the log.
func TestNoSecretsInLog(t *testing.T) {
	srv := newTestServer(t, onPrem)
	var buf bytes.Buffer
	c := newConn(t, srv, func(cfg *Config) {
		cfg.Debug = true
		cfg.Logf = func(f string, a ...interface{}) { fmt.Fprintf(&buf, f+"\n", a...) }
		cfg.QueryParams = map[string]string{"sap-client": "801", "api_token": "s3cr3t-token", "password": "pw-in-query"}
	})
	if _, _, err := c.ExecuteABAPClassMethod("ZCL_SF_X", "EXECUTE", nil, true); err != nil {
		t.Fatal(err)
	}
	log := buf.String()
	if log == "" {
		t.Fatal("expected a debug log")
	}
	for _, secret := range []string{"secretpw", "Basic ", "s3cr3t-token", "pw-in-query", "dGVzdGVyOnNlY3JldHB3"} {
		if strings.Contains(log, secret) {
			t.Errorf("log leaks %q:\n%s", secret, log)
		}
	}
}

func TestCloseForgetsTheHandshake(t *testing.T) {
	srv := newTestServer(t, onPrem)
	c := newConn(t, srv, nil)
	if c.IsConnected() {
		t.Error("connected before use")
	}
	if err := c.Connect(); err != nil || !c.IsConnected() {
		t.Fatalf("connect: %v", err)
	}
	c.Close()
	if c.IsConnected() {
		t.Error("still connected after Close")
	}
	if got := c.GetSystemID(); got != "DEV" {
		t.Errorf("configured id after close: %q", got)
	}
	if err := c.Connect(); err != nil {
		t.Fatal(err)
	}
	if srv.count("handshake") != 2 {
		t.Errorf("handshakes %d", srv.count("handshake"))
	}
}

func TestToolFromName(t *testing.T) {
	for in, want := range map[string]string{
		"ZSF_DT_MY_TOOL": "my_tool", "ZSF_DR_STOCK": "stock", "ZCL_SF_HELLO": "hello", "ZSF_X": "x", "OTHER": "other", "": "",
	} {
		if got := toolFromName(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

// the handler nests create_via inside capabilities and reports "manual" on Public.
func TestCreateViaNestedInCapabilities(t *testing.T) {
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		writeJSON(w, 200, handshakeEnv(SystemOnPrem, func(m map[string]any) {
			delete(m, "create_via")
			m["capabilities"].(map[string]any)["create_via"] = "adt"
		}))
	})
	hs, err := newConn(t, srv, nil).Handshake()
	if err != nil || hs.CreateVia != "adt" {
		t.Fatalf("create_via %q err %v", hs.CreateVia, err)
	}
	pub := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		writeJSON(w, 200, handshakeEnv(SystemPublic, func(m map[string]any) {
			delete(m, "create_via")
			m["capabilities"].(map[string]any)["create_via"] = "manual"
		}))
	})
	c := publicConn(t, pub)
	hs, err = c.Handshake()
	if err != nil || hs.CreateVia != "manual" {
		t.Fatalf("create_via %q err %v", hs.CreateVia, err)
	}
	// Public refuses authoring whatever the route is called.
	wantCode(t, c.CheckAuthoring(AuthorCreate, "x"), CodePublicManualDeploy)
	// The util-vocabulary status stays "success" so the typed refusal, not a
	// misleading "method not available", is what the user sees.
	_, ms, _, err := c.ValidateSAPDeployment(false)
	if err != nil || ms.CreateProgramStatus != "success" {
		t.Errorf("%+v %v", ms, err)
	}
}

// A 501 carries the server's own reason (e.g. a class that does not implement the interface).
func TestServerReasonOn501(t *testing.T) {
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		if r.Op == "handshake" {
			writeJSON(w, 200, handshakeEnv(SystemOnPrem, nil))
			return
		}
		writeJSON(w, 501, errEnv("TARGET_KIND_NOT_SUPPORTED", "Class ZCL_SF_X does not implement ZIF_SAPFEVER_TOOL."))
	})
	c := newConn(t, srv, nil)
	_, _, err := c.ExecuteABAPClassMethod("ZCL_SF_X", "EXECUTE", nil, false)
	he := wantCode(t, err, CodeCapabilityNA)
	want := "system 'PUB' does not support execute: Class ZCL_SF_X does not implement ZIF_SAPFEVER_TOOL.\n"
	if !strings.HasPrefix(he.Message(), want) {
		t.Errorf("\n got %q\nwant prefix %q", he.Message(), want)
	}
}

// The optional tool_classes list: absent or null means "cannot tell".
func TestToolClassesAreThreeStated(t *testing.T) {
	for name, tc := range map[string]struct {
		mod         func(m map[string]any)
		deployed    bool
		known       bool
		classToTest string
	}{
		"absent":                 {func(m map[string]any) {}, false, false, "ZCL_SF_A"},
		"null":                   {func(m map[string]any) { m["tool_classes"] = nil }, false, false, "ZCL_SF_A"},
		"listed":                 {func(m map[string]any) { m["tool_classes"] = []string{"ZCL_SF_A", "ZCL_SF_B"} }, true, true, "zcl_sf_a"},
		"empty list":             {func(m map[string]any) { m["tool_classes"] = []string{} }, false, true, "ZCL_SF_A"},
		"not listed":             {func(m map[string]any) { m["tool_classes"] = []string{"ZCL_SF_B"} }, false, true, "ZCL_SF_A"},
		"truncated, in the list": {func(m map[string]any) { m["tool_classes"] = []string{"ZCL_SF_A"}; m["tool_classes_truncated"] = true }, true, true, "ZCL_SF_A"},
		// the documentation v3.10: one list; a resource class is in tool_classes.
		"resource class in tool_classes": {func(m map[string]any) { m["tool_classes"] = []string{"ZCL_SF_RES_T000"} }, true, true, "zcl_sf_res_t000"},
		"truncated, not in it":           {func(m map[string]any) { m["tool_classes"] = []string{"ZCL_SF_B"}; m["tool_classes_truncated"] = true }, false, false, "ZCL_SF_A"},
	} {
		t.Run(name, func(t *testing.T) {
			srv := newTestServer(t, func(w http.ResponseWriter, r *rec) { writeJSON(w, 200, handshakeEnv(SystemOnPrem, tc.mod)) })
			hs, err := newConn(t, srv, nil).Handshake()
			if err != nil {
				t.Fatal(err)
			}
			deployed, known := hs.ClassDeployed(tc.classToTest)
			if deployed != tc.deployed || known != tc.known {
				t.Errorf("deployed=%v known=%v, want %v %v", deployed, known, tc.deployed, tc.known)
			}
		})
	}
}

// Live on a test system: only /sap/zsapfever_mcp answers, so the first probe wins
// and nothing else is asked. A Public host has the one path of the Public
// Edition only.
func TestDefaultPathsOnPremFirstPublicOnly(t *testing.T) {
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		if r.Path != "/sap/zsapfever_mcp" {
			writeHTML(w, 404, "<html>Service cannot be reached</html>")
			return
		}
		onPrem(w, r)
	})
	c := newConn(t, srv, nil)
	if err := c.Connect(); err != nil {
		t.Fatal(err)
	}
	if n := len(srv.requests()); n != 1 {
		t.Errorf("want one handshake, got %d requests", n)
	}
	if c.path != "/sap/zsapfever_mcp" {
		t.Errorf("cached path %q", c.path)
	}

	p, err := New(Config{Name: "P", BaseURL: "https://my123.s4hana.cloud.sap", User: "u"})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.paths) != 1 || p.paths[0] != "/sap/bc/http/sap/zsapfever_mcp" {
		t.Errorf("public paths %v", p.paths)
	}
}

// The codes seen live map to the pinned errors: a missing class (404
// TARGET_NOT_FOUND) is TOOL_NOT_DEPLOYED, a program target (501
// TARGET_KIND_NOT_SUPPORTED) is CAPABILITY_UNAVAILABLE, a class outside
// ZCL_SF_* (403 TARGET_NOT_ALLOWED) and a malformed body (400 BAD_REQUEST).
func TestLiveStatusCodesMap(t *testing.T) {
	cases := []struct {
		status int
		code   string
		want   string
	}{
		{404, "TARGET_NOT_FOUND", CodeToolNotDeployed},
		{501, "TARGET_KIND_NOT_SUPPORTED", CodeCapabilityNA},
		{403, "TARGET_NOT_ALLOWED", CodeTargetNotAllowed},
		{400, "BAD_REQUEST", CodeBadRequest},
	}
	for _, tc := range cases {
		tc := tc
		srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
			if r.Op == "handshake" {
				onPrem(w, r)
				return
			}
			writeJSON(w, tc.status, `{"success":false,"protocol_version":1,"request_id":"r","error":{"code":"`+tc.code+`","message":"x"}}`)
		})
		c := newConn(t, srv, nil)
		_, _, err := c.ExecuteABAPClassMethod("ZCL_SF_X", "EXECUTE", nil, false)
		wantCode(t, err, tc.want)
	}
}

// The qualified interface method and the alias both run; any other method is refused.
func TestClassMethodNameAcceptsQualifiedAndAlias(t *testing.T) {
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) { onPrem(w, r) })
	c := newConn(t, srv, nil)
	for _, m := range []string{"ZIF_SAPFEVER_TOOL~EXECUTE", "zif_sapfever_tool~execute", "EXECUTE", ""} {
		if _, _, err := c.ExecuteABAPClassMethod("ZCL_SF_X", m, nil, false); err != nil {
			t.Errorf("method %q: %v", m, err)
		}
	}
	_, _, err := c.ExecuteABAPClassMethod("ZCL_SF_X", "RUN", nil, false)
	wantCode(t, err, CodeBadRequest)
}
