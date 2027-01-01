// SPDX-License-Identifier: Apache-2.0

package installer

import (
	"strings"
	"testing"

	"github.com/sapfever/sapf-cli-mcp/internal/backend/rfc"
)

// TestConvertClassicFunctionSource_RealZBAPI converts the real, current
// ZBAPI_SAPFEVER_MCP_RFC.abap (classic SE37 text representation) and checks
// the resulting modern signature matches what was independently confirmed
// live against a test system via `my_inspect`: 1 import
// (IT_DATA), 2 export (ET_DATA, ET_MESSAGES), no TABLES/EXCEPTIONS.
func TestConvertClassicFunctionSource_RealZBAPI(t *testing.T) {
	out, err := ConvertClassicFunctionSource("ZBAPI_SAPFEVER_MCP_RFC", rfc.ZBAPISapfeverMCPRFCSource)
	if err != nil {
		t.Fatalf("conversion failed: %v", err)
	}

	header := out[:strings.Index(out, ".\n")+1]
	wantSubstrings := []string{
		"function zbapi_sapfever_mcp_rfc",
		"importing",
		"value(it_data) type ztt_zmcp_data_exchange",
		"exporting",
		"value(et_data) type ztt_zmcp_data_exchange",
		"value(et_messages) type bapiret2_t",
	}
	for _, want := range wantSubstrings {
		if !strings.Contains(header, want) {
			t.Errorf("converted header missing %q\nfull header:\n%s", want, header)
		}
	}
	if strings.Contains(header, "tables") || strings.Contains(header, "exceptions") {
		t.Errorf("real ZBAPI_SAPFEVER_MCP_RFC has no TABLES/EXCEPTIONS clauses -- converted header should not have them either:\n%s", header)
	}
	if strings.Contains(strings.ToLower(out), `*"`) {
		t.Errorf("converted source still contains classic pseudo-comment interface syntax -- ADT REST rejects this")
	}
	if !strings.Contains(strings.ToUpper(out), "ENDFUNCTION.") {
		t.Errorf("converted source is missing ENDFUNCTION.")
	}
}

func TestConvertClassicFunctionSource_TablesParamBecomesGenericUntyped(t *testing.T) {
	classic := `FUNCTION Z_TEST_FM.
*"----------------------------------------------------------------------
*"*"Local Interface:
*"  TABLES
*"      IT_LINES STRUCTURE  BAPIRET2
*"----------------------------------------------------------------------
  WRITE 'hi'.
ENDFUNCTION.`
	out, err := ConvertClassicFunctionSource("Z_TEST_FM", classic)
	if err != nil {
		t.Fatalf("conversion failed: %v", err)
	}
	if !strings.Contains(out, "it_lines type standard table") {
		t.Errorf("expected generic/untyped TABLES param, got:\n%s", out)
	}
	if strings.Contains(out, "structure") || strings.Contains(strings.ToLower(out), " of bapiret2") {
		t.Errorf("TABLES param must not carry a row-type suffix, got:\n%s", out)
	}
}
