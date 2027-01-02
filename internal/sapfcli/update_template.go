// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/spf13/cobra"
)

// `tool update` and `resource update` take the same template flags as create:
// --template-file and the per-field flags (--description, --params, --author,
// --version, and --program/--subroutine for programs). The changed template
// goes to the local record; the source goes to SAP only when --source-file is
// given, so a template-only update makes no SAP write.
//
// The object stays the record's: update never changes the class or the
// program. A template file or a
// flag that names another one is refused; create a new tool for that.

// addUpdateTemplateFlags registers the template flags of update commands.
func addUpdateTemplateFlags(c *cobra.Command, object string) {
	c.Flags().StringP("template-file", "t", "", "JSON template file: its parameters, description and other fields replace the record's (the class or program stays the record's)")
	c.Flags().StringP("description", "d", "", "New "+object+" description")
	c.Flags().String("params", "", "New parameters (format: name:type:required/optional,...); replaces the record's list")
	c.Flags().String("author", "", "New "+object+" author")
	c.Flags().String("version", "", "New "+object+" version")
	c.Flags().StringP("program", "p", "", "Program tools only: must equal the record's program (update cannot rename it)")
	c.Flags().StringP("subroutine", "s", "", "Program tools only: must equal the record's subroutine")
}

// templateFlagsGiven reports whether any template flag was set.
func templateFlagsGiven(cmd *cobra.Command) bool {
	for _, f := range []string{"template-file", "description", "params", "author", "version", "program", "subroutine"} {
		if cmd.Flags().Changed(f) {
			return true
		}
	}
	return false
}

// parseParamsFlag reads "name:type[:required|optional],..." (the init format).
func parseParamsFlag(s string) ([]types.DynamicParameter, error) {
	var out []types.DynamicParameter
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		parts := strings.Split(p, ":")
		if len(parts) < 2 {
			return nil, fmt.Errorf("invalid parameter format: %s (expected name:type[:required/optional])", p)
		}
		name := strings.TrimSpace(parts[0])
		out = append(out, types.DynamicParameter{
			Name:        name,
			Type:        strings.TrimSpace(parts[1]),
			Required:    len(parts) > 2 && strings.EqualFold(strings.TrimSpace(parts[2]), "required"),
			Description: fmt.Sprintf("Parameter %s", name),
		})
	}
	return out, nil
}

// objectIdentity is the class or program of a record or template.
type objectIdentity struct{ class, method, program, subroutine string }

func (o objectIdentity) isClass() bool { return o.class != "" && o.program == "" }

func (o objectIdentity) label() string {
	if o.isClass() {
		return "class " + o.class
	}
	return "program " + o.program
}

// checkSameObject refuses a template file whose class or program is not the
// record's.
func checkSameObject(object, name string, rec, file objectIdentity) error {
	if file.class == "" && file.program == "" {
		return nil
	}
	same := file.isClass() == rec.isClass()
	if same && rec.isClass() {
		same = strings.EqualFold(file.class, rec.class)
	} else if same {
		same = file.program == "" || strings.EqualFold(file.program, rec.program)
	}
	if same {
		return nil
	}
	return fmt.Errorf("the template names %s, but %s '%s' is %s. update keeps the %s's class or program; to use another one, create a new %s",
		file.label(), object, name, rec.label(), object, object)
}

// applyFieldFlags puts the per-field flags over a template's fields.
func applyFieldFlags(cmd *cobra.Command, object, name string, rec objectIdentity, desc, author, version *string, params *[]types.DynamicParameter) error {
	if cmd.Flags().Changed("program") || cmd.Flags().Changed("subroutine") {
		p, _ := cmd.Flags().GetString("program")
		s, _ := cmd.Flags().GetString("subroutine")
		if rec.isClass() {
			return fmt.Errorf("%s '%s' is %s; --program and --subroutine apply to program %ss only", object, name, rec.label(), object)
		}
		if (p != "" && !strings.EqualFold(p, rec.program)) || (s != "" && !strings.EqualFold(s, rec.subroutine)) {
			return fmt.Errorf("%s '%s' is program %s (subroutine %s); update cannot rename it. To use another program, create a new %s",
				object, name, rec.program, rec.subroutine, object)
		}
	}
	if cmd.Flags().Changed("description") {
		*desc, _ = cmd.Flags().GetString("description")
	}
	if cmd.Flags().Changed("author") {
		*author, _ = cmd.Flags().GetString("author")
	}
	if cmd.Flags().Changed("version") {
		*version, _ = cmd.Flags().GetString("version")
	}
	if cmd.Flags().Changed("params") {
		s, _ := cmd.Flags().GetString("params")
		ps, err := parseParamsFlag(s)
		if err != nil {
			return err
		}
		*params = ps
	}
	return nil
}

// mergedToolTemplate builds the template `tool update` writes: the record's,
// replaced by --template-file when given, then the per-field flags. The class
// or program, method or subroutine, name and system type stay the record's.
func mergedToolTemplate(cmd *cobra.Command, name string, rec *types.DynamicToolTemplate) (*types.DynamicToolTemplate, error) {
	recID := objectIdentity{rec.SAPClass, rec.SAPMethod, rec.SAPProgram, rec.SAPSubroutine}
	t := *rec
	if f, _ := cmd.Flags().GetString("template-file"); f != "" {
		// The file is laid over the record: keys it has replace the
		// record's, keys it lacks stay (a partial template is fine).
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, fmt.Errorf("failed to read template: %w", err)
		}
		var fileID types.DynamicToolTemplate
		if err := json.Unmarshal(data, &fileID); err != nil {
			return nil, fmt.Errorf("failed to load template: %w", err)
		}
		if err := checkSameObject("tool", name, recID, objectIdentity{fileID.SAPClass, fileID.SAPMethod, fileID.SAPProgram, fileID.SAPSubroutine}); err != nil {
			return nil, err
		}
		t.Parameters = append([]types.DynamicParameter(nil), rec.Parameters...)
		if err := json.Unmarshal(data, &t); err != nil {
			return nil, fmt.Errorf("failed to load template: %w", err)
		}
	}
	if err := applyFieldFlags(cmd, "tool", name, recID, &t.Description, &t.Author, &t.Version, &t.Parameters); err != nil {
		return nil, err
	}
	t.Type, t.Name, t.SystemType = types.ConfigTypeTool, rec.Name, rec.SystemType
	if t.Name == "" {
		t.Name = name
	}
	t.SAPClass, t.SAPProgram, t.SAPSubroutine = rec.SAPClass, rec.SAPProgram, rec.SAPSubroutine
	if t.SAPMethod == "" || rec.SAPClass == "" {
		t.SAPMethod = rec.SAPMethod
	}
	if t.Version == "" {
		t.Version = rec.Version
	}
	if t.Description == "" {
		t.Description = rec.Description
	}
	return &t, nil
}

// mergedResourceTemplate is mergedToolTemplate for a resource record.
func mergedResourceTemplate(cmd *cobra.Command, name string, rec *types.DynamicResourceTemplate) (*types.DynamicResourceTemplate, error) {
	recID := objectIdentity{rec.SAPClass, rec.SAPMethod, rec.SAPProgram, rec.SAPSubroutine}
	t := *rec
	if f, _ := cmd.Flags().GetString("template-file"); f != "" {
		// The file is laid over the record: keys it has replace the
		// record's, keys it lacks stay (a partial template is fine).
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, fmt.Errorf("failed to read template: %w", err)
		}
		var fileID types.DynamicResourceTemplate
		if err := json.Unmarshal(data, &fileID); err != nil {
			return nil, fmt.Errorf("failed to load template: %w", err)
		}
		if err := checkSameObject("resource", name, recID, objectIdentity{fileID.SAPClass, fileID.SAPMethod, fileID.SAPProgram, fileID.SAPSubroutine}); err != nil {
			return nil, err
		}
		t.Parameters = append([]types.DynamicParameter(nil), rec.Parameters...)
		if err := json.Unmarshal(data, &t); err != nil {
			return nil, fmt.Errorf("failed to load template: %w", err)
		}
	}
	if err := applyFieldFlags(cmd, "resource", name, recID, &t.Description, &t.Author, &t.Version, &t.Parameters); err != nil {
		return nil, err
	}
	t.Type, t.Name, t.SystemType = types.ConfigTypeResource, rec.Name, rec.SystemType
	if t.Name == "" {
		t.Name = name
	}
	t.SAPClass, t.SAPProgram, t.SAPSubroutine = rec.SAPClass, rec.SAPProgram, rec.SAPSubroutine
	if t.SAPMethod == "" || rec.SAPClass == "" {
		t.SAPMethod = rec.SAPMethod
	}
	if t.Version == "" {
		t.Version = rec.Version
	}
	if t.Description == "" {
		t.Description = rec.Description
	}
	if t.URI == "" {
		t.URI = rec.URI
	}
	if t.MIMEType == "" {
		t.MIMEType = rec.MIMEType
	}
	return &t, nil
}

// createLongHelp is the --help text of `tool create` and `resource create`:
// the format follows the --system: a class on an HTTP system, a
// program on an RFC system.
func createLongHelp(object, programPrefix string) string {
	return fmt.Sprintf(`Create a %[1]s and deploy its ABAP source. The format follows the --system:

HTTP system (base_url, no host/sysnr): a CLASS
  - Name ZCL_SF_<NAME> (at most 30 characters; derived from the %[1]s name, or
    sap_class in --template-file). The source is a complete global class:
      CLASS zcl_sf_<name> DEFINITION PUBLIC FINAL CREATE PUBLIC.
        PUBLIC SECTION.
          INTERFACES zif_sapfever_tool.
      ENDCLASS.
      CLASS zcl_sf_<name> IMPLEMENTATION.
        METHOD zif_sapfever_tool~execute. ... ENDMETHOD.
      ENDCLASS.
    sap_method is ZIF_SAPFEVER_TOOL~EXECUTE (EXECUTE is accepted too).
  - Created over ADT with the user of the system entry (a developer), in $TMP
    only (--dev-class other than $TMP is refused). The class must activate.
  - S/4HANA Cloud Public Edition, create is refused. A developer deploys the
    class in ADT, then: sapf-cli %[1]s import <NAME> --system <ID> --template-file <file>

RFC system (host and sysnr; also a dual entry): a PROGRAM
  - Name %[2]s<NAME> (or --program / sap_program), with a FORM execute
    subroutine (--subroutine), deployed through ZCL_SAPFEVER_MCP_UTIL.
  - A class is not created over RFC (CLASS_NOT_AUTHORED_OVER_RFC): deploy it by
    hand, then use '%[1]s import'.

Start from the scaffold: sapf-cli %[1]s init <NAME> (a class on an HTTP system,
a program on RFC; --class writes a class anywhere). A %[1]s and a %[3]s may not
share a name or a class.

Examples:
  sapf-cli %[1]s init my_%[1]s --system QAS
  sapf-cli %[1]s create my_%[1]s --template-file my_%[1]s_template.json --source-file my_%[1]s.abap --system QAS
  sapf-cli %[1]s create my_%[1]s --template-file my_%[1]s_template.json --source-file my_%[1]s.abap --system ECC`,
		object, programPrefix, otherObject(object))
}

func otherObject(object string) string {
	if object == "tool" {
		return "resource"
	}
	return "tool"
}
