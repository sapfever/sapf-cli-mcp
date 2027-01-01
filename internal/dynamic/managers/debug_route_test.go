// SPDX-License-Identifier: Apache-2.0

package managers

import (
	"strings"
	"testing"
	"time"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/sapfever/sapf-cli-mcp/internal/sap"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
)

// The --debug header names the route: RFC (the function module) or HTTP
// (edition, service path).
func TestTransportLabel(t *testing.T) {
	m := newHTTPMock(t, "onprem")
	c, err := httpconn.New(m.cfg())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if got := TransportLabel(c); got != "HTTP (service path not chosen yet)" {
		t.Errorf("before the handshake: %q", got)
	}
	if err := c.Connect(); err != nil {
		t.Fatal(err)
	}
	if got := TransportLabel(c); got != "HTTP (on-prem, /sap/zsapfever_mcp)" {
		t.Errorf("after: %q", got)
	}
	if got := TransportLabel(recordedRFC{}); got != "RFC (ZBAPI_SAPFEVER_MCP_RFC)" {
		t.Errorf("rfc: %q", got)
	}
}

// The debug block shows the transport and the duration of the whole call,
// measured by the CLI manager.
func TestDebugHeaderTransportAndDuration(t *testing.T) {
	conn := slowRFC{answeringRFC{data: `[{"name":"RESULT","value":"{\"rows\":3}"}]`}}
	sm := NewSAPManager(conn)
	tm := NewTemplateManager(nil)
	rm := NewRuntimeManager(tm, t.TempDir(), sm)
	rt := classRuntime("cls")
	rt.Template.SAPMethod = ToolMethod
	if err := rm.SaveToolRuntime(rt); err != nil {
		t.Fatal(err)
	}
	cm := NewCLIManager(tm, rm, sm, &CLIConfig{})
	resp, err := cm.ExecuteTool(&types.ToolExecutionRequest{ToolName: "cls",
		ExecutionContext: &types.ExecutionContext{ClientType: types.ClientTypeInternal, SystemID: "DEV"}})
	if err != nil || !resp.Success {
		t.Fatalf("%v %+v", err, resp)
	}
	if resp.ExecutionTime < 50 {
		t.Errorf("duration %dms does not include the 60ms call", resp.ExecutionTime)
	}
	out := cm.FormatToolExecutionOutput("cls", resp, false, true)
	for _, w := range []string{"[DEBUG] Transport: RFC (ZBAPI_SAPFEVER_MCP_RFC)", "(whole call, measured by sapf-cli)"} {
		if !strings.Contains(out, w) {
			t.Errorf("debug output lacks %q:\n%s", w, out)
		}
	}
}

type slowRFC struct{ answeringRFC }

func (s slowRFC) ExecuteABAPClassMethod(class, method string, params []sap.Parameter, debug bool) (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
	time.Sleep(60 * time.Millisecond)
	return s.answeringRFC.ExecuteABAPClassMethod(class, method, params, debug)
}
