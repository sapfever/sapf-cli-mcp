// SPDX-License-Identifier: Apache-2.0

package httpconn

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// A recorded request.
type rec struct {
	Method, Path, Query string
	Hdr                 http.Header
	Body                string
	Op                  string
}

// testServer is the in-process mock of the SAPFEVER HTTP service. Every
// request is recorded, then the handler answers.
type testServer struct {
	t    *testing.T
	srv  *httptest.Server
	mu   sync.Mutex
	reqs []rec
	h    func(w http.ResponseWriter, r *rec)
}

func newTestServer(t *testing.T, h func(w http.ResponseWriter, r *rec)) *testServer {
	t.Helper()
	s := &testServer{t: t, h: h}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var op struct {
			Op string `json:"op"`
		}
		_ = json.Unmarshal(b, &op)
		rc := rec{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Hdr: r.Header.Clone(), Body: string(b), Op: op.Op}
		s.mu.Lock()
		s.reqs = append(s.reqs, rc)
		s.mu.Unlock()
		s.h(w, &rc)
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *testServer) requests() []rec {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]rec(nil), s.reqs...)
}

func (s *testServer) count(op string) int {
	n := 0
	for _, r := range s.requests() {
		if r.Op == op {
			n++
		}
	}
	return n
}

// rewriteRT sends every request to the test server, whatever host it names,
// so tests can use a *.s4hana.cloud.sap base_url.
type rewriteRT struct{ target *url.URL }

func (rt rewriteRT) RoundTrip(req *http.Request) (*http.Response, error) {
	r2 := req.Clone(req.Context())
	r2.URL.Scheme = rt.target.Scheme
	r2.URL.Host = rt.target.Host
	return http.DefaultTransport.RoundTrip(r2)
}

func baseConfig(srv *testServer) Config {
	return Config{
		Name:             "PUB",
		SystemID:         "DEV",
		BaseURL:          srv.srv.URL,
		User:             "tester",
		Pass:             "secretpw",
		QueryParams:      map[string]string{"sap-client": "801", "saml2": "disabled"},
		Language:         "EN",
		ClientVersion:    "9.9.9",
		RequestTimeout:   3 * time.Second,
		HandshakeTimeout: 3 * time.Second,
	}
}

func newConn(t *testing.T, srv *testServer, mut func(*Config)) *Conn {
	t.Helper()
	cfg := baseConfig(srv)
	if mut != nil {
		mut(&cfg)
	}
	c, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c
}

func publicConn(t *testing.T, srv *testServer) *Conn {
	t.Helper()
	u, _ := url.Parse(srv.srv.URL)
	return newConn(t, srv, func(c *Config) {
		c.Name = "PUB-100"
		c.BaseURL = "https://my300000-api.s4hana.cloud.sap"
		c.HTTPClient = &http.Client{Transport: rewriteRT{target: u}}
	})
}

// ---- response builders --------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func writeHTML(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func handshakeData(typ string, mod func(m map[string]any)) map[string]any {
	m := map[string]any{
		"protocol_version": 1,
		"backend_version":  "1.0.0",
		"system_type":      typ,
		"sid":              "DEV",
		"client":           "801",
		"sap_user":         "TESTER",
		"abap_release":     "754",
		"create_via":       "adt",
		"capabilities": map[string]any{
			"execute_class": true, "execute_program": false, "delete": false,
			"create_blocked_reason": nil,
		},
		"limits":     map[string]any{"max_request_kb": 2000, "max_response_kb": 15360},
		"namespaces": map[string]any{"class_prefix": "ZCL_SF_"},
	}
	if typ == SystemPublic {
		m["sid"], m["client"], m["sap_user"], m["abap_release"] = "KPM", "100", "CC0000000002", ""
		m["tenant_id"], m["tenant_host"] = "t-300000", "my300000.s4hana.cloud.sap"
		m["capabilities"] = map[string]any{
			"execute_class": true, "execute_program": false, "delete": false,
			"create_blocked_reason": "COMM_USER_NO_S_DEVELOP",
		}
	}
	if mod != nil {
		mod(m)
	}
	return m
}

func envJSON(v map[string]any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func handshakeEnv(typ string, mod func(m map[string]any)) string {
	return envJSON(map[string]any{
		"success": true, "protocol_version": 1, "request_id": "rid-hs",
		"data": handshakeData(typ, mod),
	})
}

func execEnv(rows []map[string]string, msgs []map[string]string) string {
	rs := []map[string]string{}
	rs = append(rs, rows...)
	if msgs == nil {
		msgs = []map[string]string{}
	}
	return envJSON(map[string]any{
		"success": true, "protocol_version": 1, "request_id": "rid-x", "result": rs, "messages": msgs, "processing_ms": 12,
	})
}

func errEnv(code, msg string) string {
	return envJSON(map[string]any{
		"success": false, "protocol_version": 1, "request_id": "rid-e",
		"error": map[string]string{"code": code, "message": msg},
	})
}

// onPrem is the default mock: an on-prem handshake and an echo for execute.
func onPrem(w http.ResponseWriter, r *rec) {
	switch r.Op {
	case "handshake":
		writeJSON(w, 200, handshakeEnv(SystemOnPrem, nil))
	default:
		writeJSON(w, 200, execEnv([]map[string]string{{"name": "RESULT", "value": `{"ok":true}`}}, nil))
	}
}

func mustContain(t *testing.T, got string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(got, p) {
			t.Errorf("missing %q in:\n%s", p, got)
		}
	}
}
