#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# build.sh [sdk|nosdk]   (default: sdk)
#
#   sdk    builds with the SAP NW RFC SDK (RFC transport). Needs SAPNWRFC_HOME,
#          see scripts/check-sdk.sh and docs/install-sdk.md.
#   nosdk  builds without cgo and without the SDK (HTTP and mock mode only).
#
# Output: build/sapf-cli and build/sapf-mcp-server
set -eu
cd "$(dirname "$0")/.."

mode="${1:-sdk}"
case "$mode" in sdk|nosdk) ;; *) echo "usage: $0 [sdk|nosdk]" >&2; exit 2 ;; esac

version="${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo v0.1.0-dev)}"
commit="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
btime="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
pkg=github.com/sapfever/sapf-cli-mcp/internal/version
ldflags="-X $pkg.Version=$version -X $pkg.Commit=$commit -X $pkg.BuildTime=$btime"

ext=""
[ "$(go env GOOS)" = "windows" ] && ext=".exe"
mkdir -p build

if [ "$mode" = "nosdk" ]; then
  export CGO_ENABLED=0
  tags="-tags nosdk"
else
  ./scripts/check-sdk.sh || exit 1
  export CGO_ENABLED=1
  export CGO_CFLAGS="-I$SAPNWRFC_HOME/include ${CGO_CFLAGS:-}"
  export CGO_LDFLAGS="-L$SAPNWRFC_HOME/lib -Wl,-rpath,$SAPNWRFC_HOME/lib ${CGO_LDFLAGS:-}"
  tags=""
fi

echo "Building $mode ($version, $commit)"
# shellcheck disable=SC2086
go build -trimpath $tags -ldflags "$ldflags" -o "build/sapf-cli$ext" ./cmd/sapf-cli
# shellcheck disable=SC2086
go build -trimpath $tags -ldflags "$ldflags" -o "build/sapf-mcp-server$ext" ./cmd/sapf-mcp-server
echo "Built build/sapf-cli$ext and build/sapf-mcp-server$ext"
