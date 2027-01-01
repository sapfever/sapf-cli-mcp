// SPDX-License-Identifier: Apache-2.0

package installer

import (
	"strings"
	"testing"
)

// Direct coverage of InstallRFC / installRFCChain.

var wantRFCCreateOrder = []string{
	"ZMCP_PARAM", "ZMCP_DATA_EXCHANGE", "ZTT_ZMCP_PARAMS", "ZTT_ZMCP_DATA_EXCHANGE", "ZIF_SAPFEVER_TOOL",
	"ZMCP_PAGING", "ZCL_SAPFEVER_MCP_UTIL", "ZMCP", "ZBAPI_SAPFEVER_MCP_RFC",
}

const (
	utilSourcePath = "/sap/bc/adt/oo/classes/zcl_sapfever_mcp_util/source/main"
	fmMetaPath     = "/sap/bc/adt/functions/groups/zmcp/fmodules/zbapi_sapfever_mcp_rfc"
)

func TestInstallRFC_FreshSystemCreatesChainInDependencyOrder(t *testing.T) {
	f := newFakeADT()
	c := newTestInstallClient(t, f)
	results, err := InstallRFC(c, "$TMP", false, quiet)
	if err != nil {
		t.Fatalf("InstallRFC: %v", err)
	}
	if got, want := strings.Join(f.creates, ","), strings.Join(wantRFCCreateOrder, ","); got != want {
		t.Fatalf("create order mismatch\n got: %s\nwant: %s", got, want)
	}
	if len(results) != len(wantRFCCreateOrder) {
		t.Fatalf("want %d result rows, got %d: %+v", len(wantRFCCreateOrder), len(results), results)
	}
	for _, r := range results {
		if strings.Contains(r.Action, "skipped") {
			t.Errorf("%s: fresh install must not skip, action %q", r.Name, r.Action)
		}
	}
	if !strings.Contains(strings.ToLower(f.sources[utilSourcePath]), "zcl_sapfever_mcp_util") {
		t.Error("utility class source was not PUT")
	}
	// The function module must end up RFC-enabled (the processingType fix).
	if !strings.Contains(f.objects[fmMetaPath], `processingType="rfc"`) {
		t.Errorf("function module metadata not set to processingType=rfc: %q", f.objects[fmMetaPath])
	}
}

func TestInstallRFC_SecondRunIsNoOp(t *testing.T) {
	f := newFakeADT()
	c := newTestInstallClient(t, f)
	if _, err := InstallRFC(c, "$TMP", false, quiet); err != nil {
		t.Fatal(err)
	}
	f.creates, f.calls = nil, nil
	results, err := InstallRFC(c, "$TMP", false, quiet)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("second run must not create/put/delete anything, got: %v", f.calls)
	}
	if len(results) != len(wantRFCCreateOrder) {
		t.Fatalf("want %d result rows, got %d", len(wantRFCCreateOrder), len(results))
	}
	for _, r := range results {
		if !strings.Contains(r.Action, "skipped") {
			t.Errorf("%s: action %q, want skipped", r.Name, r.Action)
		}
	}
}

// A drifted source object is updated in place (never deleted and
// recreated); every other object is left alone (content-based reconcile, not
// bare existence).
func TestInstallRFC_DriftedObjectIsUpdatedInPlaceOthersUntouched(t *testing.T) {
	f := newFakeADT()
	c := newTestInstallClient(t, f)
	if _, err := InstallRFC(c, "$TMP", false, quiet); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.sources[utilSourcePath] = "CLASS zcl_sapfever_mcp_util DEFINITION. \"hand-edited\nENDCLASS."
	f.creates, f.calls = nil, nil
	f.mu.Unlock()

	if _, err := InstallRFC(c, "$TMP", false, quiet); err != nil {
		t.Fatalf("reconcile run: %v", err)
	}
	if len(f.creates) != 0 {
		t.Fatalf("a drifted object must not be recreated, created: %v", f.creates)
	}
	for _, call := range f.calls {
		if !strings.Contains(call, "zcl_sapfever_mcp_util") && !strings.Contains(call, "ZCL_SAPFEVER_MCP_UTIL") {
			t.Errorf("reconcile touched an unchanged object: %s", call)
		}
	}
	if strings.Contains(f.sources[utilSourcePath], "hand-edited") {
		t.Error("drifted source was not replaced by the embedded source")
	}
}

// --force deletes every recipe object in reverse dependency order, then
// rebuilds the full chain in forward order.
func TestInstallRFC_ForceDeletesInReverseOrderThenRebuilds(t *testing.T) {
	f := newFakeADT()
	c := newTestInstallClient(t, f)
	if _, err := InstallRFC(c, "$TMP", false, quiet); err != nil {
		t.Fatal(err)
	}
	f.creates, f.calls = nil, nil
	if _, err := InstallRFC(c, "$TMP", true, quiet); err != nil {
		t.Fatalf("force: %v", err)
	}
	var deletes []string
	firstCreate := -1
	lastDelete := -1
	for i, call := range f.calls {
		if strings.HasPrefix(call, "DELETE ") {
			deletes = append(deletes, strings.TrimPrefix(call, "DELETE "))
			lastDelete = i
		} else if strings.HasPrefix(call, "CREATE ") && firstCreate < 0 {
			firstCreate = i
		}
	}
	wantDeletes := []string{
		"/sap/bc/adt/functions/groups/zmcp/fmodules/zbapi_sapfever_mcp_rfc",
		"/sap/bc/adt/functions/groups/zmcp",
		"/sap/bc/adt/oo/classes/zcl_sapfever_mcp_util",
		"/sap/bc/adt/ddic/tables/zmcp_paging",
		"/sap/bc/adt/ddic/tabletypes/ztt_zmcp_data_exchange",
		"/sap/bc/adt/ddic/tabletypes/ztt_zmcp_params",
		"/sap/bc/adt/ddic/structures/zmcp_data_exchange",
		"/sap/bc/adt/ddic/structures/zmcp_param",
	}
	if got, want := strings.Join(deletes, "\n"), strings.Join(wantDeletes, "\n"); got != want {
		t.Fatalf("force delete order mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
	if firstCreate < lastDelete {
		t.Fatalf("a create happened before the delete pass finished (first create %d, last delete %d)", firstCreate, lastDelete)
	}
	// The shared interface is reconciled by content and never force-deleted,
	// so it is not recreated by a forced rebuild.
	var wantRebuild []string
	for _, n := range wantRFCCreateOrder {
		if n != "ZIF_SAPFEVER_TOOL" {
			wantRebuild = append(wantRebuild, n)
		}
	}
	if got, want := strings.Join(f.creates, ","), strings.Join(wantRebuild, ","); got != want {
		t.Fatalf("rebuild order mismatch\n got: %s\nwant: %s", got, want)
	}
}

// A failure mid-chain stops the install: nothing after the failing object
// is created.
func TestInstallRFC_FailureStopsChain(t *testing.T) {
	f := newFakeADT()
	f.failOn = "ZCL_SAPFEVER_MCP_UTIL"
	c := newTestInstallClient(t, f)
	if _, err := InstallRFC(c, "$TMP", false, quiet); err == nil {
		t.Fatal("expected an error when the utility class create fails")
	}
	for _, n := range f.creates {
		if n == "ZMCP" || n == "ZBAPI_SAPFEVER_MCP_RFC" {
			t.Errorf("%s was created although an earlier prerequisite failed", n)
		}
	}
}
