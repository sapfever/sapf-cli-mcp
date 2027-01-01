# Contributing

Thank you for helping. This project is Apache-2.0. Contributions are accepted under the same licence (inbound = outbound).

## Sign off every commit (DCO)

We use the [Developer Certificate of Origin](https://developercertificate.org/), not a CLA. By signing off you state that you wrote the change or have the right to submit it under the project's licence. Add the line with `-s`:

```bash
git commit -s -m "fix: describe the change"
```

This adds a `Signed-off-by` line with your git `user.name` and `user.email`. A check on pull requests rejects commits without it. Fix a forgotten one with `git commit --amend -s` or `git rebase --signoff`.

## Build and test (no SAP, no SDK)

```bash
make build-nosdk      # build/sapf-cli and build/sapf-mcp-server
make test             # go vet + go test -tags nosdk, in an empty temporary HOME
```

Tests never need a SAP system, the SDK or a network. They must not read or write your real home folder. If you do have the SDK, `make doctor && make build` builds the RFC transport.

## Add a mock fixture

Fixtures are **synthetic**: invent the data; never copy output from a real system, SAP standard source, SAP documentation or customer data. See `internal/mock/fixtures/README.md`. Add `<tool>.json`, a case in `internal/sapfcli/mock_golden_test.go`, run `go test ./internal/sapfcli -update`, and review the golden file.

## What does not belong here

- The SAP NW RFC SDK or any SAP-owned file.
- Secrets, hostnames or user names of real systems.
- Tool sources or tool templates (ABAP or JSON). Tools are distributed through the store. The only ABAP in the repository is the SAP-side backend framework in `internal/backend/`, listed in `scripts/gates/abap-framework-manifest.txt`. If you change one of those files, run `scripts/gen-abap-manifest.sh` and explain the change.

Run `scripts/gates/run-all.sh` before you open a pull request (see `scripts/gates/README.md`).

## Style

`gofmt`, `go vet`, SPDX header (`// SPDX-License-Identifier: Apache-2.0`) on every Go file. Keep `cmd/` thin: logic lives in `internal/`. 

By taking part you agree to the [Code of Conduct](CODE_OF_CONDUCT.md).
