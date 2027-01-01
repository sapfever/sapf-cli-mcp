// SPDX-License-Identifier: Apache-2.0

package sap

import (
	"encoding/json"
)

// Parameter type is now defined in connection.go

// BAPIReturn2 is removed - functionality consolidated into ZBAPIMessage
// ZBAPIMessage now contains the complete BAPIRET2_T structure from ZBAPI ET_MESSAGES

// ============================================================================
// Connection Interface (for testing and abstraction)
// ============================================================================

// ConnectionInterface defines the methods that both real and mock connections must implement
type ConnectionInterface interface {
	// Basic connection management
	IsConnected() bool
	Connect() error
	Disconnect() error

	// Core command execution
	ExecuteCommand(command string, params []Parameter, debug bool) (*ZBAPIResponse, error)

	// High-level execution methods
	ExecuteABAPClassMethod(className, methodName string, params []Parameter, debug bool) (*ZBAPIResponse, []ZBAPIMessage, error)
	ExecuteABAPProgramSubroutine(programName, subroutineName string, params []Parameter, debug bool) (*ZBAPIResponse, []ZBAPIMessage, error)

	// SAP infrastructure validation (comprehensive method that provides all infrastructure data)
	ValidateSAPDeployment(debug bool) (SystemInfo, *MethodStatus, SystemConstraints, error)
}

// ============================================================================
// ZBAPI-Specific Response Structures
// ============================================================================
//
// IMPORTANT: JSON Field Naming Convention
// ---------------------------------------
// All JSON tags in this file use UPPERCASE field names to match ABAP's behavior:
// - ABAP's /UI2/CL_JSON serialization ALWAYS uses UPPERCASE field names
// - Go struct field access (e.g., paginationData.TotalPages) works regardless of JSON tag case
// - JSON marshaling/unmarshaling between Go and ABAP requires consistent UPPERCASE tags
//
// Examples:
// ✅ CORRECT: `json:"TOTAL_PAGES"`  - Matches ABAP JSON output
// ❌ WRONG:   `json:"total_pages"`  - Creates field mapping errors
//

// ZBAPIStructuredResponse represents the complete ZBAPI response structure
type ZBAPIStructuredResponse struct {
	Status    string            `json:"STATUS"`     // success|error|paginated
	Data      json.RawMessage   `json:"DATA"`       // Parsed JSON from RESULT parameter
	RawData   map[string]string `json:"RAW_DATA"`   // Additional parameters beyond RESULT
	DebugInfo ZBAPIDebugInfo    `json:"DEBUG_INFO"` // Execution metadata
}

// ZBAPIMessage represents SAP messages matching the complete BAPIRET2_T structure from ZBAPI ET_MESSAGES
// This is the enhanced single message type that captures all BAPIRET2 fields sent by SAP
type ZBAPIMessage struct {
	// Core fields (existing - always present)
	Type    string `json:"TYPE"`    // E=Error, W=Warning, S=Success, I=Info, T=Trace, D=Data, P=Progress
	ID      string `json:"ID"`      // Message class
	Number  string `json:"NUMBER"`  // Message number
	Message string `json:"MESSAGE"` // Message text

	// Extended BAPIRET2 fields (new - optional, populated from ET_MESSAGES)
	LogNo     string `json:"LOG_NO,omitempty"`     // Application log number
	LogMsgNo  string `json:"LOG_MSG_NO,omitempty"` // Application log message number
	MessageV1 string `json:"MESSAGE_V1,omitempty"` // Message variable 1
	MessageV2 string `json:"MESSAGE_V2,omitempty"` // Message variable 2
	MessageV3 string `json:"MESSAGE_V3,omitempty"` // Message variable 3
	MessageV4 string `json:"MESSAGE_V4,omitempty"` // Message variable 4
	Parameter string `json:"PARAMETER,omitempty"`  // Parameter name
	Row       int    `json:"ROW,omitempty"`        // Row number
	Field     string `json:"FIELD,omitempty"`      // Field name
	System    string `json:"SYSTEM,omitempty"`     // System ID
}

// ZBAPIDebugInfo represents execution metadata from ZBAPI
type ZBAPIDebugInfo struct {
	CommandCalled  string `json:"COMMAND_CALLED"`
	ParamCount     int    `json:"PARAM_COUNT"`
	ResultType     string `json:"RESULT_TYPE"`
	ProcessingTime string `json:"PROCESSING_TIME"`
}

// ZBAPIPaginationData represents pagination information from ZBAPI
// This is what's inside the "data" field when status="paginated"
type ZBAPIPaginationData struct {
	MSG_ID             string `json:"MSG_ID"` // Changed from request_id to MSG_ID (UPPERCASE for ABAP compatibility)
	TOTAL_PAGES        int    `json:"TOTAL_PAGES"`
	MAX_PARALLEL_CALLS int    `json:"MAX_PARALLEL_CALLS,omitempty"`
	CURRENT_PAGE       int    `json:"CURRENT_PAGE,omitempty"`
	PAGE_SIZE          int    `json:"PAGE_SIZE,omitempty"`
	TOTAL_SIZE         int    `json:"TOTAL_SIZE,omitempty"`
	SIZE_KB            int    `json:"SIZE_KB,omitempty"`
}

// ZBAPIPaginationResponse represents the complete paginated response structure
type ZBAPIPaginationResponse struct {
	Status    string              `json:"STATUS"`     // Always "paginated"
	Data      ZBAPIPaginationData `json:"DATA"`       // Pagination metadata
	DebugInfo ZBAPIDebugInfo      `json:"DEBUG_INFO"` // Execution metadata
}

// ZBAPIRequest represents the request structure sent to ZBAPI
type ZBAPIRequest struct {
	Command string      `json:"COMMAND"`
	Debug   string      `json:"DEBUG"` // "X" or ""
	Params  []Parameter `json:"PARAMS"`
}

// ZBAPIResponse represents the complete response from ZBAPI with strong typing
type ZBAPIResponse struct {
	// Structured response from ZBAPI (parsed from data)
	Structured *ZBAPIStructuredResponse `json:"STRUCTURED"`

	// Raw JSON string (before parsing into structured)
	Decompressed string `json:"DECOMPRESSED"`

	// SAP messages from ET_MESSAGES (filtered based on debug flag)
	Messages []ZBAPIMessage `json:"MESSAGES"`

	// Processing metadata
	OriginalSize   int    `json:"ORIGINAL_SIZE"`
	ProcessingTime string `json:"PROCESSING_TIME"`

	// Debug flag used in the request
	DebugMode bool `json:"DEBUG_MODE"`
}

// ToParameterSlice converts ZBAPIResponse to []Parameter for backward compatibility
func (r *ZBAPIResponse) ToParameterSlice() []Parameter {
	var params []Parameter

	// Handle nil response safely
	if r == nil {
		return params
	}

	// Add RESULT parameter from structured data
	if r.Structured != nil && r.Structured.Data != nil {
		dataBytes, _ := json.Marshal(r.Structured.Data)
		params = append(params, Parameter{
			Name:  "RESULT",
			Value: string(dataBytes),
		})

		// Add raw_data parameters
		if len(r.Structured.RawData) > 0 {
			for name, value := range r.Structured.RawData {
				params = append(params, Parameter{
					Name:  name,
					Value: value,
				})
			}
		}
	} else if r.Structured != nil && r.Structured.Status == "error" {
		// When there's an error status but no data, return error info
		var errorMsg string
		if len(r.Messages) > 0 {
			// Find first error message
			for _, msg := range r.Messages {
				if msg.Type == "E" || msg.Type == "error" {
					errorMsg = msg.Message
					break
				}
			}
		}
		if errorMsg == "" {
			errorMsg = "Unknown error occurred during execution"
		}

		errorResponse := map[string]interface{}{
			"success": false,
			"error":   errorMsg,
		}
		dataBytes, _ := json.Marshal(errorResponse)
		params = append(params, Parameter{
			Name:  "RESULT",
			Value: string(dataBytes),
		})
	}

	return params
}

// ============================================================================
// Core Internal Method Response Types
// ============================================================================

// InternalValidationResult represents the response from ZCL_SAPFEVER_MCP_UTIL->INTERNAL_VALIDATE_ABAP
// Note: Success/failure is indicated by ZBAPI status, not a success field
type InternalValidationResult struct {
	Message    string `json:"message,omitempty"` // Success/info message
	Error      string `json:"error,omitempty"`   // Error message (when ZBAPI status is error)
	ObjectType string `json:"object_type"`       // ABAP object type (PROG, CLAS, etc.)
	ObjectName string `json:"object_name"`       // ABAP object name
}

// InternalDeploymentResult represents the response from ZCL_SAPFEVER_MCP_UTIL->INTERNAL_DEPLOY_SOURCE
// Note: Success/failure is indicated by ZBAPI status, not a success field
type InternalDeploymentResult struct {
	Message    string `json:"message,omitempty"`   // Success/info message
	Error      string `json:"error,omitempty"`     // Error message (when ZBAPI status is error)
	ObjectType string `json:"object_type"`         // ABAP object type (PROG, CLAS, etc.)
	ObjectName string `json:"object_name"`         // ABAP object name
	DevClass   string `json:"dev_class,omitempty"` // SAP development class ($TMP, etc.)
	Activated  bool   `json:"activated,omitempty"` // Whether object was activated successfully
}

// ZBAPIDataExchange is deprecated - use ZMCPDataExchange
// Kept for backward compatibility during migration
type ZBAPIDataExchange = ZMCPDataExchange

// ============================================================================
// Connection and Parameter Types (consolidated from connection.go)
// ============================================================================

// Parameter represents a name-value pair for SAP RFC communication
type Parameter struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Message type removed - functionality consolidated into ZBAPIMessage
// ZBAPIMessage uses string Number field to match BAPIRET2_T structure

// DebugInfo represents execution metadata (consolidated from connection.go)
type DebugInfo struct {
	CommandCalled  string `json:"command_called"`
	ParamCount     int    `json:"param_count"`
	ResultType     string `json:"result_type"`
	ProcessingTime string `json:"processing_time"`
}

// ============================================================================
// ZMCP_DATA_EXCHANGE Mapping - Core RFC Communication Structure
// ============================================================================

// ZMCPDataExchange represents the ZMCP_DATA_EXCHANGE ABAP structure
// This is the primary data exchange structure for RFC communication
//
// IMPORTANT: Field names MUST match the ABAP structure exactly for RFC calls
// The ABAP structure ZMCP_DATA_EXCHANGE has UPPERCASE field names
type ZMCPDataExchange struct {
	MSG_TYPE      string `json:"MSG_TYPE"`      // CHAR1: R=Request, P=Paging, S=Success, A=Ack
	MSG_ID        string `json:"MSG_ID"`        // CHAR32: GUID for correlation (changed from NUMC10)
	COMMAND       string `json:"COMMAND"`       // CHAR100: Command/tool name
	DATA          string `json:"DATA"`          // CHAR30K: Payload data
	ORIGINAL_SIZE int    `json:"ORIGINAL_SIZE"` // INT4: Original data size
	ERROR_FLAG    string `json:"ERROR_FLAG"`    // CHAR1: X=Error, blank=OK
	ERROR_MESSAGE string `json:"ERROR_MESSAGE"` // CHAR255: Error details
	PAGE_NUM      int    `json:"PAGE_NUM"`      // NUMC4: Page number (NEW)
	TOTAL_PAGES   int    `json:"TOTAL_PAGES"`   // NUMC4: Total pages (NEW)
}

// ============================================================================
// Pagination Constants and Limits
// ============================================================================

// Message types for ZMCP_DATA_EXCHANGE
const (
	MsgTypeRequest = "R" // Regular request
	MsgTypePaging  = "P" // Paginated input
	MsgTypeSuccess = "S" // Success response
	MsgTypeAck     = "A" // Acknowledgment
	MsgTypeError   = "E" // Error response
)

// Paging directions for ZMCP_PAGING
const (
	PagingDirectionInput  = "I" // Input pagination
	PagingDirectionOutput = "O" // Output pagination
)

// Paging status for ZMCP_PAGING
const (
	PagingStatusPartial  = "P" // Partial - waiting for more pages
	PagingStatusComplete = "C" // Complete - all pages received
	PagingStatusError    = "E" // Error - processing failed
)

// Pagination and size limits (aligned with ZBAPI constants)
const (
	// Input pagination and limits
	MaxInputKB           = 50000 // 50MB compressed input limit
	InputPagingThreshold = 20000 // 20K chars triggers input pagination

	// Output pagination and limits
	MaxOutputKB           = 15360 // 15MB uncompressed output limit
	OutputPagingThreshold = 25000 // 25K chars triggers output pagination

	// Cache and performance
	PagingTTLMinutes = 15 // Unified cache TTL
	MaxParallelCalls = 5  // Parallel page retrieval
)

// ============================================================================
// Input Pagination Structures
// ============================================================================

// InputPagingRequest represents a paginated input request
type InputPagingRequest struct {
	MSG_ID      string `json:"MSG_ID"`      // GUID for this paging session
	PAGE_NUM    int    `json:"PAGE_NUM"`    // Current page number
	TOTAL_PAGES int    `json:"TOTAL_PAGES"` // Total pages to send
	PAGE_DATA   string `json:"PAGE_DATA"`   // Data for this page
	COMMAND     string `json:"COMMAND"`     // Original command
}

// InputPagingAcknowledgment represents ABAP's acknowledgment of received page
type InputPagingAcknowledgment struct {
	MSG_ID         string `json:"MSG_ID"`         // Paging session ID
	PAGE_RECEIVED  int    `json:"PAGE_RECEIVED"`  // Page number received
	TOTAL_PAGES    int    `json:"TOTAL_PAGES"`    // Expected total
	PAGES_COMPLETE bool   `json:"PAGES_COMPLETE"` // All pages received?
	ERROR_MESSAGE  string `json:"ERROR_MESSAGE,omitempty"`
}

// ============================================================================
// Output Paging Types
// ============================================================================

// OutputPagingResponse represents the initial paginated response from ABAP
type OutputPagingResponse struct {
	Status    string              `json:"STATUS"`     // "paginated"
	Data      ZBAPIPaginationData `json:"DATA"`       // Pagination metadata
	RawData   map[string]string   `json:"RAW_DATA"`   // Additional data
	DebugInfo ZBAPIDebugInfo      `json:"DEBUG_INFO"` // Debug information
}

// PageDataRequest represents a request for a specific page
type PageDataRequest struct {
	MSG_ID   string `json:"MSG_ID"`   // Paging session ID
	PAGE_NUM int    `json:"PAGE_NUM"` // Requested page number
}

// PageDataResponse represents the response with page data
type PageDataResponse struct {
	STATUS    string `json:"STATUS"`    // "success" or "error"
	PAGE_DATA string `json:"PAGE_DATA"` // The actual page content
	PAGE_NUM  int    `json:"PAGE_NUM"`  // Page number
	MSG_ID    string `json:"MSG_ID"`    // Session ID
}

// ============================================================================
// ZMCP_PAGING Table Mapping
// ============================================================================

// ZMCPPagingEntry represents a row in the ZMCP_PAGING table
// Used for caching paginated data
type ZMCPPagingEntry struct {
	MANDT       string `json:"MANDT"`       // Client
	MSG_ID      string `json:"MSG_ID"`      // CHAR32: GUID identifier (primary key)
	DIRECTION   string `json:"DIRECTION"`   // CHAR1: I=Input, O=Output
	PAGE_NUM    int    `json:"PAGE_NUM"`    // NUMC4: Page number
	PAGE_DATA   string `json:"PAGE_DATA"`   // STRING: Page content
	TIMESTAMP   string `json:"TIMESTAMP"`   // DEC21: UTC timestamp
	TOTAL_PAGES int    `json:"TOTAL_PAGES"` // NUMC4: Total expected pages
	COMMAND     string `json:"COMMAND"`     // CHAR100: Command/context
	STATUS      string `json:"STATUS"`      // CHAR1: P=Partial, C=Complete, E=Error
}

// PagingCacheEntry is an alias for ZMCPPagingEntry for backward compatibility
// Deprecated: Use ZMCPPagingEntry directly
type PagingCacheEntry = ZMCPPagingEntry

// Common SAP object types
const (
	ObjTypeProg = "PROG" // Program
	ObjTypeFugr = "FUGR" // Function Group
	ObjTypeClas = "CLAS" // Class
	ObjTypeInti = "INTF" // Interface
	ObjTypeDtel = "DTEL" // Data Element
	ObjTypeDoma = "DOMA" // Domain
	ObjTypeTabl = "TABL" // Table
	ObjTypeTtyp = "TTYP" // Table Type
	ObjTypeView = "VIEW" // View
	ObjTypeEnqu = "ENQU" // Lock Object
)

// ============================================================================
// Tool-Specific Response Structures
// ============================================================================

// GetSourceResponse represents the data returned by a source-reading tool
type GetSourceResponse struct {
	SUCCESS       bool   `json:"SUCCESS"`
	OBJECT_NAME   string `json:"OBJECT_NAME"`
	OBJECT_TYPE   string `json:"OBJECT_TYPE"`
	LINE_COUNT    int    `json:"LINE_COUNT"`
	SOURCE_CODE   string `json:"SOURCE_CODE"`
	ERROR_MESSAGE string `json:"ERROR_MESSAGE"`
}

// ============================================================================
// Infrastructure Validation Types
// ============================================================================

// ValidationData represents the main validation result with standard {status, data} wrapper
type ValidationData struct {
	Status string                `json:"status"` // success|partial|error (outer status)
	Data   ValidationDataPayload `json:"data"`   // Actual validation data
}

// ValidationDataPayload represents the inner validation data structure
type ValidationDataPayload struct {
	OverallStatus string            `json:"overall_status"` // success|partial|error
	SystemInfo    SystemInfo        `json:"system_info"`    // SAP system information
	Constraints   SystemConstraints `json:"constraints"`    // System limits and thresholds
	ErrorCount    int               `json:"error_count"`    // Number of validation errors

	// Method availability status for create/update operations
	MethodStatus MethodStatus `json:"method_status"` // Status of required ABAP methods
}

// MethodStatus represents the availability status of required ABAP methods
type MethodStatus struct {
	ValidateProgramStatus string `json:"validate_program_status"` // success|missing (INTERNAL_VALIDATE_PROGRAM)
	CreateProgramStatus   string `json:"create_program_status"`   // success|missing (INTERNAL_CREATE_PROGRAM)
	UpdateProgramStatus   string `json:"update_program_status"`   // success|missing (INTERNAL_UPDATE_PROGRAM)
}

// SystemInfo represents comprehensive SAP system information from validation
type SystemInfo struct {
	SystemID            string      `json:"system_id"`            // SAP system ID (sy-sysid)
	Client              string      `json:"client"`               // SAP client (sy-mandt)
	ABAPRelease         string      `json:"abap_release"`         // ABAP release (sy-saprl)
	Hostname            string      `json:"hostname"`             // SAP hostname (sy-host)
	Database            string      `json:"database"`             // Database system (sy-dbsys)
	CurrentUser         string      `json:"current_user"`         // Current user (sy-uname)
	Language            string      `json:"language"`             // Language (sy-langu)
	Timezone            string      `json:"timezone"`             // Timezone (sy-zonlo)
	CurrentDate         string      `json:"current_date"`         // Current date (formatted)
	CurrentTime         string      `json:"current_time"`         // Current time (formatted)
	SessionInfo         SessionInfo `json:"session_info"`         // Session information
	ValidationTimestamp string      `json:"validation_timestamp"` // When validation was performed
}

// SessionInfo represents SAP session information
type SessionInfo struct {
	Transaction string `json:"transaction"` // Transaction code (sy-tcode)
	Program     string `json:"program"`     // Program name (sy-cprog)
	Screen      string `json:"screen"`      // Screen number (sy-dynnr)
}

// SystemConstraints represents SAP system limits and configuration
type SystemConstraints struct {
	MaxInputKB            int    `json:"max_input_kb"`            // Maximum input size in KB
	MaxOutputKB           int    `json:"max_output_kb"`           // Maximum output size in KB
	PagingInputThreshold  int    `json:"paging_input_threshold"`  // Input pagination trigger
	PagingOutputThreshold int    `json:"paging_output_threshold"` // Output pagination trigger
	PagingTTLMinutes      int    `json:"paging_ttl_minutes"`      // Cache TTL in minutes
	MaxParallelCalls      int    `json:"max_parallel_calls"`      // Max parallel page requests
	PayloadType           string `json:"payload_type"`            // "JSON" or "XML"
}

// ConnectionConfig represents configuration for SAP connection creation
type ConnectionConfig struct {
	Host         string `json:"host"`
	SystemNumber string `json:"systemNumber"`
	SystemID     string `json:"systemID"`
	Client       string `json:"client,omitempty"`
	Username     string `json:"username"`
	Password     string `json:"password"`
	Language     string `json:"language"`
	SAPRouter    string `json:"sapRouter,omitempty"`
}

// ComponentStatus represents individual component validation status
// This will be found in the raw_data section of ZBAPIStructuredResponse
const (
	ComponentStatusSuccess = "success" // Component available and functional
	ComponentStatusError   = "error"   // Component has issues
	ComponentStatusMissing = "missing" // Component not found
)

// Infrastructure component names (for raw_data keys)
const (
	ComponentZMCPParam        = "ZMCP_PARAM_STATUS"            // Structure validation
	ComponentZTTZMCPParams    = "ZTT_ZMCP_PARAMS_STATUS"       // Table type validation
	ComponentZMCPPaging       = "ZMCP_PAGING_STATUS"           // Database table validation
	ComponentUtilClass        = "ZCL_SAPFEVER_MCP_UTIL_STATUS" // Utility class validation
	ComponentUtilAddMessage   = "UTIL_ADD_MESSAGE_STATUS"      // ADD_MESSAGE method
	ComponentUtilValidateABAP = "UTIL_VALIDATE_ABAP_STATUS"    // INTERNAL_VALIDATE_ABAP method
	ComponentUtilDeploySource = "UTIL_DEPLOY_SOURCE_STATUS"    // INTERNAL_DEPLOY_SOURCE method
)

// SAP-specific structures
// Unused types removed for cleanup - CommandResult, SAPObjectInfo, SAPQueryRequest, SAPTransportRequest
