// SPDX-License-Identifier: Apache-2.0

package managers

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/sapfever/sapf-cli-mcp/internal/sap"
)

const missingClassText = "Class ZCL_SF_NONE does not exist or cannot be instantiated"

// recordedRFC answers every class call with the recorded answer of the fixed
// ZBAPI_SAPFEVER_MCP_RFC for a missing class, decoded by the real decoder.
type recordedRFC struct{ sap.ConnectionInterface }

func (recordedRFC) ExecuteABAPClassMethod(class, method string, params []sap.Parameter, debug bool) (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
	answer := map[string]interface{}{
		"ET_MESSAGES": []interface{}{map[string]interface{}{"TYPE": "E", "MESSAGE": missingClassText}},
		"ET_DATA": []interface{}{map[string]interface{}{
			"MSG_ID": "M1", "MSG_TYPE": "S",
			"DATA": `{"STATUS":"success","DATA":{"STATUS":"error","ERROR":"` + missingClassText + `","CLASS":"ZCL_SF_NONE","METHOD":"ZIF_SAPFEVER_TOOL~EXECUTE"}}`,
		}},
	}
	resp, err := (&sap.Connection{}).DecodeCallResult(answer, "M1", class+"->"+method, params, debug)
	if err != nil {
		return nil, nil, err // as the real ExecuteABAPClassMethod
	}
	return resp, resp.Messages, nil
}

func (recordedRFC) IsConnected() bool { return true }

// ExecuteCommand: only the recorded class call is answered.
func (recordedRFC) ExecuteCommand(command string, params []sap.Parameter, debug bool) (*sap.ZBAPIResponse, error) {
	return nil, errNotRecorded
}

var errNotRecorded = errors.New("not recorded")

// H-27 over RFC: the CLI's tool execute and the MCP call both fail with the E
// text for the fixed module's missing-class answer.
func TestRFCMissingClassIsAFailureInCLIAndMCP(t *testing.T) {
	sm := NewSAPManager(recordedRFC{})
	tm := NewTemplateManager(nil)
	rm := NewRuntimeManager(tm, t.TempDir(), sm)
	rt := classRuntime("none")
	rt.Template.SAPClass, rt.Template.SAPMethod = "ZCL_SF_NONE", ToolMethod
	if err := rm.SaveToolRuntime(rt); err != nil {
		t.Fatal(err)
	}
	ctx := &types.ExecutionContext{ClientType: types.ClientTypeInternal, SystemID: "DEV"}

	cm := NewCLIManager(tm, rm, sm, &CLIConfig{})
	resp, err := cm.ExecuteTool(&types.ToolExecutionRequest{ToolName: "none", ExecutionContext: ctx})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Success || !strings.Contains(resp.Error, missingClassText) {
		t.Errorf("CLI: success=%v error=%q (runExecuteDynamicTool exits non-zero only when Success is false)", resp.Success, resp.Error)
	}

	mm := NewMCPManager(rm, sm, &MCPConfig{SystemID: "DEV", DefaultSystem: "DEV"})
	if err := mm.RegisterTool(rt); err != nil {
		t.Fatal(err)
	}
	res, err := mm.ExecuteTool(context.Background(), &types.ToolExecutionRequest{ToolName: "none", ExecutionContext: ctx})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError {
		t.Fatalf("MCP: isError=false, content %+v", res.Content)
	}
	if txt, ok := res.Content[0].(mcp.TextContent); !ok || !strings.Contains(txt.Text, missingClassText) {
		t.Errorf("MCP text: %+v", res.Content)
	}
}
