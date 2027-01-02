// SPDX-License-Identifier: Apache-2.0

package templates

// DynamicToolTemplate is the template specifically for dynamic tools (business operations)
const DynamicToolTemplate = `*&---------------------------------------------------------------------*
*& Report {{ .ProgramName }}
*&---------------------------------------------------------------------*
*& {{ .Description }}
*&
*& This is a {{ .Type }} created with the SAP Fever MCP RFC framework.
*&
*& CRITICAL: Follow ZBAPI compliance requirements:
*& - Use any valid ABAP subroutine name (not limited to 'EXECUTE')
*& - The FORM signature parameters below are MANDATORY (not the name)
*& - Use ztt_zmcp_params for parameters and results
*& - Use bapiret2_t for messages
*& - Return results via ct_result parameter (not et_result)
*&
*& MESSAGE TYPES for LLM Integration (use with manual message addition):
*& ✅ 'S' - Success messages (operations completed)
*& ❌ 'E' - Error messages (critical failures)
*& ⚠️ 'W' - Warning messages (important issues)
*& ℹ️ 'I' - Information messages (general status)
*& 🔧 'T' - Trace messages (detailed execution)
*& 📊 'D' - Data messages (structure dumps)
*& 📈 'P' - Progress messages (step indicators)
*&
*& MESSAGE HELPER USAGE:
*& " Manual message addition (no core classes)
*& DATA: ls_message TYPE bapiret2.
*& ls_message-type = 'S'.  " S=Success, E=Error, W=Warning, I=Info
*& ls_message-message = 'Your descriptive message here'.
*& APPEND ls_message TO ct_messages.
*&
*& JSON RESPONSE REQUIREMENTS (ZBAPI COMPLIANCE):
*& - FIRST ENTRY in ct_result MUST be named 'RESULT' with JSON string
*& - JSON structure: {"status": "success", "data": {...}}
*& - Build JSON manually using && concatenation (NO core classes)
*& - Escape quotes: REPLACE ALL OCCURRENCES OF '"' IN value WITH '\"'
*&
*& SAP SYSTEM EXPLORATION:
*& - Look up the relevant tables, programs, and function modules in your SAP system
*& - Check object structures and fields before you use them
*& - Test data access on a small sample and check the table content
*& - Read existing ABAP code for patterns and examples
*&
*& DEBUGGING:
*& - Critical messages (S/E/W) always visible regardless of debug mode
*& - Debug messages (I/T/D/P) only visible when debug mode enabled
*& - Use appropriate message types for effective LLM interaction
*&
*& NAMING CONVENTION:
*& - Dynamic Tools: {{ .ProgramName }} (must start with ZSF_DT_)
*& - Dynamic Resources: ZSF_DR_[name] (must start with ZSF_DR_)
*&---------------------------------------------------------------------*

REPORT {{ .ProgramName }}.

*&---------------------------------------------------------------------*
*& Form [subroutine_name] - ZBAPI Compliant Entry Point
*&---------------------------------------------------------------------*
*& Main execution form - The parameter signature below is MANDATORY
*& The subroutine name can be any valid ABAP name (e.g., EXECUTE, PROCESS, RUN)
*& Only the parameter types and order must match exactly for ZBAPI compliance
*&---------------------------------------------------------------------*
FORM EXECUTE USING it_params TYPE ztt_zmcp_params
             CHANGING ct_result TYPE ztt_zmcp_params
                      ct_messages TYPE bapiret2_t.

  " ===================================================================
  " INITIALIZATION SECTION
  " ===================================================================
  
  " Clear output parameters (CRITICAL: Always clear before processing)
  CLEAR: ct_result, ct_messages.
  REFRESH: ct_result, ct_messages.
  
  " Variable for messages (no core classes)
  DATA: ls_message TYPE bapiret2.

  " Log start message with tool identification  
  ls_message-type = 'I'.
  ls_message-message = '🚀 [{{ .Type | ToUpper }}]: {{ .ProgramName }} execution started'.
  APPEND ls_message TO ct_messages.

  " ===================================================================
  " IT_PARAMS STRUCTURE DOCUMENTATION
  " ===================================================================
  " IT_PARAMS (ztt_zmcp_params = table of zmcp_param) contains:
  "   - name  (string): Parameter name (case-insensitive matching)
  "   - value (string): Parameter value (always string, convert as needed)
  "
  " PARAMETER EXTRACTION PATTERN:
  " 1. Loop through it_params table
  " 2. Match parameter name (support both camelCase and UPPER_CASE)
  " 3. Convert value string to appropriate ABAP type
  " 4. Validate required parameters exist (return error if missing)
  " 5. Set default values for optional parameters
  "
  " COMMON TYPE CONVERSIONS:
  " - String: Direct assignment lv_string = wa_param-value
  " - Integer: lv_integer = wa_param-value
  " - Boolean: Check for 'true'/'X'/'1' (true) vs 'false'/' '/'0' (false)
  " - Date: Use conversion or date validation
  " - JSON: Parse wa_param-value as JSON string if complex data needed
  
  " Parameter extraction variables
  DATA: wa_param TYPE zmcp_param.
  
  " TODO: Add your parameter variables here
  " Example:
  " DATA: lv_input_param TYPE string,           " Required string parameter
  "       lv_numeric_param TYPE i,              " Optional numeric parameter  
  "       lv_flag_param TYPE char1,             " Boolean flag parameter
  "       lv_date_param TYPE sy-datum,          " Date parameter
  "       lv_optional_param TYPE string VALUE 'default'. " Optional with default

  " ===================================================================
  " PARAMETER EXTRACTION SECTION
  " ===================================================================
  
  " Log parameter processing
  CLEAR ls_message.
  ls_message-type = 'I'.
  DATA(lv_param_count) = |{ lines( it_params ) }|.
  ls_message-message = '📥 [{{ .Type | ToUpper }}]: Processing ' && lv_param_count && ' input parameters'.
  APPEND ls_message TO ct_messages.

  " Extract parameters from input table (it_params structure: name + value fields)
  LOOP AT it_params INTO wa_param.
    " TODO: Add your parameter extraction logic here
    " IMPORTANT: wa_param has two fields:
    "   - wa_param-name: Parameter name (string, case-insensitive)
    "   - wa_param-value: Parameter value (always string, convert as needed)
    
    " Example parameter extraction with comprehensive type handling:
    " CASE wa_param-name.
    "   " String parameters (direct assignment)
    "   WHEN 'inputParam' OR 'INPUT_PARAM' OR 'input_param'.
    "     lv_input_param = wa_param-value.
    "     
    "   " Numeric parameters (with conversion)
    "   WHEN 'numericParam' OR 'NUMERIC_PARAM' OR 'numeric_param'.
    "     lv_numeric_param = wa_param-value.
    "     
    "   " Boolean parameters (multiple format support)
    "   WHEN 'flagParam' OR 'FLAG_PARAM' OR 'flag_param'.
    "     IF wa_param-value EQ 'true' OR wa_param-value EQ 'X' OR wa_param-value EQ '1' OR wa_param-value EQ 'yes'.
    "       lv_flag_param = 'X'.
    "     ELSE.
    "       lv_flag_param = space.
    "     ENDIF.
    "     
    "   " Date parameters (with validation)
    "   WHEN 'dateParam' OR 'DATE_PARAM' OR 'date_param'.
    "     TRY.
    "       lv_date_param = wa_param-value.
    "     CATCH cx_sy_conversion_no_date_time.
    "       " Handle invalid date format
    "       CLEAR ls_message.
    "       ls_message-type = 'W'.
    "       ls_message-message = 'Invalid date format: ' && wa_param-value.
    "       APPEND ls_message TO ct_messages.
    "     ENDTRY.
    "     
    "   " JSON parameters (for complex data structures)
    "   WHEN 'jsonParam' OR 'JSON_PARAM' OR 'json_param'.
    "     " Store JSON string for later parsing or direct use
    "     lv_json_param = wa_param-value.
    "     
    "   " Unknown parameters (log warning but continue)
    "   WHEN OTHERS.
    "     CLEAR ls_message.
    "     ls_message-type = 'W'.
    "     ls_message-message = 'Unknown parameter ignored: ' && wa_param-name.
    "     APPEND ls_message TO ct_messages.
    " ENDCASE.
  ENDLOOP.

  " ===================================================================
  " VALIDATION SECTION
  " ===================================================================
  
  " TODO: Add parameter validation here
  " REQUIRED PARAMETER VALIDATION PATTERN:
  " Example:
  " IF lv_input_param IS INITIAL.
  "   " Create error JSON manually
  "   DATA: lv_error_json TYPE string,
  "         ls_error_result TYPE zmcp_param.
  "   lv_error_json = '{"status": "error", "data": {"error": "Required parameter inputParam is missing or empty"}}'.
  "   ls_error_result-name = 'RESULT'.
  "   ls_error_result-value = lv_error_json.
  "   APPEND ls_error_result TO ct_result.
  "   " Log error message
  "   CLEAR ls_message.
  "   ls_message-type = 'E'.
  "   ls_message-message = '❌ [{{ .Type | ToUpper }}]: Missing required parameter: inputParam'.
  "   APPEND ls_message TO ct_messages.
  "   RETURN.
  " ENDIF.
  "
  " PARAMETER VALUE VALIDATION PATTERN:
  " IF lv_numeric_param <= 0.
  "   " Create error JSON manually
  "   lv_error_json = '{"status": "error", "data": {"error": "Parameter numericParam must be positive (got: ' && |{ lv_numeric_param }| && ')"}}'.
  "   ls_error_result-name = 'RESULT'.
  "   ls_error_result-value = lv_error_json.
  "   APPEND ls_error_result TO ct_result.
  "   " Log error message
  "   CLEAR ls_message.
  "   ls_message-type = 'E'.
  "   ls_message-message = '❌ [{{ .Type | ToUpper }}]: Invalid parameter value: numericParam=' && |{ lv_numeric_param }|.
  "   APPEND ls_message TO ct_messages.
  "   RETURN.
  " ENDIF.
  "
  " PARAMETER COUNT VALIDATION:
  " DATA: lv_required_param_count TYPE i VALUE 2. " Adjust based on your needs
  " IF lines( it_params ) < lv_required_param_count.
  "   " Create error JSON manually
  "   lv_error_json = '{"status": "error", "data": {"error": "Insufficient parameters provided. Expected at least ' && |{ lv_required_param_count }| && ', got ' && |{ lines( it_params ) }| && '"}}'.
  "   ls_error_result-name = 'RESULT'.
  "   ls_error_result-value = lv_error_json.
  "   APPEND ls_error_result TO ct_result.
  "   RETURN.
  " ENDIF.

  " ===================================================================
  " MAIN PROCESSING SECTION
  " ===================================================================
  
  " Log main processing start
  CLEAR ls_message.
  ls_message-type = 'I'.
  ls_message-message = '⚙️ [{{ .Type | ToUpper }}]: Starting main processing logic'.
  APPEND ls_message TO ct_messages.

  " TODO: Implement your main business logic here
  " Use TRY-CATCH blocks for error handling
  TRY.
      " Your implementation goes here
      
      " Example of progress reporting:
      " " Log progress
      " CLEAR ls_message.
      " ls_message-type = 'P'.
      " ls_message-message = '📈 [{{ .Type | ToUpper }}]: Processing step 1 of 3'.
      " APPEND ls_message TO ct_messages.

      " Example of data reporting:
      " " Log data processing
      " CLEAR ls_message.
      " ls_message-type = 'D'.
      " ls_message-message = '📊 [{{ .Type | ToUpper }}]: Processed ' && |{ lv_record_count }| && ' records'.
      " APPEND ls_message TO ct_messages.

    CATCH cx_root INTO DATA(lx_error).
      " Handle exceptions with detailed error reporting
      DATA(lv_error_msg) = lx_error->get_text( ).
      " Create error JSON manually
      DATA: lv_error_json TYPE string,
            ls_error_result TYPE zmcp_param.
      lv_error_json = '{"status": "error", "data": {"error": "Exception: ' && lv_error_msg && '"}}'.
      ls_error_result-name = 'RESULT'.
      ls_error_result-value = lv_error_json.
      APPEND ls_error_result TO ct_result.
      
      " Log error message
      CLEAR ls_message.
      ls_message-type = 'E'.
      ls_message-message = '❌ [{{ .Type | ToUpper }}]: Exception caught: ' && lv_error_msg.
      APPEND ls_message TO ct_messages.
      RETURN.
  ENDTRY.

  " ===================================================================
  " RESPONSE GENERATION SECTION
  " ===================================================================
  
  " Build JSON response using simplified utility
  " TODO: Add your data to the table if you have results to return
  DATA: lt_result_data TYPE STANDARD TABLE OF string.
  " Example of adding data (uncomment and modify as needed):
  " APPEND 'result_value_1' TO lt_result_data.
  " APPEND 'result_value_2' TO lt_result_data.

  " Create standardized success response manually
  DATA: lv_success_json TYPE string,
        ls_success_result TYPE zmcp_param.
  
  " Build JSON response with status and data (ZBAPI requirement)
  lv_success_json = '{"status": "success"'.
  lv_success_json = lv_success_json && ', "data": {"message": "{{ .Type | Title }} {{ .ProgramName }} completed successfully"}'.
  
  " Add data if available
  IF lines( lt_result_data ) > 0.
    " Example: Add actual data if available (customize as needed)
    " DATA: lv_data_string TYPE string.
    " LOOP AT lt_result_data INTO DATA(lv_item).
    "   IF lv_data_string IS INITIAL.
    "     lv_data_string = lv_item.
    "   ELSE.
    "     lv_data_string = lv_data_string && ',' && lv_item.
    "   ENDIF.
    " ENDLOOP.
    " Escape quotes in data
    " REPLACE ALL OCCURRENCES OF '"' IN lv_data_string WITH '\"'.
    " Remove closing brace, add data field, then close
    " lv_success_json = lv_success_json && ', "items": "' && lv_data_string && '"'.
  ENDIF.
  
  lv_success_json = lv_success_json && '}'.
  
  " Add as RESULT entry (ZBAPI requirement)
  ls_success_result-name = 'RESULT'.
  ls_success_result-value = lv_success_json.
  APPEND ls_success_result TO ct_result.

  " Optional: Add additional raw results if needed for enhanced metadata
  " DATA: ls_additional_result TYPE zmcp_param.
  " ls_additional_result-name = 'RECORD_COUNT'.
  " ls_additional_result-value = |{ lines( lt_result_data ) }|.
  " APPEND ls_additional_result TO ct_result.
  " CLEAR ls_additional_result.
  " ls_additional_result-name = 'PROCESSING_TIME'.
  " ls_additional_result-value = lv_duration.
  " APPEND ls_additional_result TO ct_result.

  " Log completion
  CLEAR ls_message.
  ls_message-type = 'S'.
  ls_message-message = '✅ [{{ .Type | ToUpper }}]: {{ .ProgramName }} execution completed successfully'.
  APPEND ls_message TO ct_messages.

ENDFORM.

*&---------------------------------------------------------------------*
*& Additional Subroutines (Optional)
*&---------------------------------------------------------------------*
*& Add your helper subroutines here if needed
*& Remember to use consistent error handling and logging
*&---------------------------------------------------------------------*

" TODO: Add helper subroutines here
" Example:
" 
" FORM validate_input USING iv_input TYPE string
"                     CHANGING ev_valid TYPE char1
"                              et_messages TYPE bapiret2_t.
"   " Validation logic here
" ENDFORM.
"
" FORM process_data USING it_input TYPE some_table_type
"                   CHANGING et_output TYPE some_table_type
"                            et_messages TYPE bapiret2_t.
"   " Processing logic here
" ENDFORM.
`

// DynamicResourceTemplate is the template specifically for dynamic resources (data providers)
const DynamicResourceTemplate = `*&---------------------------------------------------------------------*
*& Report {{ .ProgramName }}
*&---------------------------------------------------------------------*
*& {{ .Description }}
*&
*& This is a {{ .Type }} created with the SAP Fever MCP RFC framework.
*& Resources provide data, configuration, or content to MCP clients.
*&
*& CRITICAL: Follow ZBAPI compliance requirements:
*& - Use any valid ABAP subroutine name (not limited to 'EXECUTE')
*& - The FORM signature parameters below are MANDATORY (not the name)
*& - Use ztt_zmcp_params for parameters and results
*& - Use bapiret2_t for messages
*& - Return results via ct_result parameter (not et_result)
*&
*& MESSAGE TYPES for LLM Integration (use with manual message addition):
*& ✅ 'S' - Success messages (data retrieved)
*& ❌ 'E' - Error messages (data unavailable)
*& ⚠️ 'W' - Warning messages (partial data)
*& ℹ️ 'I' - Information messages (general status)
*& 🔧 'T' - Trace messages (detailed retrieval)
*& 📊 'D' - Data messages (content structure)
*& 📈 'P' - Progress messages (loading indicators)
*&
*& MESSAGE HELPER USAGE:
*& " Manual message addition (no core classes)
*& DATA: ls_message TYPE bapiret2.
*& ls_message-type = 'S'.  " S=Success, E=Error, W=Warning, I=Info
*& ls_message-message = 'Configuration data retrieved successfully'.
*& APPEND ls_message TO ct_messages.
*&
*& JSON RESPONSE REQUIREMENTS (ZBAPI COMPLIANCE):
*& - FIRST ENTRY in ct_result MUST be named 'RESULT' with JSON string
*& - JSON structure: {"status": "success", "data": {...}}
*& - Build JSON manually using && concatenation (NO core classes)
*& - Escape quotes: REPLACE ALL OCCURRENCES OF '"' IN value WITH '\"'
*&
*& SAP SYSTEM EXPLORATION:
*& - Look up the relevant tables, programs, and function modules in your SAP system
*& - Check object structures and fields before you use them
*& - Test data access on a small sample and check the table content
*& - Read existing ABAP code for patterns and examples
*&
*& DEBUGGING:
*& - Critical messages (S/E/W) always visible regardless of debug mode
*& - Debug messages (I/T/D/P) only visible when debug mode enabled
*& - Use appropriate message types for effective LLM interaction
*&
*& NAMING CONVENTION:
*& - Dynamic Resources: {{ .ProgramName }} (must start with ZSF_DR_)
*& - Examples: ZSF_DR_CONFIG_DATA, ZSF_DR_HELP_CONTENT, ZSF_DR_SYSTEM_INFO
*&---------------------------------------------------------------------*

REPORT {{ .ProgramName }}.

*&---------------------------------------------------------------------*
*& Form [subroutine_name] - ZBAPI Compliant Entry Point
*&---------------------------------------------------------------------*
*& Main execution form - The parameter signature below is MANDATORY
*& The subroutine name can be any valid ABAP name (e.g., EXECUTE, PROCESS, RUN)
*& Only the parameter types and order must match exactly for ZBAPI compliance
*&---------------------------------------------------------------------*
FORM EXECUTE USING it_params TYPE ztt_zmcp_params
             CHANGING ct_result TYPE ztt_zmcp_params
                      ct_messages TYPE bapiret2_t.

  " ===================================================================
  " INITIALIZATION SECTION
  " ===================================================================
  
  " Clear output parameters (CRITICAL: Always clear before processing)
  CLEAR: ct_result, ct_messages.
  REFRESH: ct_result, ct_messages.
  
  " Variable for messages (no core classes)
  DATA: ls_message TYPE bapiret2.

  " Log start message with resource identification
  ls_message-type = 'I'.
  ls_message-message = '📄 [{{ .Type | ToUpper }}]: {{ .ProgramName }} data retrieval started'.
  APPEND ls_message TO ct_messages.

  " ===================================================================
  " IT_PARAMS STRUCTURE DOCUMENTATION
  " ===================================================================
  " IT_PARAMS (ztt_zmcp_params = table of zmcp_param) contains:
  "   - name  (string): Parameter name (case-insensitive matching)
  "   - value (string): Parameter value (always string, convert as needed)
  "
  " PARAMETER EXTRACTION PATTERN:
  " 1. Loop through it_params table
  " 2. Match parameter name (support both camelCase and UPPER_CASE)
  " 3. Convert value string to appropriate ABAP type
  " 4. Validate required parameters exist (return error if missing)
  " 5. Set default values for optional parameters
  "
  " COMMON TYPE CONVERSIONS:
  " - String: Direct assignment lv_string = wa_param-value
  " - Integer: lv_integer = wa_param-value
  " - Boolean: Check for 'true'/'X'/'1' (true) vs 'false'/' '/'0' (false)
  " - Date: Use conversion or date validation
  " - JSON: Parse wa_param-value as JSON string if complex data needed
  
  " Parameter extraction variables
  DATA: wa_param TYPE zmcp_param.
  
  " TODO: Add your parameter variables here
  " Example for resources:
  " DATA: lv_data_type TYPE string VALUE 'system',      " Resource type with default
  "       lv_format TYPE string VALUE 'json',           " Output format with default
  "       lv_filter TYPE string,                        " Optional filter parameter
  "       lv_max_records TYPE i VALUE 100,              " Limit with default
  "       lv_include_meta TYPE char1.                    " Boolean flag

  " ===================================================================
  " PARAMETER EXTRACTION SECTION
  " ===================================================================
  
  " Log parameter processing
  CLEAR ls_message.
  ls_message-type = 'I'.
  DATA(lv_param_count) = |{ lines( it_params ) }|.
  ls_message-message = '📥 [{{ .Type | ToUpper }}]: Processing ' && lv_param_count && ' input parameters'.
  APPEND ls_message TO ct_messages.

  " Extract parameters from input table (it_params structure: name + value fields)
  LOOP AT it_params INTO wa_param.
    " TODO: Add your parameter extraction logic here
    " IMPORTANT: wa_param has two fields:
    "   - wa_param-name: Parameter name (string, case-insensitive)
    "   - wa_param-value: Parameter value (always string, convert as needed)
    
    " Example parameter extraction for resource-specific needs:
    " CASE wa_param-name.
    "   " Data type parameter (string)
    "   WHEN 'dataType' OR 'DATA_TYPE' OR 'data_type'.
    "     lv_data_type = wa_param-value.
    "     
    "   " Output format parameter (string)
    "   WHEN 'format' OR 'FORMAT'.
    "     lv_format = wa_param-value.
    "     
    "   " Filter parameter (string, optional)
    "   WHEN 'filter' OR 'FILTER'.
    "     lv_filter = wa_param-value.
    "     
    "   " Maximum records parameter (numeric)
    "   WHEN 'maxRecords' OR 'MAX_RECORDS' OR 'max_records'.
    "     lv_max_records = wa_param-value.
    "     
    "   " Include metadata flag (boolean)
    "   WHEN 'includeMeta' OR 'INCLUDE_META' OR 'include_meta'.
    "     IF wa_param-value EQ 'true' OR wa_param-value EQ 'X' OR wa_param-value EQ '1' OR wa_param-value EQ 'yes'.
    "       lv_include_meta = 'X'.
    "     ELSE.
    "       lv_include_meta = space.
    "     ENDIF.
    "     
    "   " Date range parameters (with validation)
    "   WHEN 'fromDate' OR 'FROM_DATE' OR 'from_date'.
    "     TRY.
    "       lv_from_date = wa_param-value.
    "     CATCH cx_sy_conversion_no_date_time.
    "       CLEAR ls_message.
    "       ls_message-type = 'W'.
    "       ls_message-message = 'Invalid fromDate format: ' && wa_param-value.
    "       APPEND ls_message TO ct_messages.
    "     ENDTRY.
    "     
    "   " Unknown parameters (log but continue for resources)
    "   WHEN OTHERS.
    "     CLEAR ls_message.
    "     ls_message-type = 'I'.
    "     ls_message-message = 'Unknown parameter ignored: ' && wa_param-name.
    "     APPEND ls_message TO ct_messages.
    " ENDCASE.
  ENDLOOP.

  " ===================================================================
  " VALIDATION SECTION
  " ===================================================================
  
  " TODO: Add parameter validation here
  " REQUIRED PARAMETER VALIDATION PATTERN:
  " Example:
  " IF lv_data_type IS INITIAL.
  "   " Create error JSON manually
  "   DATA: lv_error_json TYPE string,
  "         ls_error_result TYPE zmcp_param.
  "   lv_error_json = '{"status": "error", "data": {"error": "Required parameter dataType is missing or empty"}}'.
  "   ls_error_result-name = 'RESULT'.
  "   ls_error_result-value = lv_error_json.
  "   APPEND ls_error_result TO ct_result.
  "   " Log error message
  "   CLEAR ls_message.
  "   ls_message-type = 'E'.
  "   ls_message-message = '❌ [{{ .Type | ToUpper }}]: Missing required parameter: dataType'.
  "   APPEND ls_message TO ct_messages.
  "   RETURN.
  " ENDIF.
  "
  " PARAMETER VALUE VALIDATION FOR RESOURCES:
  " " Validate format parameter
  " IF lv_format NE 'json' AND lv_format NE 'xml' AND lv_format NE 'csv'.
  "   " Create error JSON manually
  "   lv_error_json = '{"status": "error", "data": {"error": "Invalid format parameter: ' && lv_format && '. Supported: json, xml, csv"}}'.
  "   ls_error_result-name = 'RESULT'.
  "   ls_error_result-value = lv_error_json.
  "   APPEND ls_error_result TO ct_result.
  "   " Log error message
  "   CLEAR ls_message.
  "   ls_message-type = 'E'.
  "   ls_message-message = '❌ [{{ .Type | ToUpper }}]: Invalid format: ' && lv_format.
  "   APPEND ls_message TO ct_messages.
  "   RETURN.
  " ENDIF.
  "
  " " Validate numeric limits
  " IF lv_max_records <= 0 OR lv_max_records > 1000.
  "   " Create error JSON manually
  "   lv_error_json = '{"status": "error", "data": {"error": "Invalid maxRecords value: ' && |{ lv_max_records }| && '. Must be between 1 and 1000"}}'.
  "   ls_error_result-name = 'RESULT'.
  "   ls_error_result-value = lv_error_json.
  "   APPEND ls_error_result TO ct_result.
  "   RETURN.
  " ENDIF.

  " ===================================================================
  " MAIN DATA RETRIEVAL SECTION
  " ===================================================================
  
  " Log data retrieval start
  CLEAR ls_message.
  ls_message-type = 'I'.
  ls_message-message = '⚙️ [{{ .Type | ToUpper }}]: Starting data retrieval logic'.
  APPEND ls_message TO ct_messages.

  " TODO: Implement your data retrieval logic here
  " Use TRY-CATCH blocks for error handling
  TRY.
      " Your data retrieval implementation goes here
      " Examples:
      " - System configuration data
      " - Help content
      " - User information
      " - Application settings
      
      " Example of progress reporting:
      " " Log progress
      " CLEAR ls_message.
      " ls_message-type = 'P'.
      " ls_message-message = '📈 [{{ .Type | ToUpper }}]: Loading configuration data'.
      " APPEND ls_message TO ct_messages.

      " Example of data reporting:
      " " Log data retrieval
      " CLEAR ls_message.
      " ls_message-type = 'D'.
      " ls_message-message = '📊 [{{ .Type | ToUpper }}]: Retrieved ' && |{ lv_record_count }| && ' configuration entries'.
      " APPEND ls_message TO ct_messages.

    CATCH cx_root INTO DATA(lx_error).
      " Handle exceptions with detailed error reporting
      DATA(lv_error_msg) = lx_error->get_text( ).
      " Create error JSON manually
      DATA: lv_error_json TYPE string,
            ls_error_result TYPE zmcp_param.
      lv_error_json = '{"status": "error", "data": {"error": "Exception during data retrieval: ' && lv_error_msg && '"}}'.
      ls_error_result-name = 'RESULT'.
      ls_error_result-value = lv_error_json.
      APPEND ls_error_result TO ct_result.
      
      " Log error message
      CLEAR ls_message.
      ls_message-type = 'E'.
      ls_message-message = '❌ [{{ .Type | ToUpper }}]: Exception caught: ' && lv_error_msg.
      APPEND ls_message TO ct_messages.
      RETURN.
  ENDTRY.

  " ===================================================================
  " RESPONSE GENERATION SECTION
  " ===================================================================
  
  " Build JSON response using simplified utility
  " TODO: Add your data to the table if you have results to return
  DATA: lt_config_data TYPE STANDARD TABLE OF string.
  " Example of adding data (uncomment and modify as needed):
  " APPEND 'config_item_1' TO lt_config_data.
  " APPEND 'config_item_2' TO lt_config_data.

  " Create standardized success response manually
  DATA: lv_success_json TYPE string,
        ls_success_result TYPE zmcp_param.
  
  " Build JSON response with status and data (ZBAPI requirement)
  lv_success_json = '{"status": "success"'.
  lv_success_json = lv_success_json && ', "data": {"message": "{{ .Type | Title }} {{ .ProgramName }} data retrieved successfully"}'.
  
  " Add data if available
  IF lines( lt_config_data ) > 0.
    " Example: Add actual data if available (customize as needed)
    " DATA: lv_data_string TYPE string.
    " LOOP AT lt_config_data INTO DATA(lv_item).
    "   IF lv_data_string IS INITIAL.
    "     lv_data_string = lv_item.
    "   ELSE.
    "     lv_data_string = lv_data_string && ',' && lv_item.
    "   ENDIF.
    " ENDLOOP.
    " Escape quotes in data
    " REPLACE ALL OCCURRENCES OF '"' IN lv_data_string WITH '\"'.
    " Remove closing brace, add data field, then close
    " lv_success_json = lv_success_json && ', "config_items": "' && lv_data_string && '"'.
  ENDIF.
  
  lv_success_json = lv_success_json && '}'.
  
  " Add as RESULT entry (ZBAPI requirement)
  ls_success_result-name = 'RESULT'.
  ls_success_result-value = lv_success_json.
  APPEND ls_success_result TO ct_result.

  " Optional: Add additional raw results if needed for enhanced metadata
  " DATA: ls_additional_result TYPE zmcp_param.
  " ls_additional_result-name = 'DATA_TYPE'.
  " ls_additional_result-value = lv_data_type.
  " APPEND ls_additional_result TO ct_result.
  " CLEAR ls_additional_result.
  " ls_additional_result-name = 'RECORD_COUNT'.
  " ls_additional_result-value = |{ lines( lt_config_data ) }|.
  " APPEND ls_additional_result TO ct_result.

  " Log completion
  CLEAR ls_message.
  ls_message-type = 'S'.
  ls_message-message = '✅ [{{ .Type | ToUpper }}]: {{ .ProgramName }} data retrieval completed successfully'.
  APPEND ls_message TO ct_messages.

ENDFORM.

*&---------------------------------------------------------------------*
*& Additional Subroutines (Optional)
*&---------------------------------------------------------------------*
*& Add your helper subroutines here if needed
*& Remember to use consistent error handling and logging
*&---------------------------------------------------------------------*

" TODO: Add helper subroutines here
" Example:
" 
" FORM get_system_config USING iv_config_type TYPE string
"                        CHANGING et_config TYPE some_table_type
"                                 et_messages TYPE bapiret2_t.
"   " Configuration retrieval logic here
" ENDFORM.
"
" FORM format_data USING it_input TYPE some_table_type
"                        iv_format TYPE string
"                  CHANGING et_output TYPE some_table_type
"                           et_messages TYPE bapiret2_t.
"   " Data formatting logic here
" ENDFORM.
`

// TemplateData represents the data structure for template generation
type TemplateData struct {
	ProgramName string // e.g., "ZSF_DT_CSV_PARSER"
	Description string // e.g., "CSV file parser and converter"
	Type        string // "dynamic tool" or "dynamic resource"
}
