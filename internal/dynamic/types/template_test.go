// SPDX-License-Identifier: Apache-2.0

package types

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestDynamicToolTemplate_ZeroValueFieldsSurviveJSONRoundTrip is the
// regression test for the bug found live on
// 2026-09-01: `tool init` scaffolds a template with `tags: []`,
// `smartLearning: false`, `autoRepair: false` -- all Go zero values for
// their types -- and the very next `tool fit` (a load-modify-save cycle
// through cliManager.LoadTemplate / templateManager.SaveToolTemplate, both
// of which round-trip through json.Marshal on this struct) silently
// dropped all three keys from the file, confirmed by diff, not merely
// reordering.
//
// Root cause: `omitempty` on a bool or a zero-length (but non-nil) slice
// treats the Go zero value as "absent" and omits the key entirely --
// standard encoding/json behavior, not a bug in `fit`'s own merge logic
// (which correctly preserves fields it doesn't touch; the field was gone
// before `fit`'s logic ever saw it, lost in the marshal step). Fixed by
// removing `omitempty` from Tags/AutoDeployment/SmartLearning/AutoRepair on
// both DynamicToolTemplate and DynamicResourceTemplate.
func TestDynamicToolTemplate_ZeroValueFieldsSurviveJSONRoundTrip(t *testing.T) {
	tmpl := &DynamicToolTemplate{
		Type:           ConfigTypeTool,
		Name:           "fix_test",
		Description:    "test",
		Version:        "1.0.0",
		SAPProgram:     "ZSF_DT_FIX_TEST",
		SAPSubroutine:  "execute",
		Tags:           []string{}, // exactly what `tool init` scaffolds
		AutoDeployment: true,
		SmartLearning:  false, // exactly what `tool init` scaffolds
		AutoRepair:     false, // exactly what `tool init` scaffolds
	}

	data, err := json.Marshal(tmpl)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	raw := string(data)

	for _, key := range []string{`"tags"`, `"smartLearning"`, `"autoRepair"`, `"autoDeployment"`} {
		if !strings.Contains(raw, key) {
			t.Errorf("marshaled template is missing key %s -- this is exactly the bug this test guards against (a zero-value field silently dropped on re-marshal): %s", key, raw)
		}
	}

	// Round-trip through unmarshal too, confirming the values come back
	// correctly (not just that the keys are present in the raw string).
	var decoded DynamicToolTemplate
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if decoded.Tags == nil || len(decoded.Tags) != 0 {
		t.Errorf("Tags after round-trip = %#v, want an empty (non-nil-implied by presence) slice", decoded.Tags)
	}
	if decoded.SmartLearning != false {
		t.Errorf("SmartLearning after round-trip = %v, want false", decoded.SmartLearning)
	}
	if decoded.AutoRepair != false {
		t.Errorf("AutoRepair after round-trip = %v, want false", decoded.AutoRepair)
	}
	if decoded.AutoDeployment != true {
		t.Errorf("AutoDeployment after round-trip = %v, want true", decoded.AutoDeployment)
	}
}

// TestDynamicResourceTemplate_ZeroValueFieldsSurviveJSONRoundTrip mirrors
// the tool-template test above for DynamicResourceTemplate, which has the
// identical Tags/AutoDeployment/SmartLearning/AutoRepair fields and was
// fixed the same way for consistency, even though the original finding
// was specifically about `tool` (not `resource`) templates.
func TestDynamicResourceTemplate_ZeroValueFieldsSurviveJSONRoundTrip(t *testing.T) {
	tmpl := &DynamicResourceTemplate{
		Type:           ConfigTypeResource,
		Name:           "fix_test_resource",
		Description:    "test",
		Version:        "1.0.0",
		SAPProgram:     "ZSF_DR_FIX_TEST",
		SAPSubroutine:  "execute",
		Tags:           []string{},
		AutoDeployment: false,
		SmartLearning:  false,
		AutoRepair:     false,
	}

	data, err := json.Marshal(tmpl)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	raw := string(data)

	for _, key := range []string{`"tags"`, `"smartLearning"`, `"autoRepair"`, `"autoDeployment"`} {
		if !strings.Contains(raw, key) {
			t.Errorf("marshaled resource template is missing key %s: %s", key, raw)
		}
	}
}
