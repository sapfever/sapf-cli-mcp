// SPDX-License-Identifier: Apache-2.0

package managers

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/yosida95/uritemplate/v3"
)

// ExtractParametersFromABAP parses ABAP source code to extract parameter definitions
// It looks for patterns like: READ TABLE it_params WITH KEY name = 'param_name'
func ExtractParametersFromABAP(sourceCode string) []types.DynamicParameter {
	var parameters []types.DynamicParameter
	seen := make(map[string]bool)

	// Pattern to match: READ TABLE it_params ... WITH KEY name = 'parameter_name'
	// Also matches variations like: WITH KEY name = "parameter_name" or name = `parameter_name`
	pattern := regexp.MustCompile(`(?i)READ\s+TABLE\s+it_params[^.]*WITH\s+KEY\s+name\s*=\s*['"\x60]([^'"\x60]+)['"\x60]`)

	// Find all matches
	matches := pattern.FindAllStringSubmatch(sourceCode, -1)

	for _, match := range matches {
		if len(match) > 1 {
			paramName := strings.TrimSpace(match[1])

			// Skip if already seen (avoid duplicates)
			if seen[paramName] || paramName == "" {
				continue
			}
			seen[paramName] = true

			// Try to infer parameter type from usage context
			paramType := inferParameterType(sourceCode, paramName)

			// Create parameter definition
			param := types.DynamicParameter{
				Name:        paramName,
				Type:        paramType,
				Required:    false, // Conservative: mark as optional by default
				Description: "Parameter " + paramName,
			}

			parameters = append(parameters, param)
		}
	}

	return parameters
}

// inferParameterType attempts to infer the parameter type from its usage in the code
func inferParameterType(sourceCode string, paramName string) string {
	lowerCode := strings.ToLower(sourceCode)
	lowerParam := strings.ToLower(paramName)

	// Step 1: Find the variable that receives this parameter value
	// Pattern: READ TABLE it_params ... WITH KEY name = 'PARAM_NAME'.
	//          IF sy-subrc = 0.
	//            lv_variable_name = ls_param-value.
	readPattern := regexp.MustCompile(`(?i)READ\s+TABLE\s+it_params[^.]*WITH\s+KEY\s+name\s*=\s*['"]` + paramName + `['"][^.]*\.(?:\s*IF\s+sy-subrc[^.]*\.)?(?:\s*|\s+)(\w+)\s*=\s*\w+\s*-\s*value`)
	if matches := readPattern.FindStringSubmatch(sourceCode); len(matches) > 1 {
		variableName := strings.ToLower(matches[1])

		// Step 2: Find the DATA declaration for this variable
		// Pattern: lv_variable_name TYPE xxx
		dataPattern := regexp.MustCompile(`(?i)(?:DATA:|,)\s*` + regexp.QuoteMeta(variableName) + `\s+TYPE\s+(\w+)`)
		if typeMatches := dataPattern.FindStringSubmatch(sourceCode); len(typeMatches) > 1 {
			typeName := strings.ToLower(typeMatches[1])

			// Map ABAP types to JSON schema types
			switch typeName {
			case "i", "int4", "int8", "p", "decfloat16", "decfloat34", "f":
				return "number"
			case "abap_bool", "boolean", "abap_boolean", "boole_d", "xfeld":
				return "boolean"
			case "string", "text", "char", "c", "numc", "tabname", "syst_title":
				return "string"
			default:
				// For unknown types, default to string
				return "string"
			}
		}
	}

	// Fallback: Pattern-based inference
	// Pattern: Variable used in numeric context (UP TO xxx ROWS, MAX xxx, etc.)
	numericContextPattern := regexp.MustCompile(`(?i)(UP\s+TO|MAX|LIMIT|COUNT|SUM|AVG)\s+\w*` + regexp.QuoteMeta(lowerParam))
	if numericContextPattern.MatchString(lowerCode) {
		return "number"
	}

	// Default to string type (safest assumption)
	return "string"
}

// FixCommonABAPIssues automatically fixes common ABAP code issues
// - Capitalizes REPORT statements
// - Capitalizes program names in REPORT statements
func FixCommonABAPIssues(sourceCode string) string {
	lines := strings.Split(sourceCode, "\n")
	fixed := make([]string, 0, len(lines))

	reportPattern := regexp.MustCompile(`(?i)^(\s*)report\s+(\S+)(.*)$`)

	for _, line := range lines {
		// Check if this is a REPORT statement (case-insensitive)
		if matches := reportPattern.FindStringSubmatch(line); matches != nil {
			indent := matches[1]
			programNameWithPeriod := matches[2]
			rest := matches[3]

			// Remove period from program name if present, we'll add it back at the end
			programName := strings.TrimSuffix(programNameWithPeriod, ".")
			programName = strings.ToUpper(programName)

			// Reconstruct with uppercase REPORT and program name, always with period
			fixedLine := indent + "REPORT " + programName
			if strings.TrimSpace(rest) != "" {
				fixedLine += rest
			} else {
				fixedLine += "."
			}
			fixed = append(fixed, fixedLine)
		} else {
			fixed = append(fixed, line)
		}
	}

	return strings.Join(fixed, "\n")
}

// ABAPAnalysisResult holds the results of ABAP source code analysis
type ABAPAnalysisResult struct {
	Parameters []types.DynamicParameter `json:"parameters"`
	SAPTables  []string                 `json:"sapTables"`
	Errors     []string                 `json:"errors"`
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// GenerateRFC6570Template creates an RFC 6570 URI template from base URI and parameters
// Example: sap://resource + [param1, param2] → sap://resource{?param1,param2}
// Follows RFC 6570 specification for URI templates
func GenerateRFC6570Template(baseURI string, params []types.DynamicParameter) string {
	if baseURI == "" || len(params) == 0 {
		return baseURI // No modification if no base URI or no parameters
	}

	// Strip any existing query parameters or template variables from base URI
	cleanURI := baseURI
	if idx := strings.Index(cleanURI, "?"); idx > 0 {
		cleanURI = cleanURI[:idx]
	}
	if idx := strings.Index(cleanURI, "{"); idx > 0 {
		cleanURI = cleanURI[:idx]
	}

	// Separate required and optional parameters
	var requiredParams []string
	var optionalParams []string

	for _, param := range params {
		if param.Required {
			requiredParams = append(requiredParams, param.Name)
		} else {
			optionalParams = append(optionalParams, param.Name)
		}
	}

	// Build RFC 6570 template
	result := cleanURI

	// Add required parameters as path variables: /{param1}/{param2}
	if len(requiredParams) > 0 {
		for _, paramName := range requiredParams {
			result += "/{" + paramName + "}"
		}
	}

	// Add optional parameters as query variables: {?param1,param2}
	if len(optionalParams) > 0 {
		result += "{?" + strings.Join(optionalParams, ",") + "}"
	}

	return result
}

// ValidateRFC6570Template validates URI template syntax using RFC 6570 library
// Returns error if template is invalid, nil if valid
func ValidateRFC6570Template(uri string) error {
	if uri == "" {
		return nil // Empty URI is valid (will be auto-generated)
	}

	// Check scheme - should be sap:// for resources
	if !strings.HasPrefix(uri, "sap://") && !strings.HasPrefix(uri, "/") {
		return fmt.Errorf("URI must start with 'sap://' scheme, got: %s", uri)
	}

	// If URI contains template variables, validate using RFC 6570 library
	if strings.Contains(uri, "{") {
		_, err := uritemplate.New(uri)
		if err != nil {
			return fmt.Errorf("invalid RFC 6570 URI template: %w", err)
		}
	}

	return nil
}
