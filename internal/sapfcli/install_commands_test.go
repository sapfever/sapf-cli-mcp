// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func captureStd(t *testing.T, fn func()) (stdout, stderr string) {
	t.Helper()
	oo, oe := os.Stdout, os.Stderr
	ro, wo, _ := os.Pipe()
	re, we, _ := os.Pipe()
	os.Stdout, os.Stderr = wo, we
	fn()
	wo.Close()
	we.Close()
	os.Stdout, os.Stderr = oo, oe
	a, _ := io.ReadAll(ro)
	b, _ := io.ReadAll(re)
	return string(a), string(b)
}

func setInstall(url string) func() {
	ou, ouser, op := installURL, installUser, installPassword
	installURL, installUser, installPassword = url, "u", "p"
	return func() { installURL, installUser, installPassword = ou, ouser, op }
}

func TestProveHTTPInstallHandshakeOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"success":true,"protocol_version":1,"data":{"protocol_version":1,"backend_version":"2.0.0","system_type":"onprem","sid":"DEV","client":"801","sap_user":"U","create_via":"adt","capabilities":{"execute_class":true},"limits":{"max_request_kb":2000,"max_response_kb":15360},"namespaces":{"class_prefix":"ZCL_SF_"}}}`)
	}))
	defer srv.Close()
	defer setInstall(srv.URL)()
	var err error
	out, _ := captureStd(t, func() { err = proveHTTPInstall(nil) })
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if last := lines[len(lines)-1]; last != "Handshake OK: DEV client 801 (onprem, protocol 1)" {
		t.Errorf("last line %q", last)
	}
}

func TestProveHTTPInstallMissingNodeIsExit3(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(404)
		io.WriteString(w, "<html>Service cannot be reached</html>")
	}))
	defer srv.Close()
	defer setInstall(srv.URL)()
	var err error
	out, errOut := captureStd(t, func() { err = proveHTTPInstall(nil) })
	var ce *cliError
	if !errors.As(err, &ce) || ce.exitCode() != 3 {
		t.Fatalf("want exit code 3, got %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if last := lines[len(lines)-1]; last != "RESULT: MANUAL_STEP_REQUIRED sicf" {
		t.Errorf("last stdout line %q", last)
	}
	if !strings.Contains(errOut, "Transaction SICF") || !strings.Contains(errOut, "S_ICF") {
		t.Errorf("the SICF steps belong on stderr:\n%s", errOut)
	}
}

func TestInstallRefusals(t *testing.T) {
	ot := installTransport
	defer func() { installTransport = ot }()

	var ce *cliError
	var err error
	defer setInstall("https://my1234.s4hana.cloud.sap")()
	for _, tr := range []string{"rfc", "http"} {
		installTransport = tr
		err = runInstall(nil, nil)
		if !errors.As(err, &ce) || ce.msg != "S/4HANA Cloud Public Edition cannot be installed with this command.\nInstall the backend by hand in ADT (docs/backend.md, \"Manual install on S/4HANA Cloud Public Edition\", lists the steps); sapf-cli then uses the HTTP transport." {
			t.Errorf("public %s: %v", tr, err)
		}
	}
}

// the pinned http:// warning, HTTP install only.
func TestInsecureURLWarningIsPinned(t *testing.T) {
	want := "Warning: the URL uses http://. Basic credentials travel in clear text, and the ICF node (Security Requirement: SSL) will reject the call. Use https://."
	if got := insecureURLWarning("http", " HTTP://s4.example.com:8000"); got != want {
		t.Errorf("got %q", got)
	}
	if insecureURLWarning("http", "https://s4.example.com") != "" || insecureURLWarning("rfc", "http://s4.example.com") != "" {
		t.Error("only an http:// URL on an HTTP install warns")
	}
}

// the maintainer's answer: --force warns before it deletes anything, per transport.
func TestForceWarning(t *testing.T) {
	rfc := forceWarning("rfc", "https://s4.example.com")
	for _, w := range []string{"Warning: --force deletes the SAPFEVER RFC objects on https://s4.example.com", "ZBAPI_SAPFEVER_MCP_RFC", "every RFC call to this system", "fails", "cross-client", "repair"} {
		if !strings.Contains(rfc, w) {
			t.Errorf("rfc warning lacks %q:\n%s", w, rfc)
		}
	}
	http := forceWarning("http", "https://s4.example.com")
	for _, w := range []string{"HTTP backend classes", "every HTTP call", "cross-client", "repair"} {
		if !strings.Contains(http, w) {
			t.Errorf("http warning lacks %q:\n%s", w, http)
		}
	}
	if strings.Contains(http, "function module ZBAPI") {
		t.Error("the HTTP install does not touch the function module")
	}
	if !strings.Contains(installCmd.Long, "--force is for repair only") || !strings.Contains(installCmd.Flags().Lookup("force").Usage, "repair only") {
		t.Error("--help does not say repair only")
	}
}

// The warning is printed on stderr before the first delete: runInstall prints
// it right after the discovery check, ahead of the installer call.
func TestForceWarningComesBeforeTheInstaller(t *testing.T) {
	src, err := os.ReadFile("install_commands.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	w := strings.Index(s, "fmt.Fprintln(os.Stderr, forceWarning(")
	i := strings.Index(s, "installer.InstallHTTP(client")
	if w < 0 || i < 0 || w > i {
		t.Error("the --force warning must be printed before the installers run")
	}
}
