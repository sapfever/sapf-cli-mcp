// SPDX-License-Identifier: Apache-2.0

package installer

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The table-type definition files are reference only: the
// installer creates the table types from Go arguments. This test keeps the two
// in step: name, description and row type in each .ttyp.txt must equal the
// arguments of the createTableType calls in rfc.go and http.go.
func TestTableTypeDefinitionFilesMatchTheInstaller(t *testing.T) {
	read := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	field := func(def, key string) string {
		m := regexp.MustCompile(`(?m)^` + key + `:\s*(\S+(?: \S+)*?)\s*$`).FindStringSubmatch(def)
		if m == nil {
			t.Fatalf("no %s in:\n%s", key, def)
		}
		return m[1]
	}
	calls := regexp.MustCompile(`createTableType\("([^"]+)", "([^"]+)", pkg, "([^"]+)"`)
	type call struct{ desc, row string }
	found := map[string][]call{}
	for _, src := range []string{"rfc.go", "http.go"} {
		for _, m := range calls.FindAllStringSubmatch(read(src), -1) {
			found[m[1]] = append(found[m[1]], call{m[2], m[3]})
		}
	}
	for path, wantCalls := range map[string]int{
		"../backend/common/ZTT_ZMCP_PARAMS.ttyp.txt":     2, // RFC and HTTP install
		"../backend/rfc/ZTT_ZMCP_DATA_EXCHANGE.ttyp.txt": 1, // RFC only
	} {
		def := read(path)
		name := field(def, "name")
		desc := field(def, "description")
		row := strings.Fields(field(def, "rowType"))[0]
		cs := found[name]
		if len(cs) != wantCalls {
			t.Errorf("%s: %d createTableType calls for %s, want %d", path, len(cs), name, wantCalls)
		}
		for _, c := range cs {
			if c.desc != desc || c.row != row {
				t.Errorf("%s drifted from the installer: file (%q, %q), code (%q, %q)", path, desc, row, c.desc, c.row)
			}
		}
	}
}
