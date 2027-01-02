// SPDX-License-Identifier: Apache-2.0

package managers

import (
	"strings"
	"testing"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
)

// on a successful call W and S messages are shown after the result,
// I (and T, D, P) only with --debug.
func TestWarningsShownAfterResult(t *testing.T) {
	conn := answeringRFC{
		data: `[{"name":"RESULT","value":"{\"rows\":0}"}]`,
		msgs: []interface{}{
			map[string]interface{}{"TYPE": "W", "MESSAGE": "Client 999 does not exist"},
			map[string]interface{}{"TYPE": "S", "MESSAGE": "Read T000"},
			map[string]interface{}{"TYPE": "I", "MESSAGE": "trace: 3 ms"},
		},
	}
	sm := NewSAPManager(conn)
	tm := NewTemplateManager(nil)
	rm := NewRuntimeManager(tm, t.TempDir(), sm)
	rt := classRuntime("t000_http")
	rt.Template.SAPMethod = ToolMethod
	if err := rm.SaveToolRuntime(rt); err != nil {
		t.Fatal(err)
	}
	cm := NewCLIManager(tm, rm, sm, &CLIConfig{})
	resp, err := cm.ExecuteTool(&types.ToolExecutionRequest{ToolName: "t000_http",
		ExecutionContext: &types.ExecutionContext{ClientType: types.ClientTypeInternal, SystemID: "DEV"}})
	if err != nil || !resp.Success {
		t.Fatalf("a W message does not fail a class call: %v %+v", err, resp)
	}
	out := cm.FormatToolExecutionOutput("t000_http", resp, false, false)
	iRes, iW := strings.Index(out, "rows"), strings.Index(out, "Client 999 does not exist")
	if iRes < 0 || iW < iRes || !strings.Contains(out, "Read T000") || strings.Contains(out, "trace: 3 ms") {
		t.Errorf("output:\n%s", out)
	}
	if dbg := cm.FormatToolExecutionOutput("t000_http", resp, false, true); !strings.Contains(dbg, "trace: 3 ms") {
		t.Errorf("--debug shows every message:\n%s", dbg)
	}
}
