// SPDX-License-Identifier: Apache-2.0

package sap

import (
	"strings"
	"testing"
)

// The answer of the fixed ZBAPI_SAPFEVER_MCP_RFC (live on DEV 2026-11-11) for a
// class that does not exist: an ET_DATA row with an inner error object under
// an outer "success", plus an E message.
const missingClassText = "Class ZCL_SF_NONE does not exist or cannot be instantiated"

func missingClassAnswer(withMessage bool) map[string]interface{} {
	r := map[string]interface{}{
		"ET_DATA": []interface{}{map[string]interface{}{
			"MSG_ID": "M1", "MSG_TYPE": "S", "COMMAND": "ZCL_SF_NONE->ZIF_SAPFEVER_TOOL~EXECUTE",
			"DATA": `{"STATUS":"success","DATA":{"STATUS":"error","ERROR":"` + missingClassText + `","CLASS":"ZCL_SF_NONE","METHOD":"ZIF_SAPFEVER_TOOL~EXECUTE"}}`,
		}},
	}
	if withMessage {
		r["ET_MESSAGES"] = []interface{}{map[string]interface{}{"TYPE": "E", "MESSAGE": missingClassText}}
	}
	return r
}

// H-27: that answer is a failure with the E text, not a success.
func TestFixedModuleClassErrorIsAFailure(t *testing.T) {
	c := &Connection{}
	for _, withMsg := range []bool{true, false} {
		resp, err := c.DecodeCallResult(missingClassAnswer(withMsg), "M1", "ZCL_SF_NONE->ZIF_SAPFEVER_TOOL~EXECUTE", nil, false)
		if err == nil || !strings.Contains(err.Error(), missingClassText) {
			t.Fatalf("message=%v: want a failure with the text, got %v", withMsg, err)
		}
		if resp == nil || resp.Structured == nil || resp.Structured.Status != "error" {
			t.Errorf("message=%v: response %+v", withMsg, resp)
		}
	}
	// a normal success is unchanged
	ok := map[string]interface{}{"ET_DATA": []interface{}{map[string]interface{}{
		"MSG_ID": "M1", "MSG_TYPE": "S", "DATA": `{"STATUS":"success","DATA":{"rows":3},"RAW_DATA":{},"DEBUG_INFO":{"COMMAND_CALLED":"ZCL_SF_X->EXECUTE","PARAM_COUNT":0,"RESULT_TYPE":"json","PROCESSING_TIME":"1"}}`,
	}}}
	if _, err := c.DecodeCallResult(ok, "M1", "ZCL_SF_X->EXECUTE", nil, false); err != nil {
		t.Errorf("success: %v", err)
	}
}

func TestToolFailureLines(t *testing.T) {
	f := NewToolFailure([]string{"Error: first line", " ", "second line"})
	if f.Error() != "first line\nsecond line" {
		t.Errorf("%q", f.Error())
	}
	if NewToolFailure(nil).Error() != "the call failed" {
		t.Error("empty")
	}
}
