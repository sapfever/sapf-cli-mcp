// SPDX-License-Identifier: Apache-2.0

package sapfmcp

import (
	"bytes"
	"errors"
	"flag"
	"strings"
	"testing"
)

func TestHelpListsTransportFlags(t *testing.T) {
	var out bytes.Buffer
	_, err := parseFlags([]string{"-h"}, &out)
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("got %v", err)
	}
	help := out.String()
	for _, f := range []string{"-http-base-url", "-http-user", "-http-pass", "-http-auth-method", "-http-query-params", "-host", "-sysnr"} {
		if !strings.Contains(help, f+"\n") {
			t.Errorf("help lacks %s", f)
		}
	}
	for _, f := range []string{"-mock"} {
		if !strings.Contains(help, f+"\n") {
			t.Errorf("help lacks %s", f)
		}
	}
	if strings.Contains(strings.ToLower(help), "license") {
		t.Errorf("help mentions a license:\n%s", help)
	}
}

func TestTransportSelection(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"-host", "h", "-sysnr", "00"}, "rfc"},
		{[]string{"-http-base-url", "https://x"}, "http"},
		{[]string{"-host", "h", "-sysnr", "00", "-http-base-url", "https://x"}, "rfc"},
		{[]string{"-host", "h", "-http-base-url", "https://x"}, "http"},
		{[]string{"-user", "u"}, ""},
		{nil, ""},
	}
	for _, c := range cases {
		o, err := parseFlags(c.args, &bytes.Buffer{})
		if err != nil {
			t.Fatal(err)
		}
		if got := o.transport(); got != c.want {
			t.Errorf("%v: got %q want %q", c.args, got, c.want)
		}
	}
	if !strings.Contains(noConnectionMessage, "-host and -sysnr") || !strings.Contains(noConnectionMessage, "-http-base-url") {
		t.Error("the no-connection message must name both options")
	}
}

func TestHTTPQueryParams(t *testing.T) {
	o, err := parseFlags([]string{"-http-query-params", "saml2=disabled, sap-client=801"}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if o.httpQuery["saml2"] != "disabled" || o.httpQuery["sap-client"] != "801" || len(o.httpQuery) != 2 {
		t.Errorf("%v", o.httpQuery)
	}
	if _, err := parseFlags([]string{"-http-query-params", "oops"}, &bytes.Buffer{}); err == nil {
		t.Error("a pair without = must be refused")
	}
}

func TestToolKindFor(t *testing.T) {
	if toolKindFor("http") != "class" {
		t.Error("an HTTP server hides program tools")
	}
	if toolKindFor("rfc") != "" {
		t.Error("an RFC server lists programs and classes")
	}
}
