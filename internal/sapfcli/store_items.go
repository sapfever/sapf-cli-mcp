// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"

	"github.com/spf13/cobra"
)

// Unified store item commands

var storeItemDownloadCmd = &cobra.Command{
	Use:   "download <identifier[@version]>",
	Short: "Download a tool or resource from the store",
	Long: `Download an item from the tool store.

You can specify the item by:
  - Numeric ID: sapf-cli store download 123
  - Numeric ID with version: sapf-cli store download 123@1.0.0
  - @developer/name: sapf-cli store download @johndoe/my_stock_tool
  - @developer/name with version: sapf-cli store download @johndoe/my_stock_tool@1.2.0

Version formats:
  - @1.0.0   - Exact version
  - @1.2.x   - Latest patch in 1.2.x series
  - @latest  - Latest approved version (default)

Use --folder to create a named folder for the item files.

Note: the store decides whether you may download an item.`,
	Args:          cobra.ExactArgs(1),
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE:          runStoreItemDownload,
}

var storeItemListCmd = &cobra.Command{
	Use:   "list",
	Short: "List your items and the items you published",
	Long: `List all items you have access to:
  - Items you own (tools and resources)
  - Published items (items you've submitted to the store)`,
	RunE: runStoreItemList,
}

var storeItemSearchCmd = &cobra.Command{
	Use:   "search <query>",
	Short: "Search for items in the store",
	Long:  "Search for tools and resources in the tool store by name, category, or description",
	Args:  cobra.ExactArgs(1),
	RunE:  runStoreItemSearch,
}

var storeItemPublishCmd = &cobra.Command{
	Use:   "publish",
	Short: "Publish a tool or resource to the store",
	Long: `Publish a tool or resource with template and source code to the tool store for review.

Item type is auto-detected from the template:
  - Resources: templates with mime_type or uri fields
  - Tools: templates with inputSchema field

Examples:
  # Auto-detect type from template (recommended)
  sapf-cli store publish -t template.json -s source.abap

  # Explicitly specify type
  sapf-cli store publish -t template.json -s source.abap --type resource`,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE:          runStoreItemPublish,
}

var storeItemStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Check publication status of your items",
	Long:  "View the status of your published tools and resources (pending, approved, rejected)",
	RunE:  runStoreItemStatus,
}

var storeItemBrowseCmd = &cobra.Command{
	Use:   "browse",
	Short: "Browse available items in the store",
	Long:  "Browse all approved items available in the tool store",
	RunE:  runStoreItemBrowse,
}

var storeItemDeleteCmd = &cobra.Command{
	Use:   "delete <item_id>",
	Short: "Delete a pending or rejected item/version from the store",
	Long: `Delete an unpublished item or pending version from the tool store.

Behavior (like GitHub PRs):
  - New item with only pending version → deletes entire item
  - Approved item with new pending version → deletes only the pending version
  - Use --version-id to delete a specific pending version

You can only delete:
  - Items you own that are pending or rejected
  - Pending versions of your approved items

Examples:
  sapf-cli store delete 123                     # Delete pending item
  sapf-cli store delete 456 --type resource    # Delete pending resource
  sapf-cli store delete 123 --version-id 789   # Delete specific pending version`,
	Args:          cobra.ExactArgs(1),
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE:          runStoreItemDelete,
}

var storeItemVersionsCmd = &cobra.Command{
	Use:   "versions <item_id>",
	Short: "List versions of a store item",
	Long: `Show all versions of a tool or resource in the tool store.

Examples:
  sapf-cli store versions 14
  sapf-cli store versions 14 --type resource`,
	Args:          cobra.ExactArgs(1),
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE:          runStoreItemVersions,
}

var storeItemDeprecateCmd = &cobra.Command{
	Use:   "deprecate <item_id>",
	Short: "Deprecate an approved item or version in the store",
	Long: `Deprecate an approved item or specific version in the tool store.

Behavior:
  - Without --version-id: deprecates the entire item and all approved versions
  - With --version-id: deprecates only the specified approved version

You can only deprecate:
  - Items you own that are currently approved
  - Approved versions of your items

Examples:
  sapf-cli store deprecate 123                     # Deprecate entire item
  sapf-cli store deprecate 456 --type resource    # Deprecate resource
  sapf-cli store deprecate 123 --version-id 789   # Deprecate specific version`,
	Args:          cobra.ExactArgs(1),
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE:          runStoreItemDeprecate,
}

var (
	itemPublishTemplate    string
	itemPublishSource      string
	itemPublishVersion     string
	itemPublishChangelog   string
	itemPublishType        string
	itemDownloadFolder     bool
	itemListCategory       string
	itemListType           string
	itemListLimit          int
	itemBrowseCategory     string
	itemBrowseType         string
	itemBrowseLimit        int
	itemDeleteType         string
	itemDeleteVersionID    int
	itemVersionsType       string
	itemDeprecateType      string
	itemDeprecateVersionID int
)

func init() {
	// Download flags
	storeItemDownloadCmd.Flags().BoolVar(&itemDownloadYes, "yes", false, "Do not ask for confirmation (after you reviewed the item)")
	storeItemDownloadCmd.Flags().BoolVar(&itemDownloadFolder, "folder", false, "Create a folder named after the item for downloaded files")

	// List flags
	storeItemListCmd.Flags().StringVar(&itemListCategory, "category", "", "Filter by category")
	storeItemListCmd.Flags().StringVar(&itemListType, "type", "", "Filter by type (tool or resource)")
	storeItemListCmd.Flags().IntVar(&itemListLimit, "limit", 50, "Maximum number of items to display")

	// Search flags (reuse list flags pattern)

	// Publish flags
	storeItemPublishCmd.Flags().BoolVar(&itemPublishYes, "yes", false, "Do not ask for consent (after you read the Developer Agreement)")
	storeItemPublishCmd.Flags().StringVarP(&itemPublishTemplate, "template-file", "t", "", "Path to template.json file (required)")
	storeItemPublishCmd.Flags().StringVarP(&itemPublishSource, "source-file", "s", "", "Path to source code file (required)")
	storeItemPublishCmd.Flags().StringVar(&itemPublishVersion, "version", "", "Version number (overrides template version)")
	storeItemPublishCmd.Flags().StringVar(&itemPublishChangelog, "changelog", "", "Version changelog/release notes")
	storeItemPublishCmd.Flags().StringVar(&itemPublishType, "type", "tool", "Item type: tool or resource")
	storeItemPublishCmd.MarkFlagRequired("template-file")
	storeItemPublishCmd.MarkFlagRequired("source-file")

	// Browse flags
	storeItemBrowseCmd.Flags().StringVar(&itemBrowseCategory, "category", "", "Filter by category")
	storeItemBrowseCmd.Flags().StringVar(&itemBrowseType, "type", "", "Filter by type (tool or resource)")
	storeItemBrowseCmd.Flags().IntVar(&itemBrowseLimit, "limit", 50, "Maximum number of items to display")

	// Delete flags
	storeItemDeleteCmd.Flags().StringVar(&itemDeleteType, "type", "tool", "Item type: tool or resource")
	storeItemDeleteCmd.Flags().IntVar(&itemDeleteVersionID, "version-id", 0, "Delete a specific version (by version ID)")

	// Versions flags
	storeItemVersionsCmd.Flags().StringVar(&itemVersionsType, "type", "tool", "Item type: tool or resource")

	// Deprecate flags
	storeItemDeprecateCmd.Flags().StringVar(&itemDeprecateType, "type", "tool", "Item type: tool or resource")
	storeItemDeprecateCmd.Flags().IntVar(&itemDeprecateVersionID, "version-id", 0, "Deprecate a specific version (by version ID)")

	// Add unified commands to store
	storeCmd.AddCommand(storeItemDownloadCmd)
	storeCmd.AddCommand(storeItemListCmd)
	storeCmd.AddCommand(storeItemSearchCmd)
	storeCmd.AddCommand(storeItemPublishCmd)
	storeCmd.AddCommand(storeItemStatusCmd)
	storeCmd.AddCommand(storeItemBrowseCmd)
	storeCmd.AddCommand(storeItemDeleteCmd)
	storeCmd.AddCommand(storeItemVersionsCmd)
	storeCmd.AddCommand(storeItemDeprecateCmd)
}

// storeIdentifier holds parsed identifier components
type storeIdentifier struct {
	Identifier string // The identifier part (ID or @developer/name)
	Version    string // Version (empty means "latest")
}

// parseItemIdentifier parses the item identifier and extracts version
// Supports:
// - Numeric ID: "123" -> {Identifier: "123", Version: ""}
// - Numeric ID with version: "123@1.0.0" -> {Identifier: "123", Version: "1.0.0"}
// - @developer/name: "@johndoe/my_stock_tool" -> {Identifier: "@johndoe/my_stock_tool", Version: ""}
// - @developer/name with version: "@johndoe/my_stock_tool@1.0.0" -> {Identifier: "@johndoe/my_stock_tool", Version: "1.0.0"}
func parseItemIdentifier(input string) (*storeIdentifier, error) {
	if strings.HasPrefix(input, "@") {
		// Format: @developer/item_name[@version]
		withoutAt := input[1:]
		parts := strings.SplitN(withoutAt, "/", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid format. Use: @developer/item_name[@version]")
		}

		developer := parts[0]
		nameAndVersion := parts[1]

		// Split name and version (version is after the last @)
		name, version := splitNameVersion(nameAndVersion)

		return &storeIdentifier{
			Identifier: "@" + developer + "/" + name,
			Version:    version,
		}, nil
	}

	// Numeric ID or ID@version
	id, version := splitNameVersion(input)

	return &storeIdentifier{
		Identifier: id,
		Version:    version,
	}, nil
}

// splitNameVersion splits "name@version" into name and version
// If no @ is found, version is empty (defaults to latest)
func splitNameVersion(s string) (name, version string) {
	idx := strings.LastIndex(s, "@")
	if idx == -1 {
		return s, ""
	}
	return s[:idx], s[idx+1:]
}

var itemDownloadYes bool

func runStoreItemDownload(cmd *cobra.Command, args []string) error {
	input := args[0]

	// Parse identifier and version
	parsed, err := parseItemIdentifier(input)
	if err != nil {
		return fmt.Errorf("invalid identifier: %w", err)
	}

	// Load the session
	sess, err := loadStoreSession()
	if err != nil {
		return err
	}

	// Try to download as tool first, then as resource
	itemTypes := []string{"tool", "resource"}
	var lastErr error
	var downloadedItem *storeItem

	for _, itemType := range itemTypes {
		item, err := tryDownloadItem(parsed.Identifier, parsed.Version, itemType, sess.Token)
		if err == nil {
			downloadedItem = item
			break
		}
		lastErr = err
		// If it's a "not found" error, try the other type
		if !strings.Contains(err.Error(), "404") && !strings.Contains(err.Error(), "not found") {
			// If it's a different error (e.g., access denied), return it
			return err
		}
	}

	if downloadedItem == nil {
		if lastErr != nil {
			return lastErr
		}
		return fmt.Errorf("item not found: %s", parsed.Identifier)
	}

	// The item came from a server this client does not control: validate
	// it, show what it is, and ask before writing anything.
	if err := checkItemName(downloadedItem.Name); err != nil {
		return err
	}
	if downloadedItem.Template == nil {
		return fmt.Errorf("refusing the item: it has no template")
	}
	fmt.Printf("Item:       %s (v%s, %s)\n", downloadedItem.Name, downloadedItem.Version, downloadedItem.ItemType)
	fmt.Printf("Developer:  %s\n", downloadedItem.Developer.Name)
	fmt.Printf("Source:     %d lines, %d bytes\n", strings.Count(downloadedItem.SourceCode, "\n")+1, len(downloadedItem.SourceCode))
	if w := sourceWarnings(downloadedItem.SourceCode); len(w) > 0 {
		fmt.Println("Review carefully, this source:")
		for _, line := range w {
			fmt.Println("  - " + line)
		}
	} else {
		fmt.Println("No risky statements were found by a simple check. That is not a security review.")
	}
	fmt.Println("Downloaded items are untrusted. Nothing is deployed to SAP by this command.")
	if err := confirm("Write the template and source files to disk?", itemDownloadYes); err != nil {
		return err
	}

	// Determine output directory
	outputDir := "."
	if itemDownloadFolder {
		outputDir = downloadedItem.Name
		if err := os.MkdirAll(outputDir, 0755); err != nil {
			return fmt.Errorf("failed to create folder '%s': %w", outputDir, err)
		}
	}

	// Write template file
	templatePath := filepath.Join(outputDir, downloadedItem.Name+"_template.json")
	templateBytes, err := json.MarshalIndent(downloadedItem.Template, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal template: %w", err)
	}

	if err := os.WriteFile(templatePath, templateBytes, 0644); err != nil {
		return fmt.Errorf("failed to write template file: %w", err)
	}

	// Write source file
	sourcePath := filepath.Join(outputDir, downloadedItem.Name+"_source.abap")
	if err := os.WriteFile(sourcePath, []byte(downloadedItem.SourceCode), 0644); err != nil {
		return fmt.Errorf("failed to write source file: %w", err)
	}

	// Display success message
	fmt.Printf("Downloaded %s successfully!\n\n", downloadedItem.ItemType)
	fmt.Printf("Name: %s (v%s)\n", downloadedItem.DisplayName, downloadedItem.Version)
	fmt.Printf("Type: %s\n", downloadedItem.ItemType)
	fmt.Printf("Category: %s\n", downloadedItem.Category)
	if downloadedItem.Description != "" {
		fmt.Printf("Description: %s\n", downloadedItem.Description)
	}
	fmt.Printf("Developer: %s\n", downloadedItem.Developer.Name)
	fmt.Printf("Rating: %.1f/5.0 | Downloads: %d\n", downloadedItem.Rating, downloadedItem.DownloadCount)
	fmt.Printf("\nFiles saved to:\n")
	fmt.Printf("  Template: %s\n", templatePath)
	fmt.Printf("  Source:   %s\n", sourcePath)
	fmt.Printf("\nReview the source before you deploy it. Deploying (`sapf-cli tool create`) writes to SAP.\n")

	return nil
}

type storeItem struct {
	ID            int                    `json:"id"`
	ItemType      string                 `json:"item_type"`
	Name          string                 `json:"name"`
	DisplayName   string                 `json:"display_name"`
	Category      string                 `json:"category"`
	Description   string                 `json:"description"`
	Version       string                 `json:"version"`
	Template      map[string]interface{} `json:"template"`
	SourceCode    string                 `json:"source_code"`
	DownloadCount int                    `json:"download_count"`
	Rating        float64                `json:"rating"`
	IsFree        int                    `json:"is_free"` // SQLite returns 0/1
	Price         int                    `json:"price"`
	Developer     struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Username string `json:"username"`
	} `json:"developer"`
}

func tryDownloadItem(identifier, version, itemType, token string) (*storeItem, error) {
	// Build API URL
	apiURL := getAPIBaseURL() + "/api/store/" + itemType + "/" + identifier

	// Add version query parameter if specified
	if version != "" && version != "latest" {
		apiURL += "?version=" + version
	}

	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+token)

	client := storeHTTPClient()
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download request failed: %w", err)
	}
	defer resp.Body.Close()

	body, berr := limitedBody(resp.Body)
	if berr != nil {
		return nil, berr
	}

	if resp.StatusCode == 404 {
		if version != "" {
			return nil, fmt.Errorf("version '%s' not found (404)", version)
		}
		return nil, fmt.Errorf("not found (404)")
	}

	if resp.StatusCode == 403 {
		var errResp struct {
			Error       string `json:"error"`
			PurchaseURL string `json:"purchase_url"`
		}
		if json.Unmarshal(body, &errResp) == nil && errResp.Error != "" {
			msg := fmt.Sprintf("Access denied: %s", errResp.Error)
			if errResp.PurchaseURL != "" {
				msg += fmt.Sprintf("\nSee: %s", errResp.PurchaseURL)
			}
			return nil, errors.New(msg)
		}
		return nil, fmt.Errorf("access denied by the store")
	}

	if resp.StatusCode != 200 {
		var errResp struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &errResp) == nil && errResp.Error != "" {
			return nil, fmt.Errorf("%s", errResp.Error)
		}
		return nil, fmt.Errorf("download failed (%d): %s", resp.StatusCode, string(body))
	}

	var item storeItem
	if err := json.Unmarshal(body, &item); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	item.ItemType = itemType
	return &item, nil
}

func runStoreItemList(cmd *cobra.Command, args []string) error {
	// Load session
	sess, err := loadStoreSession()
	if err != nil {
		return err
	}

	// Get purchased items
	purchasedItems, err := getPurchasedItems(sess.Token)
	if err != nil {
		fmt.Printf("Warning: could not fetch your items: %v\n", err)
	}

	// Get published items
	publishedItems, err := getPublishedItems(sess.Token)
	if err != nil {
		fmt.Printf("Warning: Could not fetch published items: %v\n", err)
	}

	// Display purchased items
	fmt.Println("=== Your Items ===")
	fmt.Println(strings.Repeat("=", 80))

	if len(purchasedItems) == 0 {
		fmt.Println("\nNo items found.")
		fmt.Println("Browse the store: sapf-cli store browse")
	} else {
		fmt.Printf("\n%-6s %-30s %-10s %-20s\n", "ID", "Name", "Type", "Developer")
		fmt.Println(strings.Repeat("-", 70))
		for _, item := range purchasedItems {
			developerDisplay := item.Developer.Username
			if developerDisplay == "" {
				developerDisplay = item.Developer.Name
			}
			if developerDisplay != "" {
				developerDisplay = "@" + developerDisplay
			}
			fmt.Printf("%-6d %-30s %-10s %-20s\n",
				item.ID,
				truncateString(item.DisplayName, 28),
				item.ItemType,
				truncateString(developerDisplay, 18),
			)
		}
	}

	// Display published items
	fmt.Println("\n\n=== Published Items ===")
	fmt.Println(strings.Repeat("=", 80))

	if len(publishedItems) == 0 {
		fmt.Println("\nNo items published yet.")
		fmt.Println("Publish your first item: sapf-cli store publish -t template.json -s source.abap")
	} else {
		fmt.Printf("\n%-6s %-30s %-10s %-12s\n", "ID", "Name", "Type", "Status")
		fmt.Println(strings.Repeat("-", 60))
		for _, item := range publishedItems {
			statusIcon := ""
			switch item.Status {
			case "approved":
				statusIcon = "[approved]"
			case "pending":
				statusIcon = "[pending]"
			case "rejected":
				statusIcon = "[rejected]"
			default:
				statusIcon = "[" + item.Status + "]"
			}
			fmt.Printf("%-6d %-30s %-10s %-12s\n",
				item.ID,
				truncateString(item.DisplayName, 28),
				item.ItemType,
				statusIcon,
			)
		}
	}

	fmt.Println("\n\nUse 'sapf-cli store download <id>' or 'sapf-cli store download @developer/name' to download an item")

	return nil
}

type purchasedItem struct {
	ID          int    `json:"id"`
	ItemType    string `json:"item_type"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Category    string `json:"category"`
	Version     string `json:"version"`
	Developer   struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Username string `json:"username"`
	} `json:"developer"`
	PurchasedAt string `json:"purchased_at"`
}

type publishedItem struct {
	ID          int     `json:"id"`
	ItemType    string  `json:"item_type"`
	Name        string  `json:"name"`
	DisplayName string  `json:"display_name"`
	Category    string  `json:"category"`
	Version     string  `json:"version"`
	Status      string  `json:"status"`
	Downloads   int     `json:"download_count"`
	Rating      float64 `json:"rating"`
	CreatedAt   string  `json:"created_at"`
}

func getPurchasedItems(token string) ([]purchasedItem, error) {
	// This API needs to be created on the backend to return purchased items
	// For now, we'll combine tool and resource purchases
	apiURL := getAPIBaseURL() + "/api/users/purchased-items"
	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	client := storeHTTPClient()
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		body, _ := limitedBody(resp.Body)
		return nil, fmt.Errorf("failed to get your items (%d): %s", resp.StatusCode, string(body))
	}

	var result struct {
		Items []purchasedItem `json:"items"`
	}

	body, _ := limitedBody(resp.Body)
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}

	return result.Items, nil
}

func getPublishedItems(token string) ([]publishedItem, error) {
	// Get items from my-items endpoint
	apiURL := getAPIBaseURL() + "/api/store/tool/my-items"
	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	client := storeHTTPClient()
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var allItems []publishedItem

	if resp.StatusCode == 200 {
		var result struct {
			Items []publishedItem `json:"items"`
		}
		body, _ := limitedBody(resp.Body)
		if json.Unmarshal(body, &result) == nil {
			for i := range result.Items {
				result.Items[i].ItemType = "tool"
			}
			allItems = append(allItems, result.Items...)
		}
	}

	// Also get resources
	apiURL = getAPIBaseURL() + "/api/store/resource/my-items"
	req, err = http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return allItems, nil
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err = client.Do(req)
	if err != nil {
		return allItems, nil
	}
	defer resp.Body.Close()

	if resp.StatusCode == 200 {
		var result struct {
			Items []publishedItem `json:"items"`
		}
		body, _ := limitedBody(resp.Body)
		if json.Unmarshal(body, &result) == nil {
			for i := range result.Items {
				result.Items[i].ItemType = "resource"
			}
			allItems = append(allItems, result.Items...)
		}
	}

	return allItems, nil
}

func runStoreItemSearch(cmd *cobra.Command, args []string) error {
	query := args[0]

	// Search both tools and resources
	var allItems []browseItem

	// Search tools
	q := url.QueryEscape(query)
	toolsURL := getAPIBaseURL() + "/api/store/tool/search?q=" + q
	toolItems, terr := fetchBrowseItems(toolsURL, "tool")
	allItems = append(allItems, toolItems...)

	// Search resources
	resourcesURL := getAPIBaseURL() + "/api/store/resource/search?q=" + q
	resourceItems, rerr := fetchBrowseItems(resourcesURL, "resource")
	allItems = append(allItems, resourceItems...)

	// A failed search is an error, never "no items found".
	if terr != nil || rerr != nil {
		err := terr
		if err == nil {
			err = rerr
		}
		return &cliError{msg: "cannot search the store: " + err.Error()}
	}

	// Display results
	fmt.Printf("Search Results for '%s' (%d found)\n", query, len(allItems))
	fmt.Println(strings.Repeat("=", 80))

	if len(allItems) == 0 {
		fmt.Println("\nNo items found matching your search.")
		return nil
	}

	displayBrowseItems(allItems)
	fmt.Printf("\n\nUse 'sapf-cli store download <id>' to download an item\n")

	return nil
}

var itemPublishYes bool

func runStoreItemPublish(cmd *cobra.Command, args []string) error {
	// A class needs an explicit --system before anything else happens.
	if err := checkPublishClassSystem(cmd); err != nil {
		return err
	}

	// Load session
	sess, err := loadStoreSession()
	if err != nil {
		return err
	}

	// Read template file
	templateData, err := os.ReadFile(itemPublishTemplate)
	if err != nil {
		return fmt.Errorf("failed to read template file: %w", err)
	}

	// Parse template to extract metadata
	var template map[string]interface{}
	if err := json.Unmarshal(templateData, &template); err != nil {
		return fmt.Errorf("invalid template JSON: %w", err)
	}

	// Auto-detect item type from template structure
	// Resources have: mime_type, mimeType, or uri fields
	// Tools have: inputSchema or input_schema fields
	itemType := strings.ToLower(itemPublishType)
	typeExplicitlySet := cmd.Flags().Changed("type")

	_, hasMimeType := template["mime_type"]
	_, hasMimeTypeCamel := template["mimeType"]
	_, hasUri := template["uri"]
	_, hasInputSchema := template["inputSchema"]
	_, hasInputSchemaSnake := template["input_schema"]

	isResource := hasMimeType || hasMimeTypeCamel || hasUri
	isTool := hasInputSchema || hasInputSchemaSnake

	if !typeExplicitlySet {
		// Auto-detect based on template fields
		if isResource && !isTool {
			itemType = "resource"
		} else if isTool && !isResource {
			itemType = "tool"
		}
		// If ambiguous or neither, keep default "tool"
	}

	// Validate item type
	if itemType != "tool" && itemType != "resource" {
		return fmt.Errorf("invalid item type '%s'. Use: tool or resource", itemPublishType)
	}

	// Warn if auto-detected type differs from explicit flag
	if typeExplicitlySet {
		if isResource && itemType == "tool" {
			fmt.Printf("⚠️  Warning: Template appears to be a resource (has mime_type/uri) but --type=tool was specified\n")
		} else if isTool && itemType == "resource" {
			fmt.Printf("⚠️  Warning: Template appears to be a tool (has inputSchema) but --type=resource was specified\n")
		}
	} else {
		fmt.Printf("📋 Auto-detected item type: %s\n", itemType)
	}

	// Read source file
	sourceData, err := os.ReadFile(itemPublishSource)
	if err != nil {
		return fmt.Errorf("failed to read source file: %w", err)
	}

	// Extract item name and category from template
	itemName, ok := template["name"].(string)
	if !ok || itemName == "" {
		return fmt.Errorf("template missing required field: name")
	}

	category, ok := template["category"].(string)
	if !ok || category == "" {
		return fmt.Errorf("template missing required field: category")
	}

	description, _ := template["description"].(string)

	// Use version from template if not specified via flag
	version := itemPublishVersion
	if version == "" {
		if templateVersion, ok := template["version"].(string); ok && templateVersion != "" {
			version = templateVersion
		} else {
			return fmt.Errorf("template missing required field: version (or use --version flag)")
		}
	}

	// Consent: publishing sends the template and source to the store, where
	// the store operator's Developer Agreement applies.
	fmt.Printf("About to submit %s %q (v%s) to the store for review.\n", itemType, itemName, version)
	fmt.Println("Your template and source are uploaded. The store's Developer Agreement applies; read it before you publish.")
	fmt.Println("Do not publish SAP-owned code, SDK material, credentials or customer data.")
	if err := confirm("Submit for review?", itemPublishYes); err != nil {
		return err
	}

	// Prepare request payload
	payload := map[string]interface{}{
		"name":        itemName,
		"version":     version,
		"category":    category,
		"description": description,
		"template":    template,
		"source":      string(sourceData),
		"changelog":   itemPublishChangelog,
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to prepare request: %w", err)
	}

	// Call publish API
	apiURL := getAPIBaseURL() + "/api/store/" + itemType + "/publish"
	req, err := http.NewRequest("POST", apiURL, bytes.NewBuffer(payloadBytes))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+sess.Token)

	client := storeHTTPClient()
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("publish request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := limitedBody(resp.Body)

	if resp.StatusCode != 200 {
		var errorResp struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &errorResp) == nil && errorResp.Error != "" {
			return fmt.Errorf("Error: %s", errorResp.Error)
		}
		return fmt.Errorf("publish failed (%d)", resp.StatusCode)
	}

	// Parse response
	var publishResp struct {
		Success   bool   `json:"success"`
		Message   string `json:"message"`
		ItemID    int    `json:"item_id"`
		VersionID int    `json:"version_id"`
		Version   string `json:"version"`
		Status    string `json:"status"`
	}

	if err := json.Unmarshal(body, &publishResp); err != nil {
		return fmt.Errorf("failed to parse response: %w", err)
	}

	// Display success message
	fmt.Printf("%s published successfully!\n\n", titleWord(itemType))
	fmt.Printf("Name: %s\n", itemName)
	fmt.Printf("Type: %s\n", itemType)
	fmt.Printf("Version: %s\n", publishResp.Version)
	fmt.Printf("Status: %s\n", publishResp.Status)
	fmt.Printf("Item ID: %d\n", publishResp.ItemID)
	fmt.Printf("\n%s\n", publishResp.Message)

	return nil
}

func runStoreItemStatus(cmd *cobra.Command, args []string) error {
	// Load session
	sess, err := loadStoreSession()
	if err != nil {
		return err
	}

	// Get all published items
	items, err := getPublishedItems(sess.Token)
	if err != nil {
		return fmt.Errorf("failed to get published items: %w", err)
	}

	// Display status
	fmt.Printf("Your Published Items (%d total)\n", len(items))
	fmt.Println(strings.Repeat("=", 80))

	if len(items) == 0 {
		fmt.Println("\nYou haven't published any items yet.")
		fmt.Println("Use 'sapf-cli store publish -t template.json -s source.abap --type tool' to publish!")
		return nil
	}

	// Group by status
	var pending, approved, rejected []publishedItem

	for _, item := range items {
		switch item.Status {
		case "pending":
			pending = append(pending, item)
		case "approved":
			approved = append(approved, item)
		case "rejected":
			rejected = append(rejected, item)
		}
	}

	// Display approved items
	if len(approved) > 0 {
		fmt.Printf("\n APPROVED (%d)\n", len(approved))
		fmt.Println(strings.Repeat("-", 80))
		for _, item := range approved {
			fmt.Printf("[%d] %s (v%s) - %s [%s]\n", item.ID, item.DisplayName, item.Version, item.Category, item.ItemType)
			fmt.Printf("    Rating: %.1f/5.0 | Downloads: %d\n", item.Rating, item.Downloads)
		}
	}

	// Display pending items
	if len(pending) > 0 {
		fmt.Printf("\n PENDING REVIEW (%d)\n", len(pending))
		fmt.Println(strings.Repeat("-", 80))
		for _, item := range pending {
			fmt.Printf("[%d] %s (v%s) - %s [%s]\n", item.ID, item.DisplayName, item.Version, item.Category, item.ItemType)
			fmt.Printf("    Submitted: %s\n", item.CreatedAt)
		}
	}

	// Display rejected items
	if len(rejected) > 0 {
		fmt.Printf("\n REJECTED (%d)\n", len(rejected))
		fmt.Println(strings.Repeat("-", 80))
		for _, item := range rejected {
			fmt.Printf("[%d] %s (v%s) - %s [%s]\n", item.ID, item.DisplayName, item.Version, item.Category, item.ItemType)
		}
	}

	return nil
}

type browseItem struct {
	ID          int     `json:"id"`
	ItemType    string  `json:"item_type"`
	Name        string  `json:"name"`
	DisplayName string  `json:"display_name"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Version     string  `json:"version"`
	IsFree      int     `json:"is_free"` // SQLite returns 0/1
	Price       int     `json:"price"`
	Rating      float64 `json:"rating"`
	Downloads   int     `json:"download_count"`
	Developer   struct {
		Name     string `json:"name"`
		Username string `json:"username"`
	} `json:"developer"`
}

func runStoreItemBrowse(cmd *cobra.Command, args []string) error {
	var allItems []browseItem

	// Determine which types to fetch
	typesToFetch := []string{"tool", "resource"}
	if itemBrowseType != "" {
		if itemBrowseType != "tool" && itemBrowseType != "resource" {
			return fmt.Errorf("invalid type '%s'. Use: tool or resource", itemBrowseType)
		}
		typesToFetch = []string{itemBrowseType}
	}

	for _, itemType := range typesToFetch {
		// Build API URL
		apiURL := getAPIBaseURL() + "/api/store/" + itemType
		queryParams := fmt.Sprintf("?limit=%d", itemBrowseLimit)
		if itemBrowseCategory != "" {
			queryParams += "&category=" + itemBrowseCategory
		}
		apiURL += queryParams

		items, err := fetchBrowseItems(apiURL, itemType)
		if err != nil {
			fmt.Printf("Warning: Could not fetch %ss: %v\n", itemType, err)
			continue
		}
		allItems = append(allItems, items...)
	}

	// Display items
	typeDisplay := "Items"
	if itemBrowseType != "" {
		typeDisplay = titleWord(itemBrowseType) + "s"
	}

	fmt.Printf("Available %s (%d found)\n", typeDisplay, len(allItems))
	fmt.Println(strings.Repeat("=", 80))

	if len(allItems) == 0 {
		fmt.Println("\nNo items found.")
		return nil
	}

	displayBrowseItems(allItems)
	fmt.Printf("\n\nUse 'sapf-cli store download <id>' to download an item\n")

	return nil
}

func fetchBrowseItems(apiURL, itemType string) ([]browseItem, error) {
	resp, err := storeHTTPClient().Get(apiURL)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, berr := limitedBody(resp.Body)
	if berr != nil {
		return nil, berr
	}

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("request failed (%d): %s", resp.StatusCode, string(body))
	}

	var listResp struct {
		Items []browseItem `json:"items"`
		Total int          `json:"total"`
	}

	if err := json.Unmarshal(body, &listResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	// Set item type for each item
	for i := range listResp.Items {
		if listResp.Items[i].ItemType == "" {
			listResp.Items[i].ItemType = itemType
		}
	}

	return listResp.Items, nil
}

func displayBrowseItems(items []browseItem) {
	for _, item := range items {
		fmt.Printf("\n[%d] %s (v%s) [%s]\n", item.ID, item.DisplayName, item.Version, item.ItemType)
		fmt.Printf("    Category: %s\n", item.Category)
		developerDisplay := item.Developer.Username
		if developerDisplay == "" {
			developerDisplay = item.Developer.Name
		}
		fmt.Printf("    Developer: @%s\n", developerDisplay)
		if item.IsFree == 1 || item.Price == 0 {
			fmt.Printf("    Price: Free\n")
		} else {
			fmt.Printf("    Price: $%.2f\n", float64(item.Price)/100)
		}
		fmt.Printf("    Rating: %.1f/5.0 | Downloads: %d\n", item.Rating, item.Downloads)
		if item.Description != "" {
			fmt.Printf("    %s\n", truncateString(item.Description, 70))
		}
	}
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

func runStoreItemDelete(cmd *cobra.Command, args []string) error {
	itemID := args[0]

	// Validate item ID is numeric
	if _, err := fmt.Sscanf(itemID, "%d", new(int)); err != nil {
		return fmt.Errorf("item ID must be numeric, got: %s", itemID)
	}

	// Load session
	sess, err := loadStoreSession()
	if err != nil {
		return err
	}

	// Validate item type
	itemType := strings.ToLower(itemDeleteType)
	if itemType != "tool" && itemType != "resource" {
		return fmt.Errorf("invalid item type '%s'. Use: tool or resource", itemDeleteType)
	}

	// Build API URL
	apiURL := getAPIBaseURL() + "/api/store/" + itemType + "/" + itemID
	if itemDeleteVersionID > 0 {
		apiURL += fmt.Sprintf("?version_id=%d", itemDeleteVersionID)
	}

	// Create DELETE request
	req, err := http.NewRequest("DELETE", apiURL, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+sess.Token)

	client := storeHTTPClient()
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("delete request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := limitedBody(resp.Body)

	if resp.StatusCode != 200 {
		var errorResp struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &errorResp) == nil && errorResp.Error != "" {
			return fmt.Errorf("Error: %s", errorResp.Error)
		}
		return fmt.Errorf("delete failed (%d): %s", resp.StatusCode, string(body))
	}

	// Parse response
	var deleteResp struct {
		Success         bool   `json:"success"`
		Message         string `json:"message"`
		ItemID          int    `json:"item_id"`
		DeletedVersions int    `json:"deleted_versions"`
		DeletedItem     bool   `json:"deleted_item"`
		Action          string `json:"action"`
	}

	if err := json.Unmarshal(body, &deleteResp); err != nil {
		return fmt.Errorf("failed to parse response: %w", err)
	}

	// Display success message
	fmt.Printf("✓ %s\n\n", deleteResp.Message)
	fmt.Printf("Item ID: %d\n", deleteResp.ItemID)
	fmt.Printf("Versions deleted: %d\n", deleteResp.DeletedVersions)
	if deleteResp.DeletedItem {
		fmt.Println("Item fully removed from store")
	} else {
		fmt.Println("Pending version removed, approved versions remain")
	}

	return nil
}

func runStoreItemVersions(cmd *cobra.Command, args []string) error {
	itemID := args[0]

	// Validate item ID is numeric
	if _, err := fmt.Sscanf(itemID, "%d", new(int)); err != nil {
		return fmt.Errorf("item ID must be numeric, got: %s", itemID)
	}

	// Load session
	sess, err := loadStoreSession()
	if err != nil {
		return err
	}

	// Validate item type
	itemType := strings.ToLower(itemVersionsType)
	if itemType != "tool" && itemType != "resource" {
		return fmt.Errorf("invalid item type '%s'. Use: tool or resource", itemVersionsType)
	}

	// Fetch item detail (which includes versions array)
	apiURL := getAPIBaseURL() + "/api/store/" + itemType + "/" + itemID
	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+sess.Token)

	client := storeHTTPClient()
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := limitedBody(resp.Body)

	if resp.StatusCode != 200 {
		var errorResp struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &errorResp) == nil && errorResp.Error != "" {
			return fmt.Errorf("Error: %s", errorResp.Error)
		}
		return fmt.Errorf("failed to get item (%d): %s", resp.StatusCode, string(body))
	}

	var itemResp struct {
		ID          int    `json:"id"`
		Name        string `json:"name"`
		DisplayName string `json:"display_name"`
		Version     string `json:"version"`
		Versions    []struct {
			ID            int    `json:"id"`
			Version       string `json:"version"`
			Status        string `json:"status"`
			Changelog     string `json:"changelog"`
			DownloadCount int    `json:"download_count"`
			ReleasedAt    string `json:"released_at"`
			CreatedAt     string `json:"created_at"`
		} `json:"versions"`
	}

	if err := json.Unmarshal(body, &itemResp); err != nil {
		return fmt.Errorf("failed to parse response: %w", err)
	}

	// Display item info
	fmt.Printf("Versions for %s (ID: %d, current: v%s)\n", itemResp.DisplayName, itemResp.ID, itemResp.Version)
	fmt.Println(strings.Repeat("=", 80))

	if len(itemResp.Versions) == 0 {
		fmt.Println("\nNo versions found.")
		return nil
	}

	// Display versions table
	fmt.Printf("\n%-6s %-12s %-12s %-10s %-20s\n", "ID", "Version", "Status", "Downloads", "Created At")
	fmt.Println(strings.Repeat("-", 65))

	for _, v := range itemResp.Versions {
		createdAt := v.CreatedAt
		if len(createdAt) > 19 {
			createdAt = createdAt[:19]
		}
		fmt.Printf("%-6d %-12s %-12s %-10d %-20s\n",
			v.ID,
			v.Version,
			v.Status,
			v.DownloadCount,
			createdAt,
		)
		if v.Changelog != "" {
			fmt.Printf("       Changelog: %s\n", truncateString(v.Changelog, 60))
		}
	}

	return nil
}

func runStoreItemDeprecate(cmd *cobra.Command, args []string) error {
	itemID := args[0]

	// Validate item ID is numeric
	if _, err := fmt.Sscanf(itemID, "%d", new(int)); err != nil {
		return fmt.Errorf("item ID must be numeric, got: %s", itemID)
	}

	// Load session
	sess, err := loadStoreSession()
	if err != nil {
		return err
	}

	// Validate item type
	itemType := strings.ToLower(itemDeprecateType)
	if itemType != "tool" && itemType != "resource" {
		return fmt.Errorf("invalid item type '%s'. Use: tool or resource", itemDeprecateType)
	}

	// Build API URL
	apiURL := getAPIBaseURL() + "/api/store/" + itemType + "/" + itemID + "/deprecate"
	if itemDeprecateVersionID > 0 {
		apiURL += fmt.Sprintf("?version_id=%d", itemDeprecateVersionID)
	}

	// Create PATCH request
	req, err := http.NewRequest("PATCH", apiURL, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+sess.Token)

	client := storeHTTPClient()
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("deprecate request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := limitedBody(resp.Body)

	if resp.StatusCode != 200 {
		var errorResp struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &errorResp) == nil && errorResp.Error != "" {
			return fmt.Errorf("Error: %s", errorResp.Error)
		}
		return fmt.Errorf("deprecate failed (%d): %s", resp.StatusCode, string(body))
	}

	// Parse response
	var deprecateResp struct {
		Success            bool   `json:"success"`
		Message            string `json:"message"`
		ItemID             int    `json:"item_id"`
		DeprecatedVersions int    `json:"deprecated_versions"`
		DeprecatedItem     bool   `json:"deprecated_item"`
		Action             string `json:"action"`
	}

	if err := json.Unmarshal(body, &deprecateResp); err != nil {
		return fmt.Errorf("failed to parse response: %w", err)
	}

	// Display success message
	fmt.Printf("✓ %s\n\n", deprecateResp.Message)
	fmt.Printf("Item ID: %d\n", deprecateResp.ItemID)
	fmt.Printf("Versions deprecated: %d\n", deprecateResp.DeprecatedVersions)
	if deprecateResp.DeprecatedItem {
		fmt.Println("Item and all approved versions marked as deprecated")
	} else {
		fmt.Println("Specified version marked as deprecated")
	}

	return nil
}

// titleWord upper-cases the first letter of each word.
func titleWord(s string) string { return cases.Title(language.English).String(s) }
