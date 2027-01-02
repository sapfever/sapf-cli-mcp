// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"errors"
	"strings"
	"testing"

	"github.com/sapfever/sapf-cli-mcp/internal/sap/httpconn"
	"github.com/spf13/cobra"
)

func TestSelectTransport(t *testing.T) {
	cases := []struct {
		name string
		s    SystemInfo
		want Transport
		err  bool
	}{
		{"rfc only", SystemInfo{Host: "h", Sysnr: "00"}, TransportRFC, false},
		{"http only", SystemInfo{BaseURL: "https://x"}, TransportHTTP, false},
		{"both uses rfc", SystemInfo{Host: "h", Sysnr: "00", BaseURL: "https://x"}, TransportRFC, false},
		{"host without sysnr is not rfc", SystemInfo{Host: "h", BaseURL: "https://x"}, TransportHTTP, false},
		{"neither", SystemInfo{}, "", true},
	}
	for _, c := range cases {
		got, err := selectTransport(c.s)
		if (err != nil) != c.err || got != c.want {
			t.Errorf("%s: got (%q, %v), want (%q, err=%v)", c.name, got, err, c.want, c.err)
		}
	}
}

func TestClassNameFor(t *testing.T) {
	n, err := classNameFor("my-tool_http")
	if err != nil || n != "ZCL_SF_MY_TOOL_HTTP" {
		t.Fatalf("got %q, %v", n, err)
	}
	if _, err := classNameFor(strings.Repeat("a", 24)); err == nil {
		t.Fatal("24-character tool name must be refused")
	}
	if _, err := classNameFor(strings.Repeat("a", 23)); err != nil {
		t.Fatalf("23-character tool name is allowed: %v", err)
	}
}

func refuseSetup(sys SystemInfo) func() {
	oc, ok := config, configKey
	config = &CLIConfig{Systems: map[string]SystemInfo{"S1": sys}}
	configKey = "S1"
	return func() { config, configKey = oc, ok }
}

func childOf(parent, name string) *cobra.Command {
	p := &cobra.Command{Use: parent}
	c := &cobra.Command{Use: name}
	c.Flags().String("dev-class", "$TMP", "")
	p.AddCommand(c)
	return c
}

func codeOf(t *testing.T, err error) string {
	t.Helper()
	var he *httpconn.Error
	if !errors.As(err, &he) {
		t.Fatalf("expected a typed error, got %v", err)
	}
	return he.Code
}

func TestRefuseBeforeConnect(t *testing.T) {
	defer refuseSetup(SystemInfo{BaseURL: "https://s4.example.com"})()

	// Resources run over HTTP: only the package rule applies.
	res := childOf("resource", "create")
	if err := refuseBeforeConnect(res, []string{"r1"}); err != nil {
		t.Errorf("resource create on HTTP must pass: %v", err)
	}
	_ = res.Flags().Set("dev-class", "ZPACK")
	if err := refuseBeforeConnect(res, []string{"r1"}); codeOf(t, err) != httpconn.CodePackageNotSupported ||
		!strings.Contains(err.Error(), "Resources are created in $TMP only") || !strings.Contains(err.Error(), "sapf-cli resource import r1") {
		t.Errorf("resource package: %v", err)
	}

	cmd := childOf("tool", "create")
	if err := refuseBeforeConnect(cmd, []string{"t1"}); err != nil {
		t.Errorf("$TMP must pass: %v", err)
	}
	_ = cmd.Flags().Set("dev-class", "ZPACK")
	err := refuseBeforeConnect(cmd, []string{"t1"})
	if c := codeOf(t, err); c != httpconn.CodePackageNotSupported {
		t.Errorf("package: %s", c)
	}
	if !strings.Contains(err.Error(), "--dev-class 'ZPACK'") {
		t.Errorf("message: %s", err.Error())
	}
	exec := childOf("tool", "execute")
	_ = exec.Flags().Set("dev-class", "ZPACK")
	if err := refuseBeforeConnect(exec, nil); err != nil {
		t.Errorf("execute has no package rule: %v", err)
	}
}

func TestRefuseBeforeConnectLeavesRFCAlone(t *testing.T) {
	defer refuseSetup(SystemInfo{Host: "h", Sysnr: "00", BaseURL: "https://x"})()
	cmd := childOf("resource", "create")
	if err := refuseBeforeConnect(cmd, []string{"r1"}); err != nil {
		t.Fatalf("dual system uses RFC, resources allowed: %v", err)
	}
}

func TestWrongTransportErr(t *testing.T) {
	defer refuseSetup(SystemInfo{BaseURL: "https://s4.example.com"})()
	e := wrongTransportErr("my_tool", "program", config.Systems["S1"])
	if codeOf(t, e) != httpconn.CodeToolWrongTransport {
		t.Fatal("code")
	}
	if !strings.HasPrefix(e.Error(), "tool 'my_tool' is a program (RFC) tool, and system 'S1' uses HTTP") {
		t.Errorf("text: %s", e.Error())
	}
	e = wrongTransportErr("my_tool", "class", SystemInfo{Host: "h", Sysnr: "00"})
	if !strings.HasPrefix(e.Error(), "tool 'my_tool' is a class (HTTP) tool, and system 'S1' uses RFC") {
		t.Errorf("text: %s", e.Error())
	}
}

func TestHTTPConfigFor(t *testing.T) {
	c := httpConfigFor("K", SystemInfo{BaseURL: "https://x", User: "u", Pass: "p", Lang: "EN", SystemID: "QAS", QueryParams: map[string]string{"saml2": "disabled"}})
	if c.Name != "K" || c.SystemID != "QAS" || c.ClientName != "sapf-cli" || c.QueryParams["saml2"] != "disabled" || c.Language != "EN" {
		t.Fatalf("%+v", c)
	}
	if o := httpAuthorOptions(); o.Package != "$TMP" {
		t.Fatalf("package %q", o.Package)
	}
}

func TestClassSkeleton(t *testing.T) {
	src := generateABAPClassToolSkeleton("demo", "ZCL_SF_DEMO", "d", "a", "1.0.0", "Business",
		[]map[string]interface{}{{"name": "operation", "required": true}})
	for _, want := range []string{
		"CLASS zcl_sf_demo DEFINITION", "INTERFACES zif_sapfever_tool.",
		"METHOD zif_sapfever_tool~execute.", "it_params[ name = 'operation' ]-value OPTIONAL",
		"APPEND VALUE #( name = 'RESULT'", "ENDCLASS.",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("skeleton lacks %q", want)
		}
	}
	if strings.Contains(src, "FORM ") || strings.Contains(src, "REPORT ") {
		t.Error("a class skeleton has no FORM or REPORT")
	}
}
