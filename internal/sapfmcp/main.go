// SPDX-License-Identifier: Apache-2.0

// Package sapfmcp is the implementation of the sapf-mcp-server command. The
// binary in cmd/sapf-mcp-server is a thin main around Run.
package sapfmcp

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/docs"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/managers"
	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/sapfever/sapf-cli-mcp/internal/mock"
	"github.com/sapfever/sapf-cli-mcp/internal/sap"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/classauthor"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
	"github.com/sapfever/sapf-cli-mcp/internal/version"
)

// toolKindFor is the only kind a server registers: an HTTP system hides
// program tools; an RFC system lists programs and classes (a class runs over
// RFC as CLASS->EXECUTE, the proof of 2026-11-08), so it filters nothing.
func toolKindFor(transport string) string {
	if transport == "http" {
		return managers.ToolKindClass
	}
	return ""
}

// filterToolsByKind limits the registered dynamic tools to the kind of the
// connected transport (see toolKindFor). Set it to false to register every
// kind on every system.
const filterToolsByKind = true

func printVersion(w io.Writer) {
	fmt.Fprintf(w, "sapf-mcp-server %s\n", version.Version)
	fmt.Fprintf(w, "Commit: %s\n", version.Commit)
	fmt.Fprintf(w, "Build Time: %s\n", version.BuildTime)
	fmt.Fprintf(w, "Build: %s\n", version.BuildTags())
	fmt.Fprintf(w, "RFC: %s\n", version.SDKStatus())
}

// Run executes sapf-mcp-server with args (without the program name) and
// returns the process exit code. It serves MCP over the given streams (stdio
// in the binary) until the input ends or the process is interrupted. Logs go to
// stderr, never to stdout.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	cfg := struct {
		stdin  io.Reader
		stdout io.Writer
		stderr io.Writer
	}{stdin, stdout, stderr}
	// Logs go to stderr: stdout carries only JSON-RPC.
	log.SetOutput(cfg.stderr)
	log.SetFlags(log.LstdFlags)

	// version without a hyphen
	if len(args) > 0 && args[0] == "version" {
		printVersion(cfg.stdout)
		return 0
	}

	opt, perr := parseFlags(args, cfg.stderr)
	switch {
	case perr == nil:
	case errors.Is(perr, flag.ErrHelp):
		return 0
	default:
		fmt.Fprintf(cfg.stderr, "Error: %v\n", perr)
		return 2
	}
	if opt.version {
		printVersion(cfg.stdout)
		return 0
	}

	// Transport: mock, RFC with -host and -sysnr, HTTP with -http-base-url.
	// None is a clean error naming the options.
	transport := opt.transport()
	if transport == "" {
		fmt.Fprintln(cfg.stderr, noConnectionMessage)
		return 1
	}
	systemID := opt.systemID
	// The client: the -client flag, else the client an old-style ID carries
	// (DEV) so that existing command lines keep working.
	client := strings.TrimSpace(opt.client)
	if client == "" {
		client = sap.LegacyClient(systemID)
	}
	httpUser, httpPass := opt.httpUser, opt.httpPass
	if httpUser == "" {
		httpUser = opt.user
	}
	if httpPass == "" {
		httpPass = opt.pass
	}
	switch transport {
	case "mock":
		systemID = mock.SystemID // the fixtures are recorded for this one system
	case "rfc":
		if systemID == "" || opt.user == "" || opt.pass == "" {
			fmt.Fprintln(cfg.stderr, "Required parameters: -system-id, -user, -pass")
			return 1
		}
	case "http":
		if systemID == "" {
			fmt.Fprintln(cfg.stderr, "Required parameters: -system-id and a user and password (-http-user/-http-pass, or -user/-pass)")
			return 1
		}
		if httpUser == "" || httpPass == "" {
			fmt.Fprintln(cfg.stderr, "Required parameters: -system-id and a user and password (-http-user/-http-pass, or -user/-pass)")
			return 1
		}
	}

	if opt.autoDeployment {
		log.Println("Auto-deployment: ENABLED (tools already deployed to this system are registered on startup; nothing is deployed to SAP)")
	}

	// Step 1: Create SAP Manager and the connection (mock, RFC, or HTTP).
	var sapManager managers.SAPManagerInterface
	systemType := "onprem" // an RFC system is always on-prem
	var mockSess *mock.Session

	switch transport {
	case "mock":
		sess, err := mock.NewSession()
		if err != nil {
			fmt.Fprintf(cfg.stderr, "Error: %v\n", err)
			return 1
		}
		mockSess = sess
		defer sess.Close()
		sapManager = managers.NewSAPManager(sess.Conn)
		log.Println("Mock mode: answering from bundled synthetic fixtures; no SAP system is contacted")
	case "http":
		hcfg := httpconn.Config{
			Name:          systemID,
			SystemID:      systemID,
			BaseURL:       opt.httpBaseURL,
			User:          httpUser,
			Pass:          httpPass,
			AuthMethod:    opt.httpAuthMethod,
			QueryParams:   withClient(opt.httpQuery, client),
			Language:      opt.lang,
			ClientName:    "sapf-mcp-server",
			ClientVersion: version.Version,
		}
		sm, sess, _, herr := managers.CreateSAPManagerAndHTTPConnection(hcfg, classauthor.Options{Package: "$TMP"}, false)
		if herr != nil {
			fmt.Fprintf(cfg.stderr, "SAP HTTP connection failed: %v\n", herr)
			return 1
		}
		sapManager = sm
		defer sess.Close()
		if st, serr := sess.SystemType(); serr == nil {
			systemType = st
			httpSystemType = st
		}
	default: // rfc
		connConfig := &sap.ConnectionConfig{
			Host:         opt.host,
			SystemNumber: opt.sysnr,
			SystemID:     systemID,
			Client:       client,
			Username:     opt.user,
			Password:     opt.pass,
			Language:     opt.lang,
			SAPRouter:    opt.saprouter,
		}
		sm, conn, _, err := managers.CreateSAPManagerAndConnection(connConfig, false)
		if err != nil {
			if errors.Is(err, sap.ErrRFCNotBuilt) {
				fmt.Fprintf(cfg.stderr, "Error: %v\n", sap.ErrRFCNotBuilt)
			} else {
				fmt.Fprintf(cfg.stderr, "Failed to connect to SAP: %v\n", err)
			}
			return 1
		}
		sapManager = sm
		defer conn.Close()
	}

	// Step 2: Create Template Manager
	templateManager := managers.NewTemplateManager(nil) // Use default validation config

	// Step 3: Create Runtime Manager with SAP Manager
	runtimeManager := managers.NewRuntimeManager(templateManager, "", sapManager)

	// Step 4: Create MCP Manager with all dependencies
	mcpConfig := &managers.MCPConfig{
		SystemID:            systemID,
		DefaultSystem:       systemID,
		MaxConcurrency:      5,
		RequestTimeout:      30,
		CacheResults:        true,
		CacheTTL:            15,
		Debug:               false,
		AutoRegister:        true,
		HealthCheckInterval: 60,
	}
	// A server sees the tools of its own kind: program tools over RFC, class
	// tools over HTTP. filterToolsByKind is the one switch for that.
	mcpConfig.SystemType = systemType
	if filterToolsByKind {
		mcpConfig.ToolKind = toolKindFor(transport)
	}
	mcpManager := managers.NewMCPManager(runtimeManager, sapManager, mcpConfig)

	// Validate infrastructure components using SAP Manager (calls out over
	// the RFC connection to check kernel/method availability).
	if err := sapManager.ValidateInfrastructure(false); err != nil {
		if sapManager.IsInfrastructureError(err) {
			log.Printf("Infrastructure validation failed:\n%s", sapManager.GetInfrastructureGuidance(err))
			fmt.Fprintf(cfg.stderr, "Infrastructure validation failed: %v\n", err)
			return 1
		}
		// For other errors, just log them as warnings but continue
		log.Printf("Warning: Infrastructure validation failed: %v", err)
	}

	// Create MCP server
	mcpServer := server.NewMCPServer(
		"sapf-mcp-server",
		version.Version,
		server.WithToolCapabilities(true),
		server.WithResourceCapabilities(true, false), // listChanged=true, subscribe=false
		server.WithInstructions(serverInstructions),
	)
	registerDocResources(mcpServer)

	// Auto-deployment (and always in mock mode): load and register the tools
	// and resources recorded in the records folder (~/.sapfever or SAPFEVER_DIR).
	if opt.autoDeployment || mockSess != nil {
		clientType := types.ClientTypeCustomer
		if err := mcpManager.LoadAllConfigurations(clientType); err != nil {
			log.Printf("Warning: Failed to load configurations: %v", err)
		}
		if err := mcpManager.RegisterAllTools(clientType); err != nil {
			log.Printf("Warning: Failed to register tools: %v", err)
		}
		if err := mcpManager.RegisterAllResources(clientType); err != nil {
			log.Printf("Warning: Failed to register resources: %v", err)
		}
	}

	// Register built-in MCP tools
	if err := registerBuiltinCustomerMCPTools(mcpServer, mcpManager, runtimeManager, transport == "http"); err != nil {
		fmt.Fprintf(cfg.stderr, "Failed to register built-in MCP tools: %v\n", err)
		return 1
	}

	// Register dynamic tools that were loaded and registered by auto-deployment
	if err := registerDynamicToolsWithServer(mcpServer, mcpManager, systemID); err != nil {
		log.Printf("Warning: Failed to register dynamic tools with MCP server: %v", err)
	}

	// Register dynamic resources that were loaded and registered by auto-deployment
	if err := registerDynamicResources(mcpServer, mcpManager, systemID); err != nil {
		log.Printf("Warning: Failed to register dynamic resources with MCP server: %v", err)
	}

	// Handle shutdown signals
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Run server
	log.Println("Starting sapf-mcp-server (stdio)")
	stdio := server.NewStdioServer(mcpServer)
	stdio.SetErrorLogger(log.New(cfg.stderr, "", log.LstdFlags))
	if err := stdio.Listen(ctx, cfg.stdin, cfg.stdout); err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, io.EOF) {
		fmt.Fprintf(cfg.stderr, "Server error: %v\n", err)
		return 1
	}

	log.Println("Server stopped")
	return 0
}

// serverInstructions tell an MCP client where the setup documentation is.
const serverInstructions = "sapf-mcp-server runs SAP tools. If a call reports that the SAP-side backend is missing " +
	"or outdated, the install guides are available as resources: sapf://docs/install-rfc, sapf://docs/install-http-onprem " +
	"and sapf://docs/install-http-public (the same text as `sapf-cli docs show <topic> --raw`). " +
	"The exact backend sources are printed by `sapf-cli docs source <OBJECT>`."

// registerDocResources exposes the generated install topics as MCP resources.
func registerDocResources(s *server.MCPServer) {
	for _, t := range docs.Topics {
		topic := t
		uri := "sapf://docs/" + topic.Slug
		res := mcp.NewResource(uri, topic.Title,
			mcp.WithResourceDescription("Step-by-step install guide for the SAP-side backend ("+topic.Slug+")"),
			mcp.WithMIMEType("text/markdown"))
		s.AddResource(res, func(ctx context.Context, req mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
			md, err := docs.TopicMarkdown(topic.Slug)
			if err != nil {
				return nil, err
			}
			return []mcp.ResourceContents{mcp.TextResourceContents{URI: uri, MIMEType: "text/markdown", Text: md}}, nil
		})
	}
}

// withClient adds sap-client=<client> to the HTTP query parameters unless it is
// already set or there is no client.
func withClient(q map[string]string, client string) map[string]string {
	if client == "" {
		return q
	}
	if _, ok := q["sap-client"]; ok {
		return q
	}
	out := make(map[string]string, len(q)+1)
	for k, v := range q {
		out[k] = v
	}
	out["sap-client"] = client
	return out
}
