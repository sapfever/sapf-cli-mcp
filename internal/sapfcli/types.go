// SPDX-License-Identifier: Apache-2.0

package sapfcli

// CLIConfig represents the CLI configuration structure
type CLIConfig struct {
	Systems       map[string]SystemInfo `json:"systems"`
	DefaultSystem string                `json:"default_system"`
	CLI           CLISettings           `json:"cli"`
}

// SystemInfo represents SAP system connection information.
//
// RFC and HTTP settings sit flat, side by side. host+sysnr means the system is
// reached over RFC; base_url alone means HTTP (S/4HANA Cloud Public Edition
// has no RFC); both means RFC (see transport.go's selectTransport). The file
// format is unchanged: there is no edition or transport field.
type SystemInfo struct {
	Host     string `json:"host"`
	Sysnr    string `json:"sysnr"`
	SystemID string `json:"system_id"`
	// Client is the SAP client to log on to (for example "100"). When it is empty
	// no client is sent and the system's default logon client applies. Older
	// files have no client field; see clientOf.
	Client      string `json:"client,omitempty"`
	User        string `json:"user"`
	Pass        string `json:"pass"`
	Lang        string `json:"lang"`
	SAProuter   string `json:"saprouter"`
	Description string `json:"description"`

	// BaseURL is the system root, e.g. "https://sap.example.com". The
	// service path (/sap/bc/http/sap/zsapfever_mcp) is added by the client.
	BaseURL string `json:"base_url,omitempty"`

	// AuthMethod selects how HTTP requests authenticate. Only "basic" is
	// confirmed working today (Basic Auth against the same SAP user/pass
	// used for RFC). Reserved for future values (e.g. "oauth") once/if that
	// path is proven; unrecognized or empty values are treated as "basic".
	AuthMethod string `json:"auth_method,omitempty"`

	// QueryParams are appended to every HTTP request, the handshake included. Confirmed
	// concretely necessary on the research landscape:
	// {"saml2": "disabled"} was required to get a Basic Auth challenge
	// instead of a SAML redirect. Not assumed universal -- kept
	// configurable per-system rather than hardcoded. A `?saml2=disabled`
	// (or similar) suffix already embedded directly in BaseURL also works
	// (this field merges with, rather than requiring separation from,
	// anything already present in BaseURL's own query string) -- this
	// field exists for callers who'd rather keep BaseURL a clean root.
	QueryParams map[string]string `json:"query_params,omitempty"`
}

// CLISettings represents CLI-specific settings
type CLISettings struct {
	Verbose      bool   `json:"verbose"`
	OutputFormat string `json:"output_format"`
	AutoConnect  bool   `json:"auto_connect"`
	Timeout      int    `json:"timeout"`
}
