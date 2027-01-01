## What and why

## How tested
- [ ] `go test -tags nosdk ./...` (mock mode, no SAP needed)
- [ ] `scripts/gates/run-all.sh` is clean

## Checklist
- [ ] Commits are signed off (`git commit -s`, DCO)
- [ ] No secrets, hostnames, customer data, SAP SDK files or SAP-owned content added
- [ ] No ABAP source or tool templates added (tools are distributed through the SAPF store, not this repo)
- [ ] Docs/CHANGELOG updated if behaviour changed
