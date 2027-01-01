// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"testing"

	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
)

// Import on system A, then on system B (different config key and system ID):
// both registrations must remain. Uses the recordsSetup seams (temp runtime
// store, fake session); nothing touches SAP, ~/.sapfever or ~/.sapfever-cli.json.
func TestToolImportOnTwoSystemsKeepsBothRegistrations(t *testing.T) {
	rm := recordsSetup(t, SystemInfo{BaseURL: "https://a"})
	config.Systems["S2"] = SystemInfo{BaseURL: "https://b"}
	hs := &httpconn.Handshake{ToolClassesKnown: true, ToolClasses: []string{"ZCL_SF_DEMO"}}
	conn = &fakeSession{sysType: "onprem", hs: hs}

	captureStd(t, func() {
		if err := registerImportedTool("demo", importTpl("ZCL_SF_DEMO", "")); err != nil {
			t.Fatal(err)
		}
	})
	configKey, systemID = "S2", "B4X-100"
	captureStd(t, func() {
		if err := registerImportedTool("demo", importTpl("ZCL_SF_DEMO", "")); err != nil {
			t.Fatal(err)
		}
	})
	rt, err := rm.LoadToolRuntime("demo")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"DEV", "B4X-100"} {
		if _, ok := rt.DeploymentStatus[s]; !ok {
			t.Errorf("registration for %s lost after import on the other system: %v", s, rt.DeploymentStatus)
		}
	}

	// re-import on the first system keeps the second
	configKey, systemID = "S1", "DEV"
	captureStd(t, func() {
		if err := registerImportedTool("demo", importTpl("ZCL_SF_DEMO", "")); err != nil {
			t.Fatal(err)
		}
	})
	rt, _ = rm.LoadToolRuntime("demo")
	if len(rt.DeploymentStatus) != 2 {
		t.Errorf("want both systems after re-import, got %v", rt.DeploymentStatus)
	}
}
