// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sapfever/sapf-cli-mcp/internal/mock"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata/mock")

// Every bundled fixture tool has at least one case here (D2). The README
// quickstart uses the same commands.
var mockCases = []struct {
	name string
	args []string
}{
	{"demo_query_table_clients", []string{"demo_query_table", "-p", "table=DEMO_CLIENTS"}},
	{"demo_query_table_companies_limit2", []string{"demo_query_table", "-p", "table=DEMO_COMPANIES", "-p", "limit=2"}},
	{"demo_query_table_items", []string{"demo_query_table", "-p", "table=DEMO_ITEMS"}},
	{"demo_lookup_companies", []string{"demo_lookup", "-p", "table=DEMO_COMPANIES"}},
	{"demo_inspect_object", []string{"demo_inspect_object", "-p", "kind=table", "-p", "name=DEMO_ITEMS_LITE"}},
	{"demo_list_objects_pattern", []string{"demo_list_objects", "-p", "pattern=DEMO*"}},
	{"demo_list_objects_group", []string{"demo_list_objects", "-p", "group=ZMOCK"}},
	{"demo_read_source", []string{"demo_read_source", "-p", "kind=program", "-p", "name=ZMOCK_HELLO"}},
}

func mockExec(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	return runCLI(t, append([]string{"--mock", "tool", "execute"}, args...)...)
}

// D2: every case matches its golden file.
func TestMockGolden(t *testing.T) {
	for _, tc := range mockCases {
		t.Run(tc.name, func(t *testing.T) {
			code, out, errOut := mockExec(t, tc.args...)
			if code != 0 || strings.TrimSpace(out) == "" {
				t.Fatalf("code=%d stdout=%q stderr=%q", code, out, errOut)
			}
			path := filepath.Join("testdata", "mock", tc.name+".golden")
			if *update {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("missing golden file (run go test ./pkg/sapfcli -update): %v", err)
			}
			// Line endings are not part of the contract (a checkout may convert them).
			norm := func(x string) string { return strings.ReplaceAll(x, "\r\n", "\n") }
			if norm(out) != norm(string(want)) {
				t.Errorf("output differs from %s\n--- got ---\n%s\n--- want ---\n%s", path, out, want)
			}
		})
	}
}

// D2: no bundled tool lacks a case, and no case names a tool that is not bundled.
func TestMockEveryFixtureHasACase(t *testing.T) {
	fx, err := mock.Fixtures()
	if err != nil {
		t.Fatal(err)
	}
	covered := map[string]bool{"demo_deploy": true} // covered by TestMockWriteIsRefused
	for _, tc := range mockCases {
		covered[tc.args[0]] = true
	}
	for _, f := range fx {
		if !covered[f.Tool.Name] {
			t.Errorf("fixture %s has no test case", f.Tool.Name)
		}
	}
}

// D3: the same command twice, and under another time zone and locale, prints
// byte-identical output.
func TestMockIsDeterministic(t *testing.T) {
	_, first, _ := mockExec(t, "demo_query_table", "-p", "table=DEMO_CLIENTS")
	_, second, _ := mockExec(t, "demo_query_table", "-p", "table=DEMO_CLIENTS")
	t.Setenv("TZ", "Pacific/Auckland")
	t.Setenv("LANG", "de_DE.UTF-8")
	t.Setenv("LC_ALL", "de_DE.UTF-8")
	_, third, _ := mockExec(t, "demo_query_table", "-p", "table=DEMO_CLIENTS")
	if first != second || first != third {
		t.Fatalf("output is not deterministic:\n%q\n%q\n%q", first, second, third)
	}
}

// D5: a call the fixtures do not cover is a clear error, not an empty result.
func TestMockUnknownParameterIsAnError(t *testing.T) {
	code, out, errOut := mockExec(t, "demo_query_table", "-p", "table=ZNOPE")
	if code == 0 {
		t.Fatalf("want a failure, got stdout=%q", out)
	}
	if !strings.Contains(errOut+out, "no fixture for demo_query_table") {
		t.Fatalf("want a 'no fixture' message, got stdout=%q stderr=%q", out, errOut)
	}
}

// D6: in mock mode a write is answered, not performed.
func TestMockWriteIsNeverPerformed(t *testing.T) {
	code, _, errOut := mockExec(t, "demo_deploy", "-p", "kind=program", "-p", "name=ZX", "-p", "source=x")
	if code == 0 || !strings.Contains(errOut, "mock: nothing was written") {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
}

// B2: mock mode reads and writes nothing under HOME and leaves no temp folder.
func TestMockLeavesHomeUntouched(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	// A private temp folder, so another test process running in parallel cannot
	// create its own sapf-mock-* folder in the one we count.
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	before, _ := filepath.Glob(filepath.Join(os.TempDir(), "sapf-mock-*"))
	var code int
	captureStd(t, func() { code = Run([]string{"--mock", "tool", "list"}) })
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	entries, _ := os.ReadDir(home)
	if len(entries) != 0 {
		t.Fatalf("mock mode wrote into HOME: %v", entries)
	}
	after, _ := filepath.Glob(filepath.Join(os.TempDir(), "sapf-mock-*"))
	if len(after) != len(before) {
		t.Fatalf("mock mode left a temp folder behind: %v", after)
	}
}
