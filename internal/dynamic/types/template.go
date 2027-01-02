// SPDX-License-Identifier: Apache-2.0

package types

import (
	"time"
)

// BuildMetadata contains information about the build process
type BuildMetadata struct {
	BuildTime    time.Time `json:"buildTime"`
	BuildTool    string    `json:"buildTool"`
	BuildVersion string    `json:"buildVersion"`
	Checksum     string    `json:"checksum"`
	SourceFile   string    `json:"sourceFile"`
	TemplateFile string    `json:"templateFile"`
}

// DynamicParameter represents a parameter for a dynamic tool or resource
type DynamicParameter struct {
	Name        string      `json:"name"`
	Type        string      `json:"type"` // string, number, boolean
	Required    bool        `json:"required"`
	Default     interface{} `json:"default,omitempty"`
	Description string      `json:"description"`
	HelpText    string      `json:"helpText,omitempty"` // Enhanced help text for LLMs
}

// DynamicToolTemplate represents design-time configuration for dynamic tools
// This structure is used in JSON config files and contains all template metadata
type DynamicToolTemplate struct {
	// Core metadata
	Type            DynamicConfigType `json:"type"`
	Name            string            `json:"name"`
	Description     string            `json:"description"`
	LongDescription string            `json:"longDescription,omitempty"`
	Documentation   string            `json:"documentation,omitempty"` // Markdown docs (usage guides, examples)
	Version         string            `json:"version"`
	Author          string            `json:"author,omitempty"`

	// SAP Integration (dual approach support)
	SAPClass      string `json:"sap_class,omitempty"`      // Legacy class approach
	SAPMethod     string `json:"sap_method,omitempty"`     // Legacy method approach
	SAPProgram    string `json:"sap_program,omitempty"`    // New program approach
	SAPSubroutine string `json:"sap_subroutine,omitempty"` // New subroutine approach

	// SystemType is the system type a class tool was built for: "onprem" or
	// "public". Empty means any (programs, and records written before it
	// existed). A class record is only run on a system of this type
	// (SYSTEM_TYPE_MISMATCH).
	SystemType string `json:"system_type,omitempty"`

	// Kind is deprecated and ignored. It is kept only so template files
	// written by older releases still load.
	Kind string `json:"kind,omitempty"` // deprecated, see comment above

	// Tool Definition
	Parameters []DynamicParameter `json:"parameters,omitempty"`
	Category   string             `json:"category,omitempty"`
	// Tags deliberately has NO omitempty (a QA finding): `tool init` scaffolds this as `[]` and `tool fit` re-marshals the
	// template on every save. json's omitempty on a slice treats a
	// zero-length (but non-nil) slice as "empty" and drops the key
	// entirely -- so a tool with genuinely no tags yet would have `tags`
	// silently vanish from the file after the first `fit`, confirmed by
	// diff, not just reordering. Marshaling `"tags":[]` when there are none
	// is correct and harmless; dropping the key is the actual bug.
	Tags             []string `json:"tags"`
	BusinessFunction string   `json:"businessFunction,omitempty"`
	BusinessDomain   string   `json:"businessDomain,omitempty"`
	SAPTables        []string `json:"sapTables,omitempty"`
	BusinessProcess  string   `json:"businessProcess,omitempty"`

	// Design-time settings.
	// AutoDeployment/SmartLearning/AutoRepair deliberately have NO
	// omitempty: these
	// are booleans whose meaningful, common value is `false` (SmartLearning
	// and AutoRepair both default to `false` at `tool init`). `omitempty`
	// on a bool drops the key whenever its value is the Go zero value
	// (false) -- so `smartLearning: false` and `autoRepair: false`
	// (correctly scaffolded by `tool init`) were silently disappearing from
	// the template on the very next `tool fit` save, indistinguishable from
	// the field never having existed. AutoDeployment defaults to `true` at
	// init so this specific bug was less visible for it, but the same
	// unconditional-drop behavior applied and is fixed the same way here
	// for consistency -- a tool author explicitly setting autoDeployment
	// back to false deserves that to survive a `fit` round-trip too.
	AutoDeployment bool `json:"autoDeployment"`
	SmartLearning  bool `json:"smartLearning"`
	AutoRepair     bool `json:"autoRepair"`

	// Template metadata
	Metadata        map[string]string `json:"metadata,omitempty"`
	TemplateVersion string            `json:"templateVersion,omitempty"`

	// Template timestamps (for versioning)
	TemplateCreatedAt time.Time `json:"templateCreatedAt,omitempty"`
	TemplateUpdatedAt time.Time `json:"templateUpdatedAt,omitempty"`

	// Build metadata (added by CLI build command)
	BuildMetadata *BuildMetadata `json:"buildMetadata,omitempty"`
}

// DynamicResourceTemplate represents design-time configuration for dynamic resources
// This structure is used in JSON config files for resource definitions
type DynamicResourceTemplate struct {
	// Core metadata
	Type            DynamicConfigType `json:"type"`
	Name            string            `json:"name"`
	Description     string            `json:"description"`
	LongDescription string            `json:"longDescription,omitempty"`
	Documentation   string            `json:"documentation,omitempty"` // Markdown docs (usage guides, examples)
	Version         string            `json:"version"`
	Author          string            `json:"author,omitempty"`

	// Resource-specific fields
	URI      string `json:"uri,omitempty"`
	MIMEType string `json:"mime_type,omitempty"`

	// SAP Integration (dual approach support)
	SAPClass      string `json:"sap_class,omitempty"`      // Legacy class approach
	SAPMethod     string `json:"sap_method,omitempty"`     // Legacy method approach
	SAPProgram    string `json:"sap_program,omitempty"`    // New program approach
	SAPSubroutine string `json:"sap_subroutine,omitempty"` // New subroutine approach

	// SystemType: see DynamicToolTemplate.SystemType ("onprem" or "public"; empty = any).
	SystemType string `json:"system_type,omitempty"`

	// Resource Definition
	Parameters []DynamicParameter `json:"parameters,omitempty"`
	Category   string             `json:"category,omitempty"`
	// Tags/AutoDeployment/SmartLearning/AutoRepair: NO omitempty, for the
	// same reason as the identical fields on DynamicToolTemplate above
	// (a QA finding 2 -- omitempty on a zero-value
	// slice/bool silently drops the key on every re-marshal, which is
	// exactly what a template load-modify-save cycle does).
	Tags             []string `json:"tags"`
	BusinessFunction string   `json:"businessFunction,omitempty"`
	BusinessDomain   string   `json:"businessDomain,omitempty"`
	SAPTables        []string `json:"sapTables,omitempty"`
	BusinessProcess  string   `json:"businessProcess,omitempty"`

	// Design-time settings
	AutoDeployment bool `json:"autoDeployment"` // Can be disabled per resource
	SmartLearning  bool `json:"smartLearning"`
	AutoRepair     bool `json:"autoRepair"`

	// Template metadata
	Metadata        map[string]string `json:"metadata,omitempty"`
	TemplateVersion string            `json:"templateVersion,omitempty"`

	// Template timestamps (for versioning)
	TemplateCreatedAt time.Time `json:"templateCreatedAt,omitempty"`
	TemplateUpdatedAt time.Time `json:"templateUpdatedAt,omitempty"`

	// Build metadata (added by CLI build command)
	BuildMetadata *BuildMetadata `json:"buildMetadata,omitempty"`
}

// AutoRepairTemplate represents design-time auto-repair configuration
type AutoRepairTemplate struct {
	Enabled        bool     `json:"enabled"`
	MaxAttempts    int      `json:"maxAttempts"`
	RepairTypes    []string `json:"repairTypes"` // Types of errors this config can repair
	TimeoutMinutes int      `json:"timeoutMinutes,omitempty"`
	RetryDelay     int      `json:"retryDelay,omitempty"` // Delay between retries in seconds
}

// LearningTemplate represents design-time learning configuration
type LearningTemplate struct {
	Enabled                bool `json:"enabled"`
	DiscoveryEnabled       bool `json:"discoveryEnabled,omitempty"`
	PatternLearning        bool `json:"patternLearning,omitempty"`
	BusinessRuleExtraction bool `json:"businessRuleExtraction,omitempty"`
	MaxLearningItems       int  `json:"maxLearningItems,omitempty"`
}

// TemplateValidationResult represents the result of template validation
type TemplateValidationResult struct {
	Valid           bool      `json:"valid"`
	Errors          []string  `json:"errors,omitempty"`
	Warnings        []string  `json:"warnings,omitempty"`
	ValidationLevel string    `json:"validationLevel"` // BASIC, ENHANCED, STRICT
	ValidatedAt     time.Time `json:"validatedAt"`
}

// TemplateMetadata represents additional metadata for templates
type TemplateMetadata struct {
	TemplateID         string   `json:"templateID"`
	TemplateType       string   `json:"templateType"`       // tool, resource
	CompatibilityLevel string   `json:"compatibilityLevel"` // v1, v2, etc.
	RequiredVersion    string   `json:"requiredVersion,omitempty"`
	Dependencies       []string `json:"dependencies,omitempty"`
	Deprecated         bool     `json:"deprecated,omitempty"`
	ReplacedBy         string   `json:"replacedBy,omitempty"`
}
