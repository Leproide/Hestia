#!/usr/bin/env bash
# Hestia - build the server binary (Linux).
# Copyright (C) 2026 Leproide
# Author: https://github.com/Leproide
# SPDX-License-Identifier: GPL-3.0-or-later
# This program is free software: you can redistribute it and/or modify it under
# the terms of the GNU General Public License as published by the Free Software
# Foundation, either version 3 of the License, or (at your option) any later version.
#
# Usage: scripts/build-server.sh            (run as a normal user, not root)
#   GO=/path/to/go scripts/build-server.sh  to choose the toolchain
# Output: server/dist/hestia-server (static, CGO disabled)
set -euo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo/server"

# Toolchain: $GO, then go in PATH, then the newest /opt/go*/bin/go.
GO="${GO:-}"
if [[ -z "$GO" ]]; then
  if command -v go >/dev/null 2>&1; then
    GO="$(command -v go)"
  else
    GO="$(ls -1d /opt/go*/bin/go 2>/dev/null | sort -V | tail -n1 || true)"
  fi
fi
[[ -n "$GO" && -x "$GO" ]] || { echo "Go toolchain not found (set GO=/path/to/go)" >&2; exit 1; }

ver="$("$GO" env GOVERSION)"          # e.g. go1.27.4
minor="$(sed -E 's/^go1\.([0-9]+).*/\1/' <<<"$ver")"
if [[ ! "$minor" =~ ^[0-9]+$ ]] || (( minor < 24 )); then
  echo "Go >= 1.24 required (found $ver)" >&2; exit 1
fi
echo "Using $GO ($ver)"

version="$(git -C "$repo" describe --tags --always --dirty 2>/dev/null || echo dev)"
# No dependency changes during the build (the module has no third-party deps).
export GOFLAGS="${GOFLAGS:-} -mod=readonly"

"$GO" vet ./...
"$GO" test ./...
mkdir -p dist
CGO_ENABLED=0 "$GO" build -trimpath -ldflags "-s -w -X main.version=${version}" \
  -o dist/hestia-server ./cmd/hestia-server
sha256sum dist/hestia-server
./dist/hestia-server -version
