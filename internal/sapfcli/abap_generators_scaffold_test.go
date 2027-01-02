// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"regexp"
	"strings"
	"testing"
)

// The class scaffold must match backend/common/ZIF_SAPFEVER_TOOL.abap:
// et_messages is BAPIRET2 rows (type/message); E, A or X rows fail the call.
func TestClassToolSkeletonMatchesInterface(t *testing.T) {
	params := []map[string]interface{}{
		{"name": "material", "required": true},
		{"name": "plant", "required": false},
	}
	src := generateABAPClassToolSkeleton("demo", "ZCL_SF_DEMO", "d", "a", "1.0.0", "cat", params)

	for _, want := range []string{"INTERFACES zif_sapfever_tool.", "METHOD zif_sapfever_tool~execute."} {
		if !strings.Contains(src, want) {
			t.Errorf("missing %q", want)
		}
	}
	// (b) no string appends to et_messages, no prefix-line wording
	if m := regexp.MustCompile(`(?i)APPEND\s+\|[^\n]*TO\s+et_messages`).FindString(src); m != "" {
		t.Errorf("string append to et_messages (interface expects BAPIRET2 rows): %q", m)
	}
	if strings.Contains(src, "E: W: S: or I:") || strings.Contains(src, "E: W: S: I:") {
		t.Error("comment still describes the old 'E: W: S: I:' message-line format")
	}
	if !regexp.MustCompile(`E, A or X`).MatchString(src) {
		t.Error("comment must say E, A or X rows fail the call")
	}
	// (c) typed rows
	if !regexp.MustCompile(`APPEND VALUE #\(\s*type = 'S'\s+message = \|[^|]*demo[^|]*\|\s*\) TO et_messages\.`).MatchString(src) {
		t.Error("success message must be APPEND VALUE #( type = 'S' message = |...| ) TO et_messages.")
	}
	if !regexp.MustCompile(`APPEND VALUE #\(\s*type = 'E'\s+message = \|[^|]*material[^|]*\|\s*\) TO et_messages\.`).MatchString(src) {
		t.Error("missing required parameter must be APPEND VALUE #( type = 'E' message = |...| ) TO et_messages.")
	}
	if strings.Count(src, "type = 'E'") != 1 {
		t.Errorf("only the required parameter gets an E row, got %d", strings.Count(src, "type = 'E'"))
	}
	// (d) RESULT row
	if !strings.Contains(src, "name = 'RESULT'") || !strings.Contains(src, "TO et_result.") {
		t.Error("RESULT row to et_result missing")
	}
}

func TestClassToolSkeletonWithoutParamsHasNoErrorRow(t *testing.T) {
	src := generateABAPClassToolSkeleton("demo", "ZCL_SF_DEMO", "d", "a", "1.0.0", "cat", nil)
	if strings.Contains(src, "type = 'E'") {
		t.Error("no required parameter, so no E row")
	}
	if !strings.Contains(src, "type = 'S'") {
		t.Error("success row missing")
	}
	if strings.Contains(src, "APPEND |") {
		t.Error("string append still emitted")
	}
}

// The fix must not change the RFC program skeletons. (There is no resource
// class generator; the resource skeleton is the RFC program form.)
func TestRFCProgramSkeletonsUnchangedInShape(t *testing.T) {
	tool := generateABAPToolSkeleton("demo", "ZSF_DT_DEMO", "execute", "d", "a", "1.0.0", "cat", nil)
	res := generateABAPResourceSkeleton("res", "ZSF_DR_RES", "execute", "d", "a", "1.0.0", "sapfever://r", "application/json")
	for name, src := range map[string]string{"tool": tool, "resource": res} {
		if !strings.Contains(src, "REPORT ") || !strings.Contains(src, "FORM execute USING it_params TYPE ztt_zmcp_params") ||
			!strings.Contains(src, "ct_messages TYPE bapiret2_t.") || !strings.Contains(src, "ENDFORM.") {
			t.Errorf("%s RFC skeleton changed shape", name)
		}
		if strings.Contains(src, "INTERFACES zif_sapfever_tool") {
			t.Errorf("%s RFC skeleton must not become a class", name)
		}
	}
}
