#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Licence gate: go-licenses allowlist, SPDX headers on .go files, govulncheck, go mod verify.
# Usage: gate-licence.sh [--tree DIR] [--tags nosdk]
set -u
. "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
GATE_NAME=licence
TREE="."; TAGS="nosdk"
while [ $# -gt 0 ]; do case "$1" in --tree) TREE="$2"; shift 2;; --tags) TAGS="$2"; shift 2;; *) echo "unknown arg $1" >&2; exit 2;; esac; done
tracked_tree "$TREE" || exit 2; TREE="$TRACKED_DIR"
[ -n "${GATES_SNAP_DIR:-}" ] && trap 'rm -rf "${GATES_SNAP_DIR:-}"' EXIT
cd "$TREE" || exit 2
ALLOWED="Apache-2.0,MIT,BSD-2-Clause,BSD-3-Clause,ISC,MPL-2.0"
info "SPDX headers"
find . -path ./.git -prune -o -name '*.go' -print | sed 's#^\./##' | while read -r f; do
  head -5 "$f" | grep -q 'SPDX-License-Identifier: Apache-2.0' || finding licence MISSING_SPDX_HEADER "$f:1"; done
for f in LICENSE NOTICE; do [ -s "$f" ] || finding licence "MISSING_$f" "$f"; done
if [ -s LICENSE ] && ! grep -q 'Apache License' LICENSE; then finding licence LICENSE_NOT_APACHE LICENSE:1; fi
if [ ! -f go.mod ]; then warn "no go.mod: go-licenses/govulncheck NOT RUN"; printf 'NOTRUN\tgo-modules\n' >>"$FINDINGS_FILE.notrun"
else
  if go_tool go-licenses "$GATE_GOLICENSES"; then
    GL="$TOOLBIN"
    info "go-licenses check ($ALLOWED, tags $TAGS)"
    out="$(GOFLAGS="${TAGS:+-tags=$TAGS}" "$GL" check ./... --allowed_licenses="$ALLOWED" 2>&1)"; rc=$?
    if [ $rc -ne 0 ]; then
      printf '%s\n' "$out" | grep -E 'not allowed|Unknown|forbidden' | sed -E 's/^.*(Package|package) ([^ ]+).*$/\2/' | sort -u | while read -r p; do finding licence DISALLOWED_OR_UNKNOWN_LICENCE "$p"; done
      printf '%s' "$out" | grep -qE 'not allowed|Unknown|forbidden' || finding licence GO_LICENSES_ERROR "go-licenses(rc=$rc)"
    fi
    if [ -f THIRD_PARTY_NOTICES ] || [ -f THIRD_PARTY_NOTICES.md ]; then
      rep="${TMPDIR:-/tmp}/gl-report.$$"
      if GOFLAGS="${TAGS:+-tags=$TAGS}" "$GL" report ./... >"$rep" 2>/dev/null; then
        cut -d, -f1 "$rep" | grep -v 'sapf-cli-mcp' | sort -u | while read -r m; do grep -rqF "$m" THIRD_PARTY_NOTICES* || finding licence THIRD_PARTY_NOTICES_STALE "$m"; done
      else finding licence GO_LICENSES_REPORT_FAILED "go-licenses report"; fi
      rm -f "$rep"
    fi
  fi
  info "go mod verify"; go mod verify >/dev/null 2>&1 || finding licence GO_MOD_VERIFY_FAILED go.sum:1
  if go_tool govulncheck "$GATE_GOVULNCHECK"; then
    info "govulncheck (-tags $TAGS)"
    out="$("$TOOLBIN" -tags "$TAGS" ./... 2>&1)"; rc=$?
    if [ $rc -ne 0 ]; then
      printf '%s\n' "$out" | grep -oE 'GO-[0-9]{4}-[0-9]+' | sort -u | while read -r v; do finding licence "VULN_REACHABLE" "$v"; done
      printf '%s' "$out" | grep -q 'GO-[0-9]' || finding licence GOVULNCHECK_ERROR "govulncheck(rc=$rc)"
    fi
  fi
fi
n=$(grep -c '	licence	' "$FINDINGS_FILE" 2>/dev/null); [ "${n:-0}" -eq 0 ] && { echo "${GRN}[licence] PASS${RST}"; exit 0; } || { echo "${RED}[licence] FAIL: $n finding(s)${RST}"; exit 1; }
