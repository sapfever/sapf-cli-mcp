// SPDX-License-Identifier: Apache-2.0

package sap

import "testing"

// A system ID is an opaque name. Only an old-style ID (SID-NNN) carries a client,
// for configuration files written by older releases.
func TestLegacyClient(t *testing.T) {
	for in, want := range map[string]string{
		"B4X-100": "100", "DEV-001": "001", " abc-800 ": "800",
		"DEV": "", "MYSYSTEM": "", "sap-dev-100": "", "DEV-1": "", "DEV-1000": "", "": "", "TEST_SYS": "",
	} {
		if got := LegacyClient(in); got != want {
			t.Errorf("LegacyClient(%q) = %q, want %q", in, got, want)
		}
	}
}
