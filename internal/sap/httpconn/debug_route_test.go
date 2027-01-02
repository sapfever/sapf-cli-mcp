// SPDX-License-Identifier: Apache-2.0

package httpconn

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func debugConn(t *testing.T, srv *testServer, public bool) (*Conn, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	mut := func(cfg *Config) {
		cfg.Debug = true
		cfg.Logf = func(f string, a ...interface{}) { fmt.Fprintf(&buf, f+"\n", a...) }
	}
	if public {
		c := publicConn(t, srv)
		c.cfg.Debug = true
		c.cfg.Logf = func(f string, a ...interface{}) { fmt.Fprintf(&buf, f+"\n", a...) }
		return c, &buf
	}
	return newConn(t, srv, mut), &buf
}

// --debug over HTTP: one line per request with method, service path, op,
// target (class and qualified method), outcome and elapsed; the handshake
// result; no credentials.
func TestDebugRouteLines(t *testing.T) {
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		if r.Path != "/sap/zsapfever_mcp" {
			writeHTML(w, 404, "<html>Service cannot be reached</html>")
			return
		}
		onPrem(w, r)
	})
	c, buf := debugConn(t, srv, false)
	c.paths = []string{"/sap/bc/http/sap/zsapfever_mcp", "/sap/zsapfever_mcp"} // first candidate misses
	resp, _, err := c.ExecuteABAPClassMethod("ZCL_SF_MY_TOOL_HTTP", "ZIF_SAPFEVER_TOOL~EXECUTE", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	log := buf.String()
	mustContain(t, log,
		"[HTTP-DEBUG] POST /sap/bc/http/sap/zsapfever_mcp op=handshake (candidate path 1 of 2) -> HTTP 404",
		"handshake on /sap/bc/http/sap/zsapfever_mcp failed: HTTP_SERVICE_NOT_FOUND",
		"trying the next candidate path",
		"[HTTP-DEBUG] POST /sap/zsapfever_mcp op=handshake (candidate path 2 of 2) -> HTTP 200",
		"handshake OK on /sap/zsapfever_mcp:", "system type on-prem",
		"[HTTP-DEBUG] POST /sap/zsapfever_mcp op=execute class=ZCL_SF_MY_TOOL_HTTP method=ZIF_SAPFEVER_TOOL~EXECUTE -> HTTP 200",
	)
	for _, secret := range []string{"secretpw", "Basic ", "Authorization"} {
		if strings.Contains(log, secret) {
			t.Errorf("log leaks %q", secret)
		}
	}
	if c.ServicePath() != "/sap/zsapfever_mcp" || c.Edition() != "on-prem" {
		t.Errorf("path %q edition %q", c.ServicePath(), c.Edition())
	}
	// the command label is the client's, qualified, and says so
	if got := resp.Structured.DebugInfo.CommandCalled; got != "ZCL_SF_MY_TOOL_HTTP->ZIF_SAPFEVER_TOOL~EXECUTE (client-side label; HTTP op execute)" {
		t.Errorf("command label %q", got)
	}
}

// Public: one candidate path, the edition from the handshake, and a failing
// handshake shows its classified code.
func TestDebugRouteOnPublic(t *testing.T) {
	srv := newTestServer(t, func(w http.ResponseWriter, r *rec) {
		writeJSON(w, 200, handshakeEnv(SystemPublic, nil))
	})
	c, buf := debugConn(t, srv, true)
	if err := c.Connect(); err != nil {
		t.Fatal(err)
	}
	mustContain(t, buf.String(), "POST /sap/bc/http/sap/zsapfever_mcp op=handshake (candidate path 1 of 1) -> HTTP 200", "system type Public Edition")
	if c.Edition() != "Public Edition" || c.ServicePath() != "/sap/bc/http/sap/zsapfever_mcp" {
		t.Errorf("edition %q path %q", c.Edition(), c.ServicePath())
	}

	bad := newTestServer(t, func(w http.ResponseWriter, r *rec) { w.WriteHeader(401) })
	c2, buf2 := debugConn(t, bad, true)
	if err := c2.Connect(); err == nil {
		t.Fatal("want a failure")
	}
	mustContain(t, buf2.String(), "-> HTTP 401", "classified as AUTH_FAILED", "handshake on /sap/bc/http/sap/zsapfever_mcp failed: AUTH_FAILED", "no candidate left")
}
