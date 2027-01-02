# CLI Output Formats Reference

## Overview

The CLI intelligently detects RESULT content type and formats it appropriately for terminal display.

## Output Modes

### Default Mode
**Command**: `sapf-cli tool execute <tool> -p param=value`

Shows clean RESULT content only:
- ✅ Array of strings → Clean text lines (source code, reports)
- ✅ Array of objects → Tab-separated table format
- ✅ Single object → Pretty-printed JSON
- ✅ Plain text → Simple text display
- ✅ ET_MESSAGES only when errors ('E' type) exist

**Use Case**: Production scripts, quick results, clean parsing

### Verbose Mode
**Command**: `sapf-cli tool execute <tool> -p param=value --verbose`

Shows comprehensive output:
- Tool name and execution time
- Status indicator
- Formatted RESULT content
- RAW_DATA parameters
- All ET_MESSAGES with icons (E, W, I, S, T)
- System telemetry

**Use Case**: Development, debugging, understanding behavior

### Debug Mode
**Command**: `sapf-cli tool execute <tool> -p param=value --debug`

Shows raw RFC communication:
- Request/response parameters
- Timestamp details
- System constraints
- Pagination metadata
- Internal processing logs
- All ET_MESSAGES

**Use Case**: Deep troubleshooting, SAP integration debugging

## RESULT Format Types

### Format 1: Array of Strings (Source Code/Reports)

**Input**:
```json
{
  "DATA": [
    "*& Report MY_PROGRAM",
    "REPORT rsusr003.",
    "DATA: lv_user TYPE xubname."
  ]
}
```

**Output**: Clean text lines
```
*& Report MY_PROGRAM
REPORT rsusr003.
DATA: lv_user TYPE xubname.
```

**Use Cases**: ABAP source code, reports, markdown, logs

### Format 2: Array of Objects (Tabular Data)

**Input**:
```json
[
  {"matnr": "100001", "maktx": "Material 1", "mtart": "FERT"},
  {"matnr": "100002", "maktx": "Material 2", "mtart": "ROH"}
]
```

**Output**: Tab-separated table
```
matnr   maktx        mtart
100001  Material 1   FERT
100002  Material 2   ROH
```

**Use Cases**: Query results, material lists, any tabular SAP data

### Format 3: Single Object (Structured Data)

**Input**:
```json
{
  "success": true,
  "material": "100001",
  "stock": {"unrestricted": 150, "blocked": 0},
  "coverage_months": 3
}
```

**Output**: Pretty-printed JSON
```json
{
  "coverage_months": 3,
  "material": "100001",
  "stock": {
    "blocked": 0,
    "unrestricted": 150
  },
  "success": true
}
```

**Use Cases**: Complex analysis results, configuration data, nested structures

### Format 4: Plain Text

**Input**: `"Operation completed successfully"`

**Output**: `Operation completed successfully`

**Use Cases**: Simple status messages, confirmations

## Error Handling

When ET_MESSAGES contains error ('E') type, both RESULT and messages are shown:

```
[RESULT content displayed here]

Messages:
✗ Error: Material not found
⚠ Warning: Stock below minimum
ℹ Info: Last updated timestamp
✓ Success: Operation completed
```

**Message Icons**:
| Type | Icon | Meaning |
|------|------|---------|
| E | ✗ | Error (critical) |
| W | ⚠ | Warning |
| I | ℹ | Information |
| S | ✓ | Success |
| T | · | Trace (debug only) |

## Pagination

Large datasets (>20,000 characters) trigger automatic pagination:
- CLI automatically fetches all pages
- Displays complete reassembled result
- No user intervention required

For configuration details: `docs show protocols/PAGINATION_PROTOCOL`

## Command Examples

```bash
# Get ABAP source code (array of strings)
sapf-cli tool execute my_source -p kind=program -p name=MY_PROGRAM

# Query materials (array of objects → table)
sapf-cli tool execute my_tool -p table=MY_TABLE -p limit=10

# Analysis results (single object → JSON)
sapf-cli tool execute mrp_analysis -p material=100001 -p plant=1000

# With verbose output
sapf-cli tool execute my_tool -p table=MY_TABLE -p limit=5 --verbose

# With debug output
sapf-cli tool execute my_tool -p table=MY_TABLE -p limit=5 --debug
```

## See Also

- `docs show cli/FLAGS_REFERENCE` - Flag documentation
- `docs show protocols/SAP_INTEGRATION_PROTOCOL` - SIP specification
- `docs show protocols/PAGINATION_PROTOCOL` - Pagination configuration
- `docs show development/TOOL_DEVELOPMENT` - Tool development guide
