"! <p class="shorttext synchronized">SAPFEVER HTTP runner</p>
"! Shared by the HTTP handlers. Holds everything that
"! does not depend on the HTTP framework or the JSON library: the wire rules for
"! handshake and execute, the class-name gate, the
"! "implements ZIF_SAPFEVER_TOOL" check, the dynamic CREATE OBJECT, and the JSON
"! output by string templates.
"!
"! Written for ABAP 7.40 or later. Needs string templates and ESCAPE( ... FORMAT ).
"! If the target system is older than 7.40 this class is NOT usable there;
"! copy it and downgrade the syntax instead.
CLASS zcl_sapfever_tool_runner DEFINITION
  PUBLIC
  FINAL
  CREATE PUBLIC.

  PUBLIC SECTION.
    CONSTANTS:
      gc_protocol_version TYPE i VALUE 1,
      gc_backend_version  TYPE string VALUE '2.0.0',
      gc_class_prefix     TYPE string VALUE 'ZCL_SF_',
      gc_tool_interface   TYPE string VALUE 'ZIF_SAPFEVER_TOOL',
      gc_max_tool_classes TYPE i VALUE 200,
      gc_max_request_kb   TYPE i VALUE 2000,
      gc_max_response_kb  TYPE i VALUE 15360.

    TYPES:
      "! Identity values the handler fills, because the source differs per edition
      BEGIN OF ty_identity,
        system_type  TYPE string,   " onprem | public
        sid          TYPE string,
        client       TYPE string,
        sap_user     TYPE string,
        abap_release TYPE string,   " empty on Public
        tenant_id    TYPE string,   " empty on-prem
        tenant_host  TYPE string,   " empty on-prem
        "! Deployed ZCL_SF_* classes implementing ZIF_SAPFEVER_TOOL. Optional:
        "! the handler sets tool_classes_listed only when it could read the list.
        tool_classes           TYPE string_table,
        tool_classes_listed    TYPE abap_bool,
        tool_classes_truncated TYPE abap_bool,
      END OF ty_identity,

      BEGIN OF ty_wire_param,
        name  TYPE string,
        value TYPE string,
      END OF ty_wire_param,
      tt_wire_params TYPE STANDARD TABLE OF ty_wire_param WITH DEFAULT KEY,

      "! What the handler hands back to the HTTP framework
      BEGIN OF ty_http,
        status TYPE i,
        reason TYPE string,
        body   TYPE string,
      END OF ty_http.

    "! Process one parsed request and return status, reason and JSON body.
    "! @parameter iv_op         | handshake | execute (lower case)
    "! @parameter iv_kind       | target.kind
    "! @parameter iv_name       | target.name
    "! @parameter it_params     | request params
    "! @parameter iv_debug      | true = also return I/T/D/P messages
    "! @parameter iv_request_id | echoed as request_id
    "! @parameter is_identity   | filled by the handler
    METHODS process
      IMPORTING iv_op         TYPE string
                iv_kind       TYPE string OPTIONAL
                iv_name       TYPE string OPTIONAL
                it_params     TYPE tt_wire_params OPTIONAL
                iv_debug      TYPE abap_bool OPTIONAL
                iv_request_id TYPE string OPTIONAL
                is_identity   TYPE ty_identity
      RETURNING VALUE(rs_http) TYPE ty_http.

    "! Keeps only classes that start with ZCL_SF_, exist and implement the
    "! interface (checked by RTTI, so inactive classes drop out), sorted and
    "! capped at gc_max_tool_classes. Used by both handlers for the handshake.
    METHODS filter_classes
      IMPORTING it_candidates  TYPE string_table
                iv_interface   TYPE string
      EXPORTING et_classes     TYPE string_table
                ev_truncated   TYPE abap_bool.

    "! Error response with the contract's error object. For handler-level
    "! failures (bad JSON, wrong method, too large) before process( ) is reached.
    METHODS error_response
      IMPORTING iv_status      TYPE i
                iv_reason      TYPE string
                iv_code        TYPE string
                iv_message     TYPE string
                iv_request_id  TYPE string OPTIONAL
      RETURNING VALUE(rs_http) TYPE ty_http.

  PRIVATE SECTION.
    METHODS handshake
      IMPORTING is_identity    TYPE ty_identity
                iv_request_id  TYPE string
      RETURNING VALUE(rs_http) TYPE ty_http.

    METHODS execute
      IMPORTING iv_kind        TYPE string
                iv_name        TYPE string
                it_params      TYPE tt_wire_params
                iv_debug       TYPE abap_bool
                iv_request_id  TYPE string
      RETURNING VALUE(rs_http) TYPE ty_http.

    METHODS jstr
      IMPORTING iv_text        TYPE string
      RETURNING VALUE(rv_json) TYPE string.

    METHODS message_json
      IMPORTING it_messages    TYPE zif_sapfever_tool=>tt_messages
                iv_debug       TYPE abap_bool
      EXPORTING ev_json        TYPE string
                ev_has_error   TYPE abap_bool.

    METHODS result_json
      IMPORTING it_result      TYPE ztt_zmcp_params
      RETURNING VALUE(rv_json) TYPE string.

    METHODS implements_interface
      IMPORTING iv_name          TYPE string
                iv_interface     TYPE string
      EXPORTING ev_found         TYPE abap_bool
                ev_implements    TYPE abap_bool.
ENDCLASS.



CLASS zcl_sapfever_tool_runner IMPLEMENTATION.

  METHOD process.
    CASE iv_op.
      WHEN 'handshake'.
        rs_http = handshake( is_identity = is_identity iv_request_id = iv_request_id ).
      WHEN 'execute'.
        rs_http = execute( iv_kind       = iv_kind
                           iv_name       = iv_name
                           it_params     = it_params
                           iv_debug      = iv_debug
                           iv_request_id = iv_request_id ).
      WHEN 'create' OR 'update' OR 'validate'.
        rs_http = error_response( iv_status = 501 iv_reason = 'Not Implemented'
                                  iv_code = 'CAPABILITY_UNAVAILABLE'
                                  iv_message = |Operation { iv_op } is not served over HTTP. Tools are created over ADT.|
                                  iv_request_id = iv_request_id ).
      WHEN OTHERS.
        rs_http = error_response( iv_status = 400 iv_reason = 'Bad Request'
                                  iv_code = 'UNKNOWN_OP'
                                  iv_message = |Unknown op "{ iv_op }". Use handshake or execute.|
                                  iv_request_id = iv_request_id ).
    ENDCASE.
  ENDMETHOD.


  METHOD handshake.
    DATA(lv_create_via) = COND string( WHEN is_identity-system_type = 'public' THEN 'manual' ELSE 'adt' ).
    DATA(lv_reason)     = COND string( WHEN is_identity-system_type = 'public'
                                       THEN `"COMM_USER_NO_S_DEVELOP"` ELSE `null` ).

    DATA(lv_data) =
      |\{"protocol_version":{ gc_protocol_version },| &&
      |"backend_version":{ jstr( gc_backend_version ) },| &&
      |"system_type":{ jstr( is_identity-system_type ) },| &&
      |"sid":{ jstr( is_identity-sid ) },| &&
      |"client":{ jstr( is_identity-client ) },| &&
      |"sap_user":{ jstr( is_identity-sap_user ) },| &&
      |"abap_release":{ jstr( is_identity-abap_release ) },| &&
      |"tenant_id":{ COND string( WHEN is_identity-tenant_id IS INITIAL THEN `null` ELSE jstr( is_identity-tenant_id ) ) },| &&
      |"tenant_host":{ COND string( WHEN is_identity-tenant_host IS INITIAL THEN `null` ELSE jstr( is_identity-tenant_host ) ) },| &&
      |"capabilities":\{"execute_program":false,"execute_class":true,| &&
      |"create":false,"update":false,"validate":false,"delete":false,| &&
      |"create_via":{ jstr( lv_create_via ) },"create_blocked_reason":{ lv_reason }\},| &&
      |"limits":\{"max_request_kb":{ gc_max_request_kb },"max_response_kb":{ gc_max_response_kb }\},| &&
      |"namespaces":\{"program_prefix":null,"class_prefix":{ jstr( gc_class_prefix ) }\}\}|.

    " tool_classes: null when the handler could not read the list
    DATA(lv_tool_classes) = `null`.
    IF is_identity-tool_classes_listed = abap_true.
      lv_tool_classes = `[`.
      DATA(lv_first) = abap_true.
      LOOP AT is_identity-tool_classes INTO DATA(lv_class).
        IF lv_first = abap_false.
          lv_tool_classes = lv_tool_classes && `,`.
        ENDIF.
        lv_first = abap_false.
        lv_tool_classes = lv_tool_classes && jstr( lv_class ).
      ENDLOOP.
      lv_tool_classes = lv_tool_classes && `]`.
    ENDIF.
    lv_data = substring( val = lv_data len = strlen( lv_data ) - 1 ) &&
              |,"tool_classes":{ lv_tool_classes },"tool_classes_truncated":| &&
              |{ COND string( WHEN is_identity-tool_classes_truncated = abap_true THEN `true` ELSE `false` ) }\}|.

    rs_http-status = 200.
    rs_http-reason = 'OK'.
    rs_http-body   = |\{"success":true,"protocol_version":{ gc_protocol_version },| &&
                     |"request_id":{ jstr( iv_request_id ) },"data":{ lv_data },"messages":[]\}|.
  ENDMETHOD.


  METHOD execute.
    " ---- kind -------------------------------------------------------------
    IF to_lower( iv_kind ) <> 'class'.
      rs_http = error_response( iv_status = 501 iv_reason = 'Not Implemented'
                                iv_code = 'TARGET_KIND_NOT_SUPPORTED'
                                iv_message = |Target kind "{ iv_kind }" is not supported; HTTP tools are classes (kind "class").|
                                iv_request_id = iv_request_id ).
      RETURN.
    ENDIF.

    " ---- name gate: ZCL_SF_*, valid characters, 30 characters at most --------
    DATA(lv_name) = to_upper( iv_name ).
    IF lv_name IS INITIAL OR strlen( lv_name ) > 30
       OR lv_name CN 'ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_'.
      rs_http = error_response( iv_status = 400 iv_reason = 'Bad Request'
                                iv_code = 'BAD_REQUEST'
                                iv_message = 'target.name is missing or is not a valid class name.'
                                iv_request_id = iv_request_id ).
      RETURN.
    ENDIF.
    IF strlen( lv_name ) <= strlen( gc_class_prefix ) OR lv_name(7) <> gc_class_prefix.
      rs_http = error_response( iv_status = 403 iv_reason = 'Forbidden'
                                iv_code = 'TARGET_NOT_ALLOWED'
                                iv_message = |Class { lv_name } is not allowed; only { gc_class_prefix }* classes can run over HTTP.|
                                iv_request_id = iv_request_id ).
      RETURN.
    ENDIF.

    " ---- params -------------------------------------------------------------
    DATA lt_params TYPE ztt_zmcp_params.
    LOOP AT it_params ASSIGNING FIELD-SYMBOL(<ls_param>).
      IF <ls_param>-name IS INITIAL OR strlen( <ls_param>-name ) > 30.
        rs_http = error_response( iv_status = 400 iv_reason = 'Bad Request'
                                  iv_code = 'BAD_REQUEST'
                                  iv_message = |Parameter name "{ <ls_param>-name }" is empty or longer than 30 characters.|
                                  iv_request_id = iv_request_id ).
        RETURN.
      ENDIF.
      APPEND VALUE #( name = <ls_param>-name value = <ls_param>-value ) TO lt_params.
    ENDLOOP.

    " ---- exists, and implements the interface -----------------------------------
    implements_interface( EXPORTING iv_name = lv_name iv_interface = gc_tool_interface
                          IMPORTING ev_found = DATA(lv_found) ev_implements = DATA(lv_implements) ).
    IF lv_found = abap_false.
      rs_http = error_response( iv_status = 404 iv_reason = 'Not Found'
                                iv_code = 'TARGET_NOT_FOUND'
                                iv_message = |Class { lv_name } does not exist on this system.|
                                iv_request_id = iv_request_id ).
      RETURN.
    ENDIF.
    IF lv_implements = abap_false.
      rs_http = error_response( iv_status = 501 iv_reason = 'Not Implemented'
                                iv_code = 'TARGET_KIND_NOT_SUPPORTED'
                                iv_message = |Class { lv_name } does not implement { gc_tool_interface }.|
                                iv_request_id = iv_request_id ).
      RETURN.
    ENDIF.

    " ---- run ----------------------------------------------------------------
    DATA lo_tool     TYPE REF TO zif_sapfever_tool.
    DATA lt_result   TYPE ztt_zmcp_params.
    DATA lt_messages TYPE zif_sapfever_tool=>tt_messages.
    DATA lv_class    TYPE string.
    lv_class = lv_name.

    TRY.
        CREATE OBJECT lo_tool TYPE (lv_class).
        lo_tool->execute( EXPORTING it_params   = lt_params
                          IMPORTING et_result   = lt_result
                                    et_messages = lt_messages ).
      CATCH cx_root INTO DATA(lx_tool).
        " Catchable failure inside the tool: 200, success false, an E line
        APPEND VALUE #( type = 'E' message = |Tool { lv_name } raised { cl_abap_classdescr=>get_class_name( lx_tool ) }: { lx_tool->get_text( ) }| )
               TO lt_messages.
    ENDTRY.

    message_json( EXPORTING it_messages = lt_messages iv_debug = iv_debug
                  IMPORTING ev_json = DATA(lv_messages) ev_has_error = DATA(lv_error) ).

    DATA(lv_body) =
      |\{"success":{ COND string( WHEN lv_error = abap_true THEN `false` ELSE `true` ) },| &&
      |"protocol_version":{ gc_protocol_version },| &&
      |"request_id":{ jstr( iv_request_id ) },| &&
      |"result":{ result_json( lt_result ) },| &&
      |"messages":{ lv_messages }\}|.

    IF strlen( lv_body ) > gc_max_response_kb * 1024.
      rs_http = error_response( iv_status = 422 iv_reason = 'Unprocessable Entity'
                                iv_code = 'RESPONSE_TOO_LARGE'
                                iv_message = |The result is larger than { gc_max_response_kb } KB. Narrow the query.|
                                iv_request_id = iv_request_id ).
      RETURN.
    ENDIF.

    rs_http-status = 200.
    rs_http-reason = 'OK'.
    rs_http-body   = lv_body.
  ENDMETHOD.


  METHOD filter_classes.
    CLEAR: et_classes, ev_truncated.
    DATA lt_sorted TYPE string_table.
    LOOP AT it_candidates INTO DATA(lv_candidate).
      DATA(lv_name) = to_upper( lv_candidate ).
      IF strlen( lv_name ) <= strlen( gc_class_prefix ) OR lv_name(7) <> gc_class_prefix.
        CONTINUE.
      ENDIF.
      implements_interface( EXPORTING iv_name = lv_name iv_interface = iv_interface
                            IMPORTING ev_found = DATA(lv_found) ev_implements = DATA(lv_implements) ).
      IF lv_found = abap_true AND lv_implements = abap_true.
        APPEND lv_name TO lt_sorted.
      ENDIF.
    ENDLOOP.
    SORT lt_sorted.
    DELETE ADJACENT DUPLICATES FROM lt_sorted.
    LOOP AT lt_sorted INTO DATA(lv_class).
      IF lines( et_classes ) >= gc_max_tool_classes.
        ev_truncated = abap_true.
        EXIT.
      ENDIF.
      APPEND lv_class TO et_classes.
    ENDLOOP.
  ENDMETHOD.


  METHOD error_response.
    rs_http-status = iv_status.
    rs_http-reason = iv_reason.
    rs_http-body   = |\{"success":false,"protocol_version":{ gc_protocol_version },| &&
                     |"request_id":{ jstr( iv_request_id ) },| &&
                     |"error":\{"code":{ jstr( iv_code ) },"message":{ jstr( iv_message ) }\}\}|.
  ENDMETHOD.


  METHOD implements_interface.
    ev_found      = abap_false.
    ev_implements = abap_false.
    " describe_by_name raises the CLASSIC exception TYPE_NOT_FOUND; CATCH cx_root does
    " not catch it and an unhandled one dumps (HTTP 500 HTML).
    DATA lo_type TYPE REF TO cl_abap_typedescr.
    cl_abap_typedescr=>describe_by_name( EXPORTING  p_name      = iv_name
                                         RECEIVING  p_descr_ref = lo_type
                                         EXCEPTIONS type_not_found = 1
                                                    OTHERS         = 2 ).
    IF sy-subrc <> 0 OR lo_type IS NOT BOUND.
      RETURN.
    ENDIF.
    TRY.
        DATA(lo_descr) = CAST cl_abap_classdescr( lo_type ).
        ev_found = abap_true.
        LOOP AT lo_descr->interfaces ASSIGNING FIELD-SYMBOL(<ls_interface>).
          IF <ls_interface>-name = iv_interface.
            ev_implements = abap_true.
            RETURN.
          ENDIF.
        ENDLOOP.
      CATCH cx_root.
        " not found, or not a class
    ENDTRY.
  ENDMETHOD.


  METHOD jstr.
    rv_json = |"{ escape( val = iv_text format = cl_abap_format=>e_json_string ) }"|.
  ENDMETHOD.


  METHOD result_json.
    rv_json = `[`.
    DATA(lv_first) = abap_true.
    LOOP AT it_result ASSIGNING FIELD-SYMBOL(<ls_row>).
      IF lv_first = abap_false.
        rv_json = rv_json && `,`.
      ENDIF.
      lv_first = abap_false.
      rv_json = rv_json && |\{"name":{ jstr( CONV #( <ls_row>-name ) ) },"value":{ jstr( <ls_row>-value ) }\}|.
    ENDLOOP.
    rv_json = rv_json && `]`.
  ENDMETHOD.


  METHOD message_json.
    ev_json = `[`.
    ev_has_error = abap_false.
    DATA(lv_first) = abap_true.
    LOOP AT it_messages ASSIGNING FIELD-SYMBOL(<ls_message>).
      " BAPIRET2-style rows: E, A and X are errors; W and S show; I, T, D, P only with debug
      DATA(lv_type) = to_upper( CONV string( <ls_message>-type ) ).
      IF lv_type IS INITIAL.
        lv_type = `I`.
      ENDIF.
      IF lv_type = `A` OR lv_type = `X`.
        lv_type = `E`.
      ENDIF.
      IF lv_type = `E`.
        ev_has_error = abap_true.
      ENDIF.
      IF ( lv_type = `I` OR lv_type = `T` OR lv_type = `D` OR lv_type = `P` ) AND iv_debug = abap_false.
        CONTINUE.
      ENDIF.
      IF lv_first = abap_false.
        ev_json = ev_json && `,`.
      ENDIF.
      lv_first = abap_false.
      ev_json = ev_json && |\{"type":{ jstr( lv_type ) },"text":{ jstr( condense( CONV string( <ls_message>-message ) ) ) }|.
      IF <ls_message>-id IS NOT INITIAL.
        ev_json = ev_json && |,"id":{ jstr( CONV #( <ls_message>-id ) ) },"number":{ jstr( CONV #( <ls_message>-number ) ) }|.
      ENDIF.
      ev_json = ev_json && `}`.
    ENDLOOP.
    ev_json = ev_json && `]`.
  ENDMETHOD.

ENDCLASS.
