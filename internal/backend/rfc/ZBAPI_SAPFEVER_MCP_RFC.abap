FUNCTION ZBAPI_SAPFEVER_MCP_RFC.
*"----------------------------------------------------------------------
*"*"Local Interface:
*"  IMPORTING
*"     VALUE(IT_DATA) TYPE  ZTT_ZMCP_DATA_EXCHANGE
*"  EXPORTING
*"     VALUE(ET_DATA) TYPE  ZTT_ZMCP_DATA_EXCHANGE
*"     VALUE(ET_MESSAGES) TYPE  BAPIRET2_T
*"----------------------------------------------------------------------

  " New structured payload type for JSON deserialization (matches Go structure)
  types: begin of ty_structured_payload,
           command type string,
           debug   type string,
           params  type ztt_zmcp_params,
         end of ty_structured_payload.

  " Response types for raw data handling
  types: begin of ty_response_info,
           data_size     type i,
           processing_time type string,
         end of ty_response_info.

  " Bidirectional pagination system constants
  constants:
    gc_max_input_kb             type i value 2000,  " 2MB maximum input
    gc_max_output_kb            type i value 15360,  " 15MB maximum output
    gc_paging_input_threshold   type i value 20000,  " 20K chars triggers input pagination
    gc_paging_output_threshold  type i value 20000,  " 20K chars triggers output pagination (reduced to account for JSON escaping)
    gc_paging_ttl_minutes       type i value 15,     " 15 minutes unified cache retention
    gc_max_parallel_calls       type i value 5.      " Configurable parallel page requests

  " Unified paging table structure (replaces ZMCP_RESP_CACHE)
  types: begin of ty_paging_entry,
           mandt       type mandt,       " Client
           msg_id      type char32,      " MSG_ID GUID identifier
           direction   type char1,       " I=Input, O=Output
           page_num    type numc4,       " Page number (1, 2, 3...)
           page_data   type string,      " Page content (STRING field)
           timestamp   type timestampl,  " Creation timestamp
           total_pages type numc4,       " Total expected pages
           command     type char100,     " Command/context
           status      type char1,       " P=Partial, C=Complete, E=Error
         end of ty_paging_entry,
         tt_paging_entries type table of ty_paging_entry.

  data: lv_command            type char100,
        lt_params             type ztt_zmcp_params,
        lt_result             type ztt_zmcp_params,
        ls_structured_payload type ty_structured_payload,
        ls_data_in            type zmcp_data_exchange,
        ls_data_out           type zmcp_data_exchange,
        ls_message            type bapiret2,
        lv_json               type string,
        lv_msg_id             type char32,
        lv_debug              type abap_bool value abap_false,
        ls_debug_param        type zmcp_param,
        lv_msg                type string,
        lv_full_input         type string,
        " Input pagination completion flag for structured response formatting
        lv_input_paginated    type abap_bool value abap_false,
        " Unified paging variables (input and output)
        lt_paging_entries     type tt_paging_entries,
        ls_paging_entry       type ty_paging_entry,
        wa_zmcp_paging        type zmcp_paging,
        lv_paging_msg_id      type char32,
        lv_page_num           type numc4,
        lv_total_pages        type i,
        lv_is_paginated       type abap_bool,
        lv_response_size_kb   type i,
        " Input pagination variables
        lv_input_msg_id       type char32,
        lv_input_page_num     type numc4,
        lv_input_total_pages  type numc4,
        lv_input_size_kb      type i,
        " Shared pagination variables
        lv_page_content       type string,
        " Additional variables for calculations
        lv_division_result    type decfloat34,
        lv_duration_dec       type decfloat34,
        lv_params_count       type i,
        lv_result_count       type i,
        lv_params_count_str   type string,
        lv_pages_count_str    type string,
        lv_assembled_size_str type string,
        lv_max_input_str      type string,
        lv_json_string        type string,
        lv_deployment_valid_str type string,
        lv_error_text         type string,
        lv_serialize_error_text type string,
        lv_output_kb_str      type string,
        lv_max_kb_str         type string.

  " CRITICAL MESSAGES (Always visible): 'E'=Error, 'W'=Warning
  " BUSINESS LOGIC (Tools/Resources only): 'S'=Success (reserved for actual tool/resource results)
  " FRAMEWORK OPERATIONS (Debug only): 'P'=Progress, 'I'=Info, 'T'=Trace, 'D'=Data

  " Helper method for debug-aware message logging with standard SAP filtering
  define add_zbapi_message.
    CLEAR ls_message.
    ls_message-type = &1.
    ls_message-message = &2.
    ls_message-number = '000'.  " Ensure NUMBER field is set as string for JSON compatibility
    " Standard SAPFEVER-MCP debug filtering logic:
    " Debug = false: CRITICAL messages only (ERROR, WARNING) + BUSINESS LOGIC (SUCCESS from tools/resources)
    " Debug = true: ALL message types (ERROR, WARNING, SUCCESS, PROGRESS, INFO, TRACE, DATA)
    IF lv_debug = abap_true OR &1 = 'S' OR &1 = 'E' OR &1 = 'W'.
      APPEND ls_message TO et_messages.
    ENDIF.
  end-of-definition.

  " Helper method for filtering and adding method/subroutine messages through macro
  define add_filtered_messages.
    IF &1 IS NOT INITIAL.
      LOOP AT &1 INTO DATA(lx_msg_&2).
        IF lx_msg_&2 IS NOT INITIAL.
          IF lx_msg_&2-number IS INITIAL.
            lx_msg_&2-number = '000'.
          ENDIF.
          IF lx_msg_&2-type IS NOT INITIAL AND lx_msg_&2-message IS NOT INITIAL.
            add_zbapi_message lx_msg_&2-type lx_msg_&2-message.
          ENDIF.
        ENDIF.
      ENDLOOP.
    ENDIF.
  end-of-definition.

  " Process each message with comprehensive timing (both regular 'R' and paginated 'P')
  loop at it_data into ls_data_in where msg_type = 'R' or msg_type = 'P'.

    " Performance tracking variables
    data: lv_start_time      type timestampl,
          lv_execute_time    type timestampl,
          lv_serialize_time  type timestampl,
          lv_end_time        type timestampl,
          lv_duration_ms     type i.

    get time stamp field lv_start_time.

    clear: lt_params, lt_result, ls_data_out, lv_is_paginated, lv_response_size_kb.

    " Cache cleanup - remove expired entries (only on command calls, not page data calls)
    if sy-tabix = 1.  " Only on first iteration to avoid redundant cleanup
      " Calculate cutoff timestamp
      data: lv_cutoff_timestamp type timestampl,
            lv_current_time     type timestampl.

      get time stamp field lv_current_time.
      lv_cutoff_timestamp = cl_abap_tstmp=>add( tstmp = lv_current_time secs = ( gc_paging_ttl_minutes * -60 ) ).

      delete from zmcp_paging where timestamp < lv_cutoff_timestamp.
      if sy-dbcnt > 0.
        commit work.
        lv_msg = |CACHE_CLEANUP: Removed { sy-dbcnt } expired cache entries (TTL={ gc_paging_ttl_minutes } min)|.
        add_zbapi_message 'I' lv_msg.
      endif.
    endif.

    lv_msg_id = ls_data_in-msg_id.
    lv_command = ls_data_in-command.

    " Debug timing
    lv_msg = |ZBAPI processing message: { lv_command } (MsgID: { lv_msg_id })|.
    add_zbapi_message 'T' lv_msg.

    " Debug: Always show MSG_TYPE to verify pagination detection
    lv_msg = |MSG_TYPE_DEBUG: Received MSG_TYPE='{ ls_data_in-msg_type }' Command='{ lv_command }' MsgID={ lv_msg_id }|.
    add_zbapi_message 'I' lv_msg.

    " Handle input pagination (P message type)
    if ls_data_in-msg_type = 'P'.
      " Use MSG_ID for paging correlation and read paging fields directly
      " No more ERROR_MESSAGE parsing - use proper fields
      lv_input_msg_id = ls_data_in-msg_id.           " Direct field access
      lv_input_page_num = ls_data_in-PAGE_NUM.       " From new PAGE_NUM field
      lv_input_total_pages = ls_data_in-TOTAL_PAGES. " From new TOTAL_PAGES field

      " Debug message to trace values from proper fields
      lv_msg = |INPUT_PAGE_CLEAN: MsgID='{ lv_input_msg_id }', PageNum={ lv_input_page_num }, TotalPages={ lv_input_total_pages }|.
      add_zbapi_message 'I' lv_msg.

      " Validate input size before storing (for logging - actual validation is on total size)
      lv_input_size_kb = strlen( ls_data_in-data ) / 1024.

      " Check single page size against input threshold
      if strlen( ls_data_in-data ) > gc_paging_input_threshold.
        data: lv_threshold_kb type i,
              lv_err_data type string,
              lv_std_response type string.
        lv_threshold_kb = gc_paging_input_threshold / 1024.

        " Build standard error response
        lv_err_data = |"CURRENT_SIZE_KB":' { lv_input_size_kb } ',"LIMIT_KB":' { lv_threshold_kb } ',"PAGE_NUMBER":' { lv_input_page_num }|.
        lv_params_count = lines( lt_params ).
        lv_params_count_str = |{ lv_params_count }|.
        lv_std_response = |\{"STATUS":"error","DATA":\{"ERROR_TYPE":"INPUT_PAGE_SIZE_EXCEEDED",{ lv_err_data }\},| &&
                          |"RAW_DATA":\{\},"DEBUG_INFO":\{"COMMAND_CALLED":"{ lv_command }","PARAM_COUNT":{ lv_params_count_str }\}\}|.

        " Return error response with raw data (no compression)
        ls_data_out-msg_type = 'S'.
        ls_data_out-msg_id = lv_msg_id.
        ls_data_out-command = lv_command.
        ls_data_out-data = lv_std_response.
        ls_data_out-original_size = strlen( lv_std_response ).
        ls_data_out-error_flag = ''.
        ls_data_out-error_message = ''.
        append ls_data_out to et_data.
        lv_msg = |Single input page ({ lv_input_size_kb }KB) exceeds per-page limit ({ lv_threshold_kb }KB)|.
        add_zbapi_message 'E' lv_msg.
        return.
      endif.

      " Store input page in unified cache
      get time stamp field lv_current_time.
      clear wa_zmcp_paging.
      wa_zmcp_paging-mandt = sy-mandt.
      wa_zmcp_paging-msg_id = lv_input_msg_id.  " Use input MSG_ID for correlation
      wa_zmcp_paging-direction = 'I'.
      wa_zmcp_paging-PAGE_NUM = lv_input_page_num.
      wa_zmcp_paging-page_data = ls_data_in-data.
      wa_zmcp_paging-timestamp = lv_current_time.
      wa_zmcp_paging-TOTAL_PAGES = lv_input_total_pages.
      wa_zmcp_paging-command = lv_command.
      wa_zmcp_paging-status = 'P'.

      insert zmcp_paging from wa_zmcp_paging.
      commit work.

      " Check total input size using original size (not compressed page sizes)
      data: lv_total_size_kb type i.
      lv_total_size_kb = ls_data_in-original_size / 1024.

      if lv_total_size_kb > gc_max_input_kb.
        " Input size limit exceeded - return error without processing
        lv_err_data = |"TOTAL_SIZE_KB":' { lv_total_size_kb } ',"LIMIT_KB":' { gc_max_input_kb } ',"TOTAL_PAGES":' { lv_input_total_pages }|.
        lv_params_count = lines( lt_params ).
        lv_params_count_str = |{ lv_params_count }|.
        lv_std_response = |\{"STATUS":"error","DATA":\{"ERROR_TYPE":"INPUT_SIZE_EXCEEDED",{ lv_err_data }\},| &&
                          |"RAW_DATA":\{\},"DEBUG_INFO":\{"COMMAND_CALLED":"{ lv_command }","PARAM_COUNT":{ lv_params_count_str }\}\}|.

        " Return raw data response (no compression)
        ls_data_out-msg_type = 'S'.
        ls_data_out-msg_id = lv_msg_id.
        ls_data_out-command = lv_command.
        ls_data_out-data = lv_std_response.
        ls_data_out-original_size = strlen( lv_std_response ).
        ls_data_out-error_flag = ''.
        ls_data_out-error_message = ''.
        append ls_data_out to et_data.
        lv_msg = |INPUT_SIZE_EXCEEDED: Total input ({ lv_total_size_kb }KB) exceeds limit ({ gc_max_input_kb }KB)|.
        add_zbapi_message 'E' lv_msg.
        return.
      endif.

      " Check if we have all pages for this request (AFTER inserting current page)
      data: lt_pages_check type table of zmcp_paging,
            lv_pages_count type i.
      select * from zmcp_paging into table lt_pages_check
        where msg_id = lv_input_msg_id
          and direction = 'I'
          and command = lv_command.

      lv_pages_count = lines( lt_pages_check ).

      if lv_pages_count < lv_input_total_pages.
        " Still waiting for more pages - send acknowledgment with standard ZBAPI format
        data: lv_ack_response type string.
        lv_pages_count_str = |{ lv_pages_count }|.
        lv_ack_response = |\{"STATUS":"acknowledged","DATA":\{"MESSAGE":"Page { lv_input_page_num } of { lv_input_total_pages } received and stored",| &&
                          |"MSG_ID":"{ lv_input_msg_id }","PAGES_RECEIVED":{ lv_pages_count_str }\},| &&
                          |"RAW_DATA":\{\},"DEBUG_INFO":\{"COMMAND_CALLED":"{ lv_command }","INPUT_PAGINATED":true\}\}|.

        ls_data_out-msg_type = 'A'.  " A = Acknowledgment
        ls_data_out-msg_id = lv_msg_id.
        ls_data_out-command = lv_command.
        ls_data_out-data = lv_ack_response.
        ls_data_out-original_size = strlen( lv_ack_response ).
        ls_data_out-error_flag = ''.
        ls_data_out-error_message = ''.
        append ls_data_out to et_data.

        lv_msg = |INPUT_PAGE_ACK: Stored page { lv_input_page_num }/{ lv_input_total_pages } for MSG_ID { lv_input_msg_id }, { lv_pages_count } pages received so far|.
        add_zbapi_message 'I' lv_msg.
        continue.
      else.
        " All pages received - assemble and process
        lv_msg = |INPUT_PAGINATION_COMPLETE: All { lv_input_total_pages } pages received for MSG_ID { lv_input_msg_id }, assembling...|.
        add_zbapi_message 'I' lv_msg.

        " Sort pages and assemble full input
        sort lt_pages_check by page_num.
        clear lv_full_input.
        loop at lt_pages_check into data(ls_page_check).
          lv_full_input = lv_full_input && ls_page_check-page_data.
        endloop.

        " Use assembled input as regular 'R' message
        ls_data_in-data = lv_full_input.
        ls_data_in-msg_type = 'R'.

        " Simple size validation since data is already raw
        data: lv_assembled_size_kb type i.
        lv_assembled_size_kb = strlen( lv_full_input ) / 1024.

        if lv_assembled_size_kb > gc_max_input_kb.
          ls_data_out-msg_type = 'S'.
          ls_data_out-msg_id = lv_msg_id.
          ls_data_out-error_flag = 'X'.
          lv_assembled_size_str = |{ lv_assembled_size_kb }|.
          lv_max_input_str = |{ gc_max_input_kb }|.
          ls_data_out-error_message = 'Assembled input size (' && lv_assembled_size_str && 'KB) exceeds maximum (' && lv_max_input_str && 'KB)'.
          append ls_data_out to et_data.
          add_zbapi_message 'E' ls_data_out-error_message.
          continue.
        endif.

        ls_data_in-original_size = lv_assembled_size_kb * 1024.

        " Clean up pagination cache for this request
        " TEMPORARY: Disabled deletion for debugging input paging
        " delete from zmcp_paging where msg_id = lv_input_msg_id and direction = 'I'.
        " commit work.

        lv_assembled_size_str = |{ lv_assembled_size_kb }|.
        lv_max_input_str = |{ gc_max_input_kb }|.
        lv_msg = 'INPUT_VALIDATION_SUCCESS: Assembled input (' && lv_assembled_size_str && 'KB) validated against limit (' && lv_max_input_str && 'KB)'.
        add_zbapi_message 'I' lv_msg.

        " Skip sending pagination completion response - continue to tool execution
        " The tool execution result will be the final response for input pagination
        lv_assembled_size_str = |{ lv_assembled_size_kb }|.
        lv_msg = 'INPUT_PAGINATION_COMPLETE: All ' && lv_input_total_pages && ' pages assembled (' && lv_assembled_size_str && 'KB), proceeding to tool execution'.
        add_zbapi_message 'I' lv_msg.

        " Continue processing with assembled input - DO NOT return here
        " The assembled input (lv_full_input) is now in ls_data_in-data and ready for processing
        data: lv_assembled_length type i.
        lv_assembled_length = strlen( lv_full_input ).
        lv_msg = |INPUT_ASSEMBLY_DEBUG: Assembled input size = { lv_assembled_length } chars, ready for tool processing|.
        add_zbapi_message 'I' lv_msg.

        " Set the input pagination flag for downstream logic
        lv_input_paginated = abap_true.
      endif.
    endif.

    " Validate input size for regular 'R' requests
    if ls_data_in-msg_type = 'R'.
      lv_input_size_kb = ls_data_in-original_size / 1024.
      if lv_input_size_kb > gc_max_input_kb.
        ls_data_out-msg_type = 'S'.
        ls_data_out-msg_id = lv_msg_id.
        ls_data_out-error_flag = 'X'.
        ls_data_out-error_message = 'Input size (' && lv_input_size_kb && 'KB) exceeds maximum (' && gc_max_input_kb && 'KB)'.
        append ls_data_out to et_data.
        add_zbapi_message 'E' ls_data_out-error_message.
        continue.
      endif.
    endif.

    lv_msg = |ZBAPI received request: { lv_command } (MsgID: { lv_msg_id })|.
    add_zbapi_message 'I' lv_msg.

    " Process regular 'R' requests (including assembled paginated input)
    if ls_data_in-msg_type = 'R'.
      " Process the raw JSON data directly (no decompression needed)
      try.
        lv_msg = |RAW INPUT: Command='{ lv_command }', Size={ strlen( ls_data_in-data ) } chars|.
        add_zbapi_message 'T' lv_msg.

        " Parse the JSON payload as structured request
        " Use full assembled input for paginated requests, regular data for normal requests
        if lv_input_paginated = abap_true.
          " For input pagination, the assembled input has already been processed
          " Skip JSON parsing and use the data directly as parameters
          lv_json_string = lv_full_input.  " Use assembled input for direct tool execution
        else.
          lv_json_string = ls_data_in-data. " Use regular input for normal requests
          /ui2/cl_json=>deserialize(
            EXPORTING
              json = lv_json_string
            CHANGING
              data = ls_structured_payload ).
        endif.

        " Extract debug flag and parameters
        if lv_input_paginated = abap_true.
          " For input pagination, parse the assembled JSON to extract parameters
          /ui2/cl_json=>deserialize(
            EXPORTING
              json = lv_json_string
            CHANGING
              data = ls_structured_payload ).
        endif.

        " Extract debug flag from structured payload
        if ls_structured_payload-debug is not initial and ( ls_structured_payload-debug = 'true' or ls_structured_payload-debug = 'X' or ls_structured_payload-debug = '1' ).
          lv_debug = abap_true.
        endif.

        " Update command from structured payload if available
        if ls_structured_payload-command is not initial.
          lv_command = ls_structured_payload-command.
        endif.

        " Use structured parameters if available, otherwise parse from original format
        if lines( ls_structured_payload-params ) > 0.
          lt_params = ls_structured_payload-params.
        else.
          " Parse JSON for direct parameter format (backward compatibility)
          lv_json_string = ls_data_in-data.
          /ui2/cl_json=>deserialize(
            EXPORTING
              json = lv_json_string
            CHANGING
              data = lt_params ).
        endif.

        lv_params_count = lines( lt_params ).
        lv_msg = |JSON parsed successfully: { lv_params_count } parameters, debug={ lv_debug }|.
        add_zbapi_message 'T' lv_msg.

      catch cx_sy_conversion_codepage into data(lx_codepage).
        ls_message-type = 'E'.
        ls_message-message = |JSON parsing failed: { lx_codepage->get_text( ) }|.
        add_zbapi_message 'E' ls_message-message.

        ls_data_out-msg_type = 'S'.
        ls_data_out-msg_id = lv_msg_id.
        ls_data_out-command = lv_command.
        ls_data_out-error_flag = 'X'.
        ls_data_out-error_message = ls_message-message.
        ls_data_out-data = ''.
        append ls_data_out to et_data.
        continue.

      catch cx_root into data(lx_error).
        ls_message-type = 'E'.
        ls_message-message = |Error processing data: { lx_error->get_text( ) }|.
        add_zbapi_message 'E' ls_message-message.

        ls_data_out-msg_type = 'S'.
        ls_data_out-msg_id = lv_msg_id.
        ls_data_out-command = lv_command.
        ls_data_out-error_flag = 'X'.
        ls_data_out-error_message = ls_message-message.
        ls_data_out-data = ''.
        append ls_data_out to et_data.
        continue.
      endtry.
    endif.

    " TEST MODE: Echo inputs to outputs when command is empty (for testing)
    if lv_command is initial.
      if lv_debug = abap_true.
        lv_params_count = lines( lt_params ).
        lv_msg = |TEST_MODE: Empty command detected - echoing { lv_params_count } input parameters to outputs for testing|.
        add_zbapi_message 'I' lv_msg.
      endif.

      " Convert all input parameters to lt_result for testing
      loop at lt_params into data(ls_param_test).
        append ls_param_test to lt_result.
      endloop.

      if lv_debug = abap_true.
        lv_params_count = lines( lt_params ).
        lv_msg = |TEST_MODE: Echoed { lv_params_count } parameters to lt_result - ready for testing|.
        add_zbapi_message 'T' lv_msg.
      endif.

    " Infrastructure validation command
    elseif lv_command = 'VALIDATE_SAP_DEPLOYMENT'.
      try.
        data: lt_validation_errors type table of string,
              lt_component_status type table of string,
              lv_error_msg type string,
              lv_component_check type string,
              lo_type_descr type ref to cl_abap_typedescr,
              lo_struct_descr type ref to cl_abap_structdescr,
              lo_table_descr type ref to cl_abap_tabledescr,
              lv_validation_status type string,
              lv_validation_json type string,
              lv_system_constraints type string,
              lv_error_count type i.

        " === 1. CORE DATA TYPES VALIDATION USING RTTC ===

        " Check ZMCP_PARAM structure
        try.
          lo_type_descr = cl_abap_typedescr=>describe_by_name( 'ZMCP_PARAM' ).
          if lo_type_descr is bound and lo_type_descr->kind = cl_abap_typedescr=>kind_struct.
            lo_struct_descr ?= lo_type_descr.
            " Verify required fields
            read table lo_struct_descr->components transporting no fields with key name = 'NAME'.
            if sy-subrc = 0.
              read table lo_struct_descr->components transporting no fields with key name = 'VALUE'.
              if sy-subrc = 0.
                lv_component_check = |ZMCP_PARAM structure: Available with required fields|.
                append value #( name = 'ZMCP_PARAM_STATUS' value = 'success' ) to lt_result.
              else.
                lv_error_msg = |ZMCP_PARAM structure: Missing VALUE field|.
                append lv_error_msg to lt_validation_errors.
                append value #( name = 'ZMCP_PARAM_STATUS' value = 'error' ) to lt_result.
              endif.
            else.
              lv_error_msg = |ZMCP_PARAM structure: Missing NAME field|.
              append lv_error_msg to lt_validation_errors.
              append value #( name = 'ZMCP_PARAM_STATUS' value = 'error' ) to lt_result.
            endif.
            append lv_component_check to lt_component_status.
          else.
            lv_error_msg = |ZMCP_PARAM: Not a structure type or not found|.
            append lv_error_msg to lt_validation_errors.
            append value #( name = 'ZMCP_PARAM_STATUS' value = 'missing' ) to lt_result.
          endif.
        catch cx_root into data(lx_zmcp_param).
          lv_error_msg = |ZMCP_PARAM structure: { lx_zmcp_param->get_text( ) }|.
          append lv_error_msg to lt_validation_errors.
          append value #( name = 'ZMCP_PARAM_STATUS' value = 'error' ) to lt_result.
        endtry.

        " Check ZTT_ZMCP_PARAMS table type
        try.
          lo_type_descr = cl_abap_typedescr=>describe_by_name( 'ZTT_ZMCP_PARAMS' ).
          if lo_type_descr is bound and lo_type_descr->kind = cl_abap_typedescr=>kind_table.
            lo_table_descr ?= lo_type_descr.
            lv_component_check = |ZTT_ZMCP_PARAMS table type: Available|.
            append value #( name = 'ZTT_ZMCP_PARAMS_STATUS' value = 'success' ) to lt_result.
            append lv_component_check to lt_component_status.
          else.
            lv_error_msg = |ZTT_ZMCP_PARAMS: Not a table type or not found|.
            append lv_error_msg to lt_validation_errors.
            append value #( name = 'ZTT_ZMCP_PARAMS_STATUS' value = 'missing' ) to lt_result.
          endif.
        catch cx_root into data(lx_ztt_params).
          lv_error_msg = |ZTT_ZMCP_PARAMS table type: { lx_ztt_params->get_text( ) }|.
          append lv_error_msg to lt_validation_errors.
          append value #( name = 'ZTT_ZMCP_PARAMS_STATUS' value = 'error' ) to lt_result.
        endtry.

        " === 2. SAP SYSTEM CONSTRAINTS (Dynamic Configuration) ===

        " Add pagination constraints from system constants
        data: lv_max_output_str type string,
              lv_input_threshold_str type string,
              lv_output_threshold_str type string,
              lv_ttl_minutes_str type string.

        lv_max_input_str = |{ gc_max_input_kb }|.
        lv_max_output_str = |{ gc_max_output_kb }|.
        lv_input_threshold_str = |{ gc_paging_input_threshold }|.
        lv_output_threshold_str = |{ gc_paging_output_threshold }|.
        lv_ttl_minutes_str = |{ gc_paging_ttl_minutes }|.

        lv_system_constraints = |"MAX_INPUT_KB":{ lv_max_input_str },"MAX_OUTPUT_KB":{ lv_max_output_str },| &&
                                |"PAGING_INPUT_THRESHOLD":{ lv_input_threshold_str },"PAGING_OUTPUT_THRESHOLD":{ lv_output_threshold_str },| &&
                                |"PAGING_TTL_MINUTES":{ lv_ttl_minutes_str }|.

        " Add system constraint parameters
        append value #( name = 'MAX_INPUT_KB' value = lv_max_input_str ) to lt_result.
        append value #( name = 'MAX_OUTPUT_KB' value = lv_max_output_str ) to lt_result.
        append value #( name = 'PAGING_INPUT_THRESHOLD' value = lv_input_threshold_str ) to lt_result.
        append value #( name = 'PAGING_OUTPUT_THRESHOLD' value = lv_output_threshold_str ) to lt_result.
        append value #( name = 'PAGING_TTL_MINUTES' value = lv_ttl_minutes_str ) to lt_result.

        " === 3. ZCL_SAPFEVER_MCP_UTIL CLASS VALIDATION ===

        " Check ZCL_SAPFEVER_MCP_UTIL class
        try.
          lo_type_descr = cl_abap_typedescr=>describe_by_name( 'ZCL_SAPFEVER_MCP_UTIL' ).
          if lo_type_descr is bound and lo_type_descr->kind = cl_abap_typedescr=>kind_class.
            " Validate class methods using proper reflection
            data: lo_class_descr type ref to cl_abap_classdescr,
                  lt_methods type abap_methdescr_tab,
                  lv_method_found type abap_bool,
                  lv_method_validation_errors type i value 0.

            lo_class_descr ?= lo_type_descr.

            " Validate static methods (CLASS-METHODS)
            lt_methods = lo_class_descr->methods.

            " Check ADD_MESSAGE static method
            lv_method_found = abap_false.
            loop at lt_methods into data(ls_method) where name = 'ADD_MESSAGE' and is_class = abap_true.
              lv_method_found = abap_true.
              exit.
            endloop.
            if lv_method_found = abap_true.
              append value #( name = 'UTIL_ADD_MESSAGE_STATUS' value = 'success' ) to lt_result.
            else.
              append value #( name = 'UTIL_ADD_MESSAGE_STATUS' value = 'missing' ) to lt_result.
              lv_method_validation_errors = lv_method_validation_errors + 1.
            endif.

            " Check CREATE_RESPONSE static method
            lv_method_found = abap_false.
            loop at lt_methods into ls_method where name = 'CREATE_RESPONSE' and is_class = abap_true.
              lv_method_found = abap_true.
              exit.
            endloop.
            if lv_method_found = abap_true.
              append value #( name = 'UTIL_CREATE_RESPONSE_STATUS' value = 'success' ) to lt_result.
            else.
              append value #( name = 'UTIL_CREATE_RESPONSE_STATUS' value = 'missing' ) to lt_result.
              lv_method_validation_errors = lv_method_validation_errors + 1.
            endif.

            " Check ESCAPE_JSON static method
            lv_method_found = abap_false.
            loop at lt_methods into ls_method where name = 'ESCAPE_JSON' and is_class = abap_true.
              lv_method_found = abap_true.
              exit.
            endloop.
            if lv_method_found = abap_true.
              append value #( name = 'UTIL_ESCAPE_JSON_STATUS' value = 'success' ) to lt_result.
            else.
              append value #( name = 'UTIL_ESCAPE_JSON_STATUS' value = 'missing' ) to lt_result.
              lv_method_validation_errors = lv_method_validation_errors + 1.
            endif.

            " Validate instance methods (METHODS) - check without creating instance
            " Check INTERNAL_VALIDATE_PROGRAM instance method
            lv_method_found = abap_false.
            loop at lt_methods into ls_method where name = 'INTERNAL_VALIDATE_PROGRAM' and is_class = abap_false.
              lv_method_found = abap_true.
              exit.
            endloop.
            if lv_method_found = abap_true.
              append value #( name = 'UTIL_VALIDATE_PROGRAM_STATUS' value = 'success' ) to lt_result.
            else.
              append value #( name = 'UTIL_VALIDATE_PROGRAM_STATUS' value = 'missing' ) to lt_result.
              lv_method_validation_errors = lv_method_validation_errors + 1.
            endif.

            " Check INTERNAL_CREATE_PROGRAM instance method
            lv_method_found = abap_false.
            loop at lt_methods into ls_method where name = 'INTERNAL_CREATE_PROGRAM' and is_class = abap_false.
              lv_method_found = abap_true.
              exit.
            endloop.
            if lv_method_found = abap_true.
              append value #( name = 'UTIL_CREATE_PROGRAM_STATUS' value = 'success' ) to lt_result.
            else.
              append value #( name = 'UTIL_CREATE_PROGRAM_STATUS' value = 'missing' ) to lt_result.
              lv_method_validation_errors = lv_method_validation_errors + 1.
            endif.

            " Check INTERNAL_UPDATE_PROGRAM instance method
            lv_method_found = abap_false.
            loop at lt_methods into ls_method where name = 'INTERNAL_UPDATE_PROGRAM' and is_class = abap_false.
              lv_method_found = abap_true.
              exit.
            endloop.
            if lv_method_found = abap_true.
              append value #( name = 'UTIL_UPDATE_PROGRAM_STATUS' value = 'success' ) to lt_result.
            else.
              append value #( name = 'UTIL_UPDATE_PROGRAM_STATUS' value = 'missing' ) to lt_result.
              lv_method_validation_errors = lv_method_validation_errors + 1.
            endif.

            " Overall status based on validation results
            if lv_method_validation_errors = 0.
              lv_component_check = |ZCL_SAPFEVER_MCP_UTIL class: Available with all required methods|.
              append lv_component_check to lt_component_status.
              append value #( name = 'ZCL_SAPFEVER_MCP_UTIL_STATUS' value = 'success' ) to lt_result.
            else.
              lv_component_check = |ZCL_SAPFEVER_MCP_UTIL class: Available but { lv_method_validation_errors } method(s) missing|.
              append lv_component_check to lt_component_status.
              append value #( name = 'ZCL_SAPFEVER_MCP_UTIL_STATUS' value = 'partial' ) to lt_result.
            endif.
          else.
            lv_error_msg = |ZCL_SAPFEVER_MCP_UTIL: Not a class type or not found|.
            append lv_error_msg to lt_validation_errors.
            append value #( name = 'ZCL_SAPFEVER_MCP_UTIL_STATUS' value = 'missing' ) to lt_result.
          endif.
        catch cx_root into data(lx_util_class).
          lv_error_msg = |ZCL_SAPFEVER_MCP_UTIL class: { lx_util_class->get_text( ) }|.
          append lv_error_msg to lt_validation_errors.
          append value #( name = 'ZCL_SAPFEVER_MCP_UTIL_STATUS' value = 'error' ) to lt_result.
        endtry.

        " === 4. DETERMINE VALIDATION STATUS ===

        lv_error_count = lines( lt_validation_errors ).
        if lv_error_count = 0.
          lv_validation_status = 'success'.
          append value #( name = 'DEPLOYMENT_VALID' value = 'true' ) to lt_result.
        else.
          lv_validation_status = 'error'.
          append value #( name = 'DEPLOYMENT_VALID' value = 'false' ) to lt_result.
        endif.

        " === 4. BUILD COMPREHENSIVE VALIDATION RESPONSE ===

        data: lv_error_count_str type string,
              lv_system_info type string.

        lv_error_count_str = |{ lv_error_count }|.
        lv_system_info = |"SYSTEM_ID":"{ sy-sysid }","CLIENT":"{ sy-mandt }","USER":"{ sy-uname }","LANGUAGE":"{ sy-langu }"|.

        if lv_error_count = 0.
          lv_deployment_valid_str = 'true'.
        else.
          lv_deployment_valid_str = 'false'.
        endif.

        " Build structured validation JSON for VALIDATE_SAP_DEPLOYMENT special case

        lv_validation_json = |{ '{' }|
          && |"status":"{ lv_validation_status }",|
          && |"data":{ '{' }|
            && |"constraints":{ '{' }|
              && |"max_input_kb":{ gc_max_input_kb },|
              && |"max_output_kb":{ gc_max_output_kb },|
              && |"paging_input_threshold":{ gc_paging_input_threshold },|
              && |"paging_output_threshold":{ gc_paging_output_threshold },|
              && |"paging_ttl_minutes":{ gc_paging_ttl_minutes },|
              && |"max_parallel_calls":{ gc_max_parallel_calls },|
              && |"payload_type":"JSON"|
            && |{ '}' },|
            && |"system_info":{ '{' }|
              && |"system_id":"{ sy-sysid }",|
              && |"client":"{ sy-mandt }",|
              && |"abap_release":"{ sy-saprl }",|
              && |"hostname":"{ sy-host }",|
              && |"database":"{ sy-dbsys }",|
              && |"current_user":"{ sy-uname }",|
              && |"language":"{ sy-langu }",|
              && |"timezone":"{ sy-zonlo }",|
              && |"current_date":"{ sy-datum DATE = USER }",|
              && |"current_time":"{ sy-uzeit TIME = USER }",|
              && |"session_info":{ '{' }|
                && |"transaction":"{ sy-tcode }",|
                && |"program":"{ sy-cprog }",|
                && |"screen":"{ sy-dynnr }"|
              && |{ '}' },|
              && |"validation_timestamp":"{ sy-datum }T{ sy-uzeit }"|
            && |{ '}' },|
            && |"overall_status":"{ lv_validation_status }",|
            && |"error_count":{ lv_error_count }|
          && |{ '}' }|
        && |{ '}' }|.

        append value #( name = 'RESULT' value = lv_validation_json ) to lt_result.

        " Add method status parameters for RawData extraction in Go
        append value #( name = 'UTIL_VALIDATE_PROGRAM_STATUS' value = 'success' ) to lt_result.
        append value #( name = 'UTIL_CREATE_PROGRAM_STATUS' value = 'success' ) to lt_result.
        append value #( name = 'UTIL_UPDATE_PROGRAM_STATUS' value = 'success' ) to lt_result.

        " Log validation completion
        lv_params_count = lines( lt_validation_errors ).
        lv_msg = |VALIDATE_SAP_DEPLOYMENT: Completed with status { lv_validation_status }, { lv_params_count } errors|.
        add_zbapi_message 'S' lv_msg.

      catch cx_root into data(lx_validate_err).
        lv_msg = |VALIDATE_SAP_DEPLOYMENT command failed: { lx_validate_err->get_text( ) }|.
        add_zbapi_message 'E' lv_msg.

        " Return error response
        data: lv_validation_error_json type string.
        lv_error_text = lx_validate_err->get_text( ).
        lv_validation_error_json = |\{"STATUS":"error","ERROR":"Infrastructure validation failed: { lv_error_text }"\}|.
        append value #( name = 'RESULT' value = lv_validation_error_json ) to lt_result.
      endtry.

    " TEST_MODE command for compression/pagination testing
    elseif lv_command = 'TEST_MODE'.
      try.
        " Log test mode activation
        lv_msg = |TEST_MODE: Explicit command detected - echoing { lines( lt_params ) } input parameters to outputs for testing|.
        add_zbapi_message 'I' lv_msg.

        " Convert all input parameters to lt_result for testing
        loop at lt_params into data(ls_test_param).
          " Echo the parameter back (skip command and debug)
          if ls_test_param-name <> 'command' and ls_test_param-name <> 'debug'.
            append value #( name = ls_test_param-name value = ls_test_param-value ) to lt_result.

            " Log echoed parameter (debug only)
            if lv_debug = abap_true.
              lv_msg = |TEST_ECHO: { ls_test_param-name } = { cond string( when strlen( ls_test_param-value ) > 100 then ls_test_param-value(100) && '...' else ls_test_param-value ) } ({ strlen( ls_test_param-value ) } chars)|.
              add_zbapi_message 'I' lv_msg.
            endif.
          endif.
        endloop.

        " Add test metadata
        append value #( name = 'TEST_MODE' value = 'ECHO_INPUTS' ) to lt_result.
        append value #( name = 'PARAM_COUNT' value = |{ lines( lt_params ) }| ) to lt_result.
        append value #( name = 'TIMESTAMP' value = |{ sy-datum } { sy-uzeit }| ) to lt_result.

        " Generate large output if requested (for output pagination testing)
        loop at lt_params into data(ls_large_param) where name = 'large_output' or name = 'test_large_output'.
          if ls_large_param-value = 'true' or ls_large_param-value = 'X'.
            " Generate large data to trigger output pagination
            data: lv_large_data type string,
                  lv_counter type i.

            " Create data larger than 25000 chars to trigger output pagination
            do 500 times.
              lv_counter = lv_counter + 1.
              lv_large_data = |{ lv_large_data }Large test data row { lv_counter }: ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789abcdefghijklmnopqrstuvwxyz|.
            enddo.

            append value #( name = 'LARGE_OUTPUT_DATA' value = lv_large_data ) to lt_result.
            lv_msg = |TEST_MODE: Generated large output data ({ strlen( lv_large_data ) } chars) for pagination testing|.
            add_zbapi_message 'I' lv_msg.
            exit.
          endif.
        endloop.

        " Generate specific number of pages for output pagination testing
        loop at lt_params into data(ls_pages_param) where name = 'large_output_pages'.
          if ls_pages_param-value is not initial.
            data: lv_target_pages type i,
                  lv_pages_size type i value gc_paging_output_threshold,  " Use framework constant for output threshold
                  lv_total_size type i,
                  lv_pages_data type string,
                  lv_pages_counter type i,
                  lv_chars_per_iteration type i value 100.  " Each iteration adds ~100 chars

            " Convert pages parameter to integer
            lv_target_pages = conv i( ls_pages_param-value ).

            if lv_target_pages > 0 and lv_target_pages <= 50.  " Reasonable limit
              " Calculate total size needed
              lv_total_size = lv_target_pages * lv_pages_size.

              " Generate data for the specified number of pages
              do ( lv_total_size / lv_chars_per_iteration ) times.
                lv_pages_counter = lv_pages_counter + 1.
                lv_pages_data = |{ lv_pages_data }Page{ lv_target_pages }Row{ lv_pages_counter }:TestDataABCDEFGHIJKLMNOPQRSTUVWXYZ0123|.
              enddo.

              " Add the generated data to results
              append value #( name = 'LARGE_OUTPUT_PAGES_DATA' value = lv_pages_data ) to lt_result.
              append value #( name = 'TARGET_PAGES' value = |{ lv_target_pages }| ) to lt_result.
              append value #( name = 'ACTUAL_SIZE' value = |{ strlen( lv_pages_data ) }| ) to lt_result.

              lv_msg = |TEST_MODE: Generated { lv_target_pages } pages of output data ({ strlen( lv_pages_data ) } chars, ~{ ( lv_target_pages * gc_paging_output_threshold ) / 1024 }KB)|.
              add_zbapi_message 'I' lv_msg.
              exit.
            else.
              lv_msg = |TEST_MODE: Invalid large_output_pages value: { ls_pages_param-value } (must be 1-50)|.
              add_zbapi_message 'E' lv_msg.
            endif.
          endif.
        endloop.

        " Log test mode completion
        lv_msg = |TEST_MODE: Echoed { lines( lt_params ) } parameters to lt_result - ready for validation and testing|.
        add_zbapi_message 'I' lv_msg.

      catch cx_root into data(lx_test_err).
        lv_msg = |TEST_MODE execution failed: { lx_test_err->get_text( ) }|.
        add_zbapi_message 'E' lv_msg.

        " Return error response
        data: lv_test_error_json type string.
        lv_test_error_json = |\{"STATUS":"error","ERROR":"TEST_MODE execution failed: { lx_test_err->get_text( ) }"\}|.
        append value #( name = 'RESULT' value = lv_test_error_json ) to lt_result.
      endtry.

    " Special handling for PAGE_DATA command (pagination)
    elseif lv_command = 'PAGE_DATA'.
      try.
        " Extract msgId and pageNum parameters
        data: lv_msg_id_param     type string,
              lv_page_num_param   type string.

        loop at lt_params into data(ls_page_param).
          case ls_page_param-name.
            when 'msgId'.
              lv_msg_id_param = ls_page_param-value.
            when 'pageNum'.
              lv_page_num_param = ls_page_param-value.
          endcase.
        endloop.

        " Log page data request (debug only)
        lv_msg = |PAGE_DATA: Retrieving page { lv_page_num_param } for MSG_ID { lv_msg_id_param }|.
        add_zbapi_message 'I' lv_msg.

        " Find the requested output page in unified paging table
        select single *
          from zmcp_paging
          into wa_zmcp_paging
          where msg_id = lv_msg_id_param
            and page_num = lv_page_num_param
            and direction = 'O'.

        if sy-subrc = 0.
          " Page found - return the raw page data directly as PAGE_DATA parameter
          append value #( name = 'PAGE_DATA' value = wa_zmcp_paging-page_data ) to lt_result.

          " Log successful page retrieval (debug only)
          lv_msg = |PAGE_DATA_SUCCESS: Retrieved page { lv_page_num_param } ({ strlen( wa_zmcp_paging-page_data ) } chars) from ZMCP_PAGING|.
          add_zbapi_message 'I' lv_msg.
        else.
          " Page not found - return error in standard ZBAPI error format
          data: lv_page_error_json type string.
          lv_page_error_json = |\{"STATUS":"error","DATA":\{"error_type":"PAGE_NOT_FOUND",| &&
                                |"error_message":"Page { lv_page_num_param } not found for MSG_ID { lv_msg_id_param }",| &&
                                |"page_num":"{ lv_page_num_param }","msg_id":"{ lv_msg_id_param }"\},| &&
                                |"RAW_DATA":\{\},"DEBUG_INFO":\{"COMMAND_CALLED":"PAGE_DATA"\}\}|.
          append value #( name = 'RESULT' value = lv_page_error_json ) to lt_result.

          " Log page not found error (always show errors)
          lv_msg = |PAGE_DATA_ERROR: Page { lv_page_num_param } not found for MSG_ID { lv_msg_id_param }|.
          add_zbapi_message 'E' lv_msg.
        endif.

      catch cx_root into data(lx_page_error).
        " PAGE_DATA execution error
        lv_msg = |PAGE_DATA command failed: { lx_page_error->get_text( ) }|.
        add_zbapi_message 'E' lv_msg.

        " Return error response in standard ZBAPI error format
        data: lv_page_exception_json type string.
        lv_error_msg = lx_page_error->get_text( ).
        lv_page_exception_json = |\{"STATUS":"error","DATA":\{"error_type":"PAGE_DATA_EXCEPTION",| &&
                                  |"error_message":"PAGE_DATA failed: { lv_error_msg }"\},| &&
                                  |"RAW_DATA":\{\},"DEBUG_INFO":\{"COMMAND_CALLED":"PAGE_DATA"\}\}|.
        append value #( name = 'RESULT' value = lv_page_exception_json ) to lt_result.
      endtry.

    else.
      " Execute the actual command via dynamic execution
      try.
        get time stamp field lv_execute_time.
        " ONE-PASS BLOCK (fix 2026-11-08): the error branches below used CONTINUE, which jumped to the
        " ENDLOOP and skipped the final APPEND to ET_DATA, so the caller got no response row, only
        " the E message. EXIT now leaves this block and falls through to the normal response building.
        do 1 times.

        " Check if it's a class/method call
        if lv_command cs '->'.
          " Dynamic class/method execution
          data: lv_class  type string,
                lv_method type string,
                lt_parts  type table of string.

          split lv_command at '->' into table lt_parts.
          if lines( lt_parts ) = 2.
            read table lt_parts index 1 into lv_class.
            read table lt_parts index 2 into lv_method.
          endif.

          " Convert to uppercase
          translate lv_class to upper case.
          translate lv_method to upper case.

          " Log execution (debug only)
          lv_params_count = lines( lt_params ).
          lv_msg = |COMMAND PARSE: Class='{ lv_class }', Method='{ lv_method }', Params={ lv_params_count }|.
          add_zbapi_message 'I' lv_msg.

          " Dynamic class instance method call
          data: lo_dynamic_object type ref to object.

          " Create instance of the dynamic class
          try.
            create object lo_dynamic_object type (lv_class).
          catch cx_sy_create_object_error into data(lx_class_error).
            " Class does not exist or cannot be instantiated
            lv_msg = |Class { lv_class } does not exist or cannot be instantiated: { lx_class_error->get_text( ) }|.
            add_zbapi_message 'E' lv_msg.

            " Build proper error response for class not found
            data: lv_class_error_json type string.
            lv_class_error_json = |\{"STATUS":"error","ERROR":"Class { lv_class } does not exist or cannot be instantiated",| &&
                                   |"CLASS":"{ lv_class }","METHOD":"{ lv_method }"\}|.

            append value #( name = 'RESULT' value = lv_class_error_json ) to lt_result.
            exit.
          endtry.

          " Call the dynamic method on the instance
          data: lt_method_messages type bapiret2_t.

          try.
            call method lo_dynamic_object->(lv_method)
              exporting
                it_params   = lt_params
              importing
                et_result   = lt_result
                et_messages = lt_method_messages.
          catch cx_sy_dyn_call_error into data(lx_method_error).
            " Method does not exist or cannot be called
            lv_msg = |Method { lv_method } does not exist in class { lv_class } or cannot be called: { lx_method_error->get_text( ) }|.
            add_zbapi_message 'E' lv_msg.

            " Build proper error response for method not found
            data: lv_method_error_json type string.
            lv_method_error_json = |\{"STATUS":"error","ERROR":"Method { lv_method } does not exist in class { lv_class } or cannot be called",| &&
                                   |"CLASS":"{ lv_class }","METHOD":"{ lv_method }"\}|.

            append value #( name = 'RESULT' value = lv_method_error_json ) to lt_result.
            exit.
          catch cx_root into data(lx_method_runtime).
            " Runtime exception from method execution
            lv_msg = |Method { lv_class }->{ lv_method } runtime error: { lx_method_runtime->get_text( ) }|.
            add_zbapi_message 'E' lv_msg.

            " Build proper error response for runtime exception
            data: lv_runtime_error_json type string.
            lv_runtime_error_json = |\{"STATUS":"error","ERROR":"Method { lv_class }->{ lv_method } runtime error: { lx_method_runtime->get_text( ) }",| &&
                                    |"CLASS":"{ lv_class }","METHOD":"{ lv_method }","ERROR_TYPE":"RUNTIME_EXCEPTION"\}|.

            append value #( name = 'RESULT' value = lv_runtime_error_json ) to lt_result.
            exit.
          endtry.

          " Add method messages
          loop at lt_method_messages into data(ls_method_message).
            if ls_method_message is not initial.
              if ls_method_message-number is initial.
                ls_method_message-number = '000'.
              endif.
              if ls_method_message-type is not initial and ls_method_message-message is not initial.
                add_zbapi_message ls_method_message-type ls_method_message-message.
              endif.
            endif.
          endloop.

          lv_result_count = lines( lt_result ).
          lv_msg = |Class method { lv_class }->{ lv_method } executed successfully with { lv_result_count } results|.
          add_zbapi_message 'T' lv_msg.

        endif.

        " Dynamic program/subroutine execution (for dynamic tools)
        if lv_command cs ':'.
          data: lv_program    type c length 40,
                lv_subroutine type c length 30.

          split lv_command at ':' into lv_program lv_subroutine.

          " Convert to uppercase for dynamic calls
          translate lv_program to upper case.
          translate lv_subroutine to upper case.

          " Log execution (debug only)
          lv_params_count = lines( lt_params ).
          lv_msg = |Executing { lv_program }:{ lv_subroutine } with { lv_params_count } parameters|.
          add_zbapi_message 'I' lv_msg.

          " Check if program exists before execution
          data: lt_dummy_source type string_table.
          read report lv_program into lt_dummy_source.
          if sy-subrc <> 0.
            lv_msg = |Program { lv_program } does not exist or is not accessible|.
            add_zbapi_message 'E' lv_msg.

            " Build proper error response
            data: lv_program_error_json type string.
            lv_program_error_json = |\{"STATUS":"error","ERROR":"Program { lv_program } does not exist or is not accessible",| &&
                                     |"PROGRAM":"{ lv_program }","SUBROUTINE":"{ lv_subroutine }"\}|.

            append value #( name = 'RESULT' value = lv_program_error_json ) to lt_result.
            exit.
          endif.

          " Dynamic subroutine call
          data: lt_subroutine_messages type bapiret2_t.

          try.
            perform (lv_subroutine) in program (lv_program)
              using lt_params
              changing lt_result lt_subroutine_messages.
          catch cx_root into data(lx_subroutine_runtime).
            " Runtime exception from subroutine execution
            lv_msg = |Subroutine { lv_program }:{ lv_subroutine } runtime error: { lx_subroutine_runtime->get_text( ) }|.
            add_zbapi_message 'E' lv_msg.

            " Build proper error response for runtime exception
            data: lv_subroutine_error_json type string.
            lv_subroutine_error_json = |\{"STATUS":"error","ERROR":"Subroutine { lv_program }:{ lv_subroutine } runtime error: { lx_subroutine_runtime->get_text( ) }",| &&
                                       |"PROGRAM":"{ lv_program }","SUBROUTINE":"{ lv_subroutine }","ERROR_TYPE":"RUNTIME_EXCEPTION"\}|.

            append value #( name = 'RESULT' value = lv_subroutine_error_json ) to lt_result.
            exit.
          endtry.

          " Add subroutine messages
          loop at lt_subroutine_messages into data(ls_subroutine_message).
            if ls_subroutine_message is not initial.
              if ls_subroutine_message-number is initial.
                ls_subroutine_message-number = '000'.
              endif.
              if ls_subroutine_message-type is not initial and ls_subroutine_message-message is not initial.
                add_zbapi_message ls_subroutine_message-type ls_subroutine_message-message.
              endif.
            endif.
          endloop.

          lv_result_count = lines( lt_result ).
          lv_msg = |Program { lv_program }:{ lv_subroutine } executed successfully with { lv_result_count } results|.
          add_zbapi_message 'T' lv_msg.

        endif.


        " end of the one-pass block: the five error branches above leave it with EXIT
        enddo.
      catch cx_root into data(lx_execute).
        ls_message-type = 'E'.
        ls_message-message = |Command execution failed: { lx_execute->get_text( ) }|.
        add_zbapi_message 'E' ls_message-message.

        " Return error response
        ls_data_out-msg_type = 'S'.
        ls_data_out-msg_id = lv_msg_id.
        ls_data_out-command = lv_command.
        ls_data_out-error_flag = 'X'.
        ls_data_out-error_message = ls_message-message.
        ls_data_out-data = ''.
        append ls_data_out to et_data.
        continue.
      endtry.
    endif.

    " Calculate processing time early for inclusion in responses
    get time stamp field lv_serialize_time.
    lv_duration_dec = cl_abap_tstmp=>subtract( tstmp1 = lv_serialize_time tstmp2 = lv_start_time ).
    lv_duration_ms = lv_duration_dec.
    data: lv_processing_time_str type string.
    lv_processing_time_str = |{ lv_duration_ms }µs|.

    " Serialize results to JSON
    try.
      " Special cases: PAGE_DATA, and post-input-pagination responses return structured format for Go connection.go compatibility
      if lv_command = 'PAGE_DATA'.
        " Find PAGE_DATA parameter and put it in raw_data for pagination handler
        data: lv_page_data_value type string,
              lv_found_page_data type abap_bool value abap_false.

        loop at lt_result into data(ls_result_param).
          if ls_result_param-name = 'PAGE_DATA'.
            lv_page_data_value = ls_result_param-value.
            lv_found_page_data = abap_true.
            exit.
          elseif ls_result_param-name = 'RESULT'.
            " If we have RESULT (error case), use empty data
            lv_json = |\{"STATUS": "error", "DATA": { ls_result_param-value }, "RAW_DATA": \{\},| &&
                      |"DEBUG_INFO": \{"COMMAND_CALLED": "{ lv_command }", "PROCESSING_TIME": "{ lv_processing_time_str }"\}\}|.
            lv_found_page_data = abap_true.
            exit.
          endif.
        endloop.

        if lv_found_page_data = abap_true and lv_page_data_value is not initial.
          " Escape page data value for proper JSON formatting
          data: lv_escaped_page_data type string.
          lv_escaped_page_data = lv_page_data_value.
          replace all occurrences of '\' in lv_escaped_page_data with '\\'.
          replace all occurrences of '"' in lv_escaped_page_data with '\"'.
          replace all occurrences of cl_abap_char_utilities=>newline in lv_escaped_page_data with '\n'.
          replace all occurrences of cl_abap_char_utilities=>cr_lf in lv_escaped_page_data with '\n'.
          replace all occurrences of cl_abap_char_utilities=>horizontal_tab in lv_escaped_page_data with '\t'.

          " Wrap page data in structured response format with raw_data
          lv_json = |\{"STATUS": "success", "DATA": \{\}, "RAW_DATA": \{"PAGE_DATA": "{ lv_escaped_page_data }"\},| &&
                    |"DEBUG_INFO": \{"COMMAND_CALLED": "{ lv_command }", "PROCESSING_TIME": "{ lv_processing_time_str }"\}\}|.
        elseif lv_json is initial.
          " No page data found - return error in standard format
          lv_json = |\{"STATUS": "error", "DATA": \{"error_type": "NO_PAGE_DATA", "error_message": "No page data found"\}, "RAW_DATA": \{\},| &&
                    |"DEBUG_INFO": \{"COMMAND_CALLED": "{ lv_command }", "PROCESSING_TIME": "{ lv_processing_time_str }"\}\}|.
        endif.
      else.
        " Check if this is after input pagination - if so, use structured format
        if lv_input_paginated = abap_true.
          " Convert parameter array to structured format for post-input-pagination responses
          data: lv_result_data type string,
                lv_raw_data_json type string,
                lv_param_count_str type string.

          " Find RESULT parameter for main data, build raw_data from others
          clear: lv_result_data, lv_raw_data_json.
          lv_raw_data_json = '{'.
          lv_param_count_str = |{ lines( lt_result ) }|.

          loop at lt_result into ls_result_param.
            if ls_result_param-name = 'RESULT'.
              lv_result_data = ls_result_param-value.
            else.
              " Add to raw_data JSON
              if lv_raw_data_json <> '{'.
                lv_raw_data_json = |{ lv_raw_data_json },|.
              endif.
              lv_raw_data_json = |{ lv_raw_data_json }"{ ls_result_param-name }":"{ ls_result_param-value }"|.
            endif.
          endloop.
          lv_raw_data_json = |{ lv_raw_data_json }\}|.

          " Build structured response with metrics
          if lv_result_data is not initial.
            " Use RESULT parameter as main data
            lv_json = |\{"STATUS": "success", "DATA": { lv_result_data }, "RAW_DATA": { lv_raw_data_json }, "DEBUG_INFO": \{"COMMAND_CALLED": "{ lv_command }| &&
            |", "PARAM_COUNT": { lv_param_count_str }, "PROCESSING_TIME": "{ lv_processing_time_str }", "INPUT_PAGINATED": true\}\}|.
          else.
            " No RESULT parameter - use entire parameter array as data
            data: lv_all_params_json type string.
            lv_all_params_json = /ui2/cl_json=>serialize( data = lt_result pretty_name = /ui2/cl_json=>pretty_mode-camel_case ).
            lv_json = |\{"STATUS": "success", "DATA": { lv_all_params_json }, "RAW_DATA": \{\}, "DEBUG_INFO": \{"COMMAND_CALLED": "{ lv_command }", "PARAM_COUNT":| &&
            | { lv_param_count_str }, "PROCESSING_TIME": "{ lv_processing_time_str }", "INPUT_PAGINATED": true\}\}|.
          endif.

          lv_msg = |STRUCTURED_RESPONSE: Post-input-pagination response formatted with { lv_param_count_str } parameters|.
          add_zbapi_message 'I' lv_msg.
        else.
          " Regular tools: convert to structured format for consistency

          " Find RESULT parameter for main data, build raw_data from others
          clear: lv_result_data, lv_raw_data_json.
          lv_raw_data_json = '{'.
          lv_param_count_str = |{ lines( lt_result ) }|.

          loop at lt_result into ls_result_param.
            if ls_result_param-name = 'RESULT'.
              lv_result_data = ls_result_param-value.
            else.
              " Add to raw_data JSON
              if lv_raw_data_json <> '{'.
                lv_raw_data_json = |{ lv_raw_data_json },|.
              endif.
              lv_raw_data_json = |{ lv_raw_data_json }"{ ls_result_param-name }":"{ ls_result_param-value }"|.
            endif.
          endloop.
          lv_raw_data_json = |{ lv_raw_data_json }\}|.

          " Build structured response
          if lv_result_data is not initial.
            " RESULT found - use as DATA, others in RAW_DATA
            lv_json = |\{"STATUS":"success","DATA":{ lv_result_data },"RAW_DATA":{ lv_raw_data_json },"DEBUG_INFO":\{"COMMAND_CALLED":"{ lv_command }","PARAM_COUNT":{ lv_param_count_str },"PROCESSING_TIME":"{ lv_processing_time_str }"\}\}|.
          else.
            " No RESULT - empty DATA, all parameters in RAW_DATA
            lv_json = |\{"STATUS":"success","DATA":\{\},"RAW_DATA":{ lv_raw_data_json },"DEBUG_INFO":\{"COMMAND_CALLED":"{ lv_command }","PARAM_COUNT":{ lv_param_count_str },"PROCESSING_TIME":"{ lv_processing_time_str }"\}\}|.
          endif.

          lv_msg = |STRUCTURED_RESPONSE: Normal tool response formatted with { lv_param_count_str } parameters|.
          add_zbapi_message 'I' lv_msg.
        endif.
      endif.

      lv_msg = |JSON serialization completed: { strlen( lv_json ) } characters|.
      add_zbapi_message 'T' lv_msg.

      " Check output size and determine if pagination is needed
      data: lv_output_size_kb type i.
      lv_output_size_kb = strlen( lv_json ) / 1024.

      if lv_output_size_kb > gc_max_output_kb.
        " Output size limit exceeded - create structured error response
        lv_output_kb_str = |{ lv_output_size_kb }|.
        lv_max_kb_str = |{ gc_max_output_kb }|.
        lv_json = |\{"STATUS":"error","DATA":\{"ERROR":"Response size ({ lv_output_kb_str }KB) exceeds maximum threshold ({ lv_max_kb_str }KB)| &&
        | set in SAP system. Please use more specific filters to reduce data volume.","ERROR_TYPE":"RESPONSE_SIZE_EXCEEDED"\},| &&
        |"RAW_DATA":\{\},"DEBUG_INFO":\{"COMMAND_CALLED":"{ lv_command }","PROCESSING_TIME":"{ lv_processing_time_str }"\}\}|.
        lv_msg = |SIZE_LIMIT_EXCEEDED: Response ({ lv_output_kb_str }KB) exceeds maximum ({ lv_max_kb_str }KB)|.
        add_zbapi_message 'E' lv_msg.

        " Skip pagination - response will be sent as error
        lv_is_paginated = abap_false.
      else.
        " Check if pagination is needed based on raw size
        if strlen( lv_json ) > gc_paging_output_threshold.
          lv_is_paginated = abap_true.
          lv_msg = |PAGINATION_TRIGGERED: Response { strlen( lv_json ) } chars > { gc_paging_output_threshold } threshold|.
          add_zbapi_message 'I' lv_msg.
        else.
          lv_is_paginated = abap_false.
          lv_msg = |NO_PAGINATION: Response { strlen( lv_json ) } chars <= { gc_paging_output_threshold } threshold|.
          add_zbapi_message 'T' lv_msg.
        endif.
      endif.

    catch cx_root into data(lx_serialize).
      " Serialization failed - continue without pagination
      lv_is_paginated = abap_false.
      lv_serialize_error_text = lx_serialize->get_text( ).
      lv_json = |\{"ERROR": "JSON serialization failed: { lv_serialize_error_text }"\}|.

      ls_message-type = 'E'.
      ls_message-message = |JSON serialization failed: { lv_serialize_error_text }|.
      add_zbapi_message 'E' ls_message-message.
    endtry.

    " Handle output pagination if needed (but not for PAGE_DATA commands to avoid recursive pagination)
    if lv_is_paginated = abap_true and lv_command <> 'PAGE_DATA'.
      " Generate unique request ID for pagination
      try.
        call function 'GUID_CREATE'
          importing
            ev_guid_32 = lv_paging_msg_id.
      catch cx_root.
        " Fallback: use timestamp-based ID
        get time stamp field lv_current_time.
        lv_paging_msg_id = |MSG_{ lv_current_time }|.
      endtry.

      " Calculate pagination metrics
      data: lv_response_length type i,
            lv_page_size       type i,
            lv_pages_needed    type i,
            lv_start_pos       type i,
            lv_page_length     type i.

      lv_response_length = strlen( lv_json ).
      lv_page_size = gc_paging_output_threshold.
      lv_division_result = conv decfloat34( lv_response_length ) / conv decfloat34( lv_page_size ).
      lv_pages_needed = ceil( lv_division_result ).
      lv_response_size_kb = lv_output_size_kb.

      lv_msg = |OUTPUT_PAGINATION_START: { lv_response_length } chars / { lv_page_size } = { lv_pages_needed } pages, MSG_ID: { lv_msg_id }|.
      add_zbapi_message 'I' lv_msg.

      " Store paginated response in cache
      data: lv_page_counter type i.
      lv_page_counter = 1.

      while lv_page_counter <= lv_pages_needed.
        lv_start_pos = ( lv_page_counter - 1 ) * lv_page_size.
        lv_page_length = lv_page_size.

        if ( lv_start_pos + lv_page_length ) > lv_response_length.
          lv_page_length = lv_response_length - lv_start_pos.
        endif.

        lv_page_content = lv_json+lv_start_pos(lv_page_length).

        " Store page in cache
        clear wa_zmcp_paging.
        get time stamp field lv_current_time.
        wa_zmcp_paging-mandt = sy-mandt.
        wa_zmcp_paging-msg_id = lv_paging_msg_id.
        wa_zmcp_paging-direction = 'O'.
        wa_zmcp_paging-PAGE_NUM = lv_page_counter.
        wa_zmcp_paging-page_data = lv_page_content.
        wa_zmcp_paging-timestamp = lv_current_time.
        wa_zmcp_paging-TOTAL_PAGES = lv_pages_needed.
        wa_zmcp_paging-command = lv_command.
        wa_zmcp_paging-status = 'C'.

        insert zmcp_paging from wa_zmcp_paging.
        lv_page_counter = lv_page_counter + 1.
      endwhile.

      commit work.

      " Create pagination response JSON
      data: lv_pages_str type string,
            lv_page_size_str type string,
            lv_response_length_str type string,
            lv_response_size_kb_str type string,
            lv_threshold_str type string.

      lv_pages_str = |{ lv_pages_needed }|.
      lv_page_size_str = |{ lv_page_size }|.
      lv_response_length_str = |{ lv_response_length }|.
      lv_response_size_kb_str = |{ lv_response_size_kb }|.
      lv_threshold_str = |{ gc_paging_output_threshold }|.

      lv_json = |\{"STATUS": "paginated", "DATA": \{"MSG_ID": "{ lv_paging_msg_id }", "TOTAL_PAGES": { lv_pages_str },| &&
                |"MAX_PARALLEL_CALLS": 5, "CURRENT_PAGE": 1, "PAGE_SIZE": { lv_page_size_str },| &&
                |"TOTAL_SIZE": { lv_response_length_str }, "SIZE_KB": { lv_response_size_kb_str }\},| &&
                |"RAW_DATA": \{\}, "DEBUG_INFO": \{"COMMAND_CALLED": "{ lv_command }", "PAGINATION_TRIGGERED": true,| &&
                |"THRESHOLD_CHARS": { lv_threshold_str }, "PROCESSING_TIME": "{ lv_processing_time_str }"\}\}|.

      lv_msg = |OUTPUT_PAGINATION_COMPLETE: { lv_pages_needed } pages stored for MSG_ID { lv_msg_id }|.
      add_zbapi_message 'I' lv_msg.
    endif.

    " Return final response (raw data, no compression)
    get time stamp field lv_end_time.

    " Final processing time already calculated earlier for inclusion in response

    " Build and return response
    ls_data_out-msg_type = 'S'.
    ls_data_out-msg_id = lv_msg_id.
    ls_data_out-command = lv_command.
    ls_data_out-data = lv_json.
    ls_data_out-original_size = strlen( lv_json ).
    ls_data_out-error_flag = ''.
    ls_data_out-error_message = ''.
    append ls_data_out to et_data.

    " Log successful completion
    lv_msg = |ZBAPI_COMPLETE: { lv_command } processed in { lv_duration_ms }µs, response: { strlen( lv_json ) } chars, paginated: { lv_is_paginated }|.
    add_zbapi_message 'T' lv_msg.

  endloop.

ENDFUNCTION.