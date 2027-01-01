"! <p class="shorttext synchronized">SAPFEVER HTTP service handler, Public Edition (v2)</p>
"! Handler of the HTTP service ZSAPFEVER_MCP on S/4HANA Cloud Public Edition
"! (ABAP for Cloud Development, IF_HTTP_SERVICE_EXTENSION). Serves handshake
"! and execute only; wire rules live in ZCL_SAPFEVER_TOOL_RUNNER, shared with
"! the on-prem handler. Tool classes ZCL_SF_* implement ZIF_SAPFEVER_TOOL and
"! are deployed by a developer in the dev tenant (a communication user cannot
"! create classes: SAP rejects S_DEVELOP in a communication scenario).
"!
"! Identity: sy-sysid, sy-mandt, sy-uname, tenant id and
"! the tenant UI host from XCO. Never calls get_guid( )->value (dumps past
"! CATCH cx_root) or the global-account / subaccount getters (empty).
"!
"! Request parsing uses the released XCO JSON API.
CLASS zcl_sapfever_mcp_http_pub DEFINITION
  PUBLIC
  FINAL
  CREATE PUBLIC.

  PUBLIC SECTION.
    INTERFACES if_http_service_extension.

  PRIVATE SECTION.
    TYPES:
      BEGIN OF ty_target,
        kind TYPE string,
        name TYPE string,
      END OF ty_target,
      "! debug is detected from the raw text, because a JSON boolean into
      "! an ABAP field is not verified here
      BEGIN OF ty_request,
        op               TYPE string,
        protocol_version TYPE i,
        target           TYPE ty_target,
        params           TYPE zcl_sapfever_tool_runner=>tt_wire_params,
      END OF ty_request.

    METHODS send
      IMPORTING io_response TYPE REF TO if_web_http_response
                is_http     TYPE zcl_sapfever_tool_runner=>ty_http.
ENDCLASS.



CLASS zcl_sapfever_mcp_http_pub IMPLEMENTATION.

  METHOD if_http_service_extension~handle_request.
    DATA(lo_runner) = NEW zcl_sapfever_tool_runner( ).
    DATA lv_request_id TYPE string.
    DATA ls_request TYPE ty_request.

    TRY.
        lv_request_id = request->get_header_field( `x-sapf-request-id` ).

        DATA(lv_method) = to_upper( request->get_method( ) ).
        IF lv_method <> 'POST'.
          send( io_response = response
                is_http     = lo_runner->error_response( iv_status = 405 iv_reason = 'Method Not Allowed'
                                                         iv_code = 'METHOD_NOT_ALLOWED'
                                                         iv_message = |Only POST is supported, got { lv_method }.|
                                                         iv_request_id = lv_request_id ) ).
          RETURN.
        ENDIF.

        DATA(lv_body) = request->get_text( ).
        IF lv_body IS INITIAL.
          send( io_response = response
                is_http     = lo_runner->error_response( iv_status = 400 iv_reason = 'Bad Request'
                                                         iv_code = 'BAD_REQUEST' iv_message = 'Empty request body.'
                                                         iv_request_id = lv_request_id ) ).
          RETURN.
        ENDIF.
        IF strlen( lv_body ) > zcl_sapfever_tool_runner=>gc_max_request_kb * 1024.
          send( io_response = response
                is_http     = lo_runner->error_response( iv_status = 413 iv_reason = 'Payload Too Large'
                                                         iv_code = 'REQUEST_TOO_LARGE'
                                                         iv_message = |The request is larger than { zcl_sapfever_tool_runner=>gc_max_request_kb } KB.|
                                                         iv_request_id = lv_request_id ) ).
          RETURN.
        ENDIF.

        TRY.
            xco_cp_json=>data->from_string( lv_body )->write_to( REF #( ls_request ) ).
          CATCH cx_root INTO DATA(lx_json).
            send( io_response = response
                  is_http     = lo_runner->error_response( iv_status = 400 iv_reason = 'Bad Request'
                                                           iv_code = 'BAD_REQUEST'
                                                           iv_message = |Request body could not be read as JSON: { lx_json->get_text( ) }|
                                                           iv_request_id = lv_request_id ) ).
            RETURN.
        ENDTRY.
        IF ls_request-op IS INITIAL.
          send( io_response = response
                is_http     = lo_runner->error_response( iv_status = 400 iv_reason = 'Bad Request'
                                                         iv_code = 'BAD_REQUEST' iv_message = 'Field "op" is missing.'
                                                         iv_request_id = lv_request_id ) ).
          RETURN.
        ENDIF.

        " ---- identity (Public) -----------------------------------------------
        DATA ls_identity TYPE zcl_sapfever_tool_runner=>ty_identity.
        ls_identity-system_type = 'public'.
        ls_identity-sid         = sy-sysid.
        ls_identity-client      = sy-mandt.
        ls_identity-sap_user    = sy-uname.
        IF to_lower( ls_request-op ) = 'handshake'.
          TRY.
              DATA(lo_tenant) = xco_cp=>current->tenant( ).
              ls_identity-tenant_id = lo_tenant->get_id( ).
              ls_identity-tenant_host = lo_tenant->get_url( xco_cp_tenant=>url_type->ui )->get_host( ).
            CATCH cx_root.
              " leave the tenant values empty; the other identity fields still go out
          ENDTRY.

          " Optional: list deployed tool classes. Released XCO call from SAP's
          " cheat sheet (22_Released_ABAP_Classes): interface->implementations->all
          " ->get_names( ). Unverified on this tenant: if it fails, the list is null.
          TRY.
              DATA lt_candidates TYPE string_table.
              LOOP AT xco_cp_abap=>interface( 'ZIF_SAPFEVER_TOOL' )->implementations->all->get_names( ) INTO DATA(lv_impl).
                APPEND CONV string( lv_impl ) TO lt_candidates.
              ENDLOOP.
              lo_runner->filter_classes( EXPORTING it_candidates = lt_candidates
                                                   iv_interface  = zcl_sapfever_tool_runner=>gc_tool_interface
                                         IMPORTING et_classes    = ls_identity-tool_classes
                                                   ev_truncated  = ls_identity-tool_classes_truncated ).
              ls_identity-tool_classes_listed = abap_true.
            CATCH cx_root.
              CLEAR ls_identity-tool_classes_listed.
          ENDTRY.
        ENDIF.

        send( io_response = response
              is_http     = lo_runner->process(
                              iv_op         = to_lower( ls_request-op )
                              iv_kind       = ls_request-target-kind
                              iv_name       = ls_request-target-name
                              it_params     = ls_request-params
                              iv_debug      = xsdbool( contains( val = lv_body sub = `"debug":true` ) )
                              iv_request_id = lv_request_id
                              is_identity   = ls_identity ) ).

      CATCH cx_root INTO DATA(lx_root).
        send( io_response = response
              is_http     = lo_runner->error_response( iv_status = 500 iv_reason = 'Internal Server Error'
                                                       iv_code = 'INTERNAL_ERROR'
                                                       iv_message = `Handler error.`
                                                       iv_request_id = lv_request_id ) ).
    ENDTRY.
  ENDMETHOD.


  METHOD send.
    TRY.
        io_response->set_status( i_code = is_http-status i_reason = is_http-reason ).
        io_response->set_header_field( i_name = `Content-Type` i_value = `application/json; charset=utf-8` ).
        io_response->set_header_field( i_name = `Cache-Control` i_value = `no-store` ).
        io_response->set_text( is_http-body ).
      CATCH cx_root.
        " nothing more to do without risking a dump
    ENDTRY.
  ENDMETHOD.

ENDCLASS.
