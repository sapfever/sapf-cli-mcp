# CLI Flags Reference

## Global Flags

### --mock
**Description**: Use the bundled synthetic fixtures instead of a SAP system. No SAP system, no SAP NW RFC SDK and no network are needed. Nothing under your home folder is read or written. Write operations are refused ("mock: nothing was written").

```bash
sapf-cli --mock tool list
sapf-cli --mock tool execute demo_query_table -p table=DEMO_CLIENTS
```

### --system <config-key>
**Description**: Specify SAP system from configuration file using config key

**Important Distinction**:
- **Config Key** (e.g., `ECC`, `PROD-SAP`): User-friendly name in config file
- **System-ID** (the SID, e.g., `DEV`, `QAS`): Identifies the SAP system; the SAP client is the separate `client` setting

The `--system` flag uses the **config key**, which internally maps to the actual **system-ID** used for deployment tracking.

**Usage**:
```bash
# Using config key "ECC" which maps to system-ID "DEV"
sapf-cli tool execute <tool> -p param=value --system ECC
```

**Configuration**: Defined in `~/.sapfever-cli.json`:
```json
{
  "systems": {
    "ECC": {
      "host": "saphost.company.com",
      "sysnr": "00",
      "system_id": "DEV",
      "user": "USERNAME",
      "pass": "PASSWORD",
      "lang": "EN",
      "client": "001",
      "description": "ECC Production System"
    },
    "SAP-DEV": {
      "host": "sap-dev.example.com",
      "sysnr": "00",
      "system_id": "QAS",
      "user": "DEVELOPER",
      "pass": "PASSWORD",
      "lang": "EN",
      "client": "100",
      "description": "S/4HANA Development"
    }
  },
  "default_system": "ECC"
}
```



### --config <path>
**Description**: Custom config file location

**Default Locations**:
- Customer CLI: `~/.sapfever-cli.json`

**Usage**:
```bash
sapf-cli tool execute <tool> --config /path/to/custom-config.json
```

### --json
**Description**: Print errors from HTTP systems as JSON

With `--json`, an error from an HTTP system is printed on stderr as JSON instead of as `Error: <text>`. Errors that do not come from an HTTP system are printed as usual. The exit code is unchanged.

**Usage**:
```bash
sapf-cli tool execute <tool> --system <config-key> --json
```

---

## Environment Variables

### SAPFEVER_DIR
**Description**: Absolute path of the folder where sapf-cli keeps its tool and resource records (default: `.sapfever` in your home folder). Set it to keep the records outside a temporary home folder. It does not move `.sapfever-cli.json` (use `--config`).

**Rules**:
- The value is the records folder itself (the folder that holds the `*.json` files), not its parent.
- It must be an absolute path (for example `/data/records/.sapfever` or `D:\\sapf\\records`). A relative value is refused before any command runs. `~` is not expanded.
- The folder is created if it is missing.
- Without it, the folder is `$HOME/.sapfever`.

**Not affected**: `.sapfever-cli.json` and the login/session store, the output folder of `tool init` / `resource init` (`--output-dir`), and `store download` (writes to the current directory).

**Usage**:
```bash
SAPFEVER_DIR=/data/records/.sapfever sapf-cli tool list
```

## Output Control Flags

### (Default Mode) - No Flags
**Output Level**: Clean RESULT content only

**What's Shown**:
- ✅ RESULT content formatted by data type (see `docs show cli/OUTPUT_FORMATS`)
- ✅ ET_MESSAGES only if errors ('E' type) exist
- ❌ No telemetry or metadata
- ❌ No RAW_DATA parameters
- ❌ No system information

**Use Cases**:
- Production scripts
- Quick results
- Clean output for parsing
- Integration with other tools

**Example**:
```bash
$ sapf-cli tool execute my_tool -p table=MY_TABLE -p limit=2

id                     status  text
000000000000100001     A       Item 1
000000000000100002     B       Item 2
```

---

### --verbose
**Output Level**: Comprehensive with telemetry and metadata

**What's Shown**:
- ✅ Tool name and execution time
- ✅ Success/failure status
- ✅ RESULT content (formatted)
- ✅ RAW_DATA parameters (all non-RESULT parameters)
- ✅ All ET_MESSAGES with type icons (E, W, I, S)
- ✅ System telemetry (when available)
- ❌ No raw RFC communication
- ❌ No internal debug logs

**Use Cases**:
- Development and testing
- Understanding tool behavior
- Debugging tool logic
- Validating parameter handling

**Example**:
```bash
$ sapf-cli tool execute my_tool -p table=MY_TABLE -p limit=2 --verbose

Tool: my_tool
Execution Time: 127ms
Status: ✓ Success
────────────────────────────────────────────────────────

Result:
id                     status  text
000000000000100001     A       Item 1
000000000000100002     B       Item 2

RAW_DATA Parameters:
  • ROWS_RETURNED       : 2
  • TOTAL_AVAILABLE     : 1523
  • TABLE               : MY_TABLE

Messages:
ℹ Query executed successfully
ℹ Returned 2 of 1523 available rows
✓ Tool execution completed
```

---

### --debug
**Output Level**: Raw RFC communication and all internals

**What's Shown**:
- ✅ Raw RFC request parameters (arrays)
- ✅ Raw RFC response data
- ✅ Timestamp details (RFC start, end, processing time)
- ✅ System constraints (thresholds, limits)
- ✅ Pagination metadata (if triggered)
- ✅ All internal processing logs
- ✅ ET_MESSAGES in raw format
- ✅ Complete RESULT + RAW_DATA dump

**Use Cases**:
- Deep troubleshooting
- SAP integration debugging
- Understanding RFC communication
- Performance analysis
- Pagination debugging

**Example**:
```bash
$ sapf-cli tool execute my_tool -p table=MY_TABLE -p limit=2 --debug

[DEBUG] ========================================
[DEBUG] Tool Execution: my_tool
[DEBUG] Timestamp: 2025-10-06T11:45:23+04:00
[DEBUG] Duration: 127ms
[DEBUG] ========================================

2025/10/06 11:45:23 [SAP-DEBUG] 🔧 System constraints set: input_threshold=20000, output_threshold=20000
2025/10/06 11:45:23 [SAP-DEBUG] 🚀 Executing command: ZSF_DT_MY_TOOL:EXECUTE with 2 parameters
2025/10/06 11:45:23 [SAP-DEBUG] 📦 Request data size: 145 chars
2025/10/06 11:45:23 [SAP-DEBUG] 📤 Response data: 1523 chars
2025/10/06 11:45:23 [SAP-DEBUG] 📄 Response sample: {"STATUS":"success","DATA":[{"matnr":"000000000000100001"...

[DEBUG] --- Request Parameters ---
[DEBUG] {
[DEBUG]   "COMMAND": "ZSF_DT_MY_TOOL:EXECUTE",
[DEBUG]   "PARAMS": [
[DEBUG]     {"name": "table", "value": "MY_TABLE"},
[DEBUG]     {"name": "limit", "value": "2"}
[DEBUG]   ]
[DEBUG] }

[DEBUG] --- Response Structure ---
[DEBUG] STATUS: success
[DEBUG] DATA: [array of 2 objects]
[DEBUG] RAW_DATA: {
[DEBUG]   "ROWS_RETURNED": "2",
[DEBUG]   "TOTAL_AVAILABLE": "1523"
[DEBUG] }

[DEBUG] --- ET_MESSAGES (6 messages) ---
[DEBUG] [I] CACHE_CLEANUP: Removed 3 expired cache entries (TTL=15 min)
[DEBUG] [T] Query parameters validated
[DEBUG] [I] Query executed successfully
[DEBUG] [I] Returned 2 of 1523 available rows
[DEBUG] [S] Tool execution completed
[DEBUG] [T] Response formatted: 1523 characters

id                     status  text
000000000000100001     A       Item 1
000000000000100002     B       Item 2
```

---

## Flag Comparison Table

| Feature | Default | --verbose | --debug |
|---------|---------|-----------|---------|
| **RESULT Content** | ✓ Clean | ✓ Formatted | ✓ + Raw dump |
| **Execution Time** | ✗ | ✓ | ✓ + Timestamps |
| **Status Indicator** | ✗ | ✓ | ✓ |
| **RAW_DATA Params** | ✗ | ✓ Formatted | ✓ + Raw arrays |
| **ET_MESSAGES** | Only errors | All (with icons) | All (raw + icons) |
| **System Telemetry** | ✗ | ✓ | ✓ + Constraints |
| **RFC Communication** | ✗ | ✗ | ✓ Full details |
| **Pagination Info** | ✗ | ✗ | ✓ MSG_ID, pages |
| **Internal Logs** | ✗ | ✗ | ✓ All logs |

---

## Tool-Specific Flags

### tool execute

#### -p, --param <name=value>
**Description**: Pass parameters to the tool (can be used multiple times)

**Usage**:
```bash
sapf-cli tool execute my_tool \
  -p table=MY_TABLE \
  -p limit=10 \
  -p filter="status = 'A'" \
  --system ECC
```

### tool create

#### --template-file <path>
**Description**: JSON template file for tool configuration

#### --source-file <path>
**Description**: ABAP source code file

#### --force
**Description**: Overwrite existing tool

**Example**:
```bash
sapf-cli tool create my_tool \
  --template-file template.json \
  --source-file source.abap \
  --force
```

### tool update

#### --source-file <path> (REQUIRED)
**Description**: Update and redeploy ABAP source code to SAP

**Behavior**:
- Validates ABAP syntax
- Deploys to SAP backend via INTERNAL_UPDATE_PROGRAM
- Updates local tool configuration

**Example**:
```bash
sapf-cli tool update my_tool --source-file updated-code.abap
```

### tool delete

#### --force
**Description**: Force deletion without confirmation

**Example**:
```bash
sapf-cli tool delete my_tool --force --system ECC
```

---

## Common Flag Combinations

### Development Workflow
```bash
# Quick test (default mode)
sapf-cli tool execute my_tool -p param=value

# Detailed validation (verbose)
sapf-cli tool execute my_tool -p param=value --verbose

# Deep debugging (debug)
sapf-cli tool execute my_tool -p param=value --debug
```

### Production Usage
```bash
# Clean output for scripts (default mode)
sapf-cli tool execute my_tool -p table=MY_TABLE -p limit=100 > output.txt

# With specific system
sapf-cli tool execute my_tool -p param=value --system PROD-001
```

### Troubleshooting
```bash
# First try verbose to see metadata
sapf-cli tool execute my_tool -p param=value --verbose

# If issue persists, use debug
sapf-cli tool execute my_tool -p param=value --debug 2>&1 | tee debug.log
```

---

## See Also

- `docs show cli/OUTPUT_FORMATS` - Output format specifications
- `docs show cli/COMMANDS` - Complete command reference
- `docs show development/TOOL_DEVELOPMENT` - Tool creation guide
- `docs show protocols/SAP_INTEGRATION_PROTOCOL` - SIP technical details
