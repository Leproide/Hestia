#!/usr/bin/env bash
# Hestia - installer for a new server (and one-time upgrade of 1.x installs).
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
# Easiest: sudo bash get-hestia.sh (downloads, verifies, runs this script).
# From an extracted release package (hestia-X.Y.Z.zip), as root:
#
#   sudo bash install.sh          guided: asks domain, certificate, admin
#   sudo bash install.sh --domain hestia.example.org --email you@example.org --yes
#
# Options
#   --domain NAME        public DNS name (A/AAAA record must point here)
#   --email ADDR         Let's Encrypt contact (optional)
#   --tls MODE           letsencrypt (default) | custom
#   --cert FILE --key FILE   certificate and key for --tls custom
#   --listen ADDR        local API address (default 127.0.0.1:8095)
#   --pubkey FILE        trusted update key (default: update.pub in the package)
#   --repo-url URL       release repository for update checks
#                        (default: the repository the package was built for)
#   --no-update-check    do not configure the daily update check
#   --restore FILE       restore an exported archive instead of creating
#                        the first administrator (server migration)
#   --adopt              upgrade an existing Hestia 1.x installation
#   --repair             re-run the system configuration of an install
#   --allow-unsigned     accept a package without a valid signature
#   --lang en|it         language of the guided setup (default: asked)
#   --yes                no questions: needs --domain (and --restore or a
#                        terminal for the first administrator)
#
# The script is idempotent: an interrupted run can simply be started again.
# It never overwrites existing data: an existing installation is refused
# (updates go through the web UI) unless --adopt / --repair is given.
#
# Most of the work is done by hestia-server itself (system configure/apply,
# setup, import, adopt), the same code used by the web updater, so there is
# a single implementation of paths, units, nginx site and migrations.

set -Eeuo pipefail
umask 022

# HESTIA_TEST_ROOT redirects every path into a scratch directory; it exists
# only for the automated installer test.
ROOT="${HESTIA_TEST_ROOT:-}"
export HESTIA_TEST_ROOT="$ROOT"
PKG="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

DOMAIN="" EMAIL="" TLS="letsencrypt" CERT="" KEY="" LISTEN="127.0.0.1:8095"
# Release repository for update checks; build-package.sh --repo rewrites it.
DEFAULT_REPO="https://github.com/Leproide/Hestia"
PUBKEY="" REPO="$DEFAULT_REPO" RESTORE="" ADOPT=0 REPAIR=0 ALLOW_UNSIGNED=0 YES=0
UI_LANG=""

c_bold=$'\e[1m' c_red=$'\e[31m' c_green=$'\e[32m' c_yellow=$'\e[33m' c_off=$'\e[0m'
[[ -t 1 ]] || { c_bold="" c_red="" c_green="" c_yellow="" c_off=""; }
step() { printf '\n%s==> %s%s\n' "$c_bold" "$*" "$c_off"; }
info() { printf '    %s\n' "$*"; }
warn() { printf '%sWARNING:%s %s\n' "$c_yellow" "$c_off" "$*" >&2; }
die()  { printf '%sERROR:%s %s\n' "$c_red" "$c_off" "$*" >&2; exit 1; }
trap 'rc=$?; printf "%sERROR:%s step failed (line %s). Fix the cause and run the installer again: completed steps are skipped.\n" "$c_red" "$c_off" "$LINENO" >&2; exit $rc' ERR
# Temporary files (pairing QR, signature checks) never outlive the script.
TMPD="$(mktemp -d)"
chmod 0700 "$TMPD"
trap 'rm -rf "$TMPD"' EXIT

usage() { sed -n '21,44p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'; exit 2; }

while [[ $# -gt 0 ]]; do
  case "$1" in
    --domain) DOMAIN="${2,,}"; shift 2 ;;
    --email) EMAIL="$2"; shift 2 ;;
    --tls) TLS="$2"; shift 2 ;;
    --cert) CERT="$2"; shift 2 ;;
    --key) KEY="$2"; shift 2 ;;
    --listen) LISTEN="$2"; shift 2 ;;
    --pubkey) PUBKEY="$(realpath "$2")"; shift 2 ;;
    --repo-url) REPO="$2"; shift 2 ;;
    --no-update-check) REPO=""; shift ;;
    --restore) RESTORE="$(realpath "$2")"; shift 2 ;;
    --adopt) ADOPT=1; shift ;;
    --repair) REPAIR=1; shift ;;
    --allow-unsigned) ALLOW_UNSIGNED=1; shift ;;
    --lang) UI_LANG="$2"; shift 2 ;;
    --yes|-y) YES=1; shift ;;
    -h|--help) usage ;;
    *) die "unknown option $1 (see --help)" ;;
  esac
done

R() { printf '%s%s' "$ROOT" "$1"; }
# L "english" "italiano": text in the language of the guided setup.
L() { if [[ "$UI_LANG" == it ]]; then printf '%s' "$2"; else printf '%s' "$1"; fi; }
LIB="$(R /usr/local/lib/hestia/hestia-server)"
STATE="$(R /etc/hestia/.installed)"
DATA="$(R /var/lib/hestia/data.json)"

ask() { # ask "question" default -> REPLY
  local q="$1" def="${2:-}"
  if (( YES )) || [[ ! -t 0 ]]; then REPLY="$def"; return; fi
  read -r -p "$q${def:+ [$def]}: " REPLY || true
  REPLY="${REPLY:-$def}"
}
confirm() { # confirm "question" default(y/n)
  local def="${2:-n}"
  if (( YES )) || [[ ! -t 0 ]]; then [[ "$def" == y ]]; return; fi
  local a; read -r -p "$1 [$( [[ $def == y ]] && L Y/n S/n || L y/N s/N )]: " a || true
  a="${a:-$def}"; [[ "${a,,}" == y* || "${a,,}" == s* ]]
}
as_hestia() { # run hestia-server as the service user (keeps the terminal)
  if [[ -n "$ROOT" ]]; then "$LIB" "$@"; else runuser -u hestia -- "$LIB" "$@"; fi
}

# ---------------------------------------------------------------- checks --
step "Checking the system"
[[ $EUID -eq 0 ]] || die "run as root (sudo ./install.sh ...)"
command -v systemctl >/dev/null || die "systemd is required"
[[ -n "$ROOT" || -d /run/systemd/system ]] || die "systemd is not running on this machine"
[[ -r /etc/os-release ]] || die "/etc/os-release missing: unsupported system"
# shellcheck disable=SC1091
. /etc/os-release
PM=""
case " ${ID:-} ${ID_LIKE:-} " in
  *" debian "*|*" ubuntu "*|*" raspbian "*) PM=apt ;;
  *" fedora "*|*" rhel "*|*" centos "*|*" rocky "*|*" almalinux "*) PM=dnf ;;
  *) die "unsupported distribution ${PRETTY_NAME:-$ID} (Debian/Ubuntu/Raspberry Pi OS or Fedora/RHEL family)" ;;
esac
info "${PRETTY_NAME:-$ID} ($PM)"
case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  armv7l|armv8l) ARCH=armv7 ;;
  *) die "unsupported CPU $(uname -m) (amd64, arm64, armv7)" ;;
esac
BIN="$PKG/bin/hestia-server-linux-$ARCH"
[[ -f "$BIN" ]] || die "$BIN not found: run this script from an extracted release package (scripts/build-package.sh builds one)"

# Package authenticity, checked with system tools only (openssl, sha256sum)
# BEFORE any packaged binary runs. Note: this script is itself part of the
# package; verify the ZIP first as described in the README.
verify_package() {
  local man="$PKG/manifest.json" sig="$PKG/manifest.sig" ok=0
  [[ -f "$man" ]] || die "manifest.json missing: not a Hestia package"
  if [[ -n "$PUBKEY" && ( -f "$sig" || $ALLOW_UNSIGNED -eq 0 ) ]]; then
    [[ -f "$sig" ]] || die "the package is not signed (use --allow-unsigned only for a package you built yourself)"
    command -v openssl >/dev/null || die "openssl is required to check the signature"
    sed -nE 's/.*"sig":"([A-Za-z0-9+\/=]+)".*/\1/p' "$sig" | base64 -d > "$TMPD/sig" 2>/dev/null || die "manifest.sig unreadable"
    [[ $(stat -c %s "$TMPD/sig") -eq 64 ]] || die "manifest.sig unreadable"
    local hdr b64 n=0
    while read -r hdr b64; do
      [[ "$hdr" == hestia-update-pub-v1 ]] || continue
      n=$((n + 1))
      # Ed25519 SubjectPublicKeyInfo = fixed 12-byte prefix + 32-byte key.
      { printf '\x30\x2a\x30\x05\x06\x03\x2b\x65\x70\x03\x21\x00'; printf '%s' "$b64" | base64 -d; } > "$TMPD/pub.der" 2>/dev/null || continue
      openssl pkey -pubin -inform DER -in "$TMPD/pub.der" -out "$TMPD/pub.pem" 2>/dev/null || continue
      if openssl pkeyutl -verify -pubin -inkey "$TMPD/pub.pem" -rawin -in "$man" -sigfile "$TMPD/sig" >/dev/null 2>&1; then
        ok=1; break
      fi
    done < <(grep -v '^[[:space:]]*#' "$PUBKEY")
    (( n > 0 )) || die "$PUBKEY contains no Hestia public key"
    (( ok )) || die "SIGNATURE NOT VALID for the given key: do not install this package"
    info "signature: valid ($(basename "$PUBKEY"))"
  elif (( ALLOW_UNSIGNED )); then
    warn "installing WITHOUT checking a signature (--allow-unsigned): only for packages you built yourself"
    if (( ! YES )) && [[ -t 0 ]]; then
      read -r -p "Type 'unsigned' to continue: " a || true
      [[ "$a" == unsigned ]] || die "aborted"
    fi
  else
    die "pass --pubkey update.pub to check the package signature (or --allow-unsigned for a package you built yourself)"
  fi
  # Every file listed in the (authenticated) manifest must match.
  awk -F'"' '/"path":/{p=$4} /"sha256":/{print $4"  "p}' "$man" > "$TMPD/sums"
  [[ -s "$TMPD/sums" ]] || die "manifest lists no files"
  ( cd "$PKG" && sha256sum --quiet --strict -c "$TMPD/sums" ) || die "checksum mismatch: the package is damaged or modified"
  grep -q "bin/hestia-server-linux-$ARCH\$" "$TMPD/sums" || die "the binary for $ARCH is not listed in the manifest"
  info "checksums: OK"
}
# No --pubkey: use the publisher key shipped in the package (trust on first
# use: it is pinned in /etc/hestia/update.pub and every later web update
# must be signed with it). get-hestia.sh passes its own embedded key.
BUNDLED=0
if [[ -z "$PUBKEY" && -f "$PKG/update.pub" && $ALLOW_UNSIGNED -eq 0 ]]; then
  PUBKEY="$PKG/update.pub"; BUNDLED=1
fi
verify_package
if (( BUNDLED )); then
  kid="$(awk '$1=="hestia-update-pub-v1"{print $2; exit}' "$PUBKEY" | base64 -d | sha256sum | cut -c1-16)"
  info "publisher key $kid (shipped in the package: compare it with the README of $REPO for an independent check)"
fi
chmod 0755 "$BIN"
"$BIN" version >/dev/null || die "the $ARCH binary does not run on this machine"
VERSION="$("$BIN" version | awk '{print $2}')"
mver="$(sed -nE 's/^  "version": "([0-9.]+)",$/\1/p' "$PKG/manifest.json")"
[[ "$VERSION" == "$mver" ]] || die "binary version $VERSION does not match the manifest ($mver)"
info "Hestia $VERSION, $ARCH"

# ------------------------------------------------- existing installation --
legacy=0
if [[ -f "$STATE" ]]; then
  if (( REPAIR )); then
    step "Repairing the existing installation"
    "$LIB" system apply --start
    "$LIB" version
    exit 0
  fi
  die "Hestia $(cat "$STATE") is already installed. Updates are done from the web UI (Admin > System); use --repair to re-apply the system configuration."
fi
if [[ -f "$DATA" || -f "$(R /usr/local/bin/hestia-server)" ]] && [[ ! -f "$(R /etc/hestia/system.json)" ]]; then
  legacy=1
fi
if (( legacy )) && (( ! ADOPT )); then
  die "an existing Hestia installation was found ($(R /var/lib/hestia)). To upgrade it run: ./install.sh --adopt --domain <its domain> [--pubkey update.pub]"
fi
if (( ADOPT )); then
  (( legacy )) || die "--adopt: no Hestia 1.x installation found"
  [[ -n "$DOMAIN" ]] || die "--adopt needs --domain (the name the existing site answers on)"
  step "Upgrading the existing installation to $VERSION (backup, rollback on failure)"
  adopt_args=(adopt --domain "$DOMAIN")
  [[ -n "$PUBKEY" ]] && adopt_args+=(--pubkey "$PUBKEY")
  [[ -n "$REPO" ]] && adopt_args+=(--repo-url "$REPO")
  "$BIN" "${adopt_args[@]}"
  echo "$VERSION" > "$STATE"
  step "Done"
  info "Web UI: https://$DOMAIN"
  info "Apps must be paired again: Settings > Sessions and devices > Pair a device."
  exit 0
fi

# ---------------------------------------------------------- parameters --
WIZARD=0
if [[ -z "$DOMAIN" ]]; then
  (( ! YES )) && [[ -t 0 ]] || die "--domain is required when there is no terminal (or with --yes)"
  WIZARD=1
  if [[ -z "$UI_LANG" ]]; then
    ask "Language / Lingua: 1 = English, 2 = Italiano" "$( [[ "${LANG:-}" == it* ]] && echo 2 || echo 1 )"
    [[ "$REPLY" == 2 || "${REPLY,,}" == it* ]] && UI_LANG=it || UI_LANG=en
  fi
  step "$(L "Guided setup" "Installazione guidata")"
  info "$(L "A few questions; press Enter to accept the value in [brackets]." "Poche domande; premi Invio per accettare il valore tra [parentesi].")"
  info "$(L "Before starting: a DNS name (e.g. lists.example.org) must point to this server," "Prima di iniziare: un nome DNS (es. liste.example.org) deve puntare a questo server")"
  info "$(L "and ports 80 and 443 must be reachable from the Internet for a free certificate." "e le porte 80 e 443 devono essere raggiungibili da Internet per il certificato gratuito.")"
  while :; do
    ask "$(L "1/4  Address of this server (DNS name)" "1/4  Indirizzo di questo server (nome DNS)")"; DOMAIN="${REPLY,,}"
    [[ "$DOMAIN" =~ ^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$ ]] && break
    warn "$(L "'$DOMAIN' is not a valid DNS name (example: lists.example.org)" "'$DOMAIN' non è un nome DNS valido (esempio: liste.example.org)")"
  done
  if [[ -z "$CERT" ]]; then
    ask "$(L "2/4  Certificate: 1 = free automatic (Let's Encrypt), 2 = my own files" "2/4  Certificato: 1 = gratuito automatico (Let's Encrypt), 2 = file miei")" 1
    if [[ "$REPLY" == 2 ]]; then
      TLS=custom
      ask "$(L "     Certificate file (fullchain .pem)" "     File del certificato (fullchain .pem)")"; CERT="$REPLY"
      ask "$(L "     Private key file (.pem)" "     File della chiave privata (.pem)")"; KEY="$REPLY"
    else
      ask "$(L "     E-mail for certificate expiry notices (optional)" "     E-mail per gli avvisi di scadenza del certificato (facoltativa)")" "$EMAIL"; EMAIL="$REPLY"
    fi
  fi
  if [[ -z "$RESTORE" ]]; then
    ask "$(L "3/4  New installation, or restore a backup (.hbk)? Enter = new, or the backup file path" "3/4  Installazione nuova o ripristino di un backup (.hbk)? Invio = nuova, oppure il percorso del backup")" ""
    [[ -n "$REPLY" ]] && RESTORE="$(realpath "$REPLY" 2>/dev/null || echo "$REPLY")"
  fi
  if [[ -n "$REPO" ]]; then
    confirm "$(L "4/4  Check $REPO daily for signed updates (installed only when you confirm in the web UI)?" "4/4  Controllare ogni giorno $REPO per aggiornamenti firmati (installati solo quando confermi dal web)?")" y || REPO=""
  fi
  printf '\n'
  info "$(L "Domain:       " "Dominio:      ")$DOMAIN"
  info "$(L "Certificate:  " "Certificato:  ")$([[ $TLS == custom ]] && echo "$(L "own files" "file tuoi") ($CERT)" || echo "Let's Encrypt${EMAIL:+ ($EMAIL)}")"
  info "$(L "Data:         " "Dati:         ")$([[ -n $RESTORE ]] && echo "$(L "restore" "ripristino") $RESTORE" || L "new (you will create the administrator next)" "nuovi (subito dopo crei l'amministratore)")"
  info "$(L "Updates:      " "Aggiornamenti: ")${REPO:-$(L "manual uploads only" "solo caricamento manuale")}"
  confirm "$(L "Proceed?" "Procedo?")" y || die "$(L "aborted: nothing was changed" "annullato: non è stato modificato nulla")"
fi
[[ "$UI_LANG" == it ]] || UI_LANG=en
export HESTIA_LANG="$UI_LANG"
[[ "$DOMAIN" =~ ^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$ ]] || die "invalid domain '$DOMAIN'"
[[ "$LISTEN" =~ ^127\.0\.0\.1:([0-9]{4,5})$ ]] && (( BASH_REMATCH[1] >= 1024 && BASH_REMATCH[1] <= 65535 )) \
  || die "--listen must be 127.0.0.1:PORT with PORT 1024-65535"
case "$TLS" in
  letsencrypt) ;;
  custom) [[ -f "$CERT" && -f "$KEY" ]] || die "--tls custom needs readable --cert and --key files"
          CERT="$(realpath "$CERT")" KEY="$(realpath "$KEY")"
          command -v openssl >/dev/null || die "openssl is required to check the certificate"
          [[ "$(openssl x509 -in "$CERT" -noout -pubkey 2>/dev/null)" == "$(openssl pkey -in "$KEY" -pubout 2>/dev/null)" ]] \
            || die "--cert and --key do not belong together"
          openssl x509 -in "$CERT" -noout -checkend 0 >/dev/null || die "the certificate has expired"
          openssl x509 -in "$CERT" -noout -checkhost "$DOMAIN" 2>/dev/null | grep -q "does match" \
            || die "the certificate is not valid for $DOMAIN" ;;
  *) die "--tls must be letsencrypt or custom" ;;
esac
if [[ -n "$RESTORE" ]]; then [[ -f "$RESTORE" ]] || die "archive $RESTORE not found"; fi
if [[ -n "$REPO" ]]; then
  [[ "$REPO" =~ ^https://[A-Za-z0-9.-]+(:[0-9]+)?/[A-Za-z0-9._-]+/[A-Za-z0-9._-]+(\.git)?/?$ ]] || die "invalid --repo-url '$REPO'"
fi
if [[ -z "$ROOT" && "$TLS" == letsencrypt ]] && ! getent ahosts "$DOMAIN" >/dev/null 2>&1; then
  warn "$(L "$DOMAIN does not resolve yet: Let's Encrypt will fail until its DNS record points to this server" "$DOMAIN non risolve ancora: Let's Encrypt fallirà finché il record DNS non punta a questo server")"
  confirm "$(L "Continue anyway?" "Continuo comunque?")" n || die "$(L "create the DNS record for $DOMAIN and run the installer again" "crea il record DNS per $DOMAIN e rilancia l'installer")"
fi

# --------------------------------------------------------- dependencies --
step "$(L "Dependencies" "Dipendenze")"
need=()
command -v nginx >/dev/null || need+=(nginx)
[[ "$TLS" == letsencrypt ]] && ! command -v certbot >/dev/null && need+=(certbot)
command -v curl >/dev/null || need+=(curl)
[[ -e /etc/ssl/certs/ca-certificates.crt || -e /etc/pki/tls/certs/ca-bundle.crt ]] || need+=(ca-certificates)
command -v runuser >/dev/null || need+=(util-linux)
if [[ ! -e /proc/net/if_inet6 ]]; then
  # Hestia's own site then listens on IPv4 only; other sites are not touched.
  warn "$(L "IPv6 is disabled in this kernel: any nginx site with 'listen [::]:...' (nginx's own default site included) stops nginx from starting. If nginx fails below, remove those [::] lines from the other sites and run the installer again." "IPv6 è disattivato in questo kernel: qualsiasi sito nginx con 'listen [::]:...' (compreso il sito predefinito di nginx) impedisce a nginx di partire. Se più sotto nginx fallisce, togli quelle righe [::] dagli altri siti e rilancia l'installer.")"
fi
if (( ${#need[@]} )); then
  info "missing: ${need[*]}"
  confirm "$(L "Install them with $PM now?" "Li installo ora con $PM?")" y || die "install ${need[*]} and run the installer again"
  if [[ $PM == apt ]]; then
    DEBIAN_FRONTEND=noninteractive apt-get update -q
    DEBIAN_FRONTEND=noninteractive apt-get install -y -q "${need[@]}"
  else
    # RHEL, Rocky, Alma: certbot is in EPEL (Fedora has it in its own repos).
    if [[ " ${need[*]} " == *" certbot "* ]] && ! dnf -q list --available certbot >/dev/null 2>&1; then
      info "$(L "certbot is provided by EPEL on this system: enabling it" "su questo sistema certbot è in EPEL: lo abilito")"
      dnf install -y -q epel-release || die "$(L "cannot enable EPEL: enable it (or install certbot) and run the installer again" "impossibile abilitare EPEL: abilitalo (o installa certbot) e rilancia l'installer")"
    fi
    dnf install -y -q "${need[@]}"
  fi
else
  info "nginx, certbot, curl: present (existing configuration is left untouched)"
fi
# nginx must run (an existing nginx with other sites is fine: Hestia only
# adds its own site file and rate-limit snippet).
if ! systemctl is-active --quiet nginx; then
  systemctl enable --now nginx
fi
# Fedora/RHEL: SELinux blocks nginx from connecting to a local service
# unless httpd_can_network_connect is on (the standard reverse-proxy setting).
if [[ -z "$ROOT" ]] && command -v getenforce >/dev/null && [[ "$(getenforce 2>/dev/null)" == Enforcing ]]; then
  if [[ "$(getsebool httpd_can_network_connect 2>/dev/null | awk '{print $NF}')" != on ]]; then
    info "$(L "SELinux: allowing nginx to reach the local Hestia service (httpd_can_network_connect)" "SELinux: consento a nginx di raggiungere il servizio Hestia locale (httpd_can_network_connect)")"
    setsebool -P httpd_can_network_connect 1 || die "setsebool httpd_can_network_connect failed"
  fi
fi
# firewalld (default on Fedora/RHEL): ports 80 and 443 must be open for the
# certificate and the web UI. Only adds services, never removes rules.
if [[ -z "$ROOT" ]] && systemctl is-active --quiet firewalld 2>/dev/null; then
  fw=()
  for svc in http https; do firewall-cmd --query-service="$svc" >/dev/null 2>&1 || fw+=("$svc"); done
  if (( ${#fw[@]} )); then
    if confirm "$(L "firewalld blocks ${fw[*]}: open them (permanently, default zone)?" "firewalld blocca ${fw[*]}: li apro (in modo permanente, zona predefinita)?")" y; then
      for svc in "${fw[@]}"; do firewall-cmd -q --permanent --add-service="$svc"; done
      firewall-cmd -q --reload
      info "firewalld: ${fw[*]} $(L "open" "aperti")"
    else
      warn "$(L "${fw[*]} still closed in firewalld: the certificate and the web UI will not be reachable" "${fw[*]} ancora chiusi in firewalld: certificato e interfaccia web non saranno raggiungibili")"
    fi
  fi
fi
port="${LISTEN##*:}"
if [[ -z "$ROOT" ]] && ss -ltnH "sport = :$port" 2>/dev/null | grep -q . && ! systemctl is-active --quiet hestia.service; then
  die "port $port is already in use: choose another one with --listen 127.0.0.1:PORT"
fi

# --------------------------------------------------------------- install --
step "$(L "Installing Hestia $VERSION" "Installazione di Hestia $VERSION")"
install -d -m 0755 "$(R /usr/local/lib/hestia)"
install -m 0755 "$BIN" "$LIB.new" && mv -f "$LIB.new" "$LIB"
install -d -m 0750 "$(R /etc/hestia)"
if [[ -n "$PUBKEY" ]]; then
  if [[ -f "$(R /etc/hestia/update.pub)" ]] && ! cmp -s "$PUBKEY" "$(R /etc/hestia/update.pub)"; then
    warn "keeping the existing /etc/hestia/update.pub (different from --pubkey)"
  else
    install -m 0644 "$PUBKEY" "$(R /etc/hestia/update.pub)"
  fi
fi
cfg=(system configure --domain "$DOMAIN" --tls "$TLS" --listen "$LISTEN")
[[ "$TLS" == custom ]] && cfg+=(--cert "$CERT" --key "$KEY")
"$LIB" "${cfg[@]}"
# Service account, directories, units, nginx site (plain HTTP until the
# certificate exists). Same code the web updater runs after every update.
"$LIB" system apply

# -------------------------------------------------------------- TLS cert --
if [[ "$TLS" == letsencrypt ]]; then
  if [[ -f "$(R "/etc/letsencrypt/live/$DOMAIN/fullchain.pem")" ]]; then
    info "certificate for $DOMAIN already present"
  else
    step "Let's Encrypt certificate for $DOMAIN"
    info "uses the webroot challenge: the existing certbot setup and other certificates are not touched"
    le=(certonly --webroot -w "$(R /var/www/acme-hestia)" -d "$DOMAIN" --cert-name "$DOMAIN"
        --non-interactive --agree-tos --deploy-hook "systemctl reload nginx")
    if [[ -n "$EMAIL" ]]; then le+=(-m "$EMAIL"); else le+=(--register-unsafely-without-email); fi
    certbot "${le[@]}" || die "certbot failed: check that $DOMAIN resolves to this server and port 80 is reachable"
  fi
  "$LIB" system apply   # switch the site to HTTPS
fi

# ------------------------------------------------------------------ data --
info_json="$("$LIB" info --data "$DATA")"
users="$(sed -nE 's/.*"users":([0-9]+).*/\1/p' <<<"$info_json")"
if [[ -n "$users" && "$users" -gt 0 ]]; then
  step "$(L "Data already present ($users users): kept" "Dati già presenti ($users utenti): mantenuti")"
elif [[ -n "$RESTORE" ]]; then
  step "$(L "Restoring $RESTORE" "Ripristino di $RESTORE")"
  info "$(L "enter the password chosen when the archive was exported" "inserisci la password scelta quando hai esportato l'archivio")"
  "$LIB" import --archive "$RESTORE" --force
  as_hestia settings --data "$DATA" --public-url "https://$DOMAIN"
else
  step "$(L "First administrator" "Primo amministratore")"
  as_hestia setup --data "$DATA" --public-url "https://$DOMAIN"
  created_admin=1
fi
if [[ -n "$REPO" ]]; then as_hestia settings --data "$DATA" --repo-url "$REPO"; fi

pairfile=""
admin="$("$LIB" info --data "$DATA" | sed -nE 's/.*"admins":\["([^"]+)".*/\1/p')"
if [[ -n "$admin" ]] && confirm "$(L "Show a QR code to pair the Android app of '$admin' now?" "Mostrare ora un QR code per associare l'app Android di '$admin'?")" n; then
  pairfile="$TMPD/pairing.txt"
  install -m 0600 /dev/null "$pairfile"
  as_hestia pairing-code --data "$DATA" --user "$admin" > "$pairfile"
fi

# ----------------------------------------------------------------- start --
step "$(L "Starting the service" "Avvio del servizio")"
"$LIB" system apply --start
ok=0
for _ in $(seq 1 30); do
  if curl -fsS "http://$LISTEN/api/health" 2>/dev/null | grep -q "\"version\":\"$VERSION\""; then ok=1; break; fi
  sleep 1
done
(( ok )) || die "the service did not start with version $VERSION: journalctl -u hestia -n 50"
info "local health check: OK ($VERSION)"
if [[ -z "$ROOT" ]]; then
  # Through nginx on this machine, with the right SNI: proves the TLS
  # virtual host answers for $DOMAIN and proxies to Hestia.
  https_ok=0
  for ca in "" "$CERT"; do
    args=(-fsS --max-time 10 --resolve "$DOMAIN:443:127.0.0.1")
    [[ -n "$ca" ]] && args+=(--cacert "$ca")
    if curl "${args[@]}" "https://$DOMAIN/api/health" 2>/dev/null | grep -q '"status":"ok"'; then https_ok=1; break; fi
  done
  (( https_ok )) || die "https://$DOMAIN (via 127.0.0.1, SNI $DOMAIN) does not reach Hestia: check nginx -t and the certificate"
  info "HTTPS virtual host: OK"
  if ! curl -fsS --max-time 10 "https://$DOMAIN/api/health" >/dev/null 2>&1; then
    warn "https://$DOMAIN is not reachable from this machine via DNS yet (DNS, firewall or NAT?)"
  fi
fi
echo "$VERSION" > "$STATE"

step "$(L "Hestia $VERSION is installed" "Hestia $VERSION è installato")"
if [[ -n "${created_admin:-}" ]]; then
  info "$(L "Web UI:   https://$DOMAIN  (sign in with the administrator you just created)" "Web:      https://$DOMAIN  (accedi con l'amministratore appena creato)")"
else
  info "$(L "Web UI:   https://$DOMAIN  (sign in with your existing account)" "Web:      https://$DOMAIN  (accedi con il tuo account esistente)")"
fi
info "$(L "App:      Settings > Sessions and devices > Pair an app, then scan the QR code with Hestia for Android" "App:      Impostazioni > Sessioni e dispositivi > Associa un'app, poi inquadra il QR code con Hestia per Android")"
info "$(L "Service:  systemctl status hestia      Logs: journalctl -u hestia" "Servizio: systemctl status hestia      Log: journalctl -u hestia")"
if [[ -f "$(R /etc/hestia/update.pub)" ]]; then
  kid="$(awk '$1=="hestia-update-pub-v1"{print $2; exit}' "$(R /etc/hestia/update.pub)" | base64 -d | sha256sum | cut -c1-16)"
  info "$(L "Updates:  web UI > Admin > System, signed packages only (key $kid)${REPO:+, checked daily at $REPO}" "Aggiorn.: web > Admin > Sistema, solo pacchetti firmati (chiave $kid)${REPO:+, controllo giornaliero su $REPO}")"
else
  warn "no update key installed: web updates stay disabled until you copy update.pub to /etc/hestia/update.pub"
fi
info "$(L "Backups:  web UI > Admin > System > Export (encrypted archive)" "Backup:   web > Admin > Sistema > Esporta (archivio cifrato)")"
if [[ -n "$pairfile" ]]; then
  cat "$pairfile"
fi
