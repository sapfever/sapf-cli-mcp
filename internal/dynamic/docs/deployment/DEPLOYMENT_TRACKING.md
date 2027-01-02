# Deployment Tracking System

## Overview

SAPfever implements per-system deployment tracking to manage tools and resources across multiple SAP systems. Each tool/resource maintains a deployment history that tracks which systems it has been deployed to and their current status.

## Key Concepts

### Config Key vs System-ID

**Config Key** (User-defined):
- User-friendly name in `~/.sapfever-cli.json`
- Can be anything (e.g., `ECC`, `PROD-SAP`, `MYDEV`)
- Used with `--system` flag

**System-ID** (SAP identifier):
- Actual SAP system identifier (e.g., `DEV`, `QAS`, `PRD`)
- Stored in `system_id` field of config
- Used for deployment tracking
- Deployment entries are keyed by the SID. Records of older releases with keys like `DEV-000` or `DEV-100` are still read (every key of the SID counts; the newest deployed entry wins) and are never rewritten

**Example Mapping**:
```json
{
  "systems": {
    "ECC": {
      "host": "sap.company.com",
      "sysnr": "00",
      "system_id": "DEV",
      "description": "ECC Production"
    },
    "SAP-DEV": {
      "host": "sap-dev.example.com",
      "sysnr": "00",
      "system_id": "QAS",
      "description": "S/4HANA Development"
    }
  }
}
```

When you run:
```bash
sapf-cli tool create my_tool --source-file source.abap --system ECC
```

The deployment is tracked under system-ID `DEV`, not `ECC`.

## Deployment Status Structure

Each tool/resource runtime includes a `DeploymentStatus` map:

```json
{
  "name": "my_tool",
  "version": "1.0.0",
  "deploymentStatus": {
    "DEV": {
      "status": "DEPLOYED",
      "lastDeployment": "2025-01-07T10:30:00Z",
      "version": "1.0.0",
      "programName": "ZSF_DT_MY_TOOL"
    },
    "QAS": {
      "status": "DEPLOYED",
      "lastDeployment": "2025-01-07T11:45:00Z",
      "version": "1.0.0",
      "programName": "ZSF_DT_MY_TOOL"
    }
  }
}
```

### Record fields

Each `deploymentStatus.<system>` entry has these fields: `systemID`, `user`, `lastDeployment`, `status`, `version`, `programName` (the class name for a class tool), `deployedBy` (for example `cli-import`), `autoDeployment`. A failed deployment can also carry `error` (the error text), `lastError` (a timestamp, not text) and `deploymentAttempts`.

**Rule**: `deploymentStatus` is history per tool/resource across systems. A create, update or import on one system never removes another system's entry.

### Status Values

| Status | Meaning |
|--------|---------|
| `PENDING` | Defined by the record type |
| `DEPLOYING` | Defined by the record type |
| `DEPLOYED` | The tool or resource is deployed (or registered) on this system |
| `FAILED` | Defined by the record type |

Today the CLI records only `DEPLOYED`: after `tool create`, `tool update`, `tool import` and the resource equivalents. The other values exist in the record type but the CLI does not write them.

## Deployment Workflow

### Initial Deployment

```bash
# Deploy to first system
sapf-cli tool create my_tool \
  --template-file template.json \
  --source-file source.abap \
  --system ECC
```

**Result**: Tool deployed to DEV (mapped from ECC)

**Runtime JSON** (`~/.sapfever/my_tool_runtime.json`):
```json
{
  "deploymentStatus": {
    "DEV": {
      "status": "DEPLOYED",
      "lastDeployment": "2025-01-07T10:30:00Z",
      "version": "1.0.0",
      "programName": "ZSF_DT_MY_TOOL"
    }
  }
}
```

### Multi-System Deployment

```bash
# Deploy to second system (PRESERVES first deployment)
sapf-cli tool create my_tool \
  --template-file template.json \
  --source-file source.abap \
  --system SAP-DEV
```

**Result**: Tool deployed to QAS, DEV history preserved

**Runtime JSON**:
```json
{
  "deploymentStatus": {
    "DEV": {
      "status": "DEPLOYED",
      "lastDeployment": "2025-01-07T10:30:00Z",
      "version": "1.0.0"
    },
    "QAS": {
      "status": "DEPLOYED",
      "lastDeployment": "2025-01-07T11:45:00Z",
      "version": "1.0.0"
    }
  }
}
```

### Update Workflow

```bash
# Update on specific system
sapf-cli tool update my_tool \
  --source-file updated-code.abap \
  --system ECC
```

**Result**: DEV deployment updated, QAS unchanged

**Runtime JSON**:
```json
{
  "deploymentStatus": {
    "DEV": {
      "status": "DEPLOYED",
      "lastDeployment": "2025-01-07T14:20:00Z",
      "version": "1.0.1"
    },
    "QAS": {
      "status": "DEPLOYED",
      "lastDeployment": "2025-01-07T11:45:00Z",
      "version": "1.0.0"
    }
  }
}
```

### Delete Workflow

```bash
sapf-cli tool delete my_tool --system ECC
```

**Result**: the local record of `my_tool` is removed, with all of its `deploymentStatus` entries. Nothing is changed in SAP; the program or class stays deployed on its systems.

## MCP Integration

### System-Specific Tool Registration

MCP servers only register tools deployed to their connected system (the development tools `sap_create_tool` and the like are added only with `-builtin-tools`):

**MCP Config** (`claude_desktop_config.json`):
```json
{
  "mcpServers": {
    "sapfever-ecc": {
      "command": "/path/to/sapf-mcp-server",
      "args": [
        "--config", "<home>/.sapfever-cli.json",
        "--system", "ECC"
      ]
    },
    "sapfever-dev": {
      "command": "/path/to/sapf-mcp-server",
      "args": [
        "--config", "<home>/.sapfever-cli.json",
        "--system", "SAP-DEV"
      ]
    }
  }
}
```

**Registration Logic**:

1. **sapfever-ecc** MCP:
   - Connects to config key `ECC` → system-ID `DEV`
   - Loads `my_tool_runtime.json`
   - Checks `deploymentStatus["DEV"]`
   - Registers tool ONLY if status = `DEPLOYED`

2. **sapfever-dev** MCP:
   - Connects to config key `SAP-DEV` → system-ID `QAS`
   - Loads `my_tool_runtime.json`
   - Checks `deploymentStatus["QAS"]`
   - Registers tool ONLY if status = `DEPLOYED`

**Result**: Each MCP instance only shows tools deployed to its system.

## Querying Deployment Status

### List All Tools with Deployment Info

```bash
sapf-cli tool list
```

**Output**:
```
Tool: my_tool
  Description: My custom tool
  Version: 1.0.0
  Deployments:
    - DEV: DEPLOYED (2025-01-07T14:20:00Z)
    - QAS: DEPLOYED (2025-01-07T11:45:00Z)

Tool: another_tool
  Description: Another tool
  Version: 2.0.0
  Deployments:
    - DEV: DEPLOYED (2025-01-07T10:00:00Z)
```

### Get Specific Tool Details

```bash
sapf-cli tool get my_tool
```

**Output**:
```json
{
  "name": "my_tool",
  "version": "1.0.0",
  "deploymentStatus": {
    "DEV": {
      "status": "DEPLOYED",
      "lastDeployment": "2025-01-07T14:20:00Z",
      "version": "1.0.1",
      "programName": "ZSF_DT_MY_TOOL"
    },
    "QAS": {
      "status": "DEPLOYED",
      "lastDeployment": "2025-01-07T11:45:00Z",
      "version": "1.0.0",
      "programName": "ZSF_DT_MY_TOOL"
    }
  }
}
```

## Implementation Details

### Runtime Manager Preservation Logic

**File**: `internal/dynamic/managers/runtime_manager.go`

**CreateToolRuntime** (lines 183-231):
```go
// Load existing runtime to preserve deployment history
existingRuntime, _ := rm.LoadToolRuntime(request.Template.Name)

// Create new runtime from template
runtime := rm.createRuntimeFromTemplate(request.Template, systemID)

// Preserve existing deployment history
if existingRuntime != nil && existingRuntime.DeploymentStatus != nil {
    runtime.DeploymentStatus = existingRuntime.DeploymentStatus
} else {
    runtime.DeploymentStatus = make(map[string]types.SystemDeploymentStatus)
}

// Add/update ONLY the current system's deployment status
runtime.DeploymentStatus[systemID] = deploymentStatus

log.Printf("Runtime: Tool '%s' deployment tracked for system '%s'",
    runtime.Template.Name, systemID)
```

**Key Points**:
1. Loads existing runtime file
2. Copies entire `DeploymentStatus` map
3. Updates ONLY the current system's entry
4. Saves with preserved history

### MCP Manager Filtering Logic

**File**: `internal/dynamic/managers/mcp_manager.go`

**RegisterAllTools** (lines 539-618):
```go
// Get ACTUAL system-ID from config
actualSystemID := mm.config.SystemID
if actualSystemID == "" {
    log.Printf("MCP: Warning - SystemID not configured")
    return nil
}

// Check deployment status for THIS system
if runtime.DeploymentStatus == nil {
    log.Printf("MCP: Skipping tool '%s' - no deployment tracking",
        runtime.Template.Name)
    skipped++
    continue
}

deployStatus, exists := runtime.DeploymentStatus[actualSystemID]
if !exists {
    log.Printf("MCP: Skipping tool '%s' - not deployed to system '%s'",
        runtime.Template.Name, actualSystemID)
    skipped++
    continue
}

if deployStatus.Status != "DEPLOYED" {
    log.Printf("MCP: Skipping tool '%s' - status is '%s' for system '%s'",
        runtime.Template.Name, deployStatus.Status, actualSystemID)
    skipped++
    continue
}

// Register tool
mm.toolRegistry[runtime.Template.Name] = runtime
registered++
```

**Key Points**:
1. Uses actual system-ID from MCP config
2. Checks if deployment exists for this system
3. Only registers if status is `DEPLOYED`
4. Logs all skipped tools for debugging

## Best Practices

### 1. Always Use System-ID in Config

❌ Bad:
```json
{
  "systems": {
    "MY-SAP": {
      "host": "sap.com",
      "system_id": "MY-SAP"
    }
  }
}
```

✅ Good:
```json
{
  "systems": {
    "MY-SAP": {
      "host": "sap.com",
      "system_id": "DEV"
    }
  }
}
```

### 2. Check Deployment Status Before Execution

```bash
# Check which systems have the tool
sapf-cli tool get my_tool

# Execute on correct system
sapf-cli tool execute my_tool -p param=value --system ECC
```

### 3. Verify MCP Registration

Check MCP logs to see which tools were registered:

```
MCP: Registered 5 tools for system 'DEV'
MCP: Skipped 3 tools (not deployed to this system)
```

### 4. Use Consistent System-IDs

Keep system-IDs consistent across:
- Config file (`system_id` field)
- MCP server configuration

### 5. Track Deployment History

Use `tool list` regularly to see deployment status across systems:

```bash
# See all deployments
sapf-cli tool list

# See specific tool
sapf-cli tool get my_tool
```

## Troubleshooting

### Tool Not Appearing in MCP

**Problem**: Tool exists in `~/.sapfever/` but doesn't appear in Claude

**Solution**:
1. Check tool deployment status:
   ```bash
   sapf-cli tool get my_tool
   ```

2. Verify system-ID in MCP config matches deployment:
   ```bash
   # In claude_desktop_config.json
   "args": ["--system", "ECC"]

   # ECC must map to system-ID that has DEPLOYED status
   ```

3. Check MCP logs for registration:
   ```
   MCP: Skipping tool 'my_tool' - not deployed to system 'DEV'
   ```

4. If needed, deploy to the MCP's system:
   ```bash
   sapf-cli tool create my_tool \
     --template-file template.json \
     --source-file source.abap \
     --system ECC
   ```

### Deployment History Lost

**Problem**: Creating tool on second system erased first deployment

**Cause**: Bug in runtime manager (fixed in current version)

**Solution**: Upgrade to latest version with deployment preservation

### Wrong System-ID in Deployment

**Problem**: Deployment tracked under config key instead of system-ID

**Cause**: Missing or incorrect `system_id` field in config

**Solution**:
1. Add correct `system_id` to config:
   ```json
   {
     "systems": {
       "ECC": {
         "system_id": "DEV"
       }
     }
   }
   ```

2. Redeploy tool:
   ```bash
   sapf-cli tool create my_tool \
     --template-file template.json \
     --source-file source.abap \
     --system ECC
   ```

## Migration Guide

### From Old Single-System Tracking

**Old Format** (pre-deployment tracking):
```json
{
  "name": "my_tool",
  "status": "active"
}
```

**New Format** (with deployment tracking):
```json
{
  "name": "my_tool",
  "deploymentStatus": {
    "DEV": {
      "status": "DEPLOYED",
      "lastDeployment": "2025-01-07T10:30:00Z"
    }
  }
}
```

**Migration**: Simply redeploy tools to populate deployment history:
```bash
sapf-cli tool create existing_tool \
  --template-file template.json \
  --source-file source.abap \
  --system ECC
```

## See Also

- `docs show cli/COMMANDS` - Complete command reference
- `docs show cli/FLAGS_REFERENCE` - Flag documentation
- `docs show development/TOOL_DEVELOPMENT` - Tool creation guide
- `docs show protocols/SAP_INTEGRATION_PROTOCOL` - SIP specification
