// SPDX-License-Identifier: Apache-2.0

package docs

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"strings"
)

//go:embed **/*.md
var embeddedDocs embed.FS

// DocCategory represents a documentation category
type DocCategory string

const (
	CategoryProtocols   DocCategory = "protocols"
	CategoryCLI         DocCategory = "cli"
	CategoryDevelopment DocCategory = "development"
	CategoryDeployment  DocCategory = "deployment"
)

// DocPath represents a documentation file path
type DocPath struct {
	Category DocCategory
	Filename string
}

// GetDoc retrieves the content of a documentation file
func GetDoc(category DocCategory, filename string) (string, error) {
	// Ensure filename has .md extension
	if !strings.HasSuffix(filename, ".md") {
		filename += ".md"
	}

	p := path.Join(string(category), filename)

	content, err := embeddedDocs.ReadFile(p)
	if err != nil {
		return "", fmt.Errorf("documentation file not found: %s/%s", category, filename)
	}

	return string(content), nil
}

// ListDocs returns all available documentation files in a category
func ListDocs(category DocCategory) ([]string, error) {
	var docs []string

	err := fs.WalkDir(embeddedDocs, string(category), func(fp string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if !d.IsDir() && strings.HasSuffix(fp, ".md") {
			// Extract just the filename without extension
			filename := path.Base(fp)
			filename = strings.TrimSuffix(filename, ".md")
			docs = append(docs, filename)
		}

		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to list docs in category %s: %w", category, err)
	}

	return docs, nil
}

// ListAllCategories returns all documentation categories
func ListAllCategories() []DocCategory {
	return []DocCategory{
		CategoryProtocols,
		CategoryCLI,
		CategoryDevelopment,
		CategoryDeployment,
	}
}

// GetDocByPath retrieves documentation using path format: "category/filename"
func GetDocByPath(path string) (string, error) {
	parts := strings.Split(path, "/")
	if len(parts) != 2 {
		return "", fmt.Errorf("invalid doc path format, expected 'category/filename', got: %s", path)
	}

	category := DocCategory(parts[0])
	filename := parts[1]

	return GetDoc(category, filename)
}

// SearchDocs searches for documentation files matching a query
func SearchDocs(query string) ([]DocPath, error) {
	var results []DocPath
	query = strings.ToLower(query)

	for _, category := range ListAllCategories() {
		docs, err := ListDocs(category)
		if err != nil {
			continue
		}

		for _, doc := range docs {
			// Match against filename
			if strings.Contains(strings.ToLower(doc), query) {
				results = append(results, DocPath{
					Category: category,
					Filename: doc,
				})
				continue
			}

			// Match against content
			content, err := GetDoc(category, doc)
			if err != nil {
				continue
			}

			if strings.Contains(strings.ToLower(content), query) {
				results = append(results, DocPath{
					Category: category,
					Filename: doc,
				})
			}
		}
	}

	return results, nil
}

// GetDocTree returns a hierarchical structure of all docs
func GetDocTree() map[DocCategory][]string {
	tree := make(map[DocCategory][]string)

	for _, category := range ListAllCategories() {
		docs, err := ListDocs(category)
		if err != nil {
			tree[category] = []string{}
			continue
		}
		tree[category] = docs
	}

	return tree
}
