#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Shared helpers for the release gates. Source this file; do not execute it.
# Rule: gates NEVER print a matched value, only: GATE  TYPE  path:line (or commit:path).

GATES_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export PATH="$PATH:${GOBIN:-$(go env GOPATH 2>/dev/null)/bin}"

if [ -t 1 ]; then RED=$'\033[31m'; GRN=$'\033[32m'; YEL=$'\033[33m'; RST=$'\033[0m'; else RED=; GRN=; YEL=; RST=; fi

if [ -z "${FINDINGS_FILE:-}" ]; then FINDINGS_FILE="$(mktemp "${TMPDIR:-/tmp}/gates-findings.XXXXXX")"; fi
export FINDINGS_FILE; touch "$FINDINGS_FILE"

info() { printf '%s\n' "[gate] $*"; }
warn() { printf '%s\n' "${YEL}[WARN]${RST} $*" >&2; }
# finding GATE TYPE LOCATION  -> recorded unless allowlisted
finding() {
  local gate="$1" type="$2" loc="$3"
  if is_allowlisted "$gate" "$type" "$loc"; then
    printf 'ALLOWLISTED\t%s\t%s\t%s\n' "$gate" "$type" "$loc" >>"$FINDINGS_FILE.allow"
    return 0
  fi
  printf 'FAIL\t%s\t%s\t%s\n' "$gate" "$type" "$loc" | tee -a "$FINDINGS_FILE" >&2
}
# allowlist format (scripts/gates/allowlist.txt), '|' separated, '#' comments:
#   GATE<TAB>TYPE<TAB>path-ERE<TAB>reason<TAB>reviewer
is_allowlisted() {
  local gate="$1" type="$2" loc="$3" path g t p
  path="${3%%:*}"; case "$3" in [0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f]*:*) path="$(printf "%s" "${3#*:}" | cut -d: -f1)";; esac   # history findings are commit:path:line
  [ -f "$GATES_DIR/allowlist.txt" ] || return 1
  while IFS=$'\t' read -r g t p _rest; do
    case "$g" in ''|\#*) continue;; esac
    [ "$g" = "$gate" ] || [ "$g" = '*' ] || continue
    [ "$t" = "$type" ] || [ "$t" = '*' ] || continue
    if printf '%s' "$path" | grep -Eq -- "$p"; then return 0; fi
  done <"$GATES_DIR/allowlist.txt"
  return 1
}
gate_fails() { grep -c "^FAIL	$1	" "$FINDINGS_FILE" 2>/dev/null; true; }

# need_tool NAME REQUIRED(1|0) -> returns 0 if present; prints loud notice if missing
need_tool() {
  if command -v "$1" >/dev/null 2>&1; then return 0; fi
  if [ "${2:-0}" = 1 ] || [ "${GATES_STRICT:-0}" = 1 ]; then
    finding tools MISSING_TOOL "$1"; return 1
  fi
  warn "tool '$1' NOT INSTALLED: its checks are NOT RUN (this is not a pass). Install it, or set GATES_STRICT=1 to make this a failure."
  printf 'NOTRUN\t%s\n' "$1" >>"$FINDINGS_FILE.notrun"
  return 1
}

# Build the denylist: public generic subset + private extras (env var or file). Writes ERE per line to $1.
build_denylist() {
  # Output: one rule per line, "TYPE<TAB>CI|CS<TAB>ERE". TYPE is DENY_<LABEL> for public rules (label = first TAB field of denylist.public.txt,
  # stable across edits: allowlist entries match the label, never a position) and DENY_PRIVATE#n for private rules (position in the private list).
  local out="$1" lab re n=0
  : >"$out"
  while IFS=$'\t' read -r lab re; do
    case "$lab" in ''|\#*) continue;; esac
    if [ -z "$re" ]; then finding denylist PUBLIC_RULE_UNLABELLED "scripts/gates/denylist.public.txt:$lab"; continue; fi
    printf 'DENY_%s\tCI\t%s\n' "$lab" "$re" >>"$out"
  done <"$GATES_DIR/denylist.public.txt"
  local priv=0 tmp; tmp="$(mktemp "${TMPDIR:-/tmp}/denylist-priv.XXXXXX")"
  if [ -n "${SAPF_GATES_DENYLIST_FILE:-}" ]; then
    if [ -r "$SAPF_GATES_DENYLIST_FILE" ]; then grep -vE '^[[:space:]]*(#|$)' "$SAPF_GATES_DENYLIST_FILE" >>"$tmp"; priv=1
    else finding denylist PRIVATE_DENYLIST_UNREADABLE "SAPF_GATES_DENYLIST_FILE"; fi
  fi
  if [ -n "${SAPF_GATES_DENYLIST:-}" ]; then
    printf '%s\n' "$SAPF_GATES_DENYLIST" | grep -vE '^[[:space:]]*(#|$)' >>"$tmp"; priv=1
  fi
  # private rules are case-insensitive; a line starting with "CS:" is case-sensitive (use it for personal names / whole-word terms)
  while IFS= read -r re; do n=$((n+1)); cs=CI; case "$re" in CS:*) cs=CS; re="${re#CS:}";; esac; printf 'DENY_PRIVATE#%s\t%s\t%s\n' "$n" "$cs" "$re" >>"$out"; done <"$tmp"; rm -f "$tmp"
  if [ "$priv" = 0 ]; then
    if [ "${GATES_REQUIRE_PRIVATE:-0}" = 1 ]; then finding denylist PRIVATE_DENYLIST_MISSING "SAPF_GATES_DENYLIST(_FILE)"
    else warn "PRIVATE DENYLIST NOT PROVIDED: only the generic public subset is applied. This is NOT sufficient for a publication gate (set GATES_REQUIRE_PRIVATE=1)."; printf 'NOTRUN\tprivate-denylist\n' >>"$FINDINGS_FILE.notrun"; fi
  fi
}

# list text/binary-agnostic file set under $1, excluding .git
EXCL=(--exclude-dir=.git --exclude-dir=node_modules --exclude-dir=.gates-tmp)

# go_tool NAME PKG@VER : build a Go-based analyser with the SAME toolchain the module uses (a tool built with an older Go
# cannot analyse a newer module). Sets TOOLBIN. Failure is a recorded finding, never a silent skip. Cache: $GATES_TOOL_CACHE.
go_tool() {
  local name="$1" pkg="$2" gv bin
  gv="$(go env GOVERSION 2>/dev/null)"; [ -n "$gv" ] || { finding "${GATE_NAME:-tools}" GO_NOT_AVAILABLE "go"; return 1; }
  bin="${GATES_TOOL_CACHE:-$HOME/.cache/sapf-gates}/$gv"; mkdir -p "$bin"
  if [ ! -x "$bin/$name" ]; then
    info "building $name ($pkg) with $gv"
    ( cd "$bin" && GOBIN="$bin" GOTOOLCHAIN="$gv" GOFLAGS=-mod=mod go install "$pkg" >"$bin/$name.build.log" 2>&1 ) || { finding "${GATE_NAME:-tools}" TOOL_BUILD_FAILED "$name@$gv"; return 1; }
  fi
  TOOLBIN="$bin/$name"
}
GATE_STATICCHECK="honnef.co/go/tools/cmd/staticcheck@v0.8.2"
GATE_DEADCODE="golang.org/x/tools/cmd/deadcode@v0.54.0"
GATE_GOLICENSES="github.com/google/go-licenses/v2@v2.0.1"
GATE_GOVULNCHECK="golang.org/x/vuln/cmd/govulncheck@v1.11.0"

BABU_FORBIDDEN_A='(^|[^@])babuilyas([^/]|$)'
BABU_FORBIDDEN_B='(^|[^@])babuilyas/'
SAPFEVER_FORBIDDEN_C='(^|[^A-Za-z0-9.-])sapfever/(($|[^s])|s($|[^a])|sa($|[^p])|sap($|[^f])|sapf($|[^-])|sapf-($|[^c])|sapf-c($|[^l])|sapf-cl($|[^i])|sapf-cli($|[^-])|sapf-cli-($|[^m])|sapf-cli-m($|[^c])|sapf-cli-mc($|[^p])|sapf-cli-mcp[A-Za-z0-9_-])'

# self_skip NAME LOC : the gate's own rule files (scripts/gates/*) necessarily contain the patterns they search for. Skip them for the
# DESCRIPTIVE rules only (denylist, user paths, SDK names, emails). Key/JWT/token/credential rules still scan them, and a private
# denylist file committed there is caught by gate-hygiene (FORBIDDEN_NAME).
self_skip() {
  case "$2" in scripts/gates/*) ;; *) return 1;; esac
  case "$1" in DENYLIST|USER_PATH|SAP_SDK_REF|EMAIL_ADDRESS) return 0;; *) return 1;; esac
}

# tracked_tree DIR : when a gate is run directly (not through run-all.sh) inside a git working copy, scan a snapshot of the TRACKED files only,
# so untracked/ignored build output (build/, out/, dist/) can never fail a tree gate. run-all.sh sets GATES_SNAPSHOT=1 (it already snapshots).
# GATES_ALL_FILES=1 scans the raw directory. The snapshot dir is removed by the gate's EXIT trap via $GATES_SNAP_DIR.
tracked_tree() {   # sets TRACKED_DIR (no subshell, so GATES_SNAP_DIR reaches the caller's EXIT trap)
  local d; d="$(cd "$1" && pwd)" || return 1
  if [ -n "${GATES_SNAPSHOT:-}" ] || [ -n "${GATES_ALL_FILES:-}" ] || [ ! -e "$d/.git" ]; then TRACKED_DIR="$d"; return 0; fi
  GATES_SNAP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/gates-snap.XXXXXX")"; export GATES_SNAP_DIR
  ( cd "$d" && git ls-files -z --cached | while IFS= read -r -d '' f; do [ -e "$f" ] && printf '%s\0' "$f"; done | tar --null -T - -cf - ) | tar -xf - -C "$GATES_SNAP_DIR"
  ln -s "$d/.git" "$GATES_SNAP_DIR/.git"; GATES_SNAPSHOT=1; export GATES_SNAPSHOT
  TRACKED_DIR="$GATES_SNAP_DIR"
}
