// SPDX-License-Identifier: Apache-2.0

package types

import (
	"time"
)

// DynamicConfigType represents the type of dynamic configuration
type DynamicConfigType string

const (
	ConfigTypeTool     DynamicConfigType = "tool"
	ConfigTypeResource DynamicConfigType = "resource"
)

// ErrorEntry represents a single error event in the error history
type ErrorEntry struct {
	Timestamp         time.Time `json:"timestamp"`
	ErrorType         string    `json:"errorType"`                // RUNTIME_ERROR, SYNTAX_ERROR, BUSINESS_ERROR, etc.
	ErrorCode         string    `json:"errorCode"`                // GETWA_NOT_ASSIGNED, CX_SY_CONVERSION_NO_NUMBER, etc.
	ErrorMessage      string    `json:"errorMessage"`             // Full error message
	Context           string    `json:"context"`                  // Context when error occurred
	AutoRepairAttempt bool      `json:"autoRepairAttempt"`        // Whether auto-repair was attempted
	Resolved          bool      `json:"resolved"`                 // Whether error was resolved
	RepairSolution    string    `json:"repairSolution,omitempty"` // Applied repair solution
	SystemID          string    `json:"systemID,omitempty"`       // SAP system where error occurred
	UserID            string    `json:"userID,omitempty"`         // User who triggered the error
}

// SAPLearningData represents discovered SAP system context
type SAPLearningData struct {
	DiscoveredTables    []string          `json:"discoveredTables"`    // Tables found through discovery
	BusinessRules       []string          `json:"businessRules"`       // Identified business rules
	Patterns            []string          `json:"patterns"`            // Code patterns identified
	RelatedObjects      []string          `json:"relatedObjects"`      // Related SAP objects
	TableStructures     map[string]string `json:"tableStructures"`     // Table field information
	ExistingCodeSamples []string          `json:"existingCodeSamples"` // Code samples from similar implementations
	LastDiscovery       time.Time         `json:"lastDiscovery"`       // When learning data was last updated
	SystemContext       map[string]string `json:"systemContext"`       // SAP system specific context
	LearningScore       float64           `json:"learningScore"`       // Learning confidence score (0.0-1.0)
}

// AutoRepairConfig represents auto-repair configuration with runtime state
type AutoRepairConfig struct {
	Enabled           bool            `json:"enabled"`                  // Whether auto-repair is enabled
	MaxAttempts       int             `json:"maxAttempts"`              // Maximum repair attempts
	LastAttempt       time.Time       `json:"lastAttempt"`              // Last repair attempt timestamp
	Status            string          `json:"status"`                   // IN_PROGRESS, COMPLETED, FAILED
	SuccessRate       float64         `json:"successRate"`              // Success rate of repairs (0.0-1.0)
	RepairTypes       []string        `json:"repairTypes"`              // Types of errors this config can repair
	TotalAttempts     int             `json:"totalAttempts"`            // Total repair attempts made
	SuccessfulRepairs int             `json:"successfulRepairs"`        // Number of successful repairs
	LastSuccessful    time.Time       `json:"lastSuccessful,omitempty"` // Last successful repair
	RepairHistory     []RepairAttempt `json:"repairHistory,omitempty"`  // History of repair attempts
}

// RepairAttempt represents a single repair attempt
type RepairAttempt struct {
	Timestamp      time.Time `json:"timestamp"`
	ErrorType      string    `json:"errorType"`
	RepairStrategy string    `json:"repairStrategy"`
	Success        bool      `json:"success"`
	Duration       int       `json:"duration"` // Duration in milliseconds
	Details        string    `json:"details,omitempty"`
}

// SystemDeploymentStatus tracks deployment status per system
type SystemDeploymentStatus struct {
	SystemID       string    `json:"systemID"`
	User           string    `json:"user"`
	LastDeployment time.Time `json:"lastDeployment"`
	Status         string    `json:"status"` // PENDING, DEPLOYING, DEPLOYED, FAILED
	Version        string    `json:"version"`
	ProgramName    string    `json:"programName"`
	DeployedBy     string    `json:"deployedBy"`
	AutoDeployment bool      `json:"autoDeployment"`
	// Keep original fields for backward compatibility
	Error              string    `json:"error,omitempty"`
	LastError          time.Time `json:"lastError,omitempty"`
	DeploymentAttempts int       `json:"deploymentAttempts,omitempty"`
}

// ExecutionMetrics represents metrics for a single execution
type ExecutionMetrics struct {
	ToolName      string    `json:"toolName"`
	ExecutionTime float64   `json:"executionTime"` // in milliseconds
	Success       bool      `json:"success"`
	ErrorMessage  string    `json:"errorMessage,omitempty"`
	Timestamp     time.Time `json:"timestamp"`
	ClientType    string    `json:"clientType"` // CLI, MCP, etc.
	SystemID      string    `json:"systemID,omitempty"`
	ResponseSize  int64     `json:"responseSize,omitempty"`
}

// RuntimeMetrics represents runtime performance and usage metrics
type RuntimeMetrics struct {
	ExecutionCount       int64     `json:"executionCount"`       // Total successful executions
	ErrorCount           int64     `json:"errorCount"`           // Total failed executions
	AverageExecutionTime float64   `json:"averageExecutionTime"` // in milliseconds
	LastExecutionTime    float64   `json:"lastExecutionTime,omitempty"`
	FirstUsed            time.Time `json:"firstUsed,omitempty"`
	LastUsed             time.Time `json:"lastUsed,omitempty"`
	PeakUsageDate        time.Time `json:"peakUsageDate,omitempty"`
	PeakUsageCount       int       `json:"peakUsageCount,omitempty"`

	// Backward compatibility fields
	TotalExecutions      int64 `json:"totalExecutions,omitempty"`      // Alias for ExecutionCount + ErrorCount
	SuccessfulExecutions int64 `json:"successfulExecutions,omitempty"` // Alias for ExecutionCount
	FailedExecutions     int64 `json:"failedExecutions,omitempty"`     // Alias for ErrorCount
}

// DynamicToolRuntime represents runtime execution configuration for tools
type DynamicToolRuntime struct {
	// Template reference
	Template *DynamicToolTemplate `json:"template"`

	// Runtime identification
	RuntimeID string `json:"runtimeID,omitempty"` // Unique runtime identifier

	// Runtime state
	SourceCode string    `json:"sourceCode,omitempty"`
	Enabled    bool      `json:"enabled"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`

	// Deployment tracking (per-system)
	DeploymentStatus map[string]SystemDeploymentStatus `json:"deploymentStatus,omitempty"`

	// Error tracking
	ErrorHistory        []ErrorEntry `json:"errorHistory,omitempty"`
	LastError           string       `json:"last_error,omitempty"`
	ErrorCount          int          `json:"error_count,omitempty"`
	LastErrorAt         time.Time    `json:"last_error_at,omitempty"`
	ConsecutiveFailures int          `json:"consecutiveFailures,omitempty"`

	// Learning and repair (runtime data)
	LearningData     *SAPLearningData  `json:"learningData,omitempty"`
	AutoRepairConfig *AutoRepairConfig `json:"autoRepairConfig,omitempty"`

	// Validation state
	Validated         bool      `json:"validated,omitempty"`
	ValidatedAt       time.Time `json:"validated_at,omitempty"`
	ValidationVersion string    `json:"validationVersion,omitempty"`

	// Runtime metrics
	Metrics *RuntimeMetrics `json:"metrics,omitempty"`

	// Health monitoring
	HealthStatus        string    `json:"healthStatus,omitempty"` // HEALTHY, DEGRADED, UNHEALTHY
	LastHealthCheck     time.Time `json:"lastHealthCheck,omitempty"`
	HealthCheckInterval int       `json:"healthCheckInterval,omitempty"` // in minutes
}

// DynamicResourceRuntime represents runtime execution configuration for resources
type DynamicResourceRuntime struct {
	// Template reference
	Template *DynamicResourceTemplate `json:"template"`

	// Runtime identification
	RuntimeID string `json:"runtimeID,omitempty"` // Unique runtime identifier

	// Runtime state
	SourceCode string    `json:"sourceCode,omitempty"`
	Enabled    bool      `json:"enabled"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`

	// Resource-specific runtime fields
	URI      string `json:"uri,omitempty"`
	MIMEType string `json:"mime_type,omitempty"`

	// Deployment tracking (per-system)
	DeploymentStatus map[string]SystemDeploymentStatus `json:"deploymentStatus,omitempty"`

	// Error tracking
	ErrorHistory        []ErrorEntry `json:"errorHistory,omitempty"`
	LastError           string       `json:"last_error,omitempty"`
	ErrorCount          int          `json:"error_count,omitempty"`
	LastErrorAt         time.Time    `json:"last_error_at,omitempty"`
	ConsecutiveFailures int          `json:"consecutiveFailures,omitempty"`

	// Learning and repair (runtime data)
	LearningData     *SAPLearningData  `json:"learningData,omitempty"`
	AutoRepairConfig *AutoRepairConfig `json:"autoRepairConfig,omitempty"`

	// Validation state
	Validated         bool      `json:"validated,omitempty"`
	ValidatedAt       time.Time `json:"validated_at,omitempty"`
	ValidationVersion string    `json:"validationVersion,omitempty"`

	// Runtime metrics
	Metrics *RuntimeMetrics `json:"metrics,omitempty"`

	// Health monitoring
	HealthStatus        string    `json:"healthStatus,omitempty"` // HEALTHY, DEGRADED, UNHEALTHY
	LastHealthCheck     time.Time `json:"lastHealthCheck,omitempty"`
	HealthCheckInterval int       `json:"healthCheckInterval,omitempty"` // in minutes
}

// RuntimeUpdateRequest represents a request to update runtime configuration
type RuntimeUpdateRequest struct {
	Enabled      *bool                `json:"enabled,omitempty"`
	SourceCode   *string              `json:"sourceCode,omitempty"`
	Template     *DynamicToolTemplate `json:"template,omitempty"`
	UpdatedBy    string               `json:"updatedBy,omitempty"`
	UpdateReason string               `json:"updateReason,omitempty"`
}

// RuntimeStatus represents the current status of a runtime configuration
type RuntimeStatus struct {
	Name            string            `json:"name"`
	Type            DynamicConfigType `json:"type"`
	Enabled         bool              `json:"enabled"`
	HealthStatus    string            `json:"healthStatus"`
	DeploymentCount int               `json:"deploymentCount"`
	ErrorCount      int               `json:"errorCount"`
	LastUsed        time.Time         `json:"lastUsed,omitempty"`
}

// DynamicToolInfo represents detailed information about a dynamic tool
type DynamicToolInfo struct {
	Name             string                            `json:"name"`
	Description      string                            `json:"description"`
	Version          string                            `json:"version"`
	Author           string                            `json:"author"`
	Parameters       []DynamicParameter                `json:"parameters"`
	DeploymentStatus map[string]SystemDeploymentStatus `json:"deploymentStatus"`
	SAPProgram       string                            `json:"sapProgram"`
	SAPSubroutine    string                            `json:"sapSubroutine"`
	SAPClass         string                            `json:"sapClass,omitempty"`
	SAPMethod        string                            `json:"sapMethod,omitempty"`
	SystemType       string                            `json:"systemType,omitempty"`
	Category         string                            `json:"category,omitempty"`
	Tags             []string                          `json:"tags,omitempty"`
	Enabled          bool                              `json:"enabled"`
	CreatedAt        time.Time                         `json:"createdAt"`
	UpdatedAt        time.Time                         `json:"updatedAt"`
}

// DynamicResourceInfo represents detailed information about a dynamic resource
type DynamicResourceInfo struct {
	Name             string                            `json:"name"`
	Description      string                            `json:"description"`
	Version          string                            `json:"version"`
	Author           string                            `json:"author"`
	URI              string                            `json:"uri"`
	MimeType         string                            `json:"mimeType"`
	Parameters       []DynamicParameter                `json:"parameters"`
	DeploymentStatus map[string]SystemDeploymentStatus `json:"deploymentStatus"`
	SAPProgram       string                            `json:"sapProgram"`
	SAPSubroutine    string                            `json:"sapSubroutine"`
	SAPClass         string                            `json:"sapClass,omitempty"`
	SAPMethod        string                            `json:"sapMethod,omitempty"`
	SystemType       string                            `json:"systemType,omitempty"`
	Category         string                            `json:"category,omitempty"`
	Tags             []string                          `json:"tags,omitempty"`
	Enabled          bool                              `json:"enabled"`
	CreatedAt        time.Time                         `json:"createdAt"`
	UpdatedAt        time.Time                         `json:"updatedAt"`
}
