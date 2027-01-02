#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Secret-scan gate. gitleaks + trufflehog (if installed) + custom regex set + denylist.
# Usage: gate-secrets.sh [--tree DIR] [--history] [--artifacts DIR]   (default: --tree . --history if DIR is a git repo)
# Output: finding type + path:line only. Matched values are never printed.
set -u
. "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
TREE="."; HISTORY=auto; ARTS=""
while [ $# -gt 0 ]; do case "$1" in
  --tree) TREE="$2"; shift 2;; --history) HISTORY=1; shift;; --no-history) HISTORY=0; shift;; --artifacts) ARTS="$2"; shift 2;;
  *) echo "unknown arg $1" >&2; exit 2;; esac; done
tracked_tree "$TREE" || exit 2; TREE="$TRACKED_DIR"
cd "$TREE" || exit 2
[ "$HISTORY" = auto ] && { [ -d .git ] && HISTORY=1 || HISTORY=0; }
TMP="$(mktemp -d -t gates-sec.XXXXXX)"; trap 'rm -rf "$TMP" "${GATES_SNAP_DIR:-}"' EXIT
GCFG="$GATES_DIR/gitleaks.toml"; GLARGS=(--no-banner); [ -f "$GCFG" ] && GLARGS+=(--config "$GCFG")

# 1. custom regex on tree (path:line only)
info "custom regex scan (tree)"
while IFS=$'\t' read -r name re; do
  case "$name" in ''|\#*) continue;; esac
  grep -rInE "${EXCL[@]}" -e "$re" . 2>/dev/null | awk -F: '{print $1":"$2}' | sed 's#^\./##' | sort -u | while read -r loc; do
    self_skip "$name" "$loc" && continue
    finding secrets "$name" "$loc"; done
done <"$GATES_DIR/patterns.tsv"

# 2. denylist (public subset + private extras)
info "denylist scan (tree)"
build_denylist "$TMP/deny"
n=0; while IFS=$'\t' read -r dl cs re; do n=$((n+1))
  if [ "$cs" = CS ]; then gf=-rInE; else gf=-rInEi; fi
  grep $gf "${EXCL[@]}" -e "$re" . 2>/dev/null | awk -F: '{print $1":"$2}' | sed 's#^\./##' | sort -u | while read -r loc; do
    self_skip DENYLIST "$loc" && continue
    finding denylist "$dl" "$loc"; done
done <"$TMP/deny"
info "denylist: $n pattern(s) applied (public subset + private extras if provided)"

# 3. history: removed/forbidden file types and custom regex on added lines
if [ "$HISTORY" = 1 ]; then
  info "history scan (all refs)"
  git rev-list --objects --all 2>/dev/null | awk 'NF>1{ $1=""; sub(/^ /,""); print }' | sort -u \
    | grep -iE '(\.(pem|jwt|key|p12|pfx|pse|zip|gz|tgz|so|dll|dylib|a|lib|log|test|abap)$|SIGNATURE\.SMF|sapnwrfc\.h|sapucrfc\.h|(^|/)nwrfcsdk/|\.env$)' \
    | while read -r p; do
        # framework ABAP listed in the manifest (any revision) is allowed in history too; its CURRENT hash is verified by gate-hygiene
        if [ -f "${GATES_ABAP_MANIFEST:-$GATES_DIR/abap-framework-manifest.txt}" ] && grep -vE '^[[:space:]]*(#|$)' "${GATES_ABAP_MANIFEST:-$GATES_DIR/abap-framework-manifest.txt}" | grep -qE "[[:space:]]$(printf '%s' "$p" | sed 's/[.[\*^$/]/\\&/g')\$"; then continue; fi
        finding history FORBIDDEN_FILE_IN_HISTORY "$p"; done
  while IFS=$'\t' read -r name re; do
    case "$name" in ''|\#*) continue;; esac
    git log --all --no-color --no-textconv -p -G"$re" --pretty=format:'@@C %h' 2>/dev/null \
      | GRE="$re" awk '/^@@C /{c=$2;next} /^\+\+\+ /{f=substr($0,7);ln=0;next} /^@@ /{ if(match($0,/\+[0-9]+/)) ln=substr($0,RSTART+1,RLENGTH-1)-1; next} /^\+/{ln++; if(substr($0,2) ~ ENVIRON["GRE"]) print c":"f":"ln}' \
      | sort -u | head -200 | while read -r loc; do self_skip "$name" "${loc#*:}" && continue; finding history "$name" "$loc"; done
  done < <(grep -vE '^(#|$)' "$GATES_DIR/patterns.tsv" | grep -vE '^(EMAIL_ADDRESS|PEM_BLOCK)')
  while IFS=$'\t' read -r dl cs re; do
    if [ "$cs" = CS ]; then gi=""; else gi="-i"; fi
    git log --all --no-color --no-textconv -p -G"$re" $gi --pretty=format:'@@C %h' 2>/dev/null \
      | GRE="$re" GCS="$cs" awk '/^@@C /{c=$2;next} /^\+\+\+ /{f=substr($0,7);next} /^\+/{ l=substr($0,2); r=ENVIRON["GRE"]; if(ENVIRON["GCS"]=="CS"){ if(l ~ r) print c":"f } else { if(tolower(l) ~ tolower(r)) print c":"f } }' \
      | sort -u | head -100 | while read -r loc; do self_skip DENYLIST "${loc#*:}" && continue; finding history "$dl" "$loc"; done
  done <"$TMP/deny"
fi

# 4. gitleaks
if need_tool gitleaks 0; then
  info "gitleaks (dir)"
  gitleaks dir "${GLARGS[@]}" --redact --report-format json --report-path "$TMP/gl-tree.json" . >/dev/null 2>&1
  [ -s "$TMP/gl-tree.json" ] && command -v python3 >/dev/null && python3 -I - "$TMP/gl-tree.json" <<'PY' | while read -r t loc; do finding secrets "gitleaks:$t" "$loc"; done
import json,sys
for r in json.load(open(sys.argv[1])) or []: print(r.get("RuleID","?"), "%s:%s"%(r.get("File","?").lstrip("./"),r.get("StartLine","?")))
PY
  if [ "$HISTORY" = 1 ]; then
    info "gitleaks (git history)"
    gitleaks git "${GLARGS[@]}" --redact --log-opts="--all" --report-format json --report-path "$TMP/gl-hist.json" . >/dev/null 2>&1
    [ -s "$TMP/gl-hist.json" ] && python3 -I - "$TMP/gl-hist.json" <<'PY' | while read -r t loc; do finding history "gitleaks:$t" "$loc"; done
import json,sys
for r in json.load(open(sys.argv[1])) or []: print(r.get("RuleID","?"), "%s:%s:%s"%(r.get("Commit","?")[:8],r.get("File","?"),r.get("StartLine","?")))
PY
  fi
fi
# 5. trufflehog
if need_tool trufflehog 0; then
  info "trufflehog"
  if [ "$HISTORY" = 1 ]; then th=(git "file://$PWD"); else th=(filesystem .); fi
  trufflehog "${th[@]}" --no-update --json --no-verification 2>/dev/null >"$TMP/th.json"
  python3 -I - "$TMP/th.json" <<'PY' | while read -r t loc; do finding secrets "trufflehog:$t" "$loc"; done
import json,sys
for l in open(sys.argv[1]):
    try: r=json.loads(l)
    except Exception: continue
    if "DetectorName" not in r: continue
    sm=r.get("SourceMetadata",{}).get("Data",{}); d=next(iter(sm.values()),{})
    print(r["DetectorName"].replace(" ","_"), "%s:%s"%(d.get("file","?"),d.get("line","?")))
PY
fi
# 6. release artefacts
if [ -n "$ARTS" ]; then
  info "artefact scan: $ARTS ($(find "$ARTS" -type f 2>/dev/null | wc -l | tr -d ' ') files)"
  # never scan nothing silently: a missing or empty artefact directory is itself a failure
  if [ ! -d "$ARTS" ] || [ -z "$(find "$ARTS" -type f 2>/dev/null | head -1)" ]; then finding artefacts ARTEFACT_DIR_MISSING_OR_EMPTY "$ARTS"; fi
  find "$ARTS" -type f 2>/dev/null | while read -r f; do
    strings -a "$f" 2>/dev/null | grep -qE 'eyJ[A-Za-z0-9_-]{10,}\.eyJ|-----BEGIN ([A-Z0-9]+ )*PRIVATE KEY-----|/Users/[A-Za-z0-9._-]+/|C:\\Users|AKIA[0-9A-Z]{16}' && finding artefacts SECRET_OR_PATH_IN_BINARY "$f"
    while IFS=$'\t' read -r dl cs re; do
      # case handling comes from the rule itself (public rules CI; private rules CI unless prefixed "CS:"), so "PAx" cannot trip a name rule
      # the default store URL is compiled into the client on purpose (the source occurrences are allowlisted by path)
      [ "$dl" = DENY_SAPFEVER_APP_URL ] && continue
      if [ "$cs" = CS ]; then fl=-qE; else fl=-qEi; fi
      strings -a -n 6 "$f" 2>/dev/null | grep $fl -e "$re" && finding artefacts "$dl" "$f"; done <"$TMP/deny"
  done
  if need_tool gitleaks 0; then
    # JSON report so a failure names the rule id and the file inside the artefact set (values are redacted, never printed)
    gitleaks dir --redact --no-banner --max-archive-depth 3 --report-format json --report-path "$TMP/gl-art.json" "$ARTS" >"$TMP/gl-art.log" 2>&1; grc=$?
    if [ "$grc" -ne 0 ]; then
      n_art=0
      if [ -s "$TMP/gl-art.json" ]; then
        python3 -I - "$TMP/gl-art.json" "$ARTS" <<'PY' >"$TMP/gl-art.txt"
import json,sys
arts=sys.argv[2].rstrip("/")+"/"
for r in json.load(open(sys.argv[1])) or []:
    f=r.get("File","?"); f=f[len(arts):] if f.startswith(arts) else f
    print("%s\t%s:%s" % (r.get("RuleID","?"), f, r.get("StartLine","?")))
PY
        while IFS=$'\t' read -r rid loc; do n_art=$((n_art+1)); finding artefacts "gitleaks:$rid" "$loc"; done <"$TMP/gl-art.txt"
      fi
      # non-zero exit without a parsed finding = tool error: fail loudly and show the (redacted) tool output tail
      if [ "$n_art" -eq 0 ]; then finding artefacts "GITLEAKS_ERROR(rc=$grc)" "$ARTS"; tail -5 "$TMP/gl-art.log" >&2; fi
    fi
  fi
fi
n=$(( $(gate_fails secrets) + $(gate_fails denylist) + $(gate_fails history) + $(gate_fails artefacts) + $(gate_fails tools) )); [ "$n" -eq 0 ] && { echo "${GRN}[secrets] PASS${RST}"; exit 0; } || { echo "${RED}[secrets] FAIL: $n finding(s)${RST}"; exit 1; }
