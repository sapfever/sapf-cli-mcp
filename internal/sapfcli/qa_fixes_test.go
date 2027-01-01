// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An unreachable store is an error with a non-zero exit, never "No items found".
func TestStoreSearchReportsUnreachableStore(t *testing.T) {
	t.Setenv("SAPF_API_URL", "http://127.0.0.1:9")
	t.Setenv("SAPF_STORE_TOKEN", "x")
	code, out, errOut := runCLI(t, "store", "search", "x")
	if code == 0 || strings.Contains(out, "No items found") || !strings.Contains(errOut, "cannot search the store") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, out, errOut)
	}
}

// `tool init` is a local file generator: no config file, no --mock.
func TestToolInitNeedsNoConfig(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	code, out, errOut := runCLI(t, "tool", "init", "my_tool", "--category", "Business", "--output-dir", dir)
	if code != 0 {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, "my_tool_template.json")); err != nil {
		t.Fatalf("template not written: %v", err)
	}
}

// install does not run in mock mode and contacts nothing.
func TestInstallRefusesMock(t *testing.T) {
	code, _, errOut := runCLI(t, "--mock", "install", "--transport", "http", "--url", "http://127.0.0.1:9", "--user", "u", "--password", "p")
	if code == 0 || !strings.Contains(errOut, "cannot run with --mock") {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
}

// --json errors have one shape for every command.
func TestJSONErrorShapeIsUniform(t *testing.T) {
	for _, args := range [][]string{
		{"--mock", "--json", "tool", "execute", "demo_query_table"},
		{"--mock", "--json", "tool", "get", "nosuch"},
		{"--mock", "--json", "tool", "execute", "nosuch"},
	} {
		code, _, errOut := runCLI(t, args...)
		var v struct {
			Error struct{ Code, Message string }
		}
		line := strings.TrimSpace(errOut)
		if i := strings.LastIndex(line, "\n"); i >= 0 {
			line = line[i+1:]
		}
		if code == 0 || json.Unmarshal([]byte(line), &v) != nil || v.Error.Message == "" {
			t.Errorf("%v: code=%d stderr=%q", args, code, errOut)
		}
	}
}

func TestWhoamiShowsOnlyRealValues(t *testing.T) {
	t.Setenv("SAPF_API_URL", "https://store.example.invalid")
	t.Setenv("SAPF_STORE_TOKEN", "")
	code, _, errOut := runCLI(t, "store", "auth", "whoami")
	if code == 0 || !strings.Contains(errOut, "not signed in") {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	t.Setenv("SAPF_STORE_TOKEN", "tok")
	code, out, _ := runCLI(t, "store", "auth", "whoami")
	if code != 0 || strings.Contains(out, "User ID") || strings.Contains(out, "expires") {
		t.Fatalf("code=%d stdout=%q", code, out)
	}
}
