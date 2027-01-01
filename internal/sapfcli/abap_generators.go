// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"fmt"
	"strings"
	"time"
)

// generateABAPToolSkeleton generates ABAP source code skeleton for a tool
func generateABAPToolSkeleton(name, program, subroutine, description, author, version, category string, parameters []map[string]interface{}) string {
	var abapCode strings.Builder

	// Header
	abapCode.WriteString(fmt.Sprintf("REPORT %s.\n\n", program))
	abapCode.WriteString("*&---------------------------------------------------------------------*\n")
	abapCode.WriteString(fmt.Sprintf("*& Dynamic Tool: %s\n", name))
	abapCode.WriteString(fmt.Sprintf("*& Description: %s\n", description))
	abapCode.WriteString(fmt.Sprintf("*& Author: %s\n", author))
	abapCode.WriteString(fmt.Sprintf("*& Version: %s\n", version))
	abapCode.WriteString(fmt.Sprintf("*& Category: %s\n", category))
	abapCode.WriteString(fmt.Sprintf("*& Created: %s\n", time.Now().Format("2006-01-02")))
	abapCode.WriteString("*&---------------------------------------------------------------------*\n\n")

	// FORM signature
	abapCode.WriteString(fmt.Sprintf("FORM %s USING it_params TYPE ztt_zmcp_params\n", subroutine))
	abapCode.WriteString("             CHANGING ct_result TYPE ztt_zmcp_params\n")
	abapCode.WriteString("                      ct_messages TYPE bapiret2_t.\n\n")

	// Clear output
	abapCode.WriteString("  \" Clear output parameters\n")
	abapCode.WriteString("  CLEAR: ct_result, ct_messages.\n")
	abapCode.WriteString("  REFRESH: ct_result, ct_messages.\n\n")

	// Local variables
	abapCode.WriteString("  \" Local variables\n")
	abapCode.WriteString("  DATA: ")
	for i, param := range parameters {
		if i > 0 {
			abapCode.WriteString("        ")
		}
		paramName, _ := param["name"].(string)
		abapCode.WriteString(fmt.Sprintf("lv_%s TYPE string,\n", paramName))
	}
	abapCode.WriteString("        lv_result_json TYPE string,\n")
	abapCode.WriteString("        ls_result TYPE zmcp_param,\n")
	abapCode.WriteString("        ls_message TYPE bapiret2.\n\n")

	// Extract parameters
	abapCode.WriteString("  \" Extract parameters\n")
	for _, param := range parameters {
		paramName, _ := param["name"].(string)
		required, _ := param["required"].(bool)
		abapCode.WriteString(fmt.Sprintf("  READ TABLE it_params INTO DATA(ls_param_%s) WITH KEY name = '%s'.\n", paramName, paramName))
		abapCode.WriteString("  IF sy-subrc = 0.\n")
		abapCode.WriteString(fmt.Sprintf("    lv_%s = ls_param_%s-value.\n", paramName, paramName))
		if required {
			abapCode.WriteString("  ELSE.\n")
			abapCode.WriteString(fmt.Sprintf("    \" Required parameter '%s' is missing\n", paramName))
			abapCode.WriteString("    ls_message-type = 'E'.\n")
			abapCode.WriteString(fmt.Sprintf("    ls_message-message = 'Required parameter %s is missing'.\n", paramName))
			abapCode.WriteString("    APPEND ls_message TO ct_messages.\n")
			abapCode.WriteString("    RETURN.\n")
		}
		abapCode.WriteString("  ENDIF.\n\n")
	}

	// Main business logic placeholder
	abapCode.WriteString("  \" TODO: Implement your business logic here\n")
	abapCode.WriteString("  \" Use the extracted parameters to perform the required operations\n\n")

	// Example result
	abapCode.WriteString("  \" Example: Return success result\n")
	abapCode.WriteString("  lv_result_json = '{\"status\": \"success\", \"message\": \"Tool executed successfully\"}'.\n")
	abapCode.WriteString("  ls_result-name = 'result'.\n")
	abapCode.WriteString("  ls_result-value = lv_result_json.\n")
	abapCode.WriteString("  APPEND ls_result TO ct_result.\n\n")

	// Success message
	abapCode.WriteString("  \" Add success message\n")
	abapCode.WriteString("  ls_message-type = 'S'.\n")
	abapCode.WriteString(fmt.Sprintf("  ls_message-message = '%s executed successfully'.\n", name))
	abapCode.WriteString("  APPEND ls_message TO ct_messages.\n\n")

	abapCode.WriteString("ENDFORM.\n")

	return abapCode.String()
}

// generateABAPResourceSkeleton generates ABAP source code skeleton for a resource
func generateABAPResourceSkeleton(name, program, subroutine, description, author, version, uri, mimeType string) string {
	var abapCode strings.Builder

	// Header
	abapCode.WriteString(fmt.Sprintf("REPORT %s.\n\n", program))
	abapCode.WriteString("*&---------------------------------------------------------------------*\n")
	abapCode.WriteString(fmt.Sprintf("*& Dynamic Resource: %s\n", name))
	abapCode.WriteString(fmt.Sprintf("*& Description: %s\n", description))
	abapCode.WriteString(fmt.Sprintf("*& Author: %s\n", author))
	abapCode.WriteString(fmt.Sprintf("*& Version: %s\n", version))
	abapCode.WriteString(fmt.Sprintf("*& URI: %s\n", uri))
	abapCode.WriteString(fmt.Sprintf("*& MIME Type: %s\n", mimeType))
	abapCode.WriteString(fmt.Sprintf("*& Created: %s\n", time.Now().Format("2006-01-02")))
	abapCode.WriteString("*&---------------------------------------------------------------------*\n\n")

	// FORM signature
	abapCode.WriteString(fmt.Sprintf("FORM %s USING it_params TYPE ztt_zmcp_params\n", subroutine))
	abapCode.WriteString("             CHANGING ct_result TYPE ztt_zmcp_params\n")
	abapCode.WriteString("                      ct_messages TYPE bapiret2_t.\n\n")

	// Clear output
	abapCode.WriteString("  \" Clear output parameters\n")
	abapCode.WriteString("  CLEAR: ct_result, ct_messages.\n")
	abapCode.WriteString("  REFRESH: ct_result, ct_messages.\n\n")

	// Local variables
	abapCode.WriteString("  \" Local variables for resource data\n")
	abapCode.WriteString("  DATA: lv_result_json TYPE string,\n")
	abapCode.WriteString("        ls_result TYPE zmcp_param,\n")
	abapCode.WriteString("        ls_message TYPE bapiret2.\n\n")

	// Extract resource-specific parameters
	abapCode.WriteString("  \" Extract resource-specific filter parameters (optional)\n")
	abapCode.WriteString("  \" LLMs will pass these parameters directly by name\n")
	abapCode.WriteString("  \" Examples:\n")
	abapCode.WriteString("  \"   READ TABLE it_params INTO DATA(ls_plant) WITH KEY name = 'plant'.\n")
	abapCode.WriteString("  \"   IF sy-subrc = 0.\n")
	abapCode.WriteString("  \"     DATA(lv_plant) = ls_plant-value.\n")
	abapCode.WriteString("  \"   ENDIF.\n")
	abapCode.WriteString("  \"\n")
	abapCode.WriteString("  \"   READ TABLE it_params INTO DATA(ls_date) WITH KEY name = 'date'.\n")
	abapCode.WriteString("  \"   IF sy-subrc = 0.\n")
	abapCode.WriteString("  \"     DATA(lv_date) = ls_date-value.\n")
	abapCode.WriteString("  \"   ENDIF.\n\n")

	// Fetch resource data
	abapCode.WriteString("  \" TODO: Fetch resource data from SAP tables\n")
	abapCode.WriteString("  \" Example: SELECT * FROM custom_config INTO TABLE lt_data WHERE active = 'X'.\n\n")

	// Build JSON response
	abapCode.WriteString("  \" TODO: Build resource JSON response\n")
	abapCode.WriteString("  \" Resources should return structured data for LLM consumption\n")
	abapCode.WriteString("  \" Example: Configuration data, schemas, reference data, etc.\n")

	// Build result JSON - Simple example that developers should customize
	abapCode.WriteString("\n  \" Build JSON response with proper escaping\n")
	abapCode.WriteString("  lv_result_json = |{ '{' }| &&\n")
	abapCode.WriteString("    |\"resource\": \"| && |" + name + "| && |\",| &&\n")
	abapCode.WriteString("    |\"version\": \"| && |" + version + "| && |\",| &&\n")
	abapCode.WriteString("    |\"timestamp\": \"| && sy-datum && |T| && sy-uzeit && |\",| &&\n")
	abapCode.WriteString("    |\"data\": { '{' }| &&\n")
	abapCode.WriteString("      |\"example_field\": \"example_value\",| &&\n")
	abapCode.WriteString("      |\"record_count\": 0| &&\n")
	abapCode.WriteString("    |{ '}' }| &&\n")
	abapCode.WriteString("  |{ '}' }|.\n\n")

	// Add result parameter
	abapCode.WriteString("  \" Return RESULT parameter with resource data\n")
	abapCode.WriteString("  ls_result-name = 'RESULT'.\n")
	abapCode.WriteString("  ls_result-value = lv_result_json.\n")
	abapCode.WriteString("  APPEND ls_result TO ct_result.\n\n")

	// Add optional metadata parameters
	abapCode.WriteString("  \" Optional: Add metadata parameters\n")
	abapCode.WriteString("  \" APPEND VALUE #( name = 'CONTENT_TYPE' value = '" + mimeType + "' ) TO ct_result.\n")
	abapCode.WriteString("  \" APPEND VALUE #( name = 'LAST_MODIFIED' value = sy-datum ) TO ct_result.\n\n")

	// Add success message
	abapCode.WriteString("  \" Add success message\n")
	abapCode.WriteString("  ls_message-type = 'S'.\n")
	abapCode.WriteString(fmt.Sprintf("  ls_message-message = '%s resource data retrieved successfully'.\n", name))
	abapCode.WriteString("  APPEND ls_message TO ct_messages.\n\n")

	// End main FORM
	abapCode.WriteString("ENDFORM.\n")

	return abapCode.String()
}

// maxABAPParamNameLen is the length of the CHAR30 name field of ZTT_ZMCP_PARAMS.
const maxABAPParamNameLen = 30

// abapHeaderValue makes a value safe for a "*&" comment line: a line break
// would put the rest of the value outside the comment.
func abapHeaderValue(v string) string {
	return strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(v)
}

// abapLiteral escapes a value for a '...' text literal.
func abapLiteral(v string) string {
	return strings.ReplaceAll(abapHeaderValue(v), "'", "''")
}

// abapStringTemplate escapes a value for a |...| string template.
func abapStringTemplate(v string) string {
	return strings.NewReplacer("\\", "\\\\", "|", "\\|", "{", "\\{", "}", "\\}").Replace(abapHeaderValue(v))
}

// generateABAPClassToolSkeleton generates the ABAP source of an HTTP tool: a
// final class implementing ZIF_SAPFEVER_TOOL, built-in types only. Parameter
// locals are named by index (lv_p1, lv_p2, ...) so that no parameter name ever
// becomes an ABAP identifier; the real name sits in a comment and in the
// WITH-key literal.
func generateABAPClassToolSkeleton(name, class, description, author, version, category string, parameters []map[string]interface{}) string {
	lower := strings.ToLower(class)
	var b strings.Builder
	b.WriteString("*&---------------------------------------------------------------------*\n")
	b.WriteString(fmt.Sprintf("*& HTTP Tool: %s\n", abapHeaderValue(name)))
	b.WriteString(fmt.Sprintf("*& Description: %s\n", abapHeaderValue(description)))
	b.WriteString(fmt.Sprintf("*& Author: %s\n", abapHeaderValue(author)))
	b.WriteString(fmt.Sprintf("*& Version: %s\n", abapHeaderValue(version)))
	b.WriteString(fmt.Sprintf("*& Category: %s\n", abapHeaderValue(category)))
	b.WriteString(fmt.Sprintf("*& Created: %s\n", time.Now().Format("2006-01-02")))
	b.WriteString("*&---------------------------------------------------------------------*\n")
	b.WriteString(fmt.Sprintf("CLASS %s DEFINITION\n  PUBLIC\n  FINAL\n  CREATE PUBLIC.\n\n", lower))
	b.WriteString("  PUBLIC SECTION.\n    INTERFACES zif_sapfever_tool.\n\nENDCLASS.\n\n")
	b.WriteString(fmt.Sprintf("CLASS %s IMPLEMENTATION.\n\n", lower))
	b.WriteString("  METHOD zif_sapfever_tool~execute.\n")
	b.WriteString("    CLEAR: et_result, et_messages.\n\n")
	if len(parameters) > 0 {
		b.WriteString("    \" Read the input parameters (empty string if the caller did not send one)\n")
		for i, param := range parameters {
			p, _ := param["name"].(string)
			required, _ := param["required"].(bool)
			local := fmt.Sprintf("lv_p%d", i+1)
			b.WriteString(fmt.Sprintf("    \" parameter: %s\n", abapHeaderValue(p)))
			b.WriteString(fmt.Sprintf("    DATA(%s) = VALUE string( it_params[ name = '%s' ]-value OPTIONAL ).\n", local, abapLiteral(p)))
			if required {
				b.WriteString(fmt.Sprintf("    IF %s IS INITIAL.\n", local))
				b.WriteString(fmt.Sprintf("      APPEND VALUE #( type = 'E' message = |Required parameter %s is missing| ) TO et_messages.\n", abapStringTemplate(p)))
				b.WriteString("      RETURN.\n")
				b.WriteString("    ENDIF.\n")
			}
			b.WriteString("\n")
		}
	}
	b.WriteString("    \" TODO: implement your business logic here\n\n")
	b.WriteString("    \" The tool's JSON goes into the row named RESULT\n")
	b.WriteString("    APPEND VALUE #( name = 'RESULT' value = '{\"status\":\"success\"}' ) TO et_result.\n")
	b.WriteString("    \" et_messages holds BAPIRET2 rows; any row of type E, A or X fails the call\n")
	b.WriteString(fmt.Sprintf("    APPEND VALUE #( type = 'S' message = |%s executed successfully| ) TO et_messages.\n", abapStringTemplate(name)))
	b.WriteString("  ENDMETHOD.\n\nENDCLASS.\n")
	return b.String()
}
