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

// registerDynamicToolsWithServer registers dynamic tools that are managed by MCP Manager with the MCP server
func registerDynamicToolsWithServer(mcpServer *server.MCPServer, mcpManager managers.MCPManager, systemID string) error {
	// Get all tools that are registered with the MCP Manager
	tools, err := mcpManager.GetRegisteredTools()
	if err != nil {
		return fmt.Errorf("failed to get registered tools: %w", err)
	}

	dynamicToolsRegistered := 0

	for _, toolRuntime := range tools {
		// Generate MCP tool definition from runtime
		toolDef := mcpManager.GetToolDefinition(toolRuntime)

		// Create handler that delegates to MCP Manager
		toolHandler := func(runtime *types.DynamicToolRuntime) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				args, ok := request.Params.Arguments.(map[string]interface{})
				if !ok {
					return mcp.NewToolResultError("Invalid request parameters"), nil
				}

				// Convert MCP request to tool execution request
				executionRequest := &types.ToolExecutionRequest{
					ToolName:   runtime.Template.Name,
					Parameters: args,
					ExecutionContext: &types.ExecutionContext{
						ClientType: types.ClientTypeCustomer,
						UserID:     "mcp-customer",
						SystemID:   systemID,
						Debug:      false,
					},
				}

				// Execute tool via MCP Manager
				result, err := mcpManager.ExecuteTool(ctx, executionRequest)
				if err != nil {
					return mcp.NewToolResultError(fmt.Sprintf("Tool execution failed: %v", err)), nil
				}

				return result, nil
			}
		}(toolRuntime)

		// Register the tool with MCP server
		mcpServer.AddTool(toolDef, toolHandler)
		dynamicToolsRegistered++
		log.Printf("MCP: Registered dynamic tool '%s' with MCP server", toolRuntime.Template.Name)
	}

	log.Printf("Registered %d dynamic tools with MCP server", dynamicToolsRegistered)
	return nil
}
