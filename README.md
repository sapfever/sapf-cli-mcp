# sapf-cli and sapf-mcp-server

[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

`sapf-cli` and `sapf-mcp-server` let you, or an AI assistant, run named tools inside an SAP system. A tool has typed parameters and returns a structured JSON result. `sapf-cli` is the command line. `sapf-mcp-server` offers the same tools to AI assistants through the [Model Context Protocol](https://modelcontextprotocol.io) (MCP), the open standard many assistants use to call external tools. Both are free, open-source software under the Apache License 2.0.

> SAP, SAP S/4HANA and other SAP products are trademarks or registered trademarks of SAP SE.
> This project is independent and not affiliated with or endorsed by SAP.

> **Use with care.** These tools write ABAP to SAP systems and execute code there. Read
> [Use with care](#use-with-care) before you connect to a system.

## What it does

The central idea is the **tool**: a named ABAP unit with declared parameters. It lives in the SAP system and runs there, with the rights of the SAP user you configure. You call it by name with values for its parameters. A tool can be a simple table lookup or a multi-step administration task with its own business logic, for example creating, locking and unlocking users, changing their validity or assigning roles. The complexity lives in the ABAP. `sapf-cli` and `sapf-mcp-server` expose it with typed parameters and structured results.

- **Tool lifecycle.** `tool init` writes a template and an ABAP skeleton, `tool create` deploys it, `tool update` redeploys changed source, `tool execute` runs it (`-p name=value`), `tool list` shows what is registered, and `tool import` registers a tool that was deployed by other means, such as in ADT.
- **Two transports.** Over RFC (needs the SAP NW RFC SDK, which you download yourself) tools are ABAP programs. Over an HTTP service they are ABAP classes. Your system entry decides: host and system number mean RFC, a base URL alone means HTTP. S/4HANA Cloud Public Edition is HTTP only, and there you deploy tool classes in ADT and register them with `tool import`.
- **A backend inside SAP.** Each system needs a backend framework (data types, a tool interface, an entry point). Its source is in this repository and `sapf-cli install` can deploy it on RFC and on-premise HTTP systems. It contains no tools.
- **Local registry and output.** The tools you know about are recorded as JSON files in `~/.sapfever/`, and `tool list` reads them. Results print as tables, source text or JSON, and large results are split into pages on the SAP side and reassembled for you.
- **Mock mode.** `--mock` answers from bundled, clearly fake demo tools, with no SAP system, SDK or network.
- **The MCP server.** `sapf-mcp-server` speaks MCP over stdio to a local client and opens no network port. By default the server can only run the tools deployed to the connected system; the five development tools (create and update tools and resources, manage config) are exposed only with `-builtin-tools` (recorded in `~/.sapfever/`); each of those appears to the assistant as an MCP tool with a `sap_` prefix and its declared parameters. The five built-in tools are (`sap_create_tool`, `sap_update_tool`, `sap_create_resource`, `sap_update_resource`, `sap_manage_config`) and serves the install guides as resources (`sapf://docs/...`).

```mermaid
flowchart LR
    A["AI assistant<br/>(MCP client)"] -->|"MCP over stdio"| S["sapf-mcp-server"]
    H["You<br/>(terminal)"] --> C["sapf-cli"]
    S --> T{{"RFC or HTTP"}}
    C --> T
    T --> SAP["SAP system<br/>tool + backend framework"]
    S -.->|"--mock"| M["bundled demo fixtures"]
    C -.->|"--mock"| M
```

## Why this matters now

AI assistants are good at reading, summarising and drafting, but an SAP system is not something to hand to one with a general-purpose login. A tool gives the assistant a defined operation with declared parameters, and the work runs inside SAP, so the normal SAP authorisation model applies to what the configured user can read or change. You can call the same tool from the terminal to check what the assistant got.

Three illustrations. They show how tools could be used and are not shipped with this project:

- **Open items.** `my_open_items_tool` takes a customer number and returns the open items. An assistant can answer "what is open for customer 1000?" by calling it.
- **Table fields.** `my_inspect_tool` takes a table name and returns its fields, so an assistant helping with a report looks up the real field names instead of guessing.
- **User administration.** `my_user_admin_tool` takes an operation (create, lock, unlock, change validity, assign roles) and a user name, and carries out the steps in SAP.

The more powerful a tool is, the more it needs care: use a dedicated SAP user with only the authorisations the tool needs, review the source before you create or run it, and try it on a sandbox first.

By default `sapf-mcp-server` can only run tools that are already deployed to the system. With `-builtin-tools` it also lets an assistant create and update tools, which means writing ABAP that then runs in SAP; treat such an assistant as having development access, with the rights of the SAP user you configure. Read [Use with care](#use-with-care) before you connect to a system.

What the MCP server exposes:

| Server arguments | Tools the assistant sees |
|---|---|
| default | the tools deployed to the connected system (for the SID you pass with `-system-id`) |
| with `-builtin-tools` | those, plus `sap_create_tool`, `sap_update_tool`, `sap_create_resource`, `sap_update_resource`, `sap_manage_config` |

## What it is not

- It is not an SAP product and has no connection to SAP SE.
- It does not replace SAP authorisations, review or change control. It runs inside them.
- It is not an autonomous developer: by default the MCP server only runs deployed tools, and it writes ABAP only when you start it with `-builtin-tools`.
- It is not an agent framework. It offers tools; the assistant or the person decides when to call them.
- It is not a hosted service. You run it yourself. Remote and team use comes with the separate, commercial SAPF-Dashboard; this repository is a local, single-user tool.
- It does not contain a catalogue of tools. The repository holds the framework only, and you write your own tools. An experimental store client exists but does nothing until you point it at a store of your choice.

## Quickstart in 2 minutes (no SAP system, no SDK)

Mock mode answers from bundled **synthetic** fixtures. It needs no SAP system,
no SAP NW RFC SDK, no account and no network, and it reads and writes nothing in
your home folder.

You need [Go](https://go.dev/dl/) 1.26 or newer.

```bash
# test
git clone https://github.com/sapfever/sapf-cli-mcp.git
cd sapf-cli-mcp
make build-nosdk
./build/sapf-cli version
```

```bash
# test
./build/sapf-cli --mock tool list
./build/sapf-cli --mock tool execute demo_query_table -p table=DEMO_CLIENTS
./build/sapf-cli --mock tool execute demo_inspect_object -p kind=table -p name=DEMO_ITEMS_LITE
```

The mock knows six clearly fake demo tools: `demo_list_objects`, `demo_inspect_object`,
`demo_read_source`, `demo_query_table`, `demo_lookup` and `demo_deploy`. The
fixtures only cover the examples in `internal/mock/fixtures/`. A known tool
called with parameters the fixtures do not cover fails with `no fixture for ...`;
it never returns an empty result that looks real. A tool name the mock does not
know fails with `runtime configuration not found`. `demo_deploy` is always
refused in mock mode (`mock: nothing was written`).

### Use the mock from an AI assistant

Add `sapf-mcp-server` to your MCP client, for example in the Claude Desktop config
([examples/claude-desktop-mock.json](examples/claude-desktop-mock.json)):

```json
{
  "mcpServers": {
    "sapf-mock": {
      "command": "/absolute/path/to/sapf-cli-mcp/build/sapf-mcp-server",
      "args": ["-mock"]
    }
  }
}
```

In mock mode the demo tools are always registered, so they appear with a `sap_`
prefix, for example `sap_demo_query_table`. The mock server offers only those six;
`-mock -builtin-tools` adds the five development tools. (Against a real system the server
exposes every tool recorded as deployed to the connected system; add `-builtin-tools` for the development tools.)

## Which download do I need?

When a release is available, its archives are `nosdk` builds, named
`sapf-cli-mcp_<version>_<os>_<arch>_nosdk.tar.gz` (`.zip` on Windows) for Linux and macOS
(amd64, arm64) and Windows (amd64, arm64). Each holds both binaries (`sapf-cli`,
`sapf-mcp-server`) and is listed in `SHA256SUMS`.

| Option | Mock mode | HTTP transport | RFC | Pick this if |
|---|---|---|---|---|
| Release download (`nosdk`) | yes | yes (on-premise, SAP S/4HANA Cloud Private Edition, and SAP S/4HANA Cloud Public Edition (part of SAP Cloud ERP) where the HTTP backend is installed) | no: `RFC support not built; use HTTP or mock mode` | you want to try the mock, or your system offers the HTTP service |
| Source build with the SDK | yes | yes | yes | a classic ECC system is reached over RFC |

With a release download, the MCP server reaches a system over HTTP: see [examples/claude-desktop-http.json](examples/claude-desktop-http.json).

For the source build, install the SAP NW RFC SDK and point `SAPNWRFC_HOME` at it
([docs/install-sdk.md](docs/install-sdk.md)), run `make doctor` to check it, then `make build`.

First run of a downloaded binary (they are unsigned):
- Verify it. macOS: `grep " <archive>$" SHA256SUMS | shasum -a 256 -c -`. Linux:
  `grep " <archive>$" SHA256SUMS | sha256sum -c -`. Windows (PowerShell):
  `Get-FileHash <archive> -Algorithm SHA256`, and compare it with the line in `SHA256SUMS`.
- macOS Gatekeeper blocks it: run `xattr -d com.apple.quarantine <file>`, or right-click the file and choose Open.
- Windows SmartScreen warns: choose More info, then Run anyway.

## Against a real SAP system (about 10 minutes)

Two things are needed that are not in the binary.

1. **The SAP NW RFC SDK**, only for the RFC transport. SAP owns it; you download it
   yourself with an S-user. See [docs/install-sdk.md](docs/install-sdk.md).
   Without it you still get the HTTP transport and mock mode from a `nosdk` build.
2. **The SAP-side backend** (data types, a tool interface, and an RFC function module
   or an HTTP service). Its source is in this repository and built into the binary.
   Install it with `sapf-cli install` (RFC and HTTP on-premise), or by hand with the
   guides `sapf-cli docs show install-rfc`, `install-http-onprem` or
   `install-http-public`. See [docs/backend.md](docs/backend.md).

```bash
export SAPNWRFC_HOME=/path/to/nwrfcsdk     # folder that contains include/sapnwrfc.h
make doctor                                # checks the SDK and tells you what to fix
make build

# Install the SAP-side backend. `install` takes the password only as a flag, so read
# it without echo: it stays out of your shell history and out of the README example.
read -rs SAPPW
./build/sapf-cli install --transport rfc --url https://sap.example.com:44300 \
    --user MYUSER --password "$SAPPW" --package '$TMP'
unset SAPPW

# Add the system. Run it without flags: it asks for each value and does not echo the password.
./build/sapf-cli config add-system
./build/sapf-cli system-info
./build/sapf-cli tool list
```

Why not `--pass` on the command line: command-line arguments can be read from the process
list and stay in shell history. Neither command reads the password from an environment
variable.

This repository ships no tools: you write your own with `sapf-cli tool init` and
`tool create` (or deploy a class in ADT and register it with `tool import`). An
experimental store client exists: sign up and buy tools on the website
https://app.sapfever.com; `sapf-cli store download` is for purchased tools once signing in from
the command line is available (it is not yet). See "Network access and privacy".

A system ID is the SID only (for example `DEV`, `QAS`, `PRD`). The SAP client is a separate
setting: `--client 100` on `config add-system`, `"client"` in the config file, `-client 100`
on `sapf-mcp-server`. Without a client, none is sent and the system's default logon client
applies. (Config files from older releases with IDs like `DEV-100` and no `client` setting
still work: the three digits are used as the client.)

The configuration is stored in `~/.sapfever-cli.json` (override with `--config`). It
contains your SAP password in plain text; the file is created readable by you only, so
keep it that way. Tool and resource
records live in `~/.sapfever/` (or `SAPFEVER_DIR`). A complete example is in
[examples/sapfever-cli.example.json](examples/sapfever-cli.example.json).

Run the MCP server against your system over RFC (needs the SDK build;
[examples/claude-desktop-rfc.json](examples/claude-desktop-rfc.json)):

```json
{
  "mcpServers": {
    "sapf": {
      "command": "/absolute/path/to/sapf-cli-mcp/build/sapf-mcp-server",
      "args": ["-host", "sap.example.com", "-sysnr", "00", "-system-id", "DEV", "-client", "100",
               "-user", "MYUSER", "-pass", "MYPASSWORD"]
    }
  }
}
```

Over the HTTP service (on-premise, Private Edition, or Public Edition where the backend is
installed) use `-http-base-url` instead of `-host` and `-sysnr`. This works with the release
downloads, which have no SDK
([examples/claude-desktop-http.json](examples/claude-desktop-http.json)):

```json
{
  "mcpServers": {
    "sapf-http": {
      "command": "/absolute/path/to/sapf-cli-mcp/build/sapf-mcp-server",
      "args": ["-http-base-url", "https://sap-dev.example.com", "-system-id", "DEV", "-client", "100",
               "-user", "MYUSER", "-pass", "MYPASSWORD"]
    }
  }
}
```

To let an assistant also create and update tools, add `-builtin-tools` to the arguments
(an explicit decision in your client configuration; leave it out to stay execute-only):

```json
"args": ["-http-base-url", "https://sap-dev.example.com", "-system-id", "DEV", "-client", "100",
         "-user", "MYUSER", "-pass", "MYPASSWORD", "-builtin-tools"]
```

The server reads the SAP password only from its `-pass` flag, so it sits in your MCP
client's configuration file: keep that file private and use a dedicated SAP user. The
tools you create or import with `sapf-cli` for this system appear in the server
automatically when it starts: it loads every tool recorded as deployed to the connected
system. It runs only those unless you add `-builtin-tools`.

### Which SAP systems

| System | Transport | Notes |
|---|---|---|
| ECC, S/4HANA on-premise, SAP S/4HANA Cloud Private Edition (marketed as SAP Cloud ERP Private) | RFC (SDK build) or HTTP service | `sapf-cli install` installs the backend. HTTP runs class tools only. |
| SAP S/4HANA Cloud Public Edition (part of SAP Cloud ERP) | HTTP service only (no RFC exists there) | The backend is installed by hand in ADT (`docs show install-http-public`). sapf-cli connects with a communication user and runs tools; it does not write classes there (`tool create` is refused), tool classes are deployed in ADT and registered with `tool import`. |

## What is in this repository

| Path | What |
|---|---|
| `cmd/sapf-cli`, `cmd/sapf-mcp-server` | the two binaries (thin `main`s) |
| `internal/sapfcli`, `internal/sapfmcp` | the implementation of the two commands |
| `internal/mock` | the mock mode and its synthetic fixtures |
| `internal/sap` | the SAP connection; the only package that touches the SDK |
| `internal/backend` | the SAP-side framework sources (ABAP/DDIC), embedded; no tools |
| `internal/installer` | `sapf-cli install` |

No tools (ABAP programs, classes or tool templates) are shipped here. The only ABAP is the backend framework in `internal/backend`.

### Builds

| Build | Command | Needs | Transports |
|---|---|---|---|
| `nosdk` | `make build-nosdk` | Go only (no cgo) | HTTP, mock |
| SDK | `make build` | Go, a C compiler, the SAP NW RFC SDK | RFC, HTTP, mock |

Release binaries are `nosdk` builds. SDK-linked binaries are not published
because SAP's terms for redistributing binaries built against the SDK are not
settled. The SDK is never included; the Apache-2.0 licence of this repository does
not apply to it.

## Use with care

These tools write ABAP code to SAP systems and execute code there. You are responsible for what runs.

- Try everything on a sandbox or development system first.
- Use a dedicated SAP user with only the authorisations you need.
- Never point an AI agent at a production system.
- Creating and updating tools over MCP needs the explicit `-builtin-tools` flag in your client configuration. Leave it off unless you want an assistant to write ABAP; the server then only runs deployed tools.
- Review the source of a tool before you create it and before you execute it.

## Network access and privacy

Every command except the experimental store client works offline. There is no
telemetry and no update check. By default sapf-cli contacts https://app.sapfever.com
**only** when you run a `sapf-cli store ...` subcommand (hidden from `--help`,
**experimental**); no other command, and no background task, ever contacts it. Mock mode
and all SAP commands never do. To use another store set `SAPF_API_URL`; to avoid the
site, do not use `store`. Accounts are created and tools are bought on the website;
signing in from the command line is not available yet. Whatever a store returns is
untrusted: review it before you deploy it. The MCP server runs locally over stdio and, by default, can only run deployed tools.

## Status and support

- Version `v0.1.0`. This is a pre-1.0 release; commands and flags may still change. See the known limitations in [CHANGELOG.md](CHANGELOG.md).
- What the owner told us: the owner built with and without the SAP NW RFC SDK on macOS
  arm64 and ran one tool against a real SAP system. CI runs the `nosdk` tests on Linux,
  macOS and Windows. Nothing more is claimed about platforms or SAP releases.
- The setup and limits for Public Edition are described in
  `docs show install-http-public`. This repository does not verify them.

## Contributing, security, conduct

- [CONTRIBUTING.md](CONTRIBUTING.md): build, test, add a fixture, sign off commits (DCO)
- [SECURITY.md](SECURITY.md): report vulnerabilities privately
- [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)
- [TRADEMARKS.md](TRADEMARKS.md), [NOTICE](NOTICE), [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES)

## Licence

Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
