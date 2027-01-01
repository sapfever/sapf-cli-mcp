// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
	"github.com/spf13/cobra"
)

func publishCmd(t *testing.T, tplJSON, source string) *cobra.Command {
	t.Helper()
	dir := t.TempDir()
	tf, sf := filepath.Join(dir, "t.json"), filepath.Join(dir, "s.abap")
	_ = os.WriteFile(tf, []byte(tplJSON), 0644)
	_ = os.WriteFile(sf, []byte(source), 0644)
	ot, os_, oty, oc := itemPublishTemplate, itemPublishSource, itemPublishType, config
	itemPublishTemplate, itemPublishSource, itemPublishType = tf, sf, "tool"
	// default_system is set and must not count
	config = &CLIConfig{DefaultSystem: "QAS", Systems: map[string]SystemInfo{"QAS": {BaseURL: "https://x"}, "DEV": {Host: "h", Sysnr: "00"}}}
	t.Cleanup(func() { itemPublishTemplate, itemPublishSource, itemPublishType, config = ot, os_, oty, oc })
	root := &cobra.Command{Use: "sapf-cli"}
	var sys string
	root.PersistentFlags().StringVar(&sys, "system", "", "")
	pub := &cobra.Command{Use: "publish"}
	pub.Flags().String("type", "tool", "")
	root.AddCommand(pub)
	return pub
}

// a class publish without an explicit --system is refused before
// any network call (no session is read here); a program needs no system.
func TestPublishClassNeedsSystem(t *testing.T) {
	cmd := publishCmd(t, `{"name":"my_tool_http","sap_class":"ZCL_SF_MY_TOOL_HTTP","sap_method":"ZIF_SAPFEVER_TOOL~EXECUTE"}`, "CLASS zcl_sf_my_tool_http DEFINITION PUBLIC.\n PUBLIC SECTION.\n INTERFACES zif_sapfever_tool.\nENDCLASS.")
	err := checkPublishClassSystem(cmd)
	he, ok := httpconn.AsError(err)
	if !ok || he.Code != httpconn.CodePublishClassNeedsSystem {
		t.Fatalf("want PUBLISH_CLASS_NEEDS_SYSTEM, got %v", err)
	}
	want := "cannot tell whether class tool 'my_tool_http' is for on-prem or Public Edition.\n" +
		"Select the system it was built on: sapf-cli store publish my_tool_http --system <ID>. An RFC system counts as on-prem; default_system is not used for this."
	if err.Error() != want {
		t.Errorf("text:\n%s", err.Error())
	}
	if string(he.JSON()) != `{"error":{"code":"PUBLISH_CLASS_NEEDS_SYSTEM","system":"","message":"cannot tell whether class tool 'my_tool_http' is for on-prem or Public Edition."}}` {
		t.Errorf("json: %s", he.JSON())
	}

	// an explicit --system of any type is accepted (HTTP or RFC)
	for _, id := range []string{"QAS", "DEV"} {
		_ = cmd.Flag("system").Value.Set(id)
		cmd.Flag("system").Changed = true
		if err := checkPublishClassSystem(cmd); err != nil {
			t.Errorf("--system %s: %v", id, err)
		}
	}
}

func TestPublishClassDetection(t *testing.T) {
	// class by source only; resource wording from the template
	cmd := publishCmd(t, `{"name":"t000_http","uri":"/x"}`, "* header\n\" comment\nCLASS zcl_sf_res_t000 DEFINITION PUBLIC.")
	if err := checkPublishClassSystem(cmd); err == nil || !strings.HasPrefix(err.Error(), "cannot tell whether class resource 't000_http'") {
		t.Errorf("source-detected class resource: %v", err)
	}
	// a program needs no system
	cmd = publishCmd(t, `{"name":"my_tool","sap_program":"ZSF_DT_MY_TOOL"}`, "REPORT zsf_dt_my_tool.")
	if err := checkPublishClassSystem(cmd); err != nil {
		t.Errorf("program: %v", err)
	}
	cmd = publishCmd(t, `{"name":"p"}`, "REPORT z.\nCLASS lcl DEFINITION.")
	if err := checkPublishClassSystem(cmd); err != nil {
		t.Errorf("a REPORT first is a program: %v", err)
	}
}

// the S-12/S-13 fixture rows for the first-statement detector and .
func TestPublishDetectionFixtures(t *testing.T) {
	const fullClass = "CLASS zcl_sf_demo DEFINITION PUBLIC FINAL CREATE PUBLIC.\n  PUBLIC SECTION.\n    INTERFACES: if_oo_adt_classrun, zif_sapfever_tool.\nENDCLASS.\nCLASS zcl_sf_demo IMPLEMENTATION.\nENDCLASS."
	cases := []struct {
		name, tpl, src string
		class          bool   // publishIsClass
		refuse         string // reason fragment for PUBLISH_NOT_A_CLASS_FILE, "" = accepted
	}{
		{"sap_program + REPORT", `{"sap_program":"ZSF_DT_X"}`, "REPORT zsf_dt_x.\nFORM execute.\nENDFORM.", false, ""},
		{"sap_program + no signal is a program", `{"sap_program":"ZSF_DT_X"}`, "DATA lv TYPE i.", false, ""},
		{"none + lower-case program", `{}`, "program zx.", false, ""},
		{"none + program with local class", `{}`, "REPORT z.\nCLASS lcl DEFINITION.\n  PUBLIC SECTION. INTERFACES zif_sapfever_tool.\nENDCLASS.", false, ""},
		{"none + CLASS in comment and string", `{}`, "* CLASS x DEFINITION.\nREPORT z. \" CLASS y DEFINITION\nWRITE 'CLASS z DEFINITION'.", false, ""},
		{"none + full class", `{}`, fullClass, true, ""},
		{"none + class whose comment says REPORT", `{}`, "* REPORT z / FORM execute\n" + fullClass, true, ""},
		{"sap_class + full class", `{"sap_class":"ZCL_SF_DEMO","sap_method":"ZIF_SAPFEVER_TOOL~EXECUTE"}`, fullClass, true, ""},
		{"sap_class + bare method body", `{"sap_class":"ZCL_SF_DEMO"}`, "METHOD zif_sapfever_tool~execute.\nENDMETHOD.", true, "does not start with CLASS ZCL_SF_DEMO DEFINITION"},
		{"sap_class + interface", `{"sap_class":"ZCL_SF_DEMO"}`, "INTERFACE zif_x PUBLIC.\nENDINTERFACE.", true, "does not start with CLASS"},
		{"sap_class + DEFERRED", `{"sap_class":"ZCL_SF_DEMO"}`, "CLASS zcl_sf_demo DEFINITION DEFERRED.", true, "does not start with CLASS"},
		{"sap_class + LOAD", `{"sap_class":"ZCL_SF_DEMO"}`, "CLASS zcl_sf_demo DEFINITION LOAD.", true, "does not start with CLASS"},
		{"sap_class + empty file", `{"sap_class":"ZCL_SF_DEMO"}`, "", true, "does not start with CLASS"},
		{"sap_class differs from the file", `{"sap_class":"ZCL_SF_OTHER"}`, fullClass, true, "it declares class ZCL_SF_DEMO"},
		{"sap_class + class without the interface", `{"sap_class":"ZCL_SF_DEMO"}`, "CLASS zcl_sf_demo DEFINITION PUBLIC.\n  PUBLIC SECTION. INTERFACES if_oo_adt_classrun.\nENDCLASS.", true, "does not implement ZIF_SAPFEVER_TOOL"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var tpl map[string]interface{}
			if err := json.Unmarshal([]byte(tc.tpl), &tpl); err != nil {
				t.Fatal(err)
			}
			if got := publishIsClass(tpl, tc.src); got != tc.class {
				t.Errorf("class=%v, want %v", got, tc.class)
			}
			err := checkPublishClassFile(tpl, tc.src, "demo", "tool")
			if tc.refuse == "" {
				if err != nil {
					t.Errorf("refused: %v", err)
				}
				return
			}
			he, ok := httpconn.AsError(err)
			if !ok || he.Code != httpconn.CodePublishNotAClassFile || !strings.Contains(err.Error(), tc.refuse) {
				t.Errorf("want PUBLISH_NOT_A_CLASS_FILE (%s), got %v", tc.refuse, err)
			}
		})
	}
	if k, _ := abapSignal("CLASS zcl_sf_x DEFINITION DEFERRED."); k != "" {
		t.Error("DEFERRED gives no signal")
	}
}

// runs before the --system rule and before any network call; the text.
func TestPublishNotAClassFileComesFirst(t *testing.T) {
	cmd := publishCmd(t, `{"name":"demo","sap_class":"ZCL_SF_DEMO"}`, "METHOD zif_sapfever_tool~execute.\nENDMETHOD.")
	err := checkPublishClassSystem(cmd)
	want := "the source file of class tool 'demo' is not a complete class: it does not start with CLASS ZCL_SF_DEMO DEFINITION.\n" +
		"A class item needs the full class source, starting with CLASS ZCL_SF_DEMO DEFINITION and implementing ZIF_SAPFEVER_TOOL. Nothing was sent to the store."
	if err == nil || err.Error() != want {
		t.Errorf("got:\n%v", err)
	}
	he, _ := httpconn.AsError(err)
	if he == nil || string(he.JSON()) != `{"error":{"code":"PUBLISH_NOT_A_CLASS_FILE","system":"","message":"the source file of class tool 'demo' is not a complete class: it does not start with CLASS ZCL_SF_DEMO DEFINITION."}}` {
		t.Errorf("json")
	}
}
