// SPDX-License-Identifier: Apache-2.0

package managers

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/sapfever/sapf-cli-mcp/internal/sap"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
)

// The mock fixture class of the resource tests. ZCL_SF_RES_T000 is
// the sample resource class in backend/http/onprem-private/tools/; these tests use the name only.
const fixtureResClass = "ZCL_SF_RES_T000"

func resourceClassRuntime(name, class, systemType string) *types.DynamicResourceRuntime {
	return &types.DynamicResourceRuntime{
		Template: &types.DynamicResourceTemplate{Type: types.ConfigTypeResource, Name: name, Description: "d", Version: "1.0.0",
			SAPClass: class, SAPMethod: ToolMethod, SystemType: systemType},
		Enabled: true,
	}
}

func saveTool(t *testing.T, rm RuntimeManager, tpl *types.DynamicToolTemplate) {
	t.Helper()
	tpl.Type, tpl.Description, tpl.Version = types.ConfigTypeTool, "d", "1.0.0"
	if err := rm.SaveToolRuntime(&types.DynamicToolRuntime{Template: tpl, Enabled: true}); err != nil {
		t.Fatal(err)
	}
}

func clashCode(err error) string {
	if he, ok := httpconn.AsError(err); ok {
		return he.Code
	}
	return fmt.Sprint(err)
}

// both checks in both directions, the class compared in upper case,
// the Public variant without a delete hint, same-type behaviour unchanged.
func TestCheckRecordClaim(t *testing.T) {
	rm := NewRuntimeManager(NewTemplateManager(nil), t.TempDir(), nil)
	saveTool(t, rm, &types.DynamicToolTemplate{Name: "stock", SAPClass: "ZCL_SF_STOCK", SAPMethod: ToolMethod, SystemType: "onprem"})
	saveTool(t, rm, &types.DynamicToolTemplate{Name: "prog", SAPProgram: "ZSF_DT_PROG", SAPSubroutine: "EXECUTE"})
	saveTool(t, rm, &types.DynamicToolTemplate{Name: "pubtool", SAPClass: "ZCL_SF_PUBTOOL", SAPMethod: ToolMethod, SystemType: "public"})
	if err := rm.SaveResourceRuntime(resourceClassRuntime("t000_http", fixtureResClass, "onprem")); err != nil {
		t.Fatal(err)
	}
	if err := rm.SaveResourceRuntime(resourceClassRuntime("pubres", "ZCL_SF_PUBRES", "public")); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name  string
		claim RecordClaim
		code  string
		text  string
	}{
		{"new resource, tool holds the name", RecordClaim{Type: "resource", Name: "stock", Kind: ToolKindClass, Class: "ZCL_SF_OTHER"},
			httpconn.CodeToolNameClash, "the name 'stock' is already used on this machine by a tool (class (on-prem HTTP)).\nTools and resources share one list of names. Choose another name for the resource, or remove the tool with: sapf-cli tool delete stock"},
		{"new tool, resource holds the name", RecordClaim{Type: "tool", Name: "t000_http", Kind: ToolKindClass, Class: "ZCL_SF_X"},
			httpconn.CodeToolNameClash, "the name 't000_http' is already used on this machine by a resource (class (on-prem HTTP)).\nTools and resources share one list of names. Choose another name for the tool, or remove the resource with: sapf-cli resource delete t000_http"},
		{"new resource on a program tool name", RecordClaim{Type: "resource", Name: "prog", Kind: ToolKindProgram},
			httpconn.CodeToolNameClash, "by a tool (program (RFC))."},
		{"new tool, Public resource holds the name: no delete hint", RecordClaim{Type: "tool", Name: "pubres", Kind: ToolKindClass, Class: "ZCL_SF_Y"},
			httpconn.CodeToolNameClash, "Choose another name for the tool."},
		{"new tool, resource holds the class (lower case)", RecordClaim{Type: "tool", Name: "materials", Kind: ToolKindClass, Class: strings.ToLower(fixtureResClass)},
			httpconn.CodeClassNameClash, "class ZCL_SF_RES_T000 is already registered on this machine as resource 't000_http'.\nA class can be a tool or a resource, not both. Use another class name (ZCL_SF_..., at most 30 characters), or remove the resource with: sapf-cli resource delete t000_http"},
		{"new resource, tool holds the class", RecordClaim{Type: "resource", Name: "stock_res", Kind: ToolKindClass, Class: "ZCL_SF_STOCK"},
			httpconn.CodeClassNameClash, "as tool 'stock'."},
		{"new resource, Public tool holds the class: no delete hint", RecordClaim{Type: "resource", Name: "r2", Kind: ToolKindClass, Class: "ZCL_SF_PUBTOOL"},
			httpconn.CodeClassNameClash, "Use another class name (ZCL_SF_..., at most 30 characters)."},
		{"same type, other kind: the existing same-type text", RecordClaim{Type: "tool", Name: "prog", Kind: ToolKindClass, Class: "ZCL_SF_PROG"},
			httpconn.CodeToolNameClash, "a tool named 'prog' already exists on this machine as a program (RFC) tool."},
		{"same type, other system type", RecordClaim{Type: "tool", Name: "stock", Kind: ToolKindClass, Class: "ZCL_SF_STOCK", SystemType: "public"},
			httpconn.CodeToolNameClash, "a tool named 'stock' already exists"},
		{"same type, same kind and type: an update", RecordClaim{Type: "tool", Name: "stock", Kind: ToolKindClass, Class: "ZCL_SF_STOCK", SystemType: "onprem"}, "", ""},
		{"two tools on one class are not refused", RecordClaim{Type: "tool", Name: "stock2", Kind: ToolKindClass, Class: "ZCL_SF_STOCK"}, "", ""},
		{"a program is compared by name only", RecordClaim{Type: "resource", Name: "free", Kind: ToolKindProgram}, "", ""},
		{"free name and class", RecordClaim{Type: "resource", Name: "fresh", Kind: ToolKindClass, Class: "ZCL_SF_FRESH"}, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckRecordClaim(rm, tc.claim)
			if tc.code == "" {
				if err != nil {
					t.Fatalf("want no error, got %v", err)
				}
				return
			}
			if clashCode(err) != tc.code {
				t.Fatalf("want %s, got %v", tc.code, err)
			}
			if !strings.Contains(err.Error(), tc.text) {
				t.Errorf("text:\n%s\nwant to contain:\n%s", err.Error(), tc.text)
			}
			if strings.HasSuffix(tc.text, "the tool.") || strings.HasSuffix(tc.text, "characters).") {
				if strings.Contains(err.Error(), "delete") {
					t.Errorf("a Public record has no delete hint: %s", err.Error())
				}
			}
		})
	}
}

// The name check runs before the class check: a claim that clashes on both
// gives TOOL_NAME_CLASH.
func TestNameCheckComesFirst(t *testing.T) {
	rm := NewRuntimeManager(NewTemplateManager(nil), t.TempDir(), nil)
	if err := rm.SaveResourceRuntime(resourceClassRuntime("t000_http", fixtureResClass, "onprem")); err != nil {
		t.Fatal(err)
	}
	err := CheckRecordClaim(rm, RecordClaim{Type: "tool", Name: "t000_http", Kind: ToolKindClass, Class: fixtureResClass})
	if clashCode(err) != httpconn.CodeToolNameClash {
		t.Fatalf("got %v", err)
	}
	if MCPErrorText(err) != "TOOL_NAME_CLASH: the name 't000_http' is already used on this machine by a resource (class (on-prem HTTP))." {
		t.Errorf("MCP text: %q", MCPErrorText(err))
	}
}

// MCP sap_create_tool / sap_create_resource: the checks refuse before any
// request to SAP or ADT.
func TestMCPCreateRefusesClashesBeforeAnyRequest(t *testing.T) {
	mm, rm := newHTTPMCP(t, "onprem", ToolKindClass)
	if err := rm.SaveResourceRuntime(resourceClassRuntime("t000_http", fixtureResClass, "onprem")); err != nil {
		t.Fatal(err)
	}
	ctx := &types.ExecutionContext{ClientType: types.ClientTypeInternal, SystemID: "DEV"}

	_, err := mm.CreateTool(&types.ToolCreationRequest{Template: classRuntime("t000_http").Template, SourceCode: "x", ExecutionContext: ctx})
	if clashCode(err) != httpconn.CodeToolNameClash {
		t.Fatalf("tool on a resource name: %v", err)
	}
	if he, _ := httpconn.AsError(err); he.System != "DEV" {
		t.Errorf("system %q", he.System)
	}

	tpl := classRuntime("materials").Template
	tpl.SAPClass = fixtureResClass
	_, err = mm.CreateTool(&types.ToolCreationRequest{Template: tpl, SourceCode: "x", ExecutionContext: ctx})
	if clashCode(err) != httpconn.CodeClassNameClash {
		t.Fatalf("tool on a resource class: %v", err)
	}

	if err := rm.SaveToolRuntime(classRuntime("stock")); err != nil {
		t.Fatal(err)
	}
	_, err = mm.CreateResource(&types.ResourceCreationRequest{Template: resourceClassRuntime("stock", "ZCL_SF_NEW", "").Template, SourceCode: "x", ExecutionContext: ctx})
	if clashCode(err) != httpconn.CodeToolNameClash {
		t.Fatalf("resource on a tool name: %v", err)
	}
	_, err = mm.CreateResource(&types.ResourceCreationRequest{Template: resourceClassRuntime("stock_res", "zcl_sf_stock", "").Template, SourceCode: "x", ExecutionContext: ctx})
	if clashCode(err) != httpconn.CodeClassNameClash {
		t.Fatalf("resource on a tool class: %v", err)
	}
}

// Resources register by kind and system type, like tools.
func TestRegisterAllResourcesFiltersByKindAndSystemType(t *testing.T) {
	deployed := map[string]types.SystemDeploymentStatus{"DEV": {Status: "DEPLOYED", SystemID: "DEV"}}
	save := func(rm RuntimeManager) {
		for _, rt := range []*types.DynamicResourceRuntime{
			resourceClassRuntime("onp", fixtureResClass, "onprem"),
			resourceClassRuntime("pub", "ZCL_SF_PUB", "public"),
			resourceClassRuntime("any", "ZCL_SF_ANY", ""),
			{Template: &types.DynamicResourceTemplate{Type: types.ConfigTypeResource, Name: "prg", Description: "d", Version: "1.0.0",
				SAPProgram: "ZSF_DR_PRG", SAPSubroutine: "EXECUTE"}, Enabled: true},
		} {
			rt.DeploymentStatus = deployed
			if err := rm.SaveResourceRuntime(rt); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, tc := range []struct {
		kind, sysType string
		want          string
	}{
		{ToolKindClass, "onprem", "any,onp"},
		{ToolKindClass, "public", "any,pub"},
		{"", "onprem", "any,onp,prg"}, // an RFC server: programs and on-prem classes
	} {
		mm, rm := newHTTPMCP(t, "onprem", tc.kind)
		mm.(*mcpManager).config.SystemType = tc.sysType
		save(rm)
		if err := mm.RegisterAllResources(types.ClientTypeInternal); err != nil {
			t.Fatal(err)
		}
		got, _ := mm.GetRegisteredResources()
		var names []string
		for _, g := range got {
			names = append(names, g.Template.Name)
		}
		sortStrings(names)
		if strings.Join(names, ",") != tc.want {
			t.Errorf("kind %q type %s: got %v want %s", tc.kind, tc.sysType, names, tc.want)
		}
	}
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// Ten concurrent reads of a class resource over the mock HTTP service each get
// a result.
func TestMCPResourceReadsConcurrently(t *testing.T) {
	mm, rm := newHTTPMCP(t, "onprem", ToolKindClass)
	rt := resourceClassRuntime("t000_http", fixtureResClass, "onprem")
	if err := rm.SaveResourceRuntime(rt); err != nil {
		t.Fatal(err)
	}
	if err := mm.RegisterResource(rt); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan string, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			out, err := mm.ExecuteResource(context.Background(), &types.ResourceExecutionRequest{
				ResourceName:     "t000_http",
				Parameters:       map[string]interface{}{"n": fmt.Sprint(i)},
				ExecutionContext: &types.ExecutionContext{ClientType: types.ClientTypeInternal, SystemID: "DEV"},
			})
			if err != nil || !strings.Contains(out, "rows") {
				errs <- fmt.Sprintf("read %d: %v %q", i, err, out)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
}

// A resource class is created and updated through the class author (fake
// ADT), never through the util, and the record is written as a resource.
func TestCLIManagerAuthorsResourceClasses(t *testing.T) {
	m := newHTTPMock(t, "onprem")
	real, err := httpconn.New(m.cfg())
	if err != nil {
		t.Fatal(err)
	}
	defer real.Close()
	stub := &stubAuthor{Conn: real}
	stub.create = okAnswer(sap.ZBAPIMessage{Type: "S", Message: "created"})
	stub.update = okAnswer(sap.ZBAPIMessage{Type: "S", Message: "updated"})
	stub.check = okAnswer()
	sm := NewSAPManager(stub)
	tm := NewTemplateManager(nil)
	rm := NewRuntimeManager(tm, t.TempDir(), sm)
	cm := NewCLIManager(tm, rm, sm, &CLIConfig{})

	tpl := resourceClassRuntime("t000_http", fixtureResClass, "onprem").Template
	ctx := &types.ExecutionContext{ClientType: types.ClientTypeInternal, SystemID: "DEV"}
	src := "CLASS zcl_sf_res_t000 DEFINITION.\nENDCLASS.\n"
	ds := &types.DeploymentSettings{AutoDeploy: true, ObjectType: "CLAS", ObjectName: fixtureResClass, DevClass: "$TMP"}
	resp, err := cm.CreateResource(&types.ResourceCreationRequest{Template: tpl, SourceCode: src, DeploymentSettings: ds, ExecutionContext: ctx})
	if err != nil || !resp.Success {
		t.Fatalf("create: %v %+v", err, resp)
	}
	upd, err := cm.UpdateResource(&types.ResourceUpdateRequest{Name: "t000_http", SourceCode: &src, DeploymentSettings: ds, ExecutionContext: ctx})
	if err != nil || !upd.Success {
		t.Fatalf("update: %v %+v", err, upd)
	}
	calls := strings.Join(stub.calls, ",")
	if !strings.Contains(calls, "create "+fixtureResClass) || !strings.Contains(calls, "update "+fixtureResClass) {
		t.Errorf("author calls %v", stub.calls)
	}
	if m.body["create"] != "" || m.body["update"] != "" {
		t.Error("nothing may be sent to the HTTP service for authoring")
	}
	rt, err := rm.LoadToolRuntime("t000_http")
	if err != nil || rt.Template.Type != types.ConfigTypeResource || rt.Template.SAPClass != fixtureResClass {
		t.Fatalf("record: %v %+v", err, rt)
	}
}

// a record with an unknown type or system_type is skipped, never
// read as a program, with one pinned warning per file.
func TestUnknownRecordValuesAreSkippedWithOneWarning(t *testing.T) {
	var buf strings.Builder
	old := recordWarnings
	recordWarnings = &buf
	defer func() { recordWarnings = old }()
	warnedRecords = sync.Map{}

	rm := NewRuntimeManager(NewTemplateManager(nil), t.TempDir(), nil)
	saveTool(t, rm, &types.DynamicToolTemplate{Name: "ok", SAPClass: "ZCL_SF_OK", SAPMethod: ToolMethod})
	bad := &types.DynamicToolTemplate{Name: "weird", Description: "d", Version: "1.0.0", Type: "widget", SAPProgram: "ZSF_DT_WEIRD", SAPSubroutine: "EXECUTE"}
	if err := rm.SaveToolRuntime(&types.DynamicToolRuntime{Template: bad, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	cloud := &types.DynamicToolTemplate{Name: "cloudy", Description: "d", Version: "1.0.0", Type: types.ConfigTypeTool, SAPClass: "ZCL_SF_CLOUDY", SAPMethod: ToolMethod, SystemType: "cloud"}
	if err := rm.SaveToolRuntime(&types.DynamicToolRuntime{Template: cloud, Enabled: true}); err != nil {
		t.Fatal(err)
	}

	list, err := rm.ListToolRuntimes(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tools) != 1 || list.Tools[0].Name != "ok" {
		t.Errorf("listed %+v", list.Tools)
	}
	_, _ = rm.ListResourceRuntimes(nil)                                                     // the same files again: no second warning
	_ = CheckRecordClaim(rm, RecordClaim{Type: "tool", Name: "weird", Kind: ToolKindClass}) // skipped: no clash
	want := "Warning: skipped ~/.sapfever/cloudy.json: unknown system_type 'cloud'.\n" +
		"Warning: skipped ~/.sapfever/weird.json: unknown type 'widget'.\n"
	if buf.String() != want {
		t.Errorf("warnings:\n%s\nwant:\n%s", buf.String(), want)
	}
}

// A deployment-status (or metrics) update of a resource record keeps its uri
// and mime_type: the record must not be saved back as a tool.
func TestDeploymentStatusKeepsResourceURI(t *testing.T) {
	dir := t.TempDir()
	rm := NewRuntimeManager(NewTemplateManager(nil), dir, nil)
	rt := resourceClassRuntime("t000_http", fixtureResClass, "onprem")
	rt.URI, rt.MIMEType = "sap://t000_http", "application/json"
	if err := rm.SaveResourceRuntime(rt); err != nil {
		t.Fatal(err)
	}
	if err := rm.UpdateDeploymentStatus("t000_http", "DEV", types.SystemDeploymentStatus{SystemID: "DEV", Status: "DEPLOYED"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "t000_http.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"uri": "sap://t000_http"`) || !strings.Contains(string(raw), `"mime_type": "application/json"`) || !strings.Contains(string(raw), `"DEPLOYED"`) {
		t.Errorf("record after the status update:\n%s", raw)
	}
}

// Records written by an older release are keyed "SID-CLIENT", often several per
// SID. A SID-only system ID finds them all; the newest DEPLOYED entry wins.
func TestDeploymentForLegacyKeys(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m := map[string]types.SystemDeploymentStatus{
		"AAA-000": {Status: "DEPLOYED", LastDeployment: t0, Version: "old"},
		"AAA-001": {Status: "DEPLOYED", LastDeployment: t0.Add(time.Hour), Version: "new"},
		"AAA-100": {Status: "FAILED", LastDeployment: t0.Add(48 * time.Hour)},
		"BBB":     {Status: "FAILED", LastDeployment: t0},
		"CCC-100": {Status: "DEPLOYED", LastDeployment: t0},
	}
	if s, ok := deploymentFor(m, "AAA"); !ok || s.Version != "new" {
		t.Errorf("several legacy keys: %v %v", s, ok)
	}
	if s, ok := deploymentFor(m, "BBB"); !ok || s.Status != "FAILED" {
		t.Errorf("exact key: %v %v", s, ok)
	}
	if s, ok := deploymentFor(m, "CCC-100"); !ok || s.Status != "DEPLOYED" {
		t.Errorf("legacy id asked by its old id: %v %v", s, ok)
	}
	if _, ok := deploymentFor(m, "DDD"); ok {
		t.Error("unknown system matched")
	}
	m["AAA"] = types.SystemDeploymentStatus{Status: "DEPLOYED", LastDeployment: t0.Add(time.Hour), Version: "sid"}
	if s, _ := deploymentFor(m, "AAA"); s.Version != "sid" {
		t.Errorf("on a tie the plain SID key wins: %v", s)
	}
	if len(m) != 6 {
		t.Error("read must not change the record")
	}
}

func TestSidKey(t *testing.T) {
	for in, want := range map[string]string{"DEV": "DEV", "DEV-100": "DEV", "MYSYSTEM": "MYSYSTEM", " QAS ": "QAS"} {
		if got := sidKey(in); got != want {
			t.Errorf("sidKey(%q) = %q, want %q", in, got, want)
		}
	}
}
