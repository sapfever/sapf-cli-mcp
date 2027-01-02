// SPDX-License-Identifier: Apache-2.0

package sap

import (
	"strings"
	"testing"
)

// The RFC function module's execution-error branches return no response row,
// only E messages (ET_DATA empty). The client must show those as the failure.
func TestErrorFromMessagesTreatsEAXAsFailure(t *testing.T) {
	for _, typ := range []string{"E", "A", "X"} {
		resp, err := errorFromMessages("ZCL_SF_X->EXECUTE", 2,
			[]ZBAPIMessage{{Type: "S", Message: "ok"}, {Type: typ, Message: "Class ZCL_SF_X does not exist"}}, false)
		if err == nil || !strings.Contains(err.Error(), "Class ZCL_SF_X does not exist") {
			t.Errorf("type %s: want the message as the error, got %v", typ, err)
		}
		if resp == nil {
			t.Errorf("type %s: want an error response", typ)
		}
	}
	if resp, err := errorFromMessages("c", 0, []ZBAPIMessage{{Type: "W", Message: "w"}, {Type: "S", Message: "s"}}, false); resp != nil || err != nil {
		t.Errorf("no error message: want (nil, nil), got %v %v", resp, err)
	}
}
