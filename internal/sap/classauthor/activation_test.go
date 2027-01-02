// SPDX-License-Identifier: Apache-2.0

package classauthor

import (
	"testing"

	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
)

// The activation message shape is inferred, so the parser is
// tolerant. These are the shapes it must read; the first live run should add the
// real body as one more case.
func TestParseActivation(t *testing.T) {
	cases := []struct {
		name string
		body string
		want []httpconn.Finding
	}{
		{"checklist messages with prefix",
			`<chkl:messages xmlns:chkl="http://www.sap.com/abapxml/checklist"><msg objDescr="Class X" type="E" line="15" href="/sap/bc/adt/oo/classes/zcl_sf_x/source/main#start=15,4"><shortText><txt>The statement "FOO" is not defined.</txt></shortText></msg></chkl:messages>`,
			[]httpconn.Finding{{Severity: "E", Line: 15, Column: 4, Text: `The statement "FOO" is not defined.`}}},
		{"line only in the href",
			`<messages><msg type="E" href="/x/source/main#start=22,7"><shortText><txt>boom</txt></shortText></msg></messages>`,
			[]httpconn.Finding{{Severity: "E", Line: 22, Column: 7, Text: "boom"}}},
		{"text directly in msg, warning and info",
			`<r><msg type="W" line="3">careful</msg><msg type="I">note</msg></r>`,
			[]httpconn.Finding{{Severity: "W", Line: 3, Text: "careful"}, {Severity: "I", Text: "note"}}},
		{"abort and exception types count as errors",
			`<r><msg type="A" line="1"><shortText><txt>a</txt></shortText></msg><msg type="X"><shortText><txt>x</txt></shortText></msg></r>`,
			[]httpconn.Finding{{Severity: "E", Line: 1, Text: "a"}, {Severity: "E", Text: "x"}}},
		{"several txt parts and extra whitespace",
			"<r><msg type=\"E\" line=\"9\"><shortText><txt>  first </txt><txt>second\n part </txt></shortText></msg></r>",
			[]httpconn.Finding{{Severity: "E", Line: 9, Text: "first second part"}}},
		{"nested elements and a second namespace",
			`<a:r xmlns:a="u"><a:msg type="E" line="4"><a:shortText><a:txt>nested</a:txt></a:shortText><a:longText>ignored</a:longText></a:msg></a:r>`,
			[]httpconn.Finding{{Severity: "E", Line: 4, Text: "nested"}}}, // <txt> wins over other text in the message
		// ---- real bodies captured on a test system, 2026-11-07 ----
		{"real: clean activation, empty body", ``, nil},
		{"real: activation with a warning (line attribute is a placeholder)",
			`<?xml version="1.0" encoding="utf-8"?>
<chkl:messages xmlns:chkl="http://www.sap.com/abapxml/checklist">
 <msg objDescr="Class ZCL_SAPFEVER_MCP_HTTP, Method SEND" type="W" line="1"
      href="/sap/bc/adt/oo/classes/zcl_sapfever_mcp_http/source/main#start=163,68" forceSupported="true">
  <shortText><txt>Redundant conversion for type STRING.</txt></shortText>
  <atom:link href="/sap/bc/adt/documentation/trmsg/documents?language=E&amp;kind=W&amp;number=1&amp;msgid=MESSAGE" rel="http://www.sap.com/adt/relations/documentation" type="text/html" xmlns:atom="http://www.w3.org/2005/Atom"/>
 </msg>
</chkl:messages>`,
			[]httpconn.Finding{{Severity: "W", Line: 163, Column: 68, Text: "Redundant conversion for type STRING."}}},
		{"real: activation with an error, answered 200",
			`<chkl:messages xmlns:chkl="http://www.sap.com/abapxml/checklist"><msg objDescr="Class ZCL_SF_CHK_TMP1, Method ZIF_SAPFEVER_TOOL~EXECUTE" type="E" line="1" href="/sap/bc/adt/oo/classes/zcl_sf_chk_tmp1/source/main#start=9,4" forceSupported="true"><shortText><txt>Field "LV_DOES_NOT_EXIST" is unknown.</txt></shortText><atom:link href="x" rel="y" xmlns:atom="http://www.w3.org/2005/Atom"/></msg></chkl:messages>`,
			[]httpconn.Finding{{Severity: "E", Line: 9, Column: 4, Text: `Field "LV_DOES_NOT_EXIST" is unknown.`}}},
		{"real: check run with two errors and a quickfix link",
			`<chkrun:checkRunReports xmlns:chkrun="http://www.sap.com/adt/checkrun">
 <chkrun:checkReport chkrun:reporter="abapCheckRun" chkrun:triggeringUri="/sap/bc/adt/oo/classes/zcl_sapfever_http_check" chkrun:status="processed" chkrun:statusText="Object ZCL_SAPFEVER_HTTP_CHECK has been checked">
  <chkrun:checkMessageList>
   <chkrun:checkMessage chkrun:uri="/sap/bc/adt/oo/classes/zcl_sapfever_http_check/source/main#start=74,25" chkrun:type="E" chkrun:shortText="Unknown column name &quot;ICFPAR_GUID&quot;."/>
   <chkrun:checkMessage chkrun:uri=".../source/main#start=80,46" chkrun:type="E" chkrun:shortText="Field &quot;LT_HTTP&quot; is unknown.">
     <atom:link href="art.syntax:GTU" rel="http://www.sap.com/adt/categories/quickfixes" xmlns:atom="http://www.w3.org/2005/Atom"/>
   </chkrun:checkMessage>
  </chkrun:checkMessageList>
 </chkrun:checkReport>
</chkrun:checkRunReports>`,
			[]httpconn.Finding{{Severity: "E", Line: 74, Column: 25, Text: `Unknown column name "ICFPAR_GUID".`}, {Severity: "E", Line: 80, Column: 46, Text: `Field "LT_HTTP" is unknown.`}}},
		{"real: check run, clean object (no message list)",
			`<chkrun:checkRunReports xmlns:chkrun="http://www.sap.com/adt/checkrun"><chkrun:checkReport chkrun:reporter="abapCheckRun" chkrun:status="processed" chkrun:statusText="Object X has been checked"/></chkrun:checkRunReports>`, nil},
		{"empty answer", ``, nil},
		{"no messages", `<chkl:messages xmlns:chkl="x"/>`, nil},
		{"not xml", `Internal Server Error`, nil},
		{"message without text is dropped", `<r><msg type="E" line="1"/></r>`, nil},
		{"unclosed xml still yields what was read", `<r><msg type="E" line="2"><shortText><txt>half`, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseActivation([]byte(tc.body))
			if len(got) != len(tc.want) {
				t.Fatalf("got %+v want %+v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("finding %d: got %+v want %+v", i, got[i], tc.want[i])
				}
			}
		})
	}
}

func TestHasErrors(t *testing.T) {
	if HasErrors(nil) || HasErrors([]httpconn.Finding{{Severity: "W"}, {Severity: "I"}}) {
		t.Error("warnings are not errors")
	}
	if !HasErrors([]httpconn.Finding{{Severity: "W"}, {Severity: "E"}}) {
		t.Error("an E is an error")
	}
}
