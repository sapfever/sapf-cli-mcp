// SPDX-License-Identifier: Apache-2.0

package sap

import (
	"encoding/json"
	"fmt"
)

// MockSAPConnection implements Connection interface for testing
type MockSAPConnection struct {
	// Configuration
	SystemID        string
	ConnectedStatus bool
	FailConnection  bool

	// Response configuration
	ExecuteResponses map[string]*ZBAPIResponse
	ExecuteErrors    map[string]error
	ExecuteCallCount map[string]int

	// System info responses
	SystemInfoResponse map[string]interface{}
	SystemInfoError    error

	// Infrastructure status
	InfrastructureStatus *MethodStatus
	InfrastructureError  error

	// System constraints
	SystemConstraints SystemConstraints
	ConstraintsError  error
}

// NewMockSAPConnection creates a new mock SAP connection for testing
// This function is public and can be used by other packages for testing
func NewMockSAPConnection(systemID string) *MockSAPConnection {
	mock := &MockSAPConnection{
		SystemID:         systemID,
		ConnectedStatus:  true,
		FailConnection:   false,
		ExecuteResponses: make(map[string]*ZBAPIResponse),
		ExecuteErrors:    make(map[string]error),
		ExecuteCallCount: make(map[string]int),
		SystemInfoResponse: map[string]interface{}{
			"system_id": systemID,
			"client":    "001",
			"user":      "test_user",
			"language":  "EN",
		},
		InfrastructureStatus: &MethodStatus{
			ValidateProgramStatus: "success",
			CreateProgramStatus:   "success",
			UpdateProgramStatus:   "success",
		},
		SystemConstraints: SystemConstraints{
			MaxInputKB:            1024,
			MaxOutputKB:           2048,
			PagingInputThreshold:  50000,
			PagingOutputThreshold: 100000,
			PagingTTLMinutes:      60,
			MaxParallelCalls:      5,
		},
	}

	// Setup default responses
	mock.SetupDefaultResponses()
	return mock
}

// SetupDefaultResponses configures standard mock responses
func (m *MockSAPConnection) SetupDefaultResponses() {
	// VALIDATE_SAP_DEPLOYMENT response
	m.AddExecuteResponse("VALIDATE_SAP_DEPLOYMENT", &ZBAPIResponse{
		Decompressed: `{"status": "success", "data": {"deployment_valid": true, "version": "1.0.0"}}`,
		Structured: &ZBAPIStructuredResponse{
			Status: "success",
			Data:   json.RawMessage(`{"deployment_valid": true, "version": "1.0.0"}`),
			RawData: map[string]string{
				"deployment_valid": "true",
				"version":          "1.0.0",
			},
			DebugInfo: ZBAPIDebugInfo{
				CommandCalled:  "VALIDATE_SAP_DEPLOYMENT",
				ProcessingTime: "0.123",
			},
		},
		Messages: []ZBAPIMessage{
			{Type: "S", Message: "Deployment validation successful"},
		},
	})

	// TEST_MODE response
	m.AddExecuteResponse("TEST_MODE", &ZBAPIResponse{
		Decompressed: `{"status": "success", "data": {"test_result": "OK", "timestamp": "2024-01-01T00:00:00Z"}}`,
		Structured: &ZBAPIStructuredResponse{
			Status: "success",
			Data:   json.RawMessage(`{"test_result": "OK", "timestamp": "2024-01-01T00:00:00Z"}`),
			RawData: map[string]string{
				"test_result": "OK",
				"timestamp":   "2024-01-01T00:00:00Z",
			},
			DebugInfo: ZBAPIDebugInfo{
				CommandCalled:  "TEST_MODE",
				ProcessingTime: "0.050",
			},
		},
		Messages: []ZBAPIMessage{
			{Type: "S", Message: "Test mode executed successfully"},
		},
	})

	// ABAP validation success response
	m.AddExecuteResponse("VALIDATE_ABAP", &ZBAPIResponse{
		Decompressed: `{"status": "success", "data": {"validation_result": "VALID", "issues": []}}`,
		Structured: &ZBAPIStructuredResponse{
			Status: "success",
			Data:   json.RawMessage(`{"validation_result": "VALID", "issues": []}`),
			RawData: map[string]string{
				"validation_result": "VALID",
				"issues":            "[]",
			},
			DebugInfo: ZBAPIDebugInfo{
				CommandCalled:  "VALIDATE_ABAP",
				ProcessingTime: "0.200",
			},
		},
		Messages: []ZBAPIMessage{
			{Type: "S", Message: "ABAP validation completed"},
		},
	})

	// ABAP creation success response
	m.AddExecuteResponse("CREATE_ABAP", &ZBAPIResponse{
		Decompressed: `{"status": "success", "data": {"creation_result": "SUCCESS", "object_name": "TEST_PROG"}}`,
		Structured: &ZBAPIStructuredResponse{
			Status: "success",
			Data:   json.RawMessage(`{"creation_result": "SUCCESS", "object_name": "TEST_PROG"}`),
			RawData: map[string]string{
				"creation_result": "SUCCESS",
				"object_name":     "TEST_PROG",
			},
			DebugInfo: ZBAPIDebugInfo{
				CommandCalled:  "CREATE_ABAP",
				ProcessingTime: "0.500",
			},
		},
		Messages: []ZBAPIMessage{
			{Type: "S", Message: "ABAP object created successfully"},
		},
	})
}

// AddExecuteResponse adds a mock response for a specific command
func (m *MockSAPConnection) AddExecuteResponse(command string, response *ZBAPIResponse) {
	m.ExecuteResponses[command] = response
}

// AddExecuteError adds a mock error for a specific command
func (m *MockSAPConnection) AddExecuteError(command string, err error) {
	m.ExecuteErrors[command] = err
}

// GetExecuteCallCount returns how many times a command was executed
func (m *MockSAPConnection) GetExecuteCallCount(command string) int {
	return m.ExecuteCallCount[command]
}

// Reset clears all call counts and custom responses
func (m *MockSAPConnection) Reset() {
	m.ExecuteCallCount = make(map[string]int)
	m.ExecuteResponses = make(map[string]*ZBAPIResponse)
	m.ExecuteErrors = make(map[string]error)
	m.SetupDefaultResponses()
}

// Mock implementation of Connection interface methods

func (m *MockSAPConnection) IsConnected() bool {
	return m.ConnectedStatus && !m.FailConnection
}

func (m *MockSAPConnection) Connect() error {
	if m.FailConnection {
		m.ConnectedStatus = false
		return fmt.Errorf("mock connection failed")
	}
	m.ConnectedStatus = true
	return nil
}

func (m *MockSAPConnection) Disconnect() error {
	m.ConnectedStatus = false
	return nil
}

func (m *MockSAPConnection) ExecuteCommand(command string, params []Parameter, debug bool) (*ZBAPIResponse, error) {
	// Increment call count
	m.ExecuteCallCount[command]++

	// Check for configured error
	if err, exists := m.ExecuteErrors[command]; exists {
		return nil, err
	}

	// Check for configured response
	if response, exists := m.ExecuteResponses[command]; exists {
		return response, nil
	}

	// Default response for unknown commands
	defaultResponse := &ZBAPIResponse{
		Decompressed: fmt.Sprintf(`{"status": "success", "data": {"command": "%s", "mock": true}}`, command),
		Structured: &ZBAPIStructuredResponse{
			Status: "success",
			Data:   json.RawMessage(fmt.Sprintf(`{"command": "%s", "mock": true}`, command)),
			RawData: map[string]string{
				"command": command,
				"mock":    "true",
			},
			DebugInfo: ZBAPIDebugInfo{
				CommandCalled:  command,
				ProcessingTime: "0.001",
			},
		},
		Messages: []ZBAPIMessage{
			{Type: "S", Message: fmt.Sprintf("Mock execution of %s", command)},
		},
	}

	return defaultResponse, nil
}

// ExecuteABAPClassMethod implements the ConnectionInterface method
func (m *MockSAPConnection) ExecuteABAPClassMethod(className, methodName string, params []Parameter, debug bool) (*ZBAPIResponse, []ZBAPIMessage, error) {
	// Check connection status first
	if !m.IsConnected() {
		return nil, nil, fmt.Errorf("mock connection not available")
	}

	// Create command from class and method
	command := className + "." + methodName

	// Track specific commands the tests expect
	if className == "ZCL_SAPFEVER_MCP_UTIL" {
		switch methodName {
		case "INTERNAL_VALIDATE_PROGRAM":
			m.ExecuteCallCount["VALIDATE_ABAP"]++
		case "INTERNAL_CREATE_PROGRAM":
			m.ExecuteCallCount["CREATE_ABAP"]++
		case "INTERNAL_UPDATE_PROGRAM":
			m.ExecuteCallCount["UPDATE_ABAP"]++
		}
	}

	response, err := m.ExecuteCommand(command, params, debug)
	if err != nil {
		return nil, nil, err
	}

	// Return response and its messages
	return response, response.Messages, nil
}

// ExecuteABAPProgramSubroutine implements the ConnectionInterface method
func (m *MockSAPConnection) ExecuteABAPProgramSubroutine(programName, subroutineName string, params []Parameter, debug bool) (*ZBAPIResponse, []ZBAPIMessage, error) {
	// Check connection status first
	if !m.IsConnected() {
		return nil, nil, fmt.Errorf("mock connection not available")
	}

	// Create command from program and subroutine
	command := programName + "." + subroutineName

	// Track EXECUTE_PROGRAM calls
	m.ExecuteCallCount["EXECUTE_PROGRAM"]++

	// Check for configured error first (before calling ExecuteCommand)
	if err, exists := m.ExecuteErrors["EXECUTE_PROGRAM"]; exists {
		return nil, nil, err
	}

	response, err := m.ExecuteCommand(command, params, debug)
	if err != nil {
		return nil, nil, err
	}

	// Return response and its messages
	return response, response.Messages, nil
}

// ValidateSAPDeployment performs comprehensive SAP infrastructure validation (implements ConnectionInterface)
func (m *MockSAPConnection) ValidateSAPDeployment(debug bool) (SystemInfo, *MethodStatus, SystemConstraints, error) {
	// Check connection status first
	if !m.IsConnected() {
		return SystemInfo{}, nil, SystemConstraints{}, fmt.Errorf("mock connection not available")
	}

	// Check for configured infrastructure error
	if m.InfrastructureError != nil {
		return SystemInfo{}, nil, SystemConstraints{}, m.InfrastructureError
	}

	// Check for configured system info error
	if m.SystemInfoError != nil {
		return SystemInfo{}, nil, SystemConstraints{}, m.SystemInfoError
	}

	// Return mock data for testing
	systemInfo := SystemInfo{
		SystemID:            m.SystemID,
		Client:              "001",
		ABAPRelease:         "7.50",
		Hostname:            "mockhost",
		Database:            "HDB",
		CurrentUser:         "test_user",
		Language:            "EN",
		Timezone:            "UTC",
		CurrentDate:         "20250101",
		CurrentTime:         "120000",
		ValidationTimestamp: "2025-01-01T12:00:00Z",
		SessionInfo: SessionInfo{
			Transaction: "TEST",
			Program:     "MOCK_PROGRAM",
			Screen:      "1000",
		},
	}

	methodStatus := m.InfrastructureStatus
	if methodStatus == nil {
		methodStatus = &MethodStatus{
			ValidateProgramStatus: "success",
			CreateProgramStatus:   "success",
			UpdateProgramStatus:   "success",
		}
	}

	constraints := m.SystemConstraints
	if m.ConstraintsError != nil {
		return SystemInfo{}, nil, SystemConstraints{}, m.ConstraintsError
	}

	return systemInfo, methodStatus, constraints, nil
}

// Helper methods for testing specific scenarios

// SimulateConnectionFailure configures the mock to fail connections
func (m *MockSAPConnection) SimulateConnectionFailure() {
	m.FailConnection = true
	m.ConnectedStatus = false
}

// SimulateValidationError configures ABAP validation to fail
func (m *MockSAPConnection) SimulateValidationError() {
	m.AddExecuteResponse("ZCL_SAPFEVER_MCP_UTIL.INTERNAL_VALIDATE_PROGRAM", &ZBAPIResponse{
		Decompressed: `{"status": "error", "data": {"validation_result": "INVALID", "issues": [{"line": 10, "message": "Syntax error"}]}}`,
		Structured: &ZBAPIStructuredResponse{
			Status: "error",
			Data:   json.RawMessage(`{"validation_result": "INVALID", "issues": [{"line": 10, "message": "Syntax error"}]}`),
			RawData: map[string]string{
				"validation_result": "INVALID",
				"issues":            `[{"line": 10, "message": "Syntax error"}]`,
			},
			DebugInfo: ZBAPIDebugInfo{
				CommandCalled:  "ZCL_SAPFEVER_MCP_UTIL.INTERNAL_VALIDATE_PROGRAM",
				ProcessingTime: "0.100",
			},
		},
		Messages: []ZBAPIMessage{
			{Type: "E", Message: "ABAP validation failed: Syntax error at line 10"},
		},
	})
}

// SimulatePaginationResponse configures a paginated response
func (m *MockSAPConnection) SimulatePaginationResponse(command string) {
	m.AddExecuteResponse(command, &ZBAPIResponse{
		Decompressed: `{"status": "paginated", "data": {"request_id": "TEST_REQ_123", "total_pages": 3, "current_page": 1}}`,
		Structured: &ZBAPIStructuredResponse{
			Status: "paginated",
			Data:   json.RawMessage(`{"request_id": "TEST_REQ_123", "total_pages": 3, "current_page": 1}`),
			RawData: map[string]string{
				"request_id":   "TEST_REQ_123",
				"total_pages":  "3",
				"current_page": "1",
			},
			DebugInfo: ZBAPIDebugInfo{
				CommandCalled:  command,
				ProcessingTime: "0.300",
			},
		},
		Messages: []ZBAPIMessage{
			{Type: "P", Message: "Response paginated due to size - 3 pages available"},
		},
	})
}

// SimulateLargeResponse configures a large response for testing
func (m *MockSAPConnection) SimulateLargeResponse(command string) {
	largeData := generateLargeTestData(1000)
	response := &ZBAPIResponse{
		Decompressed: `{"status": "success", "data": {"large_data": "` + largeData + `"}}`,
		Structured: &ZBAPIStructuredResponse{
			Status: "success",
			Data:   json.RawMessage(`{"large_data": "` + largeData[:100] + `..."}`),
			RawData: map[string]string{
				"large_data": largeData,
			},
			DebugInfo: ZBAPIDebugInfo{
				CommandCalled:  command,
				ProcessingTime: "0.150",
			},
		},
		Messages: []ZBAPIMessage{
			{Type: "I", Message: "Large response processed"},
		},
		OriginalSize: len(largeData),
	}

	m.AddExecuteResponse(command, response)
}

// generateLargeTestData creates test data of specified length
func generateLargeTestData(length int) string {
	data := make([]byte, length)
	for i := range data {
		data[i] = byte('A' + (i % 26))
	}
	return string(data)
}
