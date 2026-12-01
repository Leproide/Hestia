# Changelog

Author: https://github.com/Leproide — License: GPL-3.0

## 2.0.13

Fixes found by installing from scratch on a clean Ubuntu 24.04 with systemd (guided install, own certificate, restore of a backup, web update, reboot).

- Web update with an own certificate stored under `/root` or `/home`: the update helper could not see it (`ProtectHome=yes`), rewrote the nginx site without HTTPS and still reported success, so the web UI went offline on port 443. The helper now sees those folders read-only; an own certificate that cannot be read is an error instead of an HTTP-only site, and when updating from an older version the existing site is left as it is. Let's Encrypt installs were not affected.
- nginx site: the IPv6 listeners (`[::]:80`, `[::]:443`) are written only when the kernel has IPv6; with IPv6 disabled nginx refused the whole configuration. The installer warns that other sites with `[::]` listeners (nginx's own default site included) also stop nginx in that case.
- Installer: after a restore the final message says to sign in with the existing account, not with "the administrator you just created".

## 2.0.12

- Android: connected to a server older than 2.0.11 (which refuses the new `expectedText` field), the app saves text edits as before, without the concurrent-edit check, instead of failing.
- README (English and Italian): section on concurrent edits with web screenshots and Android mockups, and the description brought up to date with the changes of 2.0.8 to 2.0.11 (installer, updates, backups, import, pairing, Android).

## 2.0.11

Third security review fixes.

- Console `import --force`: a rollback now stages the copy inside the data directory (same filesystem even when `/var/lib/hestia` is its own volume), moves the current files aside instead of deleting them, and puts them back if any step fails.
- Import (web and console): browser sessions and pending pairing codes in the archive are not restored, also for archives made by older versions, so a session or an invite revoked after the export cannot come back. Paired apps are kept.
- Import: refused before anything is replaced if the state is larger than the service can save, if a username is not in the form the login accepts (including names that would collide once normalised), or if a password hash uses a salt or key shorter than the generator's.
- Login: password hashes with a salt shorter than 16 bytes or a key shorter than 32 bytes are refused (only reachable with a tampered data file).
- Console import: the pre-import copies are pruned to the newest five after a successful import, like the web updater does.
- One username rule shared by the web API, the console commands and the import check.

Concurrent edits.

- Editing an item's text is protected against concurrent changes. The web UI and the Android app keep the text shown when the editor opened and send it as `expectedText`; if someone changed the item meanwhile nothing is saved, and both versions are shown with the choice to keep the current one, edit the draft again or save it anyway. Saving the text that is already stored succeeds; ticking a checkbox stays independent. Clients that do not send `expectedText` (apps older than 2.0.11) still overwrite, without this protection.

## 2.0.10

Security review fixes.

- Installer (`get-hestia.sh`): the package is no longer unpacked with `unzip` as root before its signature is checked. The archive is listed first and only plain files with safe, unique names are copied out one by one, with limits on download size, number of entries and unpacked size; links, special files and paths outside the package are refused. Decompression runs as `nobody`.
- Updates: a rollback reads the whole backup (including the gzip checksum) before removing anything, so a damaged backup can no longer leave a half-removed installation.
- Updates: the boot recovery no longer skips an interrupted update when a release check holds the updater lock at boot; it waits for it (it still never waits for the updater that is starting the service). The check and helper units start after the recovery. An unreadable journal is an error, not "no journal".
- Web: the *Install uploaded* button keeps the version and digest of the package uploaded from that page, so a refresh or another administrator's upload cannot change what it installs.
- Pairing for another user asks the administrator's password (and second factor); the administrator is recorded on the code and on the paired device and shown in the lists. The user is re-checked in the same store update that saves the code (no orphan code after a concurrent delete or deactivation).
- Resetting a user's password or second factor cancels their pending pairing codes and links (paired devices are kept).
- Restore: an archive whose master key cannot decrypt the users' second factor is refused before anything is replaced.
- Android: an update proposal is re-checked right before installing and dropped when the check fails or the paired server changes; downloaded APKs are deleted after the hand-over to the system installer and after any failure.
- CI: the release fails if the APK's package name, version or signing certificate (`android/release-cert.sha256`) differ from what is expected.
- Installer (`get-hestia.sh`): unpacking without privileges is now mandatory (the script stops if `nobody` or `runuser` is missing) and the number of entries is checked before the archive listing is read.
- Console `import --force`: the copy of the existing data is read back completely before anything is replaced; a rollback checks it and extracts it into a staging directory before replacing the current files, and also puts back the environment file the import changed. The import fails (and rolls back) if the files cannot be given to the service account, instead of reporting success.
- Console `reset-password` (lost access) also cancels the user's pending pairing codes and links, like the resets from the web UI.
- Backups: update snapshots and pre-import copies are pruned separately (a series of imports can no longer remove the snapshot of the last update); backup names are unique to the microsecond and a failed backup never removes an existing file.
- Web update: the helper installs only the release version the administrator confirmed; if a newer release was published in between, nothing is installed and the page asks to confirm again.
- Restore: an archive with a password hash the login cannot verify is refused before anything is replaced.
- Android: an update downloaded while the app was paired to another server, unpaired or signed out is not installed.

## 2.0.9

- Web: after an update the *System* page no longer offers to install the version that is already running (the last check was compared with the previous version).
- README (English and Italian): complete API reference, with every route, its request fields and whether it is web only or admin only.

## 2.0.8

- Android: the app follows its server for updates. On every opening it asks the paired server its version (new authenticated endpoint `GET /api/version`) and, if the server is newer, offers the APK of that same version from the GitHub release. Opening the app no longer queries the GitHub API, so there is no rate limit and no 10-minute reuse window; phones are never updated ahead of the server. Servers older than 2.0.8 keep the previous behaviour (latest GitHub release).

## 2.0.7

- Web: the pairing link page no longer overflows the screen on phones (long button labels now wrap).
- Web: a user with no browser sessions shows "Not signed in on any browser" instead of an empty box.

## 2.0.6

- Pairing links: besides the 10-minute QR code, *Pair an app* can create a link valid 12, 24, 48 or 72 hours. It opens a page on the server that launches the Android app with server and code filled in (useful on the same phone, where a QR code on screen cannot be scanned). The code travels in the URL fragment, so it never reaches the server logs; it works once. Pending codes and links are listed under *Sessions and devices* and can be cancelled.
- Android: the update check now runs every time the app is opened (openings a few minutes apart reuse the last answer), so a release published during the day is seen at once; *Not now* postpones the reminder until the next day.
- Administrators can create a QR code or a pairing link for another user from *Users → (user) → Sessions and devices* (e.g. to set up a family member's phone). The device is paired to that user's account, with that user's permissions, and shows up in their own list.

## 2.0.5

- Installer on Fedora/RHEL: with SELinux enforcing it enables `httpd_can_network_connect` (otherwise nginx cannot reach the local service and answers 502); if firewalld is running it offers to open http/https (needed for Let's Encrypt and the web UI); on RHEL/Rocky/Alma it enables EPEL when certbot is not available.

## 2.0.4

- Android: fixed a crash when scanning the pairing QR code in release builds (R8 full mode removed internal classes of the Google code scanner, which ships no keep rules; see googlesamples/mlkit#1018). Release builds keep readable class names in crash reports.
- Android: pairing on a phone that was never paired failed with "the address must start with https://": the request was built from the (still empty) saved server address instead of the one entered or scanned.

## 2.0.3

- Android: in-app updates. Once a day (can be turned off in Settings) the app checks the latest release on GitHub; if it is newer it offers to update. The APK is checked against the release's SHA256SUMS and handed to the system installer: the user always confirms and Android accepts it only if it is signed with the same key.
- New Hestia icon: Android launcher (adaptive, with themed monochrome variant), pairing screen, web favicon, apple-touch icon, sign-in page and sidebar.

## 2.0.2

- Updater: fixed a deadlock when updating from 2.0.0 to 2.0.1. The service now depends on the boot recovery unit, and that unit waited for the update lock held by the updater that was starting the service. Boot recovery no longer waits when an updater is running (that updater owns the transaction), and the recovery unit has a start timeout.

## 2.0.1

Security and robustness fixes after an independent review.

- Installer: verifies the package signature (openssl, Ed25519) and every SHA-256 before running any packaged binary; unsigned packages need `--allow-unsigned`; checks binary version, port range, custom certificate (pair, expiry, host name); final health and HTTPS/SNI check through nginx; private temporary directory.
- System integration: service account must be a system user in group `hestia`; shared directories are never chmodded; an nginx site not created by Hestia is never overwritten (except on `--adopt`); no `http2` on `listen` (compatible with other sites on the same port).
- Updater: correct paths on a production root; stop before backup; failed backup or journal restarts the service; failed recovery blocks new work and keeps the service stopped; uploads pinned by SHA-256; rollback failures reported; web imports owned by the service user; staged imports fully validated.
- Data: `Validate()` invariants (at least one active admin, references, IDs); data lock held across import and restore; root-only pre-import backup restored automatically on failure.
- API: password change and login re-check the password hash inside the transaction; resetting another user's 2FA needs re-authentication; long requests extend deadlines through the middleware; serialized update/import producers.
- Archive: final chunk at block boundary handled; trailing data refused.
- Web UI: state reset on sign-in/out, stale responses ignored.
- Android: no default server address; sign-out distinguishes remote unpairing from local-only sign-out. versionCode 3.
- Installation: `get-hestia.sh` downloads the latest release, verifies it with the embedded publisher key before running anything, and starts a guided setup (language, domain, certificate, new or restore, updates, administrator) in English or Italian; password typos are asked again instead of aborting. The package ships `update.pub` (pinned on first install) and defaults the update check to the repository it was built from (github.com/Leproide/Hestia).
- CI: runs only for version tags: tests, then publishes the signed package, `get-hestia.sh`, signed APK and the key fingerprint in the release notes.
- Docs: screenshots of users, pairing, 2FA, system, settings, light/dark themes and both languages.
- Release: executable bits from the manifest regardless of packing OS; `hestia-sign keygen` refuses to overwrite and writes the private key 0600; CI split into a secret-free test job and a tag-only signed release job.

## 2.0.0

Data schema 2 (automatic migration from 1). Everything below is applied in one go by the installer (`--adopt` for 1.x installations) or, from 2.0.0 on, by the web updater.

### Added
- Two-factor authentication (TOTP) for the web UI: QR code / manual key, recovery codes, required for everyone or per user, admin reset.
- Session and device management: list/revoke browser sessions, pair/rename/revoke apps.
- App pairing with a one-time code (QR or manual); per-device API credentials. The app no longer signs in with a password.
- Web updater (System page): repository check (GitHub, Gitea, Forgejo), download or upload, Ed25519 signature, backup, data migrations, unit/nginx convergence, health check, automatic rollback, recovery after crashes, progress and log. Root helper `hestia-updater` (path unit), daily check timer, boot-time recovery unit.
- Encrypted, versioned export/import of the whole instance (web UI and CLI).
- Installer `install.sh` (new servers, restore from an archive, `--adopt` for 1.x, `--repair`), package builder `scripts/build-package.sh`, signing tool `hestia-sign`.
- Server commands: `setup`, `pairing-code`, `settings`, `info`, `export`, `import`, `migrate-data`, `system configure|apply|render-nginx`, `adopt`, `package-verify`, `update-worker`, `update-apply`, `update-recover`.

### Changed
- Binary moved to `/usr/local/lib/hestia/hestia-server` (`/usr/local/bin/hestia-server` is a link); the unit runs `hestia-server serve`.
- The nginx site and the rate-limit snippet are generated and managed by Hestia (adds `hestia_pair` zone, large-body location for packages and archives).
- New env setting `HESTIA_REQUIRE_HTTPS` (default `true`); `MemoryMax` raised to 384M for archive handling.
- `reset-password` (CLI) also clears the second factor.

### Upgrade notes from 1.x
- Old app sessions are dropped by the migration: apps must be paired again (web UI → Settings → Sessions and devices).
- Web sessions are dropped too: sign in again.
- Install the update signing key (`/etc/hestia/update.pub`) to enable web updates.

## 1.x (installed on Muninn, never released)
- 1.0: lists, items, sharing, users and permissions, Android app.
- Later 1.x builds (not deployed): avatars and colours, live updates (long-poll), item and list reordering, favourites, web UI with cookie sessions.
