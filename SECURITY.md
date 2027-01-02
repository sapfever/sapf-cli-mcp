# Security policy

## Reporting a vulnerability

Please report privately. Do not open a public issue.

Use GitHub's **private vulnerability reporting** on this repository (Security tab, "Report a vulnerability").
If you cannot use that route, open a public issue that asks for a private contact, without any details of the problem.

You will get an acknowledgement within 5 business days. We aim to give a first assessment within 15 business days, to fix confirmed issues in the next release, and to publish an advisory after a fix is available. We ask for coordinated disclosure: please allow up to 90 days before you publish. There is no bug bounty.

Include the version (`sapf-cli version`), the build variant (`sdk` or `nosdk`), what you did, and what you expected. Never include passwords or tokens.

## Supported versions

| Version | Supported |
|---|---|
| latest 0.x release | yes |
| older | no |

## Use with care

These tools write ABAP code to SAP systems and execute code there. You are responsible for what runs.

- Try everything on a sandbox or development system first.
- Use a dedicated SAP user with only the authorisations you need.
- Never point an AI agent at a production system. An AI assistant that can call the tools can use all the rights of the configured SAP user.
- There are two levels. By default `sapf-mcp-server` only runs tools that are already deployed to the system: the assistant can do what those tools do. With `-builtin-tools` it can also create and update tools and resources, that is write ABAP that then runs in SAP: development access. Use a dedicated, minimal SAP user for the first level and turn the second on only on a sandbox or development system.
- Review the source of a tool before you create it and before you execute it.

## Security notes for users

- `~/.sapfever-cli.json` holds SAP passwords in plain text. Keep it private (file mode 0600). Do not pass passwords on a shared command line.
- `sapf-mcp-server` speaks MCP over stdio to a local client and opens no network port.
- The experimental store client contacts https://app.sapfever.com (or the URL in `SAPF_API_URL`) only when you run a `store` subcommand. Whatever a store returns is untrusted; review tool sources before you deploy them.
- Release binaries are published with checksums. Verify them.
