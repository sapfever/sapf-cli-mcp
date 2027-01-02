// SPDX-License-Identifier: Apache-2.0

package docs

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/glamour"
)

// RenderMarkdown renders markdown content with glamour
func RenderMarkdown(content string) (string, error) {
	r, err := glamour.NewTermRenderer(
		glamour.WithAutoStyle(),
		glamour.WithWordWrap(100),
	)
	if err != nil {
		return "", fmt.Errorf("failed to create markdown renderer: %w", err)
	}

	rendered, err := r.Render(content)
	if err != nil {
		return "", fmt.Errorf("failed to render markdown: %w", err)
	}

	return rendered, nil
}

// RenderDocTree renders a hierarchical view of all documentation
func RenderDocTree() string {
	var sb strings.Builder

	sb.WriteString("# sapf-cli documentation\n\n")

	tree := GetDocTree()

	// Define category display names and descriptions
	categoryInfo := map[DocCategory]struct {
		displayName string
		description string
	}{
		CategoryProtocols: {
			displayName: "Protocols",
			description: "Communication protocols and specifications",
		},
		CategoryCLI: {
			displayName: "CLI Reference",
			description: "Command-line interface documentation",
		},
		CategoryDevelopment: {
			displayName: "Development",
			description: "Tool and resource development guides",
		},
		CategoryDeployment: {
			displayName: "Deployment",
			description: "Deployment and system requirements",
		},
	}

	// Display categories in order
	categories := ListAllCategories()
	for _, category := range categories {
		info := categoryInfo[category]
		docs := tree[category]

		sb.WriteString(fmt.Sprintf("## %s\n", info.displayName))
		sb.WriteString(fmt.Sprintf("*%s*\n\n", info.description))

		if len(docs) == 0 {
			sb.WriteString("*No documentation files available*\n\n")
			continue
		}

		for _, doc := range docs {
			// Format document name for display
			displayName := formatDocName(doc)
			sb.WriteString(fmt.Sprintf("- **%s** - `docs show %s/%s`\n", displayName, category, doc))
		}
		sb.WriteString("\n")
	}

	sb.WriteString("## Install topics\n")
	sb.WriteString("*Step-by-step manual install of the SAP-side backend*\n\n")
	for _, t := range Topics {
		sb.WriteString(fmt.Sprintf("- **%s** - `docs show %s`\n", t.Title, t.Slug))
	}
	sb.WriteString("\nThe exact ABAP and DDIC sources: `docs source --list`, then `docs source <OBJECT>`.\n\n")

	sb.WriteString("---\n\n")
	sb.WriteString("**Usage**: `sapf-cli docs show <category>/<document>`\n")
	sb.WriteString("**Example**: `sapf-cli docs show cli/OUTPUT_FORMATS`\n")

	return sb.String()
}

// formatDocName converts document filename to display name
// Example: "OUTPUT_FORMATS" → "Output Formats"
func formatDocName(filename string) string {
	// Replace underscores with spaces
	name := strings.ReplaceAll(filename, "_", " ")

	// Convert to title case
	words := strings.Fields(strings.ToLower(name))
	for i, word := range words {
		if len(word) > 0 {
			// Handle special acronyms
			switch strings.ToUpper(word) {
			case "sap", "cli", "abap", "rfc", "mcp", "api", "json", "xml", "sql", "http", "jwt", "ttl":
				words[i] = strings.ToUpper(word)
			case "sip":
				words[i] = "SIP"
			default:
				words[i] = strings.ToUpper(word[:1]) + word[1:]
			}
		}
	}

	return strings.Join(words, " ")
}

// RenderSearchResults renders search results
func RenderSearchResults(query string, results []DocPath) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("# 🔍 Search Results for \"%s\"\n\n", query))

	if len(results) == 0 {
		sb.WriteString("*No results found*\n\n")
		sb.WriteString("Try a different search term or browse all documentation with `docs list`\n")
		return sb.String()
	}

	sb.WriteString(fmt.Sprintf("Found %d result(s):\n\n", len(results)))

	for _, result := range results {
		displayName := formatDocName(result.Filename)
		categoryInfo := map[DocCategory]string{
			CategoryProtocols:   "Protocols",
			CategoryCLI:         "CLI",
			CategoryDevelopment: "Development",
			CategoryDeployment:  "Deployment",
		}

		sb.WriteString(fmt.Sprintf("- **%s** (%s) - `docs show %s/%s`\n",
			displayName,
			categoryInfo[result.Category],
			result.Category,
			result.Filename))
	}

	sb.WriteString("\n---\n\n")
	sb.WriteString("**View a document**: `sapf-cli docs show <category>/<document>`\n")

	return sb.String()
}

// RenderCategoryDocs renders all documents in a category
func RenderCategoryDocs(category DocCategory) (string, error) {
	docs, err := ListDocs(category)
	if err != nil {
		return "", err
	}

	var sb strings.Builder

	categoryInfo := map[DocCategory]string{
		CategoryProtocols:   "Protocols",
		CategoryCLI:         "CLI Reference",
		CategoryDevelopment: "Development",
		CategoryDeployment:  "Deployment",
	}

	sb.WriteString(fmt.Sprintf("# 📖 %s Documentation\n\n", categoryInfo[category]))

	if len(docs) == 0 {
		sb.WriteString("*No documentation files available in this category*\n")
		return sb.String(), nil
	}

	sb.WriteString(fmt.Sprintf("Available documents (%d):\n\n", len(docs)))

	for _, doc := range docs {
		displayName := formatDocName(doc)
		sb.WriteString(fmt.Sprintf("- **%s** - `docs show %s/%s`\n", displayName, category, doc))
	}

	sb.WriteString("\n---\n\n")
	sb.WriteString("**View a document**: `sapf-cli docs show <category>/<document>`\n")

	return sb.String(), nil
}
