// SPDX-License-Identifier: Apache-2.0

package managers

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
)

// TemplateManager interface defines operations for managing design-time templates
type TemplateManager interface {
	// Tool template operations
	LoadToolTemplate(filePath string) (*types.DynamicToolTemplate, error)
	SaveToolTemplate(template *types.DynamicToolTemplate, filePath string) error
	ValidateToolTemplate(template *types.DynamicToolTemplate) (*types.ValidationResult, error)

	// Resource template operations
	LoadResourceTemplate(filePath string) (*types.DynamicResourceTemplate, error)
	SaveResourceTemplate(template *types.DynamicResourceTemplate, filePath string) error
	ValidateResourceTemplate(template *types.DynamicResourceTemplate) (*types.ValidationResult, error)

	// Template merging operations
	MergeToolTemplateWithRuntime(template *types.DynamicToolTemplate, runtime map[string]interface{}) (*types.DynamicToolRuntime, error)
	MergeResourceTemplateWithRuntime(template *types.DynamicResourceTemplate, runtime map[string]interface{}) (*types.DynamicResourceRuntime, error)

	// Template validation operations
	ValidateTemplateStructure(templateData interface{}, templateType types.DynamicConfigType) (*types.ValidationResult, error)
	ValidateTemplateCompatibility(template interface{}, version string) (*types.ValidationResult, error)

	// Template utility operations
	GetTemplateMetadata(template interface{}) (*types.TemplateMetadata, error)
	UpdateTemplateVersion(template interface{}, version string) error
	CloneTemplate(template interface{}) (interface{}, error)

	// SAP naming utilities
	GenerateSAPProgramName(configType types.DynamicConfigType, toolName string) string
	ValidateProgramName(programName string, configType types.DynamicConfigType) bool
}

// templateManager implements the TemplateManager interface
type templateManager struct {
	validationConfig *types.ValidationConfig
}

// NewTemplateManager creates a new template manager instance
func NewTemplateManager(validationConfig *types.ValidationConfig) TemplateManager {
	if validationConfig == nil {
		validationConfig = &types.ValidationConfig{
			Level:              types.ValidationLevelEnhanced,
			IncludeWarnings:    true,
			StrictMode:         false,
			MaxIssues:          100,
			Timeout:            30,
			BreakOnError:       false,
			CacheResults:       true,
			CacheTTL:           60,
			ParallelValidation: false,
			MaxConcurrency:     4,
			Debug:              false,
			ReportFormat:       "JSON",
			IncludeSource:      true,
			IncludeContext:     true,
			IncludeMetrics:     true,
		}
	}

	return &templateManager{
		validationConfig: validationConfig,
	}
}

// LoadToolTemplate loads a dynamic tool template from a JSON file
func (tm *templateManager) LoadToolTemplate(filePath string) (*types.DynamicToolTemplate, error) {
	if filePath == "" {
		return nil, fmt.Errorf("template file path cannot be empty")
	}

	// Check if file exists
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return nil, fmt.Errorf("template file does not exist: %s", filePath)
	}

	// Read file content
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read template file %s: %w", filePath, err)
	}

	// Parse JSON
	var template types.DynamicToolTemplate
	if err := json.Unmarshal(data, &template); err != nil {
		return nil, fmt.Errorf("failed to parse template JSON from %s: %w", filePath, err)
	}

	// Set template metadata
	template.TemplateUpdatedAt = time.Now()
	if template.TemplateCreatedAt.IsZero() {
		template.TemplateCreatedAt = time.Now()
	}

	// Validate template structure
	if result, err := tm.ValidateToolTemplate(&template); err != nil {
		return nil, fmt.Errorf("template validation failed: %w", err)
	} else if !result.Valid {
		return nil, fmt.Errorf("invalid template structure: %d errors found", result.Summary.ErrorCount)
	}

	return &template, nil
}

// SaveToolTemplate saves a dynamic tool template to a JSON file
func (tm *templateManager) SaveToolTemplate(template *types.DynamicToolTemplate, filePath string) error {
	if template == nil {
		return fmt.Errorf("template cannot be nil")
	}

	if filePath == "" {
		return fmt.Errorf("template file path cannot be empty")
	}

	// Update template metadata
	template.TemplateUpdatedAt = time.Now()
	if template.TemplateCreatedAt.IsZero() {
		template.TemplateCreatedAt = time.Now()
	}

	// Validate template before saving
	if result, err := tm.ValidateToolTemplate(template); err != nil {
		return fmt.Errorf("template validation failed: %w", err)
	} else if !result.Valid {
		return fmt.Errorf("cannot save invalid template: %d errors found", result.Summary.ErrorCount)
	}

	// Ensure directory exists
	if err := os.MkdirAll(filepath.Dir(filePath), 0755); err != nil {
		return fmt.Errorf("failed to create directory for template file: %w", err)
	}

	// Marshal to JSON with indentation
	data, err := json.MarshalIndent(template, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal template to JSON: %w", err)
	}

	// Write to file
	if err := os.WriteFile(filePath, data, 0644); err != nil {
		return fmt.Errorf("failed to write template file %s: %w", filePath, err)
	}

	return nil
}

// ValidateToolTemplate validates a dynamic tool template
func (tm *templateManager) ValidateToolTemplate(template *types.DynamicToolTemplate) (*types.ValidationResult, error) {
	if template == nil {
		return nil, fmt.Errorf("template cannot be nil")
	}

	result := &types.ValidationResult{
		Valid:        true,
		Summary:      &types.ValidationSummary{},
		Issues:       []types.ValidationIssue{},
		ValidatedAt:  time.Now(),
		ValidationID: fmt.Sprintf("tool-template-%d", time.Now().Unix()),
	}

	// Validate required fields
	if template.Name == "" {
		result.Issues = append(result.Issues, types.ValidationIssue{
			Type:      types.ValidationTypeTemplate,
			Severity:  types.ValidationSeverityError,
			Code:      "TEMPLATE_NAME_REQUIRED",
			Message:   "Template name is required",
			Timestamp: time.Now(),
		})
	}

	if template.Description == "" {
		result.Issues = append(result.Issues, types.ValidationIssue{
			Type:      types.ValidationTypeTemplate,
			Severity:  types.ValidationSeverityError,
			Code:      "TEMPLATE_DESCRIPTION_REQUIRED",
			Message:   "Template description is required",
			Timestamp: time.Now(),
		})
	}

	if template.Version == "" {
		result.Issues = append(result.Issues, types.ValidationIssue{
			Type:      types.ValidationTypeTemplate,
			Severity:  types.ValidationSeverityError,
			Code:      "TEMPLATE_VERSION_REQUIRED",
			Message:   "Template version is required",
			Timestamp: time.Now(),
		})
	}

	// Validate SAP integration (must have either class/method or program/subroutine)
	hasClassMethod := template.SAPClass != "" && template.SAPMethod != ""
	hasProgramSubroutine := template.SAPProgram != "" && template.SAPSubroutine != ""

	if !hasClassMethod && !hasProgramSubroutine {
		result.Issues = append(result.Issues, types.ValidationIssue{
			Type:       types.ValidationTypeTemplate,
			Severity:   types.ValidationSeverityError,
			Code:       "SAP_INTEGRATION_REQUIRED",
			Message:    "Template must specify either SAP class/method or program/subroutine",
			Suggestion: "Add either sap_class+sap_method or sap_program+sap_subroutine fields",
			Timestamp:  time.Now(),
		})
	}

	// Validate parameters
	for i, param := range template.Parameters {
		if param.Name == "" {
			result.Issues = append(result.Issues, types.ValidationIssue{
				Type:      types.ValidationTypeParameters,
				Severity:  types.ValidationSeverityError,
				Code:      "PARAMETER_NAME_REQUIRED",
				Message:   fmt.Sprintf("Parameter at index %d is missing name", i),
				Timestamp: time.Now(),
			})
		}

		if param.Type == "" {
			result.Issues = append(result.Issues, types.ValidationIssue{
				Type:      types.ValidationTypeParameters,
				Severity:  types.ValidationSeverityError,
				Code:      "PARAMETER_TYPE_REQUIRED",
				Message:   fmt.Sprintf("Parameter '%s' is missing type", param.Name),
				Timestamp: time.Now(),
			})
		}

		if param.Description == "" {
			result.Issues = append(result.Issues, types.ValidationIssue{
				Type:       types.ValidationTypeParameters,
				Severity:   types.ValidationSeverityWarning,
				Code:       "PARAMETER_DESCRIPTION_MISSING",
				Message:    fmt.Sprintf("Parameter '%s' is missing description", param.Name),
				Suggestion: "Add description to improve usability",
				Timestamp:  time.Now(),
			})
		}
	}

	// Validate business metadata
	if template.BusinessDomain == "" {
		result.Issues = append(result.Issues, types.ValidationIssue{
			Type:       types.ValidationTypeTemplate,
			Severity:   types.ValidationSeverityWarning,
			Code:       "BUSINESS_DOMAIN_MISSING",
			Message:    "Business domain is not specified",
			Suggestion: "Add business domain (e.g., MM, SD, FI, CO) for better categorization",
			Timestamp:  time.Now(),
		})
	}

	if template.Category == "" {
		result.Issues = append(result.Issues, types.ValidationIssue{
			Type:       types.ValidationTypeTemplate,
			Severity:   types.ValidationSeverityWarning,
			Code:       "CATEGORY_MISSING",
			Message:    "Category is not specified",
			Suggestion: "Add category for better organization",
			Timestamp:  time.Now(),
		})
	}

	// Count issues by severity
	for _, issue := range result.Issues {
		switch issue.Severity {
		case types.ValidationSeverityError:
			result.Summary.ErrorCount++
		case types.ValidationSeverityWarning:
			result.Summary.WarningCount++
		case types.ValidationSeverityInfo:
			result.Summary.InfoCount++
		case types.ValidationSeverityTrace:
			result.Summary.TraceCount++
		}
	}

	result.Summary.TotalIssues = len(result.Issues)
	result.Valid = result.Summary.ErrorCount == 0

	// Calculate quality score
	if result.Summary.TotalIssues == 0 {
		result.Summary.QualityScore = 1.0
	} else {
		// Score based on issue severity weights
		errorWeight := 1.0
		warningWeight := 0.5
		infoWeight := 0.1

		totalWeight := float64(result.Summary.ErrorCount)*errorWeight +
			float64(result.Summary.WarningCount)*warningWeight +
			float64(result.Summary.InfoCount)*infoWeight

		result.Summary.QualityScore = 1.0 - (totalWeight / 10.0) // Normalize to 0-1 range
		if result.Summary.QualityScore < 0 {
			result.Summary.QualityScore = 0
		}
	}

	return result, nil
}

// LoadResourceTemplate loads a dynamic resource template from a JSON file
func (tm *templateManager) LoadResourceTemplate(filePath string) (*types.DynamicResourceTemplate, error) {
	if filePath == "" {
		return nil, fmt.Errorf("template file path cannot be empty")
	}

	// Check if file exists
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return nil, fmt.Errorf("template file does not exist: %s", filePath)
	}

	// Read file content
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read template file %s: %w", filePath, err)
	}

	// Parse JSON
	var template types.DynamicResourceTemplate
	if err := json.Unmarshal(data, &template); err != nil {
		return nil, fmt.Errorf("failed to parse template JSON from %s: %w", filePath, err)
	}

	// Set template metadata
	template.TemplateUpdatedAt = time.Now()
	if template.TemplateCreatedAt.IsZero() {
		template.TemplateCreatedAt = time.Now()
	}

	// Validate template structure
	if result, err := tm.ValidateResourceTemplate(&template); err != nil {
		return nil, fmt.Errorf("template validation failed: %w", err)
	} else if !result.Valid {
		return nil, fmt.Errorf("invalid template structure: %d errors found", result.Summary.ErrorCount)
	}

	return &template, nil
}

// SaveResourceTemplate saves a dynamic resource template to a JSON file
func (tm *templateManager) SaveResourceTemplate(template *types.DynamicResourceTemplate, filePath string) error {
	if template == nil {
		return fmt.Errorf("template cannot be nil")
	}

	if filePath == "" {
		return fmt.Errorf("template file path cannot be empty")
	}

	// Update template metadata
	template.TemplateUpdatedAt = time.Now()
	if template.TemplateCreatedAt.IsZero() {
		template.TemplateCreatedAt = time.Now()
	}

	// Validate template before saving
	if result, err := tm.ValidateResourceTemplate(template); err != nil {
		return fmt.Errorf("template validation failed: %w", err)
	} else if !result.Valid {
		return fmt.Errorf("cannot save invalid template: %d errors found", result.Summary.ErrorCount)
	}

	// Ensure directory exists
	if err := os.MkdirAll(filepath.Dir(filePath), 0755); err != nil {
		return fmt.Errorf("failed to create directory for template file: %w", err)
	}

	// Marshal to JSON with indentation
	data, err := json.MarshalIndent(template, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal template to JSON: %w", err)
	}

	// Write to file
	if err := os.WriteFile(filePath, data, 0644); err != nil {
		return fmt.Errorf("failed to write template file %s: %w", filePath, err)
	}

	return nil
}

// ValidateResourceTemplate validates a dynamic resource template
func (tm *templateManager) ValidateResourceTemplate(template *types.DynamicResourceTemplate) (*types.ValidationResult, error) {
	if template == nil {
		return nil, fmt.Errorf("template cannot be nil")
	}

	result := &types.ValidationResult{
		Valid:        true,
		Summary:      &types.ValidationSummary{},
		Issues:       []types.ValidationIssue{},
		ValidatedAt:  time.Now(),
		ValidationID: fmt.Sprintf("resource-template-%d", time.Now().Unix()),
	}

	// Validate required fields
	if template.Name == "" {
		result.Issues = append(result.Issues, types.ValidationIssue{
			Type:      types.ValidationTypeTemplate,
			Severity:  types.ValidationSeverityError,
			Code:      "TEMPLATE_NAME_REQUIRED",
			Message:   "Template name is required",
			Timestamp: time.Now(),
		})
	}

	if template.Description == "" {
		result.Issues = append(result.Issues, types.ValidationIssue{
			Type:      types.ValidationTypeTemplate,
			Severity:  types.ValidationSeverityError,
			Code:      "TEMPLATE_DESCRIPTION_REQUIRED",
			Message:   "Template description is required",
			Timestamp: time.Now(),
		})
	}

	if template.Version == "" {
		result.Issues = append(result.Issues, types.ValidationIssue{
			Type:      types.ValidationTypeTemplate,
			Severity:  types.ValidationSeverityError,
			Code:      "TEMPLATE_VERSION_REQUIRED",
			Message:   "Template version is required",
			Timestamp: time.Now(),
		})
	}

	// Validate SAP integration (must have either class/method or program/subroutine)
	hasClassMethod := template.SAPClass != "" && template.SAPMethod != ""
	hasProgramSubroutine := template.SAPProgram != "" && template.SAPSubroutine != ""

	if !hasClassMethod && !hasProgramSubroutine {
		result.Issues = append(result.Issues, types.ValidationIssue{
			Type:       types.ValidationTypeTemplate,
			Severity:   types.ValidationSeverityError,
			Code:       "SAP_INTEGRATION_REQUIRED",
			Message:    "Template must specify either SAP class/method or program/subroutine",
			Suggestion: "Add either sap_class+sap_method or sap_program+sap_subroutine fields",
			Timestamp:  time.Now(),
		})
	}

	// Count issues by severity
	for _, issue := range result.Issues {
		switch issue.Severity {
		case types.ValidationSeverityError:
			result.Summary.ErrorCount++
		case types.ValidationSeverityWarning:
			result.Summary.WarningCount++
		case types.ValidationSeverityInfo:
			result.Summary.InfoCount++
		case types.ValidationSeverityTrace:
			result.Summary.TraceCount++
		}
	}

	result.Summary.TotalIssues = len(result.Issues)
	result.Valid = result.Summary.ErrorCount == 0

	// Calculate quality score
	if result.Summary.TotalIssues == 0 {
		result.Summary.QualityScore = 1.0
	} else {
		// Score based on issue severity weights
		errorWeight := 1.0
		warningWeight := 0.5
		infoWeight := 0.1

		totalWeight := float64(result.Summary.ErrorCount)*errorWeight +
			float64(result.Summary.WarningCount)*warningWeight +
			float64(result.Summary.InfoCount)*infoWeight

		result.Summary.QualityScore = 1.0 - (totalWeight / 10.0) // Normalize to 0-1 range
		if result.Summary.QualityScore < 0 {
			result.Summary.QualityScore = 0
		}
	}

	return result, nil
}

// MergeToolTemplateWithRuntime merges a tool template with runtime data
func (tm *templateManager) MergeToolTemplateWithRuntime(template *types.DynamicToolTemplate, runtime map[string]interface{}) (*types.DynamicToolRuntime, error) {
	if template == nil {
		return nil, fmt.Errorf("template cannot be nil")
	}

	toolRuntime := &types.DynamicToolRuntime{
		Template:         template,
		RuntimeID:        fmt.Sprintf("runtime-%s-%d", template.Name, time.Now().Unix()),
		Enabled:          true,
		CreatedAt:        time.Now(),
		UpdatedAt:        time.Now(),
		DeploymentStatus: make(map[string]types.SystemDeploymentStatus),
		ErrorHistory:     []types.ErrorEntry{},
		LearningData: &types.SAPLearningData{
			DiscoveredTables:    []string{},
			BusinessRules:       []string{},
			Patterns:            []string{},
			RelatedObjects:      []string{},
			TableStructures:     make(map[string]string),
			ExistingCodeSamples: []string{},
			LastDiscovery:       time.Time{},
			SystemContext:       make(map[string]string),
		},
		AutoRepairConfig: &types.AutoRepairConfig{
			Enabled:           template.AutoRepair,
			MaxAttempts:       3,
			Status:            "COMPLETED",
			SuccessRate:       1.0,
			RepairTypes:       []string{"SYNTAX_ERROR", "ACTIVATION_ERROR", "DEPLOYMENT_ERROR"},
			LastAttempt:       time.Time{},
			TotalAttempts:     0,
			SuccessfulRepairs: 0,
			RepairHistory:     []types.RepairAttempt{},
		},
		Metrics: &types.RuntimeMetrics{
			TotalExecutions:      0,
			SuccessfulExecutions: 0,
			FailedExecutions:     0,
			AverageExecutionTime: 0.0,
			FirstUsed:            time.Time{},
			LastUsed:             time.Time{},
		},
		HealthStatus:        "HEALTHY",
		LastHealthCheck:     time.Now(),
		HealthCheckInterval: 60, // 60 minutes
	}

	// Override with runtime data
	if runtime != nil {
		if sourceCode, ok := runtime["sourceCode"].(string); ok {
			toolRuntime.SourceCode = sourceCode
		}
		if enabled, ok := runtime["enabled"].(bool); ok {
			toolRuntime.Enabled = enabled
		}
	}

	return toolRuntime, nil
}

// MergeResourceTemplateWithRuntime merges a resource template with runtime data
func (tm *templateManager) MergeResourceTemplateWithRuntime(template *types.DynamicResourceTemplate, runtime map[string]interface{}) (*types.DynamicResourceRuntime, error) {
	if template == nil {
		return nil, fmt.Errorf("template cannot be nil")
	}

	// BUGFIX: Auto-populate missing URI and MIMEType in template if empty
	// Preserve RFC 6570 templates - generate templated URI if resource has parameters
	if template.URI == "" && template.Name != "" {
		// If resource has parameters, generate RFC 6570 template instead of static URI
		if len(template.Parameters) > 0 {
			template.URI = GenerateRFC6570Template(fmt.Sprintf("sap://%s", template.Name), template.Parameters)
			log.Printf("Template: Auto-generated RFC 6570 URI template for resource '%s': %s", template.Name, template.URI)
		} else {
			template.URI = fmt.Sprintf("sap://%s", template.Name)
			log.Printf("Template: Auto-populated static URI for legacy resource '%s': %s", template.Name, template.URI)
		}
	}

	if template.MIMEType == "" {
		template.MIMEType = "application/json"
		log.Printf("Template: Auto-populated MIMEType for resource '%s': %s", template.Name, template.MIMEType)
	}

	resourceRuntime := &types.DynamicResourceRuntime{
		Template:         template,
		RuntimeID:        fmt.Sprintf("runtime-%s-%d", template.Name, time.Now().Unix()),
		Enabled:          true,
		CreatedAt:        time.Now(),
		UpdatedAt:        time.Now(),
		URI:              template.URI,
		MIMEType:         template.MIMEType,
		DeploymentStatus: make(map[string]types.SystemDeploymentStatus),
		ErrorHistory:     []types.ErrorEntry{},
		LearningData: &types.SAPLearningData{
			DiscoveredTables:    []string{},
			BusinessRules:       []string{},
			Patterns:            []string{},
			RelatedObjects:      []string{},
			TableStructures:     make(map[string]string),
			ExistingCodeSamples: []string{},
			LastDiscovery:       time.Time{},
			SystemContext:       make(map[string]string),
		},
		AutoRepairConfig: &types.AutoRepairConfig{
			Enabled:           template.AutoRepair,
			MaxAttempts:       3,
			Status:            "COMPLETED",
			SuccessRate:       1.0,
			RepairTypes:       []string{"SYNTAX_ERROR", "ACTIVATION_ERROR", "DEPLOYMENT_ERROR"},
			LastAttempt:       time.Time{},
			TotalAttempts:     0,
			SuccessfulRepairs: 0,
			RepairHistory:     []types.RepairAttempt{},
		},
		Metrics: &types.RuntimeMetrics{
			TotalExecutions:      0,
			SuccessfulExecutions: 0,
			FailedExecutions:     0,
			AverageExecutionTime: 0.0,
			FirstUsed:            time.Time{},
			LastUsed:             time.Time{},
		},
		HealthStatus:        "HEALTHY",
		LastHealthCheck:     time.Now(),
		HealthCheckInterval: 60, // 60 minutes
	}

	// Override with runtime data
	if runtime != nil {
		if sourceCode, ok := runtime["sourceCode"].(string); ok {
			resourceRuntime.SourceCode = sourceCode
		}
		if enabled, ok := runtime["enabled"].(bool); ok {
			resourceRuntime.Enabled = enabled
		}
		if uri, ok := runtime["uri"].(string); ok {
			resourceRuntime.URI = uri
		}
		if mimeType, ok := runtime["mimeType"].(string); ok {
			resourceRuntime.MIMEType = mimeType
		}
	}

	return resourceRuntime, nil
}

// ValidateTemplateStructure validates the structure of a template
func (tm *templateManager) ValidateTemplateStructure(templateData interface{}, templateType types.DynamicConfigType) (*types.ValidationResult, error) {
	// This is a placeholder implementation
	// In a real implementation, this would perform comprehensive structural validation
	return &types.ValidationResult{
		Valid:       true,
		Summary:     &types.ValidationSummary{QualityScore: 1.0},
		Issues:      []types.ValidationIssue{},
		ValidatedAt: time.Now(),
	}, nil
}

// ValidateTemplateCompatibility validates template compatibility with a version
func (tm *templateManager) ValidateTemplateCompatibility(template interface{}, version string) (*types.ValidationResult, error) {
	// This is a placeholder implementation
	// In a real implementation, this would check version compatibility
	return &types.ValidationResult{
		Valid:       true,
		Summary:     &types.ValidationSummary{QualityScore: 1.0},
		Issues:      []types.ValidationIssue{},
		ValidatedAt: time.Now(),
	}, nil
}

// GetTemplateMetadata extracts metadata from a template
func (tm *templateManager) GetTemplateMetadata(template interface{}) (*types.TemplateMetadata, error) {
	// This is a placeholder implementation
	// In a real implementation, this would extract comprehensive metadata
	return &types.TemplateMetadata{
		TemplateID:         fmt.Sprintf("template-%d", time.Now().Unix()),
		TemplateType:       "tool",
		CompatibilityLevel: "v1",
		Dependencies:       []string{},
		Deprecated:         false,
	}, nil
}

// UpdateTemplateVersion updates the version of a template
func (tm *templateManager) UpdateTemplateVersion(template interface{}, version string) error {
	// This is a placeholder implementation
	// In a real implementation, this would update the template version
	return nil
}

// CloneTemplate creates a deep copy of a template
func (tm *templateManager) CloneTemplate(template interface{}) (interface{}, error) {
	// This is a placeholder implementation
	// In a real implementation, this would create a deep copy
	return template, nil
}

// GenerateSAPProgramName generates a standardized SAP program name for dynamic tools/resources
func (tm *templateManager) GenerateSAPProgramName(configType types.DynamicConfigType, toolName string) string {
	prefix := "ZSF_DT_" // Shortened: Dynamic Tool (7 chars, leaves 23 for names)
	if configType == types.ConfigTypeResource {
		prefix = "ZSF_DR_" // Shortened: Dynamic Resource (7 chars)
	}

	// Convert tool name to valid SAP program format
	cleanToolName := tm.sanitizeForSAPProgram(toolName)

	// Check if tool name already has the correct prefix
	if strings.HasPrefix(cleanToolName, prefix) {
		// Tool name already has the prefix, just ensure it's within length limits
		if len(cleanToolName) <= 30 {
			return cleanToolName
		}
		// Truncate if too long
		return cleanToolName[:30]
	}

	// Tool name doesn't have prefix, add it
	suffix := cleanToolName

	// Ensure total length doesn't exceed SAP program name limits (30 chars)
	maxSuffixLength := 30 - len(prefix)
	if len(suffix) > maxSuffixLength {
		suffix = suffix[:maxSuffixLength]
	}

	// If suffix is empty or too short, use tool name hash
	if len(suffix) < 3 {
		suffix = tm.generateToolNameHash(toolName)
	}

	return prefix + suffix
}

// ValidateProgramName checks if a program name follows the naming convention
func (tm *templateManager) ValidateProgramName(programName string, configType types.DynamicConfigType) bool {
	expectedPrefix := "ZSF_DT_" // Updated to match shortened prefix
	if configType == types.ConfigTypeResource {
		expectedPrefix = "ZSF_DR_" // Updated to match shortened prefix
	}

	// Check prefix
	if !strings.HasPrefix(programName, expectedPrefix) {
		return false
	}

	// Check total length (SAP program names max 30 characters)
	if len(programName) > 30 {
		return false
	}

	// Check characters (only A-Z, 0-9, _)
	for _, char := range programName {
		if !((char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '_') {
			return false
		}
	}

	return true
}

// sanitizeForSAPProgram converts a tool name to valid SAP program characters
func (tm *templateManager) sanitizeForSAPProgram(name string) string {
	// Convert to uppercase
	name = strings.ToUpper(name)

	// Replace invalid characters with underscores
	valid := ""
	for _, char := range name {
		if (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '_' {
			valid += string(char)
		} else if char == '-' || char == ' ' {
			valid += "_"
		}
	}

	// Remove leading/trailing underscores and collapse multiple underscores
	valid = strings.Trim(valid, "_")
	for strings.Contains(valid, "__") {
		valid = strings.ReplaceAll(valid, "__", "_")
	}

	return valid
}

// generateToolNameHash creates a short hash from tool name for unique identification
func (tm *templateManager) generateToolNameHash(toolName string) string {
	// Simple hash based on tool name characters
	hash := 0
	for _, char := range toolName {
		hash = hash*31 + int(char)
	}

	// Convert to positive 6-digit number
	if hash < 0 {
		hash = -hash
	}
	return fmt.Sprintf("%06d", hash%1000000)
}
