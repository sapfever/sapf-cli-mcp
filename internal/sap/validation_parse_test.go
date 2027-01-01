// SPDX-License-Identifier: Apache-2.0

package sap

import (
	"encoding/json"
	"testing"
)

// The VALIDATE_SAP_DEPLOYMENT answer of the 7.0x downport
// (backend/rfc/downport/ZBAPI_SAPFEVER_MCP_RFC.abap.downport): RESULT nested,
// payload_type XML, the UTIL_* statuses as extra parameters.
const downportValidationResult = `{"status":"success","data":{"constraints":{"max_input_kb":2000,"max_output_kb":15360,"paging_input_threshold":20000,"paging_output_threshold":25000,"paging_ttl_minutes":15,"max_parallel_calls":5,"payload_type":"XML"},"system_info":{"system_id":"DEV","client":"800","abap_release":"701","hostname":"h","database":"ORA","current_user":"TESTER","language":"E","timezone":"CET","current_date":"11.11.2026","current_time":"10:00:00","session_info":{"transaction":"","program":"SAPMSSY1","screen":"0000"},"validation_timestamp":"20261111T100000"},"overall_status":"success","error_count":0}}`

func TestValidationReadsTheNestedDownportShape(t *testing.T) {
	resp := &ZBAPIStructuredResponse{
		Status: "success",
		Data:   json.RawMessage(downportValidationResult),
		RawData: map[string]string{
			"UTIL_VALIDATE_PROGRAM_STATUS": "success", "UTIL_CREATE_PROGRAM_STATUS": "success", "UTIL_UPDATE_PROGRAM_STATUS": "success",
		},
	}
	sys, ms, c, err := parseValidation(resp)
	if err != nil {
		t.Fatal(err)
	}
	if c.PayloadType != "XML" || c.MaxParallelCalls != 5 || c.PagingOutputThreshold != 25000 {
		t.Errorf("constraints %+v", c)
	}
	if sys.SystemID != "DEV" || sys.Client != "800" || sys.CurrentUser != "TESTER" || sys.Language != "E" {
		t.Errorf("system %+v", sys)
	}
	if ms.ValidateProgramStatus != "success" || ms.CreateProgramStatus != "success" || ms.UpdateProgramStatus != "success" {
		t.Errorf("methods %+v", ms)
	}

	// the main module sends the same shape with JSON
	resp.Data = json.RawMessage(`{"status":"success","data":{"constraints":{"payload_type":"JSON"}}}`)
	if _, _, c, _ := parseValidation(resp); c.PayloadType != "JSON" || c.MaxInputKB != 2000 {
		t.Errorf("main: %+v", c)
	}
	// an old flat answer still works
	resp.Data = json.RawMessage(`{"SYSTEM_ID":"DEV","PAYLOAD_TYPE":"XML","MAX_INPUT_KB":"1000"}`)
	resp.RawData = nil
	sys, ms, c, _ = parseValidation(resp)
	if c.PayloadType != "XML" || c.MaxInputKB != 1000 || sys.SystemID != "DEV" || ms.CreateProgramStatus != "missing" {
		t.Errorf("flat: %+v %+v %+v", sys, ms, c)
	}
}
