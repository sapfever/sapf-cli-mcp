// SPDX-License-Identifier: Apache-2.0

package types

import (
	"time"
)

// ClientType distinguishes between customer and internal versions
type ClientType string

const (
	ClientTypeCustomer ClientType = "customer" // sapf-cli
	ClientTypeInternal ClientType = "internal" // cmd/sapfever-* (no restrictions)
	ClientTypeMCP      ClientType = "mcp"      // MCP server execution
)

// RequestType represents the type of operation being requested
type RequestType string

const (
	RequestTypeCreate   RequestType = "create"
	RequestTypeUpdate   RequestType = "update"
	RequestTypeDelete   RequestType = "delete"
	RequestTypeExecute  RequestType = "execute"
	RequestTypeList     RequestType = "list"
	RequestTypeValidate RequestType = "validate"
)

// ValidationSettings represents validation requirements
type ValidationSettings struct {
	ValidateABAP       bool   `json:"validateABAP"`
	ValidateParameters bool   `json:"validateParameters"`
	ValidateDeployment bool   `json:"validateDeployment"`
	ValidateTemplate   bool   `json:"validateTemplate"`
	ValidateRuntime    bool   `json:"validateRuntime"`
	ValidationLevel    string `json:"validationLevel"` // BASIC, ENHANCED, STRICT
	StrictMode         bool   `json:"strictMode"`
	IncludeWarnings    bool   `json:"includeWarnings"`
}

// DeploymentSettings represents deployment configuration
type DeploymentSettings struct {
	AutoDeploy           bool   `json:"autoDeploy"`
	SystemID             string `json:"systemID,omitempty"`
	DevClass             string `json:"devClass,omitempty"`
	ObjectType           string `json:"objectType,omitempty"`
	ObjectName           string `json:"objectName,omitempty"`
	ForceDeployment      bool   `json:"forceDeployment"`
	BackupBeforeUpdate   bool   `json:"backupBeforeUpdate"`
	ValidateBeforeDeploy bool   `json:"validateBeforeDeploy"`
	ActivateAfterDeploy  bool   `json:"activateAfterDeploy"`
}

// ExecutionContext represents context for tool execution
type ExecutionContext struct {
	SystemID   string     `json:"systemID"`
	UserID     string     `json:"userID,omitempty"`
	ClientType ClientType `json:"clientType"`
	Debug      bool       `json:"debug"`
	Timeout    int        `json:"timeout"`              // in seconds
	MaxMemory  int        `json:"maxMemory,omitempty"`  // in MB
	MaxCPU     int        `json:"maxCPU,omitempty"`     // in percentage
	TraceLevel string     `json:"traceLevel,omitempty"` // NONE, BASIC, DETAILED
	RequestID  string     `json:"requestID,omitempty"`
	SessionID  string     `json:"sessionID,omitempty"`
	Timestamp  time.Time  `json:"timestamp"`
}

// ToolCreationRequest represents strong-typed tool creation request
type ToolCreationRequest struct {
	// Template and source
	Template   *DynamicToolTemplate `json:"template"`
	SourceCode string               `json:"sourceCode"`
	SourceFile string               `json:"sourceFile,omitempty"`
	ConfigFile string               `json:"configFile,omitempty"`

	// Settings
	ValidationSettings *ValidationSettings `json:"validationSettings,omitempty"`
	DeploymentSettings *DeploymentSettings `json:"deploymentSettings,omitempty"`

	// Context
	ExecutionContext *ExecutionContext `json:"executionContext"`

	// Additional options
	DryRun         bool `json:"dryRun"`
	Force          bool `json:"force"`
	BackupExisting bool `json:"backupExisting"`
}

// ToolUpdateRequest represents strong-typed tool update request
type ToolUpdateRequest struct {
	// What to update
	Name       string               `json:"name"`
	Template   *DynamicToolTemplate `json:"template,omitempty"`
	SourceCode *string              `json:"sourceCode,omitempty"`
	Enabled    *bool                `json:"enabled,omitempty"`

	// Settings
	ValidationSettings *ValidationSettings `json:"validationSettings,omitempty"`
	DeploymentSettings *DeploymentSettings `json:"deploymentSettings,omitempty"`

	// Context
	ExecutionContext *ExecutionContext `json:"executionContext"`

	// Update metadata
	UpdateReason string `json:"updateReason,omitempty"`
	UpdatedBy    string `json:"updatedBy,omitempty"`

	// Additional options
	DryRun             bool `json:"dryRun"`
	Force              bool `json:"force"`
	BackupBeforeUpdate bool `json:"backupBeforeUpdate"`
}

// ToolExecutionRequest represents strong-typed tool execution request
type ToolExecutionRequest struct {
	// Tool identification
	ToolName    string `json:"toolName"`
	ToolVersion string `json:"toolVersion,omitempty"`

	// Parameters
	Parameters map[string]interface{} `json:"parameters"`

	// Context
	ExecutionContext *ExecutionContext `json:"executionContext"`

	// Execution options
	Async      bool `json:"async"`
	Timeout    int  `json:"timeout"` // in seconds
	RetryCount int  `json:"retryCount,omitempty"`
	RetryDelay int  `json:"retryDelay,omitempty"` // in seconds

	// Debug and tracing
	Debug          bool   `json:"debug"`
	Verbose        bool   `json:"verbose"`
	TraceExecution bool   `json:"traceExecution"`
	CaptureOutput  bool   `json:"captureOutput"`
	LogLevel       string `json:"logLevel,omitempty"`
}

// ResourceCreationRequest represents strong-typed resource creation request
type ResourceCreationRequest struct {
	// Template and source
	Template   *DynamicResourceTemplate `json:"template"`
	SourceCode string                   `json:"sourceCode"`
	SourceFile string                   `json:"sourceFile,omitempty"`
	ConfigFile string                   `json:"configFile,omitempty"`

	// Settings
	ValidationSettings *ValidationSettings `json:"validationSettings,omitempty"`
	DeploymentSettings *DeploymentSettings `json:"deploymentSettings,omitempty"`

	// Context
	ExecutionContext *ExecutionContext `json:"executionContext"`

	// Additional options
	DryRun         bool `json:"dryRun"`
	Force          bool `json:"force"`
	BackupExisting bool `json:"backupExisting"`
}

// ResourceUpdateRequest represents strong-typed resource update request
type ResourceUpdateRequest struct {
	// What to update
	Name       string                   `json:"name"`
	Template   *DynamicResourceTemplate `json:"template,omitempty"`
	SourceCode *string                  `json:"sourceCode,omitempty"`
	Enabled    *bool                    `json:"enabled,omitempty"`

	// Settings
	ValidationSettings *ValidationSettings `json:"validationSettings,omitempty"`
	DeploymentSettings *DeploymentSettings `json:"deploymentSettings,omitempty"`

	// Context
	ExecutionContext *ExecutionContext `json:"executionContext"`

	// Update metadata
	UpdateReason string `json:"updateReason,omitempty"`
	UpdatedBy    string `json:"updatedBy,omitempty"`

	// Additional options
	DryRun             bool `json:"dryRun"`
	Force              bool `json:"force"`
	BackupBeforeUpdate bool `json:"backupBeforeUpdate"`
}

// ResourceExecutionRequest represents strong-typed resource execution request
type ResourceExecutionRequest struct {
	// Resource identification
	ResourceName    string `json:"resourceName"`
	ResourceVersion string `json:"resourceVersion,omitempty"`

	// HTTP method and parameters
	Method     string                 `json:"method,omitempty"` // GET, POST, PUT, DELETE
	Parameters map[string]interface{} `json:"parameters"`

	// Context
	ExecutionContext *ExecutionContext `json:"executionContext"`

	// Execution options
	Async      bool `json:"async"`
	Timeout    int  `json:"timeout"` // in seconds
	RetryCount int  `json:"retryCount,omitempty"`
	RetryDelay int  `json:"retryDelay,omitempty"` // in seconds

	// Debug and tracing
	Debug          bool   `json:"debug"`
	Verbose        bool   `json:"verbose"`
	TraceExecution bool   `json:"traceExecution"`
	CaptureOutput  bool   `json:"captureOutput"`
	LogLevel       string `json:"logLevel,omitempty"`
}

// ToolListFilters represents filters for listing tools
type ToolListFilters struct {
	// Filter criteria
	Enabled        *bool    `json:"enabled,omitempty"`
	Category       string   `json:"category,omitempty"`
	BusinessDomain string   `json:"businessDomain,omitempty"`
	Tags           []string `json:"tags,omitempty"`
	Author         string   `json:"author,omitempty"`

	// Health filters
	HealthStatus string `json:"healthStatus,omitempty"`

	// Time filters
	CreatedAfter   *time.Time `json:"createdAfter,omitempty"`
	CreatedBefore  *time.Time `json:"createdBefore,omitempty"`
	LastUsedAfter  *time.Time `json:"lastUsedAfter,omitempty"`
	LastUsedBefore *time.Time `json:"lastUsedBefore,omitempty"`

	// Sorting and pagination
	SortBy    string `json:"sortBy,omitempty"`    // name, created_at, last_used, usage_count
	SortOrder string `json:"sortOrder,omitempty"` // asc, desc
	Limit     int    `json:"limit,omitempty"`
	Offset    int    `json:"offset,omitempty"`

	// Search
	SearchQuery  string   `json:"searchQuery,omitempty"`
	SearchFields []string `json:"searchFields,omitempty"` // name, description, tags
}

// Response types

// ToolCreationResponse represents the response after tool creation
type ToolCreationResponse struct {
	Success          bool                `json:"success"`
	Runtime          *DynamicToolRuntime `json:"runtime,omitempty"`
	Message          string              `json:"message,omitempty"`
	Error            string              `json:"error,omitempty"`
	ValidationResult *ValidationResult   `json:"validationResult,omitempty"`
	DeploymentResult *DeploymentResult   `json:"deploymentResult,omitempty"`
	ConfigFile       string              `json:"configFile,omitempty"`
	NextSteps        []string            `json:"nextSteps,omitempty"`
	Warnings         []string            `json:"warnings,omitempty"`
	RequestID        string              `json:"requestID,omitempty"`
	Duration         int                 `json:"duration,omitempty"` // in milliseconds
}

// ToolUpdateResponse represents the response after tool update
type ToolUpdateResponse struct {
	Success          bool                `json:"success"`
	Runtime          *DynamicToolRuntime `json:"runtime,omitempty"`
	Message          string              `json:"message,omitempty"`
	Error            string              `json:"error,omitempty"`
	ValidationResult *ValidationResult   `json:"validationResult,omitempty"`
	DeploymentResult *DeploymentResult   `json:"deploymentResult,omitempty"`
	ChangesSummary   []string            `json:"changesSummary,omitempty"`
	BackupFile       string              `json:"backupFile,omitempty"`
	Warnings         []string            `json:"warnings,omitempty"`
	RequestID        string              `json:"requestID,omitempty"`
	Duration         int                 `json:"duration,omitempty"` // in milliseconds
}

// ToolExecutionResponse represents the response after tool execution
type ToolExecutionResponse struct {
	Success        bool                   `json:"success"`
	Result         interface{}            `json:"result,omitempty"`
	Message        string                 `json:"message,omitempty"`
	Error          string                 `json:"error,omitempty"`
	ExecutionTime  int                    `json:"executionTime,omitempty"` // in milliseconds
	OutputMessages []string               `json:"outputMessages,omitempty"`
	DebugInfo      map[string]interface{} `json:"debugInfo,omitempty"`
	TraceData      []string               `json:"traceData,omitempty"`
	Warnings       []string               `json:"warnings,omitempty"`
	RequestID      string                 `json:"requestID,omitempty"`
	RetryCount     int                    `json:"retryCount,omitempty"`
	CacheHit       bool                   `json:"cacheHit,omitempty"`
}

// ToolListResponse represents the response for tool listing
type ToolListResponse struct {
	Success       bool             `json:"success"`
	Tools         []*RuntimeStatus `json:"tools,omitempty"`
	TotalCount    int              `json:"totalCount"`
	FilteredCount int              `json:"filteredCount"`
	Message       string           `json:"message,omitempty"`
	Error         string           `json:"error,omitempty"`
	RequestID     string           `json:"requestID,omitempty"`
	Duration      int              `json:"duration,omitempty"` // in milliseconds
}

// ResourceCreationResponse represents the response after resource creation
type ResourceCreationResponse struct {
	Success          bool                    `json:"success"`
	Runtime          *DynamicResourceRuntime `json:"runtime,omitempty"`
	Message          string                  `json:"message,omitempty"`
	Error            string                  `json:"error,omitempty"`
	ValidationResult *ValidationResult       `json:"validationResult,omitempty"`
	DeploymentResult *DeploymentResult       `json:"deploymentResult,omitempty"`
	ConfigFile       string                  `json:"configFile,omitempty"`
	NextSteps        []string                `json:"nextSteps,omitempty"`
	Warnings         []string                `json:"warnings,omitempty"`
	RequestID        string                  `json:"requestID,omitempty"`
	Duration         int                     `json:"duration,omitempty"` // in milliseconds
}

// ResourceUpdateResponse represents the response after resource update
type ResourceUpdateResponse struct {
	Success          bool                    `json:"success"`
	Runtime          *DynamicResourceRuntime `json:"runtime,omitempty"`
	Message          string                  `json:"message,omitempty"`
	Error            string                  `json:"error,omitempty"`
	ValidationResult *ValidationResult       `json:"validationResult,omitempty"`
	DeploymentResult *DeploymentResult       `json:"deploymentResult,omitempty"`
	ChangesSummary   []string                `json:"changesSummary,omitempty"`
	BackupFile       string                  `json:"backupFile,omitempty"`
	Warnings         []string                `json:"warnings,omitempty"`
	RequestID        string                  `json:"requestID,omitempty"`
	Duration         int                     `json:"duration,omitempty"` // in milliseconds
}

// ResourceExecutionResponse represents the response after resource execution
type ResourceExecutionResponse struct {
	Success        bool                   `json:"success"`
	Result         interface{}            `json:"result,omitempty"`
	Message        string                 `json:"message,omitempty"`
	Error          string                 `json:"error,omitempty"`
	ExecutionTime  int                    `json:"executionTime,omitempty"` // in milliseconds
	OutputMessages []string               `json:"outputMessages,omitempty"`
	DebugInfo      map[string]interface{} `json:"debugInfo,omitempty"`
	TraceData      []string               `json:"traceData,omitempty"`
	Warnings       []string               `json:"warnings,omitempty"`
	RequestID      string                 `json:"requestID,omitempty"`
	RetryCount     int                    `json:"retryCount,omitempty"`
	CacheHit       bool                   `json:"cacheHit,omitempty"`
	HTTPStatus     int                    `json:"httpStatus,omitempty"`  // HTTP status code for resource responses
	ContentType    string                 `json:"contentType,omitempty"` // MIME type of response
}

// Common result types

// ValidationResult is defined in validation.go - using that type for consistency

// DeploymentResult represents the result of deployment operations
type DeploymentResult struct {
	Success            bool              `json:"success"`
	SystemID           string            `json:"systemID"`
	ObjectName         string            `json:"objectName,omitempty"`
	ObjectType         string            `json:"objectType,omitempty"`
	DeployedAt         time.Time         `json:"deployedAt"`
	DeploymentVersion  string            `json:"deploymentVersion,omitempty"`
	Error              string            `json:"error,omitempty"`
	DeploymentDuration int               `json:"deploymentDuration,omitempty"` // in milliseconds
	BackupFile         string            `json:"backupFile,omitempty"`
	ActivationResult   *ActivationResult `json:"activationResult,omitempty"`
}

// ActivationResult represents the result of SAP object activation
type ActivationResult struct {
	Success            bool      `json:"success"`
	ActivatedAt        time.Time `json:"activatedAt"`
	Error              string    `json:"error,omitempty"`
	Warnings           []string  `json:"warnings,omitempty"`
	ActivationDuration int       `json:"activationDuration,omitempty"` // in milliseconds
}
