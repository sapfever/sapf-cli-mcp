// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/sapfever/sapf-cli-mcp/internal/sapfcli/internal/session"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// The store client is EXPERIMENTAL in v0.1. Its server is not part of this
// project. Everything it returns is untrusted data.

// defaultStoreURL is the store the client talks to when SAPF_API_URL is not
// set. It is contacted only when a "store" subcommand runs; nothing else in
// sapf-cli ever uses it. A distributor can change it at build time:
//
//	-ldflags "-X github.com/sapfever/sapf-cli-mcp/internal/sapfcli.defaultStoreURL=https://store.example.org"
var defaultStoreURL = "https://app.sapfever.com"

const (
	notConfiguredMsg  = "the store client has no store URL: set SAPF_API_URL to a store base URL (everything else works without a store)"
	notLoggedInMsg    = "not signed in: create an account and buy tools at https://app.sapfever.com; signing in from the command line is not available yet (a token in SAPF_STORE_TOKEN works)"
	maxDownloadBytes  = 2 << 20 // 2 MiB per item
	storeHTTPTimeout  = 15 * time.Second
	passwordLoginGate = "SAPF_STORE_ALLOW_PASSWORD_LOGIN"
)

// storeHTTPClient is the one HTTP client of the store: a timeout so an
// offline machine fails fast, and the default TLS verification (never
// disabled).
func storeHTTPClient() *http.Client {
	return &http.Client{Timeout: storeHTTPTimeout}
}

// storeGuard runs before every store command: nothing is sent anywhere unless
// the store URL is configured.
func storeGuard(cmd *cobra.Command, args []string) error {
	if u := strings.ToLower(getAPIBaseURL()); strings.HasPrefix(u, "http://") && !strings.Contains(u, "://localhost") && !strings.Contains(u, "://127.0.0.1") {
		fmt.Fprintln(os.Stderr, "Warning: the store URL uses http://: the store token is sent in clear text. Use https://.")
	}
	if cmd.Name() == "logout" { // removing the local session needs no store
		return nil
	}
	if getAPIBaseURL() == "" {
		return &cliError{msg: notConfiguredMsg}
	}
	return nil
}

// loadStoreSession returns the store session. SAPF_STORE_TOKEN (CI, headless)
// wins over the saved session. The token is only ever put in the
// Authorization header; it is never printed.
func loadStoreSession() (*session.Session, error) {
	if tok := strings.TrimSpace(os.Getenv("SAPF_STORE_TOKEN")); tok != "" {
		return &session.Session{Token: tok, ExpiresAt: time.Now().Add(24 * time.Hour), APIBaseURL: getAPIBaseURL()}, nil
	}
	sess, err := session.LoadSession()
	if err != nil {
		return nil, &cliError{msg: notLoggedInMsg}
	}
	if !sess.IsValid() {
		return nil, &cliError{msg: "store session expired: sign in again or set SAPF_STORE_TOKEN"}
	}
	return sess, nil
}

var safeItemName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,59}$`)

// checkItemName refuses a name that could leave the target folder or carry
// control characters. The name comes from the server and is not trusted.
func checkItemName(name string) error {
	if !safeItemName.MatchString(name) {
		return fmt.Errorf("refusing the item: its name %q is not a plain identifier (letters, digits, underscore)", name)
	}
	return nil
}

// limitedBody reads at most maxDownloadBytes and fails on more.
func limitedBody(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxDownloadBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxDownloadBytes {
		return nil, fmt.Errorf("refusing the response: larger than %d bytes", maxDownloadBytes)
	}
	return b, nil
}

var riskyABAP = []struct {
	label string
	re    *regexp.Regexp
}{
	{"changes database tables (INSERT/UPDATE/MODIFY/DELETE)", regexp.MustCompile(`(?im)^\s*(INSERT|UPDATE|MODIFY|DELETE)\s+(?:FROM\s+)?[a-z_/][\w/]*\s`)},
	{"commits or rolls back (COMMIT WORK / ROLLBACK WORK)", regexp.MustCompile(`(?im)^\s*(COMMIT|ROLLBACK)\s+WORK`)},
	{"calls a remote destination (CALL FUNCTION ... DESTINATION)", regexp.MustCompile(`(?is)CALL\s+FUNCTION\b[^.]*\bDESTINATION\b`)},
	{"runs another program or transaction (SUBMIT / CALL TRANSACTION)", regexp.MustCompile(`(?im)^\s*(SUBMIT|CALL\s+TRANSACTION)\b`)},
	{"writes or reads files on the application server (OPEN DATASET)", regexp.MustCompile(`(?im)^\s*OPEN\s+DATASET\b`)},
	{"generates code at run time (GENERATE SUBROUTINE POOL / INSERT REPORT)", regexp.MustCompile(`(?im)^\s*(GENERATE\s+SUBROUTINE\s+POOL|INSERT\s+REPORT)\b`)},
	{"executes operating system commands (CALL 'SYSTEM' / SXPG)", regexp.MustCompile(`(?i)CALL\s+'SYSTEM'|SXPG_`)},
	{"runs ABAP given as text (RFC_ABAP_INSTALL_AND_RUN)", regexp.MustCompile(`(?i)RFC_ABAP_INSTALL_AND_RUN`)},
}

// sourceWarnings is a heuristic list of what the downloaded source can do. It
// helps a reviewer; it is not a security scan and does not make a source safe.
func sourceWarnings(src string) []string {
	var out []string
	for _, r := range riskyABAP {
		if r.re.MatchString(src) {
			out = append(out, r.label)
		}
	}
	sort.Strings(out)
	return out
}

// confirm asks a yes/no question. yes (the --yes flag) answers for the user. A
// non-interactive session without --yes is refused, never assumed.
func confirm(prompt string, yes bool) error {
	if yes {
		return nil
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return &cliError{msg: "confirmation needed and no terminal available: re-run with --yes after reviewing"}
	}
	fmt.Printf("%s [y/N]: ", prompt)
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return nil
	}
	return &cliError{msg: "cancelled"}
}
