# Resource Development Guide

## Overview

Resources are dynamic MCP components that provide configuration data, templates, or structured information to AI agents. Unlike tools (which perform actions), resources return data for consumption.

## Resource vs Tool

| Aspect | Tool | Resource |
|--------|------|----------|
| **Purpose** | Perform actions/operations | Provide data/configuration |
| **Returns** | Operation results | Data/templates |
| **Examples** | Query tables, process orders | Configuration files, schemas |
| **MIME Type** | N/A | application/json, text/plain, etc. |
| **Usage** | Execute with parameters | Read/subscribe for updates |

## Resource Structure

### ABAP Resource Template

All resources follow this structure:

```abap
REPORT ZSF_DR_<RESOURCE_NAME>.

*&---------------------------------------------------------------------*
*& Dynamic Resource: <resource_name>
*& Description: <description>
*& Author: sapf-cli
*& Version: 1.0.0
*& Category: <category>
*& MIME Type: <mime_type>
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

  " Read input parameters (for filtered resources)
  LOOP AT it_params INTO ls_param.
    CASE ls_param-name.
      WHEN 'FILTER_PARAM'.
        DATA(lv_filter) = ls_param-value.
    ENDCASE.
  ENDLOOP.

  " Fetch resource data
  DATA: lv_data_json TYPE string.

  " Build JSON data
  lv_data_json = '{"resource_type":"configuration"'.
  lv_data_json = lv_data_json && ',"data":{}'.
  lv_data_json = lv_data_json && ',"version":"1.0.0"}'.

  " Return RESULT with resource data
  ls_result_param-name = 'RESULT'.
  ls_result_param-value = lv_data_json.
  APPEND ls_result_param TO et_result.

  " Optional metadata
  APPEND VALUE #( name = 'CONTENT_TYPE' value = 'application/json' ) TO et_result.
  APPEND VALUE #( name = 'LAST_MODIFIED' value = sy-datum ) TO et_result.

  " Success message
  ls_message-type = 'S'.
  ls_message-message = 'Resource data retrieved successfully'.
  APPEND ls_message TO et_messages.

ENDFORM.
```

## Development Workflow

### Phase 1: Initialize Resource

```bash
# Generate resource template and skeleton
sapf-cli resource init sap_config --mime-type "application/json"

# Creates:
# - sap_config_template.json (metadata)
# - sap_config.abap (ABAP skeleton)
```

**Generated Template** (`sap_config_template.json`):
```json
{
  "name": "sap_config",
  "display_name": "SAP Configuration",
  "description": "Description of SAP configuration resource",
  "version": "1.0.0",
  "category": "Configuration",
  "author": "sapf-cli",
  "mime_type": "application/json",
  "parameters": [],
  "abap": {
    "program": "ZSF_DR_SAP_CONFIG",
    "subroutine": "execute"
  }
}
```

### Phase 2: Implement Business Logic

Edit `sap_config.abap` to fetch and return data:

```abap
FORM execute USING it_params TYPE ztt_zmcp_params
             CHANGING et_result TYPE ztt_zmcp_params
                      et_messages TYPE bapiret2_t.

  DATA: ls_result TYPE zmcp_param,
        ls_message TYPE bapiret2,
        lv_json TYPE string.

  CLEAR: et_result, et_messages.
  REFRESH: et_result, et_messages.

  " Fetch configuration from SAP tables
  DATA: lt_config TYPE STANDARD TABLE OF ztconfig,
        ls_config TYPE ztconfig.

  SELECT * FROM ztconfig INTO TABLE lt_config
    WHERE active = 'X'.

  IF sy-subrc <> 0.
    ls_message-type = 'E'.
    ls_message-message = 'No active configuration found'.
    APPEND ls_message TO et_messages.
    RETURN.
  ENDIF.

  " Build JSON response
  lv_json = '{"configurations":['.

  LOOP AT lt_config INTO ls_config.
    IF sy-tabix > 1.
      lv_json = lv_json && ','.
    ENDIF.
    lv_json = lv_json && '{"key":"' && ls_config-config_key && '"'.
    lv_json = lv_json && ',"value":"' && ls_config-config_value && '"'.
    lv_json = lv_json && ',"description":"' && ls_config-description && '"}'.
  ENDLOOP.

  lv_json = lv_json && ']}'.

  " Return RESULT
  ls_result-name = 'RESULT'.
  ls_result-value = lv_json.
  APPEND ls_result TO et_result.

  " Success message
  ls_message-type = 'S'.
  ls_message-message = |{ lines( lt_config ) } configurations retrieved|.
  APPEND ls_message TO et_messages.

ENDFORM.
```

### Phase 3: Declare Parameters in the Template

There is no auto-discovery step (`resource fit`, which analyzed the ABAP
source and merged detected parameters/tables/URI-template into the template,
was removed 2026-09-01). Edit `sap_config_template.json` by hand:
- List each parameter the source reads from `it_params` under `parameters`
- List any SAP tables it touches under `sap_tables`
- Optionally set a `uriTemplate` (RFC 6570 syntax, e.g.
  `sap://sap_config{?environment,format}`) — if left unset, the MCP server
  still generates one automatically from the template's declared parameters
  at resource registration time (see "Runtime URI Template Generation"
  below), so this is not a hard requirement, just a way to hand-curate it.

### Phase 4: Create Resource

```bash
# Deploy to SAP system
sapf-cli resource create sap_config \
  --template-file sap_config_template.json \
  --source-file sap_config.abap \
  --system ECC
```

### Phase 5: Test Execution

```bash
# Execute resource to test
sapf-cli resource execute sap_config --verbose

# Check output format
sapf-cli resource execute sap_config
```

### Phase 6: Iteration

```bash
# Make improvements to sap_config.abap
# ... and update sap_config_template.json by hand to match ...

# Update on SAP
sapf-cli resource update sap_config --source-file sap_config.abap --system ECC

# Test again
sapf-cli resource execute sap_config
```

## Resource Categories

### Configuration Resources
Provide system or application configuration data.

**Example**: SAP system settings, connection parameters, feature flags

```json
{
  "system": {
    "client": "800",
    "language": "EN",
    "timezone": "UTC+4"
  },
  "features": {
    "approval_workflow": true,
    "multi_currency": true
  }
}
```

### Schema Resources
Provide data structure definitions for tables or objects.

**Example**: Material master schema, sales order structure

```json
{
  "table": "MY_TABLE",
  "fields": [
    {"name": "ID", "type": "CHAR", "length": 18, "description": "Item id"},
    {"name": "STATUS", "type": "CHAR", "length": 4, "description": "Item status"}
  ]
}
```

### Template Resources
Provide templates for document generation or data transformation.

**Example**: Email templates, report templates

```json
{
  "template_type": "email",
  "subject": "Order {{order_number}} Confirmation",
  "body": "Dear {{customer_name}},\n\nYour order {{order_number}} has been confirmed..."
}
```

### Reference Data Resources
Provide lookup data or reference tables.

**Example**: Country codes, currency rates, plant codes

```json
{
  "plants": [
    {"plant_code": "1000", "name": "Hamburg Plant", "country": "DE"},
    {"plant_code": "2000", "name": "Munich Plant", "country": "DE"}
  ]
}
```

## Resource Parameters

Resources can accept parameters for filtering or customization:

```json
{
  "parameters": [
    {
      "name": "plant",
      "type": "string",
      "required": false,
      "description": "Filter by plant code"
    },
    {
      "name": "date",
      "type": "string",
      "required": false,
      "description": "Effective date (YYYYMMDD)"
    }
  ]
}
```

**Usage**:
```bash
# Unfiltered
sapf-cli resource execute plant_config

# Filtered
sapf-cli resource execute plant_config -p plant=1000 -p date=20250107
```

## RFC 6570 URI Templates

### Overview

Resources use **RFC 6570 URI templates** to expose available parameters to MCP clients. This allows AI agents to discover what parameters a resource accepts without needing external documentation.

### URI Template Authoring

`resource fit` (which auto-generated an RFC 6570 URI template from
ABAP-source-discovered parameters) was removed 2026-09-01. Declare parameters
and, optionally, a `uri` template by hand in the resource template JSON:

**Before** (no parameters declared yet):
```json
{
  "uri": "sap://plant_config",
  "parameters": []
}
```

**After** (hand-edited to match the ABAP source's parameters):
```json
{
  "uri": "sap://plant_config{?plant,date}",
  "parameters": [
    {"name": "plant", "type": "string", "required": false},
    {"name": "date", "type": "string", "required": false}
  ]
}
```

If you don't set `uri` yourself, see "Runtime URI Template Generation" below
— the MCP server will generate one from the declared `parameters` anyway.

### URI Template Syntax

RFC 6570 templates use curly braces to indicate variable parameters:

| Pattern | Meaning | Example |
|---------|---------|---------|
| `{?param}` | Optional query parameter | `sap://resource{?filter}` |
| `{?p1,p2}` | Multiple optional params | `sap://resource{?plant,date}` |
| `/{param}` | Required path parameter | `sap://resource/{id}` |
| `/{req}{?opt}` | Mixed required/optional | `sap://resource/{id}{?details}` |

### Parameter Discovery in MCP

MCP clients parse URI templates to discover available parameters:

```json
{
  "resources": [
    {
      "uri": "sap://plant_config{?plant,date}",
      "name": "sap_plant_config",
      "description": "Plant configuration data",
      "mimeType": "application/json"
    }
  ]
}
```

**What MCP clients can infer**:
- Parameter names: `plant`, `date`
- Parameters are optional (query-string style)
- Resource accepts filtered requests

### Runtime URI Template Generation

If the resource template's `uri` field hasn't been hand-set with a URI
template, the MCP server generates one automatically during resource
registration, from whatever `parameters` the template declares:

```
MCP: Generated RFC 6570 URI template for resource 'plant_config':
     sap://plant_config → sap://plant_config{?plant,date}
```

### Best Practices

**1. Keep the template's parameters in sync with the ABAP source**:
```bash
# After adding a parameter to the ABAP source, add it to the template's
# "parameters" array too -- there is no automatic sync step anymore.
```

**2. Descriptive parameter names**:
```json
{
  "parameters": [
    {"name": "plant_code", "type": "string"},        // ✅ Clear
    {"name": "filter", "type": "string"}             // ❌ Ambiguous
  ]
}
```

**3. Keep parameters optional when possible**:
- Allows resource to work without parameters
- Use default behavior when no parameters provided
- Validates using query-string syntax: `{?param1,param2}`

**4. Document parameter usage**:
```json
{
  "parameters": [
    {
      "name": "plant",
      "type": "string",
      "required": false,
      "description": "Filter by plant code (e.g., '1000')",
      "helpText": "Leave empty to return all plants"
    }
  ]
}
```

### Example: Parameterized Resource

**ABAP Implementation**:
```abap
FORM execute USING it_params TYPE ztt_zmcp_params
             CHANGING et_result TYPE ztt_zmcp_params
                      et_messages TYPE bapiret2_t.

  DATA: lv_plant TYPE werks_d,
        lv_date TYPE datum.

  " Read optional parameters
  READ TABLE it_params INTO DATA(ls_param) WITH KEY name = 'plant'.
  IF sy-subrc = 0.
    lv_plant = ls_param-value.
  ENDIF.

  READ TABLE it_params INTO ls_param WITH KEY name = 'date'.
  IF sy-subrc = 0.
    lv_date = ls_param-value.
  ENDIF.

  " Fetch data with optional filters
  SELECT * FROM t001w INTO TABLE @DATA(lt_plants)
    WHERE ( werks = @lv_plant OR @lv_plant IS INITIAL ).

  " Build JSON response
  " ...
ENDFORM.
```

**Generated URI Template**:
```json
{
  "uri": "sap://plant_config{?plant,date}"
}
```

**MCP Client Usage**:
```javascript
// Client sees URI template and knows parameters exist
const resource = await client.readResource({
  uri: "sap://plant_config",
  arguments: {
    plant: "1000",
    date: "20250107"
  }
});
```

## MIME Types

Common MIME types for resources:

| MIME Type | Use Case | Example |
|-----------|----------|---------|
| `application/json` | Structured data | Configuration, schemas |
| `text/plain` | Plain text | Templates, scripts |
| `text/markdown` | Documentation | Help text, guides |
| `text/csv` | Tabular data | Reference data exports |
| `application/xml` | XML data | IDoc templates, SOAP |

## MCP Integration

Resources in MCP appear as data sources with RFC 6570 URI templates:

```json
{
  "resources": [
    {
      "uri": "sap://sap_config{?environment}",
      "name": "SAP Configuration",
      "description": "System configuration data",
      "mimeType": "application/json"
    }
  ]
}
```

**URI Template Benefits**:
- MCP clients can parse `{?environment}` to discover parameters
- AI agents understand resource accepts optional `environment` parameter
- No separate API documentation needed for parameter discovery

AI agents can:
1. **List available resources**: `GET /resources` (includes URI templates)
2. **Read resource data**: `GET /resources/{name}` (with optional parameters)
3. **Subscribe to updates**: Real-time resource changes

## Best Practices

### 1. Keep Resources Focused
Each resource should serve one specific purpose.

❌ Bad:
```
all_sap_data - Returns everything
```

✅ Good:
```
plant_config - Plant-specific configuration
material_schema - Material master structure
currency_rates - Current exchange rates
```

### 2. Use Appropriate MIME Types
Match content type to data format.

```json
{
  "mime_type": "application/json"  // For structured data
}
```

### 3. Include Metadata
Provide context about the data:

```json
{
  "data": [...],
  "metadata": {
    "last_updated": "2025-01-07T10:30:00Z",
    "record_count": 42,
    "version": "1.0.0"
  }
}
```

### 4. Handle Errors Gracefully
Return meaningful error messages:

```abap
IF sy-subrc <> 0.
  lv_json = '{"error":"Data not found","code":"E001","message":"Configuration table is empty"}'.
  ls_result-name = 'RESULT'.
  ls_result-value = lv_json.
  APPEND ls_result TO et_result.

  ls_message-type = 'E'.
  ls_message-message = 'Configuration table is empty'.
  APPEND ls_message TO et_messages.
  RETURN.
ENDIF.
```

### 5. Optimize for Performance
Resources may be called frequently by AI agents:

- Cache static data when possible
- Use database indices
- Limit data size (use pagination if needed)
- Avoid expensive calculations

### 6. Version Your Resources
Include version information:

```json
{
  "version": "1.0.0",
  "data": {...}
}
```

### 7. Document Parameters
Clearly describe what each parameter does:

```json
{
  "parameters": [
    {
      "name": "effective_date",
      "type": "string",
      "required": false,
      "description": "Date for time-based data (YYYYMMDD format)",
      "example": "20250107"
    }
  ]
}
```

## Common Patterns

### Pattern 1: Configuration Provider
```abap
" Read from custom config table
SELECT * FROM zcustom_config INTO TABLE lt_config
  WHERE active = 'X'.

" Build JSON
lv_json = '{"config":{...}}'.
```

### Pattern 2: Schema Provider
```abap
" Get table structure from DD03L
SELECT * FROM dd03l INTO TABLE lt_fields
  WHERE tabname = lv_table.

" Build schema JSON
lv_json = '{"table":"' && lv_table && '","fields":[...]}'.
```

### Pattern 3: Reference Data Provider
```abap
" Get country codes
SELECT * FROM t005 INTO TABLE lt_countries.

" Build reference JSON
lv_json = '{"countries":[...]}'.
```

### Pattern 4: Dynamic Template Provider
```abap
" Get template from custom table
SELECT SINGLE * FROM ztemplate INTO ls_template
  WHERE template_id = lv_id.

" Return template content
lv_json = '{"template":"' && ls_template-content && '"}'.
```

## Deployment Tracking

Like tools, resources support per-system deployment tracking:

```bash
# Create on DEV
sapf-cli resource create my_resource --source-file source.abap --system DEV

# Create on PROD
sapf-cli resource create my_resource --source-file source.abap --system PROD-001

# List shows deployment status per system
sapf-cli resource list
```

MCP servers only load resources deployed to their connected system.

## Troubleshooting

### Resource Not Appearing in MCP
1. Check deployment status: `sapf-cli resource list`
2. Verify system-ID matches MCP config
3. Check MCP logs for registration errors
4. Restart MCP server

### Resource Returns Empty Data
1. Test with CLI: `sapf-cli resource execute <name> --verbose`
2. Check ET_MESSAGES for errors
3. Use `--debug` to see raw RFC communication
4. Verify SAP table permissions

### Resource Performance Issues
1. Check SQL query performance
2. Add database indices if needed
3. Limit data size returned
4. Consider caching static data

## RFC and HTTP Systems

This section applies to builds that include HTTP transport support.

- The system entry decides the transport: `host` + `sysnr` is RFC, `base_url` alone is HTTP. A dual entry uses RFC.
- RFC systems run ABAP programs: `ZSF_DR_<NAME>` with a `FORM execute`. A class is never created over RFC; deploy it by hand, then use `resource import`.
- HTTP systems run classes: `ZCL_SF_<NAME>` (30 characters at most) implementing `ZIF_SAPFEVER_TOOL`. Program Resources are not available on HTTP systems.
- Class contract: the class implements `ZIF_SAPFEVER_TOOL`, and the template's `sap_method` is `ZIF_SAPFEVER_TOOL~EXECUTE`. `it_params` and `et_result` are `ZTT_ZMCP_PARAMS` rows (`name` CHAR30, `value` STRING). `et_messages` holds BAPIRET2 rows (set `type` and `message`); a row of type E, A or X fails the call. The row named `RESULT` in `et_result` holds the resource's JSON. A class resource compares parameter names exactly as declared in the template (case-sensitive).
- On an HTTP system `resource create` deploys the class to `$TMP` only (another `--dev-class` is refused). The class must activate.
- `resource import` registers a class that was deployed by hand. It writes the local record only and creates nothing in SAP. On an HTTP system it reads the handshake to check that the class is deployed; no developer rights are needed.
- Scaffold: `resource init` writes a class on an HTTP system and a program on RFC; `--class` forces a class.

## See Also

- `docs show development/TOOL_DEVELOPMENT` - Tool development guide
- `docs show cli/COMMANDS` - Complete command reference
- `docs show cli/FLAGS_REFERENCE` - Flag documentation
- `docs show protocols/SAP_INTEGRATION_PROTOCOL` - SIP specification
