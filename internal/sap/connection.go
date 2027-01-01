// SPDX-License-Identifier: Apache-2.0

package sap

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ConnectionParams holds SAP connection parameters
type ConnectionParams struct {
	Host         string
	SystemNumber string
	Client       string
	Username     string
	Password     string
	Language     string
	SAPRouter    string
	SystemID     string // Format: DEV, QAS, PRD (system-client combined)
}

// Connection wraps the SAP RFC connection
type Connection struct {
	conn        rfcLink
	params      ConnectionParams
	debug       bool
	constraints SystemConstraints // Dynamic constraints from SAP system
	mu          sync.RWMutex      // Thread-safe access
	isValid     bool              // Track connection validity
}

// Legacy types removed - now using strong types from types.go

// NewConnection creates a new SAP connection with raw data support
func NewConnection(params ConnectionParams, debug bool) (*Connection, error) {
	// Create RFC connection (needs the SAP NW RFC SDK; a nosdk build returns
	// ErrRFCNotBuilt here)
	conn, err := dialRFC(rfcConnectParams(params))
	if err != nil {
		return nil, fmt.Errorf("failed to connect to SAP: %w", err)
	}

	// Create connection object without constraints initially
	// Constraints will be set by SAP Manager after initialization
	sapConn := &Connection{
		conn:        conn,
		params:      params,
		debug:       debug,
		constraints: SystemConstraints{}, // Initialize empty, will be set by SAP Manager
		isValid:     true,                // Connection starts as valid
	}

	return sapConn, nil
}

// Close closes the SAP connection
func (c *Connection) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn != nil {
		c.conn.Close()
		c.isValid = false
	}
}

// IsValid checks if the connection is healthy using active ping
func (c *Connection) IsValid() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if !c.isValid || c.conn == nil {
		return false
	}

	// Use gorfc Ping() to actively test connection
	if err := c.conn.Ping(); err != nil {
		if c.debug {
			log.Printf("[SAP-DEBUG] ❌ Connection ping failed: %v", err)
		}
		c.mu.RUnlock()
		c.mu.Lock()
		c.isValid = false
		c.mu.Unlock()
		c.mu.RLock()
		return false
	}

	return true
}

// Reconnect closes the old connection and creates a new one
func (c *Connection) Reconnect() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.debug {
		log.Printf("[SAP-DEBUG] 🔄 Attempting to reconnect to SAP system...")
	}

	// Close old connection if it exists
	if c.conn != nil {
		c.conn.Close()
		c.conn = nil
		c.isValid = false
	}

	// Create new RFC connection from the saved params
	newConn, err := dialRFC(rfcConnectParams(c.params))
	if err != nil {
		if c.debug {
			log.Printf("[SAP-DEBUG] ❌ Reconnection failed: %v", err)
		}
		return fmt.Errorf("failed to reconnect to SAP: %w", err)
	}

	// Update connection
	c.conn = newConn
	c.isValid = true

	if c.debug {
		log.Printf("[SAP-DEBUG] ✅ Reconnection successful")
	}

	return nil
}

// SetConstraints sets the system constraints on the connection
// This is called by SAP Manager after infrastructure validation
func (c *Connection) SetConstraints(constraints SystemConstraints) {
	c.constraints = constraints
	if c.debug {
		log.Printf("[SAP-DEBUG] 🔧 System constraints set: input_threshold=%d, output_threshold=%d, max_input=%dKB, max_output=%dKB",
			constraints.PagingInputThreshold, constraints.PagingOutputThreshold,
			constraints.MaxInputKB, constraints.MaxOutputKB)
	}
}

// IsConnected checks if the connection is still active (implements ConnectionInterface)
func (c *Connection) IsConnected() bool {
	// The gorfc connection doesn't have IsOpen, so we just check if it exists
	// TODO: Find a better way to check if the connection is still active
	return c.conn != nil
}

// Connect is not used for real connections as they are established in NewConnection (implements ConnectionInterface)
func (c *Connection) Connect() error {
	// Real connections are established in NewConnection, this is just for interface compatibility
	if c.conn == nil {
		return fmt.Errorf("connection not established")
	}
	return nil
}

// Disconnect closes the connection (implements ConnectionInterface)
func (c *Connection) Disconnect() error {
	c.Close()
	return nil
}

// isXMLMode checks if XML mode is active based on system constraints
func (c *Connection) isXMLMode() bool {
	return c.constraints.PayloadType == "XML"
}

// marshalToXML converts ZBAPIRequest to XML format
func (c *Connection) marshalToXML(request ZBAPIRequest) ([]byte, error) {
	// Create XML structure that mirrors JSON structure
	type XMLRequest struct {
		XMLName xml.Name `xml:"REQUEST"`
		Command string   `xml:"COMMAND"`
		Debug   string   `xml:"DEBUG"`
		Params  []struct {
			Name  string `xml:"NAME"`
			Value string `xml:"VALUE"`
		} `xml:"PARAMS>PARAM"`
	}

	xmlReq := XMLRequest{
		Command: request.Command,
		Debug:   request.Debug,
	}

	for _, param := range request.Params {
		xmlReq.Params = append(xmlReq.Params, struct {
			Name  string `xml:"NAME"`
			Value string `xml:"VALUE"`
		}{
			Name:  param.Name,
			Value: param.Value,
		})
	}

	return xml.Marshal(xmlReq)
}

// unmarshalFromXML parses XML response into ZBAPIStructuredResponse
func (c *Connection) unmarshalFromXML(xmlData string) (*ZBAPIStructuredResponse, error) {
	// Handle UTF-16 encoding and BOM
	cleanXML := c.cleanXMLEncoding(xmlData)

	// Detect XML structure type and route to appropriate parser
	if strings.Contains(cleanXML, "<ZMCP_PARAM>") {
		// Validation response XML format (ZMCP_PARAM arrays)
		if c.debug {
			log.Printf("[SAP-DEBUG] 🔧 Routing to parseValidationXML")
		}
		return c.parseValidationXML(cleanXML)
	} else if strings.Contains(cleanXML, "<STATUS>") {
		// Check if it's a page response (has RAW_DATA) or main response (has DEBUG_INFO)
		if strings.Contains(cleanXML, "<RAW_DATA>") {
			// Page response XML format (STATUS/RAW_DATA structure)
			if c.debug {
				log.Printf("[SAP-DEBUG] 🔧 Routing to parsePageResponseXML")
			}
			return c.parsePageResponseXML(cleanXML)
		} else {
			// Main response XML format (STATUS/DATA/DEBUG_INFO structure)
			if c.debug {
				log.Printf("[SAP-DEBUG] 🔧 Routing to parseMainResponseXML")
			}
			return c.parseMainResponseXML(cleanXML)
		}
	} else {
		if c.debug {
			log.Printf("[SAP-DEBUG] ❌ Could not detect XML structure type")
			log.Printf("[SAP-DEBUG] 📄 First 300 chars: %s", cleanXML[:min(300, len(cleanXML))])
		}
		return nil, fmt.Errorf("unsupported XML structure: could not detect validation or main response format")
	}
}

// cleanXMLEncoding handles UTF-16 BOM and encoding declaration cleanup
func (c *Connection) cleanXMLEncoding(xmlData string) string {
	originalLen := len(xmlData)

	// Remove BOM if present (SAP often includes UTF-16 BOM even when data is already UTF-8)
	if strings.HasPrefix(xmlData, "\ufeff") {
		xmlData = xmlData[1:]
		if c.debug {
			log.Printf("[SAP-DEBUG] 🔧 Removed UTF-16 BOM, length: %d -> %d", originalLen, len(xmlData))
		}
	}

	// Handle UTF-16 encoding declaration by removing it (Go assumes UTF-8)
	if strings.Contains(xmlData, `encoding="utf-16"`) {
		xmlData = strings.Replace(xmlData, `<?xml version="1.0" encoding="utf-16"?>`, `<?xml version="1.0"?>`, 1)

		// Clean up any remaining invalid UTF-8 sequences that might be left after BOM removal
		// Find the first valid '<' character and start from there
		xmlStart := strings.Index(xmlData, "<?xml")
		if xmlStart > 0 {
			xmlData = xmlData[xmlStart:]
			if c.debug {
				log.Printf("[SAP-DEBUG] 🔧 Trimmed %d invalid chars before XML declaration", xmlStart)
			}
		}

		if c.debug {
			log.Printf("[SAP-DEBUG] 🔧 Converted UTF-16 declaration to UTF-8")
			previewLen := 200
			if len(xmlData) < previewLen {
				previewLen = len(xmlData)
			}
			log.Printf("[SAP-DEBUG] 🔧 First %d chars after cleanup: %s", previewLen, xmlData[:previewLen])
		}
	}

	return xmlData
}

// parseValidationXML parses validation response XML format (ZMCP_PARAM arrays)
func (c *Connection) parseValidationXML(xmlData string) (*ZBAPIStructuredResponse, error) {
	// Define XML response structure for SAP ABAP XML format
	type XMLParam struct {
		Name  string `xml:"NAME"`
		Value string `xml:"VALUE"`
	}

	type XMLData struct {
		Params []XMLParam `xml:"ZMCP_PARAM"`
	}

	type XMLValues struct {
		Data XMLData `xml:"DATA"`
	}

	type XMLResponse struct {
		XMLName xml.Name  `xml:"http://www.sap.com/abapxml abap"`
		Values  XMLValues `xml:"http://www.sap.com/abapxml values"`
	}

	var xmlResp XMLResponse
	if err := xml.Unmarshal([]byte(xmlData), &xmlResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal validation XML response: %w", err)
	}

	// Convert to structured response format
	structured := &ZBAPIStructuredResponse{
		Status:  "success", // Default status for ABAP XML responses
		RawData: make(map[string]string),
		DebugInfo: ZBAPIDebugInfo{
			CommandCalled:  "VALIDATE_SAP_DEPLOYMENT", // Default command for XML parsing
			ResultType:     "xml_parameter_array",
			ProcessingTime: "unknown",
		},
	}

	// Convert ABAP XML parameters to our format
	for _, param := range xmlResp.Values.Data.Params {
		// Check for RESULT parameter (case-insensitive)
		if strings.EqualFold(param.Name, "RESULT") && structured.Data == nil {
			structured.Data = json.RawMessage(param.Value)
		} else {
			structured.RawData[param.Name] = param.Value
		}
	}

	// Update param count in debug info
	structured.DebugInfo.ParamCount = len(xmlResp.Values.Data.Params)

	return structured, nil
}

// parseMainResponseXML parses main response XML format (STATUS/DATA/DEBUG_INFO structure)
func (c *Connection) parseMainResponseXML(xmlData string) (*ZBAPIStructuredResponse, error) {
	// First try to parse as paginated main response
	if strings.Contains(xmlData, "<DEBUG_INFO>") {
		return c.parsePaginatedMainResponseXML(xmlData)
	}

	// Otherwise try to parse as page response (STATUS/RAW_DATA structure)
	if strings.Contains(xmlData, "<RAW_DATA>") {
		return c.parsePageResponseXML(xmlData)
	}

	return nil, fmt.Errorf("unsupported main response XML structure")
}

// parsePaginatedMainResponseXML parses paginated main responses (STATUS/DATA/DEBUG_INFO structure)
func (c *Connection) parsePaginatedMainResponseXML(xmlData string) (*ZBAPIStructuredResponse, error) {
	// Define main response XML structure for STATUS/DATA/DEBUG_INFO format
	type XMLDebugInfo struct {
		CommandCalled  string `xml:"COMMAND_CALLED"`
		PaginationTrig string `xml:"PAGINATION_TRIGGERED"`
		ProcessingTime string `xml:"PROCESSING_TIME"`
		ParamCount     string `xml:"PARAM_COUNT"`
		InputPaginated string `xml:"INPUT_PAGINATED"`
	}

	type XMLPaginationData struct {
		MSG_ID             string `xml:"MSG_ID"`
		TOTAL_PAGES        string `xml:"TOTAL_PAGES"`
		MAX_PARALLEL_CALLS string `xml:"MAX_PARALLEL_CALLS"`
		CURRENT_PAGE       string `xml:"CURRENT_PAGE"`
		PAGE_SIZE          string `xml:"PAGE_SIZE"`
		TOTAL_SIZE         string `xml:"TOTAL_SIZE"`
		SIZE_KB            string `xml:"SIZE_KB"`
	}

	type XMLMainData struct {
		Status    string            `xml:"STATUS"`
		Data      XMLPaginationData `xml:"DATA"`
		DebugInfo XMLDebugInfo      `xml:"DEBUG_INFO"`
	}

	type XMLMainValues struct {
		Data XMLMainData `xml:"DATA"`
	}

	type XMLMainResponse struct {
		XMLName xml.Name      `xml:"http://www.sap.com/abapxml abap"`
		Values  XMLMainValues `xml:"http://www.sap.com/abapxml values"`
	}

	var xmlResp XMLMainResponse
	if err := xml.Unmarshal([]byte(xmlData), &xmlResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal paginated main response XML: %w", err)
	}

	// Convert to structured response format
	structured := &ZBAPIStructuredResponse{
		Status:  xmlResp.Values.Data.Status, // Use actual status from XML
		RawData: make(map[string]string),
		DebugInfo: ZBAPIDebugInfo{
			CommandCalled:  xmlResp.Values.Data.DebugInfo.CommandCalled,
			ResultType:     "xml_main_response",
			ProcessingTime: xmlResp.Values.Data.DebugInfo.ProcessingTime,
			ParamCount:     parseIntOrZero(xmlResp.Values.Data.DebugInfo.ParamCount),
		},
	}

	// Store additional XML-specific debug info in RawData
	if xmlResp.Values.Data.DebugInfo.PaginationTrig != "" {
		structured.RawData["PAGINATION_TRIGGERED"] = xmlResp.Values.Data.DebugInfo.PaginationTrig
	}
	if xmlResp.Values.Data.DebugInfo.InputPaginated != "" {
		structured.RawData["INPUT_PAGINATED"] = xmlResp.Values.Data.DebugInfo.InputPaginated
	}

	// For paginated responses, create the pagination data structure
	if structured.Status == "paginated" {
		// Create JSON data structure for pagination metadata
		paginationData := map[string]interface{}{
			"MSG_ID":             xmlResp.Values.Data.Data.MSG_ID,
			"TOTAL_PAGES":        parseIntOrZero(xmlResp.Values.Data.Data.TOTAL_PAGES),
			"MAX_PARALLEL_CALLS": parseIntOrZero(xmlResp.Values.Data.Data.MAX_PARALLEL_CALLS),
			"CURRENT_PAGE":       parseIntOrZero(xmlResp.Values.Data.Data.CURRENT_PAGE),
			"PAGE_SIZE":          parseIntOrZero(xmlResp.Values.Data.Data.PAGE_SIZE),
			"TOTAL_SIZE":         parseIntOrZero(xmlResp.Values.Data.Data.TOTAL_SIZE),
			"SIZE_KB":            parseIntOrZero(xmlResp.Values.Data.Data.SIZE_KB),
		}

		// Convert to JSON and set as Data field
		if dataJSON, err := json.Marshal(paginationData); err == nil {
			structured.Data = json.RawMessage(dataJSON)
		}
	}

	return structured, nil
}

// parsePageResponseXML parses individual page responses (STATUS/RAW_DATA structure)
func (c *Connection) parsePageResponseXML(xmlData string) (*ZBAPIStructuredResponse, error) {
	// Define page response XML structure for STATUS/RAW_DATA format with proper namespace
	type XMLRawData struct {
		PageData string `xml:"PAGE_DATA"`
	}

	type XMLPageData struct {
		Status  string     `xml:"STATUS"`
		RawData XMLRawData `xml:"RAW_DATA"`
	}

	type XMLPageValues struct {
		Data XMLPageData `xml:"DATA"`
	}

	type XMLPageResponse struct {
		XMLName xml.Name      `xml:"http://www.sap.com/abapxml abap"`
		Values  XMLPageValues `xml:"http://www.sap.com/abapxml values"`
	}

	var xmlResp XMLPageResponse
	if err := xml.Unmarshal([]byte(xmlData), &xmlResp); err != nil {
		if c.debug {
			log.Printf("[SAP-DEBUG] ❌ Failed to unmarshal page response XML: %v", err)
			log.Printf("[SAP-DEBUG] 📄 XML data (first 500 chars): %s", xmlData[:min(500, len(xmlData))])
		}
		return nil, fmt.Errorf("failed to unmarshal page response XML: %w", err)
	}

	if c.debug {
		log.Printf("[SAP-DEBUG] ✅ Successfully unmarshaled page response XML")
		log.Printf("[SAP-DEBUG] 📊 Status: %s, PageData length: %d", xmlResp.Values.Data.Status, len(xmlResp.Values.Data.RawData.PageData))
	}

	// Convert to structured response format
	structured := &ZBAPIStructuredResponse{
		Status:  xmlResp.Values.Data.Status, // Use actual status from XML
		RawData: make(map[string]string),
		DebugInfo: ZBAPIDebugInfo{
			CommandCalled:  "PAGE_DATA", // Default for page responses
			ResultType:     "xml_page_response",
			ProcessingTime: "unknown",
		},
	}

	// Critical: Always set Data field FIRST to pass validation
	// Page responses have the actual data in RawData.PageData
	pageData := map[string]interface{}{
		"page_data": xmlResp.Values.Data.RawData.PageData,
		"status":    xmlResp.Values.Data.Status,
	}

	if dataJSON, err := json.Marshal(pageData); err == nil {
		structured.Data = json.RawMessage(dataJSON)
		if c.debug {
			log.Printf("[SAP-DEBUG] ✅ Set Data field: %s", string(dataJSON))
		}
	} else {
		// Fallback to ensure Data field is never nil
		structured.Data = json.RawMessage("{}")
		if c.debug {
			log.Printf("[SAP-DEBUG] ⚠️ JSON marshal failed, using fallback Data: %v", err)
		}
	}

	// Also set the page data in RawData for compatibility
	if xmlResp.Values.Data.RawData.PageData != "" {
		structured.RawData["PAGE_DATA"] = xmlResp.Values.Data.RawData.PageData
	}

	return structured, nil
}

// parseIntOrZero safely parses string to int, returning 0 on error
func parseIntOrZero(s string) int {
	if val, err := strconv.Atoi(s); err == nil {
		return val
	}
	return 0
}

// ValidateSAPDeployment performs comprehensive SAP infrastructure validation (implements ConnectionInterface)
func (c *Connection) ValidateSAPDeployment(debug bool) (SystemInfo, *MethodStatus, SystemConstraints, error) {
	// Use the existing infrastructure validation
	params := []Parameter{} // No additional parameters needed - command is set automatically

	result, err := c.ExecuteCommand("VALIDATE_SAP_DEPLOYMENT", params, debug)
	if err != nil {
		return SystemInfo{}, nil, SystemConstraints{}, fmt.Errorf("failed to validate SAP deployment: %w", err)
	}

	return parseValidation(result.Structured)
}

// parseValidation reads a VALIDATE_SAP_DEPLOYMENT answer. Both function
// modules (main and the 7.0x downport) send RESULT as
// {"status":...,"data":{"constraints":{...,"payload_type":...},"system_info":{...}}}
// and the UTIL_*_STATUS values as extra parameters (RAW_DATA); the manager path
// reads it the same way. The flat upper-case keys of older answers are still
// read as a fallback. Before 2026-11-11 only the flat keys were read, so a
// direct caller on a 7.0x system fell back to JSON.
func parseValidation(zbAPIResp *ZBAPIStructuredResponse) (SystemInfo, *MethodStatus, SystemConstraints, error) {
	if zbAPIResp == nil {
		return SystemInfo{}, nil, SystemConstraints{}, fmt.Errorf("no structured response in validation result")
	}
	var top map[string]interface{}
	if err := json.Unmarshal(zbAPIResp.Data, &top); err != nil {
		return SystemInfo{}, nil, SystemConstraints{}, fmt.Errorf("failed to unmarshal validation data: %w", err)
	}
	body := top
	if inner, ok := top["data"].(map[string]interface{}); ok {
		body = inner
	}
	nested := func(name string) map[string]interface{} {
		if m, ok := body[name].(map[string]interface{}); ok {
			return m
		}
		return map[string]interface{}{}
	}
	cons, sys := nested("constraints"), nested("system_info")
	str := func(m map[string]interface{}, key, flat, def string) string {
		return getStringFromMap(m, key, getStringFromMap(top, flat, def))
	}
	num := func(key, flat string, def int) int {
		return getIntFromMap(cons, key, getIntFromMap(top, flat, def))
	}
	raw := func(key string) string {
		if v, ok := zbAPIResp.RawData[key]; ok && v != "" {
			return v
		}
		return getStringFromMap(top, key, "missing")
	}

	systemInfo := SystemInfo{
		SystemID:    str(sys, "system_id", "SYSTEM_ID", ""),
		Client:      str(sys, "client", "CLIENT", ""),
		CurrentUser: str(sys, "current_user", "USER", ""),
		Language:    str(sys, "language", "LANGUAGE", ""),
	}
	methodStatus := MethodStatus{
		ValidateProgramStatus: raw("UTIL_VALIDATE_PROGRAM_STATUS"),
		CreateProgramStatus:   raw("UTIL_CREATE_PROGRAM_STATUS"),
		UpdateProgramStatus:   raw("UTIL_UPDATE_PROGRAM_STATUS"),
	}
	constraints := SystemConstraints{
		MaxInputKB:            num("max_input_kb", "MAX_INPUT_KB", 2000),
		MaxOutputKB:           num("max_output_kb", "MAX_OUTPUT_KB", 15360),
		PagingInputThreshold:  num("paging_input_threshold", "PAGING_INPUT_THRESHOLD", 20000),
		PagingOutputThreshold: num("paging_output_threshold", "PAGING_OUTPUT_THRESHOLD", 25000),
		PagingTTLMinutes:      num("paging_ttl_minutes", "PAGING_TTL_MINUTES", 15),
		MaxParallelCalls:      num("max_parallel_calls", "MAX_PARALLEL_CALLS", 0),
		PayloadType:           strings.ToUpper(str(cons, "payload_type", "PAYLOAD_TYPE", "JSON")),
	}
	return systemInfo, &methodStatus, constraints, nil
}

// getStringFromMap safely gets a string value from interface{} map or returns default
func getStringFromMap(data map[string]interface{}, key, defaultValue string) string {
	if value, exists := data[key]; exists {
		if strValue, ok := value.(string); ok {
			return strValue
		}
	}
	return defaultValue
}

// getIntFromMap safely gets an int value from interface{} map or returns default
func getIntFromMap(data map[string]interface{}, key string, defaultValue int) int {
	if value, exists := data[key]; exists {
		// Handle both int and string representations
		switch v := value.(type) {
		case int:
			return v
		case float64:
			return int(v)
		case string:
			if intValue, err := strconv.Atoi(v); err == nil {
				return intValue
			}
		}
	}
	return defaultValue
}

// ExecuteCommand executes a command on SAP using raw data with strong typing
//
// Input Structure Types Handled:
// 1. Normal command requests (MSG_TYPE = 'R'): Standard JSON with command and parameters
// 2. Input pagination will be triggered automatically if size exceeds threshold
//
// Response Structure: Always consistent {status, data, raw_data, debug_info} format
func (c *Connection) ExecuteCommand(command string, params []Parameter, debug bool) (*ZBAPIResponse, error) {
	msgID := c.generateMessageID()

	if c.debug {
		log.Printf("[SAP-DEBUG] 🚀 Executing command: %s with %d parameters", command, len(params))
	}

	// Prepare structured payload using strong typing
	var debugFlag string
	if debug {
		debugFlag = "X"
	}

	// Use ZBAPIRequest struct for strong typing
	request := ZBAPIRequest{
		Command: command,
		Debug:   debugFlag,
		Params:  params, // No need to filter DEBUG param anymore - caller controls debug
	}

	// Choose serialization format based on system constraints
	var requestData []byte
	var err error
	if c.isXMLMode() {
		requestData, err = c.marshalToXML(request)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal XML parameters: %w", err)
		}
	} else {
		requestData, err = json.Marshal(request)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal JSON parameters: %w", err)
		}
	}

	// Get data size
	dataSize := len(requestData)
	if c.debug {
		log.Printf("[SAP-DEBUG] 📦 Request data size: %d chars", dataSize)
	}

	// Check if input pagination is needed (use dynamic constraint from SAP)
	// Only trigger pagination if constraints are valid (> 0) and threshold is exceeded
	if c.constraints.PagingInputThreshold > 0 && dataSize > c.constraints.PagingInputThreshold {
		if c.debug {
			log.Printf("[SAP-DEBUG] 📄 Input pagination triggered: %d chars > %d threshold",
				dataSize, c.constraints.PagingInputThreshold)
		}
		return c.executeWithInputPaging(command, string(requestData), msgID)
	}

	// Validate input size against SAP constraints
	if dataSize > c.constraints.MaxInputKB*1024 {
		// Build structured error response matching ZBAPI format
		errorData := map[string]interface{}{
			"error_type":      "INPUT_TOTAL_SIZE_EXCEEDED",
			"current_size_kb": dataSize / 1024,
			"limit_kb":        c.constraints.MaxInputKB,
		}

		errorJSON, _ := json.Marshal(errorData)
		zbAPIError := ZBAPIStructuredResponse{
			Status:  "error",
			Data:    errorJSON,
			RawData: make(map[string]string),
			DebugInfo: ZBAPIDebugInfo{
				CommandCalled:  command,
				ParamCount:     len(params),
				ResultType:     "error",
				ProcessingTime: "0ms",
			},
		}

		errorResponse := buildConsistentErrorResponse(
			&zbAPIError, string(errorJSON), []ZBAPIMessage{},
			dataSize, "0ms", debug,
		)

		return errorResponse, fmt.Errorf("input size (%d KB) exceeds maximum (%d KB)",
			dataSize/1024, c.constraints.MaxInputKB)
	}

	// Normal execution without input pagination
	rfcParams := map[string]interface{}{
		"IT_DATA": []interface{}{
			map[string]interface{}{
				"MSG_TYPE":      "R",
				"MSG_ID":        msgID,
				"COMMAND":       command,
				"DATA":          string(requestData),
				"ORIGINAL_SIZE": dataSize,
				"ERROR_FLAG":    "",
				"ERROR_MESSAGE": "",
			},
		},
		"ET_DATA":     []interface{}{},
		"ET_MESSAGES": []interface{}{},
	}

	// Execute RFC call with automatic reconnection on connection handle errors
	result, err := c.conn.Call("ZBAPI_SAPFEVER_MCP_RFC", rfcParams)
	if err != nil {
		// Check if this is a connection handle error
		errMsg := strings.ToLower(err.Error())
		if strings.Contains(errMsg, "rfc_connection_handle") ||
			strings.Contains(errMsg, "connection closed") ||
			strings.Contains(errMsg, "connection lost") {

			if c.debug {
				log.Printf("[SAP-DEBUG] ⚠️ Connection handle error detected: %v", err)
				log.Printf("[SAP-DEBUG] 🔄 Attempting automatic reconnection...")
			}

			// Attempt reconnection
			if reconnectErr := c.Reconnect(); reconnectErr != nil {
				if c.debug {
					log.Printf("[SAP-DEBUG] ❌ Reconnection failed: %v", reconnectErr)
				}
				return nil, fmt.Errorf("RFC call failed and reconnection failed: %w (original error: %v)", reconnectErr, err)
			}

			// Retry the RFC call with new connection
			if c.debug {
				log.Printf("[SAP-DEBUG] 🔄 Retrying RFC call with new connection...")
			}

			result, err = c.conn.Call("ZBAPI_SAPFEVER_MCP_RFC", rfcParams)
			if err != nil {
				if c.debug {
					log.Printf("[SAP-DEBUG] ❌ Retry failed: %v", err)
				}
				return nil, fmt.Errorf("RFC call failed after reconnection: %w", err)
			}

			if c.debug {
				log.Printf("[SAP-DEBUG] ✅ Retry successful after reconnection")
			}
		} else {
			// Not a connection error, return original error
			return nil, fmt.Errorf("RFC call failed: %w", err)
		}
	}

	return c.decodeCallResult(result, msgID, command, params, debug)
}

// decodeCallResult turns the ET_MESSAGES / ET_DATA tables of a
// ZBAPI_SAPFEVER_MCP_RFC call into the response (split out of ExecuteCommand
// so it can be tested without an RFC connection).
func (c *Connection) decodeCallResult(result map[string]interface{}, msgID, command string, params []Parameter, debug bool) (*ZBAPIResponse, error) {
	// Extract SAP messages from ET_MESSAGES FIRST - ZBAPI already filtered based on debug flag
	var sapMessages []ZBAPIMessage
	if etMessages, ok := result["ET_MESSAGES"].([]interface{}); ok && len(etMessages) > 0 {
		for _, msg := range etMessages {
			if msgData, ok := msg.(map[string]interface{}); ok {
				// Extract all BAPIRET2 fields from ET_MESSAGES to match SAP structure
				message := ZBAPIMessage{
					// Core fields (always present)
					Type:    getStringValue(msgData, "TYPE"),
					ID:      getStringValue(msgData, "ID"),
					Number:  getStringValue(msgData, "NUMBER"),
					Message: getStringValue(msgData, "MESSAGE"),

					// Extended BAPIRET2 fields (optional, from ZBAPI ET_MESSAGES)
					LogNo:     getStringValue(msgData, "LOG_NO"),
					LogMsgNo:  getStringValue(msgData, "LOG_MSG_NO"),
					MessageV1: getStringValue(msgData, "MESSAGE_V1"),
					MessageV2: getStringValue(msgData, "MESSAGE_V2"),
					MessageV3: getStringValue(msgData, "MESSAGE_V3"),
					MessageV4: getStringValue(msgData, "MESSAGE_V4"),
					Parameter: getStringValue(msgData, "PARAMETER"),
					Field:     getStringValue(msgData, "FIELD"),
					System:    getStringValue(msgData, "SYSTEM"),
				}

				// Handle Row field (integer conversion)
				if rowVal, exists := msgData["ROW"]; exists {
					if rowFloat, ok := rowVal.(float64); ok {
						message.Row = int(rowFloat)
					} else if rowStr, ok := rowVal.(string); ok && rowStr != "" {
						if rowInt := getIntValue(rowStr); rowInt > 0 {
							message.Row = rowInt
						}
					}
				}

				// Include all messages - ZBAPI already filtered them based on debug flag
				sapMessages = append(sapMessages, message)
			}
		}
	}

	// Extract response data
	etData, ok := result["ET_DATA"].([]interface{})
	if !ok || len(etData) == 0 {
		// An empty ET_DATA with error messages is a failed call: the function
		// module's execution-error branches skip the response row, so the
		// messages are all that comes back. Show them as the failure.
		if errResp, errErr := errorFromMessages(command, len(params), sapMessages, debug); errErr != nil {
			return errResp, errErr
		}

		return nil, fmt.Errorf("no response data received")
	}

	// Find response for our message ID
	var responseData *ZMCPDataExchange
	for _, item := range etData {
		if data, ok := item.(map[string]interface{}); ok {
			if data["MSG_ID"] == msgID && data["MSG_TYPE"] == "S" {
				responseData = &ZMCPDataExchange{
					MSG_TYPE:      getStringValue(data, "MSG_TYPE"),
					MSG_ID:        getStringValue(data, "MSG_ID"),
					COMMAND:       getStringValue(data, "COMMAND"),
					DATA:          getStringValue(data, "DATA"),
					ORIGINAL_SIZE: getIntValue(getStringValue(data, "ORIGINAL_SIZE")),
					ERROR_FLAG:    getStringValue(data, "ERROR_FLAG"),
					ERROR_MESSAGE: getStringValue(data, "ERROR_MESSAGE"),
					PAGE_NUM:      getIntValue(getStringValue(data, "PAGE_NUM")),
					TOTAL_PAGES:   getIntValue(getStringValue(data, "TOTAL_PAGES")),
				}
				break
			}
		}
	}

	if responseData == nil {
		return nil, fmt.Errorf("no response found for message ID %s", msgID)
	}

	// Check for errors
	if responseData.ERROR_FLAG == "X" {
		return nil, fmt.Errorf("SAP error: %s", responseData.ERROR_MESSAGE)
	}

	// Get response data
	responseStr := responseData.DATA
	if c.debug {
		log.Printf("[SAP-DEBUG] 📤 Response data: %d chars", len(responseStr))
		// Log first 500 characters to see structure
		sample := responseStr
		if len(sample) > 500 {
			sample = sample[:500] + "..."
		}
		log.Printf("[SAP-DEBUG] 📄 Response sample: %s", sample)
	}

	// SAP messages already extracted above after RFC call

	// Detect response format and parse accordingly
	var zbAPIResponse ZBAPIStructuredResponse

	// Parse based on system payload type with automatic detection fallback
	responseStr = strings.TrimSpace(responseStr)
	if c.isXMLMode() {
		// XML mode - parse XML response
		parsedResp, err := c.unmarshalFromXML(responseStr)
		if err != nil {
			// Build error response with ET_MESSAGES included
			return buildXMLParsingErrorResponse(err, sapMessages, responseStr, c.debug), fmt.Errorf("failed to unmarshal XML response: %w", err)
		}
		zbAPIResponse = *parsedResp
	} else if strings.HasPrefix(responseStr, "<?xml") || strings.HasPrefix(responseStr, "\ufeff<?xml") {
		// Auto-detect XML response (for initial VALIDATE_SAP_DEPLOYMENT on XML systems)
		parsedResp, err := c.unmarshalFromXML(responseStr)
		if err != nil {
			// Build error response with ET_MESSAGES included
			return buildXMLParsingErrorResponse(err, sapMessages, responseStr, c.debug), fmt.Errorf("failed to unmarshal auto-detected XML response: %w", err)
		}
		zbAPIResponse = *parsedResp
		if c.debug {
			log.Printf("[SAP-DEBUG] 🔄 Auto-detected XML response format")
		}
	} else if strings.HasPrefix(responseStr, "{") && (strings.Contains(responseStr, `"STATUS":`) || strings.Contains(responseStr, `"DATA":`) || strings.Contains(responseStr, `"status":`) || strings.Contains(responseStr, `"data":`)) {
		// JSON structured response (VALIDATE_SAP_DEPLOYMENT, PAGE_DATA, or paginated response)
		if err := json.Unmarshal([]byte(responseStr), &zbAPIResponse); err != nil {
			return nil, fmt.Errorf("failed to unmarshal ZBAPI structured response: %w", err)
		}
	} else {
		// Try JSON parameter array first
		var params []Parameter
		if err := json.Unmarshal([]byte(responseStr), &params); err != nil {
			// If JSON parsing fails and response looks like XML, try XML parsing as fallback
			if strings.Contains(responseStr, "<?xml") || strings.Contains(responseStr, "<asx:abap") {
				parsedResp, xmlErr := c.unmarshalFromXML(responseStr)
				if xmlErr != nil {
					return nil, fmt.Errorf("failed to unmarshal as JSON parameter array: %w, and XML fallback failed: %v", err, xmlErr)
				}
				zbAPIResponse = *parsedResp
				if c.debug {
					log.Printf("[SAP-DEBUG] 🔄 Fallback to XML parsing succeeded")
				}
			} else {
				return nil, fmt.Errorf("failed to unmarshal ZBAPI parameter array: %w", err)
			}
		} else {
			// Convert parameter array to structured response format for consistent processing
			// Extract RESULT parameter if it exists, otherwise use empty data
			var resultData json.RawMessage
			rawData := make(map[string]string)

			for _, param := range params {
				if param.Name == "RESULT" {
					resultData = json.RawMessage(param.Value)
				} else {
					rawData[param.Name] = param.Value
				}
			}

			// Build structured response
			zbAPIResponse = ZBAPIStructuredResponse{
				Status:  "success",
				Data:    resultData,
				RawData: rawData,
				DebugInfo: ZBAPIDebugInfo{
					CommandCalled:  command,
					ParamCount:     len(params),
					ResultType:     "parameter_array",
					ProcessingTime: "unknown",
				},
			}
		}
	}

	// A failed class or subroutine call: since the function-module fix (live
	// on DEV 2026-11-11) the module returns an ET_DATA row whose DATA carries
	// STATUS "error" and ERROR, plus an E message, under an outer "success".
	// That is a failure (criterion H-27), shown with the E text, the same as
	// the older empty-ET_DATA answer. Checked before the format validation,
	// which would otherwise hide the E text behind a missing-field error.
	if zbAPIResponse.Status != "error" && zbAPIResponse.Status != "paginated" {
		if inner := innerErrorText(zbAPIResponse.Data); inner != "" {
			msgs := sapMessages
			if !hasErrorMessage(msgs) {
				msgs = append(msgs, ZBAPIMessage{Type: "E", Message: inner})
			}
			return errorFromMessages(command, len(params), msgs, debug)
		}
	}

	// Validate standard response format
	if err := validateStandardResponseFormat(&zbAPIResponse); err != nil {
		return nil, fmt.Errorf("ZBAPI response format validation failed: %w", err)
	}

	// For error responses, validate error structure and handle specially
	if zbAPIResponse.Status == "error" {
		if err := validateZBAPIErrorResponse(&zbAPIResponse); err != nil {
			return nil, fmt.Errorf("ZBAPI error response validation failed: %w", err)
		}

		// Extract error type for better error handling
		errorType := extractZBAPIErrorType(&zbAPIResponse)

		// Create structured error message
		var errorMsg string
		var errorData map[string]interface{}
		if err := json.Unmarshal(zbAPIResponse.Data, &errorData); err == nil {
			if details, exists := errorData["error_details"]; exists {
				errorMsg = fmt.Sprintf("ZBAPI %s: %v", errorType, details)
			} else {
				errorMsg = fmt.Sprintf("ZBAPI %s (see raw_data for details)", errorType)
			}
		} else {
			errorMsg = fmt.Sprintf("ZBAPI %s", errorType)
		}

		// Build error response with full context using consistent structure
		errorResponse := buildConsistentErrorResponse(
			&zbAPIResponse, responseStr, sapMessages,
			len(responseStr), zbAPIResponse.DebugInfo.ProcessingTime, debug,
		)

		// Return error with full context for debugging
		return errorResponse, errors.New(errorMsg)
	}

	// Check for pagination response - handle specially
	if zbAPIResponse.Status == "paginated" {
		if c.debug {
			log.Printf("[SAP-DEBUG] 🔄 Pagination detected - retrieving pages")
		}
		return c.handlePaginatedResponseV2(&zbAPIResponse, responseStr, sapMessages, debug)
	}

	// Build strong-typed response with consistent structure
	response := buildConsistentErrorResponse(
		&zbAPIResponse, responseStr, sapMessages,
		len(responseStr), zbAPIResponse.DebugInfo.ProcessingTime, debug,
	)

	if c.debug {
		log.Printf("[SAP-DEBUG] 📊 Strong-typed ZBAPI response: status=%s, messages=%d, debug=%v",
			zbAPIResponse.Status, len(sapMessages), debug)
	}

	return response, nil
}

// handlePaginatedResponseV2 handles paginated responses and returns ZBAPIResponse
// Updated version that returns strong-typed response instead of []Parameter
func (c *Connection) handlePaginatedResponseV2(paginatedResponse *ZBAPIStructuredResponse, originalResponseStr string, originalMessages []ZBAPIMessage, debug bool) (*ZBAPIResponse, error) {
	// Parse pagination data from ZBAPI response
	var paginationData ZBAPIPaginationData

	// Convert the Data interface{} to our typed structure
	dataBytes, err := json.Marshal(paginatedResponse.Data)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal pagination data: %w", err)
	}

	if err := json.Unmarshal(dataBytes, &paginationData); err != nil {
		return nil, fmt.Errorf("failed to parse pagination data: %w", err)
	}

	// Validate required pagination fields
	if paginationData.MSG_ID == "" {
		return nil, fmt.Errorf("pagination response missing msg_id")
	}

	if paginationData.TOTAL_PAGES <= 0 {
		return nil, fmt.Errorf("pagination response has invalid total_pages: %d", paginationData.TOTAL_PAGES)
	}

	// Use default if max_parallel_calls not specified
	if paginationData.MAX_PARALLEL_CALLS <= 0 {
		paginationData.MAX_PARALLEL_CALLS = 5
	}

	if c.debug {
		log.Printf("[SAP-DEBUG] 📄 Pagination info: msgID=%s, totalPages=%d, maxParallel=%d",
			paginationData.MSG_ID, paginationData.TOTAL_PAGES, paginationData.MAX_PARALLEL_CALLS)
	}

	// Retrieve all pages in parallel with controlled concurrency
	pages := make([]string, paginationData.TOTAL_PAGES)
	errors := make([]error, paginationData.TOTAL_PAGES)
	allMessages := make([][]ZBAPIMessage, paginationData.TOTAL_PAGES) // Collect messages from all pages

	// Use semaphore pattern to control parallel requests
	semaphore := make(chan struct{}, paginationData.MAX_PARALLEL_CALLS)
	done := make(chan struct{})

	for pageNum := 1; pageNum <= paginationData.TOTAL_PAGES; pageNum++ {
		go func(pageNumber int) {
			semaphore <- struct{}{}        // Acquire semaphore
			defer func() { <-semaphore }() // Release semaphore

			if c.debug {
				log.Printf("[SAP-DEBUG] 📤 Requesting page %d/%d", pageNumber, paginationData.TOTAL_PAGES)
			}

			// Create page request parameters
			pageParams := []Parameter{
				{Name: "msgId", Value: paginationData.MSG_ID},
				{Name: "pageNum", Value: fmt.Sprintf("%d", pageNumber)},
			}

			// Request the page
			pageResponse, err := c.ExecuteCommand("PAGE_DATA", pageParams, c.debug)
			if err != nil {
				errors[pageNumber-1] = fmt.Errorf("page %d failed: %w", pageNumber, err)
				done <- struct{}{}
				return
			}

			// Collect messages from this page for display
			if len(pageResponse.Messages) > 0 {
				allMessages[pageNumber-1] = pageResponse.Messages

				// Display critical messages immediately (errors and warnings)
				criticalMessages := make([]ZBAPIMessage, 0)
				for _, msg := range pageResponse.Messages {
					if msg.Type == "E" || msg.Type == "W" {
						criticalMessages = append(criticalMessages, msg)
					}
				}
				if len(criticalMessages) > 0 {
					DisplaySAPMessages(criticalMessages, fmt.Sprintf("Page %d Critical Messages", pageNumber))
				}
			}

			// Extract page data from structured response
			var pageData string
			if pageResponse.Structured != nil && pageResponse.Structured.RawData != nil {
				if data, exists := pageResponse.Structured.RawData["PAGE_DATA"]; exists {
					pageData = data
				}
			}

			if pageData == "" {
				errors[pageNumber-1] = fmt.Errorf("page %d returned no data", pageNumber)
			} else {
				pages[pageNumber-1] = pageData
				if c.debug {
					log.Printf("[SAP-DEBUG] ✅ Page %d retrieved (%d chars)", pageNumber, len(pageData))
				}
			}

			done <- struct{}{}
		}(pageNum)
	}

	// Wait for all pages to complete
	for i := 0; i < paginationData.TOTAL_PAGES; i++ {
		<-done
	}

	// Check for errors
	for _, err := range errors {
		if err != nil {
			return nil, fmt.Errorf("page retrieval failed: %w", err)
		}
	}

	// Display summary of all messages from pagination
	var allPaginationMessages []ZBAPIMessage
	for _, pageMessages := range allMessages {
		allPaginationMessages = append(allPaginationMessages, pageMessages...)
	}

	if len(allPaginationMessages) > 0 {
		// Show summary for debug or if there are informational messages not shown yet
		if c.debug {
			DisplaySAPMessages(allPaginationMessages, "Pagination Summary - All Messages")
		} else {
			// Show only non-critical messages that weren't displayed during page processing
			infoMessages := make([]ZBAPIMessage, 0)
			for _, msg := range allPaginationMessages {
				if msg.Type != "E" && msg.Type != "W" { // Skip errors/warnings (already shown)
					infoMessages = append(infoMessages, msg)
				}
			}
			if len(infoMessages) > 0 {
				DisplaySAPMessages(infoMessages, "Pagination Info Messages")
			}
		}
	}

	// Reassemble pages with smart JSON reconstruction
	responseStr, err := c.reassembleJSONPages(pages)
	if err != nil {
		return nil, fmt.Errorf("failed to reassemble JSON pages: %w", err)
	}

	if c.debug {
		log.Printf("[SAP-DEBUG] 🔧 Reassembled %d pages into %d chars", len(pages), len(responseStr))
	}

	// For XML systems, the page data is HTML-encoded XML that needs to be decoded and cleaned
	if strings.Contains(responseStr, "&lt;?xml") {
		// HTML decode the escaped XML
		responseStr = strings.ReplaceAll(responseStr, "&lt;", "<")
		responseStr = strings.ReplaceAll(responseStr, "&gt;", ">")
		responseStr = strings.ReplaceAll(responseStr, "&amp;", "&")
		responseStr = strings.ReplaceAll(responseStr, "&quot;", "\"")
		responseStr = strings.ReplaceAll(responseStr, "&#39;", "'")

		// Clean UTF-16 BOM and encoding issues
		responseStr = c.cleanXMLEncoding(responseStr)

		if c.debug {
			log.Printf("[SAP-DEBUG] 🔧 Decoded HTML-escaped XML and cleaned encoding")
			log.Printf("[SAP-DEBUG] 📄 First 200 chars after decode: %s", responseStr[:min(200, len(responseStr))])
		}
	}

	if c.debug {
		log.Printf("[SAP-DEBUG] 📦 Final response: %d chars", len(responseStr))
	}

	// Parse the final response - detect XML vs JSON format
	var responseData json.RawMessage
	if strings.Contains(responseStr, "<?xml") {
		// This is XML response - parse as XML and convert to JSON
		xmlResp, err := c.unmarshalFromXML(responseStr)
		if err != nil {
			return nil, fmt.Errorf("failed to parse final XML response: %w", err)
		}

		// Convert XML response to JSON format for consistent processing
		if xmlResp.Data != nil {
			responseData = xmlResp.Data
		} else {
			responseData = json.RawMessage("{}")
		}

		if c.debug {
			log.Printf("[SAP-DEBUG] 🔧 Parsed final response as XML, converted to JSON")
		}
	} else {
		// This is JSON response - parse directly
		if err := json.Unmarshal([]byte(responseStr), &responseData); err != nil {
			return nil, fmt.Errorf("failed to parse final response: %w", err)
		}

		if c.debug {
			log.Printf("[SAP-DEBUG] 🔧 Parsed final response as JSON")
		}
	}

	// Build final structured response
	finalStructured := ZBAPIStructuredResponse{
		Status:  "success",
		Data:    responseData,
		RawData: make(map[string]string),
		DebugInfo: ZBAPIDebugInfo{
			CommandCalled:  "paginated_response",
			ParamCount:     len(pages),
			ResultType:     "paginated",
			ProcessingTime: paginatedResponse.DebugInfo.ProcessingTime,
		},
	}

	// Combine all messages from pagination and original request
	combinedMessages := originalMessages
	combinedMessages = append(combinedMessages, allPaginationMessages...)

	// Build final ZBAPIResponse using the same structure as non-paginated responses
	response := &ZBAPIResponse{
		Structured:     &finalStructured,
		Decompressed:   responseStr,
		Messages:       combinedMessages,
		OriginalSize:   len(responseStr),
		ProcessingTime: paginatedResponse.DebugInfo.ProcessingTime,
		DebugMode:      debug,
	}

	if c.debug {
		log.Printf("[SAP-DEBUG] 📊 Paginated response assembled: %d total messages, %d chars",
			len(combinedMessages), len(responseStr))
	}

	return response, nil
}

// reassembleJSONPages intelligently reconstructs JSON from paginated fragments
func (c *Connection) reassembleJSONPages(pages []string) (string, error) {
	if len(pages) == 0 {
		return "", fmt.Errorf("no pages to reassemble")
	}

	if len(pages) == 1 {
		// Single page - return as-is
		return pages[0], nil
	}

	if c.debug {
		log.Printf("[SAP-DEBUG] 🔧 JSON reassembly: concatenating %d character-split fragments", len(pages))
		for i, page := range pages {
			preview := page
			if len(page) > 100 {
				preview = page[:100] + "..."
			}
			log.Printf("[SAP-DEBUG] 📄 Fragment %d (%d chars): %s", i+1, len(page), preview)
		}
	}

	// For character-split fragments from ABAP pagination, use direct concatenation
	// These fragments are split at arbitrary character boundaries and must be concatenated to form valid JSON
	var result strings.Builder
	for _, page := range pages {
		result.WriteString(page)
	}

	reassembled := result.String()

	if c.debug {
		log.Printf("[SAP-DEBUG] ✅ Reassembled %d fragments into %d chars", len(pages), len(reassembled))
		// Validate the reassembled JSON
		var testJSON interface{}
		if err := json.Unmarshal([]byte(reassembled), &testJSON); err != nil {
			log.Printf("[SAP-DEBUG] ⚠️ Warning: Reassembled JSON validation failed: %v", err)
		} else {
			log.Printf("[SAP-DEBUG] ✅ Reassembled JSON is valid")
		}
	}

	return reassembled, nil
}

// ExecuteABAPClassMethod executes any SAP class method using CLASS->METHOD format
// Use for: Core utilities, class-based dynamic tools, class-based resources, any SAP class method
func (c *Connection) ExecuteABAPClassMethod(className, methodName string, params []Parameter, debug bool) (*ZBAPIResponse, []ZBAPIMessage, error) {
	// Convert to uppercase as required by SAP
	className = strings.ToUpper(className)
	methodName = strings.ToUpper(methodName)

	// Create CLASS->METHOD command string
	command := fmt.Sprintf("%s->%s", className, methodName)

	if debug {
		log.Printf("[SAP-DEBUG] 🎯 Executing ABAP class method: %s", command)
		log.Printf("[SAP-DEBUG] 📋 Parameters (%d):", len(params))
		for _, p := range params {
			log.Printf("[SAP-DEBUG]    %s = %s... (%d chars)", p.Name, truncateString(p.Value, 50), len(p.Value))
		}
	}

	// Execute using compressed connection with debug parameter
	resultParams, err := c.ExecuteCommand(command, params, debug)
	if err != nil {
		return nil, nil, err
	}

	// Extract messages from strong-typed ZBAPI response
	messages := resultParams.Messages

	return resultParams, messages, nil
}

// ExecuteABAPProgramSubroutine executes any SAP program subroutine using PROGRAM:SUBROUTINE format
// Use for: Program-based dynamic tools, program-based resources, any SAP program subroutine
func (c *Connection) ExecuteABAPProgramSubroutine(programName, subroutineName string, params []Parameter, debug bool) (*ZBAPIResponse, []ZBAPIMessage, error) {
	// Convert to uppercase as required by SAP
	programName = strings.ToUpper(programName)
	subroutineName = strings.ToUpper(subroutineName)

	// Create PROGRAM:SUBROUTINE command string
	command := fmt.Sprintf("%s:%s", programName, subroutineName)

	if debug {
		log.Printf("[SAP-DEBUG] 🎯 Executing ABAP program subroutine: %s", command)
		log.Printf("[SAP-DEBUG] 📋 Parameters (%d):", len(params))
		for _, p := range params {
			log.Printf("[SAP-DEBUG]    %s = %s... (%d chars)", p.Name, truncateString(p.Value, 50), len(p.Value))
		}
	}

	// Execute using compressed connection with debug parameter
	resultParams, err := c.ExecuteCommand(command, params, debug)
	if err != nil {
		return nil, nil, err
	}

	// Extract messages from strong-typed ZBAPI response
	messages := resultParams.Messages

	return resultParams, messages, nil
}

// extractSAPMessages method removed - functionality consolidated into inline message extraction
// This eliminates 32 lines of dead code that was never called anywhere in the codebase

// DisplaySAPMessages displays SAP messages in LLM-friendly format
func DisplaySAPMessages(messages []ZBAPIMessage, title string) {
	if len(messages) == 0 {
		return
	}

	log.Printf("\n📋 %s:\n", title)
	for _, msg := range messages {
		switch msg.Type {
		case "E":
			log.Printf("  ❌ ERROR: %s\n", msg.Message)
		case "W":
			log.Printf("  ⚠️ WARNING: %s\n", msg.Message)
		case "S":
			log.Printf("  ✅ SUCCESS: %s\n", msg.Message)
		case "I":
			log.Printf("  ℹ️ INFO: %s\n", msg.Message)
		case "T":
			log.Printf("  🔧 TRACE: %s\n", msg.Message)
		case "D":
			log.Printf("  📊 DATA: %s\n", msg.Message)
		case "P":
			log.Printf("  📈 PROGRESS: %s\n", msg.Message)
		default:
			log.Printf("  📝 %s: %s\n", msg.Type, msg.Message)
		}
	}
}

// generateMessageID generates a 32-char GUID for MSG_ID (matches ABAP CHAR32)
func (c *Connection) generateMessageID() string {
	// Generate proper GUID format using crypto/rand for uniqueness
	b := make([]byte, 16)
	_, err := rand.Read(b)
	if err != nil {
		// Fallback to time-based ID if random fails
		now := time.Now()
		return fmt.Sprintf("%08X%08X%08X%08X",
			uint32(now.UnixNano()), uint32(now.UnixNano()>>32),
			uint32(now.UnixMilli()), uint32(now.Second()))
	}
	// Return 32-char uppercase hex string
	return fmt.Sprintf("%08X%08X%08X%08X",
		binary.BigEndian.Uint32(b[0:4]),
		binary.BigEndian.Uint32(b[4:8]),
		binary.BigEndian.Uint32(b[8:12]),
		binary.BigEndian.Uint32(b[12:16]))
}

// getStringValue safely extracts string value from interface{}
func getStringValue(data map[string]interface{}, key string) string {
	if val, ok := data[key]; ok {
		if strVal, ok := val.(string); ok {
			return strVal
		}
	}
	return ""
}

// truncateString truncates a string for display
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

// Types moved to types.go for centralization
// Creating aliases for backward compatibility while maintaining existing function signatures

type (
	// Parameter type alias - actual definition in types.go
	ConnectionParameter = Parameter
	// Message type alias - now consolidated into ZBAPIMessage
	ConnectionMessage = ZBAPIMessage
)

// legacyClientID matches the system IDs that older releases wrote: three
// letters or digits, a dash and a three-digit client (for example B4X).
var legacyClientID = regexp.MustCompile(`^[A-Za-z0-9]{3}-([0-9]{3})$`)

// LegacyClient returns the client that an old-style system ID carries
// ("DEV" gives "100"), or "" for any other ID. It exists only so that
// configuration files written by older releases, which have no client setting,
// keep working. A system ID is otherwise an opaque name (normally the SID).
func LegacyClient(systemID string) string {
	if m := legacyClientID.FindStringSubmatch(strings.TrimSpace(systemID)); m != nil {
		return m[1]
	}
	return ""
}

// NewConnectionFromSystemID creates a new SAP connection. client is the SAP
// client to log on to; when it is empty no client is sent and the system's
// default logon client applies.
func NewConnectionFromSystemID(host, systemNumber, systemID, client, username, password, language, sapRouter string, debug bool) (*Connection, error) {
	if strings.TrimSpace(systemID) == "" {
		return nil, fmt.Errorf("system-id is required")
	}

	params := ConnectionParams{
		Host:         host,
		SystemNumber: systemNumber,
		Client:       client,
		Username:     username,
		Password:     password,
		Language:     language,
		SAPRouter:    sapRouter,
		SystemID:     systemID,
	}

	return NewConnection(params, debug)
}

// executeWithInputPaging handles large inputs by splitting them into pages
//
// Input Structure Type: Paginated input requests (MSG_TYPE = 'P')
// - Uses MSG_ID for correlation (no separate REQUEST_ID needed)
// - PAGE_NUM and TOTAL_PAGES in proper fields (not ERROR_MESSAGE)
// - Sends pages sequentially until all are acknowledged
//
// Response Structure: Always consistent {status, data, raw_data, debug_info} format
func (c *Connection) executeWithInputPaging(command string, data string, msgID string) (*ZBAPIResponse, error) {
	pageSize := c.constraints.PagingInputThreshold // Use dynamic constraint from SAP
	dataSize := len(data)

	// Safety check for zero page size
	if pageSize <= 0 {
		return nil, fmt.Errorf("invalid input paging threshold: %d - system constraints not properly loaded", pageSize)
	}

	// Validate total input size before starting pagination
	if dataSize > c.constraints.MaxInputKB*1024 {
		// Build structured error response matching ZBAPI format
		errorData := map[string]interface{}{
			"error_type":      "INPUT_TOTAL_SIZE_EXCEEDED",
			"current_size_kb": dataSize / 1024,
			"limit_kb":        c.constraints.MaxInputKB,
		}

		errorJSON, _ := json.Marshal(errorData)
		zbAPIError := ZBAPIStructuredResponse{
			Status:  "error",
			Data:    errorJSON,
			RawData: make(map[string]string),
			DebugInfo: ZBAPIDebugInfo{
				CommandCalled:  command,
				ParamCount:     0,
				ResultType:     "error",
				ProcessingTime: "0ms",
			},
		}

		errorResponse := buildConsistentErrorResponse(
			&zbAPIError, string(errorJSON), []ZBAPIMessage{},
			dataSize, "0ms", c.debug,
		)

		return errorResponse, fmt.Errorf("input size (%d KB) exceeds maximum (%d KB) during input pagination",
			dataSize/1024, c.constraints.MaxInputKB)
	}

	totalPages := (dataSize + pageSize - 1) / pageSize

	if c.debug {
		log.Printf("[SAP-DEBUG] 📄 Input pagination: splitting %d chars into %d pages (page size: %d)",
			dataSize, totalPages, pageSize)
	}

	// Send all input pages sequentially
	for page := 1; page <= totalPages; page++ {
		start := (page - 1) * pageSize
		end := start + pageSize
		if end > dataSize {
			end = dataSize
		}

		pageData := data[start:end]

		if c.debug {
			log.Printf("[SAP-DEBUG] 📤 Sending input page %d/%d (%d chars)", page, totalPages, len(pageData))
		}

		// Create paginated input request using strong types
		dataExchange := ZMCPDataExchange{
			MSG_TYPE:      MsgTypePaging, // Use strong type constant
			MSG_ID:        msgID,         // Same MSG_ID for all pages - no separate requestID
			COMMAND:       command,
			DATA:          pageData,
			ORIGINAL_SIZE: dataSize, // Total original size
			ERROR_FLAG:    "",
			ERROR_MESSAGE: "",         // Clean - no metadata hijacking
			PAGE_NUM:      page,       // Proper field for page number
			TOTAL_PAGES:   totalPages, // Proper field for total pages
		}

		rfcParams := map[string]interface{}{
			"IT_DATA":     []interface{}{dataExchange},
			"ET_DATA":     []interface{}{},
			"ET_MESSAGES": []interface{}{},
		}

		// Execute RFC call
		result, err := c.conn.Call("ZBAPI_SAPFEVER_MCP_RFC", rfcParams)
		if err != nil {
			return nil, fmt.Errorf("failed to send input page %d: %w", page, err)
		}

		// Extract ET_MESSAGES - processed but not logged to avoid duplication

		// For all pages except the last, expect acknowledgment
		if page < totalPages {
			if !c.verifyPageAcknowledgment(result, page) {
				return nil, fmt.Errorf("input page %d not acknowledged properly", page)
			}
		} else {
			// Last page - process the actual response
			if c.debug {
				log.Printf("[SAP-DEBUG] ✅ All input pages sent, processing final response")
			}
			return c.processInputPagingResponse(result, msgID)
		}
	}

	return nil, fmt.Errorf("input pagination completed unexpectedly")
}

// verifyPageAcknowledgment checks if SAP acknowledged receiving the input page
func (c *Connection) verifyPageAcknowledgment(result map[string]interface{}, expectedPage int) bool {
	// Extract ET_MESSAGES - processed but not logged to avoid duplication

	etData, ok := result["ET_DATA"].([]interface{})
	if !ok || len(etData) == 0 {
		if c.debug {
			log.Printf("[SAP-DEBUG] ⚠️  No acknowledgment data received for page %d", expectedPage)
		}
		return false
	}

	// Check for acknowledgment response
	for _, item := range etData {
		if data, ok := item.(map[string]interface{}); ok {
			if data["MSG_TYPE"] == "A" { // A = Acknowledgment
				errorMsg := getStringValue(data, "ERROR_MESSAGE")
				if c.debug {
					log.Printf("[SAP-DEBUG] 📨 Page acknowledgment: %s", errorMsg)
				}
				return true
			}
		}
	}

	return false
}

// processInputPagingResponse processes the final response after all input pages have been sent
func (c *Connection) processInputPagingResponse(result map[string]interface{}, msgID string) (*ZBAPIResponse, error) {
	// Extract ET_MESSAGES - processed but not logged to avoid duplication

	// Extract compressed response
	etData, ok := result["ET_DATA"].([]interface{})
	if !ok || len(etData) == 0 {
		return nil, fmt.Errorf("no compressed response data received after input pagination")
	}

	// Find response for our message ID
	var responseData *ZMCPDataExchange
	if c.debug {
		log.Printf("[SAP-DEBUG] 🔍 Looking for response with MSG_ID=%s, MSG_TYPE=S in %d items", msgID, len(etData))
	}
	for i, item := range etData {
		if data, ok := item.(map[string]interface{}); ok {
			itemMsgID := getStringValue(data, "MSG_ID")
			itemMsgType := getStringValue(data, "MSG_TYPE")
			if c.debug {
				log.Printf("[SAP-DEBUG] 🔍 Item %d: MSG_ID=%s, MSG_TYPE=%s", i, itemMsgID, itemMsgType)
			}
			if itemMsgID == msgID && itemMsgType == "S" {
				responseData = &ZMCPDataExchange{
					MSG_TYPE:      itemMsgType,
					MSG_ID:        itemMsgID,
					COMMAND:       getStringValue(data, "COMMAND"),
					DATA:          getStringValue(data, "DATA"),
					ORIGINAL_SIZE: getIntValue(getStringValue(data, "ORIGINAL_SIZE")),
					ERROR_FLAG:    getStringValue(data, "ERROR_FLAG"),
					ERROR_MESSAGE: getStringValue(data, "ERROR_MESSAGE"),
					PAGE_NUM:      getIntValue(getStringValue(data, "PAGE_NUM")),
					TOTAL_PAGES:   getIntValue(getStringValue(data, "TOTAL_PAGES")),
				}
				if c.debug {
					log.Printf("[SAP-DEBUG] ✅ Found matching response for MSG_ID=%s", msgID)
				}
				break
			}
		}
	}

	if responseData == nil {
		if c.debug {
			log.Printf("[SAP-DEBUG] ❌ No matching response found for MSG_ID=%s", msgID)
		}
		return nil, fmt.Errorf("no response found for message ID %s after input pagination", msgID)
	}

	// Check for errors
	if responseData.ERROR_FLAG == "X" {
		return nil, fmt.Errorf("SAP error after input pagination: %s", responseData.ERROR_MESSAGE)
	}

	// Get response data
	responseStr := responseData.DATA
	if c.debug {
		log.Printf("[SAP-DEBUG] 📤 Input pagination response: %d chars", len(responseStr))
	}

	// Parse ZBAPI structured response format (handle both JSON and XML)
	var zbAPIResponse *ZBAPIStructuredResponse
	var err error

	// Auto-detect JSON vs XML response format
	if c.isXMLMode() || strings.HasPrefix(responseStr, "<?xml") || strings.HasPrefix(responseStr, "\ufeff<?xml") {
		// XML response - use XML parsing
		zbAPIResponse, err = c.unmarshalFromXML(responseStr)
		if err != nil {
			return nil, fmt.Errorf("failed to unmarshal XML ZBAPI response after input pagination: %w", err)
		}
	} else {
		// JSON response - use JSON parsing
		var zbAPIResponseStruct ZBAPIStructuredResponse
		if err := json.Unmarshal([]byte(responseStr), &zbAPIResponseStruct); err != nil {
			return nil, fmt.Errorf("failed to unmarshal JSON ZBAPI response after input pagination: %w", err)
		}
		zbAPIResponse = &zbAPIResponseStruct
	}

	// For input pagination responses, we only need to validate basic success status
	// Input pagination responses have a simpler structure and don't need full ZBAPI validation
	if zbAPIResponse.Status == "" {
		return nil, fmt.Errorf("input pagination response missing status field")
	}
	if zbAPIResponse.Status != "success" {
		return nil, fmt.Errorf("input pagination failed with status: %s", zbAPIResponse.Status)
	}

	// Extract SAP messages from ET_MESSAGES early for use in error handling
	// ZBAPI already filtered messages based on debug flag
	var sapMessages []ZBAPIMessage
	if etMessages, ok := result["ET_MESSAGES"].([]interface{}); ok && len(etMessages) > 0 {
		for _, msg := range etMessages {
			if msgData, ok := msg.(map[string]interface{}); ok {
				// Extract all BAPIRET2 fields from ET_MESSAGES to match SAP structure
				message := ZBAPIMessage{
					// Core fields (always present)
					Type:    getStringValue(msgData, "TYPE"),
					ID:      getStringValue(msgData, "ID"),
					Number:  getStringValue(msgData, "NUMBER"),
					Message: getStringValue(msgData, "MESSAGE"),

					// Extended BAPIRET2 fields (optional, from ZBAPI ET_MESSAGES)
					LogNo:     getStringValue(msgData, "LOG_NO"),
					LogMsgNo:  getStringValue(msgData, "LOG_MSG_NO"),
					MessageV1: getStringValue(msgData, "MESSAGE_V1"),
					MessageV2: getStringValue(msgData, "MESSAGE_V2"),
					MessageV3: getStringValue(msgData, "MESSAGE_V3"),
					MessageV4: getStringValue(msgData, "MESSAGE_V4"),
					Parameter: getStringValue(msgData, "PARAMETER"),
					Field:     getStringValue(msgData, "FIELD"),
					System:    getStringValue(msgData, "SYSTEM"),
				}

				// Handle Row field (integer conversion)
				if rowVal, exists := msgData["ROW"]; exists {
					if rowFloat, ok := rowVal.(float64); ok {
						message.Row = int(rowFloat)
					} else if rowStr, ok := rowVal.(string); ok && rowStr != "" {
						if rowInt := getIntValue(rowStr); rowInt > 0 {
							message.Row = rowInt
						}
					}
				}

				// Include all messages - ZBAPI already filtered them based on debug flag
				sapMessages = append(sapMessages, message)
			}
		}
	}

	// Handle error responses after input pagination
	if zbAPIResponse.Status == "error" {
		if err := validateZBAPIErrorResponse(zbAPIResponse); err != nil {
			return nil, fmt.Errorf("ZBAPI error response validation failed after input pagination: %w", err)
		}

		errorType := extractZBAPIErrorType(zbAPIResponse)
		errorMsg := fmt.Sprintf("ZBAPI %s after input pagination", errorType)

		// Build error response with full context using consistent structure
		errorResponse := buildConsistentErrorResponse(
			zbAPIResponse, responseStr, sapMessages,
			len(responseStr), zbAPIResponse.DebugInfo.ProcessingTime, c.debug,
		)

		return errorResponse, errors.New(errorMsg)
	}

	// Check for pagination response (output pagination after input pagination)
	if zbAPIResponse.Status == "paginated" {
		if c.debug {
			log.Printf("[SAP-DEBUG] 🔄 Output pagination detected after input pagination - retrieving pages")
		}
		// TODO: Update handlePaginatedResponse to return ZBAPIResponse
		return nil, fmt.Errorf("output pagination after input pagination not yet supported with strong typing")
	}

	// Messages already extracted above for consistent error handling

	// Build strong-typed response with consistent structure
	response := buildConsistentErrorResponse(
		zbAPIResponse, responseStr, sapMessages,
		len(responseStr), zbAPIResponse.DebugInfo.ProcessingTime, c.debug,
	)

	if c.debug {
		log.Printf("[SAP-DEBUG] 📊 Input pagination completed: status=%s, messages=%d, debug=%v",
			zbAPIResponse.Status, len(sapMessages), c.debug)
	}

	return response, nil
}

// generateRequestID is deprecated - use generateMessageID for consistent GUID generation

// GetInputThreshold returns the input pagination threshold from system constraints
func (c *Connection) GetInputThreshold() int {
	return c.constraints.PagingInputThreshold
}

// validateStandardResponseFormat validates that all ZBAPI responses follow the standard format
func validateStandardResponseFormat(response *ZBAPIStructuredResponse) error {
	if response == nil {
		return fmt.Errorf("response is nil")
	}

	// Validate required fields
	if response.Status == "" {
		return fmt.Errorf("missing required 'status' field")
	}

	validStatuses := map[string]bool{
		"success":   true,
		"error":     true,
		"paginated": true,
	}

	if !validStatuses[response.Status] {
		return fmt.Errorf("invalid status value: %s", response.Status)
	}

	// Validate data field exists (can be null but must be present)
	if response.Data == nil {
		return fmt.Errorf("missing 'data' field")
	}

	// Validate raw_data field exists (can be empty but must be present)
	if response.RawData == nil {
		return fmt.Errorf("missing 'raw_data' field")
	}

	// Validate debug_info field exists
	if response.DebugInfo.CommandCalled == "" {
		return fmt.Errorf("missing 'debug_info.command_called' field")
	}

	return nil
}

// validateZBAPIErrorResponse validates structured error responses from ZBAPI
func validateZBAPIErrorResponse(response *ZBAPIStructuredResponse) error {
	if response.Status != "error" {
		return fmt.Errorf("not an error response")
	}

	// Parse error data to validate structure
	if response.Data == nil {
		return fmt.Errorf("error response missing data field")
	}

	// Convert RawMessage to map for validation
	var errorData map[string]interface{}
	if err := json.Unmarshal(response.Data, &errorData); err != nil {
		return fmt.Errorf("failed to unmarshal error data: %w", err)
	}

	// Validate required error fields
	if _, exists := errorData["error_type"]; !exists {
		return fmt.Errorf("error response missing error_type field")
	}

	return nil
}

// extractZBAPIErrorType extracts the error type from a ZBAPI error response
func extractZBAPIErrorType(response *ZBAPIStructuredResponse) string {
	if response == nil || response.Status != "error" || response.Data == nil {
		return "unknown_error"
	}

	var errorData map[string]interface{}
	if err := json.Unmarshal(response.Data, &errorData); err != nil {
		return "unknown_error"
	}

	if errorType, exists := errorData["error_type"]; exists {
		if errorTypeStr, ok := errorType.(string); ok {
			return errorTypeStr
		}
	}

	return "unknown_error"
}

// GetOutputThreshold returns the output pagination threshold from system constraints
func (c *Connection) GetOutputThreshold() int {
	return c.constraints.PagingOutputThreshold
}

// GetSystemID returns the system ID from connection parameters
func (c *Connection) GetSystemID() string {
	return c.params.SystemID
}

// GetClient returns the client from connection parameters
func (c *Connection) GetClient() string {
	return c.params.Client
}

// GetUser returns the username from connection parameters
func (c *Connection) GetUser() string {
	return c.params.Username
}

// ZBAPI already handles message filtering based on debug flag,
// so Go side should display all messages that ZBAPI sends

// buildConsistentErrorResponse creates a consistent error response structure
func buildConsistentErrorResponse(zbAPIResponse *ZBAPIStructuredResponse, responseData string,
	sapMessages []ZBAPIMessage, dataSize int, processingTime string, debugMode bool) *ZBAPIResponse {

	return &ZBAPIResponse{
		Structured:     zbAPIResponse,
		Decompressed:   responseData,
		Messages:       sapMessages, // Include all messages - ZBAPI already filtered them
		OriginalSize:   dataSize,
		ProcessingTime: processingTime,
		DebugMode:      debugMode,
	}
}

// buildXMLParsingErrorResponse creates error response with ET_MESSAGES when XML parsing fails
func buildXMLParsingErrorResponse(parseErr error, sapMessages []ZBAPIMessage, responseStr string, debugMode bool) *ZBAPIResponse {
	errorData := map[string]interface{}{
		"error_type":       "XML_PARSING_ERROR",
		"parse_error":      parseErr.Error(),
		"response_preview": responseStr[:min(len(responseStr), 500)],
	}

	errorJSON, _ := json.Marshal(errorData)
	zbAPIError := ZBAPIStructuredResponse{
		Status:  "error",
		Data:    errorJSON,
		RawData: make(map[string]string),
		DebugInfo: ZBAPIDebugInfo{
			CommandCalled:  "unknown",
			ResultType:     "xml_parse_error",
			ProcessingTime: "unknown",
		},
	}

	return &ZBAPIResponse{
		Structured:     &zbAPIError,
		Decompressed:   string(errorJSON),
		Messages:       sapMessages, // Include ET_MESSAGES from ZBAPI
		OriginalSize:   len(responseStr),
		ProcessingTime: "unknown",
		DebugMode:      debugMode,
	}
}

// min returns the minimum of two integers
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// getIntValue safely converts string to integer, returning 0 if invalid
func getIntValue(value string) int {
	if value == "" {
		return 0
	}

	// Try to parse the string as integer
	var intVal int
	if n, err := fmt.Sscanf(value, "%d", &intVal); n == 1 && err == nil {
		return intVal
	}

	return 0
}

// errorFromMessages turns the error messages of an RFC call that returned no
// response row into a structured error response. Message types E, A and X are
// errors. It returns (nil, nil) when there is no error message.
func errorFromMessages(command string, paramCount int, sapMessages []ZBAPIMessage, debug bool) (*ZBAPIResponse, error) {
	var errorMessages []string
	for _, msg := range sapMessages {
		if msg.Type == "E" || msg.Type == "A" || msg.Type == "X" {
			errorMessages = append(errorMessages, msg.Message)
		}
	}
	if len(errorMessages) == 0 {
		return nil, nil
	}
	errorData := map[string]interface{}{
		"error_type":    "TOOL_EXECUTION_ERROR",
		"error_details": errorMessages,
	}
	errorJSON, _ := json.Marshal(errorData)
	zbAPIError := ZBAPIStructuredResponse{
		Status:  "error",
		Data:    errorJSON,
		RawData: make(map[string]string),
		DebugInfo: ZBAPIDebugInfo{
			CommandCalled:  command,
			ParamCount:     paramCount,
			ResultType:     "error",
			ProcessingTime: "unknown",
		},
	}
	errorResponse := buildConsistentErrorResponse(&zbAPIError, string(errorJSON), sapMessages, 0, "unknown", debug)
	return errorResponse, NewToolFailure(errorMessages)
}

// hasErrorMessage reports an E, A or X message.
func hasErrorMessage(msgs []ZBAPIMessage) bool {
	for _, m := range msgs {
		if m.Type == "E" || m.Type == "A" || m.Type == "X" {
			return true
		}
	}
	return false
}

// innerErrorText reads the DATA of a structured response and returns the
// error text when it is an error object ({"STATUS":"error","ERROR":...}),
// also when DATA is that object encoded as a JSON string; "" otherwise.
func innerErrorText(data json.RawMessage) string {
	if len(data) == 0 {
		return ""
	}
	var obj map[string]interface{}
	if err := json.Unmarshal(data, &obj); err != nil {
		var str string
		if json.Unmarshal(data, &str) != nil || json.Unmarshal([]byte(str), &obj) != nil {
			return ""
		}
	}
	status := ""
	for _, k := range []string{"STATUS", "status"} {
		if v, ok := obj[k].(string); ok {
			status = v
		}
	}
	if !strings.EqualFold(status, "error") {
		return ""
	}
	for _, k := range []string{"ERROR", "error", "MESSAGE", "message"} {
		if v, ok := obj[k].(string); ok && v != "" {
			return v
		}
	}
	return "the call failed"
}

// DecodeCallResult is decodeCallResult for tests in other packages: it decodes
// a recorded ET_MESSAGES / ET_DATA answer without an RFC connection.
func (c *Connection) DecodeCallResult(result map[string]interface{}, msgID, command string, params []Parameter, debug bool) (*ZBAPIResponse, error) {
	return c.decodeCallResult(result, msgID, command, params, debug)
}

// ToolFailure is a tool or resource call that SAP answered with E, A or X
// messages. Its text is the SAP lines only, one per line, with no prefix: the
// CLI and the MCP server add their own once (a pinned two-line text stays two
// lines).
type ToolFailure struct{ Lines []string }

func (e *ToolFailure) Error() string { return strings.Join(e.Lines, "\n") }

// NewToolFailure builds a ToolFailure from message texts. A leading "Error: "
// in a text is dropped (the caller prints its own), and empty texts are skipped.
func NewToolFailure(texts []string) *ToolFailure {
	f := &ToolFailure{}
	for _, t := range texts {
		t = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t), "Error: "))
		if t != "" {
			f.Lines = append(f.Lines, t)
		}
	}
	if len(f.Lines) == 0 {
		f.Lines = []string{"the call failed"}
	}
	return f
}
