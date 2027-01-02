# Tool Development Guide

## Overview

This guide covers the complete workflow for creating, deploying, and maintaining custom SAP tools using the SAPfever framework. On RFC systems, tools are ABAP programs that follow the SIP (SAP Integration Protocol) specification; on HTTP systems they are classes (see 'RFC and HTTP Systems').

## Tool Structure

### ABAP Tool Template

All tools MUST follow this exact structure:

```abap
REPORT ZSF_DT_<TOOL_NAME>.

*&---------------------------------------------------------------------*
*& Dynamic Tool: <tool_name>
*& Description: <description>
*& Author: sapf-cli
*& Version: 1.0.0
*& Category: <category>
*& Created: YYYY-MM-DD
*&---------------------------------------------------------------------*

FORM execute USING it_params TYPE ztt_zmcp_params
             CHANGING et_result TYPE ztt_zmcp_params
                      et_messages TYPE bapiret2_t.

  DATA: ls_param TYPE zmcp_param,
        ls_message TYPE bapiret2,
        ls_result_param TYPE zmcp_param.

  " Clear output parameters
  CLEAR: et_result, et_messages.
  REFRESH: et_result, et_messages.

  " Read input parameters
  LOOP AT it_params INTO ls_param.
    CASE ls_param-name.
      WHEN 'PARAM1'.
        DATA(lv_param1) = ls_param-value.
      WHEN 'PARAM2'.
        DATA(lv_param2) = ls_param-value.
    ENDCASE.
  ENDLOOP.

  " Validate parameters
  IF lv_param1 IS INITIAL.
    ls_message-type = 'E'.
    ls_message-message = 'Parameter PARAM1 is required'.
    APPEND ls_message TO et_messages.
    RETURN.
  ENDIF.

  " Business logic here
  " ...

  " Return RESULT (MUST be valid JSON)
  DATA(lv_result_json) = '{"success":true,"message":"Operation completed","data":{}}'.
  ls_result_param-name = 'RESULT'.
  ls_result_param-value = lv_result_json.
  APPEND ls_result_param TO et_result.

  " Optional: Additional metadata parameters
  APPEND VALUE #( name = 'LINE_COUNT' value = '42' ) TO et_result.

  " Success message
  ls_message-type = 'S'.
  ls_message-message = 'Tool execution completed successfully'.
  APPEND ls_message TO et_messages.

ENDFORM.
```

## Development Workflow

### Phase 1: Initialize Tool

```bash
# Generate template and skeleton
sapf-cli tool init my_tool --category Business

# Creates:
# - my_tool_template.json (metadata)
# - my_tool.abap (ABAP skeleton)
```

**Generated Files**:

`my_tool_template.json`:
```json
{
  "name": "my_tool",
  "display_name": "My Tool",
  "description": "Description of my tool",
  "version": "1.0.0",
  "category": "Business",
  "author": "sapf-cli",
  "parameters": [
    {
      "name": "param1",
      "type": "string",
      "description": "First parameter",
      "required": true
    }
  ],
  "examples": [
    {
      "description": "Example usage",
      "command": "sapf-cli tool execute my_tool -p param1=value1"
    }
  ]
}
```

`my_tool.abap`:
```abap
REPORT ZSF_DT_MY_TOOL.

*& Dynamic Tool: my_tool
*& Category: Business
*& Version: 1.0.0

FORM execute USING it_params TYPE ztt_zmcp_params
             CHANGING et_result TYPE ztt_zmcp_params
                      et_messages TYPE bapiret2_t.

  " Skeleton implementation
  APPEND VALUE #(
    name = 'RESULT'
    value = '{"success":true,"message":"Skeleton implementation"}'
  ) TO et_result.

ENDFORM.
```

### Phase 2: Implement Business Logic

Edit `my_tool.abap` to add actual functionality:

```abap
FORM execute USING it_params TYPE ztt_zmcp_params
             CHANGING et_result TYPE ztt_zmcp_params
                      et_messages TYPE bapiret2_t.

  DATA: ls_param TYPE zmcp_param,
        ls_message TYPE bapiret2,
        lv_material TYPE matnr,
        lv_plant TYPE werks_d,
        lt_stock TYPE TABLE OF mard,
        lv_json TYPE string.

  CLEAR: et_result, et_messages.
  REFRESH: et_result, et_messages.

  " Read parameters
  LOOP AT it_params INTO ls_param.
    CASE ls_param-name.
      WHEN 'material'.
        CALL FUNCTION 'CONVERSION_EXIT_ALPHA_INPUT'
          EXPORTING input  = ls_param-value
          IMPORTING output = lv_material.
      WHEN 'plant'.
        lv_plant = ls_param-value.
    ENDCASE.
  ENDLOOP.

  " Validate
  IF lv_material IS INITIAL.
    APPEND VALUE #(
      type = 'E'
      message = 'Material is required'
    ) TO et_messages.
    RETURN.
  ENDIF.

  " Business logic
  SELECT * FROM mard
    INTO TABLE lt_stock
    WHERE matnr = lv_material
      AND werks = lv_plant.

  " Build JSON response (use /ui2/cl_json on modern systems)
  lv_json = '{"success":true,"stock":['.
  LOOP AT lt_stock INTO DATA(ls_stock).
    IF sy-tabix > 1.
      CONCATENATE lv_json ',' INTO lv_json.
    ENDIF.
    CONCATENATE lv_json '{'
      '"plant":"' ls_stock-werks '",'
      '"storage_location":"' ls_stock-lgort '",'
      '"quantity":' ls_stock-labst
      '}' INTO lv_json.
  ENDLOOP.
  CONCATENATE lv_json ']}' INTO lv_json.

  " Return result
  APPEND VALUE #( name = 'RESULT' value = lv_json ) TO et_result.

  " Success message
  APPEND VALUE #(
    type = 'S'
    message = 'Stock query completed successfully'
  ) TO et_messages.

ENDFORM.
```

### Phase 3: Declare Parameters in the Template

There is no auto-discovery step (`tool fit`, which analyzed the ABAP source
and merged detected parameters/tables into the template, was removed
2026-09-01). Edit the template's `parameters` array by hand to match what
the ABAP source actually reads from `it_params`:

**Before**:
```json
{
  "parameters": []
}
```

**After** (hand-edited to match the ABAP source):
```json
{
  "parameters": [
    {
      "name": "material",
      "type": "string",
      "description": "Material number",
      "required": true
    },
    {
      "name": "plant",
      "type": "string",
      "description": "Plant code",
      "required": false
    }
  ]
}
```

Keep the template in sync with the source manually on every change — nothing
else in the workflow checks that they still match.

### Phase 4: Deploy to SAP

```bash
# Create new tool
sapf-cli tool create my_tool \
  --template-file my_tool_template.json \
  --source-file my_tool.abap \
  --system ECC

# Output:
# ✓ Tool metadata validated
# ✓ ABAP syntax validated
# ✓ Deploying to SAP system ECC...
# ✓ Tool my_tool created successfully
```

### Phase 5: Test Execution

```bash
# Test with default output
sapf-cli tool execute my_tool \
  -p material=100001 \
  -p plant=1000 \
  --system ECC

# Test with verbose output
sapf-cli tool execute my_tool \
  -p material=100001 \
  -p plant=1000 \
  --system ECC \
  --verbose

# Test with debug output
sapf-cli tool execute my_tool \
  -p material=100001 \
  -p plant=1000 \
  --system ECC \
  --debug
```

### Phase 6: Iterate and Update

```bash
# Update deployed tool (redeploys ABAP to SAP)
sapf-cli tool update my_tool \
  --source-file my_tool.abap \
  --system ECC
```

## RESULT Format Guidelines

### Format 1: Tabular Data (Array of Objects)

**Use Case**: Database queries, material lists, vendor data

**ABAP Implementation**:
```abap
DATA: lt_results TYPE TABLE OF ty_material,
      lv_json TYPE string.

" Modern systems (ABAP 7.40+)
lv_json = /ui2/cl_json=>serialize( data = lt_results ).

" Legacy systems (manual JSON building)
lv_json = '['.
LOOP AT lt_results INTO DATA(ls_result).
  IF sy-tabix > 1. CONCATENATE lv_json ',' INTO lv_json. ENDIF.
  CONCATENATE lv_json '{'
    '"matnr":"' ls_result-matnr '",'
    '"maktx":"' ls_result-maktx '",'
    '"mtart":"' ls_result-mtart '"'
    '}' INTO lv_json.
ENDLOOP.
CONCATENATE lv_json ']' INTO lv_json.

APPEND VALUE #( name = 'RESULT' value = lv_json ) TO et_result.
```

**CLI Output** (Default Mode):
```
matnr                  maktx                      mtart
000000000000100001     Titanium Injection 1g      FERT
000000000000100002     Paracetamol 500mg          FERT
```

### Format 2: Source Code (Array of Strings)

**Use Case**: ABAP source retrieval, reports, logs

**ABAP Implementation**:
```abap
DATA: lt_source TYPE TABLE OF string,
      lv_json TYPE string.

" Read source code
READ REPORT 'MY_PROGRAM' INTO lt_source.

" Modern systems
lv_json = /ui2/cl_json=>serialize( data = lt_source ).

" Legacy systems
lv_json = '['.
LOOP AT lt_source INTO DATA(lv_line).
  IF sy-tabix > 1. CONCATENATE lv_json ',' INTO lv_json. ENDIF.

  " Escape quotes
  DATA(lv_escaped) = lv_line.
  REPLACE ALL OCCURRENCES OF '\' IN lv_escaped WITH '\\'.
  REPLACE ALL OCCURRENCES OF '"' IN lv_escaped WITH '\"'.

  CONCATENATE lv_json '"' lv_escaped '"' INTO lv_json.
ENDLOOP.
CONCATENATE lv_json ']' INTO lv_json.

APPEND VALUE #( name = 'RESULT' value = lv_json ) TO et_result.
```

**CLI Output** (Default Mode):
```abap
*&---------------------------------------------------------------------*
*& Report MY_PROGRAM
*& Check the passwords of superusers in all clients
*&---------------------------------------------------------------------*
REPORT rsusr003 no standard page heading.

DATA: lv_user TYPE xubname.
```

### Format 3: Structured Data (Single Object)

**Use Case**: Analysis results, configuration data, complex responses

**ABAP Implementation**:
```abap
DATA: lv_json TYPE string.

" Build nested JSON structure
CONCATENATE '{'
  '"success":true,'
  '"message":"Analysis completed",'
  '"material":{'
    '"material":"000000000040000140",'
    '"description":"Titan Inj 1g (IV) - 1''s",'
    '"plant":"1000",'
    '"type":"FERT"'
  '},'
  '"stock":{'
    '"unrestricted":150,'
    '"blocked":0,'
    '"total":150'
  '},'
  '"coverage_months":3'
'}' INTO lv_json.

APPEND VALUE #( name = 'RESULT' value = lv_json ) TO et_result.
```

**CLI Output** (Default Mode):
```json
{
  "coverage_months": 3,
  "material": {
    "description": "Titan Inj 1g (IV) - 1's",
    "material": "000000000040000140",
    "plant": "1000",
    "type": "FERT"
  },
  "message": "Analysis completed",
  "stock": {
    "blocked": 0,
    "total": 150,
    "unrestricted": 150
  },
  "success": true
}
```

### Format 4: Simple Messages

**Use Case**: Status confirmations, simple responses

**ABAP Implementation**:
```abap
DATA(lv_json) = '{"success":true,"message":"Operation completed successfully"}'.
APPEND VALUE #( name = 'RESULT' value = lv_json ) TO et_result.
```

**CLI Output** (Default Mode):
```
Operation completed successfully
```

## Error Handling Best Practices

### Parameter Validation

```abap
" Check required parameters
IF lv_required_param IS INITIAL.
  APPEND VALUE #(
    type = 'E'
    message = 'Parameter REQUIRED_PARAM is missing'
  ) TO et_messages.
  RETURN.  " Exit early
ENDIF.

" Validate parameter format
IF lv_material NA '0123456789'.
  APPEND VALUE #(
    type = 'E'
    message = 'Material must contain only digits'
  ) TO et_messages.
  RETURN.
ENDIF.
```

### Business Logic Errors

```abap
" Check data existence
SELECT SINGLE * FROM mara INTO @DATA(ls_mara)
  WHERE matnr = @lv_material.

IF sy-subrc <> 0.
  APPEND VALUE #(
    type = 'E'
    message = |Material { lv_material } not found|
  ) TO et_messages.

  " Return partial result if applicable
  DATA(lv_result) = '{"success":false,"error":"Material not found"}'.
  APPEND VALUE #( name = 'RESULT' value = lv_result ) TO et_result.
  RETURN.
ENDIF.
```

### Exception Handling

```abap
TRY.
    " Risky operation
    CALL FUNCTION 'SOME_FUNCTION'
      EXPORTING param = lv_value
      EXCEPTIONS error = 1 OTHERS = 2.

    IF sy-subrc <> 0.
      APPEND VALUE #(
        type = 'E'
        message = 'Function call failed'
      ) TO et_messages.
      RETURN.
    ENDIF.

  CATCH cx_root INTO DATA(lx_error).
    APPEND VALUE #(
      type = 'E'
      message = |Exception: { lx_error->get_text( ) }|
    ) TO et_messages.
    RETURN.
ENDTRY.
```

## Performance Considerations

### Pagination Awareness

Tools should be designed knowing that output >20K chars will trigger pagination:

```abap
" Calculate expected output size
DATA(lv_expected_size) = lines( lt_results ) * 200.  " Approx 200 chars/row

IF lv_expected_size > 20000.
  " Add informational message
  APPEND VALUE #(
    type = 'I'
    message = |Large result set ({ lines( lt_results ) } rows) - pagination will be used|
  ) TO et_messages.
ENDIF.

" Return full dataset - framework handles pagination
lv_json = /ui2/cl_json=>serialize( data = lt_results ).
APPEND VALUE #( name = 'RESULT' value = lv_json ) TO et_result.
```

### Memory Management

```abap
" Free memory after large operations
DATA: lt_large_table TYPE TABLE OF ty_structure.

SELECT * FROM huge_table INTO TABLE lt_large_table
  UP TO 10000 ROWS.

" Process data...

" Clear when done
CLEAR lt_large_table.
FREE lt_large_table.
```

### Database Optimization

```abap
" Use WHERE clause to limit rows
SELECT * FROM mara INTO TABLE @DATA(lt_materials)
  WHERE mtart = @lv_type
    AND matkl = @lv_group
  UP TO 1000 ROWS.

" Use specific field lists (not SELECT *)
SELECT matnr maktx mtart FROM mara
  INTO TABLE @DATA(lt_minimal)
  WHERE mtart = @lv_type.
```

## Testing Strategies

### Unit Testing in SAP

Create test report for tool:

```abap
REPORT z_test_my_tool.

DATA: lt_params TYPE ztt_zmcp_params,
      lt_result TYPE ztt_zmcp_params,
      lt_messages TYPE bapiret2_t.

" Setup test parameters
APPEND VALUE #( name = 'material' value = '100001' ) TO lt_params.
APPEND VALUE #( name = 'plant' value = '1000' ) TO lt_params.

" Execute tool
PERFORM execute IN PROGRAM zsf_dt_my_tool
  USING lt_params
  CHANGING lt_result lt_messages.

" Verify results
LOOP AT lt_messages INTO DATA(ls_msg).
  WRITE: / ls_msg-type, ls_msg-message.
ENDLOOP.

LOOP AT lt_result INTO DATA(ls_result).
  WRITE: / ls_result-name, ls_result-value.
ENDLOOP.
```

### Integration Testing

```bash
# Test with real SAP system
sapf-cli tool execute my_tool \
  -p material=100001 \
  -p plant=1000 \
  --system ECC \
  --debug

# Verify output format
sapf-cli tool execute my_tool \
  -p material=100001 \
  --system ECC | jq .

# Test error handling
sapf-cli tool execute my_tool \
  -p material=INVALID \
  --system ECC

# Test pagination
sapf-cli tool execute large_query_tool \
  -p maxRows=10000 \
  --system ECC \
  --debug
```

## Tool Categories

### Standard Categories

| Category | Purpose | Examples |
|----------|---------|----------|
| **Business** | Business process operations | Order processing, invoice verification |
| **Analytics** | Data analysis and reporting | MRP analysis, stock aging reports |
| **Integration** | System integration | RFC calls, file transfers |
| **Maintenance** | System maintenance | Cache cleanup, data archiving |
| **Development** | Development utilities | Code deployment, testing tools |

### Naming Conventions

- **Tool Name**: Lowercase with underscores (`my_tool`, `mrp_analysis`)
- **ABAP Report**: `ZSF_DT_<UPPERCASE_NAME>` (`ZSF_DT_MY_TOOL`)
- **Template File**: `<tool_name>_template.json`
- **Source File**: `<tool_name>.abap`

## Common Patterns

### Pattern 1: Query Tool

```abap
" Retrieve and format database records
SELECT * FROM table INTO TABLE @DATA(lt_results)
  WHERE field = @lv_param
  UP TO @lv_max_rows ROWS.

DATA(lv_json) = /ui2/cl_json=>serialize( data = lt_results ).
APPEND VALUE #( name = 'RESULT' value = lv_json ) TO et_result.
```

### Pattern 2: Transformation Tool

```abap
" Read source data
SELECT * FROM source_table INTO TABLE @DATA(lt_source)
  WHERE key = @lv_key.

" Transform
DATA: lt_transformed TYPE TABLE OF ty_target.
LOOP AT lt_source INTO DATA(ls_source).
  APPEND VALUE ty_target(
    field1 = ls_source-field_a
    field2 = ls_source-field_b * 1.19  " Add tax
  ) TO lt_transformed.
ENDLOOP.

" Return transformed data
DATA(lv_json) = /ui2/cl_json=>serialize( data = lt_transformed ).
APPEND VALUE #( name = 'RESULT' value = lv_json ) TO et_result.
```

### Pattern 3: Validation Tool

```abap
" Validate input
DATA: lt_errors TYPE TABLE OF ty_error.

IF lv_value < 0.
  APPEND VALUE ty_error(
    field = 'VALUE'
    message = 'Value must be positive'
  ) TO lt_errors.
ENDIF.

" Return validation results
IF lt_errors IS INITIAL.
  DATA(lv_result) = '{"valid":true,"message":"Validation passed"}'.
ELSE.
  DATA(lv_errors_json) = /ui2/cl_json=>serialize( data = lt_errors ).
  lv_result = |{\"valid\":false,\"errors\":{ lv_errors_json }\}|.
ENDIF.

APPEND VALUE #( name = 'RESULT' value = lv_result ) TO et_result.
```

## MCP Server Integration

### Automatic Tool Discovery

Tools and resources created via CLI are **automatically available** in the MCP server after restart. The MCP server only runs tools deployed to its connected system; creating or updating tools over MCP needs the server to be started with `-builtin-tools` (off by default).

**How it works:**
1. CLI stores tool/resource metadata in `~/.sapfever/` directory
2. MCP server reads from the same directory on startup
3. Restart Claude Desktop to load new tools

**Storage Location:**
```
~/.sapfever/
├── my_tool.json
├── another_tool.json
├── my_resource.json
└── another_resource.json
```

### Tool vs Resource

Both use **identical ABAP development workflow** (init → create):

| Aspect | Tools | Resources |
|--------|-------|-----------|
| **ABAP Development** | Same FORM execute structure | Same FORM execute structure |
| **CLI Workflow** | `tool init/create` | `resource init/create` |
| **MCP Usage** | Execute with parameters | Access via URI paths |
| **Example** | `tool execute query_materials -p plant=1000` | GET `/materials/plant/1000` |

**Key Point:** The difference is in **how they're called**, not **how they're developed**.

### Claude Desktop Usage

After creating a tool via CLI:

```bash
# Create tool
sapf-cli tool create my_tool --template-file template.json --source-file source.abap

# Restart Claude Desktop to load the new tool
```

Claude can now use the tool:
```
User: "Query materials in plant 1000"
Claude: [calls my_tool with plant=1000]
```

## RFC and HTTP Systems

This section applies to builds that include HTTP transport support.

- The system entry decides the transport: `host` + `sysnr` is RFC, `base_url` alone is HTTP. A dual entry uses RFC.
- RFC systems run ABAP programs: `ZSF_DT_<NAME>` with a `FORM execute`. A class is never created over RFC; deploy it by hand, then use `tool import`.
- HTTP systems run classes: `ZCL_SF_<NAME>` (30 characters at most) implementing `ZIF_SAPFEVER_TOOL`. Program Tools are not available on HTTP systems.
- Class contract: the class implements `ZIF_SAPFEVER_TOOL`, and the template's `sap_method` is `ZIF_SAPFEVER_TOOL~EXECUTE`. `it_params` and `et_result` are `ZTT_ZMCP_PARAMS` rows (`name` CHAR30, `value` STRING). `et_messages` holds BAPIRET2 rows (set `type` and `message`); a row of type E, A or X fails the call. The row named `RESULT` in `et_result` holds the tool's JSON. A class tool compares parameter names exactly as declared in the template (case-sensitive).
- On an HTTP system `tool create` deploys the class to `$TMP` only (another `--dev-class` is refused). The class must activate.
- `tool import` registers a class that was deployed by hand. It writes the local record only and creates nothing in SAP. On an HTTP system it reads the handshake to check that the class is deployed; no developer rights are needed.
- Scaffold: `tool init` writes a class on an HTTP system and a program on RFC; `--class` forces a class.

## See Also

- `docs show cli/OUTPUT_FORMATS` - RESULT format specifications
- `docs show cli/FLAGS_REFERENCE` - CLI output modes
- `docs show protocols/SAP_INTEGRATION_PROTOCOL` - SIP specification
- `docs show protocols/PAGINATION_PROTOCOL` - Large data handling
