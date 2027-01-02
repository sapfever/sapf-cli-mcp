# Changelog

All notable changes are listed here. The project follows [Semantic Versioning](https://semver.org/).

## [0.1.0] - 2027-01-02

First release. It was extracted from a private repository; no history carried over.

### Added
- `--mock` / `-mock`: run with bundled synthetic fixtures; no SAP, no SDK, no network.
- `nosdk` build tag: builds with no cgo and no SAP NW RFC SDK (HTTP and mock mode).
- `sapf-cli docs show install-rfc|install-http-onprem|install-http-public` (`--raw`), `docs list --json`, `docs source`: install guides generated from the embedded backend sources. MCP resources `sapf://docs/<topic>`.
- `scripts/check-sdk.sh` / `make doctor`.
- `examples/claude-desktop-http.json`: an MCP client configuration for a system reached over the HTTP service.
- `sapf-mcp-server -builtin-tools`: exposes the five development tools (`sap_create_tool`, `sap_update_tool`, `sap_create_resource`, `sap_update_resource`, `sap_manage_config`). Off by default.
- A separate `client` setting (`config add-system --client`, `"client"` in the config file, `-client` on `sapf-mcp-server`). Without it no client is sent and the SAP logon default applies.
- Release archives (`nosdk`, both binaries, `SHA256SUMS`) for six targets: Linux, macOS and Windows on amd64 and arm64.

### Changed
- Module path `github.com/sapfever/sapf-cli-mcp`. Build needs `SAPNWRFC_HOME` for SDK builds.
- Licence: Apache-2.0. Licence keys, tiers, usage counting and system-ID checks are not part of this project.
- The store client is experimental and hidden; it contacts https://app.sapfever.com (override: `SAPF_API_URL`) only when a `store` subcommand runs. Typed password sign-in is disabled; `SAPF_STORE_TOKEN` is supported. Downloads are validated and need confirmation.
- The MCP server serves stdio only and is execute-only by default: it loads the tools and resources recorded as deployed to the connected system and runs them. Creating and updating tools over MCP needs the explicit `-builtin-tools` flag. There is no `sap_validate_abap` tool and no `-auto-deployment` flag; create and update report the SAP errors directly.
- Deployment records are keyed by the SID only. Records with keys like `ABC-000`, `ABC-001` are still read: every key of a SID counts for that system and the newest DEPLOYED entry wins. Legacy keys are never rewritten or deleted.
- A system ID is the SID only (for example `DEV`). Config files with old-style IDs such as `DEV-100` and no `client` still work: the three digits are used as the client.

### Known limitations
- RFC needs a source build with the SAP NW RFC SDK, which you download yourself. Release binaries are `nosdk` builds: HTTP and mock mode only.
- Signing in to the store from the command line is not available yet (`SAPF_STORE_TOKEN` works).
- Not tested against a real SAP system on Linux or Windows.
- The S/4HANA Cloud Public Edition setup is described but not verified by this repository.
- Release binaries are unsigned: macOS Gatekeeper and Windows SmartScreen warn on first run (see the README).
- `tool init` overwrites existing files of the same name.

