// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"strings"
	"testing"
)

// examples/sapfever-cli.example.json is a real, loadable configuration with
// one RFC and one HTTP entry.
func TestExampleConfigLoads(t *testing.T) {
	code, out, errOut := runCLI(t, "--config", "../../examples/sapfever-cli.example.json", "config", "list-systems")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	for _, want := range []string{"RFC-DEV", "HTTP-DEV"} {
		if !strings.Contains(out, want) {
			t.Errorf("list-systems lacks %s:\n%s", want, out)
		}
	}
	if strings.Contains(out, "CHANGE-ME") {
		t.Errorf("list-systems printed a password:\n%s", out)
	}
}

func TestExampleTransports(t *testing.T) {
	if tr, err := selectTransport(SystemInfo{Host: "h", Sysnr: "00"}); err != nil || tr != TransportRFC {
		t.Errorf("rfc entry: %v %v", tr, err)
	}
	if tr, err := selectTransport(SystemInfo{BaseURL: "https://x"}); err != nil || tr != TransportHTTP {
		t.Errorf("http entry: %v %v", tr, err)
	}
}
