#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Run every release gate. Exit 0 = all gates ran and passed. 1 = a gate failed. 3 = nothing failed but tools were missing (NOT a pass).
# Usage: run-all.sh [--tree DIR] [--artifacts DIR] [--no-history] [--skip-licence] [--baseline]
#   --baseline : dry-run mode for the monorepo (no module/required-file/commit-count checks); never use for publication.
# Private denylist: SAPF_GATES_DENYLIST_FILE=/path/to/denylist.private.txt   or   SAPF_GATES_DENYLIST="<multi-line content>"
#   GATES_REQUIRE_PRIVATE=1 makes a missing private list a failure (use this for release and the pre-public gate).
#   GATES_STRICT=1 makes any missing tool a failure.
set -u
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TREE="."; ARTS=""; HIST="--history"; LIC=1; BASE=0
while [ $# -gt 0 ]; do case "$1" in
  --tree) TREE="$2"; shift 2;; --artifacts) ARTS="$2"; shift 2;; --no-history) HIST="--no-history"; shift;;
  --skip-licence) LIC=0; shift;; --baseline) BASE=1; shift;; *) echo "unknown arg $1" >&2; exit 2;; esac; done
TREE="$(cd "$TREE" && pwd)"
# artefact path must be absolute: the tree gates run inside a snapshot directory, so a relative path (e.g. `out`) would no longer resolve
if [ -n "$ARTS" ]; then
  if [ -d "$ARTS" ]; then ARTS="$(cd "$ARTS" && pwd)"; else echo "ERROR: --artifacts directory '$ARTS' does not exist" >&2; exit 2; fi
fi
# Tree gates scan TRACKED files only (git ls-files), never untracked build/ debris. A snapshot of the tracked files is made in a temp dir
# and .git is symlinked in so history checks still work. GATES_ALL_FILES=1 scans the raw directory instead (monorepo dry runs).
ORIG="$TREE"
if [ -e "$TREE/.git" ] && [ -z "${GATES_ALL_FILES:-}" ] && [ $BASE = 0 ]; then
  SNAP="$(mktemp -d "${TMPDIR:-/tmp}/gates-snap.XXXXXX")"; trap 'rm -rf "$SNAP"' EXIT
  (cd "$TREE" && git ls-files -z --cached | while IFS= read -r -d '' f; do [ -e "$f" ] && printf '%s\0' "$f"; done | tar --null -T - -cf -) | tar -xf - -C "$SNAP"
  ln -s "$TREE/.git" "$SNAP/.git"; TREE="$SNAP"; export GATES_SNAPSHOT=1
  echo "(scanning $(cd "$ORIG" && git ls-files | wc -l | tr -d ' ') tracked files of $ORIG)"
fi
export FINDINGS_FILE; FINDINGS_FILE="$(mktemp "${TMPDIR:-/tmp}/gates-all.XXXXXX")"; : >"$FINDINGS_FILE"; rm -f "$FINDINGS_FILE.notrun" "$FINDINGS_FILE.allow" "$FINDINGS_FILE.bydesign"
echo "== sapf-cli-mcp release gates on $TREE =="
rc=0
SEC=(--tree "$TREE" $HIST); [ -n "$ARTS" ] && SEC+=(--artifacts "$ARTS")
"$HERE/gate-secrets.sh" "${SEC[@]}" || rc=1
if [ $BASE = 1 ]; then "$HERE/gate-hygiene.sh" --tree "$TREE" --skip-module --skip-history || rc=1
else "$HERE/gate-hygiene.sh" --tree "$TREE" || rc=1; fi
[ $BASE = 0 ] && { "$HERE/gate-liveness.sh" --tree "$TREE" || rc=1; }
[ $LIC = 1 ] && { "$HERE/gate-licence.sh" --tree "$TREE" || rc=1; }
echo "== summary =="
echo "failures by gate/type:"; grep '^FAIL' "$FINDINGS_FILE" | cut -f2,3 | sort | uniq -c | sort -rn
echo "total failures: $(grep -c '^FAIL' "$FINDINGS_FILE")   allowlisted: $( [ -f "$FINDINGS_FILE.allow" ] && wc -l <"$FINDINGS_FILE.allow" | tr -d ' ' || echo 0)"
[ -f "$FINDINGS_FILE.notrun" ] && { echo "NOT RUN (missing tools/inputs):"; sort -u "$FINDINGS_FILE.notrun"; }
[ -f "$FINDINGS_FILE.bydesign" ] && { echo "NOT RUN BY DESIGN (not a failure, listed so it is never silent):"; sort -u "$FINDINGS_FILE.bydesign"; }
echo "full list (type, path:line only): $FINDINGS_FILE"
if [ $rc -ne 0 ]; then echo "RESULT: FAIL (exit 1)"; exit 1; fi
if [ -f "$FINDINGS_FILE.notrun" ]; then echo "RESULT: INCOMPLETE, nothing failed but some checks did not run (exit 3). This is NOT a pass."; exit 3; fi
echo "RESULT: PASS (exit 0)"; exit 0
