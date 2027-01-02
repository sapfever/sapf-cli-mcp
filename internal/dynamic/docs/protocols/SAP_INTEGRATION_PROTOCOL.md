# SAP Integration Protocol (SIP)

## RFC protocol

HTTP systems use a separate request and response contract; see TOOL_DEVELOPMENT.md, RFC and HTTP systems.

## Overview

SIP is a unified communication framework for executing dynamic tools on SAP systems. It supports both modern JSON-based systems (ABAP 7.40+) and legacy XML-based systems (ABAP 7.00+).

## Protocol Modes

| Mode | SAP Version | Serialization Method |
|------|-------------|---------------------|
| **JSON Mode** | ABAP 7.40+ | `/ui2/cl_json` |
| **XML Mode** | ABAP 7.00-7.31 | `CALL TRANSFORMATION ID` |

The system automatically detects and uses the appropriate mode during validation.

## Request Structure

All SIP requests use a command-parameter format:

```json
{
  "COMMAND": "COMMAND_NAME",
  "PARAMS": [
    {"name": "param1", "value": "value1"},
    {"name": "param2", "value": "value2"}
  ]
}
```

### Available Commands

| Command | Purpose |
|---------|---------|
| `VALIDATE_SAP_DEPLOYMENT` | Validate SIP installation and get system info |
| `CREATE_TOOL` | Deploy new tool to SAP |
| `UPDATE_TOOL` | Update tool metadata |
| `DELETE_TOOL` | Remove tool from SAP |
| `LIST_TOOLS` | Get all available tools |
| `GET_TOOL` | Get specific tool details |
| `EXECUTE_TOOL` | Run a tool with parameters |
| `PAGE_DATA` | Retrieve paginated data (see Pagination Protocol) |

## Response Structure

All SIP responses follow this unified format:

```json
{
  "STATUS": "success",
  "DATA": {},
  "RAW_DATA": {},
  "DEBUG_INFO": {},
  "ET_MESSAGES": []
}
```

### Response Fields

#### STATUS
- `"success"` - Operation completed successfully
- `"error"` - Operation failed

#### DATA
Primary tool output extracted from the RESULT parameter. Content type determines formatting:
- **Array of objects** → Tabular data
- **Array of strings** → Source code/reports
- **Single object** → Structured data
- **String** → Simple message

See `docs show cli/OUTPUT_FORMATS` for details.

#### RAW_DATA
Additional output parameters beyond RESULT (e.g., `LINE_COUNT`, `OBJECT_TYPE`).

#### DEBUG_INFO
Internal metadata including:
- Command executed
- Pagination status
- Performance metrics

#### ET_MESSAGES
SAP messages with types:
- `E` - Error (critical)
- `W` - Warning
- `I` - Information
- `S` - Success
- `T` - Trace (debug mode only)

## Tool Development Requirements

### RESULT Parameter

**⚠️ CRITICAL:** All tools MUST return a parameter named `RESULT` with **valid JSON** content.

**Valid Examples:**
```json
{"success": true, "message": "Operation completed"}
```
```json
[{"matnr": "123", "maktx": "Material 1"}, {"matnr": "456", "maktx": "Material 2"}]
```
```json
["REPORT z_test.", "DATA: lv_var TYPE string.", "WRITE 'Hello'."]
```

**Invalid Examples:**
- ❌ Plain text: `"Success"`
- ❌ Unescaped quotes: `{"message": "File "test.txt" processed"}`
- ❌ Lowercase name: `result` instead of `RESULT`

### Parameter Naming Rules

- ✅ Use uppercase: `RESULT`, `LINE_COUNT`, `OBJECT_TYPE`
- ✅ Use underscores for separation
- ✅ Be descriptive and consistent

### JSON Escaping

Special characters must be properly escaped:
- `"` becomes `\"`
- `\` becomes `\\`
- Newlines become `\n`

**Recommendation:** Use `/ui2/cl_json=>serialize()` on modern systems to avoid manual escaping errors.

## Pagination

SIP automatically handles large data transfers via pagination.

**Trigger Points:**
- Input/Output > 20,000 characters triggers pagination
- Maximum limits: 2 MB input, 15 MB output

**When Paginated:**
- `DEBUG_INFO` contains `OUTPUT_PAGINATED: true`, `MSG_ID`, and `TOTAL_PAGES`
- Client automatically fetches all pages
- No user intervention required

For configuration details, see `docs show protocols/PAGINATION_PROTOCOL`

## System Validation

The `VALIDATE_SAP_DEPLOYMENT` command returns system information:

```json
{
  "STATUS": "success",
  "DATA": {
    "version": "1.0.0",
    "payload_type": "JSON",
    "system_id": "ECC",
    "client": "001",
    "release": "750",
    "installed": true,
    "input_threshold": 20000,
    "output_threshold": 20000,
    "max_input_kb": 2000,
    "max_output_kb": 15360
  }
}
```

**Key Fields:**
- `payload_type` - JSON or XML mode
- `installed` - SIP components deployed
- `thresholds` - Pagination configuration
- `release` - SAP NetWeaver version

## Error Handling

### Error Response Format

```json
{
  "STATUS": "error",
  "DATA": null,
  "ET_MESSAGES": [
    {"TYPE": "E", "MESSAGE": "Material not found in plant 1000"}
  ]
}
```

### Client Behavior on Errors
- Display all ET_MESSAGES with icons (✗ for errors, ⚠ for warnings)
- Show partial DATA if available
- Return non-zero exit code

## Best Practices

### For Tool Developers
1. Always return valid JSON in RESULT parameter
2. Use uppercase parameter names
3. Include meaningful ET_MESSAGES
4. Handle edge cases (empty input, missing parameters)
5. Test with large datasets to verify pagination
6. Validate parameter types and ranges

### For Users
1. Check STATUS field before processing DATA
2. Review ET_MESSAGES for warnings and errors
3. Pagination happens automatically - no action needed
4. Use verbose/debug flags for troubleshooting

## Performance Tips

- Use pagination for datasets >20K characters
- Return only necessary RAW_DATA parameters
- Filter ET_MESSAGES (exclude trace in production)
- Batch operations when possible

## Security

- All parameters are validated in ABAP
- Input sanitization before SQL operations
- Authorization checks for sensitive operations
- Generic error messages for security failures

## See Also

- `docs show protocols/PAGINATION_PROTOCOL` - Pagination configuration
- `docs show cli/OUTPUT_FORMATS` - RESULT format details
- `docs show cli/FLAGS_REFERENCE` - CLI output modes
- `docs show development/TOOL_DEVELOPMENT` - Tool creation guide
