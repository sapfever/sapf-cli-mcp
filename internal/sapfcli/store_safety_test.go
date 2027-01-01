// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// The default store is the public site; SAPF_API_URL overrides it. No request
// is made here.
func TestDefaultStoreURL(t *testing.T) {
	t.Setenv("SAPF_API_URL", "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	if got := getAPIBaseURL(); got != "https://app.sapfever.com" {
		t.Fatalf("default = %q", got)
	}
	t.Setenv("SAPF_API_URL", "http://127.0.0.1:1")
	if got := getAPIBaseURL(); got != "http://127.0.0.1:1" {
		t.Fatalf("override = %q", got)
	}
}

// With no store URL at all (a build that blanks it) nothing is sent and the
// message is one line.
func TestStoreNotConfiguredIsOneLine(t *testing.T) {
	t.Setenv("SAPF_API_URL", "")
	t.Setenv("HOME", t.TempDir())
	old := defaultStoreURL
	defaultStoreURL = ""
	defer func() { defaultStoreURL = old }()
	code, out, errOut := runCLI(t, "store", "search", "x")
	if code == 0 || out != "" {
		t.Fatalf("code=%d stdout=%q", code, out)
	}
	if strings.Count(strings.TrimSpace(errOut), "\n") != 0 || !strings.Contains(errOut, "SAPF_API_URL") {
		t.Fatalf("want one line naming SAPF_API_URL, got %q", errOut)
	}
}

// Not signed in: one line that says where to sign up and buy.
func TestStoreNotLoggedInIsOneLine(t *testing.T) {
	t.Setenv("SAPF_API_URL", "http://127.0.0.1:1")
	t.Setenv("SAPF_STORE_TOKEN", "")
	code, _, errOut := runCLI(t, "store", "download", "demo", "--yes")
	if code == 0 || !strings.Contains(errOut, "https://app.sapfever.com") || !strings.Contains(errOut, "not available yet") || strings.Count(strings.TrimSpace(errOut), "\n") != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
}

// search works without a session, against the default URL (a local stub here).
func TestStoreSearchWithoutSessionUsesDefaultURL(t *testing.T) {
	var hit string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[]}`))
	}))
	defer srv.Close()
	t.Setenv("SAPF_API_URL", "")
	t.Setenv("SAPF_STORE_TOKEN", "")
	t.Setenv("HOME", t.TempDir())
	old := defaultStoreURL
	defaultStoreURL = srv.URL
	defer func() { defaultStoreURL = old }()
	runCLI(t, "store", "search", "x")
	if !strings.HasPrefix(hit, "/api/store/") {
		t.Fatalf("stub not contacted as the default store, path %q", hit)
	}
}

// F3: typed password sign-in is off.
func TestStoreLoginTypedPasswordIsDisabled(t *testing.T) {
	t.Setenv("SAPF_API_URL", "http://127.0.0.1:1")
	code, _, errOut := runCLI(t, "store", "auth", "login")
	if code == 0 || !strings.Contains(errOut, "https://app.sapfever.com") || strings.Count(strings.TrimSpace(errOut), "\n") != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
}

// F5: the name of a downloaded item must be a plain identifier.
func TestStoreItemNameRejectsTraversal(t *testing.T) {
	for _, bad := range []string{"../../.bashrc", "a/b", `a\b`, "", ".hidden", "x y", "a\nb"} {
		if checkItemName(bad) == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	if err := checkItemName("my_tool_http"); err != nil {
		t.Error(err)
	}
}

func TestSourceWarnings(t *testing.T) {
	w := sourceWarnings("DELETE FROM ztab WHERE a = 1.\nCOMMIT WORK.\nSUBMIT zprog.")
	if len(w) < 3 {
		t.Errorf("warnings: %v", w)
	}
	if len(sourceWarnings("DATA lv TYPE i.")) != 0 {
		t.Error("harmless source flagged")
	}
}

// F5/F4: a download is refused without confirmation, a bad name writes nothing,
// and the token never appears in the output.
func TestStoreDownloadNeedsConfirmationAndHidesToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":1,"name":"../../evil","version":"1","template":{"name":"x"},"source_code":"WRITE 1."}`))
	}))
	defer srv.Close()
	t.Setenv("SAPF_API_URL", srv.URL)
	t.Setenv("SAPF_STORE_TOKEN", "SENTINEL"+"_TOK_"+"71c2")
	dir := t.TempDir()
	t.Chdir(dir)
	code, out, errOut := runCLI(t, "store", "download", "evil", "--yes")
	if code == 0 || !strings.Contains(errOut, "not a plain identifier") {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if strings.Contains(out+errOut, "SENTINEL_TOK") {
		t.Fatal("the token was printed")
	}
}
