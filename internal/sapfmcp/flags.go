// SPDX-License-Identifier: Apache-2.0

package sapfmcp

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"sort"
	"strings"
)

// noConnectionMessage is neither transport is configured.
const noConnectionMessage = `Error: no SAP connection settings.
Give -host and -sysnr (RFC), or -http-base-url (HTTP).`

// options holds the parsed command line.
type options struct {
	version      bool
	host, sysnr  string
	user, pass   string
	lang         string
	saprouter    string
	systemID     string
	client       string
	mock         bool
	builtinTools bool

	httpBaseURL    string
	httpUser       string
	httpPass       string
	httpAuthMethod string
	httpQuery      map[string]string
}

// transport is "mock" with -mock, "rfc" when -host and -sysnr are given (also when HTTP settings
// are there too), "http" with -http-base-url alone, "" with neither.
func (o *options) transport() string {
	switch {
	case o.mock:
		return "mock"
	case o.host != "" && o.sysnr != "":
		return "rfc"
	case o.httpBaseURL != "":
		return "http"
	}
	return ""
}

// parseQuery turns "k=v,k2=v2" into a map.
func parseQuery(s string) (map[string]string, error) {
	out := map[string]string{}
	if strings.TrimSpace(s) == "" {
		return out, nil
	}
	for _, kv := range strings.Split(s, ",") {
		kv = strings.TrimSpace(kv)
		if kv == "" {
			continue
		}
		i := strings.Index(kv, "=")
		if i <= 0 {
			return nil, fmt.Errorf("-http-query-params: %q is not name=value (use name=value,name=value)", kv)
		}
		out[kv[:i]] = kv[i+1:]
	}
	return out, nil
}

// parseFlags parses args.
func parseFlags(args []string, out io.Writer) (*options, error) {
	o := &options{}
	fs := flag.NewFlagSet("sapf-mcp-server", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.BoolVar(&o.version, "version", false, "Show version information")
	fs.StringVar(&o.host, "host", "", "SAP application server host (RFC)")
	fs.StringVar(&o.sysnr, "sysnr", "", "SAP system number (RFC)")
	fs.StringVar(&o.user, "user", "", "SAP user")
	fs.StringVar(&o.pass, "pass", "", "SAP password")
	fs.StringVar(&o.lang, "lang", "EN", "SAP language")
	fs.StringVar(&o.saprouter, "saprouter", "", "SAProuter string")
	fs.StringVar(&o.systemID, "system-id", "", "System identifier: the SID (for example DEV)")
	fs.StringVar(&o.client, "client", "", "SAP client to log on to, for example 100 (optional; without it the system's default logon client applies)")
	fs.BoolVar(&o.mock, "mock", false, "Answer from bundled synthetic fixtures instead of a SAP system (no SAP, no SDK, no network)")
	fs.BoolVar(&o.builtinTools, "builtin-tools", false, "Also expose the built-in development tools (create/update tools and resources, manage config). Off by default: the server then only runs the tools deployed to the connected system.")
	fs.StringVar(&o.httpBaseURL, "http-base-url", "", "SAP system root for the HTTP service (use instead of -host/-sysnr)")
	fs.StringVar(&o.httpUser, "http-user", "", "HTTP user (default: -user)")
	fs.StringVar(&o.httpPass, "http-pass", "", "HTTP password (default: -pass)")
	fs.StringVar(&o.httpAuthMethod, "http-auth-method", "", "HTTP authentication method (default: basic)")
	query := fs.String("http-query-params", "", "Query parameters for every HTTP request, name=value,name=value (e.g. saml2=disabled)")

	fs.Usage = func() {
		fmt.Fprintln(out, "Usage of sapf-mcp-server:")
		var names []string
		fs.VisitAll(func(f *flag.Flag) { names = append(names, f.Name) })
		sort.Strings(names)
		for _, n := range names {
			f := fs.Lookup(n)
			def := ""
			if f.DefValue != "" && f.DefValue != "false" {
				def = fmt.Sprintf(" (default %q)", f.DefValue)
			}
			fmt.Fprintf(out, "  -%s\n    \t%s%s\n", f.Name, f.Usage, def)
		}
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fs.Usage()
			return nil, flag.ErrHelp
		}
		if strings.Contains(err.Error(), "-auto-deployment") {
			return nil, fmt.Errorf("%w\nThe server always loads the tools deployed to the connected system; remove -auto-deployment", err)
		}
		return nil, err
	}
	q, err := parseQuery(*query)
	if err != nil {
		return nil, err
	}
	o.httpQuery = q
	return o, nil
}
