// SPDX-License-Identifier: Apache-2.0

package templates

import (
	"fmt"
	"strings"
)

// ValidationGuidance provides LLM-friendly error messages and guidance
type ValidationGuidance struct{}

// GetZBAPIComplianceGuidance returns comprehensive guidance for ZBAPI compliance
func (vg *ValidationGuidance) GetZBAPIComplianceGuidance() string {
	return `
🔧 ZBAPI COMPLIANCE REQUIREMENTS (MANDATORY):

⚠️  CRITICAL: DO NOT USE FUNCTION, CLASS, or PARAMETERS statements!
⚠️  CRITICAL: REPORT and program name MUST be in UPPERCASE!

ONLY ACCEPTABLE PATTERN (ZBAPI Framework):
-------------------------------------------
*&---------------------------------------------------------------------*
*& Report ZSF_DT_TOOL_NAME
*&---------------------------------------------------------------------*
REPORT ZSF_DT_TOOL_NAME.

FORM execute USING it_params TYPE ztt_zmcp_params
             CHANGING ct_result TYPE ztt_zmcp_params
                      ct_messages TYPE bapiret2_t.
  DATA: ls_param TYPE zmcp_param.  " CRITICAL: zmcp_param (singular) not zmcp_params!

  READ TABLE it_params INTO ls_param WITH KEY name = 'PARAM_NAME'.
  " Your business logic here
ENDFORM.

1. REPORT STATEMENT (CRITICAL):
   ✅ MUST be in UPPERCASE: REPORT ZSF_DT_TOOL_NAME.
   ❌ NEVER use lowercase: report zsf_dt_tool_name (causes deployment errors)
   ❌ NEVER use PARAMETERS statement (not ZBAPI compliant)

2. FORM SIGNATURE (CRITICAL - Parameter types must match exactly):
   FORM [any_valid_name] USING it_params TYPE ztt_zmcp_params
                         CHANGING ct_result TYPE ztt_zmcp_params
                                  ct_messages TYPE bapiret2_t.

   Note: Subroutine name can be any valid ABAP name (EXECUTE, PROCESS, RUN, etc.)
   Only the parameter signature (types and order) is validated by ZBAPI.

3. FORBIDDEN PATTERNS:
   ❌ FUNCTION z_tool_name - This is NOT a function module!
   ❌ CLASS zcl_tool_name - This is NOT a class!
   ❌ PARAMETERS: p_table... - This is NOT a selection screen program!
   ❌ report zsf_dt_tool - Lowercase REPORT causes errors!

2. PARAMETER HANDLING (it_params structure):
   ✅ IT_PARAMS structure: Table of zmcp_param with name + value fields
   ✅ wa_param-name: Parameter name (string, case-insensitive)
   ✅ wa_param-value: Parameter value (always string, convert as needed)
   ✅ ALWAYS clear output parameters first: CLEAR: et_result, et_messages.
   ✅ Extract parameters using: LOOP AT it_params INTO wa_param
   ✅ Support multiple name formats: 'paramName' OR 'PARAM_NAME' OR 'param_name'
   ✅ Convert string values to appropriate ABAP types (string/integer/boolean/date)
   ✅ Return results via ct_result parameter only

3. JSON RESPONSE RULES (ZBAPI REQUIREMENT):
   ✅ FIRST ENTRY in ct_result MUST be named 'RESULT' with JSON string value
   ✅ JSON must follow structure: {"status": "success", "data": {...}}
   ✅ Use && for string concatenation, NEVER + operator
   ✅ Escape quotes in strings: REPLACE ALL OCCURRENCES OF '"' IN value WITH '\"'
   
   REQUIRED JSON STRUCTURE:
   {
     "status": "success",    // Use "success" or "error"
     "data": {...}           // Your actual result data (can be object, array, or string)
   }
   
   RESPONSE PATTERN:
   DATA: lv_json TYPE string,
         ls_result TYPE zmcp_param.
   
   " Build JSON manually with proper escaping
   lv_json = '{"status": "success"'.
   lv_json = lv_json && ', "data": {"field1": "value1", "field2": "value2"}'.
   lv_json = lv_json && '}'.
   
   " Add as RESULT entry (ZBAPI requirement)
   ls_result-name = 'RESULT'.
   ls_result-value = lv_json.
   APPEND ls_result TO ct_result.

4. MESSAGE HANDLING (INDEPENDENT - NO CORE CLASSES):
   ✅ Add messages directly to ct_messages using bapiret2 structure
   ✅ Choose appropriate message types (S/E/W for critical, I/T/D/P for debug)
   ✅ Include descriptive context in all messages
   
   MESSAGE PATTERN:
   DATA: ls_message TYPE bapiret2.
   ls_message-type = 'S'.  " S=Success, E=Error, W=Warning, I=Info
   ls_message-message = 'Your descriptive message here'.
   APPEND ls_message TO ct_messages.

5. ERROR HANDLING:
   ✅ Use TRY-CATCH blocks around main processing
   ✅ Return error JSON via ct_result on failures
   ✅ Log all exceptions with detailed context using ct_messages
   
   ERROR RESPONSE PATTERN:
   CATCH cx_root INTO DATA(lx_error).
     DATA(lv_error_text) = lx_error->get_text( ).
     " Create error JSON
     lv_json = '{"status": "error"'.
     lv_json = lv_json && ', "data": {"error": "' && lv_error_text && '"}'.
     lv_json = lv_json && '}'.
     " Add to result
     ls_result-name = 'RESULT'.
     ls_result-value = lv_json.
     APPEND ls_result TO ct_result.
     " Log error message
     ls_message-type = 'E'.
     ls_message-message = 'Exception: ' && lv_error_text.
     APPEND ls_message TO ct_messages.
     RETURN.
`
}

// GetJSONResponseGuidance returns guidance for proper JSON response formatting
func (vg *ValidationGuidance) GetJSONResponseGuidance() string {
	return `
📄 JSON RESPONSE FORMATTING GUIDE:

CORRECT PATTERN (Manual JSON Building - NO Core Classes):
DATA: lv_json TYPE string,
      ls_result TYPE zmcp_param.

" Build JSON manually for independence
lv_json = '{"status": "success"'.
lv_json = lv_json && ', "data": {'.
lv_json = lv_json && '"result": "success"'.
lv_json = lv_json && ', "count": 42'.
lv_json = lv_json && ', "valid": true'.
lv_json = lv_json && '}'.
lv_json = lv_json && '}'.

" Return via ct_result (ZBAPI requirement)
ls_result-name = 'RESULT'.
ls_result-value = lv_json.
APPEND ls_result TO ct_result.

COMMON MISTAKES TO AVOID:
❌ Returning via EXPORTING parameters - not ZBAPI compliant
❌ Using + operator for concatenation - use && instead
❌ Missing string escaping - breaks JSON parsing
❌ Wrong JSON structure - must use {"status": "success", "data": {...}}
`
}

// GetNamingConventionGuidance returns guidance on naming conventions
func (vg *ValidationGuidance) GetNamingConventionGuidance() string {
	return `
📛 NAMING CONVENTION REQUIREMENTS:

DYNAMIC TOOLS:
✅ Must start with: ZSF_DT_
✅ Examples: ZSF_DT_CSV_PARSER, ZSF_DT_EMAIL_SENDER
✅ Maximum length: 30 characters
✅ Use descriptive, clear names

DYNAMIC RESOURCES:
✅ Must start with: ZSF_DR_
✅ Examples: ZSF_DR_CONFIG_DATA, ZSF_DR_TEMPLATE
✅ Maximum length: 30 characters
✅ Use descriptive, clear names

BEST PRACTICES:
- Use underscores to separate words
- Avoid abbreviations unless commonly understood
- Include the purpose/domain in the name
- Keep names meaningful but concise
- Follow SAP object naming standards
`
}

// GetParameterDefinitionGuidance returns guidance for defining tool/resource parameters
func (vg *ValidationGuidance) GetParameterDefinitionGuidance() string {
	return `
📋 PARAMETER DEFINITION GUIDE:

AUTOMATIC PARAMETER EXTRACTION:
✅ The system automatically extracts parameters from your ABAP code
✅ Looks for patterns: READ TABLE it_params WITH KEY name = 'parameter_name'
✅ Auto-extracted parameters are marked as optional
✅ Types are inferred from variable usage context

EXPLICIT PARAMETER DEFINITION (RECOMMENDED):
For better control, provide parameters as JSON array:

{
  "parameters": [
    {
      "name": "tableName",
      "type": "string",
      "required": true,
      "description": "SAP table name to query"
    },
    {
      "name": "maxRows",
      "type": "number",
      "required": false,
      "description": "Maximum number of rows to return (default: 100)"
    },
    {
      "name": "includeMetadata",
      "type": "boolean",
      "required": false,
      "description": "Include table metadata in response"
    }
  ]
}

PARAMETER TYPES:
✅ "string" - Text values (default if type inference fails)
✅ "number" - Numeric values (integers or decimals)
✅ "boolean" - True/false values

ABAP PARAMETER EXTRACTION PATTERN:
READ TABLE it_params INTO DATA(ls_param) WITH KEY name = 'tableName'.
IF sy-subrc = 0.
  DATA(lv_table_name) = ls_param-value.  " Always string, convert as needed
ENDIF.

" For numbers
READ TABLE it_params INTO DATA(ls_max_rows) WITH KEY name = 'maxRows'.
IF sy-subrc = 0.
  DATA(lv_max_rows) = CONV i( ls_max_rows-value ).  " Convert to integer
ENDIF.

" For booleans
READ TABLE it_params INTO DATA(ls_flag) WITH KEY name = 'includeMetadata'.
IF sy-subrc = 0.
  DATA(lv_include_metadata) = COND abap_bool(
    WHEN ls_flag-value = 'true' OR ls_flag-value = 'X' OR ls_flag-value = '1'
    THEN abap_true
    ELSE abap_false
  ).
ENDIF.

BEST PRACTICES:
- Use descriptive parameter names (camelCase or snake_case)
- Mark required parameters clearly
- Provide meaningful descriptions
- Define sensible defaults in ABAP code
- Validate parameter values and return errors if invalid
`
}

// GetCLIResourceGuidanceSummary returns concise guidance for CLI resource help text
func (vg *ValidationGuidance) GetCLIResourceGuidanceSummary() string {
	return `
NAMING CONVENTION (CRITICAL):
  Resource names must start with: ZSF_DR_[descriptive_name]
  Examples: ZSF_DR_CONFIG_DATA, ZSF_DR_HELP_CONTENT, ZSF_DR_SYSTEM_INFO

REQUIRED SUBROUTINE SIGNATURE:
  FORM [any_valid_name]
    USING it_params TYPE ztt_zmcp_params
    CHANGING ct_result TYPE ztt_zmcp_params
             ct_messages TYPE bapiret2_t.
  
  Note: Subroutine name is flexible - use any valid ABAP name (EXECUTE, PROCESS, RUN, etc.)
  Only the parameter signature (types and order) is validated by ZBAPI.

IT_PARAMS STRUCTURE (CRITICAL):
  it_params = table of zmcp_param with two fields:
    - name  (string): Parameter name (case-insensitive)  
    - value (string): Parameter value (always string, convert as needed)
  
  PARAMETER EXTRACTION PATTERN:
    DATA: wa_param TYPE zmcp_param.
    LOOP AT it_params INTO wa_param.
      CASE wa_param-name.
        WHEN 'dataType' OR 'DATA_TYPE' OR 'data_type'.
          lv_data_type = wa_param-value.  " Resource-specific params
      ENDCASE.
    ENDLOOP.

JSON RESPONSE REQUIREMENTS (ZBAPI COMPLIANCE):
  - FIRST ENTRY in ct_result MUST be named 'RESULT' with JSON string value
  - JSON structure: {"success": true/false, "data": {...}, "message": "..."}
  - Use && for concatenation, NEVER + operator  
  - Escape quotes: REPLACE ALL OCCURRENCES OF '"' IN value WITH '\"'
  - NO core utility classes - dynamic resources must be independent
  
  MANUAL JSON BUILDING PATTERN:
  DATA: lv_json TYPE string,
        ls_result TYPE zmcp_param.
  
  " Build JSON step by step
  lv_json = '{"success": true'.
  lv_json = lv_json && ', "data": "your_resource_data"'.
  lv_json = lv_json && ', "message": "Resource retrieved"}'.
  
  " Add as RESULT entry (ZBAPI requirement)
  ls_result-name = 'RESULT'.
  ls_result-value = lv_json.
  APPEND ls_result TO ct_result.

USAGE EXAMPLES:
  " Simple success response:
  DATA: lv_json TYPE string,
        ls_result TYPE zmcp_param.
  lv_json = '{"success": true, "message": "Configuration data retrieved successfully"}'.
  ls_result-name = 'RESULT'.
  ls_result-value = lv_json.
  APPEND ls_result TO ct_result.

  " Error response (RESULT only):
  DATA: lv_error_json TYPE string,
        ls_error_result TYPE zmcp_param.
  lv_error_json = '{"status": "error", "data": {"error": "Required data type parameter missing"}}'.
  ls_error_result-name = 'RESULT'.
  ls_error_result-value = lv_error_json.
  APPEND ls_error_result TO ct_result.

  " Response with data (RESULT only):
  DATA: lt_config_data TYPE STANDARD TABLE OF string,
        lv_config_json TYPE string,
        ls_config_result TYPE zmcp_param.
  APPEND 'config_item_1' TO lt_config_data.
  APPEND 'config_item_2' TO lt_config_data.
  lv_config_json = '{"status": "success"'.
  lv_config_json = lv_config_json && ', "data": {"message": "Configuration data retrieved successfully"}'.
  lv_config_json = lv_config_json && '}'.
  ls_config_result-name = 'RESULT'.
  ls_config_result-value = lv_config_json.
  APPEND ls_config_result TO ct_result.

  " Response with additional raw metadata:
  DATA: lv_metadata_json TYPE string,
        ls_metadata_result TYPE zmcp_param.
  lv_metadata_json = '{"status": "success"'.
  lv_metadata_json = lv_metadata_json && ', "data": {"message": "Resource data retrieved successfully"}'.
  lv_metadata_json = lv_metadata_json && '}'.
  ls_metadata_result-name = 'RESULT'.
  ls_metadata_result-value = lv_metadata_json.
  APPEND ls_metadata_result TO ct_result.
  " Add raw results for enhanced metadata
  APPEND VALUE #( name = 'DATA_TYPE' value = lv_data_type ) TO ct_result.
  APPEND VALUE #( name = 'SOURCE_SYSTEM' value = sy-sysid ) TO ct_result.`
}

// ValidateReportStatement checks if the ABAP source code has a valid REPORT statement
// Returns validation status and any issues found
func ValidateReportStatement(sourceCode, programName string) (bool, []string) {
	var issues []string

	// Convert to uppercase for case-insensitive comparison
	upperSource := strings.ToUpper(sourceCode)

	// Look for any REPORT statement (relaxed validation)
	reportStartIndex := strings.Index(upperSource, "REPORT ")
	if reportStartIndex == -1 {
		issues = append(issues, "REPORT statement not found. Every ABAP program must start with a REPORT statement.")
		issues = append(issues, "Add a REPORT statement at the beginning of your program (after any comments):")
		issues = append(issues, "Example: REPORT YOUR_PROGRAM_NAME.")
		return false, issues
	}

	// Check if REPORT statement is before FORM statement
	formIndex := strings.Index(upperSource, "FORM ")
	if formIndex != -1 && reportStartIndex > formIndex {
		issues = append(issues, "REPORT statement must appear before any FORM statements")
		issues = append(issues, "Move the REPORT statement to the beginning of your program")
		return false, issues
	}

	return len(issues) == 0, issues
}

// ExtractReportName extracts the actual program name from the REPORT statement in ABAP source
func ExtractReportName(sourceCode string) (string, error) {
	lines := strings.Split(sourceCode, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		// Skip comments and empty lines
		if strings.HasPrefix(line, "*") || strings.HasPrefix(line, "\"") || line == "" {
			continue
		}
		// Look for REPORT statement
		if strings.HasPrefix(strings.ToUpper(line), "REPORT ") {
			// Extract program name (remove REPORT keyword and period)
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				programName := parts[1]
				// Remove trailing period if present
				programName = strings.TrimSuffix(programName, ".")
				return programName, nil
			}
		}
	}
	return "", fmt.Errorf("no REPORT statement found in source code")
}
