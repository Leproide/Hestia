#!/usr/bin/env bash
# Hestia - install or update the server on Debian (run as root).
# Copyright (C) 2026 Leproide
# Author: https://github.com/Leproide
# SPDX-License-Identifier: GPL-3.0-or-later
# This program is free software: you can redistribute it and/or modify it under
# the terms of the GNU General Public License as published by the Free Software
# Foundation, either version 3 of the License, or (at your option) any later version.
#
# Idempotent: creates the "hestia" system user and directories, installs the
# binary and the systemd unit, keeps an existing /etc/hestia/hestia.env, and
# restarts the service only if it is already enabled.
# It does NOT touch nginx, certbot or the firewall.
#
# Usage: sudo scripts/install-server.sh [path/to/hestia-server]
set -euo pipefail

[[ $EUID -eq 0 ]] || { echo "run as root" >&2; exit 1; }
repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
bin="${1:-$repo/server/dist/hestia-server}"
[[ -f "$bin" ]] || { echo "binary not found: $bin (run scripts/build-server.sh first)" >&2; exit 1; }

if ! id -u hestia >/dev/null 2>&1; then
  useradd --system --home-dir /var/lib/hestia --no-create-home --shell /usr/sbin/nologin hestia
  echo "created user hestia"
fi

install -d -m 0750 -o root -g hestia /etc/hestia
if [[ ! -f /etc/hestia/hestia.env ]]; then
  install -m 0640 -o root -g hestia "$repo/.env.example" /etc/hestia/hestia.env
  echo "installed /etc/hestia/hestia.env"
else
  echo "keeping existing /etc/hestia/hestia.env"
fi
install -d -m 0700 -o hestia -g hestia /var/lib/hestia

# Atomic binary replace (safe while the service runs).
install -m 0755 -o root -g root "$bin" /usr/local/bin/hestia-server.new
mv -f /usr/local/bin/hestia-server.new /usr/local/bin/hestia-server

install -m 0644 -o root -g root "$repo/deploy/hestia.service" /etc/systemd/system/hestia.service
systemctl daemon-reload

if systemctl is-enabled --quiet hestia 2>/dev/null; then
  systemctl restart hestia
  sleep 1
  systemctl --no-pager --lines=5 status hestia || true
else
  echo
  echo "Not started yet. Create the first administrator (interactive), then enable:"
  echo "  runuser -u hestia -- /usr/local/bin/hestia-server -data /var/lib/hestia/data.json -create-admin <username>"
  echo "  systemctl enable --now hestia"
fi
