// SPDX-License-Identifier: Apache-2.0

package managers

import (
	"context"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
)

// A failed class call carries SAP's lines once, with no stacked prefixes; a
// two-line text stays two lines.
func TestFailureTextHasNoStackedPrefixes(t *testing.T) {
	conn := answeringRFC{
		data: `[{"name":"RESULT","value":"{}"}]`,
		msgs: []interface{}{
			map[string]interface{}{"TYPE": "E", "MESSAGE": "Error: tool 'demo' is not deployed on system 'PUB'."},
			map[string]interface{}{"TYPE": "E", "MESSAGE": "A developer creates it in ADT."},
		},
	}
	sm := NewSAPManager(conn)
	tm := NewTemplateManager(nil)
	rm := NewRuntimeManager(tm, t.TempDir(), sm)
	rt := classRuntime("demo")
	if err := rm.SaveToolRuntime(rt); err != nil {
		t.Fatal(err)
	}
	ctx := &types.ExecutionContext{ClientType: types.ClientTypeInternal, SystemID: "DEV"}
	want := "tool 'demo' is not deployed on system 'PUB'.\nA developer creates it in ADT."

	resp, err := NewCLIManager(tm, rm, sm, &CLIConfig{}).ExecuteTool(&types.ToolExecutionRequest{ToolName: "demo", ExecutionContext: ctx})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Success || resp.Error != want || resp.Result != nil {
		t.Errorf("CLI: success=%v result=%v error=%q", resp.Success, resp.Result, resp.Error)
	}

	mm := NewMCPManager(rm, sm, &MCPConfig{SystemID: "DEV", DefaultSystem: "DEV"})
	if err := mm.RegisterTool(rt); err != nil {
		t.Fatal(err)
	}
	res, _ := mm.ExecuteTool(context.Background(), &types.ToolExecutionRequest{ToolName: "demo", ExecutionContext: ctx})
	if txt := res.Content[0].(mcp.TextContent).Text; !res.IsError || txt != want {
		t.Errorf("MCP: %v %q", res.IsError, txt)
	}
	if strings.Contains(resp.Error, "execution failed") {
		t.Error("stacked prefix")
	}
}
