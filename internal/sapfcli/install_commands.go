// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/sapfever/sapf-cli-mcp/internal/version"

	"github.com/sapfever/sapf-cli-mcp/internal/adt"
	"github.com/sapfever/sapf-cli-mcp/internal/installer"
	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
	"github.com/spf13/cobra"
)

var (
	installTransport  string
	installURL        string
	installUser       string
	installPassword   string
	installPackage    string
	installForce      bool
	installQueryParam []string
)

// installCmd implements `sapf-cli install` -- deploys the SAPfever MCP
// backend entry point (RFC function module chain, or the HTTP service) to a
// target SAP system via raw ADT REST object authoring.
//
// Deliberately takes connection info directly as flags (--url/--user/
// --password), not via a ~/.sapfever-cli.json system entry -- install is a
// one-shot bootstrapping command that stands up the very entry point every
// OTHER command's config-file-based connection later depends on, so it
// must not itself require a pre-existing config entry for the target
// system.
var installCmd = &cobra.Command{
	Use:   "install",
	Short: "Deploy the SAPfever MCP backend (RFC or HTTP) to a target SAP system",
	Long: `install deploys ONLY the backend entry point itself to the target SAP
system -- it never deploys tools from the catalogue (use "sapf-cli tool create"
for that, unchanged).

Connection info is passed directly on the command line, not read from
~/.sapfever-cli.json -- install is a one-shot bootstrap that stands up the
entry point other commands' config-based connections later depend on.

Example:
  sapf-cli install --transport http \
    --url https://sap.example.com --user MYUSER --password '***' \
    --package '$TMP' --query-param saml2=disabled --query-param sap-client=000

  --transport rfc: the RFC chain (DDIC structures, table types, table, the
    utility class, the function group and module).
  --transport http: the HTTP service (the tool DDIC objects, the tool
    interface, the runner class and the ICF handler class). Additive: nothing of
    the RFC chain is changed. The ICF node is created by hand (the steps are
    printed); the command then proves the service with a handshake. Exit code 0:
    complete (the last line is "Handshake OK: ..."). Exit code 3: objects
    installed, the ICF node needs the manual step (the last line is
    "RESULT: MANUAL_STEP_REQUIRED sicf").

S/4HANA Cloud Public Edition hosts (*.s4hana.cloud.sap) are refused.

An object that already exists is compared with the source this release
deploys: identical means "already up to date"; different means it is updated
in place (lock, write, unlock, activate). An existing object is never deleted
on this path. If an activation fails, the previous source is written back and
the install stops.

--force is for repair only . It deletes every recipe object for
the selected transport, in reverse dependency order, and builds them again
from scratch (objects shared with the other transport are kept). Until the
rebuild finishes, every RFC call (--transport rfc) or HTTP call (--transport
http) to that system fails, and the objects are cross-client: every client of
the system is affected, not only the one in the URL. A warning is printed on
stderr before anything is deleted; there is no prompt, so
the command can run unattended. Without --force, changed objects are updated in
place and nothing is deleted.

Step-by-step guides for a manual install, and the exact sources:
  sapf-cli docs show install-rfc | install-http-onprem | install-http-public
  sapf-cli docs source --list`,
	RunE: runInstall,
}

func addInstallCommands() {
	installCmd.Flags().StringVar(&installTransport, "transport", "", "transport to install: rfc or http (required)")
	installCmd.Flags().StringVar(&installURL, "url", "", "SAP system ADT REST base URL, e.g. https://host.example.com (required)")
	installCmd.Flags().StringVar(&installUser, "user", "", "SAP username (required)")
	installCmd.Flags().StringVar(&installPassword, "password", "", "SAP password (required)")
	installCmd.Flags().StringVar(&installPackage, "package", "$TMP", "target SAP package")
	installCmd.Flags().StringArrayVar(&installQueryParam, "query-param", nil, "extra query parameter sent on every ADT request, k=v (repeatable), e.g. --query-param saml2=disabled --query-param sap-client=000")
	installCmd.Flags().BoolVar(&installForce, "force", false, "repair only: delete and rebuild every recipe object; calls to the system fail until the rebuild finishes (all clients)")
	rootCmd.AddCommand(installCmd)
}

// parseQueryParams turns repeated k=v flag values into a map. A later
// duplicate key overrides an earlier one.
func parseQueryParams(kvs []string) (map[string]string, error) {
	if len(kvs) == 0 {
		return nil, nil
	}
	m := make(map[string]string, len(kvs))
	for _, kv := range kvs {
		k, v, ok := strings.Cut(kv, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			return nil, fmt.Errorf("--query-param %q must be in k=v form", kv)
		}
		m[k] = v
	}
	return m, nil
}

// Texts of .
const (
	installPublicRefused = `S/4HANA Cloud Public Edition cannot be installed with this command.
Install the backend by hand in ADT (docs/backend.md, "Manual install on S/4HANA Cloud Public Edition", lists the steps); sapf-cli then uses the HTTP transport.`
)

// forceWarning is printed on stderr before --force deletes anything (--force is a full
// delete-and-rebuild for repair only, with a clear warning).
func forceWarning(transport, url string) string {
	if transport == "http" {
		return fmt.Sprintf("Warning: --force deletes the SAPFEVER HTTP backend classes on %s (runner and handler) and builds them again.\n"+
			"Until the rebuild finishes, every HTTP call to the SAPFEVER service on this system fails (sapf-cli, sapf-mcp-server and every other client).\n"+
			"The classes and the ICF node are cross-client: every client of the system is affected, not only the one in the URL.\n"+
			"Use --force only to repair a broken install. Without it, changed objects are updated in place and nothing is deleted.", url)
	}
	return fmt.Sprintf("Warning: --force deletes the SAPFEVER RFC objects on %s, the function module ZBAPI_SAPFEVER_MCP_RFC included, and builds them again.\n"+
		"Until the rebuild finishes, every RFC call to this system through ZBAPI_SAPFEVER_MCP_RFC fails (sapf-cli, sapf-mcp-server and every other client).\n"+
		"The function module is cross-client: every client of the system is affected, not only the one in the URL.\n"+
		"Use --force only to repair a broken install. Without it, changed objects are updated in place and nothing is deleted.", url)
}

// installHTTPWarning is pinned in a warning on stderr,
// not a refusal.
const installHTTPWarning = "Warning: the URL uses http://. Basic credentials travel in clear text, and the ICF node (Security Requirement: SSL) will reject the call. Use https://."

// insecureURLWarning is the http:// warning of an HTTP install, or "".
func insecureURLWarning(transport, url string) string {
	if transport == "http" && strings.HasPrefix(strings.ToLower(strings.TrimSpace(url)), "http://") {
		return installHTTPWarning
	}
	return ""
}

func runInstall(cmd *cobra.Command, args []string) error {
	if mockMode {
		return &cliError{msg: "install deploys to a real SAP system and cannot run with --mock; nothing was contacted"}
	}
	if installTransport != "rfc" && installTransport != "http" {
		return fmt.Errorf("--transport must be \"rfc\" or \"http\" (got %q)", installTransport)
	}
	if installURL == "" || installUser == "" || installPassword == "" {
		return fmt.Errorf("--url, --user, and --password are all required")
	}
	if httpconn.IsPublicHost(installURL) {
		return &cliError{msg: installPublicRefused}
	}

	queryParams, err := parseQueryParams(installQueryParam)
	if err != nil {
		return err
	}
	if w := insecureURLWarning(installTransport, installURL); w != "" {
		fmt.Fprintln(os.Stderr, w)
	}
	client, err := adt.NewClient(adt.Config{
		BaseURL:     installURL,
		User:        installUser,
		Pass:        installPassword,
		QueryParams: queryParams,
	})
	if err != nil {
		return err
	}
	// install is verbose by nature (per spec) -- always log every ADT REST
	// call, not just under --verbose/-v.
	client.Log = func(format string, args ...interface{}) {
		fmt.Printf(format+"\n", args...)
	}

	fmt.Printf("install: target %s, transport=%s, package=%s\n", installURL, installTransport, installPackage)

	fmt.Println("install: checking ADT REST discovery ...")
	if err := client.CheckDiscovery(); err != nil {
		return fmt.Errorf("ADT discovery check failed -- install cannot proceed: %w", err)
	}
	fmt.Println("install: ADT REST discovery OK.")

	log := func(format string, args ...interface{}) {
		fmt.Printf(format+"\n", args...)
	}

	if installForce {
		fmt.Fprintln(os.Stderr, forceWarning(installTransport, installURL))
	}

	var results []installer.ObjectStatus
	if installTransport == "http" {
		results, err = installer.InstallHTTP(client, installPackage, installForce, log)
	} else {
		results, err = installer.InstallRFC(client, installPackage, installForce, log)
	}
	for _, r := range results {
		fmt.Printf("  [%s] %s -- %s\n", r.Kind, r.Name, r.Action)
	}
	if err != nil {
		if stopErr, ok := err.(*installer.StopExistingError); ok {
			return fmt.Errorf("install stopped: %w", stopErr)
		}
		return fmt.Errorf("install failed: %w", err)
	}

	if installTransport == "http" {
		return proveHTTPInstall(queryParams)
	}
	fmt.Println("install: note -- no RFC (host/sysnr) credentials were supplied to this command, so the post-install RFC smoke test (VALIDATE_SAP_DEPLOYMENT) was not run. Each object's own activation was already independently verified via a follow-up GET. To smoke-test over RFC separately, add this system to ~/.sapfever-cli.json and run: sapf-cli tool execute my_inspect -p objectType=FUNC -p objectName=ZBAPI_SAPFEVER_MCP_RFC --system <key>")
	fmt.Printf("\ninstall: SUCCESS -- all %s objects created and activated.\n", strings.ToUpper(installTransport))
	return nil
}

// proveHTTPInstall makes the HTTP install's only claim of success: a real
// handshake. A missing ICF node is exit code 3 with the manual steps on
// stderr; anything else the handshake reports is an ordinary failure.
func proveHTTPInstall(queryParams map[string]string) error {
	conn, err := httpconn.New(httpconn.Config{
		Name:          installURL,
		BaseURL:       installURL,
		User:          installUser,
		Pass:          installPassword,
		QueryParams:   queryParams,
		ClientName:    "sapf-cli",
		ClientVersion: version.Version,
	})
	if err != nil {
		return err
	}
	defer conn.Close()
	hs, err := conn.Handshake()
	if err != nil {
		var he *httpconn.Error
		if errors.As(err, &he) && he.Code == httpconn.CodeServiceNotFound {
			fmt.Fprintln(os.Stderr, "\n"+installer.SICFSteps)
			fmt.Println("install: objects installed; the ICF node ZSAPFEVER_MCP does not answer yet.")
			fmt.Println("RESULT: MANUAL_STEP_REQUIRED sicf")
			return &cliError{code: 3}
		}
		return fmt.Errorf("install: objects installed, but the handshake failed: %w", err)
	}
	fmt.Printf("Handshake OK: %s client %s (%s, protocol %d)\n", hs.SID, hs.Client, hs.SystemType, hs.ProtocolVersion)
	return nil
}
