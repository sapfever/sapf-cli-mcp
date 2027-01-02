# Recommended GitHub settings for sapfever/sapf-cli-mcp (documentation only; nothing here is applied automatically)

Organisation repository. Apply while the repo is still PRIVATE, verify, then ask the owner to flip visibility. Code owner: `@babuilyas` (see `.github/CODEOWNERS`).

**Branch protection / ruleset for `main`**
- Require a pull request. With a single maintainer GitHub cannot count a self-approval, so set required approvals to 0 for now and rely on the required status checks below; when a second maintainer exists raise it to 1 (2 for `.github/`, `scripts/gates/`, LICENSE, NOTICE), dismiss stale approvals and require Code Owners review.
- Required status checks (strict/up to date): `ci / lint`, `ci / test (ubuntu-latest)`, `ci / test (macos-latest)`, `ci / test (windows-latest)`, `ci / gates`, `ci / vuln`, `ci / dependency-review`, `dco / dco`.
- Require signed commits OR DCO sign-off (the DCO workflow is mandatory either way); linear history; no force pushes; no deletions; include administrators.
- Restrict who can push tags `v*` (rulesets: tag protection) to maintainers.

**Repository settings to enable**
- Secret scanning + push protection; dependency graph; Dependabot alerts and security updates; private vulnerability reporting; code scanning (CodeQL default setup for Go).
- Actions: allow only actions created by GitHub plus the SHA-pinned ones used here (allow-list by SHA); default `GITHUB_TOKEN` permission = read-only; do NOT allow Actions to create or approve PRs; require approval for first-time contributors and for ALL outside collaborators' fork PRs.
- Secret `SAPF_GATES_DENYLIST` (the private denylist, content of `private-denylist.FINAL.txt`) as a repository or organisation Actions secret. Fork PRs never receive secrets, so on a fork PR the `gates` job runs only the public rules and ends with a visible warning (exit 3 is tolerated only when the private denylist is the sole missing input). Release and nightly workflows set `GATES_REQUIRE_PRIVATE=1` and fail without the secret. No SAP credentials, no SDK, no SDK cache, ever.
- Variables: leave `RELEASE_PUBLISH_ENABLED` UNSET until the owner decides to publish. Create environment `release` with required reviewers before setting it.
- Organisation: 2FA required for all members (ideally hardware key or passkey); fewest possible owners; no deploy keys; personal access tokens fine-grained and short-lived only.
- Disable Wiki/Projects/Discussions unless wanted; Pages off.
- Rollback if a leak is found after going public: make the repo private again (forks and caches are NOT recoverable), rotate the leaked secret first, then rewrite or replace the repository (see the rotation checklist).
