// SPDX-License-Identifier: Apache-2.0

package installer

import (
	"strings"
	"testing"
)

func httpNames() []string {
	var n []string
	for _, o := range HTTPObjects() {
		n = append(n, o.Name)
	}
	return n
}

func TestHTTPObjectListHasNoUtilNoRFCObjects(t *testing.T) {
	got := strings.Join(httpNames(), ",")
	want := "ZMCP_PARAM,ZTT_ZMCP_PARAMS,ZIF_SAPFEVER_TOOL,ZCL_SAPFEVER_TOOL_RUNNER,ZCL_SAPFEVER_MCP_HTTP"
	if got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
	for _, banned := range []string{"ZCL_SAPFEVER_MCP_UTIL", "ZBAPI_SAPFEVER_MCP_RFC", "ZMCP_PAGING", "ZMCP_DATA_EXCHANGE", "ZCL_SAPFEVER_HTTP_CHECK", "ZCL_SAPFEVER_MCP_HTTP_PUB"} {
		if strings.Contains(got, banned) {
			t.Errorf("%s must not be in the HTTP install", banned)
		}
	}
}

func TestInstallHTTPFreshThenNoOp(t *testing.T) {
	f := newFakeADT()
	c := newTestInstallClient(t, f)
	results, err := InstallHTTP(c, "$TMP", false, quiet)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(f.creates, ","); got != strings.Join(httpNames(), ",") {
		t.Fatalf("create order %s", got)
	}
	if len(results) != 5 {
		t.Fatalf("results %+v", results)
	}
	if !strings.Contains(f.sources["/sap/bc/adt/oo/interfaces/zif_sapfever_tool/source/main"], "INTERFACE zif_sapfever_tool") {
		t.Error("the interface source was not PUT")
	}
	if !strings.Contains(f.objects["/sap/bc/adt/oo/interfaces/zif_sapfever_tool"], "INTF/OI") {
		t.Error("the interface was not created as INTF/OI")
	}
	if !strings.Contains(strings.ToLower(f.sources["/sap/bc/adt/oo/classes/zcl_sapfever_mcp_http/source/main"]), "zcl_sapfever_mcp_http") {
		t.Error("the handler source was not PUT")
	}

	f.creates, f.calls = nil, nil
	results, err = InstallHTTP(c, "$TMP", false, quiet)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("a re-run must change nothing, got %v", f.calls)
	}
	for _, r := range results {
		if !strings.Contains(r.Action, "skipped") {
			t.Errorf("%s: %q", r.Name, r.Action)
		}
	}
}

// The HTTP install is additive: it leaves the RFC chain alone, also with --force.
func TestInstallHTTPLeavesRFCChainAloneAndForceKeepsSharedObjects(t *testing.T) {
	f := newFakeADT()
	c := newTestInstallClient(t, f)
	if _, err := InstallRFC(c, "$TMP", false, quiet); err != nil {
		t.Fatal(err)
	}
	rfcBefore := len(f.objects)
	f.creates, f.calls = nil, nil
	if _, err := InstallHTTP(c, "$TMP", false, quiet); err != nil {
		t.Fatal(err)
	}
	for _, name := range f.creates {
		if name == "ZMCP_PARAM" || name == "ZTT_ZMCP_PARAMS" || name == "ZIF_SAPFEVER_TOOL" {
			t.Errorf("shared object %s was recreated although it matched", name)
		}
	}
	// The RFC chain already holds the shared interface, so only the runner and
	// the handler are new.
	if len(f.objects) != rfcBefore+2 {
		t.Errorf("want 2 new objects, got %d", len(f.objects)-rfcBefore)
	}

	f.creates, f.calls = nil, nil
	if _, err := InstallHTTP(c, "$TMP", true, quiet); err != nil {
		t.Fatal(err)
	}
	for _, call := range f.calls {
		if strings.HasPrefix(call, "DELETE") && (strings.Contains(call, "zmcp_param") || strings.Contains(call, "ztt_zmcp_params") || strings.Contains(call, "zif_sapfever_tool") ||
			strings.Contains(call, "util") || strings.Contains(call, "zbapi")) {
			t.Errorf("--force deleted a shared or RFC object: %s", call)
		}
	}
	deleted := 0
	for _, call := range f.calls {
		if strings.HasPrefix(call, "DELETE") {
			deleted++
		}
	}
	if deleted != 2 {
		t.Errorf("--force should delete the 2 HTTP-only objects (runner, handler), deleted %d: %v", deleted, f.calls)
	}
}

func TestSICFStepsFollowTheReadmeOrder(t *testing.T) {
	order := []string{"Transaction SICF", "default_host > sap", "ZSAPFEVER_MCP", "Handler List", "Security Requirement: SSL",
		"ONLY Basic Authentication", "S_ICF", "transportable package", "401 without credentials", "cross-client"}
	pos := -1
	for _, k := range order {
		i := strings.Index(SICFSteps, k)
		if i < 0 || i < pos {
			t.Errorf("step text %q missing or out of order", k)
		}
		if i > pos {
			pos = i
		}
	}
}

func TestSICFStepsOptionalAuthorizationWording(t *testing.T) {
	for _, want := range []string{
		"must be created by hand in SICF (the installer does not create it)",
		"SAP Authorization: optional, leave it empty by default.",
		"Recommended for\n    production systems.",
		"(only when a SAP Authorization value is set)",
		"Without a SAP\nAuthorization value, any user who can log on to a client can call the service",
	} {
		if !strings.Contains(SICFSteps, want) {
			t.Errorf("SICFSteps lacks %q", want)
		}
	}
	for _, gone := range []string{"cannot be created over ADT", "so step 7 is what limits"} {
		if strings.Contains(SICFSteps, gone) {
			t.Errorf("SICFSteps still contains %q", gone)
		}
	}
}
