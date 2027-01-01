// SPDX-License-Identifier: Apache-2.0

package managers

import (
	"testing"
	"time"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
)

// Ruling: an import, create or update on one system never removes another
// system's registration; deployment history is per tool/resource across systems.
// Hermetic: the runtime store is a t.TempDir() (NewRuntimeManager takes the dir).

func newRM(t *testing.T) RuntimeManager {
	t.Helper()
	return NewRuntimeManager(NewTemplateManager(nil), t.TempDir(), nil)
}

func toolTpl() *types.DynamicToolTemplate {
	return &types.DynamicToolTemplate{Type: types.ConfigTypeTool, Name: "demo", Version: "1.0.0", Description: "d",
		SAPClass: "ZCL_SF_DEMO", SAPMethod: ToolMethod}
}

func resTpl() *types.DynamicResourceTemplate {
	return &types.DynamicResourceTemplate{Type: types.ConfigTypeResource, Name: "res", Version: "1.0.0", Description: "d",
		URI: "sapfever://res", MIMEType: "application/json", SAPClass: "ZCL_SF_RES", SAPMethod: ToolMethod}
}

// importTool mirrors the CLI import path: CreateToolRuntime with AutoDeploy
// false, then UpdateDeploymentStatus for the current system.
func importTool(t *testing.T, rm RuntimeManager, sys, version string) {
	t.Helper()
	tpl := toolTpl()
	tpl.Version = version
	resp, err := rm.CreateToolRuntime(&types.ToolCreationRequest{
		Template:           tpl,
		DeploymentSettings: &types.DeploymentSettings{AutoDeploy: false},
		ExecutionContext:   &types.ExecutionContext{ClientType: types.ClientTypeInternal, SystemID: sys, UserID: "u"},
	})
	if err != nil || !resp.Success {
		t.Fatalf("create on %s: %v %+v", sys, err, resp)
	}
	st := types.SystemDeploymentStatus{SystemID: sys, Status: "DEPLOYED", Version: version, LastDeployment: time.Now()}
	if err := rm.UpdateDeploymentStatus("demo", sys, st); err != nil {
		t.Fatal(err)
	}
}

func importResource(t *testing.T, rm RuntimeManager, sys, version string) {
	t.Helper()
	tpl := resTpl()
	tpl.Version = version
	resp, err := rm.CreateResourceRuntime(&types.ResourceCreationRequest{
		Template:           tpl,
		DeploymentSettings: &types.DeploymentSettings{AutoDeploy: false},
		ExecutionContext:   &types.ExecutionContext{ClientType: types.ClientTypeInternal, SystemID: sys, UserID: "u"},
	})
	if err != nil || !resp.Success {
		t.Fatalf("create on %s: %v %+v", sys, err, resp)
	}
	st := types.SystemDeploymentStatus{SystemID: sys, Status: "DEPLOYED", Version: version, LastDeployment: time.Now()}
	if err := rm.UpdateDeploymentStatus("res", sys, st); err != nil {
		t.Fatal(err)
	}
}

func toolStatus(t *testing.T, rm RuntimeManager) map[string]types.SystemDeploymentStatus {
	t.Helper()
	rt, err := rm.LoadToolRuntime("demo")
	if err != nil {
		t.Fatal(err)
	}
	return rt.DeploymentStatus
}

func resStatus(t *testing.T, rm RuntimeManager) map[string]types.SystemDeploymentStatus {
	t.Helper()
	rt, err := rm.LoadResourceRuntime("res")
	if err != nil {
		t.Fatal(err)
	}
	return rt.DeploymentStatus
}

func wantSystems(t *testing.T, got map[string]types.SystemDeploymentStatus, systems ...string) {
	t.Helper()
	if len(got) != len(systems) {
		t.Errorf("DeploymentStatus has %d entries, want %d (%v)", len(got), len(systems), systems)
	}
	for _, s := range systems {
		if _, ok := got[s]; !ok {
			t.Errorf("registration for system %q was lost; have %v", s, got)
		}
	}
}

func TestToolImportOnTwoSystemsKeepsBoth(t *testing.T) {
	for _, order := range [][2]string{{"A-001", "B-001"}, {"B-001", "A-001"}} {
		rm := newRM(t)
		importTool(t, rm, order[0], "1.0.0")
		importTool(t, rm, order[1], "1.0.0")
		wantSystems(t, toolStatus(t, rm), "A-001", "B-001")
	}
}

func TestToolReimportSameSystemUpdatesOnlyThatEntry(t *testing.T) {
	rm := newRM(t)
	importTool(t, rm, "A-001", "1.0.0")
	importTool(t, rm, "B-001", "1.0.0")
	bBefore := toolStatus(t, rm)["B-001"]
	importTool(t, rm, "A-001", "2.0.0")
	got := toolStatus(t, rm)
	wantSystems(t, got, "A-001", "B-001")
	if got["A-001"].Version != "2.0.0" {
		t.Errorf("A version = %q, want 2.0.0", got["A-001"].Version)
	}
	if got["B-001"].Version != "1.0.0" || !got["B-001"].LastDeployment.Equal(bBefore.LastDeployment) {
		t.Errorf("B entry changed by a re-import on A: %+v", got["B-001"])
	}
}

func TestToolAutoDeployCreateKeepsOtherSystems(t *testing.T) {
	rm := newRM(t)
	importTool(t, rm, "A-001", "1.0.0")
	resp, err := rm.CreateToolRuntime(&types.ToolCreationRequest{
		Template:           toolTpl(),
		DeploymentSettings: &types.DeploymentSettings{AutoDeploy: true},
		ExecutionContext:   &types.ExecutionContext{ClientType: types.ClientTypeInternal, SystemID: "B-001", UserID: "u"},
	})
	if err != nil || !resp.Success {
		t.Fatal(err, resp)
	}
	wantSystems(t, toolStatus(t, rm), "A-001", "B-001")
}

func TestToolUpdateKeepsAllSystems(t *testing.T) {
	rm := newRM(t)
	importTool(t, rm, "A-001", "1.0.0")
	importTool(t, rm, "B-001", "1.0.0")
	tpl := toolTpl()
	tpl.Description = "changed"
	resp, err := rm.UpdateToolRuntime(&types.ToolUpdateRequest{Name: "demo", Template: tpl,
		ExecutionContext: &types.ExecutionContext{ClientType: types.ClientTypeInternal, SystemID: "A-001"}})
	if err != nil || !resp.Success {
		t.Fatal(err, resp)
	}
	wantSystems(t, toolStatus(t, rm), "A-001", "B-001")
}

func TestResourceImportOnTwoSystemsKeepsBoth(t *testing.T) {
	for _, order := range [][2]string{{"A-001", "B-001"}, {"B-001", "A-001"}} {
		rm := newRM(t)
		importResource(t, rm, order[0], "1.0.0")
		importResource(t, rm, order[1], "1.0.0")
		wantSystems(t, resStatus(t, rm), "A-001", "B-001")
	}
}

func TestResourceReimportSameSystemUpdatesOnlyThatEntry(t *testing.T) {
	rm := newRM(t)
	importResource(t, rm, "A-001", "1.0.0")
	importResource(t, rm, "B-001", "1.0.0")
	importResource(t, rm, "A-001", "2.0.0")
	got := resStatus(t, rm)
	wantSystems(t, got, "A-001", "B-001")
	if got["A-001"].Version != "2.0.0" || got["B-001"].Version != "1.0.0" {
		t.Errorf("versions A=%q B=%q, want 2.0.0 / 1.0.0", got["A-001"].Version, got["B-001"].Version)
	}
}

func TestResourceAutoDeployCreateKeepsOtherSystems(t *testing.T) {
	rm := newRM(t)
	importResource(t, rm, "A-001", "1.0.0")
	resp, err := rm.CreateResourceRuntime(&types.ResourceCreationRequest{
		Template:           resTpl(),
		DeploymentSettings: &types.DeploymentSettings{AutoDeploy: true},
		ExecutionContext:   &types.ExecutionContext{ClientType: types.ClientTypeInternal, SystemID: "B-001", UserID: "u"},
	})
	if err != nil || !resp.Success {
		t.Fatal(err, resp)
	}
	wantSystems(t, resStatus(t, rm), "A-001", "B-001")
}

func TestResourceUpdateKeepsAllSystems(t *testing.T) {
	rm := newRM(t)
	importResource(t, rm, "A-001", "1.0.0")
	importResource(t, rm, "B-001", "1.0.0")
	tpl := resTpl()
	tpl.Description = "changed"
	resp, err := rm.UpdateResourceRuntime(&types.ResourceUpdateRequest{Name: "res", Template: tpl,
		ExecutionContext: &types.ExecutionContext{ClientType: types.ClientTypeInternal, SystemID: "A-001"}})
	if err != nil || !resp.Success {
		t.Fatal(err, resp)
	}
	wantSystems(t, resStatus(t, rm), "A-001", "B-001")
}
