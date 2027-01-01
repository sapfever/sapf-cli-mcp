#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Print candidate manifest lines (sha256 + path) for review. Writes nothing. Usage: gen-abap-manifest.sh <dir>...
set -u
for d in "$@"; do find "$d" -type f \( -name '*.abap' -o -name '*.abap.txt' -o -name '*.txt' \) | sort | while read -r f; do
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$f"; else shasum -a 256 "$f"; fi; done; done
