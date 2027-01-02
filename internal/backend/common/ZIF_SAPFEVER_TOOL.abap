"! <p class="shorttext synchronized">SAPFEVER tool contract (RFC and HTTP)</p>
"! Every tool class implements this interface. The SAME class runs over HTTP (the
"! HTTP service creates it by name and calls execute) and over RFC (ZBAPI_SAPFEVER_MCP_RFC
"! calls CLASS->EXECUTE dynamically with it_params, et_result, et_messages).
"!
"! Types (the shared DDIC types):
"!   it_params, et_result : ZTT_ZMCP_PARAMS (rows of ZMCP_PARAM: name CHAR30, value STRING)
"!   et_messages          : a standard table of the released structure BAPIRET2 with
"!                          default key, technically equal to BAPIRET2_T (which is not
"!                          in the released-API list of every system, BAPIRET2 is)
"! A dynamic CALL METHOD with ZTT_ZMCP_PARAMS and BAPIRET2_T works
"! against this shape, by the interface-qualified name (and by the plain name if a class
"! happens to declare an alias, which is not required).
"!
"! No alias is needed: the RFC function module calls the
"! method by its qualified name, so the tool template carries
"! sap_method = ZIF_SAPFEVER_TOOL~EXECUTE. The dynamic CALL METHOD works
"! with the qualified name; the plain name EXECUTE works only if a class adds an alias.
"!
"! Result convention: a row named RESULT holds the tool's JSON.
"! Messages: set type (E, A, X = error; W; S; I) and message (CHAR220). Any E, A or X
"! row makes the HTTP response success=false. Keep messages to 220 characters.
"!
"! Class name rule: ZCL_SF_NAME (ZCL_SF_ plus the tool name), 30 characters in total.
INTERFACE zif_sapfever_tool
  PUBLIC.

  TYPES tt_messages TYPE STANDARD TABLE OF bapiret2 WITH DEFAULT KEY.

  "! Run the tool.
  "! @parameter it_params   | Input name/value pairs
  "! @parameter et_result   | Output name/value pairs (RESULT should hold JSON)
  "! @parameter et_messages | Messages in BAPIRET2 layout
  METHODS execute
    IMPORTING it_params   TYPE ztt_zmcp_params
    EXPORTING et_result   TYPE ztt_zmcp_params
              et_messages TYPE tt_messages.

ENDINTERFACE.
