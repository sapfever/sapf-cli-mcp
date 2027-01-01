# Mock fixtures

Every file here is **synthetic**. The data is invented for the mock mode of
sapf-cli and sapf-mcp-server (`--mock`). It is not copied from any SAP system.
No SAP source code, SAP documentation or customer data is bundled, and none may
be added.

One file per tool. A file has:

- `tool`: name, description, category, version, `program` (a made-up
  `ZMOCK_*` name) and the parameter list;
- `cases`: recorded answers. A case applies when every `match` key equals the
  call parameter of the same name (case-insensitive). The first matching case
  wins. `result` is returned as the tool result. `maxRows` / `max_rows`
  shorten an array result. `messages` are SAP messages (`type` E, W, S, I).
- `"write": true` marks a tool that would change SAP. The mock never answers
  it; it says `mock: nothing was written`.

A call that no case covers fails with `no fixture for <tool> ...`. It never
returns an empty result that looks real.

To add a fixture: add `<tool>.json`, add a case to `mockCases` in
`internal/sapfcli/mock_golden_test.go`, run `go test ./internal/sapfcli -update`, and
review the new golden file.
