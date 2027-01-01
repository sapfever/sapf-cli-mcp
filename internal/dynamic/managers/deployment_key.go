// SPDX-License-Identifier: Apache-2.0

package managers

import (
	"strings"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
)

// isDigits3 reports whether s is exactly three digits.
func isDigits3(s string) bool {
	if len(s) != 3 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// deploymentFor finds the deployment entry of a system in a record. It matches
// the ID exactly, and otherwise a record key of an older release that starts
// with the SID and a three-digit client ("DEV" for "DEV"), when that is
// unambiguous.
func deploymentFor(m map[string]types.SystemDeploymentStatus, systemID string) (types.SystemDeploymentStatus, bool) {
	if s, ok := m[systemID]; ok {
		return s, true
	}
	var found types.SystemDeploymentStatus
	n := 0
	for k, v := range m {
		if strings.HasPrefix(k, systemID+"-") && isDigits3(k[len(systemID)+1:]) {
			found, n = v, n+1
		}
	}
	return found, n == 1
}
