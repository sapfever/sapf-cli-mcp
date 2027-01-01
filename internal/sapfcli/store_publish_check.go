// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"

	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
	"github.com/spf13/cobra"
)

// The local checks of `store publish` run before the session is read and before any
// network call:
//  1. a class item needs the class signal in the file
//     (PUBLISH_NOT_A_CLASS_FILE): the file's first statement is
//     CLASS <sap_class> DEFINITION and the class implements ZIF_SAPFEVER_TOOL;
//     a program keeps "one signal decides" (sap_program with a file that gives
//     no signal is a program);
//  2. a class needs an explicit --system (PUBLISH_CLASS_NEEDS_SYSTEM);
//     default_system does not count; any system type is accepted.
func checkPublishClassSystem(cmd *cobra.Command) error {
	tplData, err := os.ReadFile(itemPublishTemplate)
	if err != nil {
		return nil // the publish reports the file
	}
	var tpl map[string]interface{}
	if json.Unmarshal(tplData, &tpl) != nil {
		return nil
	}
	srcBytes, _ := os.ReadFile(itemPublishSource)
	src := string(srcBytes)
	name, _ := tpl["name"].(string)
	object := publishObject(cmd, tpl)

	if err := checkPublishClassFile(tpl, src, name, object); err != nil {
		return err
	}
	if !publishIsClass(tpl, src) {
		return nil
	}
	if f := cmd.Flag("system"); f != nil && f.Changed && strings.TrimSpace(f.Value.String()) != "" {
		return nil
	}
	e := httpconn.NewSystemError(httpconn.CodePublishClassNeedsSystem, "", false)
	e.Name, e.Object = name, object
	return e
}

// publishObject is "tool" or "resource", as the publish command decides it.
func publishObject(cmd *cobra.Command, tpl map[string]interface{}) string {
	if strings.EqualFold(itemPublishType, "resource") {
		return "resource"
	}
	if !cmd.Flags().Changed("type") {
		_, a := tpl["mime_type"]
		_, b := tpl["mimeType"]
		_, c := tpl["uri"]
		if a || b || c {
			return "resource"
		}
	}
	return "tool"
}

// checkPublishClassFile is sap_class in the JSON (and no sap_program)
// needs a complete class in the file.
func checkPublishClassFile(tpl map[string]interface{}, src, name, object string) error {
	cls, _ := tpl["sap_class"].(string)
	prog, _ := tpl["sap_program"].(string)
	if cls == "" || prog != "" {
		return nil
	}
	cls = strings.ToUpper(strings.TrimSpace(cls))
	refuse := func(reason string) error {
		e := httpconn.NewSystemError(httpconn.CodePublishNotAClassFile, "", false)
		e.Tool, e.Object, e.Name, e.Reason = name, object, cls, reason
		return e
	}
	kind, declared := abapSignal(src)
	switch {
	case kind != "class":
		return refuse("it does not start with CLASS " + cls + " DEFINITION")
	case declared != cls:
		return refuse("it declares class " + declared)
	case !implementsToolInterface(src):
		return refuse("the class does not implement ZIF_SAPFEVER_TOOL")
	}
	return nil
}

// publishIsClass tells a class item: the template names a class and no
// program, or (no JSON signal) the file's first statement is a class definition.
func publishIsClass(tpl map[string]interface{}, source string) bool {
	cls, _ := tpl["sap_class"].(string)
	prog, _ := tpl["sap_program"].(string)
	if cls != "" && prog == "" {
		return true
	}
	if prog != "" {
		return false
	}
	kind, _ := abapSignal(source)
	return kind == "class"
}

// abapStatements strips comments (full-line '*', inline '"') and the contents
// of string literals ('...', `...`, |...|), then splits at '.'.
func abapStatements(src string) []string {
	var b strings.Builder
	for _, line := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "*") {
			continue
		}
		var quote rune
		for _, r := range line {
			if quote != 0 {
				if r == quote {
					quote = 0
					b.WriteRune(r)
				}
				continue
			}
			if r == '"' {
				break
			}
			if r == '\'' || r == '`' || r == '|' {
				quote = r
			}
			b.WriteRune(r)
		}
		b.WriteString("\n")
	}
	var out []string
	for _, s := range strings.Split(b.String(), ".") {
		if t := strings.Join(strings.Fields(s), " "); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// abapSignal reads the first ABAP statement:
// REPORT, PROGRAM or FORM is a program; CLASS <name> DEFINITION (not DEFERRED,
// not LOAD) is a class, with its name; anything else is no signal ("").
func abapSignal(src string) (kind, className string) {
	st := abapStatements(src)
	if len(st) == 0 {
		return "", ""
	}
	w := strings.Fields(strings.ToUpper(st[0]))
	switch w[0] {
	case "REPORT", "PROGRAM", "FORM":
		return "program", ""
	case "CLASS":
		if len(w) >= 3 && w[2] == "DEFINITION" {
			for _, x := range w[3:] {
				if x == "DEFERRED" || x == "LOAD" {
					return "", ""
				}
			}
			return "class", strings.TrimSuffix(w[1], ",")
		}
	}
	return "", ""
}

var interfacesStmt = regexp.MustCompile(`(?i)^INTERFACES\s*:?\s*(.+)$`)

// implementsToolInterface reads the INTERFACES statements (chained forms too).
func implementsToolInterface(src string) bool {
	for _, st := range abapStatements(src) {
		m := interfacesStmt.FindStringSubmatch(st)
		if m == nil {
			continue
		}
		for _, n := range strings.FieldsFunc(m[1], func(r rune) bool { return r == ',' || r == ' ' }) {
			if strings.EqualFold(n, "zif_sapfever_tool") {
				return true
			}
		}
	}
	return false
}
