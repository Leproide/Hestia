#!/usr/bin/env bash
# Hestia - one-step download, verification and guided installation.
# Copyright (C) 2026 Leproide
# Author: https://github.com/Leproide
#
# This program is free software: you can redistribute it and/or modify
# it under the terms of the GNU General Public License as published by
# the Free Software Foundation, either version 3 of the License, or
# (at your option) any later version.
#
# This program is distributed in the hope that it will be useful,
# but WITHOUT ANY WARRANTY; without even the implied warranty of
# MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
# GNU General Public License for more details.
#
# You should have received a copy of the GNU General Public License
# along with this program. If not, see <https://www.gnu.org/licenses/>.
#
# SPDX-License-Identifier: GPL-3.0-or-later
#
# Usage (as root, on the server):
#
#   curl -fsSLO https://github.com/Leproide/Hestia/releases/latest/download/get-hestia.sh
#   sudo bash get-hestia.sh
#
# The copy attached to each release has the version and the publisher's
# public key filled in (below). It downloads that release over HTTPS,
# checks the Ed25519 signature and every SHA-256 with openssl/sha256sum
# BEFORE running anything from the package, then starts the guided
# installer. Any option is passed on to install.sh (see install.sh --help),
# e.g. sudo bash get-hestia.sh --domain lists.example.org --email me@example.org
#
# Options handled here (before the install.sh options):
#   --pubkey FILE   trust this update.pub instead of the embedded key
#   --version X.Y.Z install that release instead of the embedded/latest one

set -Eeuo pipefail
umask 077

# ---- filled in by scripts/build-package.sh for the release asset --------
HESTIA_REPO="https://github.com/Leproide/Hestia"
HESTIA_VERSION=""
HESTIA_PUB=""
# -------------------------------------------------------------------------

c_bold=$'\e[1m' c_red=$'\e[31m' c_off=$'\e[0m'
[[ -t 1 ]] || { c_bold="" c_red="" c_off=""; }
die()  { printf '%sERROR:%s %s\n' "$c_red" "$c_off" "$*" >&2; exit 1; }
info() { printf '    %s\n' "$*"; }
step() { printf '\n%s==> %s%s\n' "$c_bold" "$*" "$c_off"; }

pubfile="" pass=()
while [[ $# -gt 0 ]]; do
  case "$1" in
    --pubkey) [[ -f "${2:-}" ]] || die "--pubkey: file not found"; pubfile="$(realpath "$2")"; shift 2 ;;
    --version) HESTIA_VERSION="${2:-}"; shift 2 ;;
    *) pass+=("$1"); shift ;;
  esac
done

[[ $EUID -eq 0 ]] || die "run as root: sudo bash $0"
[[ "$HESTIA_REPO" =~ ^https://github\.com/[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$ ]] || die "unsupported repository $HESTIA_REPO"

step "Preparing"
need=()
for c in curl unzip openssl sha256sum base64; do command -v "$c" >/dev/null || need+=("$c"); done
if (( ${#need[@]} )); then
  pkgs=(curl unzip openssl ca-certificates)
  info "missing tools: ${need[*]} (installing ${pkgs[*]})"
  if command -v apt-get >/dev/null; then
    DEBIAN_FRONTEND=noninteractive apt-get update -q && DEBIAN_FRONTEND=noninteractive apt-get install -y -q "${pkgs[@]}"
  elif command -v dnf >/dev/null; then
    dnf install -y -q "${pkgs[@]}"
  else
    die "install ${need[*]} and run this script again"
  fi
fi

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
dl() { curl -fsSL --proto '=https' --tlsv1.2 --retry 3 --max-time 600 -o "$2" "$1"; }

# Trusted key: --pubkey, else the one embedded in this script.
if [[ -n "$pubfile" ]]; then
  cp "$pubfile" "$work/update.pub"
elif [[ -n "$HESTIA_PUB" ]]; then
  printf '%s\n' "$HESTIA_PUB" > "$work/update.pub"
else
  die "no publisher key in this copy of the script: download get-hestia.sh from the release page, or pass --pubkey update.pub"
fi
b64="$(awk '$1=="hestia-update-pub-v1"{print $2; exit}' "$work/update.pub")"
[[ -n "$b64" ]] || die "the key file contains no Hestia public key"
keyid="$(printf '%s' "$b64" | base64 -d 2>/dev/null | sha256sum | cut -c1-16)"
{ printf '\x30\x2a\x30\x05\x06\x03\x2b\x65\x70\x03\x21\x00'; printf '%s' "$b64" | base64 -d; } > "$work/pub.der"
openssl pkey -pubin -inform DER -in "$work/pub.der" -out "$work/pub.pem" 2>/dev/null || die "invalid public key"

if [[ -z "$HESTIA_VERSION" ]]; then
  api="https://api.github.com/repos/${HESTIA_REPO#https://github.com/}/releases/latest"
  dl "$api" "$work/latest.json" || die "cannot read the latest release from $api"
  HESTIA_VERSION="$(sed -nE 's/.*"tag_name": *"v?([0-9]+\.[0-9]+\.[0-9]+)".*/\1/p' "$work/latest.json" | head -n1)"
fi
[[ "$HESTIA_VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "invalid version '$HESTIA_VERSION'"

step "Downloading Hestia $HESTIA_VERSION"
zip="$work/hestia-$HESTIA_VERSION.zip"
dl "$HESTIA_REPO/releases/download/v$HESTIA_VERSION/hestia-$HESTIA_VERSION.zip" "$zip" || die "download failed"
info "$(sha256sum "$zip" | cut -c1-64)  hestia-$HESTIA_VERSION.zip"

step "Verifying the package (key $keyid)"
pkg="$work/pkg"; mkdir -p "$pkg"
unzip -q "$zip" -d "$pkg" || die "the archive is damaged"
[[ -f "$pkg/manifest.json" && -f "$pkg/manifest.sig" ]] || die "the package is not signed"
sed -nE 's/.*"sig":"([A-Za-z0-9+\/=]+)".*/\1/p' "$pkg/manifest.sig" | base64 -d > "$work/sig" 2>/dev/null || die "manifest.sig unreadable"
[[ $(stat -c %s "$work/sig") -eq 64 ]] || die "manifest.sig unreadable"
openssl pkeyutl -verify -pubin -inkey "$work/pub.pem" -rawin -in "$pkg/manifest.json" -sigfile "$work/sig" >/dev/null 2>&1 \
  || die "SIGNATURE NOT VALID: do not install this package"
info "signature: valid"
awk -F'"' '/"path":/{p=$4} /"sha256":/{print $4"  "p}' "$pkg/manifest.json" > "$work/sums"
[[ -s "$work/sums" ]] || die "manifest lists no files"
( cd "$pkg" && sha256sum --quiet --strict -c "$work/sums" ) || die "checksum mismatch: the package is damaged or modified"
# Nothing outside the signed list may be present (it would run unverified).
( cd "$pkg" && find . -type f ! -name manifest.json ! -name manifest.sig | sed 's|^\./||' | sort ) > "$work/have"
awk '{print $2}' "$work/sums" | sort > "$work/want"
cmp -s "$work/have" "$work/want" || die "the package contains files that are not in the signed manifest"
grep -qE "\"version\": \"$HESTIA_VERSION\"" "$pkg/manifest.json" || die "the package is not version $HESTIA_VERSION"
info "checksums: OK"

cp "$work/update.pub" "$pkg/.trusted.pub"
step "Starting the installer"
# install.sh re-checks the signature with the same key and pins it in
# /etc/hestia/update.pub for future web updates from $HESTIA_REPO.
bash "$pkg/install.sh" --pubkey "$pkg/.trusted.pub" "${pass[@]}"
