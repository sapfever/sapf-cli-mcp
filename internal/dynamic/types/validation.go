// SPDX-License-Identifier: Apache-2.0

package types

import (
	"time"
)

// ValidationLevel represents the level of validation to perform
type ValidationLevel string

const (
	ValidationLevelBasic    ValidationLevel = "basic"
	ValidationLevelEnhanced ValidationLevel = "enhanced"
	ValidationLevelStrict   ValidationLevel = "strict"
)

// ValidationType represents the type of validation
type ValidationType string

const (
	ValidationTypeABAP            ValidationType = "abap"
	ValidationTypeTemplate        ValidationType = "template"
	ValidationTypeRuntime         ValidationType = "runtime"
	ValidationTypeParameters      ValidationType = "parameters"
	ValidationTypeDeployment      ValidationType = "deployment"
	ValidationTypeHealth          ValidationType = "health"
	ValidationTypeIntegrity       ValidationType = "integrity"
	ValidationTypeReportStatement ValidationType = "report_statement"
	ValidationTypeSyntax          ValidationType = "syntax"
)

// ValidationSeverity represents the severity of validation issues
type ValidationSeverity string

const (
	ValidationSeverityError   ValidationSeverity = "error"
	ValidationSeverityWarning ValidationSeverity = "warning"
	ValidationSeverityInfo    ValidationSeverity = "info"
	ValidationSeverityTrace   ValidationSeverity = "trace"
)

// ValidationIssue represents a single validation issue
type ValidationIssue struct {
	Type        ValidationType         `json:"type"`
	Severity    ValidationSeverity     `json:"severity"`
	Code        string                 `json:"code"`
	Message     string                 `json:"message"`
	Details     string                 `json:"details,omitempty"`
	Location    *ValidationLocation    `json:"location,omitempty"`
	Suggestion  string                 `json:"suggestion,omitempty"`
	AutoFixable bool                   `json:"autoFixable"`
	RuleID      string                 `json:"ruleID,omitempty"`
	RuleName    string                 `json:"ruleName,omitempty"`
	Context     map[string]interface{} `json:"context,omitempty"`
	Timestamp   time.Time              `json:"timestamp"`
}

// ValidationLocation represents the location of a validation issue
type ValidationLocation struct {
	File        string `json:"file,omitempty"`
	Line        int    `json:"line,omitempty"`
	Column      int    `json:"column,omitempty"`
	StartOffset int    `json:"startOffset,omitempty"`
	EndOffset   int    `json:"endOffset,omitempty"`
	Function    string `json:"function,omitempty"`
	Method      string `json:"method,omitempty"`
	ObjectName  string `json:"objectName,omitempty"`
	ObjectType  string `json:"objectType,omitempty"`
}

// ValidationRule represents a validation rule
type ValidationRule struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Category    string              `json:"category"`
	Severity    ValidationSeverity  `json:"severity"`
	Type        ValidationType      `json:"type"`
	Enabled     bool                `json:"enabled"`
	AutoFixable bool                `json:"autoFixable"`
	Tags        []string            `json:"tags,omitempty"`
	Pattern     string              `json:"pattern,omitempty"`
	Regex       string              `json:"regex,omitempty"`
	Examples    []ValidationExample `json:"examples,omitempty"`
	CreatedAt   time.Time           `json:"createdAt"`
	UpdatedAt   time.Time           `json:"updatedAt"`
	Version     string              `json:"version"`
}

// ValidationExample represents an example for a validation rule
type ValidationExample struct {
	Valid          bool     `json:"valid"`
	Code           string   `json:"code"`
	Description    string   `json:"description"`
	ExpectedIssues []string `json:"expectedIssues,omitempty"`
}

// ValidationContext represents the context for validation
type ValidationContext struct {
	ClientType      ClientType       `json:"clientType"`
	ValidationLevel ValidationLevel  `json:"validationLevel"`
	IncludeWarnings bool             `json:"includeWarnings"`
	StrictMode      bool             `json:"strictMode"`
	EnabledRules    []string         `json:"enabledRules,omitempty"`
	DisabledRules   []string         `json:"disabledRules,omitempty"`
	CustomRules     []ValidationRule `json:"customRules,omitempty"`
	SystemID        string           `json:"systemID,omitempty"`
	UserID          string           `json:"userID,omitempty"`
	RequestID       string           `json:"requestID,omitempty"`
	Timeout         int              `json:"timeout,omitempty"` // in seconds
	MaxIssues       int              `json:"maxIssues,omitempty"`
	BreakOnError    bool             `json:"breakOnError"`
	CacheResults    bool             `json:"cacheResults"`
	Debug           bool             `json:"debug"`
}

// ValidationResult represents the comprehensive result of validation
type ValidationResult struct {
	Valid              bool                   `json:"valid"`
	Summary            *ValidationSummary     `json:"summary"`
	Issues             []ValidationIssue      `json:"issues,omitempty"`
	RulesApplied       []string               `json:"rulesApplied,omitempty"`
	Context            *ValidationContext     `json:"context,omitempty"`
	Metadata           *ValidationMetadata    `json:"metadata,omitempty"`
	Performance        *ValidationPerformance `json:"performance,omitempty"`
	Suggestions        []string               `json:"suggestions,omitempty"`
	AutoFixSuggestions []AutoFixSuggestion    `json:"autoFixSuggestions,omitempty"`
	ValidatedAt        time.Time              `json:"validatedAt"`
	ValidatedBy        string                 `json:"validatedBy,omitempty"`
	ValidationID       string                 `json:"validationID,omitempty"`
}

// ValidationSummary represents a summary of validation results
type ValidationSummary struct {
	TotalIssues       int     `json:"totalIssues"`
	ErrorCount        int     `json:"errorCount"`
	WarningCount      int     `json:"warningCount"`
	InfoCount         int     `json:"infoCount"`
	TraceCount        int     `json:"traceCount"`
	CriticalIssues    int     `json:"criticalIssues"`
	AutoFixableIssues int     `json:"autoFixableIssues"`
	PassedRules       int     `json:"passedRules"`
	FailedRules       int     `json:"failedRules"`
	SkippedRules      int     `json:"skippedRules"`
	QualityScore      float64 `json:"qualityScore"`    // 0.0-1.0
	ComplianceScore   float64 `json:"complianceScore"` // 0.0-1.0
}

// ValidationMetadata represents metadata about the validation process
type ValidationMetadata struct {
	ValidatorVersion   string   `json:"validatorVersion"`
	RulesetVersion     string   `json:"rulesetVersion"`
	Language           string   `json:"language"`
	Platform           string   `json:"platform"`
	Environment        string   `json:"environment"`
	ConfigurationHash  string   `json:"configurationHash"`
	InputHash          string   `json:"inputHash"`
	CacheHit           bool     `json:"cacheHit"`
	CacheKey           string   `json:"cacheKey,omitempty"`
	ExternalValidators []string `json:"externalValidators,omitempty"`
}

// ValidationPerformance represents performance metrics for validation
type ValidationPerformance struct {
	TotalDuration    int     `json:"totalDuration"`    // in milliseconds
	ParseDuration    int     `json:"parseDuration"`    // in milliseconds
	RulesDuration    int     `json:"rulesDuration"`    // in milliseconds
	AnalysisDuration int     `json:"analysisDuration"` // in milliseconds
	MemoryUsage      int     `json:"memoryUsage"`      // in MB
	CPUUsage         float64 `json:"cpuUsage"`         // in percentage
	RulesProcessed   int     `json:"rulesProcessed"`
	LinesProcessed   int     `json:"linesProcessed"`
	FilesProcessed   int     `json:"filesProcessed"`
	CacheHits        int     `json:"cacheHits"`
	CacheMisses      int     `json:"cacheMisses"`
}

// AutoFixSuggestion represents an automatic fix suggestion
type AutoFixSuggestion struct {
	IssueCode         string              `json:"issueCode"`
	RuleID            string              `json:"ruleID"`
	Description       string              `json:"description"`
	Confidence        float64             `json:"confidence"` // 0.0-1.0
	Impact            string              `json:"impact"`     // LOW, MEDIUM, HIGH
	Risk              string              `json:"risk"`       // LOW, MEDIUM, HIGH
	ApplicableAt      *ValidationLocation `json:"applicableAt,omitempty"`
	OriginalCode      string              `json:"originalCode"`
	SuggestedCode     string              `json:"suggestedCode"`
	PreviewDiff       string              `json:"previewDiff,omitempty"`
	RequiresUserInput bool                `json:"requiresUserInput"`
	BackupRequired    bool                `json:"backupRequired"`
	TestSuggestion    string              `json:"testSuggestion,omitempty"`
	RelatedIssues     []string            `json:"relatedIssues,omitempty"`
}

// ValidationConfig represents the configuration for validation
type ValidationConfig struct {
	Level              ValidationLevel           `json:"level"`
	IncludeWarnings    bool                      `json:"includeWarnings"`
	StrictMode         bool                      `json:"strictMode"`
	EnabledTypes       []ValidationType          `json:"enabledTypes"`
	DisabledTypes      []ValidationType          `json:"disabledTypes"`
	CustomRules        []ValidationRule          `json:"customRules,omitempty"`
	RuleOverrides      map[string]ValidationRule `json:"ruleOverrides,omitempty"`
	MaxIssues          int                       `json:"maxIssues"`
	Timeout            int                       `json:"timeout"` // in seconds
	BreakOnError       bool                      `json:"breakOnError"`
	CacheResults       bool                      `json:"cacheResults"`
	CacheTTL           int                       `json:"cacheTTL"` // in minutes
	ParallelValidation bool                      `json:"parallelValidation"`
	MaxConcurrency     int                       `json:"maxConcurrency"`
	Debug              bool                      `json:"debug"`
	ReportFormat       string                    `json:"reportFormat"` // JSON, XML, HTML, TEXT
	OutputPath         string                    `json:"outputPath,omitempty"`
	IncludeSource      bool                      `json:"includeSource"`
	IncludeContext     bool                      `json:"includeContext"`
	IncludeMetrics     bool                      `json:"includeMetrics"`
}

// ValidationBatch represents a batch of validation requests
type ValidationBatch struct {
	ID             string                 `json:"id"`
	Name           string                 `json:"name,omitempty"`
	Description    string                 `json:"description,omitempty"`
	Items          []ValidationBatchItem  `json:"items"`
	Config         *ValidationConfig      `json:"config,omitempty"`
	CreatedAt      time.Time              `json:"createdAt"`
	StartedAt      time.Time              `json:"startedAt,omitempty"`
	CompletedAt    time.Time              `json:"completedAt,omitempty"`
	Status         string                 `json:"status"`   // PENDING, RUNNING, COMPLETED, FAILED
	Progress       float64                `json:"progress"` // 0.0-1.0
	TotalItems     int                    `json:"totalItems"`
	ProcessedItems int                    `json:"processedItems"`
	FailedItems    int                    `json:"failedItems"`
	Results        []ValidationResult     `json:"results,omitempty"`
	Summary        *ValidationSummary     `json:"summary,omitempty"`
	Performance    *ValidationPerformance `json:"performance,omitempty"`
}

// ValidationBatchItem represents a single item in a validation batch
type ValidationBatchItem struct {
	ID           string                 `json:"id"`
	Name         string                 `json:"name"`
	Type         ValidationType         `json:"type"`
	SourceCode   string                 `json:"sourceCode,omitempty"`
	SourceFile   string                 `json:"sourceFile,omitempty"`
	Template     interface{}            `json:"template,omitempty"`
	Context      map[string]interface{} `json:"context,omitempty"`
	Priority     int                    `json:"priority"`
	Dependencies []string               `json:"dependencies,omitempty"`
	Config       *ValidationConfig      `json:"config,omitempty"`
	Status       string                 `json:"status"` // PENDING, RUNNING, COMPLETED, FAILED
	StartedAt    time.Time              `json:"startedAt,omitempty"`
	CompletedAt  time.Time              `json:"completedAt,omitempty"`
	Duration     int                    `json:"duration,omitempty"` // in milliseconds
	Result       *ValidationResult      `json:"result,omitempty"`
	Error        string                 `json:"error,omitempty"`
}

// ValidationCache represents cached validation results
type ValidationCache struct {
	Key          string                 `json:"key"`
	Hash         string                 `json:"hash"`
	Result       *ValidationResult      `json:"result"`
	CreatedAt    time.Time              `json:"createdAt"`
	ExpiresAt    time.Time              `json:"expiresAt"`
	AccessCount  int                    `json:"accessCount"`
	LastAccessed time.Time              `json:"lastAccessed"`
	Size         int                    `json:"size"` // in bytes
	Compressed   bool                   `json:"compressed"`
	Tags         []string               `json:"tags,omitempty"`
	Metadata     map[string]interface{} `json:"metadata,omitempty"`
}

// ABAPValidationRequest represents a request for ABAP validation in MCP workflow
type ABAPValidationRequest struct {
	SourceCode       string             `json:"sourceCode"`
	ObjectType       string             `json:"objectType"` // PROG, CLAS, INTF, etc.
	ObjectName       string             `json:"objectName"`
	SystemID         string             `json:"systemID,omitempty"`
	ValidationLevel  ValidationLevel    `json:"validationLevel"`
	IncludeWarnings  bool               `json:"includeWarnings"`
	StrictMode       bool               `json:"strictMode"`
	Context          *ValidationContext `json:"context,omitempty"`
	ExecutionContext *ExecutionContext  `json:"executionContext,omitempty"`
	RequestID        string             `json:"requestID,omitempty"`
	Timeout          int                `json:"timeout,omitempty"` // in seconds
	Debug            bool               `json:"debug"`
}

// ValidationReport represents a comprehensive validation report
type ValidationReport struct {
	ID               string                 `json:"id"`
	Name             string                 `json:"name,omitempty"`
	Type             string                 `json:"type"` // SINGLE, BATCH, CONTINUOUS
	Results          []ValidationResult     `json:"results"`
	Summary          *ValidationSummary     `json:"summary"`
	Performance      *ValidationPerformance `json:"performance"`
	Config           *ValidationConfig      `json:"config"`
	Metadata         map[string]interface{} `json:"metadata,omitempty"`
	GeneratedAt      time.Time              `json:"generatedAt"`
	GeneratedBy      string                 `json:"generatedBy,omitempty"`
	Version          string                 `json:"version"`
	Format           string                 `json:"format"` // JSON, XML, HTML, TEXT
	CompressedSize   int                    `json:"compressedSize,omitempty"`
	UncompressedSize int                    `json:"uncompressedSize,omitempty"`
	ExportPath       string                 `json:"exportPath,omitempty"`
	ShareableLink    string                 `json:"shareableLink,omitempty"`
	ExpiresAt        time.Time              `json:"expiresAt,omitempty"`
}
