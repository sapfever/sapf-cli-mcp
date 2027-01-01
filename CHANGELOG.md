# Changelog

All notable changes are listed here. The project follows [Semantic Versioning](https://semver.org/).

## [0.1.0-dev] - unreleased

First community release candidate, extracted from a private repository (no history carried over).

### Added
- `--mock` / `-mock`: run with bundled synthetic fixtures; no SAP, no SDK, no network.
- `nosdk` build tag: builds with no cgo and no SAP NW RFC SDK (HTTP and mock mode).
- `sapf-cli docs show install-rfc|install-http-onprem|install-http-public` (`--raw`), `docs list --json`, `docs source`: install guides generated from the embedded backend sources. MCP resources `sapf://docs/<topic>`.
- `scripts/check-sdk.sh` / `make doctor`.

### Changed
- Module path `github.com/sapfever/sapf-cli-mcp`. Build needs `SAPNWRFC_HOME` for SDK builds.
- Licence: Apache-2.0. Licence keys, tiers, usage counting and system-ID checks are not part of this project.
- The store client is experimental and hidden; it contacts https://app.sapfever.com (override: `SAPF_API_URL`) only when a `store` subcommand runs. Typed password sign-in is disabled; `SAPF_STORE_TOKEN` is supported. Downloads are validated and need confirmation.
- The MCP server serves stdio only.

