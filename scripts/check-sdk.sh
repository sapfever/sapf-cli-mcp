#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# check-sdk.sh: is the SAP NW RFC SDK ready for an SDK build of sapf-cli?
#
# The SDK is not part of this project and is not downloaded by it. Download it
# yourself from SAP (an S-user is required) and unpack it. SAPNWRFC_HOME must
# point at the folder that contains include/sapnwrfc.h and lib/.
#
# Exit 0: ready. Exit 1: not ready (the message says why and how to fix it).
# Exit 2: usage. Prints one of four results: OK, NOT SET, WRONG FOLDER, WRONG ARCH.
set -u

target_arch() {
  case "$(go env GOARCH 2>/dev/null || uname -m)" in
    amd64|x86_64) echo x86_64 ;;
    arm64|aarch64) echo arm64 ;;
    *) echo "$(uname -m)" ;;
  esac
}

fail() { # fail <result> <message...>
  local r="$1"; shift
  echo "SDK check: $r" >&2
  printf '%s\n' "$@" >&2
  exit 1
}

sdk_hint() {
  echo "No SDK? You can still build and run with: make build-nosdk   (HTTP and mock mode, no SAP NW RFC SDK needed)"
}

if [ -z "${SAPNWRFC_HOME:-}" ]; then
  fail "NOT SET" \
    "SAP NW RFC SDK not found. Set SAPNWRFC_HOME to the SDK folder (it must contain include/sapnwrfc.h)." \
    "Download the SDK yourself from SAP (S-user required); this project cannot distribute it." \
    "Example:  export SAPNWRFC_HOME=/usr/local/sap/nwrfcsdk" \
    "See docs/install-sdk.md. $(sdk_hint)"
fi

if [ ! -f "$SAPNWRFC_HOME/include/sapnwrfc.h" ]; then
  extra=""
  if [ -f "$SAPNWRFC_HOME/nwrfcsdk/include/sapnwrfc.h" ]; then
    extra="Found it one level down. Use:  export SAPNWRFC_HOME=\"$SAPNWRFC_HOME/nwrfcsdk\""
  fi
  fail "WRONG FOLDER" \
    "SAPNWRFC_HOME=$SAPNWRFC_HOME has no include/sapnwrfc.h." \
    "${extra:-Point SAPNWRFC_HOME at the folder that contains include/ and lib/ (usually the unpacked 'nwrfcsdk' folder).}" \
    "See docs/install-sdk.md. $(sdk_hint)"
fi

lib=""
for c in "$SAPNWRFC_HOME"/lib/libsapnwrfc.so "$SAPNWRFC_HOME"/lib/libsapnwrfc.dylib; do
  [ -f "$c" ] && lib="$c" && break
done
if [ -z "$lib" ]; then
  fail "WRONG FOLDER" \
    "SAPNWRFC_HOME=$SAPNWRFC_HOME has include/sapnwrfc.h but no lib/libsapnwrfc.so or lib/libsapnwrfc.dylib." \
    "The SDK archive may be incomplete. Unpack the full SDK again. See docs/install-sdk.md." \
    "$(sdk_hint)"
fi

want="$(target_arch)"
desc="$(file -L "$lib" 2>/dev/null || true)"
have=""
case "$desc" in
  *arm64*|*aarch64*) have=arm64 ;;
  *x86_64*|*x86-64*) have=x86_64 ;;
esac
if [ -n "$have" ] && [ "$have" != "$want" ]; then
  hint="Download the SDK for $want, or build for $have (GOARCH)."
  if [ "$(uname -s)" = "Darwin" ] && [ "$have" = "x86_64" ] && [ "$want" = "arm64" ]; then
    hint="This is an Intel (x86_64) SDK on an Apple-silicon Mac. Either download an arm64 SDK if SAP offers one for your release, or build for Intel under Rosetta:  GOARCH=amd64 make build   (and run the binary under Rosetta). $(sdk_hint)"
  fi
  fail "WRONG ARCH" \
    "The SDK library is $have but this build targets $want ($lib)." \
    "$hint"
fi

echo "SDK check: OK"
echo "  SAPNWRFC_HOME = $SAPNWRFC_HOME"
echo "  library       = $lib ($have)"
exit 0
