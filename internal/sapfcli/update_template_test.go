// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/managers"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/spf13/cobra"
)

func findCmd(t *testing.T, path ...string) *cobra.Command {
	t.Helper()
	c, _, err := rootCmd.Find(path)
	if err != nil || c.Name() != path[len(path)-1] {
		t.Fatalf("command %v not found: %v", path, err)
	}
	return c
}

// tool update and resource update take the template flags of create;
// --source-file is optional.
func TestUpdateCommandsTakeTemplateFlags(t *testing.T) {
	for _, obj := range []string{"tool", "resource"} {
		c := findCmd(t, obj, "update")
		for _, f := range []string{"template-file", "description", "params", "author", "version", "program", "subroutine", "source-file", "dev-class"} {
			if c.Flags().Lookup(f) == nil {
				t.Errorf("%s update has no --%s", obj, f)
			}
		}
		if ann := c.Flags().Lookup("source-file").Annotations; ann != nil && len(ann[cobra.BashCompOneRequiredFlag]) > 0 {
			t.Errorf("%s update: --source-file must be optional", obj)
		}
	}
}

func updateCmdWith(t *testing.T, flags map[string]string) *cobra.Command {
	t.Helper()
	c := &cobra.Command{Use: "update"}
	c.Flags().String("source-file", "", "")
	addUpdateTemplateFlags(c, "tool")
	for k, v := range flags {
		if err := c.Flags().Set(k, v); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func writeJSON(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "t.json")
	if err := os.WriteFile(p, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMergedToolTemplate(t *testing.T) {
	recordsSetup(t, SystemInfo{BaseURL: "https://x"})
	rec := &types.DynamicToolTemplate{Type: types.ConfigTypeTool, Name: "demo", Description: "old", Version: "1.0.0",
		SAPClass: "ZCL_SF_DEMO", SAPMethod: managers.ToolMethod, SystemType: "onprem",
		Parameters: []types.DynamicParameter{{Name: "a", Type: "string"}}}

	// template file: new parameters and description; the class stays
	f := writeJSON(t, `{"name":"demo","description":"new text","version":"1.1.0","sap_class":"zcl_sf_demo","parameters":[{"name":"plant","type":"string","required":true}]}`)
	got, err := mergedToolTemplate(updateCmdWith(t, map[string]string{"template-file": f}), "demo", rec)
	if err != nil {
		t.Fatal(err)
	}
	if got.Description != "new text" || got.Version != "1.1.0" || len(got.Parameters) != 1 || got.Parameters[0].Name != "plant" ||
		got.SAPClass != "ZCL_SF_DEMO" || got.SystemType != "onprem" || got.SAPMethod == "" {
		t.Errorf("merged %+v", got)
	}
	// a template without sap_class keeps the record's class
	f = writeJSON(t, `{"description":"only text","parameters":[]}`)
	if got, err := mergedToolTemplate(updateCmdWith(t, map[string]string{"template-file": f}), "demo", rec); err != nil || got.SAPClass != "ZCL_SF_DEMO" || got.Description != "only text" {
		t.Errorf("no class in file: %v %+v", err, got)
	}
	// field flags over the record
	got, err = mergedToolTemplate(updateCmdWith(t, map[string]string{"params": "plant:string:required,limit:number", "description": "flags"}), "demo", rec)
	if err != nil || got.Description != "flags" || len(got.Parameters) != 2 || !got.Parameters[0].Required || got.Parameters[1].Required {
		t.Errorf("flags: %v %+v", err, got)
	}
	if rec.Description != "old" || len(rec.Parameters) != 1 {
		t.Error("the record template was changed in place")
	}
	// another class, a program template, --program on a class: refused
	f = writeJSON(t, `{"sap_class":"ZCL_SF_OTHER"}`)
	if _, err := mergedToolTemplate(updateCmdWith(t, map[string]string{"template-file": f}), "demo", rec); err == nil || !strings.Contains(err.Error(), "update keeps the tool's class or program") {
		t.Errorf("other class: %v", err)
	}
	f = writeJSON(t, `{"sap_program":"ZSF_DT_DEMO","sap_subroutine":"EXECUTE"}`)
	if _, err := mergedToolTemplate(updateCmdWith(t, map[string]string{"template-file": f}), "demo", rec); err == nil {
		t.Error("a program template on a class record must be refused")
	}
	if _, err := mergedToolTemplate(updateCmdWith(t, map[string]string{"program": "ZSF_DT_X"}), "demo", rec); err == nil {
		t.Error("--program on a class must be refused")
	}
	// a program record: same program passes, another is refused
	prog := &types.DynamicToolTemplate{Name: "p", Description: "d", Version: "1", SAPProgram: "ZSF_DT_P", SAPSubroutine: "EXECUTE"}
	if _, err := mergedToolTemplate(updateCmdWith(t, map[string]string{"program": "zsf_dt_p", "description": "x"}), "p", prog); err != nil {
		t.Errorf("same program: %v", err)
	}
	if _, err := mergedToolTemplate(updateCmdWith(t, map[string]string{"program": "ZSF_DT_Q"}), "p", prog); err == nil {
		t.Error("renaming the program must be refused")
	}
}

// A template-only update writes the record and nothing to SAP (the CLI
// manager here has no SAP connection at all).
func TestTemplateOnlyUpdateWritesTheRecord(t *testing.T) {
	rm := recordsSetup(t, SystemInfo{BaseURL: "https://x"})
	saveRecord(t, rm, &types.DynamicToolTemplate{Name: "demo", SAPClass: "ZCL_SF_DEMO", SAPMethod: managers.ToolMethod, SystemType: "onprem"})
	rt, _ := rm.LoadToolRuntime("demo")
	tpl, err := mergedToolTemplate(updateCmdWith(t, map[string]string{"params": "plant:string:required", "description": "new"}), "demo", rt.Template)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := cliManager.UpdateTool(&types.ToolUpdateRequest{Name: "demo", Template: tpl,
		ExecutionContext:   &types.ExecutionContext{ClientType: types.ClientTypeInternal, SystemID: "DEV"},
		DeploymentSettings: &types.DeploymentSettings{AutoDeploy: false, ObjectType: "CLAS", ObjectName: "ZCL_SF_DEMO"}})
	if err != nil || !resp.Success {
		t.Fatalf("%v %+v", err, resp)
	}
	rt, _ = rm.LoadToolRuntime("demo")
	if rt.Template.Description != "new" || len(rt.Template.Parameters) != 1 || rt.Template.SAPClass != "ZCL_SF_DEMO" || rt.Template.SystemType != "onprem" {
		t.Errorf("record %+v", rt.Template)
	}
}

// create --help describes both formats.
func TestCreateHelpCoversBothFormats(t *testing.T) {
	for _, obj := range []string{"tool", "resource"} {
		long := findCmd(t, obj, "create").Long
		for _, w := range []string{"HTTP system", "ZCL_SF_<NAME>", "INTERFACES zif_sapfever_tool", "ZIF_SAPFEVER_TOOL~EXECUTE", "$TMP", "RFC system", "CLASS_NOT_AUTHORED_OVER_RFC", obj + " import"} {
			if !strings.Contains(long, w) {
				t.Errorf("%s create --help lacks %q", obj, w)
			}
		}
	}
	if !strings.Contains(findCmd(t, "tool", "create").Long, "ZSF_DT_<NAME>") || !strings.Contains(findCmd(t, "resource", "create").Long, "ZSF_DR_<NAME>") {
		t.Error("program prefixes")
	}
	if !strings.Contains(findCmd(t, "tool", "update").Long, "nothing is sent to SAP") {
		t.Error("tool update --help")
	}
}

func TestMergedResourceTemplate(t *testing.T) {
	recordsSetup(t, SystemInfo{BaseURL: "https://x"})
	rec := &types.DynamicResourceTemplate{Type: types.ConfigTypeResource, Name: "t000_http", Description: "old", Version: "1.0.0",
		SAPClass: t000Class, SAPMethod: managers.ToolMethod, SystemType: "onprem", URI: "sap://t000_http", MIMEType: "application/json"}
	f := writeJSON(t, `{"description":"new","parameters":[{"name":"plant","type":"string"}]}`)
	c := updateCmdWith(t, map[string]string{"template-file": f, "version": "2.0.0"})
	got, err := mergedResourceTemplate(c, "t000_http", rec)
	if err != nil || got.Description != "new" || got.Version != "2.0.0" || len(got.Parameters) != 1 ||
		got.SAPClass != t000Class || got.URI != "sap://t000_http" || got.Type != types.ConfigTypeResource {
		t.Errorf("%v %+v", err, got)
	}
	f = writeJSON(t, `{"sap_class":"ZCL_SF_OTHER"}`)
	if _, err := mergedResourceTemplate(updateCmdWith(t, map[string]string{"template-file": f}), "t000_http", rec); err == nil || !strings.Contains(err.Error(), "resource 't000_http' is class "+t000Class) {
		t.Errorf("other class: %v", err)
	}
}
