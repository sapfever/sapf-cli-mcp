// SPDX-License-Identifier: Apache-2.0

package managers

import (
	"strings"

	"github.com/sapfever/sapf-cli-mcp/internal/dynamic/types"
	"github.com/sapfever/sapf-cli-mcp/internal/sap"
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

// sidKey is the key a deployment entry is written under: the SID. A system ID
// of an older release ("DEV-100") is reduced to its SID.
func sidKey(systemID string) string {
	if sap.LegacyClient(systemID) != "" {
		return strings.TrimSpace(systemID)[:3]
	}
	return strings.TrimSpace(systemID)
}

// deploymentFor finds the deployment entry of a system in a record. Records of
// older releases are keyed "SID-CLIENT" (DEV-000, DEV-100 ...), often several
// per SID. Repository objects do not depend on the client, so every key that
// is the SID or the SID plus a three-digit client counts for the system. When
// several match, the newest DEPLOYED entry wins (then the newest of any
// status; on a tie the plain SID key). Nothing is rewritten.
func deploymentFor(m map[string]types.SystemDeploymentStatus, systemID string) (types.SystemDeploymentStatus, bool) {
	sid := sidKey(systemID)
	var best types.SystemDeploymentStatus
	bestKey, found := "", false
	better := func(k string, v types.SystemDeploymentStatus) bool {
		if !found {
			return true
		}
		bd, vd := best.Status == "DEPLOYED", v.Status == "DEPLOYED"
		if bd != vd {
			return vd
		}
		if !v.LastDeployment.Equal(best.LastDeployment) {
			return v.LastDeployment.After(best.LastDeployment)
		}
		if (k == sid) != (bestKey == sid) {
			return k == sid
		}
		return k < bestKey // deterministic
	}
	for k, v := range m {
		match := k == systemID || k == sid || (strings.HasPrefix(k, sid+"-") && isDigits3(k[len(sid)+1:]))
		if match && better(k, v) {
			best, bestKey, found = v, k, true
		}
	}
	return best, found
}
