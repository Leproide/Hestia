#!/usr/bin/env bash
# Hestia - build a release package (server binaries for amd64/arm64/armv7,
# installer, docs) and sign it.
# Copyright (C) 2026 Leproide
# Author: https://github.com/Leproide
# SPDX-License-Identifier: GPL-3.0-or-later
#
# Usage: scripts/build-package.sh [--key update.key] [--notes FILE] [--skip-tests]
#   --key    sign with this private key (hestia-sign keygen); without it the
#            package is UNSIGNED: the installer accepts it with
#            --allow-unsigned, the web updater never does.
# Output: dist/hestia-X.Y.Z.zip, dist/hestia-X.Y.Z.zip.sha256 and
#         dist/tools/hestia-sign-{linux-amd64,windows-amd64.exe}
set -Eeuo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
key="" notes="" tests=1
while [[ $# -gt 0 ]]; do
  case "$1" in
    --key) key="$(realpath "$2")"; shift 2 ;;
    --notes) notes="$(realpath "$2")"; shift 2 ;;
    --skip-tests) tests=0; shift ;;
    *) echo "unknown option $1" >&2; exit 2 ;;
  esac
done

GO="${GO:-}"
if [[ -z "$GO" ]]; then
  if command -v go >/dev/null 2>&1; then GO="$(command -v go)"
  else GO="$(ls -1d /opt/go*/bin/go 2>/dev/null | sort -V | tail -n1 || true)"; fi
fi
[[ -n "$GO" && -x "$GO" ]] || { echo "Go toolchain not found (set GO=/path/to/go)" >&2; exit 1; }
minor="$(sed -E 's/^go1\.([0-9]+).*/\1/' <<<"$("$GO" env GOVERSION)")"
[[ "$minor" =~ ^[0-9]+$ ]] && (( minor >= 24 )) || { echo "Go >= 1.24 required" >&2; exit 1; }

cd "$repo/server"
version="$(sed -nE 's/^var Version = "([0-9]+\.[0-9]+\.[0-9]+)"$/\1/p' internal/version/version.go)"
[[ -n "$version" ]] || { echo "cannot read version from internal/version/version.go" >&2; exit 1; }
echo "Hestia $version with $("$GO" env GOVERSION)"
export GOFLAGS="${GOFLAGS:-} -mod=readonly" CGO_ENABLED=0

"$GO" vet ./...
if (( tests )); then "$GO" test -count=1 ./...; fi

dist="$repo/dist"
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/bin" "$dist/tools"
for t in amd64:amd64: arm64:arm64: armv7:arm:7; do
  IFS=: read -r name goarch goarm <<<"$t"
  echo "building linux/$name"
  GOOS=linux GOARCH="$goarch" GOARM="$goarm" "$GO" build -trimpath -ldflags "-s -w" \
    -o "$stage/bin/hestia-server-linux-$name" ./cmd/hestia-server
done
GOOS=linux GOARCH=amd64 "$GO" build -trimpath -ldflags "-s -w" -o "$dist/tools/hestia-sign-linux-amd64" ./cmd/hestia-sign
GOOS=windows GOARCH=amd64 "$GO" build -trimpath -ldflags "-s -w" -o "$dist/tools/hestia-sign-windows-amd64.exe" ./cmd/hestia-sign
"$GO" build -o "$stage/.signer" ./cmd/hestia-sign
install -m 0755 "$repo/scripts/install.sh" "$stage/install.sh"
cp "$repo/README.md" "$repo/README-ITALIAN.md" "$repo/LICENSE" "$stage/"
signer="$stage/.signer"
mv "$signer" "$dist/tools/.hestia-sign-host"
out="$dist/hestia-$version.zip"
rm -f "$out"
args=(pack -version "$version" -out "$out")
[[ -n "$key" ]] && args+=(-key "$key")
[[ -n "$notes" ]] && args+=(-notes "$notes")
"$dist/tools/.hestia-sign-host" "${args[@]}" "$stage"
rm -f "$dist/tools/.hestia-sign-host"
( cd "$dist" && sha256sum "hestia-$version.zip" > "hestia-$version.zip.sha256" && cat "hestia-$version.zip.sha256" )
