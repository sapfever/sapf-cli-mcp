// SPDX-License-Identifier: Apache-2.0

package managers

import (
	"context"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/sapfever/sapf-cli-mcp/internal/sap"
)

// answeringRFC returns one recorded ZBAPI answer (data plus messages) for every
// class and program call, decoded by the real RFC decoder.
type answeringRFC struct {
	sap.ConnectionInterface
	data string
	msgs []interface{}
}

func (a answeringRFC) answer(command string, params []sap.Parameter) (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
	res := map[string]interface{}{
		"ET_MESSAGES": a.msgs,
		"ET_DATA":     []interface{}{map[string]interface{}{"MSG_ID": "M1", "MSG_TYPE": "S", "DATA": a.data}},
	}
	resp, err := (&sap.Connection{}).DecodeCallResult(res, "M1", command, params, false)
	if err != nil {
		return nil, nil, err
	}
	return resp, resp.Messages, nil
}

func (a answeringRFC) ExecuteABAPClassMethod(class, method string, params []sap.Parameter, debug bool) (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
	return a.answer(class+"->"+method, params)
}

func (a answeringRFC) ExecuteABAPProgramSubroutine(program, sub string, params []sap.Parameter, debug bool) (*sap.ZBAPIResponse, []sap.ZBAPIMessage, error) {
	return a.answer(program+":"+sub, params)
}

func (answeringRFC) ExecuteCommand(string, []sap.Parameter, bool) (*sap.ZBAPIResponse, error) {
	return nil, errNotRecorded
}

func (answeringRFC) IsConnected() bool { return true }

const dataPlusEText = "Material 4711 is blocked for this plant"

// the same RFC answer, data plus an E message, fails a class
// tool (CLI Success=false, so exit 1; MCP isError) and is a success for a
// program tool (data shown, then the messages; no isError).
func TestDataPlusErrorMessageByFormat(t *testing.T) {
	conn := answeringRFC{
		data: `[{"name":"RESULT","value":"{\"rows\":3}"}]`,
		msgs: []interface{}{map[string]interface{}{"TYPE": "E", "MESSAGE": dataPlusEText}},
	}
	sm := NewSAPManager(conn)
	tm := NewTemplateManager(nil)
	rm := NewRuntimeManager(tm, t.TempDir(), sm)
	cls := classRuntime("cls")
	cls.Template.SAPMethod = ToolMethod
	prg := &types.DynamicToolRuntime{
		Template: &types.DynamicToolTemplate{Type: types.ConfigTypeTool, Name: "prg", Description: "d", Version: "1.0.0", SAPProgram: "ZSF_DT_PRG", SAPSubroutine: "EXECUTE"},
		Enabled:  true,
	}
	for _, rt := range []*types.DynamicToolRuntime{cls, prg} {
		if err := rm.SaveToolRuntime(rt); err != nil {
			t.Fatal(err)
		}
	}
	ctx := &types.ExecutionContext{ClientType: types.ClientTypeInternal, SystemID: "DEV"}
	cm := NewCLIManager(tm, rm, sm, &CLIConfig{})
	mm := NewMCPManager(rm, sm, &MCPConfig{SystemID: "DEV", DefaultSystem: "DEV"})
	for _, rt := range []*types.DynamicToolRuntime{cls, prg} {
		if err := mm.RegisterTool(rt); err != nil {
			t.Fatal(err)
		}
	}

	// class: fails
	resp, err := cm.ExecuteTool(&types.ToolExecutionRequest{ToolName: "cls", ExecutionContext: ctx})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Success || !strings.Contains(resp.Error, dataPlusEText) {
		t.Errorf("CLI class: success=%v error=%q", resp.Success, resp.Error)
	}
	res, err := mm.ExecuteTool(context.Background(), &types.ToolExecutionRequest{ToolName: "cls", ExecutionContext: ctx})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError || !strings.Contains(res.Content[0].(mcp.TextContent).Text, dataPlusEText) {
		t.Errorf("MCP class: isError=%v %+v", res.IsError, res.Content)
	}

	// program: success, data then messages
	resp, err = cm.ExecuteTool(&types.ToolExecutionRequest{ToolName: "prg", ExecutionContext: ctx})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Success {
		t.Fatalf("CLI program: %q", resp.Error)
	}
	out := cm.FormatToolExecutionOutput("prg", resp, false, false)
	iData, iMsg := strings.Index(out, "rows"), strings.Index(out, dataPlusEText)
	if iData < 0 || iMsg < 0 || iMsg < iData {
		t.Errorf("CLI program output (data, then the message):\n%s", out)
	}
	res, err = mm.ExecuteTool(context.Background(), &types.ToolExecutionRequest{ToolName: "prg", ExecutionContext: ctx})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError || !strings.Contains(res.Content[0].(mcp.TextContent).Text, dataPlusEText) {
		t.Errorf("MCP program: isError=%v %+v", res.IsError, res.Content)
	}
}
