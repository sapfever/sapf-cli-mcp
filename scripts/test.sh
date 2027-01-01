#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# test.sh: run vet and the tests without SAP, without the SDK, without network.
# Uses an empty temporary HOME so nothing under your real home is read or written.
set -eu
cd "$(dirname "$0")/.."
home="$(mktemp -d)"
trap 'rm -rf "$home"' EXIT
export HOME="$home" USERPROFILE="$home"
export CGO_ENABLED=0
go vet -tags nosdk ./...
go test -tags nosdk -count=1 "$@" ./...
