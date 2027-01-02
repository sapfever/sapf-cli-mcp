// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"errors"
	"strings"
	"testing"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/managers"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
)

type fakeSession struct {
	sysType string
	hs      *httpconn.Handshake
}

func (f *fakeSession) Close()                                  {}
func (f *fakeSession) GetSystemID() string                     { return "DEV" }
func (f *fakeSession) GetClient() string                       { return "801" }
func (f *fakeSession) GetUser() string                         { return "U" }
func (f *fakeSession) SystemType() (string, error)             { return f.sysType, nil }
func (f *fakeSession) Handshake() (*httpconn.Handshake, error) { return f.hs, nil }

// rfcSession has no handshake list and no system type: an RFC connection.
type rfcSession struct{}

func (rfcSession) Close()              {}
func (rfcSession) GetSystemID() string { return "DEV" }
func (rfcSession) GetClient() string   { return "801" }
func (rfcSession) GetUser() string     { return "U" }

func recordsSetup(t *testing.T, s SystemInfo) managers.RuntimeManager {
	t.Helper()
	tm := managers.NewTemplateManager(nil)
	rm := managers.NewRuntimeManager(tm, t.TempDir(), nil)
	oc, ok, osid, ocm, orm, otm, oconn, oct := config, configKey, systemID, cliManager, runtimeManager, templateManager, conn, importClientType
	config = &CLIConfig{Systems: map[string]SystemInfo{"S1": s}}
	configKey, systemID = "S1", "DEV"
	templateManager, runtimeManager = tm, rm
	cliManager = managers.NewCLIManager(tm, rm, nil, &managers.CLIConfig{})
	importClientType = types.ClientTypeInternal
	occt := createClientType
	createClientType = types.ClientTypeInternal
	t.Cleanup(func() {
		createClientType = occt
		config, configKey, systemID, cliManager, runtimeManager, templateManager, conn, importClientType = oc, ok, osid, ocm, orm, otm, oconn, oct
	})
	return rm
}

func saveRecord(t *testing.T, rm managers.RuntimeManager, tpl *types.DynamicToolTemplate) {
	t.Helper()
	tpl.Type, tpl.Version, tpl.Description = types.ConfigTypeTool, "1.0.0", "d"
	if err := rm.SaveToolRuntime(&types.DynamicToolRuntime{Template: tpl, Enabled: true}); err != nil {
		t.Fatal(err)
	}
}

func code(t *testing.T, err error) string {
	t.Helper()
	var he *httpconn.Error
	if !errors.As(err, &he) {
		t.Fatalf("want a typed error, got %v", err)
	}
	return he.Code
}

func TestSystemTypeMismatchAtRun(t *testing.T) {
	s := SystemInfo{BaseURL: "https://x"}
	recordsSetup(t, s)
	info := &types.DynamicToolInfo{Name: "c", SAPClass: "ZCL_SF_C", SystemType: "onprem"}

	conn = &fakeSession{sysType: "onprem"}
	if err := checkSystemType("c", info, s); err != nil {
		t.Errorf("same type: %v", err)
	}
	conn = &fakeSession{sysType: "public"}
	err := checkSystemType("c", info, s)
	if code(t, err) != httpconn.CodeSystemTypeMismatch || !strings.Contains(err.Error(), "is a class for on-prem systems and cannot run on system 'S1'") {
		t.Errorf("onprem class on public: %v", err)
	}
	info.SystemType = "public"
	conn = &fakeSession{sysType: "onprem"}
	if err := checkSystemType("c", info, s); err == nil || !strings.Contains(err.Error(), "was built for S/4HANA Cloud Public Edition") {
		t.Errorf("public class on onprem: %v", err)
	}
	// an RFC system is always on-prem; a record without a type runs anywhere
	conn = rfcSession{}
	if currentSystemType() != "onprem" {
		t.Error("RFC is always onprem")
	}
	info.SystemType = ""
	conn = &fakeSession{sysType: "public"}
	if err := checkSystemType("c", info, s); err != nil {
		t.Errorf("untyped record: %v", err)
	}
}

func importTpl(class, sysType string) *types.DynamicToolTemplate {
	return &types.DynamicToolTemplate{Type: types.ConfigTypeTool, Version: "1.0.0", Description: "d", SAPClass: class, SAPMethod: managers.ToolMethod, SystemType: sysType}
}

func TestToolImportOverHTTP(t *testing.T) {
	s := SystemInfo{BaseURL: "https://x"}
	rm := recordsSetup(t, s)
	hs := &httpconn.Handshake{ToolClassesKnown: true, ToolClasses: []string{"ZCL_SF_DEMO"}}
	conn = &fakeSession{sysType: "onprem", hs: hs}

	// deployed: registered, stamped with the system type, marked deployed
	out, _ := captureStd(t, func() {
		if err := registerImportedTool("demo", importTpl("zcl_sf_demo", "")); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "Nothing was sent to SAP") || !strings.Contains(out, "Deployed check: ZCL_SF_DEMO is listed in the handshake's tool_classes (1 classes listed) on system 'S1'.") {
		t.Errorf("output: %s", out)
	}
	rt, err := rm.LoadToolRuntime("demo")
	if err != nil {
		t.Fatal(err)
	}
	if rt.Template.SAPClass != "ZCL_SF_DEMO" || rt.Template.SystemType != "onprem" || rt.DeploymentStatus["DEV"].Status != "DEPLOYED" {
		t.Errorf("record: %+v %+v", rt.Template, rt.DeploymentStatus)
	}

	// not in the list: TOOL_NOT_DEPLOYED, nothing written
	err = registerImportedTool("gone", importTpl("ZCL_SF_GONE", ""))
	if code(t, err) != httpconn.CodeToolNotDeployed {
		t.Errorf("want TOOL_NOT_DEPLOYED, got %v", err)
	}
	if _, lerr := rm.LoadToolRuntime("gone"); lerr == nil {
		t.Error("a refused import wrote a record")
	}

	// list unknown: the check is skipped and says so
	conn = &fakeSession{sysType: "onprem", hs: &httpconn.Handshake{}}
	out, _ = captureStd(t, func() {
		if err := registerImportedTool("other", importTpl("ZCL_SF_OTHER", "")); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "does not list its tool classes") {
		t.Errorf("skip note missing: %s", out)
	}

	// wrong system type, bad name, clash
	if code(t, registerImportedTool("x1", importTpl("ZCL_SF_X1", "public"))) != httpconn.CodeSystemTypeMismatch {
		t.Error("type mismatch")
	}
	if code(t, registerImportedTool("x2", importTpl("Z_NOT_ALLOWED", ""))) != httpconn.CodeTargetNotAllowed {
		t.Error("name rule")
	}
	saveRecord(t, rm, &types.DynamicToolTemplate{Name: "prog", SAPProgram: "ZSF_DT_PROG", SAPSubroutine: "EXECUTE"})
	if code(t, registerImportedTool("prog", importTpl("ZCL_SF_PROG", ""))) != httpconn.CodeToolNameClash {
		t.Error("clash")
	}
}

func TestToolImportOverRFCSkipsTheDeployedCheck(t *testing.T) {
	rm := recordsSetup(t, SystemInfo{Host: "h", Sysnr: "00"})
	conn = rfcSession{}
	out, _ := captureStd(t, func() {
		if err := registerImportedTool("demo", importTpl("ZCL_SF_DEMO", "")); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "uses RFC, which has no list of deployed classes") {
		t.Errorf("skip note missing: %s", out)
	}
	rt, err := rm.LoadToolRuntime("demo")
	if err != nil || rt.Template.SystemType != "onprem" {
		t.Errorf("record %+v %v", rt, err)
	}
}
