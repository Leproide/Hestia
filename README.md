# Hestia

**Shared lists for families and small groups** — groceries, take-away orders, pizza night, to-dos — on a server you host yourself. Everyone sees the same list live, ticks items off from the phone or the browser, and only the people you choose can see each list.

Hestia is one small Go server (standard library only) with a built-in web UI, plus an Android app. Named after *Hestia*, the Greek goddess of the hearth.

Italian documentation: [README-ITALIAN.md](README-ITALIAN.md). Release history: [CHANGELOG.md](CHANGELOG.md).

| Web UI (screenshot, demo data) | Android app (**Mockup**, same list) |
|---|---|
| ![Web UI showing the shared list "Weekly groceries" with a note, open and completed items](docs/images/web-list.png) | ![Mockup of the Android app showing the same "Weekly groceries" list](docs/images/android-list-mockup.png) |

![Web UI home: favourite and shared lists with progress and members](docs/images/web-lists.png)

*The web screenshots are real captures with demo data. The Android image is a **mockup** faithful to the app UI: no emulator was available when this README was written.*

## Features

- Lists with checkboxes and notes, drag to reorder, favourites, live updates (no refresh needed).
- Per-list visibility chosen by the owner; per-user permissions (create, share, delete others' lists).
- Accounts created by an administrator (no public sign-up); avatars and colours; light/dark theme; English and Italian.
- **Two-factor authentication** (TOTP) for the web UI, with recovery codes and an optional obligation for everyone.
- **App pairing** with a one-time QR code: the phone never stores a password and can be revoked at any time.
- **Updates from the web UI** with signed packages, automatic backup, data migrations and automatic rollback.
- **Encrypted export/import** of the whole instance, to restore or move the server.
- **Installer** for Debian/Ubuntu/Raspberry Pi OS and Fedora/RHEL (systemd + nginx).

## Quick start (new server)

Requirements: systemd, amd64/arm64/armv7, a DNS name pointing to the server, ports 80/443 reachable (Let's Encrypt) or your own certificate, `openssl`, `unzip`.

1. **Download** from the release page: `hestia-X.Y.Z.zip` and the publisher's public key `update.pub` (obtain the key through a channel you trust, not only from the same download page).
2. **Verify the ZIP before running anything from it** (system tools only, bash):
   ```bash
   mkdir -p hv && unzip -o -q hestia-X.Y.Z.zip manifest.json manifest.sig -d hv
   grep -v '^#' update.pub | awk '{print $2}' | base64 -d > hv/key.raw
   ( printf '\x30\x2a\x30\x05\x06\x03\x2b\x65\x70\x03\x21\x00'; cat hv/key.raw ) | openssl pkey -pubin -inform DER -out hv/pub.pem
   sed -nE 's/.*"sig":"([^"]+)".*/\1/p' hv/manifest.sig | base64 -d > hv/sig
   openssl pkeyutl -verify -pubin -inkey hv/pub.pem -rawin -in hv/manifest.json -sigfile hv/sig   # "Signature Verified Successfully"
   ```
   The signed manifest lists the SHA-256 of every file; the installer re-checks the signature and all hashes with `openssl` and `sha256sum` before executing any packaged binary.
3. **Install** (as root):
   ```bash
   unzip hestia-X.Y.Z.zip -d hestia && cd hestia
   sudo bash install.sh --domain lists.example.org --email you@example.org --pubkey /path/update.pub
   ```
   It installs missing packages (nginx, certbot, curl) after asking, adds its own nginx site next to existing ones (an existing file with the same name that Hestia did not create is never overwritten), obtains the certificate, creates a dedicated system account `hestia`, then asks for the **first administrator** and shows the **2FA QR code in the terminal**; the code from your authenticator app is verified before continuing, followed by the recovery codes. Optionally it prints a pairing QR code for the app. Before declaring success it checks the local health endpoint (exact version) and the HTTPS virtual host through nginx with the right SNI.
   - `--tls custom --cert FILE --key FILE`: own certificate (pair, expiry and host name are checked).
   - `--restore backup.hbk`: restore an exported archive instead of creating the administrator.
   - `--repo-url https://github.com/OWNER/Hestia`: enable the daily update check.
   - Interrupted? Run it again: completed steps are skipped. `--repair` re-applies the system configuration of an installed server.
4. Open `https://lists.example.org`, sign in, then **Settings → Sessions and devices → Pair an app** and scan the QR code with the app.

## Signing key (for whoever publishes packages)

The update key is an Ed25519 pair: `update.key` is **private** (signs packages; keep it offline and never commit it), `update.pub` is **public** (installed on servers as `/etc/hestia/update.pub`; the web UI can never change it).

```bash
# Linux (release asset) — or build it: cd server && go build ./cmd/hestia-sign
chmod +x hestia-sign-linux-amd64
./hestia-sign-linux-amd64 keygen -dir ~/hestia-keys          # creates update.key (0600) + update.pub, never overwrites
./hestia-sign-linux-amd64 id -pub ~/hestia-keys/update.pub   # public fingerprint to publish next to the key
```
Windows: `hestia-sign-windows-amd64.exe keygen -dir C:\hestia-keys` (restrict the folder's permissions yourself). Other architectures: `cd server && GOOS=linux GOARCH=arm64 go build ./cmd/hestia-sign`.

Publishing:
- **GitHub Actions**: set secret `HESTIA_UPDATE_KEY` (content of `update.key`), variable `HESTIA_UPDATE_PUB` (content of `update.pub`) and the Android signing secrets listed at the top of `.github/workflows/build.yml`; bump `Version` in `server/internal/version/version.go` and push tag `vX.Y.Z`. Pull requests and normal pushes only run tests, without any secret. A tag fails if a signing secret is missing; the package and the APK are verified before an explicit list of files is published.
- **By hand** (Linux, Go ≥ 1.24): `scripts/build-package.sh --key ~/hestia-keys/update.key`, then upload `dist/hestia-X.Y.Z.zip` in *System → Updates*.

If `update.key` is lost: generate a new pair and replace `/etc/hestia/update.pub` on each server by SSH.

## Updating

*Admin → System → Updates*: check the repository (if configured) or upload a package, then confirm with password and second factor. The upload is pinned by its SHA-256: a file swapped after confirmation is refused. The root helper verifies the signature, hands over to the new binary, stops the service, takes a backup (data, master key, configuration, binary, units, nginx site), installs, migrates the data through every intermediate schema, converges units and nginx (`nginx -t` before reload), starts and checks `/api/health` for the new version. Any failure restores the backup and restarts the previous version; a crash or power loss mid-way is rolled back at the next boot, and the service does not start until that recovery succeeded. A transaction that cannot be rolled back blocks further updates until it is resolved. Versions only move forward (the same version is refused).

## Backup, restore and migration

- *System → Backup and migration → Export*: one file `hestia-backup-<date>-v<version>.hbk`, encrypted with a password you choose (AES-256-GCM, PBKDF2-SHA256 600,000 iterations). It contains users, permissions, lists, photos, settings, second factors (with the master key) and paired apps; not the domain/TLS/nginx integration of the machine.
- *Import*: decrypted, authenticated to the last byte and validated (structure and invariants such as "at least one active administrator") before anything is replaced; then backup, replace, migrate, restart, automatic rollback on failure.
- New server: `bash install.sh --domain NEW --restore backup.hbk`. CLI: `hestia-server export --out FILE`, `hestia-server import --archive FILE [--force]` (service stopped; existing data is kept in a root-only copy and restored automatically if the import fails).

## Recovery

- Lost admin password or phone *and* recovery codes (service stopped): `systemctl stop hestia; runuser -u hestia -- hestia-server reset-password NAME; systemctl start hestia` (also clears 2FA and web sessions).
- An update helper problem: `journalctl -u hestia-updater`, `/var/lib/hestia-updater/update.log`, backups in `/var/lib/hestia-updater/backups/` (root only).
- Re-apply units and nginx site: `bash install.sh --repair` or `hestia-server system apply --start`.
- Upgrading a 1.x installation (once): `bash install.sh --adopt --domain NAME --pubkey update.pub` (transaction with rollback; apps must be paired again).

## Android app

First start: *Scan QR code*, or *Enter server and code manually* (the server field starts empty: type your own address). The credential is encrypted with an Android Keystore key; HTTPS only. *Sign out* unpairs the phone; if the server cannot be reached the app says so and the device should be revoked from the web UI. Build on Windows: `.\scripts\build-android.ps1 -DebugBuild`. Toolchain: AGP 9.5.0, Gradle 9.6.1, Kotlin/Compose compiler 2.2.10, Compose BOM 2026.09.00, play-services-code-scanner 16.1.0; minSdk 26, targetSdk 36.

## Known limits

- The installer authenticates the package with `openssl`, but it is itself inside the package: verify the ZIP first (step 2).
- The QR scanner needs Google Play services; without them use manual entry.
- The update check reads public GitHub/Gitea/Forgejo releases (no token: private repositories cannot be checked; upload packages by hand).
- One server process and one JSON data file: designed for families and small groups (data capped at 32 MiB, 200 users).
- The update helper runs as root and fetches the configured repository URL over HTTPS; only signed packages are ever installed.

## Audit

**Reviewed by Claude Opus 5.5** (Anthropic), 2026-11-27, on the source tree of version 2.0.1 as published in this repository (repository metadata and commit hash were not available to the reviewer). An earlier external review supplied by the owner, reported as GPT‑6.2 Astra, provided findings that were re-verified independently against the code before being fixed; that reviewer's identity could not be confirmed from session metadata.

Checks actually performed: line-level verification of each finding (confirmed, partial or disproved) with regression tests; `go vet`; full Go test suite and race detector on API/store; end-to-end tests with real server binaries and a simulated systemd (update, failed update and rollback, interrupted update, failed recovery, upload pinning, import as the real service user, 1.x adoption and failed adoption); QR codes decoded by OpenCV; archive tamper/truncation tests; installer runs in a scratch root (fresh install, signature/checksum refusal, restore); web UI flows in headless Chrome.

Not performed: a run on a real systemd/nginx virtual machine, real Let's Encrypt, the Android build and tests, executing the Windows test binaries, penetration testing. This is a review, not a certification: no claim of absolute security.

## Configuration

`/etc/hestia/hestia.env` (missing keys are added by `system apply`; values are never overwritten): `HESTIA_LISTEN` (127.0.0.1:8095), `HESTIA_DATA`, `HESTIA_TRUST_PROXY` (true behind the local nginx), `HESTIA_SESSION_DAYS` (90), `HESTIA_REQUIRE_HTTPS` (true).

## API overview

Everything is under `/api`. Apps send `Authorization: Bearer hsd_…`; the web UI uses the session cookie and `X-Hestia: 1` on writes. Errors: `{"error":"code"}`.

| Method | Path | Notes |
|---|---|---|
| POST | `/login` | web only: `{username,password,web:true}` → cookie, or `{mfaRequired,ticket}` |
| POST | `/login/mfa` | `{ticket,code}` (TOTP or recovery code) → cookie |
| POST | `/pair` | `{code,name,platform}` → `{token,deviceId,user}` |
| POST | `/logout` | web: ends the session; app: unpairs the device |
| GET/PUT | `/me` | current user (+ `mfaSetupRequired`, `client`) / `{displayName?,color?}` |
| POST | `/me/password` | `{current,new}` |
| GET | `/me/mfa` | status |
| POST | `/me/mfa/setup`, `/me/mfa/enable` | start enrolment (QR, key) / `{code}` → recovery codes |
| POST | `/me/mfa/disable`, `/me/mfa/recovery` | `{password,code}` |
| GET | `/me/access` | sessions and devices |
| DELETE | `/me/sessions/{id}` · POST `/me/sessions/revoke-others` | revoke |
| PUT/DELETE | `/me/devices/{id}` | rename / revoke |
| POST | `/me/pairing` | new pairing code + QR (web only) |
| GET/PUT | `/admin/settings` | `{publicUrl,repoUrl,mfaRequired}` |
| GET | `/admin/users/{id}/access` | sessions and devices of a user; DELETE `/sessions/{sid}`, PUT/DELETE `/devices/{did}` |
| POST | `/admin/users/{id}/mfa/reset` | remove a user's second factor |
| GET | `/admin/system` | versions, keys, helper status, log |
| POST | `/admin/update/check`, `/admin/update/upload`, `/admin/update/install` | check / upload a package / `{source,password,code}` |
| POST | `/admin/backup/export`, `/admin/backup/import` | `{password,code,archivePassword}` / multipart (same fields + `file`) |
| | users, lists, items, avatars, changes | unchanged from 1.x (see the source of `internal/api`) |

## License

GPL-3.0. See [LICENSE](LICENSE).

## Author

[Leproide](https://github.com/Leproide)
