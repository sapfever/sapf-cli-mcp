CLASS zcl_sapfever_mcp_util DEFINITION
  PUBLIC
  FINAL
  CREATE PUBLIC .

  PUBLIC SECTION.

    " Standard SAPFEVER-MCP Message Types (for consistent messaging)
    " These message types follow SAP BAPIRET2 conventions with extensions
    TYPES: ty_debug_type TYPE char1.

    CONSTANTS:
      " === CRITICAL MESSAGES (Always visible regardless of debug mode) ===
      gc_error TYPE ty_debug_type VALUE 'E',     " Error - Critical failures requiring attention
      gc_warning TYPE ty_debug_type VALUE 'W',   " Warning - Important issues that should be noted
      gc_success TYPE ty_debug_type VALUE 'S',   " Success - Positive confirmations and status updates

      " === DEBUG MESSAGES (Only visible when debug mode enabled) ===
      gc_info TYPE ty_debug_type VALUE 'I',      " Information - General status and flow information
      gc_trace TYPE ty_debug_type VALUE 'T',     " Trace - Detailed execution tracing
      gc_data TYPE ty_debug_type VALUE 'D',      " Data - Data structure dumps and detailed content
      gc_progress TYPE ty_debug_type VALUE 'P'.  " Progress - Step-by-step progress indicators


    CLASS-METHODS:
      " ========= PUBLIC API (for dynamic tools) =========
      " These methods are available for all dynamic tools to use

      " Message handling utility (from ZCL_MCP_PROCESSOR)
      add_message
        IMPORTING iv_message TYPE string
                  iv_type TYPE ty_debug_type DEFAULT gc_info
        CHANGING et_messages TYPE bapiret2_t,

      " JSON response building (from ZCL_MCP_JSON_UTIL)
      create_response
        IMPORTING iv_success TYPE abap_bool DEFAULT abap_true
                  iv_message TYPE string OPTIONAL
                  iv_error TYPE string OPTIONAL
                  it_data TYPE STANDARD TABLE OPTIONAL
                  iv_data_json TYPE string OPTIONAL  " Accept raw JSON string
        CHANGING et_result TYPE ztt_zmcp_params,

      " JSON string escaping (from ZCL_MCP_JSON_UTIL)
      escape_json
        IMPORTING iv_input TYPE string
        RETURNING VALUE(rv_output) TYPE string.

    METHODS:
      " ========= ZBAPI INTEGRATION (instance methods for clean ZBAPI calls) =========
      " These methods use instance approach for cleaner ZBAPI integration

      " System information utility (ZBAPI-compatible)
      get_system_info
        IMPORTING it_params TYPE ztt_zmcp_params
        EXPORTING et_messages TYPE bapiret2_t
                  et_result TYPE ztt_zmcp_params,

      " ========= INTERNAL UTILITIES (for dynamic engine only) =========
      " NOT registered as CLI/MCP tools - used only by dynamic tools creation
      " These methods break the circular dependency by being embedded utilities

      " Internal program validation (ZBAPI-compatible)
      internal_validate_program
        IMPORTING it_params TYPE ztt_zmcp_params
        EXPORTING et_messages TYPE bapiret2_t
                  et_result TYPE ztt_zmcp_params,

      " Internal program creation (ZBAPI-compatible)
      internal_create_program
        IMPORTING it_params TYPE ztt_zmcp_params
        EXPORTING et_messages TYPE bapiret2_t
                  et_result TYPE ztt_zmcp_params,

      " Internal program update (ZBAPI-compatible)
      internal_update_program
        IMPORTING it_params TYPE ztt_zmcp_params
        EXPORTING et_messages TYPE bapiret2_t
                  et_result TYPE ztt_zmcp_params.

ENDCLASS.

CLASS zcl_sapfever_mcp_util IMPLEMENTATION.

  METHOD add_message.
    " Enhanced message handling with emoji support for LLM-friendly output
    " This method provides consistent message formatting across all tools

    DATA: ls_message TYPE bapiret2.

    " Map our debug types to SAP message types
    CASE iv_type.
      WHEN gc_error.
        ls_message-type = 'E'.
        ls_message-message = |❌ ERROR: { iv_message }|.
      WHEN gc_warning.
        ls_message-type = 'W'.
        ls_message-message = |⚠️ WARNING: { iv_message }|.
      WHEN gc_success.
        ls_message-type = 'S'.
        ls_message-message = |✅ SUCCESS: { iv_message }|.
      WHEN gc_info.
        ls_message-type = 'I'.
        ls_message-message = |ℹ️ INFO: { iv_message }|.
      WHEN gc_trace.
        ls_message-type = 'I'.
        ls_message-message = |🔧 TRACE: { iv_message }|.
      WHEN gc_data.
        ls_message-type = 'I'.
        ls_message-message = |📊 DATA: { iv_message }|.
      WHEN gc_progress.
        ls_message-type = 'I'.
        ls_message-message = |📈 PROGRESS: { iv_message }|.
      WHEN OTHERS.
        ls_message-type = 'I'.
        ls_message-message = |📝 { iv_type }: { iv_message }|.
    ENDCASE.

    " Add standard SAP message fields
    ls_message-id = 'ZSF'.  " Custom message class
    ls_message-number = '001'.

    APPEND ls_message TO et_messages.

  ENDMETHOD.

  METHOD create_response.
    " ZBAPI-Safe simplified JSON response builder
    " This is the ONLY method needed for dynamic tools - returns et_result directly

    " Clear output parameter
    CLEAR et_result.
    REFRESH et_result.

    TRY.
        DATA: lv_json TYPE string.

        " Start simple structure
        IF iv_success = abap_true.
          lv_json = '{"success":true'.
        ELSE.
          lv_json = '{"success":false'.
        ENDIF.

        " Add message if provided
        IF iv_message IS NOT INITIAL.
          DATA(lv_escaped_message) = escape_json( iv_message ).
          lv_json = lv_json && ',"message":"' && lv_escaped_message && '"'.
        ENDIF.

        " Add error if provided
        IF iv_error IS NOT INITIAL.
          DATA(lv_escaped_error) = escape_json( iv_error ).
          lv_json = lv_json && ',"error":"' && lv_escaped_error && '"'.
        ENDIF.

        " Add data - either table or raw JSON string
        IF it_data IS NOT INITIAL.
          " Serialize table data using SAP's JSON serializer
          DATA: lv_data_json TYPE string.
          /ui2/cl_json=>serialize(
            EXPORTING data = it_data
            RECEIVING r_json = lv_data_json
          ).
          lv_json = lv_json && ',"data":' && lv_data_json.
        ELSEIF iv_data_json IS NOT INITIAL.
          " Use provided JSON string directly
          lv_json = lv_json && ',"data":' && iv_data_json.
        ELSE.
          " No data provided
          lv_json = lv_json && ',"data":null'.
        ENDIF.

        " Close JSON
        lv_json = lv_json && '}'.

        " Add main RESULT entry to et_result
        APPEND VALUE #( name = 'RESULT' value = lv_json ) TO et_result.

      CATCH cx_root INTO DATA(lx_error).
        " Fallback to simple error response if serialization fails
        DATA(lv_error_msg) = 'JSON serialization failed: ' && lx_error->get_text( ).
        DATA(lv_fallback_json) = '{"success":false,"error":"' && lv_error_msg && '"}'.
        APPEND VALUE #( name = 'RESULT' value = lv_fallback_json ) TO et_result.
    ENDTRY.

  ENDMETHOD.

  METHOD escape_json.
    " JSON string escaping utility - handles all special characters
    " Essential for safe JSON generation in dynamic tools

    rv_output = iv_input.

    " Escape special JSON characters in correct order
    REPLACE ALL OCCURRENCES OF '\' IN rv_output WITH '\\'.  " Must be first
    REPLACE ALL OCCURRENCES OF '"' IN rv_output WITH '\"'.
    REPLACE ALL OCCURRENCES OF cl_abap_char_utilities=>cr_lf IN rv_output WITH '\n'.
    REPLACE ALL OCCURRENCES OF cl_abap_char_utilities=>horizontal_tab IN rv_output WITH '\t'.
    REPLACE ALL OCCURRENCES OF cl_abap_char_utilities=>backspace IN rv_output WITH '\b'.
    REPLACE ALL OCCURRENCES OF cl_abap_char_utilities=>form_feed IN rv_output WITH '\f'.

  ENDMETHOD.

  METHOD internal_validate_program.
    " Internal program validation utility - ZBAPI-compatible
    " Used only by dynamic tools creation process to avoid circular dependencies

    " Clear outputs
    CLEAR: et_messages, et_result.
    REFRESH: et_messages, et_result.

    " Extract parameters from ZBAPI format
    DATA: lv_source_code TYPE string,
          lv_object_name TYPE string,
          lv_object_type TYPE string.

    LOOP AT it_params INTO DATA(ls_param).
      CASE ls_param-name.
        WHEN 'sourceCode'.
          lv_source_code = ls_param-value.
        WHEN 'objectName'.
          lv_object_name = ls_param-value.
        WHEN 'objectType'.
          lv_object_type = ls_param-value.
      ENDCASE.
    ENDLOOP.

    " Set defaults
    IF lv_object_type IS INITIAL.
      lv_object_type = 'PROG'.
    ENDIF.
    IF lv_object_name IS INITIAL.
      lv_object_name = 'ZTEMP_VALIDATION'.
    ENDIF.

    " Add detailed trace messages for debugging
    add_message(
      EXPORTING iv_message = |=== INTERNAL_VALIDATE_PROGRAM START ===|
                iv_type = gc_info
      CHANGING et_messages = et_messages
    ).

    add_message(
      EXPORTING iv_message = |VALIDATE_INPUT: ObjectName='{ lv_object_name }', ObjectType='{ lv_object_type }', SourceLength={ strlen( lv_source_code ) }|
                iv_type = gc_info
      CHANGING et_messages = et_messages
    ).

    " Show first 200 chars of source code for debugging
    DATA: lv_source_preview TYPE string.
    IF strlen( lv_source_code ) > 200.
      lv_source_preview = lv_source_code(200) && '...'.
    ELSE.
      lv_source_preview = lv_source_code.
    ENDIF.

    add_message(
      EXPORTING iv_message = |VALIDATE_SOURCE_PREVIEW: { lv_source_preview }|
                iv_type = gc_info
      CHANGING et_messages = et_messages
    ).

    TRY.
        " Basic syntax validation - check for required ABAP elements
        DATA: lv_error_found TYPE abap_bool,
              lv_error_message TYPE string,
              lv_success TYPE abap_bool.

        add_message(
          EXPORTING iv_message = |VALIDATE_PHASE1: Starting basic syntax checks|
                    iv_type = gc_info
          CHANGING et_messages = et_messages
        ).

        " Check for REPORT statement (required for programs)
        IF lv_object_type = 'PROG'.
          add_message(
            EXPORTING iv_message = |VALIDATE_REPORT_CHECK: Checking for REPORT statement in PROG type|
                      iv_type = gc_info
            CHANGING et_messages = et_messages
          ).

          IF lv_source_code NS 'REPORT'.
            lv_error_found = abap_true.
            lv_error_message = 'Missing REPORT statement - ABAP programs must start with REPORT <program_name>.'.
            add_message(
              EXPORTING iv_message = |VALIDATE_ERROR: { lv_error_message }|
                        iv_type = gc_error
              CHANGING et_messages = et_messages
            ).
          ELSE.
            add_message(
              EXPORTING iv_message = |VALIDATE_REPORT_OK: REPORT statement found|
                        iv_type = gc_info
              CHANGING et_messages = et_messages
            ).
          ENDIF.
        ENDIF.

        " Check for basic ABAP syntax elements
        add_message(
          EXPORTING iv_message = |VALIDATE_PHASE2: Checking for executable code elements|
                    iv_type = gc_info
          CHANGING et_messages = et_messages
        ).

        IF lv_source_code NS 'FORM' AND lv_source_code NS 'METHOD' AND lv_source_code NS 'CLASS'.
          " Warning: no executable code found
          add_message(
            EXPORTING iv_message = 'VALIDATE_WARNING: No FORM, METHOD, or CLASS found - program may be incomplete'
                      iv_type = gc_warning
            CHANGING et_messages = et_messages
          ).
        ELSE.
          add_message(
            EXPORTING iv_message = |VALIDATE_CODE_OK: Found executable code elements|
                      iv_type = gc_info
            CHANGING et_messages = et_messages
          ).
        ENDIF.

        " Check for ZBAPI compliance if FORM is present
        IF lv_source_code CS 'FORM'.
          add_message(
            EXPORTING iv_message = |VALIDATE_PHASE3: Checking ZBAPI compliance for FORM|
                      iv_type = gc_info
            CHANGING et_messages = et_messages
          ).

          IF lv_source_code NS 'USING it_params TYPE ztt_zmcp_params'.
            lv_error_found = abap_true.
            lv_error_message = 'FORM signature not ZBAPI compliant - must use: USING it_params TYPE ztt_zmcp_params CHANGING et_result TYPE ztt_zmcp_params et_messages TYPE bapiret2_t'.
            add_message(
              EXPORTING iv_message = |VALIDATE_ERROR: { lv_error_message }|
                        iv_type = gc_error
              CHANGING et_messages = et_messages
            ).
          ELSE.
            add_message(
              EXPORTING iv_message = |VALIDATE_ZBAPI_OK: FORM signature is ZBAPI compliant|
                        iv_type = gc_info
              CHANGING et_messages = et_messages
            ).
          ENDIF.
        ELSE.
          add_message(
            EXPORTING iv_message = |VALIDATE_NO_FORM: No FORM found, skipping ZBAPI compliance check|
                      iv_type = gc_info
            CHANGING et_messages = et_messages
          ).
        ENDIF.

        " CRITICAL: Add real ABAP syntax validation using GENERATE REPORT
        add_message(
          EXPORTING iv_message = |VALIDATE_PHASE4: Starting real ABAP syntax validation with GENERATE REPORT|
                    iv_type = gc_info
          CHANGING et_messages = et_messages
        ).

        " Create temporary program for syntax validation
        DATA: lv_temp_prog TYPE progname,
              lt_temp_source TYPE string_table,
              lv_gen_error_message TYPE string,
              lv_gen_error_include TYPE string,
              lv_gen_error_line TYPE i,
              lv_gen_error_word TYPE string,
              lv_gen_error_offset TYPE i.

        " Create unique temporary program name
        lv_temp_prog = |ZTEMP_VAL_{ sy-uzeit }|.

        add_message(
          EXPORTING iv_message = |VALIDATE_SYNTAX: Creating temporary program { lv_temp_prog } for syntax validation|
                    iv_type = gc_info
          CHANGING et_messages = et_messages
        ).

        " Split source code into lines
        SPLIT lv_source_code AT cl_abap_char_utilities=>cr_lf INTO TABLE lt_temp_source.
        IF lines( lt_temp_source ) = 1.
          SPLIT lv_source_code AT cl_abap_char_utilities=>newline INTO TABLE lt_temp_source.
          IF lines( lt_temp_source ) = 1.
            SPLIT lv_source_code AT cl_abap_char_utilities=>cr_lf(1) INTO TABLE lt_temp_source.
          ENDIF.
        ENDIF.

        add_message(
          EXPORTING iv_message = |VALIDATE_LINES: Split source into { lines( lt_temp_source ) } lines|
                    iv_type = gc_info
          CHANGING et_messages = et_messages
        ).

        " Try to create and validate temporary program
        INSERT REPORT lv_temp_prog FROM lt_temp_source.
        IF sy-subrc = 0.
          add_message(
            EXPORTING iv_message = |VALIDATE_INSERT_OK: Temporary program inserted successfully|
                      iv_type = gc_info
            CHANGING et_messages = et_messages
          ).

          " Now validate with GENERATE REPORT
          GENERATE REPORT lv_temp_prog
              MESSAGE lv_gen_error_message
              INCLUDE lv_gen_error_include
              LINE lv_gen_error_line
              WORD lv_gen_error_word
              OFFSET lv_gen_error_offset.

          CASE sy-subrc.
            WHEN 0.
              add_message(
                EXPORTING iv_message = |VALIDATE_SYNTAX_OK: GENERATE REPORT successful - no syntax errors found|
                          iv_type = gc_success
                CHANGING et_messages = et_messages
              ).

            WHEN 4.
              " Syntax error detected!
              lv_error_found = abap_true.
              lv_error_message = |Syntax error detected by GENERATE REPORT: { lv_gen_error_message }|.

              add_message(
                EXPORTING iv_message = |VALIDATE_SYNTAX_ERROR: { lv_error_message }|
                          iv_type = gc_error
                CHANGING et_messages = et_messages
              ).

              IF lv_gen_error_line > 0.
                add_message(
                  EXPORTING iv_message = |VALIDATE_ERROR_LINE: Error at line { lv_gen_error_line }|
                            iv_type = gc_error
                  CHANGING et_messages = et_messages
                ).
              ENDIF.

              IF lv_gen_error_word IS NOT INITIAL.
                add_message(
                  EXPORTING iv_message = |VALIDATE_ERROR_WORD: Error word '{ lv_gen_error_word }' at position { lv_gen_error_offset }|
                            iv_type = gc_error
                  CHANGING et_messages = et_messages
                ).
              ENDIF.

            WHEN OTHERS.
              add_message(
                EXPORTING iv_message = |VALIDATE_SYNTAX_OTHER: GENERATE REPORT returned sy-subrc={ sy-subrc }|
                          iv_type = gc_warning
                CHANGING et_messages = et_messages
              ).
          ENDCASE.

          " Clean up temporary program
          DELETE REPORT lv_temp_prog.
          add_message(
            EXPORTING iv_message = |VALIDATE_CLEANUP: Temporary program { lv_temp_prog } deleted|
                      iv_type = gc_info
            CHANGING et_messages = et_messages
          ).

        ELSE.
          add_message(
            EXPORTING iv_message = |VALIDATE_INSERT_FAILED: Could not insert temporary program (sy-subrc={ sy-subrc })|
                      iv_type = gc_warning
            CHANGING et_messages = et_messages
          ).
        ENDIF.

        " Set result based on validation
        add_message(
          EXPORTING iv_message = |VALIDATE_RESULT_EVAL: ErrorFound={ lv_error_found }, starting result evaluation|
                    iv_type = gc_info
          CHANGING et_messages = et_messages
        ).

        IF lv_error_found = abap_false.
          lv_success = abap_true.
          add_message(
            EXPORTING iv_message = |VALIDATE_SUCCESS: ABAP syntax validation passed for { lv_object_name }|
                      iv_type = gc_success
            CHANGING et_messages = et_messages
          ).
        ELSE.
          lv_success = abap_false.
          add_message(
            EXPORTING iv_message = |VALIDATE_FAILED: ABAP syntax validation failed - see detailed error messages above|
                      iv_type = gc_error
            CHANGING et_messages = et_messages
          ).
        ENDIF.

        " Build result JSON without duplicate success field (ZBAPI status handles success/failure)
        DATA: lv_json TYPE string.
        IF lv_success = abap_true.
          " Success case: return business data only
          lv_json = '{"message":"ABAP syntax validation passed"'.
          lv_json = lv_json && ',"object_type":"' && lv_object_type && '"'.
          lv_json = lv_json && ',"object_name":"' && lv_object_name && '"'.
          lv_json = lv_json && ',"zbapi_compliant":true'.
          lv_json = lv_json && ',"line_count":' && |{ lines( lt_temp_source ) }|.
          lv_json = lv_json && '}'.

          add_message(
            EXPORTING iv_message = |VALIDATE_RESULT_SUCCESS: Built success JSON result|
                      iv_type = gc_info
            CHANGING et_messages = et_messages
          ).

          " Return result in ZBAPI format
          APPEND VALUE #( name = 'RESULT' value = lv_json ) TO et_result.
        ELSE.
          " Error case: add error message and return error JSON (no exception)
          add_message(
            EXPORTING iv_message = |VALIDATE_RESULT_ERROR: Building error JSON result|
                      iv_type = gc_info
            CHANGING et_messages = et_messages
          ).

          " Return error JSON structure
          lv_json = '{"error":"' && escape_json( lv_error_message ) && '"'.
          lv_json = lv_json && ',"object_type":"' && lv_object_type && '"'.
          lv_json = lv_json && ',"object_name":"' && lv_object_name && '"'.
          lv_json = lv_json && ',"zbapi_compliant":false}'.

          APPEND VALUE #( name = 'RESULT' value = lv_json ) TO et_result.
        ENDIF.

        add_message(
          EXPORTING iv_message = |=== INTERNAL_VALIDATE_PROGRAM END: Success={ lv_success }, Messages={ lines( et_messages ) } ===|
                    iv_type = gc_info
          CHANGING et_messages = et_messages
        ).

      CATCH cx_root INTO DATA(lx_error).
        " Handle exception with error message (no re-raise)
        DATA(lv_exception_msg) = 'Validation failed with exception: ' && lx_error->get_text( ).
        add_message(
          EXPORTING iv_message = lv_exception_msg
                    iv_type = gc_error
          CHANGING et_messages = et_messages
        ).

        " Return error JSON structure for exception cases
        DATA: lv_error_json TYPE string.
        lv_error_json = '{"error":"' && escape_json( lv_exception_msg ) && '"'.
        lv_error_json = lv_error_json && ',"object_type":"' && lv_object_type && '"'.
        lv_error_json = lv_error_json && ',"object_name":"' && lv_object_name && '"}'.

        APPEND VALUE #( name = 'RESULT' value = lv_error_json ) TO et_result.
    ENDTRY.

  ENDMETHOD.

  METHOD internal_create_program.
    " Internal program creation utility with real SAP deployment and enhanced error capture
    " ZBAPI-compatible interface - Used only by dynamic tools creation process

    " Clear outputs
    CLEAR: et_messages, et_result.
    REFRESH: et_messages, et_result.

    " Extract parameters from ZBAPI format
    DATA: lv_object_name TYPE string,
          lv_object_type TYPE string,
          lv_source_code TYPE string,
          lv_dev_class TYPE string.

    LOOP AT it_params INTO DATA(ls_param).
      CASE ls_param-name.
        WHEN 'objectName'.
          lv_object_name = ls_param-value.
        WHEN 'objectType'.
          lv_object_type = ls_param-value.
        WHEN 'sourceCode'.
          lv_source_code = ls_param-value.
        WHEN 'devClass' OR 'devclass'.
          lv_dev_class = ls_param-value.
      ENDCASE.
    ENDLOOP.

    " Set defaults
    IF lv_dev_class IS INITIAL.
      lv_dev_class = '$TMP'.
    ENDIF.
    IF lv_object_type IS INITIAL.
      lv_object_type = 'PROG'.
    ENDIF.

    " Add trace message
    add_message(
      EXPORTING iv_message = |Internal deployment started: { lv_object_name } ({ lv_object_type })|
                iv_type = gc_trace
      CHANGING et_messages = et_messages
    ).

    TRY.
        " Variables for real SAP deployment
        DATA: lv_prog_name TYPE progname,
              lt_source_lines TYPE string_table,
              lv_error_found TYPE abap_bool,
              lv_error_message TYPE string.

        " Enhanced error capture variables for GENERATE REPORT
        DATA: lv_gen_error_message TYPE string,
              lv_gen_error_include TYPE string,
              lv_gen_error_line TYPE i,
              lv_gen_error_word TYPE string,
              lv_gen_error_offset TYPE i.

        " Basic validation
        IF lv_object_name IS INITIAL.
          lv_error_found = abap_true.
          lv_error_message = 'Object name is required for deployment'.
        ELSEIF lv_source_code IS INITIAL.
          lv_error_found = abap_true.
          lv_error_message = 'Source code is required for deployment'.
        ENDIF.

        " Check object naming conventions
        IF lv_object_type = 'PROG' AND lv_object_name(4) <> 'ZSF_'.
          add_message(
            EXPORTING iv_message = |Object name { lv_object_name } should start with ZSF_ for dynamic tools|
                      iv_type = gc_warning
            CHANGING et_messages = et_messages
          ).
        ENDIF.

        " Proceed with real deployment if validation passed
        IF lv_error_found = abap_false.
          " Real SAP deployment for programs
          IF lv_object_type = 'PROG' OR lv_object_type = 'REPORT'.
            lv_prog_name = lv_object_name.

            " Split source code into lines - handle different line ending formats
            " First try CRLF (Windows), then LF (Unix), then CR (old Mac)
            SPLIT lv_source_code AT cl_abap_char_utilities=>cr_lf INTO TABLE lt_source_lines.
            IF lines( lt_source_lines ) = 1.
              " No CRLF found, try LF only (Unix/Linux)
              SPLIT lv_source_code AT cl_abap_char_utilities=>newline INTO TABLE lt_source_lines.
              IF lines( lt_source_lines ) = 1.
                " No LF found, try CR only (old Mac)
                SPLIT lv_source_code AT cl_abap_char_utilities=>cr_lf(1) INTO TABLE lt_source_lines.
              ENDIF.
            ENDIF.

            add_message(
              EXPORTING iv_message = |Deploying program { lv_prog_name } with { lines( lt_source_lines ) } lines|
                        iv_type = gc_info
              CHANGING et_messages = et_messages
            ).

            " Create new program - fail if program already exists
            INSERT REPORT lv_prog_name FROM lt_source_lines.
            
            IF sy-subrc = 0.
              " Try to generate/activate with enhanced error capture
              GENERATE REPORT lv_prog_name
                  MESSAGE lv_gen_error_message
                  INCLUDE lv_gen_error_include
                  LINE lv_gen_error_line
                  WORD lv_gen_error_word
                  OFFSET lv_gen_error_offset.

              CASE sy-subrc.
                WHEN 0.
                  " Success
                  add_message(
                    EXPORTING iv_message = |Program { lv_prog_name } deployed and activated successfully|
                              iv_type = gc_success
                    CHANGING et_messages = et_messages
                  ).

                WHEN 4.
                  " Syntax error - detailed reporting
                  lv_error_found = abap_true.
                  add_message(
                    EXPORTING iv_message = |Syntax Error in program { lv_prog_name }|
                              iv_type = gc_error
                    CHANGING et_messages = et_messages
                  ).

                  IF lv_gen_error_message IS NOT INITIAL.
                    add_message(
                      EXPORTING iv_message = |Error Message: { lv_gen_error_message }|
                                iv_type = gc_error
                      CHANGING et_messages = et_messages
                    ).
                  ENDIF.

                  IF lv_gen_error_line > 0.
                    add_message(
                      EXPORTING iv_message = |Error Location: Line { lv_gen_error_line }|
                                iv_type = gc_error
                      CHANGING et_messages = et_messages
                    ).
                  ENDIF.

                  IF lv_gen_error_word IS NOT INITIAL.
                    add_message(
                      EXPORTING iv_message = |Error Word: '{ lv_gen_error_word }' at position { lv_gen_error_offset }|
                                iv_type = gc_error
                      CHANGING et_messages = et_messages
                    ).
                  ENDIF.

                  IF lv_gen_error_include IS NOT INITIAL.
                    add_message(
                      EXPORTING iv_message = |Error Include: { lv_gen_error_include }|
                                iv_type = gc_error
                      CHANGING et_messages = et_messages
                    ).
                  ENDIF.

                  lv_error_message = |Syntax error in { lv_prog_name }: { lv_gen_error_message }|.

                WHEN 8.
                  " Generation error
                  lv_error_found = abap_true.
                  lv_error_message = |Generation error in { lv_prog_name } (sy-subrc=8)|.
                  add_message(
                    EXPORTING iv_message = lv_error_message
                              iv_type = gc_error
                    CHANGING et_messages = et_messages
                  ).

                WHEN 16.
                  " Selection screen error
                  lv_error_found = abap_true.
                  lv_error_message = |Selection screen error in { lv_prog_name } (sy-subrc=16)|.
                  add_message(
                    EXPORTING iv_message = lv_error_message
                              iv_type = gc_error
                    CHANGING et_messages = et_messages
                  ).

                WHEN OTHERS.
                  " Unknown error
                  lv_error_found = abap_true.
                  lv_error_message = |Unknown activation error in { lv_prog_name } (sy-subrc={ sy-subrc })|.
                  add_message(
                    EXPORTING iv_message = lv_error_message
                              iv_type = gc_error
                    CHANGING et_messages = et_messages
                  ).
              ENDCASE.

            ELSE.
              " INSERT REPORT failed
              lv_error_found = abap_true.
              IF sy-subrc = 4.
                lv_error_message = |Program { lv_prog_name } already exists. Use update command instead.|.
              ELSE.
                lv_error_message = |Failed to create program { lv_prog_name } (sy-subrc={ sy-subrc })|.
              ENDIF.
              add_message(
                EXPORTING iv_message = lv_error_message
                          iv_type = gc_error
                CHANGING et_messages = et_messages
              ).
            ENDIF.

          ELSE.
            " Object type not supported yet
            lv_error_found = abap_true.
            lv_error_message = |Object type { lv_object_type } not supported for deployment|.
            add_message(
              EXPORTING iv_message = lv_error_message
                        iv_type = gc_error
              CHANGING et_messages = et_messages
            ).
          ENDIF.

        ELSE.
          " Basic validation failed
          add_message(
            EXPORTING iv_message = lv_error_message
                      iv_type = gc_error
            CHANGING et_messages = et_messages
          ).
        ENDIF.

        " Build result JSON without duplicate success field (ZBAPI status handles success/failure)
        DATA: lv_json TYPE string.
        IF lv_error_found = abap_false.
          " Success case: return business data only
          lv_json = '{"message":"Deployment completed successfully"'.
          lv_json = lv_json && ',"object_type":"' && lv_object_type && '"'.
          lv_json = lv_json && ',"object_name":"' && lv_object_name && '"'.
          lv_json = lv_json && ',"dev_class":"' && lv_dev_class && '"'.
          lv_json = lv_json && ',"activated":true}'.

          " Return result in ZBAPI format
          APPEND VALUE #( name = 'RESULT' value = lv_json ) TO et_result.
        ELSE.
          " Error case: add error message and return error JSON (no exception)
          add_message(
            EXPORTING iv_message = lv_error_message
                      iv_type = gc_error
            CHANGING et_messages = et_messages
          ).

          " Return error JSON structure
          lv_json = '{"error":"' && escape_json( lv_error_message ) && '"'.
          lv_json = lv_json && ',"object_type":"' && lv_object_type && '"'.
          lv_json = lv_json && ',"object_name":"' && lv_object_name && '"}'.

          APPEND VALUE #( name = 'RESULT' value = lv_json ) TO et_result.
        ENDIF.

      CATCH cx_root INTO DATA(lx_error).
        " Handle exception with error message (no re-raise)
        DATA(lv_exception_msg) = 'Deployment failed with exception: ' && lx_error->get_text( ).
        add_message(
          EXPORTING iv_message = lv_exception_msg
                    iv_type = gc_error
          CHANGING et_messages = et_messages
        ).

        " Return error JSON structure for exception cases
        DATA: lv_error_json TYPE string.
        lv_error_json = '{"error":"' && escape_json( lv_exception_msg ) && '"'.
        lv_error_json = lv_error_json && ',"object_type":"' && lv_object_type && '"'.
        lv_error_json = lv_error_json && ',"object_name":"' && lv_object_name && '"}'.

        APPEND VALUE #( name = 'RESULT' value = lv_error_json ) TO et_result.
    ENDTRY.

  ENDMETHOD.

  METHOD internal_update_program.
    " Internal program update utility - specifically for updating existing programs
    " ZBAPI-compatible interface - Used only by dynamic tools update process

    " Clear outputs
    CLEAR: et_messages, et_result.
    REFRESH: et_messages, et_result.

    " Extract parameters from ZBAPI format
    DATA: lv_object_name TYPE string,
          lv_object_type TYPE string,
          lv_source_code TYPE string,
          lv_dev_class TYPE string.
    
    " Method-level error tracking variables (shared across all scopes)
    DATA: lv_error_found TYPE abap_bool,
          lv_error_message TYPE string.

    LOOP AT it_params INTO DATA(ls_param).
      CASE ls_param-name.
        WHEN 'objectName'.
          lv_object_name = ls_param-value.
        WHEN 'objectType'.
          lv_object_type = ls_param-value.
        WHEN 'sourceCode'.
          lv_source_code = ls_param-value.
        WHEN 'devClass' OR 'devclass'.
          lv_dev_class = ls_param-value.
      ENDCASE.
    ENDLOOP.

    " Set defaults
    IF lv_dev_class IS INITIAL.
      lv_dev_class = '$TMP'.
    ENDIF.
    IF lv_object_type IS INITIAL.
      lv_object_type = 'PROG'.
    ENDIF.

    " Add detailed trace messages for debugging
    add_message(
      EXPORTING iv_message = |=== INTERNAL_UPDATE_PROGRAM START ===|
                iv_type = gc_info
      CHANGING et_messages = et_messages
    ).

    add_message(
      EXPORTING iv_message = |UPDATE_INPUT: ObjectName='{ lv_object_name }', ObjectType='{ lv_object_type }', SourceLength={ strlen( lv_source_code ) }|
                iv_type = gc_info
      CHANGING et_messages = et_messages
    ).

    " Show first 200 chars of source code for debugging
    DATA: lv_source_preview TYPE string.
    IF strlen( lv_source_code ) > 200.
      lv_source_preview = lv_source_code(200) && '...'.
    ELSE.
      lv_source_preview = lv_source_code.
    ENDIF.

    add_message(
      EXPORTING iv_message = |UPDATE_SOURCE_PREVIEW: { lv_source_preview }|
                iv_type = gc_info
      CHANGING et_messages = et_messages
    ).

    " Show last 200 chars to catch syntax errors at end
    DATA: lv_source_ending TYPE string,
          lv_len TYPE i,
          lv_offset TYPE i.
          
    lv_len = strlen( lv_source_code ).
    IF lv_len > 200.
      lv_offset = lv_len - 200.
      lv_source_ending = lv_source_code+lv_offset(200).
    ELSE.
      lv_source_ending = lv_source_code.
    ENDIF.

    add_message(
      EXPORTING iv_message = |UPDATE_SOURCE_ENDING: ...{ lv_source_ending }|
                iv_type = gc_info
      CHANGING et_messages = et_messages
    ).

    TRY.
        " Variables for real SAP program update
        DATA: lv_prog_name TYPE progname,
              lt_source_lines TYPE string_table.

        " Enhanced error capture variables for GENERATE REPORT
        DATA: lv_gen_error_message TYPE string,
              lv_gen_error_include TYPE string,
              lv_gen_error_line TYPE i,
              lv_gen_error_word TYPE string,
              lv_gen_error_offset TYPE i.

        " Basic validation
        IF lv_object_name IS INITIAL.
          lv_error_found = abap_true.
          lv_error_message = 'Object name is required for update'.
        ELSEIF lv_source_code IS INITIAL.
          lv_error_found = abap_true.
          lv_error_message = 'Source code is required for update'.
        ENDIF.

        " Proceed with update if validation passed
        IF lv_error_found = abap_false.
          " Program update logic
          IF lv_object_type = 'PROG' OR lv_object_type = 'REPORT'.
            lv_prog_name = lv_object_name.

            " Split source code into lines - handle different line ending formats
            SPLIT lv_source_code AT cl_abap_char_utilities=>cr_lf INTO TABLE lt_source_lines.
            IF lines( lt_source_lines ) = 1.
              " No CRLF found, try LF only (Unix/Linux)
              SPLIT lv_source_code AT cl_abap_char_utilities=>newline INTO TABLE lt_source_lines.
              IF lines( lt_source_lines ) = 1.
                " No LF found, try CR only (old Mac)
                SPLIT lv_source_code AT cl_abap_char_utilities=>cr_lf(1) INTO TABLE lt_source_lines.
              ENDIF.
            ENDIF.

            add_message(
              EXPORTING iv_message = |UPDATE_DEPLOY: Updating program { lv_prog_name } with { lines( lt_source_lines ) } lines|
                        iv_type = gc_info
              CHANGING et_messages = et_messages
            ).

            " For updates: First delete existing program, then insert new version
            " This ensures the update actually takes effect
            add_message(
              EXPORTING iv_message = |UPDATE_DELETE: Deleting existing program { lv_prog_name }|
                        iv_type = gc_info
              CHANGING et_messages = et_messages
            ).

            DELETE REPORT lv_prog_name.
            
            add_message(
              EXPORTING iv_message = |UPDATE_INSERT: Inserting updated program { lv_prog_name }|
                        iv_type = gc_info
              CHANGING et_messages = et_messages
            ).

            " Insert the updated program
            INSERT REPORT lv_prog_name FROM lt_source_lines.
            IF sy-subrc = 0.
              add_message(
                EXPORTING iv_message = |UPDATE_INSERT_OK: Program inserted successfully, starting GENERATE REPORT|
                          iv_type = gc_info
                CHANGING et_messages = et_messages
              ).

              " Try to generate/activate with enhanced error capture
              GENERATE REPORT lv_prog_name
                  MESSAGE lv_gen_error_message
                  INCLUDE lv_gen_error_include
                  LINE lv_gen_error_line
                  WORD lv_gen_error_word
                  OFFSET lv_gen_error_offset.

              " Store sy-subrc immediately before it gets overwritten
              DATA: lv_generate_subrc TYPE sy-subrc.
              lv_generate_subrc = sy-subrc.

              add_message(
                EXPORTING iv_message = |UPDATE_GENERATE: GENERATE REPORT completed with sy-subrc={ lv_generate_subrc }|
                          iv_type = gc_info
                CHANGING et_messages = et_messages
              ).

              CASE lv_generate_subrc.
                WHEN 0.
                  " Success
                  add_message(
                    EXPORTING iv_message = |UPDATE_SUCCESS: Program { lv_prog_name } updated and activated successfully|
                              iv_type = gc_success
                    CHANGING et_messages = et_messages
                  ).

                WHEN 4.
                  " Syntax error - detailed reporting
                  lv_error_found = abap_true.
                  add_message(
                    EXPORTING iv_message = |UPDATE_SYNTAX_ERROR: Syntax Error detected in updated program { lv_prog_name }, lv_error_found set to TRUE|
                              iv_type = gc_error
                    CHANGING et_messages = et_messages
                  ).

                  IF lv_gen_error_message IS NOT INITIAL.
                    add_message(
                      EXPORTING iv_message = |UPDATE_ERROR_MSG: { lv_gen_error_message }|
                                iv_type = gc_error
                      CHANGING et_messages = et_messages
                    ).
                  ENDIF.

                  IF lv_gen_error_line > 0.
                    add_message(
                      EXPORTING iv_message = |UPDATE_ERROR_LINE: Error at line { lv_gen_error_line }|
                                iv_type = gc_error
                      CHANGING et_messages = et_messages
                    ).
                  ENDIF.

                  IF lv_gen_error_word IS NOT INITIAL.
                    add_message(
                      EXPORTING iv_message = |UPDATE_ERROR_WORD: Error word '{ lv_gen_error_word }' at position { lv_gen_error_offset }|
                                iv_type = gc_error
                      CHANGING et_messages = et_messages
                    ).
                  ENDIF.

                  IF lv_gen_error_include IS NOT INITIAL.
                    add_message(
                      EXPORTING iv_message = |UPDATE_ERROR_INCLUDE: Error include { lv_gen_error_include }|
                                iv_type = gc_error
                      CHANGING et_messages = et_messages
                    ).
                  ENDIF.

                  lv_error_message = |Syntax error in { lv_prog_name }: { lv_gen_error_message }|.

                  " Remove the failed program
                  add_message(
                    EXPORTING iv_message = |UPDATE_CLEANUP_ERROR: Removing failed program { lv_prog_name } due to syntax error|
                              iv_type = gc_info
                    CHANGING et_messages = et_messages
                  ).
                  DELETE REPORT lv_prog_name.

                WHEN 8.
                  " Warning during generation - still successful
                  add_message(
                    EXPORTING iv_message = |Program { lv_prog_name } updated with warnings|
                              iv_type = gc_warning
                    CHANGING et_messages = et_messages
                  ).

                WHEN OTHERS.
                  " Other error
                  lv_error_found = abap_true.
                  add_message(
                    EXPORTING iv_message = |Unknown error during program update: { sy-subrc }|
                              iv_type = gc_error
                    CHANGING et_messages = et_messages
                  ).
              ENDCASE.

            ELSE.
              " Failed to insert program
              lv_error_found = abap_true.
              lv_error_message = |Failed to update program { lv_prog_name }. Return code: { sy-subrc }|.
              add_message(
                EXPORTING iv_message = lv_error_message
                          iv_type = gc_error
                CHANGING et_messages = et_messages
              ).
            ENDIF.
          ELSE.
            lv_error_found = abap_true.
            lv_error_message = |Unsupported object type for update: { lv_object_type }|.
          ENDIF.
        ENDIF.

        " Build response
        DATA: lv_success_json TYPE string,
              lv_error_json TYPE string.

        add_message(
          EXPORTING iv_message = |UPDATE_RESULT_EVAL: ErrorFound={ COND string( WHEN lv_error_found = abap_true THEN 'TRUE' ELSE 'FALSE' ) }, building response|
                    iv_type = gc_info
          CHANGING et_messages = et_messages
        ).

        IF lv_error_found = abap_false.
          " Success response
          add_message(
            EXPORTING iv_message = |UPDATE_RESULT_SUCCESS: Building success response|
                      iv_type = gc_info
            CHANGING et_messages = et_messages
          ).

          lv_success_json = '{"status":"success","message":"Program updated successfully",' &&
                           '"object_name":"' && lv_object_name && '"}'.
          APPEND VALUE #( name = 'RESULT' value = lv_success_json ) TO et_result.
        ELSE.
          " Error response
          IF lv_error_message IS INITIAL.
            lv_error_message = 'Unknown error during program update'.
          ENDIF.

          add_message(
            EXPORTING iv_message = |UPDATE_RESULT_ERROR: Building error response with message: { lv_error_message }|
                      iv_type = gc_info
            CHANGING et_messages = et_messages
          ).

          add_message(
            EXPORTING iv_message = |UPDATE_FINAL_ERROR: { lv_error_message }|
                      iv_type = gc_error
            CHANGING et_messages = et_messages
          ).

          lv_error_json = '{"status":"error","message":"' && escape_json( lv_error_message ) && '"'.
          lv_error_json = lv_error_json && ',"object_name":"' && lv_object_name && '"}'.

          APPEND VALUE #( name = 'RESULT' value = lv_error_json ) TO et_result.
        ENDIF.

        add_message(
          EXPORTING iv_message = |=== INTERNAL_UPDATE_PROGRAM END: ErrorFound={ lv_error_found }, Messages={ lines( et_messages ) } ===|
                    iv_type = gc_info
          CHANGING et_messages = et_messages
        ).

      CATCH cx_root INTO DATA(lx_error).
        " Handle any unexpected errors
        add_message(
          EXPORTING iv_message = |Unexpected error during program update: { lx_error->get_text( ) }|
                    iv_type = gc_error
          CHANGING et_messages = et_messages
        ).

        lv_error_json = '{"status":"error","message":"Unexpected error: ' && lx_error->get_text( ) && '"'.
        lv_error_json = lv_error_json && ',"object_name":"' && lv_object_name && '"}'.

        APPEND VALUE #( name = 'RESULT' value = lv_error_json ) TO et_result.
    ENDTRY.

  ENDMETHOD.

  METHOD get_system_info.
    " System information utility - ZBAPI-compatible
    " Provides comprehensive SAP system information for tools and debugging

    " Clear outputs
    CLEAR: et_messages, et_result.
    REFRESH: et_messages, et_result.

    " Add trace message
    add_message(
      EXPORTING iv_message = 'Collecting SAP system information'
                iv_type = gc_trace
      CHANGING et_messages = et_messages
    ).

    TRY.
        " Collect comprehensive system information
        DATA: lv_json TYPE string,
              lv_system_id TYPE string,
              lv_client TYPE string,
              lv_release TYPE string,
              lv_hostname TYPE string,
              lv_database TYPE string,
              lv_user TYPE string,
              lv_language TYPE string,
              lv_timezone TYPE string,
              lv_date TYPE string,
              lv_time TYPE string.

        " Get basic system info
        lv_system_id = sy-sysid.
        lv_client = sy-mandt.
        lv_release = sy-saprl.
        lv_hostname = sy-host.
        lv_database = sy-dbsys.
        lv_user = sy-uname.
        lv_language = sy-langu.
        lv_timezone = sy-zonlo.
        lv_date = |{ sy-datum DATE = USER }|.
        lv_time = |{ sy-uzeit TIME = USER }|.

        " Build comprehensive JSON response
        lv_json = '{"success":true,"data":{'.
        lv_json = lv_json && '"system_id":"' && lv_system_id && '"'.
        lv_json = lv_json && ',"client":"' && lv_client && '"'.
        lv_json = lv_json && ',"release":"' && lv_release && '"'.
        lv_json = lv_json && ',"hostname":"' && lv_hostname && '"'.
        lv_json = lv_json && ',"database":"' && lv_database && '"'.
        lv_json = lv_json && ',"current_user":"' && lv_user && '"'.
        lv_json = lv_json && ',"language":"' && lv_language && '"'.
        lv_json = lv_json && ',"timezone":"' && lv_timezone && '"'.
        lv_json = lv_json && ',"current_date":"' && lv_date && '"'.
        lv_json = lv_json && ',"current_time":"' && lv_time && '"'.
        lv_json = lv_json && ',"session_info":{'.
        lv_json = lv_json && '"transaction":"' && sy-tcode && '"'.
        lv_json = lv_json && ',"program":"' && sy-cprog && '"'.
        lv_json = lv_json && ',"screen":"' && |{ sy-dynnr }| && '"'.
        lv_json = lv_json && '}'.
        lv_json = lv_json && '}}'.

        " Add success message
        add_message(
          EXPORTING iv_message = |System info collected for { lv_system_id }-{ lv_client }|
                    iv_type = gc_success
          CHANGING et_messages = et_messages
        ).

        " Return result in ZBAPI format
        APPEND VALUE #( name = 'RESULT' value = lv_json ) TO et_result.

      CATCH cx_root INTO DATA(lx_error).
        DATA(lv_exception_msg) = 'System info collection failed: ' && lx_error->get_text( ).
        add_message(
          EXPORTING iv_message = lv_exception_msg
                    iv_type = gc_error
          CHANGING et_messages = et_messages
        ).
        lv_json = '{"success":false,"error":"' && escape_json( lv_exception_msg ) && '"}'.
        APPEND VALUE #( name = 'RESULT' value = lv_json ) TO et_result.
    ENDTRY.

  ENDMETHOD.

ENDCLASS.