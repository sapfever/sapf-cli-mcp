# Complete Command Reference

## Overview

This document provides a comprehensive reference for all CLI commands in `sapf-cli`.

---

## Global Commands

### version
Show version information including build details.

```bash
sapf-cli version
```

**Output**:
- Version number
- Git commit hash and build timestamp
- Build variant: `sdk` or `nosdk`, and whether the SAP NW RFC SDK is linked (RFC transport)

---

### system-info
Show the identity of the connected SAP system (system ID, client, release, user). Needs a system, or `--mock`.

```bash
sapf-cli system-info --system MY-SAP
```

---

### completion
Generate shell autocompletion scripts for bash, zsh, fish, or powershell.

```bash
# Bash
sapf-cli completion bash > /etc/bash_completion.d/sapf-cli

# Zsh
sapf-cli completion zsh > "${fpath[1]}/_sapf-cli"

# Fish
sapf-cli completion fish > ~/.config/fish/completions/sapf-cli.fish
```

---

## Tool Management Commands

### tool init
Initialize new tool template and ABAP skeleton.

**Syntax**:
```bash
sapf-cli tool init [tool-name] [flags]
```

**Flags**:
- `--author string` - Tool author name
- `--category string` - Tool category (Business, Technical, Integration) [default: Business]
- `-d, --description string` - Tool description
- `-o, --output-dir string` - Output directory [default: current directory]
- `--params string` - Parameters (format: name:type:required/optional,...)
- `-p, --program string` - SAP program name (auto-generated if not provided)
- `-s, --subroutine string` - SAP subroutine name [default: execute]
- `--version string` - Tool version [default: 1.0.0]

**Examples**:
```bash
# Basic initialization
sapf-cli tool init customer_lookup --category Business

# With parameters
sapf-cli tool init material_query \
  --params "material:string:required,plant:string:optional" \
  --description "Query material master data"

# Full specification
sapf-cli tool init order_processor \
  --author "John Doe" \
  --category Integration \
  --description "Process sales orders" \
  --version "2.0.0" \
  --output-dir ./tools
```

**Generated Files**:
- `<tool_name>_template.json` - Tool metadata and configuration
- `<tool_name>.abap` - ABAP source skeleton

---

### tool create
Create and deploy new tool to SAP system.

**Syntax**:
```bash
sapf-cli tool create [name] [flags]
```

**Flags**:
- `--author string` - Tool author
- `-t, --template-file string` - JSON template file
- `-d, --description string` - Tool description
- `--params string` - Parameters (format: name:type:required/optional,...)
- `-p, --program string` - SAP program name
- `-f, --source-file string` - ABAP source code file (REQUIRED)
- `-s, --subroutine string` - SAP subroutine name [default: execute]
- `--version string` - Tool version [default: 1.0.0]

**Examples**:
```bash
# Using template file (recommended)
sapf-cli tool create customer_lookup \
  --template-file customer_lookup_template.json \
  --source-file customer_lookup.abap \
  --system ECC

# Individual parameters
sapf-cli tool create material_query \
  --description "Material master query" \
  --source-file material_query.abap \
  --params "material:string:required,plant:string:optional"
```


---

### tool execute
Execute tool for testing and debugging.

**Syntax**:
```bash
sapf-cli tool execute [name] [flags]
```

**Flags**:
- `-p, --param stringArray` - Tool parameters in format name=value (can be used multiple times)
- `--params string` - Tool parameters as JSON string

**Parameter Formats**:

1. **Key-Value Format** (Recommended):
```bash
sapf-cli tool execute my_tool \
  -p table=MY_TABLE \
  -p limit=10 \
  -p filter="status='A'"
```

2. **JSON Format**:
```bash
sapf-cli tool execute data_processor \
  --params '{"source":"MY_TABLE","fields":["ID","NAME"],"limit":100}'
```

**Output Modes**:
- Default: Clean RESULT content only
- `--verbose`: Full output with metadata
- `--debug`: Raw RFC communication

---

### tool update
Update existing tool with new ABAP source code.

**Syntax**:
```bash
sapf-cli tool update [name] --source-file [file.abap]
```

**Flags**:
- `-f, --source-file string` - ABAP source code file (REQUIRED)

**Example**:
```bash
sapf-cli tool update customer_lookup --source-file updated-code.abap --system ECC
```

**What It Does**:
- Validates ABAP syntax
- Deploys to SAP backend
- Updates local tool configuration
- Preserves deployment history

---

### tool list
List all dynamic tools.

**Syntax**:
```bash
sapf-cli tool list [flags]
```

**Flags**:
- `--json` - Output in JSON format

**Output**:
- Tool name
- Description
- Version
- Category
- Deployment status per system
- Parameter count

---

### tool get
Get details of a specific tool.

**Syntax**:
```bash
sapf-cli tool get [name]
```

**Output**:
- Full tool metadata
- Parameters with types
- ABAP program details
- Deployment history
- SAP table references

---

### tool delete
Delete a dynamic tool from local configuration and SAP system.

**Syntax**:
```bash
sapf-cli tool delete [name] [flags]
```

**Flags**:
- `--force` - Force deletion without confirmation

**Example**:
```bash
# With confirmation
sapf-cli tool delete old_tool --system ECC

# Force delete
sapf-cli tool delete old_tool --force --system ECC
```

---

### tool import
Register a class tool (ZCL_SF_*) that is already deployed in SAP, by hand in ADT or SE24 or by a colleague. Only the local record is written: nothing is sent to SAP, and no developer rights are needed. On an HTTP system the command checks that the class is deployed (the handshake lists the deployed tool classes). An RFC system has no such list, so that check is skipped.

```bash
sapf-cli tool import my_tool --system PUB --template-file my_tool_template.json
```

**Flags**:
- `-t, --template-file string` - JSON template file of the class tool (sap_class, sap_method)

---

### tool enable / disable
Enable or disable a tool without deleting it.

**Syntax**:
```bash
sapf-cli tool enable [name]
sapf-cli tool disable [name]
```

**Use Case**: Temporarily disable tools without losing configuration

---

## Resource Management Commands

Resource commands follow the same pattern as tool commands:
- `resource init` - Initialize new resource
- `resource create` - Create and deploy resource
- `resource import` - Register a resource class that a developer deployed by hand in ADT. Writes the local record only: nothing is sent to SAP, no developer rights are needed (`-t, --template-file string`: JSON template file with sap_class, required)
- `resource execute` - Execute resource for testing
- `resource update` - Update existing resource
- `resource list` - List all resources
- `resource get` - Get resource details
- `resource delete` - Delete resource
- `resource enable/disable` - Enable/disable resource

**Key Difference**: Resources return data/configuration instead of performing actions.

---

## Installation Command

### install
Deploys ONLY the SAP-side backend entry point to the target system. It never deploys tools. Connection details are given on the command line, not read from `~/.sapfever-cli.json`. It uses ADT REST on the URL, so `/sap/bc/adt` must be active and the user needs a developer key.

```bash
sapf-cli install --transport http \
  --url https://sap.example.com --user MYUSER --password '***' \
  --package '$TMP'
```

- `--transport rfc`: the RFC objects (DDIC types, the table, the utility class, the function group and the function module).
- `--transport http`: the HTTP service objects (the DDIC types, the tool interface, the runner class and the ICF handler class). The ICF node is created by hand; the command prints the steps and then proves the service with a handshake. Exit code 0: complete (last line `Handshake OK: ...`). Exit code 3: objects installed, the node needs the manual step (last line `RESULT: MANUAL_STEP_REQUIRED sicf`).
- A S/4HANA Cloud Public Edition host (`*.s4hana.cloud.sap`) is refused: install by hand, see `docs show install-http-public`.
- An object that exists is compared with the source this release deploys: identical means "already up to date"; different means it is updated in place. Nothing is deleted without `--force`.

**Flags**: `--transport string` (rfc or http, required), `--url string`, `--user string`, `--password string` (all required), `--package string` (default `$TMP`), `--query-param stringArray` (k=v, repeatable), `--force` (repair only: delete and rebuild the objects; calls to the system fail until the rebuild finishes, in all clients).

Manual install: `docs show install-rfc`, `docs show install-http-onprem`, `docs show install-http-public`.

---

## Config Commands

Commands to manage SAP systems, defaults, and CLI settings.

- `config add-system` - Add a new SAP system to the configuration file (interactive without flags, or inline with `--name`, `--host`, `--sysnr`, `--system-id`, `--user`, `--pass`)
- `config list-systems` - List configured SAP systems
- `config remove-system [name]` - Remove an SAP system configuration
- `config set-default [name]` - Set the default SAP system
- `config show` - Show the current configuration

---

## Documentation Commands

### docs list
List all available documentation.

**Syntax**:
```bash
sapf-cli docs list [category]
```

**Categories**:
- `protocols` - Communication protocols and specifications
- `cli` - Command-line interface documentation
- `development` - Tool and resource development guides
- `deployment` - Deployment guides and system requirements

**Example**:
```bash
# List all categories
sapf-cli docs list

# List specific category
sapf-cli docs list cli
```

---

### docs show
Show specific documentation.

**Syntax**:
```bash
sapf-cli docs show <category>/<document>
```

**Examples**:
```bash
sapf-cli docs show cli/FLAGS_REFERENCE
sapf-cli docs show cli/OUTPUT_FORMATS
sapf-cli docs show development/TOOL_DEVELOPMENT
sapf-cli docs show protocols/PAGINATION_PROTOCOL
```

---

### docs source
Print the exact ABAP or DDIC source of a SAP-side backend object, as `sapf-cli install` deploys it, for copy and paste into ADT, SE11, SE24 or SE37.

```bash
sapf-cli docs source --list
sapf-cli docs source ZCL_SAPFEVER_MCP_UTIL > ZCL_SAPFEVER_MCP_UTIL.abap
```

### Install topics
`docs show install-rfc`, `docs show install-http-onprem` and `docs show install-http-public` are step-by-step guides for installing the backend by hand. `docs show <topic> --raw` prints plain Markdown for pipes and agents; `docs list --json` lists every document and topic with a stable slug.

---

### docs search
Search documentation.

**Syntax**:
```bash
sapf-cli docs search [query]
```

**Example**:
```bash
sapf-cli docs search "pagination"
sapf-cli docs search "parameter format"
```

---

## Flag Reference

### Global Flags
Available on all commands:

- `--mock` - Use the bundled synthetic fixtures instead of a SAP system (no SAP, no SDK, no network)
- `--config string` - Config file path [default: ~/.sapfever-cli.json]
- `--json` - Print errors from HTTP systems as JSON
- `--system string` - Config key from config file (maps to system-ID)
- `-v, --verbose` - Verbose output with metadata
- `--debug` - Debug mode with raw RFC communication
- `-h, --help` - Help for any command

### Output Control

- **(none)** - Default: Clean RESULT content only
- `--verbose` - Comprehensive output with telemetry
- `--debug` - Raw RFC communication and internals

See `docs show cli/FLAGS_REFERENCE` for detailed flag documentation.

---

## Command Workflow Examples

### Complete Tool Development Workflow
```bash
# 1. Initialize
sapf-cli tool init material_analyzer --category Business

# 2. Edit ABAP source in material_analyzer.abap
# ... implement business logic ...
# Also edit material_analyzer_template.json by hand to declare any
# parameters/sap_tables the source needs -- there is no auto-discovery step
# ('tool fit' was removed); the template is the single source of truth now.

# 3. Create on SAP system
sapf-cli tool create material_analyzer \
  --template-file material_analyzer_template.json \
  --source-file material_analyzer.abap \
  --system ECC

# 4. Test execution
sapf-cli tool execute material_analyzer \
  -p material=100001 \
  -p plant=1000 \
  --verbose

# 5. Make improvements
# ... edit material_analyzer.abap and material_analyzer_template.json ...

# 6. Update on SAP
sapf-cli tool update material_analyzer \
  --source-file material_analyzer.abap \
  --system ECC

# 7. Test again
sapf-cli tool execute material_analyzer -p material=100001 -p plant=1000
```

### Multi-System Deployment
```bash
# Create on development system
sapf-cli tool create my_tool \
  --template-file template.json \
  --source-file source.abap \
  --system DEV

# Test on development
sapf-cli tool execute my_tool -p param=value --system DEV

# Deploy to production
sapf-cli tool create my_tool \
  --template-file template.json \
  --source-file source.abap \
  --system PROD-001

# Verify deployment
sapf-cli tool list --system PROD-001
sapf-cli tool get my_tool --system PROD-001
```

---

## See Also

- `docs show cli/FLAGS_REFERENCE` - Detailed flag documentation
- `docs show cli/OUTPUT_FORMATS` - Output format specifications
- `docs show development/TOOL_DEVELOPMENT` - Tool creation guide
- `docs show protocols/SAP_INTEGRATION_PROTOCOL` - SIP technical details
