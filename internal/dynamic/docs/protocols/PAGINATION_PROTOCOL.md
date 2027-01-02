# Pagination Protocol

## Overview

Large data transfers are automatically split into smaller pages for efficient processing. Pagination works transparently - no action required.

## When Pagination Activates

| Scenario | Threshold | Example |
|----------|-----------|---------|
| **Deploying large source files** | > 20,000 characters | 5000-line ABAP program |
| **Retrieving large datasets** | > 20,000 characters | 10,000 table rows |

## Storage Table: ZMCP_PAGING

Temporary storage for paginated data with 15-minute auto-cleanup.

### Table Structure

| Field | Type | Length | Description |
|-------|------|--------|-------------|
| MANDT | CLNT | 3 | Client |
| MSG_ID | CHAR | 32 | Unique message ID |
| DIRECTION | CHAR | 1 | I=Input, O=Output |
| PAGE_NUM | NUMC | 4 | Page number (1-based) |
| **PAGE_DATA** | STRING | **30,000** | **Default page size** |
| TIMESTAMP | TIMESTAMPL | 21 | Creation timestamp |
| TOTAL_PAGES | NUMC | 4 | Total page count |
| COMMAND | CHAR | 100 | Command name |
| STATUS | CHAR | 1 | A=Active, P=Processed, E=Expired |

## Configuration Parameters

### Default Settings (Recommended)

| Parameter | Default Value | Description |
|-----------|--------------|-------------|
| **PAGE_DATA Column** | 30,000 characters | Database column size (SE11) |
| **Pagination Threshold** | 20,000 characters | When to split data into pages |
| **Cache Expiration** | 15 minutes | Automatic cleanup interval |
| **Max Total Input** | 2 MB | Hard limit for input data |
| **Max Total Output** | 15 MB | Hard limit for output data |

### Critical Alignment Rule

**⚠️ Pagination Threshold MUST be ≤ 66% of PAGE_DATA Column Length**

This accounts for JSON escaping overhead (quotes, backslashes, newlines expand by ~30%).

**Formula**:
```
Safe Threshold = (PAGE_DATA Length) × 0.66
```

**Default Calculation**:
- PAGE_DATA: 30,000 characters
- Safe Threshold: 30,000 × 0.66 = 20,000 ✅

## Customization (Optional)

### Increasing Page Size

To handle larger pages, adjust both the table column AND the threshold.

**Example: Increase from 30KB to 50KB pages**

**Step 1**: Modify table column (SE11 → ZMCP_PAGING)
```sql
ALTER TABLE ZMCP_PAGING MODIFY COLUMN PAGE_DATA STRING(50000)
```

**Step 2**: Calculate new threshold
```
50,000 × 0.66 = 33,000 characters
```

**Step 3**: Update SIP function module constants
```abap
CONSTANTS:
  gc_paging_input_threshold  TYPE i VALUE 33000,
  gc_paging_output_threshold TYPE i VALUE 33000,
```

**Step 4**: Activate changes and test

### Verification

Check alignment:
```sql
SELECT LENG FROM DD03L
WHERE TABNAME = 'ZMCP_PAGING' AND FIELDNAME = 'PAGE_DATA'
```

Result should match your customization (e.g., 50000).

Verify threshold: 50,000 × 0.66 = 33,000 ✅

## Recommended Settings

| Scenario | PAGE_DATA Size | Threshold | Best For |
|----------|----------------|-----------|----------|
| **Default** | 30,000 | 20,000 | Most use cases |
| **Large source files** | 50,000 | 33,000 | Deploying very large programs |
| **Bulk data transfer** | 60,000 | 39,600 | High-volume data operations |

**⚠️ Note**: Larger pages = fewer roundtrips but higher memory usage. Test before production use.

## Troubleshooting

### "Page data exceeds column length"

**Cause**: Threshold exceeds safe limit (66% of PAGE_DATA)

**Solution**: Verify formula: `Threshold ≤ (PAGE_DATA Length) × 0.66`

### "Input exceeds maximum size"

**Cause**: Total data > 2 MB

**Solution**: Split into smaller modules or use batch operations

### "Output exceeds maximum size"

**Cause**: Total result > 15 MB

**Solution**: Add filters or query in smaller batches

## See Also

- `docs show protocols/SAP_INTEGRATION_PROTOCOL` - SIP framework
- `docs show cli/OUTPUT_FORMATS` - Output handling
- `docs show development/TOOL_DEVELOPMENT` - Tool development
