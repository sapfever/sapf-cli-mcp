# Release gates

Run everything: `scripts/gates/run-all.sh` (exit 0 = all ran and passed; 1 = a gate failed; 3 = nothing failed but a tool/input was missing, which is NOT a pass).
Gates never print a matched value, only `GATE  TYPE  path:line` (history findings: `commit:path:line`).

| Script | Checks |
|---|---|
| `gate-secrets.sh` | custom regex set (`patterns.tsv`: JWT, PEM/private keys, SAP SDK refs, tokens, literal credentials, user paths, emails, licence tokens), denylist, full git history (forbidden files, regex, denylist), gitleaks, trufflehog, release artefacts (`--artifacts DIR`) |
| `gate-hygiene.sh` | no network listener in non-test code and no remote/SSE/streamable MCP wording (local stdio only), a local stdio example exists, retired-feature terms, retired RAP/OData/XCO terms and RAP-named paths (only RFC and HTTP transport are supported), forbidden extensions/names, SDK files, **any `.abap` file or tool-template JSON (owner decision: all tools are distributed via the SAPF store, none live here)**, `go:embed` and ABAP source text in code/testdata, closed product paths, >1 MB files, module path, `replace` directives, required root files, single-commit history, `.git` size |
| `gate-liveness.sh` | dead code (`go mod tidy` no-op, staticcheck U1000, `deadcode` from the mains), assets in config/scripts/examples/testdata/docs referenced by nothing; `liveness-keep.txt` lists the seam APIs the closed dashboard needs |
| `gate-licence.sh` | SPDX header on every `.go`, LICENSE/NOTICE, `go-licenses check` allowlist (Apache-2.0, MIT, BSD-2/3, ISC, MPL-2.0), THIRD_PARTY_NOTICES freshness, `go mod verify`, `govulncheck -tags nosdk` |

Tools: `gitleaks`, `trufflehog`, `go-licenses`, `govulncheck`, `python3`, `go`. Missing tools are reported loudly as NOT RUN; set `GATES_STRICT=1` to turn that into a failure (CI release and nightly do).

## Private denylist (never committed)
The public repo carries only generic patterns (`denylist.public.txt`: private IP ranges, `/Users/`, `C:\Users`, OneDrive, removed-product names). Real hostnames, IPs, personal names, customer names, SIDs and the old module path live ONLY in a private list supplied at run time:

    SAPF_GATES_DENYLIST_FILE=$HOME/private/sapf-denylist.txt scripts/gates/run-all.sh      # local
    SAPF_GATES_DENYLIST="$(cat sapf-denylist.txt)"          # CI: repository/organisation secret SAPF_GATES_DENYLIST

One case-insensitive extended regex per line, `#` comments allowed. `GATES_REQUIRE_PRIVATE=1` makes a missing list a failure (set in release and nightly workflows; always set it for the pre-public gate). Fork PRs get no secrets, so they only run the public subset and say so.

## Allowlist
`allowlist.txt`, TAB separated: `GATE TYPE path-ERE reason reviewer`. Every entry needs a reason and a reviewer (Rex + Priya). Allowlisted hits are counted in the summary, never hidden.

## Dry run on a monorepo checkout (baseline)
`scripts/gates/run-all.sh --tree <dir> --baseline --skip-licence` disables the module/required-file/commit-count checks.

## ABAP framework manifest (owner decision 2026-12-31)
Tools stay out; only the backend framework ABAP used by `sapf-cli install` and the docs may be present, and only if listed in `scripts/gates/abap-framework-manifest.txt` (`<sha256>  <path>` per line; template: `abap-framework-manifest.example`; candidates: `gen-abap-manifest.sh <dir>`). Rules enforced by `gate-hygiene.sh`: any `.abap`/`.abap.txt` not listed fails (`CLOSED_ABAP_SOURCE_NOT_IN_MANIFEST`); a listed file whose hash changed fails until re-reviewed (`ABAP_MANIFEST_HASH_CHANGED`); an unlisted `.txt` next to listed files fails (`UNLISTED_TXT_IN_ABAP_FRAMEWORK_DIR`); entries pointing at tools, sapf-tools, rap, tests (including `backend/test_public_cloud`, sample tool classes, unless documented as a pure framework test), backups or examples fail (`MANIFEST_FORBIDDEN_PATH`); missing file or missing hash fails. Tool-template JSON and `sapf-tools`/`tools/` paths always fail, manifest or not. Manifest changes need review by Rex and Priya (CODEOWNERS).
Note: `backend/http/public` (S/4HANA Public Cloud via the HTTP service transport, verified) is allowed in the manifest; the gates contain no public-cloud wording rule.

## Rule labels (allowlist matching)
Each line of `denylist.public.txt` is `LABEL<TAB>ERE`. A hit is reported (and allowlisted) with type `DENY_<LABEL>` in both the tree and history scans, e.g. `DENY_ONEDRIVE`, `DENY_SAPF_DASHBOARD`; labels never change when rules are added or reordered. Private rules are `DENY_PRIVATE#n` (position in the private list; keep that list append-only). Binaries are scanned case-insensitively only for all-lowercase rules; rules with capitals (names) are case-sensitive, so junk strings like "PAx" do not match.

## Private rule syntax
Binaries are scanned with `strings -n 6` for denylist rules (shorter runs are almost always instruction bytes, e.g. "Lex]").
`SAPF_GATES_DENYLIST(_FILE)`: one ERE per line, `#` comments. Rules are case-insensitive; prefix a line with `CS:` to make it case-sensitive (use for personal names and whole-word terms, e.g. `CS:\b(Axel|Toby)\b`). Never put a bare `babuilyas` in the list.
