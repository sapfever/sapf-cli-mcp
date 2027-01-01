// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/managers"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
)

// fakeSAP records the program deployments of an RFC resource create.
type fakeSAP struct {
	managers.SAPManagerInterface
	calls    []string
	failWith string
}

func (f *fakeSAP) ValidateABAP(src, objType, name string, debug bool) (*types.ValidationResult, error) {
	f.calls = append(f.calls, "validate "+objType+" "+name)
	return &types.ValidationResult{Valid: true, Summary: &types.ValidationSummary{}}, nil
}

func (f *fakeSAP) CreateABAP(src, objType, name string, debug bool) (*types.DeploymentResult, error) {
	f.calls = append(f.calls, "create "+objType+" "+name)
	if f.failWith != "" {
		return &types.DeploymentResult{Success: false, Error: f.failWith}, nil
	}
	return &types.DeploymentResult{Success: true, SystemID: "DEV"}, nil
}

func (f *fakeSAP) GetFullSystemID() string { return "DEV" }

func rfcResourceTemplate() *types.DynamicResourceTemplate {
	return &types.DynamicResourceTemplate{Type: types.ConfigTypeResource, Name: "t000", Description: "Clients", Version: "1.0.0",
		SAPProgram: "ZSF_DR_T000", SAPSubroutine: "execute", URI: "sap://t000/clients{?client}", MIMEType: "application/json",
		Parameters: []types.DynamicParameter{{Name: "client", Type: "string"}}}
}

// On RFC, resource create deploys the program through the util and writes
// the record with the template's uri and mime_type at the top level.
func TestRFCResourceCreateDeploys(t *testing.T) {
	rm := recordsSetup(t, SystemInfo{Host: "h", Sysnr: "00", SystemID: "DEV"})
	fake := &fakeSAP{}
	cliManager = managers.NewCLIManager(templateManager, rm, fake, &managers.CLIConfig{})
	out, _ := captureStd(t, func() {
		if err := createRFCResource("t000", rfcResourceTemplate(), "REPORT zsf_dr_t000.\nFORM execute.\nENDFORM.", "t000.abap", ""); err != nil {
			t.Fatal(err)
		}
	})
	if strings.Join(fake.calls, ",") != "validate PROG ZSF_DR_T000,create PROG ZSF_DR_T000" {
		t.Errorf("SAP calls %v", fake.calls)
	}
	if !strings.Contains(out, "Program ZSF_DR_T000 deployed in $TMP on system 'S1'.") {
		t.Errorf("output: %s", out)
	}
	dir, _ := rm.GetConfigDir()
	raw, err := os.ReadFile(filepath.Join(dir, "t000.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{`"uri": "sap://t000/clients{?client}"`, `"mime_type": "application/json"`, `"DEPLOYED"`} {
		if !strings.Contains(string(raw), w) {
			t.Errorf("record lacks %s:\n%s", w, raw)
		}
	}
	rt, _ := rm.LoadResourceRuntime("t000")
	if rt.URI != "sap://t000/clients{?client}" {
		t.Errorf("loaded uri %q (a legacy record would get a generated one)", rt.URI)
	}
}

// A failed deployment fails the command and writes no record; without a SAP
// connection nothing is reported as created either.
func TestRFCResourceCreateFailures(t *testing.T) {
	rm := recordsSetup(t, SystemInfo{Host: "h", Sysnr: "00"})
	fake := &fakeSAP{failWith: "GENERATE failed: syntax error in line 3"}
	cliManager = managers.NewCLIManager(templateManager, rm, fake, &managers.CLIConfig{})
	err := createRFCResource("t000", rfcResourceTemplate(), "REPORT zsf_dr_t000.", "t000.abap", "")
	if err == nil || !strings.Contains(err.Error(), "GENERATE failed: syntax error in line 3") {
		t.Fatalf("want the deploy error, got %v", err)
	}
	if _, lerr := rm.LoadResourceRuntime("t000"); lerr == nil {
		t.Error("a failed create wrote a record")
	}

	cliManager = managers.NewCLIManager(templateManager, rm, nil, &managers.CLIConfig{})
	if err := createRFCResource("t000", rfcResourceTemplate(), "REPORT zsf_dr_t000.", "t000.abap", ""); err == nil || !strings.Contains(err.Error(), "was not deployed") {
		t.Errorf("no SAP connection: %v", err)
	}
}
