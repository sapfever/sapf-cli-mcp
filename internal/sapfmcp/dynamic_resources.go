// SPDX-License-Identifier: Apache-2.0

package sapfmcp

import (
	"context"
	"fmt"
	"log"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/managers"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
)

// registerDynamicResources registers all dynamic resources loaded from ~/.sapfever directory
func registerDynamicResources(mcpServer *server.MCPServer, mcpManager managers.MCPManager, systemID string) error {
	// Get all registered resources from MCP Manager
	resources, err := mcpManager.GetRegisteredResources()
	if err != nil {
		return fmt.Errorf("failed to get registered resources: %w", err)
	}

	dynamicResourcesRegistered := 0

	for _, resourceRuntime := range resources {
		// Generate MCP resource definition from runtime (contains templated URI for documentation)
		resourceDef := mcpManager.GetResourceDefinition(resourceRuntime)

		// Create resource template for URI pattern matching with query parameters
		// Example: template "sap://inventory/stock{?material,plant}" matches "sap://inventory/stock?material=X&plant=Y"
		resourceTemplate := mcp.NewResourceTemplate(
			resourceRuntime.URI, // Use full templated URI (e.g., sap://inventory/stock{?material,plant...})
			resourceDef.Name,
			mcp.WithTemplateDescription(resourceDef.Description),
			mcp.WithTemplateMIMEType(resourceDef.MIMEType),
		)

		// Create regular resource for listing purposes (using FULL templated URI)
		// This ensures the resource appears in list_resources response WITH query parameters visible
		// CRITICAL FIX: Use full templated URI so clients (like Copilot Studio) know available parameters
		baseResource := mcp.NewResource(
			resourceRuntime.URI, // Use full templated URI WITH query template
			resourceDef.Name,
			mcp.WithResourceDescription(resourceDef.Description),
			mcp.WithMIMEType(resourceDef.MIMEType),
		)

		// Create read handler that delegates to MCP Manager (works for both registrations)
		readHandler := func(runtime *types.DynamicResourceRuntime, sysID string) server.ResourceTemplateHandlerFunc {
			return func(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
				log.Printf("MCP: Resource read request - URI: %s, Template URI: %s",
					request.Params.URI, runtime.URI)

				// Delegate to MCP Manager which handles parameter extraction
				// Parameters are extracted by MCP-Go library and passed in request.Params.Arguments
				result, err := mcpManager.HandleResourceRead(
					ctx,
					runtime.Template.Name,
					request,
					types.ClientTypeCustomer,
					"mcp-customer",
					sysID,
				)
				if err != nil {
					log.Printf("MCP: Resource execution failed for '%s': %v", runtime.Template.Name, err)
					return []mcp.ResourceContents{
						mcp.TextResourceContents{
							Text: fmt.Sprintf("Resource execution failed: %v", err),
							URI:  request.Params.URI, // Use requested URI in error response
						},
					}, nil
				}

				// Return result as text content with the requested URI
				return []mcp.ResourceContents{
					mcp.TextResourceContents{
						Text: result,
						URI:  request.Params.URI, // Use the actual requested URI (with query params)
					},
				}, nil
			}
		}(resourceRuntime, systemID)

		// DUAL REGISTRATION APPROACH:
		// 1. Register as regular resource (for listing - appears in list_resources)
		// 2. Register as resource template (for URI pattern matching with query params)
		// This ensures resources are discoverable AND executable with query parameters

		// Register as regular resource (for listing)
		mcpServer.AddResource(baseResource, func(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
			// Convert to template handler call
			return readHandler(ctx, request)
		})

		// Register as resource template (for pattern matching)
		mcpServer.AddResourceTemplate(resourceTemplate, readHandler)

		dynamicResourcesRegistered++
		log.Printf("MCP: Registered dynamic resource '%s' (templated URI: '%s')",
			resourceRuntime.Template.Name, resourceRuntime.URI)
	}

	log.Printf("Registered %d dynamic resources from ~/.sapfever directory", dynamicResourcesRegistered)
	return nil
}
