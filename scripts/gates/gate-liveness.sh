#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Liveness gate: dead Go code and unreferenced non-Go assets. Reports locations only.
# Checks: go mod tidy is a no-op (no unused requirements); staticcheck U1000 (unused code) for nosdk and default tags;
# deadcode (golang.org/x/tools/cmd/deadcode) from the two mains; non-Go files in config/ scripts/ examples/ testdata/ docs/
# whose base name is referenced by no other tracked file.
# Intentionally-unreachable functions go in liveness-keep.txt: "<function name exactly as deadcode prints it><TAB>reason".
set -u
. "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
GATE_NAME=liveness
TREE="."; while [ $# -gt 0 ]; do case "$1" in --tree) TREE="$2"; shift 2;; *) exit 2;; esac; done
tracked_tree "$TREE" || exit 2; TREE="$TRACKED_DIR"
[ -n "${GATES_SNAP_DIR:-}" ] && trap 'rm -rf "${GATES_SNAP_DIR:-}"' EXIT
cd "$TREE" || exit 2
[ -f go.mod ] || { warn "no go.mod: liveness NOT RUN"; printf 'NOTRUN\tliveness\n' >>"$FINDINGS_FILE.notrun"; exit 0; }
info "go mod tidy no-op"
cp go.mod "${TMPDIR:-/tmp}/go.mod.$$"; cp go.sum "${TMPDIR:-/tmp}/go.sum.$$" 2>/dev/null
go mod tidy >/dev/null 2>&1; if ! cmp -s go.mod "${TMPDIR:-/tmp}/go.mod.$$"; then finding liveness UNUSED_OR_MISSING_GO_MOD_REQUIREMENT go.mod:1; fi
cp "${TMPDIR:-/tmp}/go.mod.$$" go.mod; [ -f "${TMPDIR:-/tmp}/go.sum.$$" ] && cp "${TMPDIR:-/tmp}/go.sum.$$" go.sum; rm -f "${TMPDIR:-/tmp}"/go.{mod,sum}.$$
if go_tool staticcheck "$GATE_STATICCHECK"; then
  SC="$TOOLBIN"
  # SDK variant (default tags, cgo) needs the SAP NW RFC SDK headers. Hosted CI has none: report it as NOT RUN BY DESIGN (visible, not a failure).
  # GATES_REQUIRE_SDK=1 makes a missing SDK a failure; with the SDK present (SAPNWRFC_HOME/include/sapnwrfc.h) both variants are analysed.
  VARIANTS="nosdk"
  if [ -n "${SAPNWRFC_HOME:-}" ] && [ -f "$SAPNWRFC_HOME/include/sapnwrfc.h" ]; then VARIANTS="nosdk default"
  elif [ "${GATES_REQUIRE_SDK:-0}" = 1 ]; then finding liveness SDK_VARIANT_NOT_ANALYSED "SAPNWRFC_HOME"
  else
    warn "liveness: SDK variant (default tags) NOT RUN BY DESIGN: SAPNWRFC_HOME is unset or has no include/sapnwrfc.h. Run it locally with the SDK before a release."
    printf 'BYDESIGN\tstaticcheck-U1000-sdk-variant (no SDK on this machine)\n' >>"$FINDINGS_FILE.bydesign"
  fi
  for v in $VARIANTS; do
    if [ "$v" = nosdk ]; then tags=nosdk; else tags=""; fi
    info "staticcheck U1000 (tags='$tags')"
    out="$("$SC" -checks U1000 ${tags:+-tags "$tags"} ./... 2>&1)"; rc=$?
    # real findings look like path:line:col: ...; anything else with a non-zero exit is a tool failure and must FAIL, not pass
    printf '%s\n' "$out" | grep -E '^[^ ]+\.go:[0-9]+:[0-9]+: ' | sed -E 's/^([^ ]+\.go:[0-9]+):[0-9]+: .*/\1/' | sort -u | while read -r loc; do finding liveness UNUSED_CODE_U1000 "$loc"; done
    if [ $rc -ne 0 ] && ! printf '%s\n' "$out" | grep -qE '^[^ ]+\.go:[0-9]+:[0-9]+: '; then finding liveness STATICCHECK_CANNOT_ANALYSE "staticcheck(tags='$tags',rc=$rc)"; fi
    if printf '%s\n' "$out" | grep -qE '^-: '; then finding liveness STATICCHECK_CANNOT_ANALYSE "staticcheck(tags='$tags',package errors)"; fi
  done
fi
if go_tool deadcode "$GATE_DEADCODE"; then
  info "deadcode from mains (tags nosdk)"
  out="$("$TOOLBIN" -tags nosdk ./cmd/... 2>&1)"; rc=$?
  if [ $rc -ne 0 ]; then finding liveness DEADCODE_CANNOT_ANALYSE "deadcode(rc=$rc)"; fi
  # output: path:line:col: unreachable func: Name   -> keep list is matched against the function NAME
  printf '%s\n' "$out" | grep -E 'unreachable func: ' | sed -E 's/^([^ ]+\.go:[0-9]+):[0-9]+: unreachable func: (.*)$/\1\t\2/' | sort -u | while IFS=$'\t' read -r loc fn; do
    if grep -vE '^[[:space:]]*(#|$)' "$GATES_DIR/liveness-keep.txt" 2>/dev/null | awk -F'\t' '{print $1}' | grep -qxF "$fn"; then continue; fi
    finding liveness UNREACHABLE_FUNC "$loc"; done
fi
info "unreferenced non-Go assets"
find config scripts examples testdata docs -type f 2>/dev/null | grep -v '^scripts/gates/' | while read -r f; do
  b="${f##*/}"
  n=$(grep -rIlF --exclude-dir=.git -e "$b" . 2>/dev/null | grep -vxF "./$f" | wc -l | tr -d ' ')
  [ "${n:-0}" -eq 0 ] && finding liveness UNREFERENCED_ASSET "$f"
done
n=$(grep -c '	liveness	' "$FINDINGS_FILE" 2>/dev/null); [ "${n:-0}" -eq 0 ] && { echo "${GRN}[liveness] PASS${RST}"; exit 0; } || { echo "${RED}[liveness] FAIL: $n finding(s)${RST}"; exit 1; }
