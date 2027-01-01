// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/managers"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
	"github.com/spf13/cobra"
)

// ZCL_SF_RES_T000 is the sample resource class in backend/http/onprem-private/tools/ (used by name only here).
const t000Class = "ZCL_SF_RES_T000"

func saveResource(t *testing.T, rm managers.RuntimeManager, name, class, program, sysType string) {
	t.Helper()
	tpl := &types.DynamicResourceTemplate{Type: types.ConfigTypeResource, Name: name, Description: "d", Version: "1.0.0",
		SAPClass: class, SystemType: sysType}
	if class != "" {
		tpl.SAPMethod = managers.ToolMethod
	} else {
		tpl.SAPProgram, tpl.SAPSubroutine = program, "EXECUTE"
	}
	if err := rm.SaveResourceRuntime(&types.DynamicResourceRuntime{Template: tpl, Enabled: true}); err != nil {
		t.Fatal(err)
	}
}

// cmdWithTemplate is a tool/resource sub-command with the flags refuseBeforeConnect reads.
func cmdWithTemplate(t *testing.T, parent, name string, tpl map[string]interface{}) *cobra.Command {
	t.Helper()
	c := childOf(parent, name)
	c.Flags().String("template-file", "", "")
	if tpl != nil {
		f := filepath.Join(t.TempDir(), "t.json")
		b, _ := json.Marshal(tpl)
		if err := os.WriteFile(f, b, 0644); err != nil {
			t.Fatal(err)
		}
		_ = c.Flags().Set("template-file", f)
	}
	return c
}

// before connecting: the SAP host is unreachable (nothing listens on
// it, and no connection is opened), yet create and import are refused locally.
func TestRecordChecksBeforeConnect(t *testing.T) {
	s := SystemInfo{BaseURL: "https://unreachable.invalid"}
	rm := recordsSetup(t, s)
	saveRecord(t, rm, &types.DynamicToolTemplate{Name: "stock", SAPClass: "ZCL_SF_STOCK", SAPMethod: managers.ToolMethod, SystemType: "onprem"})
	saveResource(t, rm, "t000_http", t000Class, "", "onprem")

	// resource create on a tool name
	err := refuseBeforeConnect(cmdWithTemplate(t, "resource", "create", nil), []string{"stock"})
	if code(t, err) != httpconn.CodeToolNameClash || !strings.Contains(err.Error(), "by a tool (class (on-prem HTTP))") ||
		!strings.Contains(err.Error(), "or remove the tool with: sapf-cli tool delete stock") {
		t.Errorf("resource create, name: %v", err)
	}
	// tool create on a resource name
	err = refuseBeforeConnect(cmdWithTemplate(t, "tool", "create", nil), []string{"t000_http"})
	if code(t, err) != httpconn.CodeToolNameClash || !strings.Contains(err.Error(), "by a resource (class (on-prem HTTP))") {
		t.Errorf("tool create, name: %v", err)
	}
	// tool create whose template names the resource's class (lower case)
	err = refuseBeforeConnect(cmdWithTemplate(t, "tool", "create", map[string]interface{}{"sap_class": strings.ToLower(t000Class)}), []string{"materials"})
	if code(t, err) != httpconn.CodeClassNameClash || !strings.Contains(err.Error(), "as resource 't000_http'") {
		t.Errorf("tool create, class: %v", err)
	}
	// resource import of the tool's class
	err = refuseBeforeConnect(cmdWithTemplate(t, "resource", "import", map[string]interface{}{"sap_class": "ZCL_SF_STOCK"}), []string{"stock_res"})
	if code(t, err) != httpconn.CodeClassNameClash || !strings.Contains(err.Error(), "as tool 'stock'") {
		t.Errorf("resource import, class: %v", err)
	}
	// update is not checked
	if err := refuseBeforeConnect(cmdWithTemplate(t, "resource", "update", nil), []string{"stock"}); err != nil {
		t.Errorf("update must not re-check: %v", err)
	}
	// a free name and class pass
	if err := refuseBeforeConnect(cmdWithTemplate(t, "resource", "create", nil), []string{"fresh"}); err != nil {
		t.Errorf("free: %v", err)
	}
	// --json carries the code and the config key
	he, _ := httpconn.AsError(refuseBeforeConnect(cmdWithTemplate(t, "resource", "create", nil), []string{"stock"}))
	var j struct {
		Error struct{ Code, System, Message string } `json:"error"`
	}
	if err := json.Unmarshal(he.JSON(), &j); err != nil || j.Error.Code != "TOOL_NAME_CLASH" || j.Error.System != "S1" ||
		j.Error.Message != "the name 'stock' is already used on this machine by a tool (class (on-prem HTTP))." {
		t.Errorf("json: %s", he.JSON())
	}
}

// On an RFC system create checks programs by name; a class template on RFC is
// left to the handler (CLASS_NOT_AUTHORED_OVER_RFC comes first).
func TestRecordChecksBeforeConnectOnRFC(t *testing.T) {
	s := SystemInfo{Host: "unreachable.invalid", Sysnr: "00"}
	rm := recordsSetup(t, s)
	saveResource(t, rm, "t000_http", t000Class, "", "onprem")
	err := refuseBeforeConnect(cmdWithTemplate(t, "tool", "create", nil), []string{"t000_http"})
	if code(t, err) != httpconn.CodeToolNameClash {
		t.Errorf("program tool on a resource name: %v", err)
	}
	if err := refuseBeforeConnect(cmdWithTemplate(t, "tool", "create", map[string]interface{}{"sap_class": t000Class}), []string{"x"}); err != nil {
		t.Errorf("class on RFC is the handler's refusal: %v", err)
	}
}

// A Public existing record: the clash text has no delete hint.
func TestRecordCheckPublicRecordHasNoDeleteHint(t *testing.T) {
	s := SystemInfo{BaseURL: "https://unreachable.invalid"}
	rm := recordsSetup(t, s)
	saveResource(t, rm, "pubres", "ZCL_SF_PUBRES", "", "public")
	err := refuseBeforeConnect(cmdWithTemplate(t, "tool", "create", nil), []string{"pubres"})
	if code(t, err) != httpconn.CodeToolNameClash || strings.Contains(err.Error(), "delete") ||
		!strings.HasSuffix(err.Error(), "Choose another name for the tool.") {
		t.Errorf("%v", err)
	}
}

func resourceImportTpl(class, sysType string) *types.DynamicResourceTemplate {
	return &types.DynamicResourceTemplate{Type: types.ConfigTypeResource, Version: "1.0.0", Description: "d", SAPClass: class, SAPMethod: managers.ToolMethod, SystemType: sysType}
}

func TestResourceImport(t *testing.T) {
	s := SystemInfo{BaseURL: "https://x"}
	rm := recordsSetup(t, s)
	conn = &fakeSession{sysType: "onprem", hs: &httpconn.Handshake{ToolClassesKnown: true, ToolClasses: []string{t000Class}}}

	out, _ := captureStd(t, func() {
		if err := registerImportedResource("t000_http", resourceImportTpl(strings.ToLower(t000Class), "")); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "Imported resource 't000_http' for system 'S1' (class ZCL_SF_RES_T000, on-prem).") {
		t.Errorf("output: %s", out)
	}
	rt, err := rm.LoadResourceRuntime("t000_http")
	if err != nil || rt.Template.Type != types.ConfigTypeResource || rt.Template.SystemType != "onprem" || rt.DeploymentStatus["DEV"].Status != "DEPLOYED" {
		t.Fatalf("record: %v %+v %+v", err, rt.Template, rt.DeploymentStatus)
	}

	// not deployed, wrong type, bad name: resource texts
	err = registerImportedResource("gone", resourceImportTpl("ZCL_SF_GONE", ""))
	if code(t, err) != httpconn.CodeToolNotDeployed || !strings.HasPrefix(err.Error(), "resource 'gone' is not deployed") ||
		!strings.Contains(err.Error(), "sapf-cli resource create gone") {
		t.Errorf("not deployed: %v", err)
	}
	if err := registerImportedResource("x1", resourceImportTpl(t000Class, "public")); code(t, err) != httpconn.CodeSystemTypeMismatch ||
		!strings.HasPrefix(err.Error(), "resource 'x1' was built for S/4HANA Cloud Public Edition") {
		t.Errorf("type: %v", err)
	}
	if code(t, registerImportedResource("x2", resourceImportTpl("Z_NOT_ALLOWED", ""))) != httpconn.CodeTargetNotAllowed {
		t.Error("name rule")
	}

	// cross-type: a tool import of the resource's name, and of its class
	if err := registerImportedTool("t000_http", importTpl("ZCL_SF_OTHER", "")); code(t, err) != httpconn.CodeToolNameClash ||
		!strings.Contains(err.Error(), "by a resource") {
		t.Errorf("tool import on resource name: %v", err)
	}
	if err := registerImportedTool("materials", importTpl(t000Class, "")); code(t, err) != httpconn.CodeClassNameClash {
		t.Errorf("tool import on resource class: %v", err)
	}
	// and the reverse
	saveRecord(t, rm, &types.DynamicToolTemplate{Name: "stock", SAPClass: "ZCL_SF_STOCK", SAPMethod: managers.ToolMethod, SystemType: "onprem"})
	if err := registerImportedResource("stock", resourceImportTpl("ZCL_SF_STOCK2", "")); code(t, err) != httpconn.CodeToolNameClash {
		t.Errorf("resource import on tool name: %v", err)
	}
	if err := registerImportedResource("stock_res", resourceImportTpl("zcl_sf_stock", "")); code(t, err) != httpconn.CodeClassNameClash {
		t.Errorf("resource import on tool class: %v", err)
	}
	// a Public record of another type is not removed by these refusals
	if _, err := rm.LoadToolRuntime("stock"); err != nil {
		t.Error("the existing record must stay")
	}
}

// A resource import on Public: the class is registered with its system type.
func TestResourceImportOnPublic(t *testing.T) {
	recordsSetup(t, SystemInfo{BaseURL: "https://my000000.s4hana.cloud.sap"})
	conn = &fakeSession{sysType: "public", hs: &httpconn.Handshake{}}
	out, _ := captureStd(t, func() {
		if err := registerImportedResource("pubres", resourceImportTpl("ZCL_SF_PUBRES", "")); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "(class ZCL_SF_PUBRES, Public Edition).") || !strings.Contains(out, "does not list its tool classes") {
		t.Errorf("output: %s", out)
	}
}

// Running: a program resource on HTTP is TOOL_WRONG_TRANSPORT, a class of the
// other system type is SYSTEM_TYPE_MISMATCH, an RFC system runs both kinds.
func TestCheckResourceRunnable(t *testing.T) {
	recordsSetup(t, SystemInfo{BaseURL: "https://x"})
	conn = &fakeSession{sysType: "onprem"}
	err := checkResourceRunnable("prg", &types.DynamicResourceInfo{SAPProgram: "ZSF_DR_PRG", SAPSubroutine: "EXECUTE"})
	if code(t, err) != httpconn.CodeToolWrongTransport || !strings.HasPrefix(err.Error(), "resource 'prg' is a program (RFC) resource, and system 'S1' uses HTTP, which runs class resources only.") {
		t.Errorf("program on HTTP: %v", err)
	}
	err = checkResourceRunnable("pub", &types.DynamicResourceInfo{SAPClass: "ZCL_SF_PUB", SystemType: "public"})
	if code(t, err) != httpconn.CodeSystemTypeMismatch || !strings.HasPrefix(err.Error(), "resource 'pub'") {
		t.Errorf("public class on on-prem: %v", err)
	}
	if err := checkResourceRunnable("onp", &types.DynamicResourceInfo{SAPClass: t000Class, SystemType: "onprem"}); err != nil {
		t.Errorf("on-prem class: %v", err)
	}

	recordsSetup(t, SystemInfo{Host: "h", Sysnr: "00"})
	conn = rfcSession{}
	if err := checkResourceRunnable("prg", &types.DynamicResourceInfo{SAPProgram: "ZSF_DR_PRG", SAPSubroutine: "EXECUTE"}); err != nil {
		t.Errorf("program on RFC: %v", err)
	}
	if err := checkResourceRunnable("onp", &types.DynamicResourceInfo{SAPClass: t000Class, SystemType: "onprem"}); err != nil {
		t.Errorf("class on RFC: %v", err)
	}
}

// resource init on an HTTP system writes a class template and a class
// skeleton implementing ZIF_SAPFEVER_TOOL.
func TestResourceInitOnHTTP(t *testing.T) {
	recordsSetup(t, SystemInfo{BaseURL: "https://x"})
	dir := t.TempDir()
	cmd := &cobra.Command{Use: "init"}
	for _, f := range []string{"description", "author", "version", "category", "mime-type", "program", "subroutine", "output-dir"} {
		cmd.Flags().String(f, "", "")
	}
	_ = cmd.Flags().Set("output-dir", dir)
	_ = cmd.Flags().Set("author", "me")
	captureStd(t, func() {
		if err := runInitDynamicResource("t000_http", cmd); err != nil {
			t.Fatal(err)
		}
	})
	b, err := os.ReadFile(filepath.Join(dir, "t000_http_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	var tpl map[string]interface{}
	_ = json.Unmarshal(b, &tpl)
	if tpl["sap_class"] != "ZCL_SF_T000_HTTP" || tpl["sap_method"] != managers.ToolMethod || tpl["sap_program"] != nil || tpl["type"] != "resource" {
		t.Errorf("template: %v", tpl)
	}
	src, _ := os.ReadFile(filepath.Join(dir, "t000_http.abap"))
	if !strings.Contains(string(src), "INTERFACES zif_sapfever_tool.") || strings.Contains(string(src), "FORM ") {
		t.Errorf("skeleton:\n%s", src)
	}
}

// resource list on HTTP shows class resources only.
func TestResourceListHidesProgramsOnHTTP(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	rm := managers.NewRuntimeManager(managers.NewTemplateManager(nil), filepath.Join(home, ".sapfever"), nil)
	recordsSetup(t, SystemInfo{BaseURL: "https://x"})
	if err := os.MkdirAll(filepath.Join(home, ".sapfever"), 0755); err != nil {
		t.Fatal(err)
	}
	saveResource(t, rm, "cls", t000Class, "", "onprem")
	saveResource(t, rm, "prg", "", "ZSF_DR_PRG", "")
	out, _ := captureStd(t, func() {
		if err := runListDynamicResources(&cobra.Command{Use: "list"}); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "Name: cls") || strings.Contains(out, "Name: prg") {
		t.Errorf("list on HTTP:\n%s", out)
	}
}

// init --class writes a class skeleton and template on any
// system, also on an RFC system.
func TestInitClassOnRFC(t *testing.T) {
	recordsSetup(t, SystemInfo{Host: "h", Sysnr: "00"})
	for _, tc := range []struct {
		object string
		run    func(string, *cobra.Command) error
	}{{"tool", runInitDynamicTool}, {"resource", runInitDynamicResource}} {
		dir := t.TempDir()
		cmd := &cobra.Command{Use: "init"}
		for _, f := range []string{"description", "author", "version", "category", "mime-type", "program", "subroutine", "output-dir", "params"} {
			cmd.Flags().String(f, "", "")
		}
		cmd.Flags().Bool("class", false, "")
		_ = cmd.Flags().Set("output-dir", dir)
		_ = cmd.Flags().Set("author", "me")
		_ = cmd.Flags().Set("class", "true")
		out, _ := captureStd(t, func() {
			if err := tc.run("demo", cmd); err != nil {
				t.Fatal(err)
			}
		})
		b, _ := os.ReadFile(filepath.Join(dir, "demo_template.json"))
		var tpl map[string]interface{}
		_ = json.Unmarshal(b, &tpl)
		if tpl["sap_class"] != "ZCL_SF_DEMO" || tpl["sap_method"] != managers.ToolMethod || tpl["sap_program"] != nil || tpl["system_type"] != "onprem" {
			t.Errorf("%s template: %v", tc.object, tpl)
		}
		src, _ := os.ReadFile(filepath.Join(dir, "demo.abap"))
		if !strings.Contains(string(src), "CLASS zcl_sf_demo DEFINITION") {
			t.Errorf("%s skeleton:\n%s", tc.object, src)
		}
		if !strings.Contains(out, "sapf-cli "+tc.object+" import demo --system <ID>") {
			t.Errorf("%s next steps:\n%s", tc.object, out)
		}
	}
}

// the documentation v3.10: init writes system_type with no network call: onprem for an RFC
// or dual entry, public for a Public host, none for an on-prem HTTP entry.
func TestInitSystemType(t *testing.T) {
	for _, tc := range []struct {
		s    SystemInfo
		want string
	}{
		{SystemInfo{Host: "h", Sysnr: "00"}, "onprem"},
		{SystemInfo{Host: "h", Sysnr: "00", BaseURL: "https://my000000.s4hana.cloud.sap"}, "onprem"},
		{SystemInfo{BaseURL: "https://my000000.s4hana.cloud.sap"}, "public"},
		{SystemInfo{BaseURL: "https://s4.example.com"}, ""},
	} {
		recordsSetup(t, tc.s)
		if got := initSystemType(); got != tc.want {
			t.Errorf("%+v: got %q want %q", tc.s, got, tc.want)
		}
	}
	config = nil
	if initSystemType() != "" {
		t.Error("no config: no system type")
	}
}

// tool list on HTTP counts what it shows; tool/resource get of a program on
// HTTP says it cannot run there.
func TestListCountAndCannotRunHereNote(t *testing.T) {
	rm := recordsSetup(t, SystemInfo{BaseURL: "https://x"})
	saveRecord(t, rm, &types.DynamicToolTemplate{Name: "prog", SAPProgram: "ZSF_DT_PROG", SAPSubroutine: "EXECUTE"})
	saveRecord(t, rm, &types.DynamicToolTemplate{Name: "cls", SAPClass: "ZCL_SF_CLS", SAPMethod: managers.ToolMethod})
	saveResource(t, rm, "prgres", "", "ZSF_DR_PRGRES", "")
	all := []*types.RuntimeStatus{{Name: "prog"}, {Name: "cls"}}
	if shown := visibleTools(all, true); len(shown) != 1 || shown[0].Name != "cls" {
		t.Errorf("HTTP list shows %v", shown)
	}
	if shown := visibleTools(all, false); len(shown) != 2 {
		t.Errorf("RFC list shows %v", shown)
	}
	get := &cobra.Command{Use: "get"}
	out, _ := captureStd(t, func() { _ = runGetDynamicTool("prog", get) })
	if !strings.Contains(out, "Note: this is a program (RFC) tool. System 'S1' uses HTTP, which runs class tools only, so it cannot run here.") {
		t.Errorf("tool get:\n%s", out)
	}
	out, _ = captureStd(t, func() { _ = runGetDynamicTool("cls", get) })
	if strings.Contains(out, "cannot run here") {
		t.Errorf("a class runs on HTTP:\n%s", out)
	}
	out, _ = captureStd(t, func() { _ = runGetDynamicResource("prgres", get) })
	if !strings.Contains(out, "Note: this is a program (RFC) resource.") {
		t.Errorf("resource get:\n%s", out)
	}

	// on RFC: no note
	rm3 := recordsSetup(t, SystemInfo{Host: "h", Sysnr: "00"})
	saveRecord(t, rm3, &types.DynamicToolTemplate{Name: "prog", SAPProgram: "ZSF_DT_PROG", SAPSubroutine: "EXECUTE"})
	out, _ = captureStd(t, func() { _ = runGetDynamicTool("prog", get) })
	if strings.Contains(out, "cannot run here") {
		t.Errorf("RFC runs programs:\n%s", out)
	}
}

// A failed call is one error: one prefix, SAP's lines as lines, JSON with --json.
func TestExecutionFailedError(t *testing.T) {
	recordsSetup(t, SystemInfo{BaseURL: "https://my000000.s4hana.cloud.sap"})
	err := executionFailed("demo", "tool", "tool 'demo' is not deployed.\nA developer creates it in ADT.")
	want := "tool 'demo' failed on system 'S1': tool 'demo' is not deployed.\nA developer creates it in ADT."
	if err.Error() != want {
		t.Errorf("text:\n%s", err.Error())
	}
	he, ok := httpconn.AsError(err)
	if !ok || string(he.JSON()) != `{"error":{"code":"TOOL_EXECUTION_FAILED","system":"S1","message":"tool 'demo' failed on system 'S1': tool 'demo' is not deployed."}}` {
		t.Errorf("json: %v", err)
	}
	if e := executionFailed("t000_http", "resource", ""); !strings.HasPrefix(e.Error(), "resource 't000_http' failed on system 'S1': the call failed") {
		t.Errorf("resource: %v", e)
	}
}
