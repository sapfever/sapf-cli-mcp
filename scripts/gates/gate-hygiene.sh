#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Repo-hygiene gate: forbidden files, closed content (ABAP / tool templates), size caps, history, module path.
# Usage: gate-hygiene.sh [--tree DIR] [--module PATH] [--max-commits N] [--expect-module-only]
set -u
. "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
TREE="."; MODULE="github.com/sapfever/sapf-cli-mcp"; MAXC="${GATES_MAX_COMMITS:-1}"; BIGKB=1024; GITKB="${GATES_MAX_GIT_KB:-20480}"; PATHSET=""
while [ $# -gt 0 ]; do case "$1" in
  --tree) TREE="$2"; shift 2;; --module) MODULE="$2"; shift 2;; --max-commits) MAXC="$2"; shift 2;; --skip-module) MODULE=""; shift;; --skip-history) MAXC=""; shift;;
  *) echo "unknown arg $1" >&2; exit 2;; esac; done
tracked_tree "$TREE" || exit 2; TREE="$TRACKED_DIR"
[ -n "${GATES_SNAP_DIR:-}" ] && trap 'rm -rf "${GATES_SNAP_DIR:-}"' EXIT
cd "$TREE" || exit 2
# ABAP framework manifest: the ONLY ABAP/DDIC text allowed in the tree. Lines: "<sha256>  <path>" (either order, # comments).
# Everything else (.abap, tool templates, cmd/sapf-tools) still fails. A changed hash fails until the manifest is re-reviewed.
MANIFEST="${GATES_ABAP_MANIFEST:-$GATES_DIR/abap-framework-manifest.txt}"; MAN_TMP="$(mktemp "${TMPDIR:-/tmp}/abap-man.XXXXXX")"
if [ -f "$MANIFEST" ]; then
  grep -vE '^[[:space:]]*(#|$)' "$MANIFEST" | awk '{h="";p=""; for(i=1;i<=NF;i++){ if($i ~ /^[0-9a-fA-F]{64}$/) h=tolower($i); else if(p=="") p=$i } print h"\t"p}' >"$MAN_TMP"
else
  [ -n "${GATES_ABAP_MANIFEST_OPTIONAL:-}" ] || true
fi
sha256_of() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1; else shasum -a 256 "$1" | cut -d' ' -f1; fi; }
manifest_hash() { awk -F'\t' -v p="$1" '$2==p{print $1; exit}' "$MAN_TMP"; }
info "ABAP framework manifest ($(wc -l <"$MAN_TMP" | tr -d ' ') entries)"
while IFS=$'\t' read -r h p; do
  [ -n "$p" ] || continue
  if [ -z "$h" ]; then finding hygiene MANIFEST_ENTRY_WITHOUT_SHA256 "scripts/gates/abap-framework-manifest.txt:$p"; continue; fi
  case "$p" in /*|*..*) finding hygiene MANIFEST_BAD_PATH "$p"; continue;; esac
  case "$(printf '%s' "$p" | tr 'A-Z' 'a-z')" in
    *sapf-tools*|tools/*|*/tools/*|*rap*|*test_public_cloud*|*/test*|*_test*|*tests/*|*backup*|*.bak|*example*|*sample*) finding hygiene MANIFEST_FORBIDDEN_PATH "$p";; esac
  if [ ! -f "$p" ]; then finding hygiene MANIFEST_ENTRY_MISSING_FILE "$p"; continue; fi
  [ "$(sha256_of "$p")" = "$h" ] || finding hygiene ABAP_MANIFEST_HASH_CHANGED "$p"
done <"$MAN_TMP"
# directories that hold manifest files: any unlisted .txt/.abap sibling is suspicious
cut -f2 "$MAN_TMP" | xargs -I{} dirname {} 2>/dev/null | sort -u >"$MAN_TMP.dirs"
info "forbidden files (tree)"
find . -path ./.git -prune -o -type f -print | sed 's#^\./##' | while read -r f; do
  b="${f##*/}"; lc="$(printf '%s' "$f" | tr 'A-Z' 'a-z')"
  case "$lc" in
    *.pem|*.jwt|*.key|*.p12|*.pfx|*.pse|*.zip|*.tar.gz|*.tgz|*.so|*.dll|*.dylib|*.a|*.lib|*.log|*.test|*.exe|*.backup|*.develop-backup|*.bak) finding hygiene FORBIDDEN_EXTENSION "$f";;
  esac
  case "$lc" in *denylist.private*|*.private.txt|*denylist*.local) finding hygiene PRIVATE_DENYLIST_FILE_IN_TREE "$f";; esac
  case "$b" in SIGNATURE.SMF|sapnwrfc.h|sapucrfc.h|sapdecf.h|.env|.DS_Store|dev_rfc.log|managers.test) finding hygiene FORBIDDEN_NAME "$f";; esac
  case "$lc" in
    *.abap|*.abap.txt) [ -n "$(manifest_hash "$f")" ] || finding hygiene CLOSED_ABAP_SOURCE_NOT_IN_MANIFEST "$f";;
    *.txt) if grep -qxF "$(dirname "$f")" "$MAN_TMP.dirs" 2>/dev/null && [ -z "$(manifest_hash "$f")" ]; then finding hygiene UNLISTED_TXT_IN_ABAP_FRAMEWORK_DIR "$f"; fi;;
    */nwrfc*|nwrfc*) case "$lc" in docs/*|scripts/*|*.md) ;; *) finding hygiene SDK_PATH "$f";; esac;;
  esac
  case "$lc" in
    *_template.json|*/tool-templates/*|*/tools/*.json|tools/*.json|*/templates/*.json) finding hygiene TOOL_TEMPLATE_JSON "$f";;
  esac
  case "$f" in tools/*|cmd/sapf-tools/*|*/ddic/*|*/basis/*|*/slm/*|*/ecc/*|*/s4h/*|*/planning/*) finding hygiene CLOSED_TOOL_DIR "$f";; esac
  case "$f" in cmd/sapf-dashboard/*|cmd/sapf-website/*|cmd/caddy/*|internal/license/*|security/*|docker/*|backend/*|release/*|build/*|nwrfcsdk/*|tmp/*|test-http/*) finding hygiene CLOSED_PRODUCT_PATH "$f";; esac
  sz=$(wc -c <"$f" 2>/dev/null | tr -d ' ')
  [ "${sz:-0}" -gt $((BIGKB*1024)) ] && finding hygiene FILE_OVER_1MB "$f"
done
# embedded ABAP / tool templates inside code or testdata (owner decision: no ABAP, no tool templates ship)
grep -rInE "${EXCL[@]}" --include='*.go' -e '//go:embed' . 2>/dev/null | awk -F: '{print $1":"$2}' | sed 's#^\./##' | sort -u | while read -r loc; do
  finding hygiene GO_EMBED_REVIEW "$loc"; done
grep -rInE "${EXCL[@]}" --exclude='*.md' --exclude-dir=scripts -e '^[[:space:]]*(ENDFORM|ENDCLASS|ENDMETHOD|ENDFUNCTION|FUNCTION-POOL|REPORT +[zZyY][A-Za-z0-9_]+ *[.]|CLASS +[A-Za-z0-9_]+ +DEFINITION|FORM +[a-z_]+ *(USING|CHANGING|[.]))' . 2>/dev/null | awk -F: '{print $1":"$2}' | sed 's#^\./##' | sort -u | while read -r loc; do
  [ -n "$(manifest_hash "${loc%%:*}")" ] && continue
  finding hygiene ABAP_SOURCE_TEXT "$loc"; done
# retired product surface: RAP / OData / XCO / RESTful (owner decision: only RFC and HTTP transport are supported)
grep -rIniE "${EXCL[@]}" -e '(^|[^A-Za-z])RAP([^A-Za-z]|$)' -e 'odata|[^A-Za-z]xco[^A-Za-z]|RESTful ABAP|cl_xco' . 2>/dev/null | awk -F: '{print $1":"$2}' | sed 's#^\./##' | sort -u | while read -r loc; do
  case "$loc" in scripts/gates/*|.github/*) continue;; esac; finding hygiene RETIRED_RAP_ODATA_XCO_TERM "$loc"; done
find . -path ./.git -prune -o -print | sed 's#^\./##' | grep -iE '(^|/)(rap|odata|xco)([_./-]|$)|rap_|_rap' | while read -r f; do finding hygiene RETIRED_RAP_NAME_IN_PATH "$f"; done
# retired features (owner decisions): user_bindings, orchestrators, remote-runtime image, licence generator, cloud-edition split, tier/pricing messaging
grep -rIniE "${EXCL[@]}" -e 'user_bindings' -e 'orchestrator' -e 'mcp-runtime|remote-mcp-runtime' -e 'sapf-license-gen|license-gen' -e 'sapf-cli-cloud|mcp-server-cloud|default_public_system' -e '"edition"|edition:' -e 'discover tier|pricing|power ?user|end ?user licen[cs]e' -e 'pm2|coordinator|web ?dispatcher|contabo|oracle cloud|\bOCI\b' . 2>/dev/null | awk -F: '{print $1":"$2}' | sed 's#^\./##' | sort -u | while read -r loc; do
  case "$loc" in scripts/gates/*|.github/*) continue;; esac; finding hygiene RETIRED_FEATURE_TERM "$loc"; done
find . -path ./.git -prune -o -print | sed 's#^\./##' | grep -iE 'user_bindings|orchestrat|claude_desktop_config|license[-_]gen|dynamic_tools_example|example_multi_system' | while read -r f; do finding hygiene RETIRED_OR_UNREFERENCED_ASSET_REVIEW "$f"; done
# the MCP server is local stdio only: no network listener, no remote/SSE/streamable MCP wording or flags
grep -rInE "${EXCL[@]}" --include='*.go' -e 'net\.Listen|ListenAndServe|http\.Server\{|httptest\.NewServer\(' . 2>/dev/null | grep -v '_test\.go' | awk -F: '{print $1":"$2}' | sed 's#^\./##' | sort -u | while read -r loc; do
  finding hygiene NETWORK_LISTENER_IN_NONTEST_CODE "$loc"; done
grep -rIniE "${EXCL[@]}" -e 'remote[ _-]?mcp|remote mode|streamable|server-sent|[^a-z]sse[^a-z]|(^|[ "'"'"'])--?remote([ =]|$)|mcp-runtime|mcp over http|"/mcp"' . 2>/dev/null | awk -F: '{print $1":"$2}' | sed 's#^\./##' | sort -u | while read -r loc; do
  case "$loc" in scripts/gates/*|.github/*) continue;; esac; finding hygiene REMOTE_MCP_TERM "$loc"; done
[ -s config/claude_desktop_config_local.json ] || [ -n "$(grep -rlE 'mcpServers' README.md docs 2>/dev/null)" ] || finding hygiene MISSING_LOCAL_STDIO_EXAMPLE "README.md"
# stale config/ folder, unused YAML, Docker leftovers, invalid example JSON (owner decision: examples/ holds only run-and-verified files)
[ -d config ] && finding hygiene STALE_CONFIG_DIR "config/"
find . -path ./.git -prune -o -type f \( -iname '*.yaml' -o -iname '*.yml' -o -iname 'Dockerfile*' -o -iname 'docker-compose*' \) -print | sed 's#^\./##' | grep -v '^\.github/' | while read -r f; do finding hygiene UNUSED_YAML_OR_DOCKER_REVIEW "$f"; done
find examples -type f -name '*.json' 2>/dev/null | while read -r f; do python3 -I -c 'import json,sys; json.load(open(sys.argv[1]))' "$f" 2>/dev/null || finding hygiene INVALID_JSON_EXAMPLE "$f:1"; done
# ZBAPI/ZCL_SAPFEVER names are legitimate API references; counted for the extraction report, not a failure
zc=$(grep -rIlE "${EXCL[@]}" --include='*.go' -e 'ZCL_SAPFEVER|ZBAPI' . 2>/dev/null | wc -l | tr -d ' '); info "info: $zc Go file(s) reference ZBAPI/ZCL_SAPFEVER framework names (review in extraction report)"
if [ -n "$MODULE" ]; then
  info "module path"
  if [ -f go.mod ]; then
    head -1 go.mod | grep -qx "module $MODULE" || finding hygiene WRONG_MODULE_PATH "go.mod:1"
    grep -nE '^replace |^\s*replace ' go.mod | cut -d: -f1 | while read -r n; do finding hygiene GO_MOD_REPLACE "go.mod:$n"; done
    [ -f go.sum ] || finding hygiene MISSING_GO_SUM "go.sum"
    grep -rInEi --include='*.go' --exclude-dir=.git -e 'sapfever-mcp-rfc' -e "$BABU_FORBIDDEN_A" -e "$BABU_FORBIDDEN_B" -e "$SAPFEVER_FORBIDDEN_C" . 2>/dev/null | awk -F: '{print $1":"$2}' | sed 's#^\./##' | while read -r loc; do finding hygiene OLD_MODULE_PATH "$loc"; done
  else finding hygiene MISSING_GO_MOD "go.mod"; fi
  for f in LICENSE NOTICE SECURITY.md CONTRIBUTING.md CODE_OF_CONDUCT.md; do [ -s "$f" ] || finding hygiene MISSING_REQUIRED_FILE "$f"; done
fi
if [ -d .git ] && [ -n "$MAXC" ]; then
  info "git history"
  # single-commit rule applies to the history of the checked-out HEAD only: hosted checkouts also fetch remote refs (e.g. dependabot/* branches)
  c=$(git rev-list --count HEAD 2>/dev/null || echo 0)
  [ "$c" -gt "$MAXC" ] && finding hygiene TOO_MANY_COMMITS "history:$c(max $MAXC)"
  kb=$(du -skL .git | cut -f1); [ "$kb" -gt "$GITKB" ] && finding hygiene GIT_DIR_TOO_LARGE ".git:${kb}KB"
  git remote -v 2>/dev/null | grep -qiE 'sapfever-mcp-rfc' && finding hygiene MONOREPO_REMOTE ".git/config"
  git rev-list --objects --all 2>/dev/null | awk 'NF>1' | grep -qE 'cmd/sapf-(dashboard|website)/' && finding hygiene MONOREPO_HISTORY ".git"
fi
rm -f "$MAN_TMP" "$MAN_TMP.dirs"; n=$(grep -c '	hygiene	' "$FINDINGS_FILE" 2>/dev/null); [ "${n:-0}" -eq 0 ] && { echo "${GRN}[hygiene] PASS${RST}"; exit 0; } || { echo "${RED}[hygiene] FAIL: $n finding(s)${RST}"; exit 1; }
