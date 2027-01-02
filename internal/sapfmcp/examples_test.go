// SPDX-License-Identifier: Apache-2.0

package sapfmcp

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

// The example MCP client configurations use flags the server really accepts.
func TestExampleClientConfigsParse(t *testing.T) {
	for _, f := range []string{"claude-desktop-mock.json", "claude-desktop-rfc.json", "claude-desktop-http.json"} {
		raw, err := os.ReadFile("../../examples/" + f)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			MCPServers map[string]struct {
				Command string   `json:"command"`
				Args    []string `json:"args"`
			} `json:"mcpServers"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil || len(doc.MCPServers) == 0 {
			t.Fatalf("%s: %v", f, err)
		}
		for name, s := range doc.MCPServers {
			o, err := parseFlags(s.Args, &bytes.Buffer{})
			if err != nil {
				t.Errorf("%s/%s: %v", f, name, err)
				continue
			}
			if o.transport() == "" {
				t.Errorf("%s/%s: no transport", f, name)
			}
			if f == "claude-desktop-http.json" && (o.transport() != "http" || o.systemID == "" || o.httpBaseURL == "") {
				t.Errorf("%s/%s: want the HTTP transport, got %q", f, name, o.transport())
			}
		}
	}
}
