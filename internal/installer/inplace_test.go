// SPDX-License-Identifier: Apache-2.0

package installer

import (
	"strings"
	"testing"
)

// Owner, the maintainer's answer (2026-11-11): an object whose content differs is updated in
// place (lock, PUT, unlock, activate) and never deleted, for every object
// kind of both installers. These tests cover each kind, the unchanged path and
// an activation failure.

func deletes(f *fakeADT) []string {
	var out []string
	for _, c := range f.calls {
		if strings.HasPrefix(c, "DELETE ") {
			out = append(out, c)
		}
	}
	return out
}

func actionOf(results []ObjectStatus, name string) string {
	for _, r := range results {
		if r.Name == name {
			return r.Action
		}
	}
	return ""
}

// Every source-based RFC object (structures, table, class, interface, the
// function module) drifts at once: each is updated in place, nothing is
// deleted or created, and the function module keeps processingType="rfc".
func TestInstallRFC_DriftIsUpdatedInPlaceNeverDeleted(t *testing.T) {
	f := newFakeADT()
	c := newTestInstallClient(t, f)
	if _, err := InstallRFC(c, "$TMP", false, quiet); err != nil {
		t.Fatal(err)
	}
	paths := map[string]string{
		"ZMCP_PARAM":             "/sap/bc/adt/ddic/structures/zmcp_param/source/main",
		"ZMCP_DATA_EXCHANGE":     "/sap/bc/adt/ddic/structures/zmcp_data_exchange/source/main",
		"ZMCP_PAGING":            "/sap/bc/adt/ddic/tables/zmcp_paging/source/main",
		"ZCL_SAPFEVER_MCP_UTIL":  utilSourcePath,
		"ZIF_SAPFEVER_TOOL":      "/sap/bc/adt/oo/interfaces/zif_sapfever_tool/source/main",
		"ZBAPI_SAPFEVER_MCP_RFC": fmMetaPath + "/source/main",
	}
	f.mu.Lock()
	want := map[string]string{}
	for name, p := range paths {
		want[name] = f.sources[p]
		f.sources[p] = "* hand-edited comment\n" + f.sources[p]
	}
	f.creates, f.calls = nil, nil
	f.mu.Unlock()

	results, err := InstallRFC(c, "$TMP", false, quiet)
	if err != nil {
		t.Fatalf("reconcile run: %v", err)
	}
	if d := deletes(f); len(d) != 0 {
		t.Fatalf("drift must never delete: %v", d)
	}
	if len(f.creates) != 0 {
		t.Fatalf("drift must not recreate: %v", f.creates)
	}
	for name, p := range paths {
		if f.sources[p] != want[name] {
			t.Errorf("%s: the embedded source was not written back in place", name)
		}
		if a := actionOf(results, name); a != "updated in place and activated" {
			t.Errorf("%s: action %q", name, a)
		}
	}
	for _, n := range []string{"ZTT_ZMCP_PARAMS", "ZTT_ZMCP_DATA_EXCHANGE", "ZMCP"} {
		if a := actionOf(results, n); !strings.Contains(a, "skipped") {
			t.Errorf("%s: unchanged object must be reported up to date, got %q", n, a)
		}
	}
	if !strings.Contains(f.objects[fmMetaPath], `processingType="rfc"`) {
		t.Error("the function module lost processingType=rfc")
	}
}

// A table type whose row type drifted is updated in place, not deleted.
func TestInstallRFC_TableTypeDriftIsUpdatedInPlace(t *testing.T) {
	f := newFakeADT()
	c := newTestInstallClient(t, f)
	if _, err := InstallRFC(c, "$TMP", false, quiet); err != nil {
		t.Fatal(err)
	}
	tt := "/sap/bc/adt/ddic/tabletypes/ztt_zmcp_params"
	f.mu.Lock()
	f.objects[tt] = strings.Replace(f.objects[tt], "<ttyp:typeName>ZMCP_PARAM</ttyp:typeName>", "<ttyp:typeName>CHAR1</ttyp:typeName>", 1)
	f.creates, f.calls = nil, nil
	f.mu.Unlock()

	results, err := InstallRFC(c, "$TMP", false, quiet)
	if err != nil {
		t.Fatal(err)
	}
	if d := deletes(f); len(d) != 0 || len(f.creates) != 0 {
		t.Fatalf("deletes %v creates %v", d, f.creates)
	}
	if a := actionOf(results, "ZTT_ZMCP_PARAMS"); a != "updated in place and activated" {
		t.Errorf("action %q", a)
	}
	if !strings.Contains(f.objects[tt], "<ttyp:typeName>ZMCP_PARAM</ttyp:typeName>") {
		t.Error("row type not written back")
	}
}

// The HTTP install (on-prem/Private): a comment-only change in the runner, the
// handler or the interface is an in-place update, not a delete and recreate.
func TestInstallHTTP_DriftIsUpdatedInPlaceNeverDeleted(t *testing.T) {
	f := newFakeADT()
	c := newTestInstallClient(t, f)
	if _, err := InstallHTTP(c, "$TMP", false, quiet); err != nil {
		t.Fatal(err)
	}
	paths := map[string]string{
		"ZIF_SAPFEVER_TOOL":        "/sap/bc/adt/oo/interfaces/zif_sapfever_tool/source/main",
		"ZCL_SAPFEVER_TOOL_RUNNER": "/sap/bc/adt/oo/classes/zcl_sapfever_tool_runner/source/main",
		"ZCL_SAPFEVER_MCP_HTTP":    "/sap/bc/adt/oo/classes/zcl_sapfever_mcp_http/source/main",
	}
	f.mu.Lock()
	for _, p := range paths {
		f.sources[p] = strings.Replace(f.sources[p], "\n", "\n* comment only\n", 1)
	}
	f.creates, f.calls = nil, nil
	f.mu.Unlock()

	results, err := InstallHTTP(c, "$TMP", false, quiet)
	if err != nil {
		t.Fatal(err)
	}
	if d := deletes(f); len(d) != 0 || len(f.creates) != 0 {
		t.Fatalf("deletes %v creates %v", d, f.creates)
	}
	for name, p := range paths {
		if strings.Contains(f.sources[p], "* comment only") {
			t.Errorf("%s: not updated", name)
		}
		if a := actionOf(results, name); a != "updated in place and activated" {
			t.Errorf("%s: action %q", name, a)
		}
	}
	// lock, PUT, unlock per object, in that order
	var seq []string
	for _, call := range f.calls {
		if strings.Contains(call, "zcl_sapfever_mcp_http") {
			seq = append(seq, strings.Fields(call)[0])
		}
	}
	if strings.Join(seq, ",") != "LOCK,PUT,UNLOCK" {
		t.Errorf("handler calls %v", seq)
	}
	// unchanged run: everything up to date, no write
	f.calls = nil
	results, err = InstallHTTP(c, "$TMP", false, quiet)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 0 {
		t.Errorf("unchanged run wrote: %v", f.calls)
	}
	for _, r := range results {
		if r.Action != "already up to date (skipped)" {
			t.Errorf("%s: %q", r.Name, r.Action)
		}
	}
}

// An activation that fails after the in-place write stops the install, puts
// the previous source back (so no inactive new version is left), deletes
// nothing and installs nothing after it.
func TestInPlaceActivationFailureStopsAndRestores(t *testing.T) {
	f := newFakeADT()
	c := newTestInstallClient(t, f)
	if _, err := InstallRFC(c, "$TMP", false, quiet); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	hand := "* hand-edited\n" + f.sources[utilSourcePath]
	f.sources[utilSourcePath] = hand
	f.failActivate, f.failCount = "ZCL_SAPFEVER_MCP_UTIL", 1 // the new version fails, the restore activates
	f.creates, f.calls, f.activations = nil, nil, nil
	f.mu.Unlock()

	_, err := InstallRFC(c, "$TMP", false, quiet)
	if err == nil {
		t.Fatal("want an error")
	}
	for _, w := range []string{"ZCL_SAPFEVER_MCP_UTIL: the in-place update did not activate", "line 7: boom", "the previous source was written back", "Install stopped"} {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("error lacks %q: %v", w, err)
		}
	}
	if f.sources[utilSourcePath] != hand {
		t.Error("the previous source was not written back")
	}
	if d := deletes(f); len(d) != 0 {
		t.Errorf("deleted %v", d)
	}
	for _, a := range f.activations {
		if a == "ZBAPI_SAPFEVER_MCP_RFC" {
			t.Error("the install went on after the failure")
		}
	}

	// the same for the function module
	f2 := newFakeADT()
	c2 := newTestInstallClient(t, f2)
	if _, err := InstallRFC(c2, "$TMP", false, quiet); err != nil {
		t.Fatal(err)
	}
	f2.mu.Lock()
	f2.sources[fmMetaPath+"/source/main"] += "\n* drift"
	f2.failActivate = "ZBAPI_SAPFEVER_MCP_RFC" // always fails: the restore fails too
	f2.calls = nil
	f2.mu.Unlock()
	_, err = InstallRFC(c2, "$TMP", false, quiet)
	if err == nil || !strings.Contains(err.Error(), "ZBAPI_SAPFEVER_MCP_RFC: the in-place update did not activate") ||
		!strings.Contains(err.Error(), "re-activating it failed") {
		t.Fatalf("fm: %v", err)
	}
	if d := deletes(f2); len(d) != 0 {
		t.Errorf("the function module was deleted: %v", d)
	}
}
