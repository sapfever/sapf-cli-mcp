// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func classSkeleton(desc, author, category string, params ...map[string]interface{}) string {
	return generateABAPClassToolSkeleton("demo", "ZCL_SF_DEMO", desc, author, "1.0.0", category, params)
}

// Every DATA(...) identifier must be a legal ABAP name: at most 30 characters,
// letters, digits and underscore only.
func assertIdentifiersSafe(t *testing.T, src string) {
	t.Helper()
	ids := regexp.MustCompile(`DATA\(([^)]*)\)`).FindAllStringSubmatch(src, -1)
	if len(ids) == 0 {
		t.Fatal("no DATA(...) declarations found to check")
	}
	for _, m := range ids {
		id := m[1]
		if len(id) > 30 || !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`).MatchString(id) {
			t.Errorf("unsafe ABAP identifier %q", id)
		}
	}
	if strings.Contains(src, "ls_param_") || regexp.MustCompile(`lv_\w*-`).MatchString(src) {
		t.Error("parameter names must not take part in a structure-component expression")
	}
}

func TestClassSkeletonHyphenatedAndLongNamesGetSafeLocals(t *testing.T) {
	long := strings.Repeat("a", 25)
	src := classSkeleton("d", "a", "c",
		map[string]interface{}{"name": "ship-to", "required": true},
		map[string]interface{}{"name": long, "required": false},
	)
	assertIdentifiersSafe(t, src)
	for _, want := range []string{"lv_p1", "lv_p2", "\" parameter: ship-to", "name = 'ship-to'", "name = '" + long + "'"} {
		if !strings.Contains(src, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(src, "lv_ship") {
		t.Error("a local is named after the parameter")
	}
}

func TestClassSkeletonEscapesQuoteInParameterName(t *testing.T) {
	src := classSkeleton("d", "a", "c", map[string]interface{}{"name": "o'x", "required": false})
	if !strings.Contains(src, "name = 'o''x'") {
		t.Errorf("quote not doubled in the WITH-key literal:\n%s", src)
	}
}

func TestClassSkeletonMultiLineHeaderValuesStayInComment(t *testing.T) {
	src := classSkeleton("line one\nline two\r\nline three", "au\nthor", "ca\rt")
	for _, line := range strings.Split(src, "\n") {
		if line == "" || strings.HasPrefix(line, "CLASS ") || strings.HasPrefix(line, "ENDCLASS") {
			break
		}
		if !strings.HasPrefix(line, "*&") {
			t.Fatalf("header line outside the comment: %q", line)
		}
	}
	if !strings.Contains(src, "*& Description: line one line two line three") {
		t.Error("line breaks should become single spaces")
	}
}

func TestClassSkeletonRequiredParameterChecksInitial(t *testing.T) {
	src := classSkeleton("d", "a", "c", map[string]interface{}{"name": "material", "required": true})
	if !strings.Contains(src, "IF lv_p1 IS INITIAL.") {
		t.Error("required parameter must be checked with IS INITIAL")
	}
	if !strings.Contains(src, "it_params[ name = 'material' ]-value OPTIONAL") {
		t.Error("table-expression read missing")
	}
	if !regexp.MustCompile(`APPEND VALUE #\( type = 'E' message = \|Required parameter material is missing\| \) TO et_messages\.`).MatchString(src) {
		t.Error("E row missing")
	}
	if strings.Contains(src, "READ TABLE") {
		t.Error("READ TABLE should be gone")
	}
}

func TestClassSkeletonOptionalParameterHasNoCheck(t *testing.T) {
	src := classSkeleton("d", "a", "c", map[string]interface{}{"name": "plant", "required": false})
	if strings.Contains(src, "IS INITIAL") || strings.Contains(src, "type = 'E'") {
		t.Error("an optional parameter must not generate a check")
	}
	if !strings.Contains(src, "DATA(lv_p1) = VALUE string(") {
		t.Error("optional parameter must still be read")
	}
}

func TestClassSkeletonSuccessPathEndsWithResultAndSRow(t *testing.T) {
	src := classSkeleton("d", "a", "c", map[string]interface{}{"name": "material", "required": true})
	ri := strings.Index(src, "name = 'RESULT'")
	si := strings.Index(src, "type = 'S'")
	if ri < 0 || si < 0 || ri > si {
		t.Fatalf("RESULT row then S row expected (RESULT at %d, S at %d)", ri, si)
	}
	if !strings.Contains(src, "any row of type E, A or X fails the call") {
		t.Error("contract comment missing")
	}
}

func TestToolInitRefusesParameterNameOver30Chars(t *testing.T) {
	dir := t.TempDir()
	cmd := &cobra.Command{Use: "init"}
	for _, f := range []string{"description", "author", "version", "category", "program", "subroutine", "params", "output-dir"} {
		cmd.Flags().String(f, "", "")
	}
	cmd.Flags().Bool("class", false, "")
	_ = cmd.Flags().Set("class", "true")
	_ = cmd.Flags().Set("output-dir", dir)
	_ = cmd.Flags().Set("author", "tester")
	_ = cmd.Flags().Set("params", "customer_identification_number_xx:string:required")

	err := runInitDynamicTool("demo", cmd)
	if err == nil || !strings.Contains(err.Error(), "at most 30") {
		t.Fatalf("expected a clear refusal, got %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("nothing may be written when init refuses, found %d files", len(entries))
	}
	// A 30-character name is accepted.
	_ = cmd.Flags().Set("params", strings.Repeat("b", 30)+":string:required")
	if err := runInitDynamicTool("demo", cmd); err != nil {
		t.Fatalf("30-character name refused: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "demo.abap")); err != nil {
		t.Errorf("abap file not written: %v", err)
	}
}
