// SPDX-License-Identifier: Apache-2.0

package managers

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/classauthor"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
)

func newHTTPMCP(t *testing.T, systemType, kind string) (MCPManager, RuntimeManager) {
	t.Helper()
	m := newHTTPMock(t, systemType)
	sm, sess, _, err := CreateSAPManagerAndHTTPConnection(m.cfg(), classauthor.Options{}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sess.Close)
	tm := NewTemplateManager(nil)
	rm := NewRuntimeManager(tm, t.TempDir(), sm)
	mm := NewMCPManager(rm, sm, &MCPConfig{SystemID: "DEV", DefaultSystem: "DEV", ToolKind: kind})
	return mm, rm
}

func classRuntime(name string) *types.DynamicToolRuntime {
	return &types.DynamicToolRuntime{
		Template: &types.DynamicToolTemplate{Type: types.ConfigTypeTool, Name: name, Description: "d", Version: "1.0.0",
			SAPClass: "ZCL_SF_" + strings.ToUpper(name), SAPMethod: "EXECUTE"},
		Enabled: true,
	}
}

// H-14 / H-15: a class tool runs over HTTP through the MCP manager, and ten
// concurrent calls each get a result.
func TestMCPManagerRunsClassToolsConcurrently(t *testing.T) {
	mm, _ := newHTTPMCP(t, "onprem", ToolKindClass)
	rt := classRuntime("demo")
	if err := mm.RegisterTool(rt); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan string, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			res, err := mm.ExecuteTool(context.Background(), &types.ToolExecutionRequest{
				ToolName:         "demo",
				Parameters:       map[string]interface{}{"n": fmt.Sprint(i)},
				ExecutionContext: &types.ExecutionContext{ClientType: types.ClientTypeInternal, SystemID: "DEV"},
			})
			if err != nil || res == nil || res.IsError {
				errs <- fmt.Sprintf("call %d: %v %+v", i, err, res)
				return
			}
			if txt, ok := res.Content[0].(mcp.TextContent); !ok || !strings.Contains(txt.Text, "rows") {
				errs <- fmt.Sprintf("call %d: unexpected content %+v", i, res.Content)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
}

// The kind filter: a server registers only the tools of its own kind.
func TestRegisterAllToolsFiltersByKind(t *testing.T) {
	for _, tc := range []struct{ kind, want string }{{ToolKindClass, "cls"}, {ToolKindProgram, "prg"}, {"", "both"}} {
		mm, rm := newHTTPMCP(t, "onprem", tc.kind)
		for _, rt := range []*types.DynamicToolRuntime{classRuntime("cls"), {
			Template: &types.DynamicToolTemplate{Type: types.ConfigTypeTool, Name: "prg", Description: "d", Version: "1.0.0", SAPProgram: "ZSF_DT_PRG", SAPSubroutine: "EXECUTE"},
			Enabled:  true,
		}} {
			rt.DeploymentStatus = map[string]types.SystemDeploymentStatus{"DEV": {Status: "DEPLOYED", SystemID: "DEV"}}
			if err := rm.SaveToolRuntime(rt); err != nil {
				t.Fatal(err)
			}
		}
		if err := mm.RegisterAllTools(types.ClientTypeInternal); err != nil {
			t.Fatal(err)
		}
		got, _ := mm.GetRegisteredTools()
		var names []string
		for _, g := range got {
			names = append(names, g.Template.Name)
		}
		switch tc.want {
		case "both":
			if len(names) != 2 {
				t.Errorf("no filter: %v", names)
			}
		default:
			if len(names) != 1 || names[0] != tc.want {
				t.Errorf("kind %s: got %v want [%s]", tc.kind, names, tc.want)
			}
		}
	}
}

// A class tool is created and updated through ADT; on a Public system both
// are refused with the typed text, unchanged.
func TestMCPManagerClassAuthoringRefusedOnPublicUnwrapped(t *testing.T) {
	mm, rm := newHTTPMCP(t, "public", ToolKindClass)
	src := "CLASS zcl_sf_demo DEFINITION.\nENDCLASS.\n"
	resp, err := mm.CreateTool(&types.ToolCreationRequest{
		Template:         classRuntime("demo").Template,
		SourceCode:       src,
		ExecutionContext: &types.ExecutionContext{ClientType: types.ClientTypeInternal, SystemID: "DEV"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Success || !strings.HasPrefix(resp.Error, "tool 'demo' cannot be created from sapf-cli on S/4HANA Cloud Public Edition.") {
		t.Errorf("create: success=%v error=%q", resp.Success, resp.Error)
	}
	if strings.HasPrefix(resp.Error, "ABAP deployment failed") {
		t.Errorf("create reworded the typed text: %s", resp.Error)
	}

	if err := rm.SaveToolRuntime(classRuntime("demo")); err != nil {
		t.Fatal(err)
	}
	_, err = mm.UpdateTool(&types.ToolUpdateRequest{Name: "demo", SourceCode: &src,
		ExecutionContext: &types.ExecutionContext{ClientType: types.ClientTypeInternal, SystemID: "DEV"}})
	if he, ok := httpconn.AsError(err); !ok || he.Code != httpconn.CodePublicManualDeploy {
		t.Fatalf("update: want PUBLIC_MANUAL_DEPLOY unwrapped, got %v", err)
	}
}

// A class built for the other system type is not registered
// (SYSTEM_TYPE_MISMATCH); a record without a type is.
func TestRegisterAllToolsFiltersBySystemType(t *testing.T) {
	mm, rm := newHTTPMCP(t, "onprem", ToolKindClass)
	mm.(*mcpManager).config.SystemType = "onprem"
	for name, st := range map[string]string{"onp": "onprem", "pub": "public", "any": ""} {
		rt := classRuntime(name)
		rt.Template.SystemType = st
		rt.DeploymentStatus = map[string]types.SystemDeploymentStatus{"DEV": {Status: "DEPLOYED", SystemID: "DEV"}}
		if err := rm.SaveToolRuntime(rt); err != nil {
			t.Fatal(err)
		}
	}
	if err := mm.RegisterAllTools(types.ClientTypeInternal); err != nil {
		t.Fatal(err)
	}
	got, _ := mm.GetRegisteredTools()
	seen := map[string]bool{}
	for _, g := range got {
		seen[g.Template.Name] = true
	}
	if !seen["onp"] || !seen["any"] || seen["pub"] || len(seen) != 2 {
		t.Errorf("registered %v", seen)
	}
}

// Records written by older releases carry keys such as DEV-000 and DEV-001 (and
// another SID). A server for the SID DEV registers every class tool recorded
// under any DEV key, none of the others, and program tools stay hidden on HTTP.
// Reading never changes the records, and a new entry is written under the SID.
func TestRegisterAllToolsReadsLegacyDeploymentKeys(t *testing.T) {
	mm, rm := newHTTPMCP(t, "onprem", ToolKindClass)
	dep := func(keys ...string) map[string]types.SystemDeploymentStatus {
		m := map[string]types.SystemDeploymentStatus{}
		for _, k := range keys {
			m[k] = types.SystemDeploymentStatus{Status: "DEPLOYED", SystemID: k}
		}
		return m
	}
	prog := &types.DynamicToolRuntime{
		Template: &types.DynamicToolTemplate{Type: types.ConfigTypeTool, Name: "prg", Description: "d", Version: "1.0.0", SAPProgram: "ZSF_DT_PRG", SAPSubroutine: "EXECUTE"},
		Enabled:  true,
	}
	for name, keys := range map[string][]string{"both": {"DEV-000", "DEV-001"}, "one": {"DEV-100"}, "sid": {"DEV"}, "other": {"XYZ-000"}} {
		rt := classRuntime(name)
		rt.DeploymentStatus = dep(keys...)
		if err := rm.SaveToolRuntime(rt); err != nil {
			t.Fatal(err)
		}
	}
	prog.DeploymentStatus = dep("DEV-000")
	if err := rm.SaveToolRuntime(prog); err != nil {
		t.Fatal(err)
	}
	if err := mm.RegisterAllTools(types.ClientTypeInternal); err != nil {
		t.Fatal(err)
	}
	got, _ := mm.GetRegisteredTools()
	var names []string
	for _, g := range got {
		names = append(names, g.Template.Name)
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "both,one,sid" {
		t.Errorf("registered %v, want both,one,sid", names)
	}
	rt, err := rm.LoadToolRuntime("both")
	if err != nil || len(rt.DeploymentStatus) != 2 {
		t.Fatalf("read must not rewrite the record: %v %v", err, rt)
	}
	if err := rm.UpdateDeploymentStatus("both", "DEV-001", types.SystemDeploymentStatus{Status: "DEPLOYED", SystemID: "DEV-001"}); err != nil {
		t.Fatal(err)
	}
	rt, _ = rm.LoadToolRuntime("both")
	if e, ok := rt.DeploymentStatus["DEV"]; !ok || e.SystemID != "DEV" || len(rt.DeploymentStatus) != 3 {
		t.Errorf("new entry must be keyed by the SID next to the legacy keys: %v", rt.DeploymentStatus)
	}
}
