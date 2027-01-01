*&---------------------------------------------------------------------*
*& ZCL_SAPFEVER_MCP_HTTP -- on-prem HTTP handler
*&---------------------------------------------------------------------*
*& ICF handler for the SAPFEVER HTTP wire contract, protocol_version 1
*& (docs/backend.md).
*& Serves handshake and execute only. Tools are classes ZCL_SF_* that
*& implement ZIF_SAPFEVER_TOOL; tool authoring (create, update, validate,
*& delete) is done by the client over ADT, not through this service.
*&
*& All wire rules live in ZCL_SAPFEVER_TOOL_RUNNER (shared). This class only does what is classic-ABAP specific: ICF request
*& and response, /ui2/cl_json parsing, and the on-prem identity values.
*&
*& Needs /UI2/CL_JSON, ABAP 7.40 syntax.
*&---------------------------------------------------------------------*
CLASS zcl_sapfever_mcp_http DEFINITION
  PUBLIC
  FINAL
  CREATE PUBLIC.

  PUBLIC SECTION.
    INTERFACES if_http_extension.

  PRIVATE SECTION.
    TYPES:
      BEGIN OF ty_target,
        kind TYPE string,
        name TYPE string,
      END OF ty_target,
      BEGIN OF ty_request,
        op               TYPE string,
        protocol_version TYPE i,
        debug            TYPE abap_bool,
        target           TYPE ty_target,
        params           TYPE zcl_sapfever_tool_runner=>tt_wire_params,
      END OF ty_request.

    METHODS send
      IMPORTING io_server TYPE REF TO if_http_server
                is_http   TYPE zcl_sapfever_tool_runner=>ty_http.
ENDCLASS.



CLASS zcl_sapfever_mcp_http IMPLEMENTATION.

  METHOD if_http_extension~handle_request.
    DATA(lo_runner) = NEW zcl_sapfever_tool_runner( ).
    DATA(lv_request_id) = server->request->get_header_field( 'x-sapf-request-id' ).
    DATA ls_request TYPE ty_request.

    TRY.
        " ---- method --------------------------------------------------------
        DATA(lv_method) = to_upper( server->request->get_header_field( '~request_method' ) ).
        IF lv_method <> 'POST'.
          server->response->set_header_field( name = 'Allow' value = 'POST' ).
          send( io_server = server
                is_http   = lo_runner->error_response( iv_status = 405 iv_reason = 'Method Not Allowed'
                                                       iv_code = 'METHOD_NOT_ALLOWED'
                                                       iv_message = |Only POST is supported, got { lv_method }.|
                                                       iv_request_id = lv_request_id ) ).
          RETURN.
        ENDIF.

        " ---- size ---------------------------------------------------------
        DATA(lv_len_text) = server->request->get_header_field( 'content-length' ).
        IF lv_len_text IS NOT INITIAL AND lv_len_text CO '0123456789'.
          DATA lv_len TYPE i.
          lv_len = lv_len_text.
          IF lv_len > zcl_sapfever_tool_runner=>gc_max_request_kb * 1024.
            send( io_server = server
                  is_http   = lo_runner->error_response( iv_status = 413 iv_reason = 'Payload Too Large'
                                                         iv_code = 'REQUEST_TOO_LARGE'
                                                         iv_message = |The request is larger than { zcl_sapfever_tool_runner=>gc_max_request_kb } KB.|
                                                         iv_request_id = lv_request_id ) ).
            RETURN.
          ENDIF.
        ENDIF.

        " ---- body ---------------------------------------------------------
        DATA(lv_body) = server->request->get_cdata( ).
        IF lv_body IS INITIAL.
          send( io_server = server
                is_http   = lo_runner->error_response( iv_status = 400 iv_reason = 'Bad Request'
                                                       iv_code = 'BAD_REQUEST' iv_message = 'Empty request body.'
                                                       iv_request_id = lv_request_id ) ).
          RETURN.
        ENDIF.
        TRY.
            /ui2/cl_json=>deserialize( EXPORTING json = lv_body CHANGING data = ls_request ).
          CATCH cx_root INTO DATA(lx_json).
            send( io_server = server
                  is_http   = lo_runner->error_response( iv_status = 400 iv_reason = 'Bad Request'
                                                         iv_code = 'BAD_REQUEST'
                                                         iv_message = |Request body is not valid JSON: { lx_json->get_text( ) }|
                                                         iv_request_id = lv_request_id ) ).
            RETURN.
        ENDTRY.
        IF ls_request-op IS INITIAL.
          send( io_server = server
                is_http   = lo_runner->error_response( iv_status = 400 iv_reason = 'Bad Request'
                                                       iv_code = 'BAD_REQUEST' iv_message = 'Field "op" is missing.'
                                                       iv_request_id = lv_request_id ) ).
          RETURN.
        ENDIF.

        " ---- identity (on-prem) ---------------------------------------------
        DATA ls_identity TYPE zcl_sapfever_tool_runner=>ty_identity.
        ls_identity-system_type  = 'onprem'.
        ls_identity-sid          = sy-sysid.
        ls_identity-client       = sy-mandt.
        ls_identity-sap_user     = sy-uname.
        ls_identity-abap_release = sy-saprl.

        " Optional: list deployed tool classes (resources are tool classes too) for the handshake. SEOMETAREL holds
        " the implements-interface relations (refclsname = the interface; RELTYPE 1, VERSION 1
        " verified on one test system). Inactive versions can appear, so the runner re-checks each
        " class by RTTI. If a SELECT fails, the list is null.
        IF to_lower( ls_request-op ) = 'handshake'.
          DATA lt_candidates TYPE STANDARD TABLE OF seoclsname WITH DEFAULT KEY.
          DATA lt_candidate_names TYPE string_table.
          TRY.
              SELECT clsname FROM seometarel
                INTO TABLE lt_candidates
                UP TO 1000 ROWS
                WHERE refclsname = 'ZIF_SAPFEVER_TOOL'
                  AND clsname LIKE 'ZCL\_SF\_%' ESCAPE '\'.
              LOOP AT lt_candidates INTO DATA(lv_clsname).
                APPEND CONV string( lv_clsname ) TO lt_candidate_names.
              ENDLOOP.
              lo_runner->filter_classes( EXPORTING it_candidates = lt_candidate_names
                                                   iv_interface  = zcl_sapfever_tool_runner=>gc_tool_interface
                                         IMPORTING et_classes    = ls_identity-tool_classes
                                                   ev_truncated  = ls_identity-tool_classes_truncated ).
              ls_identity-tool_classes_listed = abap_true.
            CATCH cx_root.
              CLEAR ls_identity-tool_classes_listed.
          ENDTRY.
        ENDIF.

        send( io_server = server
              is_http   = lo_runner->process( iv_op         = to_lower( ls_request-op )
                                              iv_kind       = ls_request-target-kind
                                              iv_name       = ls_request-target-name
                                              it_params     = ls_request-params
                                              iv_debug      = ls_request-debug
                                              iv_request_id = lv_request_id
                                              is_identity   = ls_identity ) ).

      CATCH cx_root INTO DATA(lx_root).
        " A handler bug, not a tool failure
        send( io_server = server
              is_http   = lo_runner->error_response( iv_status = 500 iv_reason = 'Internal Server Error'
                                                     iv_code = 'INTERNAL_ERROR'
                                                     iv_message = |Handler error: { lx_root->get_text( ) }|
                                                     iv_request_id = lv_request_id ) ).
    ENDTRY.
  ENDMETHOD.


  METHOD send.
    io_server->response->set_status( code = is_http-status reason = is_http-reason ).
    io_server->response->set_header_field( name = 'Content-Type' value = 'application/json; charset=utf-8' ).
    io_server->response->set_header_field( name = 'Cache-Control' value = 'no-store' ).
    io_server->response->set_cdata( data = is_http-body ).
  ENDMETHOD.

ENDCLASS.
