# The SAP-side backend

`sapf-cli` and `sapf-mcp-server` talk to a small backend that runs inside the SAP system: data types, a tool interface, and either an RFC function module (RFC transport) or an HTTP service (HTTP transport). This repository carries its source. It carries no tools: tools are downloaded from the SAPF store, or you write your own.

The documentation is built into the binary, so it matches the version you run and works offline:

| What | Command |
|---|---|
| Install over RFC (ECC, S/4HANA on-premise, Private Edition) | `sapf-cli docs show install-rfc` |
| Install over HTTP, on-premise | `sapf-cli docs show install-http-onprem` |
| Install over HTTP, S/4HANA Cloud Public Edition | `sapf-cli docs show install-http-public` |
| Plain Markdown for pipes and agents | add `--raw` |
| List of all documents and topics | `sapf-cli docs list --json` |
| The exact source of one object, for copy and paste | `sapf-cli docs source <OBJECT>` (`--list` shows the keys) |
| Install automatically (RFC and HTTP on-premise) | `sapf-cli install --help` |

The sources live in `internal/backend/` and are the same text the installer deploys. They are listed, with their SHA-256, in `scripts/gates/abap-framework-manifest.txt`; a test keeps that list, the embedded files and the documentation equal.

## Which transport for which system

| System | Transport | Install |
|---|---|---|
| ECC, S/4HANA on-premise, S/4HANA Cloud Private Edition | RFC (needs the SAP NW RFC SDK in the sapf-cli build) | `install --transport rfc`, or `install-rfc` by hand |
| The same systems | HTTP service (class tools only) | `install --transport http` plus the ICF node, or `install-http-onprem` |
| S/4HANA Cloud Public Edition | HTTP service only (there is no RFC) | by hand in ADT: `install-http-public` |

A configuration entry with `host` and `sysnr` uses RFC; with only `base_url` it uses HTTP.
