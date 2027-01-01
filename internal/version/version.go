// SPDX-License-Identifier: Apache-2.0

// Package version holds the build identity, set with -ldflags -X.
package version

import "github.com/sapfever/sapf-cli-mcp/internal/sap"

// Set at build time:
//
//	-X github.com/sapfever/sapf-cli-mcp/internal/version.Version=v0.1.0
var (
	Version   = "v0.1.0-dev"
	Commit    = "unknown"
	BuildTime = "unknown"
)

// SDKStatus says whether this binary can use the SAP NW RFC SDK.
func SDKStatus() string {
	if sap.SDKBuilt() {
		return "SAP NW RFC SDK linked (RFC transport available)"
	}
	return "nosdk build (no SAP NW RFC SDK; HTTP and mock mode only)"
}

// BuildTags describes the build variant in one word.
func BuildTags() string {
	if sap.SDKBuilt() {
		return "sdk"
	}
	return "nosdk"
}
