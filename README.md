<p align="center"><img src="docs/hestia-icon.png" alt="Hestia" width="128"></p>

# Hestia

**Shared lists for families and small groups** (groceries, take-away orders, pizza night, to-dos) on a server you host yourself. Everyone sees the same list live, ticks items off from the phone or the browser, and only the people you choose can see each list.

Hestia is one small Go server with a built-in web UI, plus an Android app. Named after *Hestia*, the Greek goddess of the hearth.

🇮🇹 Documentazione in italiano: [README-ITALIAN.md](README-ITALIAN.md) · Release history: [CHANGELOG.md](CHANGELOG.md)

![Hestia web UI: the shared list "Weekly groceries" with a note, open and completed items](docs/screenshots/en/list.png)

*Screenshots use the dark theme and demo data; a light theme is also available. Android images are mockups of the app UI. QR codes and codes are blanked out.*

## Highlights

- **Two themes**: light and dark, following the device setting automatically or chosen in *Settings → Theme* (web and Android).
- **Two languages**: English and Italian. The web UI follows the browser language and can be switched in *Settings → Language*; the Android app follows the phone language and, on Android 13+, can be set per app in its settings.
- Lists with checkboxes and notes, drag to reorder, favourites, live updates (no refresh needed). Two people editing the same item never overwrite each other silently: both versions are shown and you choose (see [Editing at the same time](#editing-at-the-same-time)).
- Per-list visibility chosen by the owner; per-user permissions (create, share, delete others' lists).
- Accounts created by an administrator (no public sign-up); avatars and colours.
- **Two-factor authentication** (TOTP) for the web UI, with recovery codes and an optional obligation for everyone.
- **App pairing** with a one-time QR code (10 minutes) or a pairing link valid 12, 24, 48 or 72 hours that opens the app with everything filled in (handy on the same phone); an admin can create them for other users too (confirming with their own password), to set up a family member's phone: the phone never stores a password and can be revoked at any time.
- **Updates from the web UI**: signed packages, automatic backup, data migrations and automatic rollback; by default new releases are checked daily on [github.com/Leproide/Hestia](https://github.com/Leproide/Hestia) and installed only when an admin confirms, exactly the version confirmed. The Android app updates itself after its server.
- **Encrypted export/import** of the whole instance, to restore or move the server; a restore never brings back sessions or invites revoked after the export.
- **Guided installer** for Debian/Ubuntu/Raspberry Pi OS and Fedora/RHEL (systemd + nginx, Let's Encrypt); the package is verified before anything in it runs.

## Install

You need: a Linux server with systemd (amd64, arm64 or armv7; a Raspberry Pi works), a DNS name pointing to it (e.g. `lists.example.org`), ports 80 and 443 open to the Internet.

```bash
curl -fsSLO https://github.com/Leproide/Hestia/releases/latest/download/get-hestia.sh
sudo bash get-hestia.sh
```

That's it. The script downloads the latest release, **checks its signature** against the publisher key built into it (before anything from the package runs), then asks, in English or Italian (chosen first):

1. the server address (DNS name);
2. the certificate: free and automatic (Let's Encrypt, optional e-mail) or your own files;
3. new installation, or restore of a backup;
4. whether to check for updates daily;
5. the **administrator**: username, name, password, then the **2FA QR code in the terminal** to scan with an authenticator app (Aegis, 2FAS, Google/Microsoft Authenticator…) and the recovery codes to store.

Before checking the signature the archive is only read, never unpacked by `unzip`: plain files with safe names are copied out one by one as the unprivileged `nobody` account (with limits on size and number of files); links, special files and paths outside the package are refused. `nobody` and `runuser` are standard on the supported systems; the script stops if they are missing.

It installs what is missing (nginx, certbot), adds its own nginx site next to any existing one, creates the certificate and a dedicated system user, starts the service and checks it really answers over HTTPS. Then open `https://your-domain`, sign in, and pair the phone (*Settings → Sessions and devices → Pair an app*).

<details><summary>Other ways to install and options</summary>

- **From the ZIP**: download `hestia-X.Y.Z.zip` from the [releases](https://github.com/Leproide/Hestia/releases), `unzip hestia-X.Y.Z.zip -d hestia && sudo bash hestia/install.sh`. The installer verifies the package with the key shipped inside it and pins it for future updates (trust on first use); the fingerprint is printed and must be `a86429cf9943be8e` (also listed in the release notes).
- **Strict verification**: obtain `update.pub` from a channel you trust and pass `--pubkey update.pub` (to `get-hestia.sh` or `install.sh`).
- **Unattended**: `sudo bash get-hestia.sh --domain lists.example.org --email you@example.org --yes` (the administrator is still created interactively).
- `--tls custom --cert FILE --key FILE` own certificate (pair, expiry and host name are checked) · `--restore backup.hbk` restore an export · `--lang it` questions in Italian · `--no-update-check` no daily check · `--repo-url URL` another release repository · `--repair` re-apply units and nginx site · `--adopt` one-time upgrade of a 1.x install. Full list: `bash install.sh --help`.
- Interrupted? Run it again: completed steps are skipped.

Manual check of a ZIP with system tools only:
```bash
mkdir -p hv && unzip -o -q hestia-X.Y.Z.zip manifest.json manifest.sig -d hv
grep -v '^#' update.pub | awk '{print $2}' | base64 -d > hv/key.raw
( printf '\x30\x2a\x30\x05\x06\x03\x2b\x65\x70\x03\x21\x00'; cat hv/key.raw ) | openssl pkey -pubin -inform DER -out hv/pub.pem
sed -nE 's/.*"sig":"([^"]+)".*/\1/p' hv/manifest.sig | base64 -d > hv/sig
openssl pkeyutl -verify -pubin -inkey hv/pub.pem -rawin -in hv/manifest.json -sigfile hv/sig   # "Signature Verified Successfully"
```
</details>

## Pairing the app

The phone never receives a password: it is paired once with a one-time code and gets its own credential, which can be revoked at any time. In *Settings → Sessions and devices → Pair an app* choose how:

- **QR code (10 minutes)**: shown on screen, scan it with the app (*Scan QR code*). Best when the web UI is open on a computer.
- **Link (12, 24, 48 or 72 hours)**: a link like `https://your-server/pair#v=1&c=…` to open on the phone, or to send to yourself. The page opens the app with server and code filled in and you only confirm. Useful when the web UI and the app are on the same phone, where a QR code on screen cannot be scanned. If the app is not installed, the page links to the download.
- **By hand**: in the app, *Enter server and code manually* with the server address and the code shown in the dialog.

Administrators can do the same for another user from *Users → (user) → Sessions and devices → Pair an app for …*, for example to set up a family member's phone; the administrator confirms with their password (and second factor). The phone is paired to that user's account, with that user's permissions, and shows up in their own list marked with the administrator who paired it. Resetting a user's password or second factor cancels their pending codes and links.

![Users page of Marta for an administrator: Pair an app for Marta button and her pending pairing link with Cancel](docs/screenshots/en/pairing-admin.png)

Every code works once. Pending codes and links are listed under *Pending pairing codes* and can be cancelled. In a link the code comes after the `#`: browsers never send that part to the server, so it does not end up in the web server logs. Until it is used or expires, whoever has the link can pair a phone to that account, so send it only to the person it is meant for.

| Choose QR code or link | The link to open or send | Opened on the phone |
|---|---|---|
| ![Pairing dialog: QR code for 10 minutes or a link valid 12, 24, 48 or 72 hours](docs/screenshots/en/pairing-choose.png) | ![Pairing link dialog with copy button, expiry and warning (code blanked out)](docs/screenshots/en/pairing-link.png) | <img src="docs/screenshots/en/invite-page.png" alt="Pairing page on a phone: Open in the app, download link, server and code (blanked out)" width="220"> |

## Editing at the same time

When you open an item to edit it, Hestia remembers the text you started from. If someone else changes that item before you save, your save is not applied: you see the current version and yours side by side and choose to keep the current one, edit yours again (your draft is kept) or save yours anyway. Saving exactly the text that is already there just works, and ticking a checkbox is never blocked by someone editing its text.

| Web | Android app (Mockup) |
|---|---|
| ![Changed meanwhile: current version and your version, with Keep current, Edit mine and Save mine](docs/screenshots/en/conflict.png) | <img src="docs/screenshots/en/android-conflict-mockup.png" alt="Mockup of the same choice in the Android app" width="260"> |

Apps older than 2.0.11 do not take part in this check: their edits still overwrite the text, as before. From 2.0.12 the app connected to an older server also saves this way.

## Screenshots

| **Lists** | **Sign-in** |
|---|---|
| ![Home with favourite and shared lists, progress and members](docs/screenshots/en/lists.png) | ![Sign-in page](docs/screenshots/en/login.png) |
| **Users (admin)** | **New user** |
| ![Users page: accounts, roles and permissions](docs/screenshots/en/users.png) | ![New user form: avatar colour, name, username, generated password, role and permissions](docs/screenshots/en/user-new.png) |
| **Pairing the app** | **Two-factor authentication** |
| ![Pairing dialog with a blanked QR code, server address and one-time code](docs/screenshots/en/pairing.png) | ![2FA setup: blanked QR code, manual key and verification field](docs/screenshots/en/two-factor.png) |
| **System and updates** | **Settings** |
| ![System page: public address, release repository, installed version, trusted key, update buttons](docs/screenshots/en/system.png) | ![Settings: account, photo, theme, language, security](docs/screenshots/en/settings.png) |

| **Phone browser** | **Android app (Mockup)** | **Android first start (Mockup)** |
|---|---|---|
| <img src="docs/screenshots/en/phone-browser.png" alt="Web UI on a phone" width="260"> | <img src="docs/screenshots/en/android-list-mockup.png" alt="Mockup of the Android app showing a shared list" width="260"> | <img src="docs/screenshots/en/android-pair-mockup.png" alt="Mockup of the Android pairing screen: scan QR code or enter server and code" width="260"> |

## Android app

Download `hestia-android-X.Y.Z.apk` from the [releases](https://github.com/Leproide/Hestia/releases) and open it on the phone (allow installing apps from that source when asked). First start: pair it with a QR code, a pairing link or by hand (see [Pairing the app](#pairing-the-app)); the server field starts empty. The credential is encrypted with an Android Keystore key; HTTPS only. **Updates**: the app follows its server. Every time it is opened it asks your Hestia server which version it runs; if the server is newer, the app offers to install the matching APK, downloaded from this project's GitHub release. So the phones are updated after the server, never ahead of it, and opening the app does not query the GitHub API (no rate limits, no third party contacted until there is something to download). *Not now* postpones the reminder to the next day (*Settings → App updates*, can be turned off; *Check now* checks at once). The download is checked against the release's `SHA256SUMS`, the user always confirms, and Android accepts it only if it is signed with the same key as the installed app. The first time, Android asks to allow Hestia to install apps. Downloaded APKs are deleted as soon as they are handed to the system installer (or when a download fails), and an update downloaded while the phone was being paired to another server is not installed. *Sign out* unpairs the phone; if the server cannot be reached the app says so and the device should be revoked from the web UI.

Build on Windows: `.\scripts\build-android.ps1 -DebugBuild`. Toolchain: AGP 9.5.0, Gradle 9.6.1, Kotlin/Compose compiler 2.2.10, Compose BOM 2026.09.00, play-services-code-scanner 16.1.0; minSdk 26, targetSdk 36.

## Updating

*Admin → System → Updates*: the server checks [github.com/Leproide/Hestia](https://github.com/Leproide/Hestia) daily (repository changeable in the same page) or you upload a package; nothing is installed until an admin confirms with password and second factor. Only packages signed with the key pinned at installation (`/etc/hestia/update.pub`, never changeable from the web) are accepted; an upload is pinned by its SHA-256, and a release by the version shown on the button: if a newer one is published in the meantime nothing is installed and the page asks to confirm again. The root helper hands over to the new binary, stops the service, takes a backup (data, master key, configuration, binary, units, nginx site), installs, migrates the data, converges units and nginx (`nginx -t` before reload), starts and checks the new version. Any failure restores the backup and the previous version (the backup is read completely before anything is removed); a crash or power loss mid-way is rolled back at the next boot, and the service does not start until that recovery succeeded. Versions only move forward. When the update is done the page shows the new version by itself. The newest five update backups and the newest five pre-import copies are kept in `/var/lib/hestia-updater/backups/`.

## Backup, restore and migration

- *System → Backup and migration → Export*: one file `hestia-backup-<date>-v<version>.hbk`, encrypted with a password you choose (AES-256-GCM, PBKDF2-SHA256 600,000 iterations). It contains users, permissions, lists, photos, settings, second factors (with the master key) and paired apps; not the domain/TLS/nginx integration of the machine.
- *Import*: decrypted, authenticated to the last byte and validated before anything is replaced (structure; at least one active administrator; usernames and password hashes the login accepts; a master key that opens the second factors; a size the server can save); then backup, replace, migrate, restart, automatic rollback on failure. Browser sessions and pending pairing codes in the archive are not restored (everyone signs in again on the web; paired apps keep working), so anything revoked after the export stays revoked.
- New server: answer the installer's question 3 with the backup file (or `--restore backup.hbk`). CLI: `hestia-server export --out FILE`, `hestia-server import --archive FILE [--force]` (service stopped; existing data is kept in a root-only copy, read back completely, and put back automatically if the import fails).

## Recovery

- Lost admin password or phone *and* recovery codes (service stopped): `systemctl stop hestia; runuser -u hestia -- hestia-server reset-password NAME; systemctl start hestia` (also clears 2FA, web sessions and pending pairing codes and links; paired apps are kept).
- Update helper problem: `journalctl -u hestia-updater`, `/var/lib/hestia-updater/update.log`, backups in `/var/lib/hestia-updater/backups/` (root only).
- Re-apply units and nginx site: `sudo bash install.sh --repair` or `hestia-server system apply --start`.

## Publishing releases (maintainer)

GitHub Actions runs only when a version tag is pushed (pushing commits starts nothing): it runs the tests, then builds the **signed** release: server package for amd64/arm64/armv7, `get-hestia.sh` with the key and version embedded, signed APK, `hestia-sign` tools, `SHA256SUMS`; the key fingerprint is added to the release notes.

One-time setup:
1. Signing key, on a trusted machine (Linux shown; Windows: `hestia-sign-windows-amd64.exe keygen -dir C:\hestia-keys`, then restrict the folder):
   ```bash
   cd server && go build -o hestia-sign ./cmd/hestia-sign     # or the release asset hestia-sign-linux-amd64
   ./hestia-sign keygen -dir ~/hestia-keys     # update.key (private, 0600, never overwritten) + update.pub
   ./hestia-sign id -pub ~/hestia-keys/update.pub
   ```
   Keep `update.key` offline and out of the repository. If it is lost, generate a new pair and replace `/etc/hestia/update.pub` on each server by SSH.
2. Repository *Settings → Secrets and variables → Actions*: secret `HESTIA_UPDATE_KEY` = content of `update.key`; **variable** `HESTIA_UPDATE_PUB` = content of `update.pub`; Android signing secrets `HESTIA_KEYSTORE_BASE64` (`base64 -w0 release.jks`), `HESTIA_KEYSTORE_PASSWORD`, `HESTIA_KEY_ALIAS`, `HESTIA_KEY_PASSWORD`.
3. `android/release-cert.sha256`: SHA-256 of the APK signing certificate (lowercase hex, no colons; `keytool -list -v -keystore release.jks -alias hestia` shows it). CI refuses an APK signed with anything else, because installed apps would reject its updates.

Each release: bump `Version` in `server/internal/version/version.go` and `versionCode`/`versionName` in `android/app/build.gradle.kts`, commit, then `git tag -s vX.Y.Z` and `git push origin vX.Y.Z`. A tag fails if a secret is missing, if the tag does not match the server or Android version, or if the built APK has another package name, version or signing certificate. By hand instead: `scripts/build-package.sh --key update.key --pub update.pub` (Linux, Go ≥ 1.24).

Servers installed from a release use the repository it was built from (`--repo` of `build-package.sh`, set by CI to this GitHub repository) as their default update source.

## Known limits

- Authenticity of a first installation rests on the download source (GitHub over HTTPS) or on a key you obtained separately (`--pubkey`); after that, every update must be signed with the pinned key.
- The QR scanner needs Google Play services; without them use manual entry.
- With IPv6 disabled in the kernel, Hestia's nginx site listens on IPv4 only; other sites with `listen [::]:...` lines (nginx's own default site included) stop nginx from starting and must be fixed by hand (the installer warns).
- Android apps older than 2.0.11, and any other client that does not send `expectedText`, edit item texts without the concurrent-edit check.
- The update check reads public GitHub/Gitea/Forgejo releases (no token: a private repository cannot be checked; upload packages by hand).
- One server process and one JSON data file: designed for families and small groups (data capped at 32 MiB, 200 users).
- The update helper runs as root and fetches the configured repository over HTTPS; only signed packages are ever installed.

## Audit

The code was cross-reviewed by GPT‑6.2 Astra and Claude Opus 5.5 (November 2026, version 2.0.1). The findings were fixed and are covered by regression tests.

Three further security reviews by GPT followed in December 2026, on versions 2.0.9 and 2.0.10 (installer and package verification, update rollback and boot recovery, backup retention, import and restore, pairing and account recovery, Android updates, release pipeline). Every confirmed finding was fixed in 2.0.10 and 2.0.11 and is covered by regression tests; the details are in the [changelog](CHANGELOG.md).

These are code reviews, not a security certification.

## Configuration

`/etc/hestia/hestia.env` (missing keys are added by `system apply`; values are never overwritten): `HESTIA_LISTEN` (127.0.0.1:8095), `HESTIA_DATA`, `HESTIA_TRUST_PROXY` (true behind the local nginx), `HESTIA_SESSION_DAYS` (90), `HESTIA_REQUIRE_HTTPS` (true).

## API overview

Everything is under `/api`. Apps send `Authorization: Bearer hsd_…`; the web UI uses the session cookie and `X-Hestia: 1` on writes. Bodies are JSON; errors are `{"error":"code"}`. *Web only* routes refuse device credentials; *admin* routes need an administrator. `GET /lists` and `GET /lists/{id}` send an `ETag` and answer `304` to `If-None-Match`.

**Session and pairing**

| Method | Path | Notes |
|---|---|---|
| GET | `/health` | no auth: `{"status":"ok"}` (the version only to local callers) |
| POST | `/login` | web only: `{username,password,web:true}` → cookie, or `{mfaRequired,ticket}` |
| POST | `/login/mfa` | `{ticket,code}` (TOTP or recovery code) → cookie |
| POST | `/pair` | `{code,name,platform}` → `{token,deviceId,user}` |
| POST | `/logout` | web: ends the session; app: unpairs the device |
| GET | `/version` | `{version}` of the server; the Android app uses it for its updates |

**Current user**

| Method | Path | Notes |
|---|---|---|
| GET | `/me` | current user (+ `mfaSetupRequired`, `client`) |
| PUT | `/me` | `{displayName?,color?}` |
| POST | `/me/password` | `{current,new}` |
| PUT/DELETE | `/me/avatar` | body `image/jpeg` (max 512 KB, 16 to 1024 px) / remove |
| POST | `/me/list-order` | `{listIds}`: order of the lists for this user |
| GET | `/me/mfa` | second factor status |
| POST | `/me/mfa/setup`, `/me/mfa/enable` | web only: start enrolment (QR, key) / `{code}` → recovery codes |
| POST | `/me/mfa/disable`, `/me/mfa/recovery` | web only: `{password,code}` |
| GET | `/me/access` | sessions, devices and pending pairing codes |
| DELETE | `/me/sessions/{id}` | web only: end a browser session |
| POST | `/me/sessions/revoke-others` | web only: end every other browser session |
| PUT/DELETE | `/me/devices/{id}` | `{name}` rename / revoke a paired app |
| POST | `/me/pairing` | web only: new pairing code + QR; `{"hours": 12\|24\|48\|72}` returns a pairing link instead |
| DELETE | `/me/pairing/{id}` | web only: cancel a pending code or link |

**Users, lists and items**

| Method | Path | Notes |
|---|---|---|
| GET | `/users` | directory for sharing (admins and users allowed to share) |
| GET | `/users/{id}/avatar` | `image/jpeg`, with `ETag` |
| GET | `/changes?since={rev}` | long poll (up to 25 s) → `{rev}` when something changed |
| GET/POST | `/lists` | lists visible to the user / `{name,color,visibleTo?}` |
| GET/PUT/DELETE | `/lists/{id}` | one list with its items / `{name?,color?,visibleTo?}` / delete |
| PUT | `/lists/{id}/favorite` | `{favorite}` |
| POST | `/lists/{id}/items` | `{kind:"check"\|"note",text}` |
| PUT/DELETE | `/lists/{id}/items/{itemId}` | `{text?,expectedText?,done?}` / delete. With `expectedText` (the text shown when the editor opened) a text change made meanwhile by someone else is refused with `409 item_text_conflict` and `currentText`, nothing applied; saving the text already stored succeeds. Without it (older clients) the text is overwritten, with no protection |
| POST | `/lists/{id}/order` | `{itemIds}` |
| POST | `/lists/{id}/clear-done` | remove the completed items |

**Administration** (admin)

| Method | Path | Notes |
|---|---|---|
| GET/POST | `/admin/users` | list / create `{username,password,displayName?,color?,isAdmin?,active?,canCreate?,canShare?,canDeleteOthers?,mustChangePassword?,mfaRequired?}` |
| PUT/DELETE | `/admin/users/{id}` | same fields, all optional / delete |
| PUT/DELETE | `/admin/users/{id}/avatar` | as `/me/avatar` |
| GET | `/admin/users/{id}/access` | sessions, devices and pending codes of a user |
| DELETE | `/admin/users/{id}/sessions/{sid}` | end a session |
| PUT/DELETE | `/admin/users/{id}/devices/{did}` | rename / revoke a device |
| POST | `/admin/users/{id}/pairing` | web only: code or link (`hours`) for another user, with `{password,code}` of the admin |
| DELETE | `/admin/users/{id}/pairing/{pid}` | web only: cancel it |
| POST | `/admin/users/{id}/mfa/reset` | web only: remove a user's second factor |
| GET/PUT | `/admin/settings` | `{publicUrl,repoUrl,mfaRequired}` (PUT web only) |
| GET | `/admin/system` | web only: versions, keys, update helper status, log |
| POST | `/admin/update/check`, `/admin/update/upload`, `/admin/update/install` | web only: check / upload a package / `{source,password,code}` |
| POST | `/admin/backup/export`, `/admin/backup/import` | web only: `{password,code,archivePassword}` / multipart (same fields + `file`) |

## License

GPL-3.0. See [LICENSE](LICENSE).

## Author

[Leproide](https://github.com/Leproide)
