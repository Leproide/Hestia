// Hestia - shared lists for small groups
// Copyright (C) 2026 Leproide
// Author: https://github.com/Leproide
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program. If not, see <https://www.gnu.org/licenses/>.
//
// SPDX-License-Identifier: GPL-3.0-or-later

// Command hestia-server runs the Hestia API, or performs offline admin tasks:
//
//	hestia-server                         run the HTTP server
//	hestia-server -create-admin USERNAME  create an administrator (password from stdin)
//	hestia-server -reset-password USERNAME
//	hestia-server -version
//
// Admin tasks need the service stopped (the data file is locked while running).
// Command hestia-server is the Hestia API/web server and its admin tool.
//
//	hestia-server [serve]                      run the server (default)
//	hestia-server version
//	hestia-server setup --public-url URL       first administrator, MFA, pairing (installer)
//	hestia-server pairing-code --user NAME     one-time app pairing QR code
//	hestia-server create-admin NAME | reset-password NAME
//	hestia-server settings [--public-url U] [--repo-url R]
//	hestia-server info                         JSON summary (installer)
//	hestia-server export --out FILE            encrypted archive (service may run)
//	hestia-server import --archive FILE        restore an archive (service stopped)
//	hestia-server migrate-data                 apply pending data migrations
//	hestia-server system configure|apply|render-nginx
//	hestia-server adopt --domain D             upgrade a 1.x install (run as root)
//	hestia-server update-worker [--check-only] | update-apply | update-recover
package main

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/Leproide/Hestia/server/internal/api"
	"github.com/Leproide/Hestia/server/internal/archive"
	"github.com/Leproide/Hestia/server/internal/auth"
	"github.com/Leproide/Hestia/server/internal/mfa"
	"github.com/Leproide/Hestia/server/internal/ops"
	"github.com/Leproide/Hestia/server/internal/pairing"
	"github.com/Leproide/Hestia/server/internal/qr"
	"github.com/Leproide/Hestia/server/internal/release"
	"github.com/Leproide/Hestia/server/internal/store"
	"github.com/Leproide/Hestia/server/internal/system"
	"github.com/Leproide/Hestia/server/internal/totp"
	"github.com/Leproide/Hestia/server/internal/updater"
	"github.com/Leproide/Hestia/server/internal/version"
)

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

var stdin = bufio.NewReader(os.Stdin)

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "serve":
		err = cmdServe(args)
	case "version":
		fmt.Println("hestia-server", version.Version)
	case "migrate-data":
		err = withStore(args, func(st *store.Store, _ []string) error {
			fmt.Printf("data schema %d\n", store.SchemaVersion)
			return nil
		})
	case "create-admin", "reset-password":
		err = withStore(args, func(st *store.Store, rest []string) error {
			if len(rest) != 1 {
				return fmt.Errorf("usage: hestia-server %s USERNAME", cmd)
			}
			if cmd == "create-admin" {
				return cliCreateAdmin(st, rest[0])
			}
			return cliResetPassword(st, rest[0])
		})
	case "setup":
		err = cmdSetup(args)
	case "pairing-code":
		err = cmdPairing(args)
	case "settings":
		err = cmdSettings(args)
	case "info":
		err = cmdInfo(args)
	case "export":
		err = cmdExport(args)
	case "import":
		err = cmdImport(args)
	case "system":
		err = cmdSystem(args)
	case "package-verify":
		err = cmdPackageVerify(args)
	case "adopt":
		err = cmdAdopt(args)
	case "update-worker":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		checkOnly := fs.Bool("check-only", false, "only check for a new release")
		_ = fs.Parse(args)
		w := updater.New()
		if *checkOnly {
			err = w.CheckOnly()
		} else {
			err = w.HandleRequests()
		}
	case "update-apply":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		pkg := fs.String("package", "", "verified package")
		from := fs.String("from", "", "previous version")
		req := fs.String("request", "", "request id")
		_ = fs.Parse(args)
		err = updater.New().ApplyUpdate(*pkg, *from, *req)
	case "update-recover":
		err = updater.New().Recover(true)
	default:
		err = fmt.Errorf("unknown command %q", cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// legacyFlags keeps the 1.x command line working (-create-admin, ...).
func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	listen := fs.String("listen", env("HESTIA_LISTEN", "127.0.0.1:8095"), "listen address (env HESTIA_LISTEN)")
	dataPath := fs.String("data", env("HESTIA_DATA", "/var/lib/hestia/data.json"), "data file (env HESTIA_DATA)")
	createAdmin := fs.String("create-admin", "", "create an administrator with this username and exit")
	resetPw := fs.String("reset-password", "", "set a new password for this username and exit")
	showVersion := fs.Bool("version", false, "print version and exit")
	_ = fs.Parse(args)
	if *showVersion {
		fmt.Println("hestia-server", version.Version)
		return nil
	}
	st, err := store.Open(*dataPath)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer st.Close()
	switch {
	case *createAdmin != "":
		return cliCreateAdmin(st, *createAdmin)
	case *resetPw != "":
		return cliResetPassword(st, *resetPw)
	}
	days, err := strconv.Atoi(env("HESTIA_SESSION_DAYS", "90"))
	if err != nil || days < 1 || days > 365 {
		return errors.New("HESTIA_SESSION_DAYS must be 1..365")
	}
	trust := env("HESTIA_TRUST_PROXY", "false") == "true"
	requireHTTPS := env("HESTIA_REQUIRE_HTTPS", "true") == "true"
	if !trust && !strings.HasPrefix(*listen, "127.0.0.1:") && !strings.HasPrefix(*listen, "[::1]:") {
		log.Printf("WARNING: listening on %s without a local reverse proxy; serve it only behind TLS", *listen)
	}
	handler := api.New(st, api.Config{SessionTTL: time.Duration(days) * 24 * time.Hour, TrustProxy: trust,
		RequireHTTPS: requireHTTPS, Ops: &ops.Ops{P: system.DefaultPaths(), St: st}})
	if err := handler.AssignMissingColors(); err != nil {
		return fmt.Errorf("assign colors: %w", err)
	}
	srv := &http.Server{
		Addr:              *listen,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go handler.Housekeeping(ctx)
	errc := make(chan error, 1)
	go func() {
		log.Printf("hestia-server %s listening on %s (data %s, schema %d)", version.Version, *listen, *dataPath, store.SchemaVersion)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errc <- err
		}
	}()
	select {
	case err := <-errc:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
	}
	log.Printf("shutting down")
	shCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shCtx)
}

func dataFlag(fs *flag.FlagSet) *string {
	return fs.String("data", env("HESTIA_DATA", system.DefaultPaths().DataFile()), "data file")
}

func withStore(args []string, fn func(*store.Store, []string) error) error {
	fs := flag.NewFlagSet("cmd", flag.ExitOnError)
	data := dataFlag(fs)
	_ = fs.Parse(args)
	st, err := store.Open(*data)
	if err != nil {
		return err
	}
	defer st.Close()
	return fn(st, fs.Args())
}

// ---- interactive helpers ----

func prompt(label, def string) (string, error) {
	if def != "" {
		fmt.Fprintf(os.Stderr, "%s [%s]: ", label, def)
	} else {
		fmt.Fprintf(os.Stderr, "%s: ", label)
	}
	line, err := stdin.ReadString('\n')
	if err != nil && line == "" {
		return "", fmt.Errorf("input closed")
	}
	line = strings.TrimSpace(line)
	if line == "" {
		line = def
	}
	return line, nil
}

// tr picks the Italian text when the installer runs in Italian
// (HESTIA_LANG=it); everything else is English.
func tr(en, it string) string {
	if strings.HasPrefix(strings.ToLower(os.Getenv("HESTIA_LANG")), "it") {
		return it
	}
	return en
}

func yes(label string, def bool) bool {
	d := tr("y/N", "s/N")
	if def {
		d = tr("Y/n", "S/n")
	}
	ans, err := prompt(label+" ("+d+")", "")
	if err != nil || ans == "" {
		return def
	}
	return strings.HasPrefix(strings.ToLower(ans), "y") || strings.HasPrefix(strings.ToLower(ans), "s")
}

func printQR(text string) error {
	c, err := qr.Encode(text)
	if err != nil {
		return err
	}
	fmt.Print(c.Terminal())
	return nil
}

// ---- setup (installer) ----

func cmdSetup(args []string) error {
	fs := flag.NewFlagSet("setup", flag.ExitOnError)
	data := dataFlag(fs)
	public := fs.String("public-url", "", "https:// address of this server")
	skipMFA := fs.Bool("skip-mfa", false, "do not configure the second factor now")
	_ = fs.Parse(args)
	pub := ""
	if *public != "" {
		var ok bool
		if pub, ok = pairing.ValidServer(*public); !ok {
			return fmt.Errorf("invalid public URL %q (https://host)", *public)
		}
	}
	st, err := store.Open(*data)
	if err != nil {
		return err
	}
	defer st.Close()
	n := 0
	st.Read(func(d *store.Data) { n = len(d.Users) })
	if n > 0 {
		fmt.Println("Users already exist: setup skipped.")
		return nil
	}
	fmt.Println(tr("\n== First administrator ==", "\n== Primo amministratore =="))
	var name string
	for {
		in, err := prompt(tr("Username", "Nome utente"), "admin")
		if err != nil {
			return err
		}
		if n, ok := normUser(in); ok {
			name = n
			break
		}
		fmt.Println(tr("2-32 characters: a-z 0-9 . _ -", "2-32 caratteri: a-z 0-9 . _ -"))
	}
	display, err := prompt(tr("Display name", "Nome visualizzato"), name)
	if err != nil {
		return err
	}
	pw, err := readNewPassword()
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	now := time.Now()
	u := &store.User{ID: auth.NewID(), Username: name, DisplayName: display, PassHash: hash,
		IsAdmin: true, Active: true, CanCreate: true, CanShare: true, CanDeleteOthers: true, CreatedAt: now, Color: "blue"}
	mfaAll := false
	if !*skipMFA {
		fmt.Println(tr("\n== Two-factor authentication (web UI) ==", "\n== Verifica in due passaggi (interfaccia web) =="))
		en, err := mfa.Begin(st.Key(), u, now)
		if err != nil {
			return err
		}
		fmt.Println(tr("Scan this QR code with an authenticator app (Aegis, 2FAS, Google/Microsoft Authenticator, ...):",
			"Inquadra questo QR code con un'app di autenticazione (Aegis, 2FAS, Google/Microsoft Authenticator, ...):"))
		if err := printQR(en.URI); err != nil {
			return err
		}
		fmt.Println(tr("Or enter the key manually:", "Oppure inserisci la chiave a mano:"), totp.Group(en.Secret))
		fmt.Println(tr("(time-based, SHA1, 6 digits, 30 seconds)", "(basata sul tempo, SHA1, 6 cifre, 30 secondi)"))
		var codes []string
		for i := 0; ; i++ {
			code, err := prompt(tr("Code shown by the app", "Codice mostrato dall'app"), "")
			if err != nil {
				return err
			}
			codes, err = mfa.Confirm(st.Key(), u, code, time.Now())
			if err == nil {
				break
			}
			if i == 4 {
				return errors.New(tr("too many wrong codes; run the installer again", "troppi codici errati; rilancia l'installer"))
			}
			fmt.Println(tr("Wrong code, try again (check the phone clock).", "Codice errato, riprova (controlla l'ora del telefono)."))
		}
		fmt.Println(tr("\nRecovery codes (each works once if you lose the phone). Store them now:",
			"\nCodici di recupero (ognuno vale una volta se perdi il telefono). Conservali ora:"))
		for _, c := range codes {
			fmt.Println("   ", c)
		}
		mfaAll = yes(tr("\nRequire two-factor authentication for every user?", "\nRendere obbligatoria la verifica in due passaggi per tutti gli utenti?"), false)
	}
	err = st.Update(func(d *store.Data) error {
		if len(d.Users) > 0 {
			return errors.New("users appeared meanwhile")
		}
		d.Users = append(d.Users, u)
		if pub != "" {
			d.Settings.PublicURL = pub
		}
		d.Settings.MFARequired = mfaAll
		return nil
	})
	if err != nil {
		return err
	}
	fmt.Printf(tr("\nAdministrator %q created.\n", "\nAmministratore %q creato.\n"), name)
	return nil
}

// normUser applies the same username rule as the API and the import check.
func normUser(s string) (string, bool) {
	n, ok := store.NormUsername(s)
	if !ok {
		return "", false
	}
	return n, true
}

func cmdPairing(args []string) error {
	fs := flag.NewFlagSet("pairing-code", flag.ExitOnError)
	data := dataFlag(fs)
	user := fs.String("user", "", "username")
	_ = fs.Parse(args)
	st, err := store.Open(*data)
	if err != nil {
		return err
	}
	defer st.Close()
	code, digest, err := pairing.New()
	if err != nil {
		return err
	}
	var server string
	now := time.Now()
	err = st.Update(func(d *store.Data) error {
		u := d.UserByName(strings.ToLower(*user))
		if u == nil || !u.Active {
			return fmt.Errorf("user %q not found or disabled", *user)
		}
		if server = d.Settings.PublicURL; server == "" {
			return errors.New("public URL not set (hestia-server settings --public-url https://...)")
		}
		return pairing.Add(d, u.ID, digest, now, pairing.TTL, false, "")
	})
	if err != nil {
		return err
	}
	fmt.Println(tr("\n== Pair the Android app ==", "\n== Associa l'app Android =="))
	fmt.Println(tr("In the app choose \"Scan QR code\" and frame this code:", "Nell'app scegli \"Scansiona QR code\" e inquadra questo codice:"))
	if err := printQR(pairing.URI(server, code)); err != nil {
		return err
	}
	fmt.Println(tr("Or choose \"Enter manually\":", "Oppure scegli \"Inserisci a mano\":"))
	fmt.Println("   Server:", server)
	fmt.Println(tr("   Code:  ", "   Codice:"), code)
	fmt.Println(tr("Valid once, until", "Valido una volta, fino alle"), now.Add(pairing.TTL).Format("15:04"), tr("(10 minutes).", "(10 minuti)."))
	return nil
}

func cmdSettings(args []string) error {
	fs := flag.NewFlagSet("settings", flag.ExitOnError)
	data := dataFlag(fs)
	pub := fs.String("public-url", "", "https:// address of this server")
	repo := fs.String("repo-url", "", "release repository (https://host/owner/repo)")
	_ = fs.Parse(args)
	st, err := store.Open(*data)
	if err != nil {
		return err
	}
	defer st.Close()
	return st.Update(func(d *store.Data) error {
		if *pub != "" {
			p, ok := pairing.ValidServer(*pub)
			if !ok {
				return fmt.Errorf("invalid public URL %q", *pub)
			}
			d.Settings.PublicURL = p
		}
		if *repo != "" {
			r, err := release.NormalizeRepoURL(*repo)
			if err != nil {
				return err
			}
			d.Settings.RepoURL = r
		}
		return nil
	})
}

func cmdInfo(args []string) error {
	fs := flag.NewFlagSet("info", flag.ExitOnError)
	data := dataFlag(fs)
	_ = fs.Parse(args)
	out := map[string]any{"version": version.Version, "schemaSupported": store.SchemaVersion, "exists": false}
	if raw, err := os.ReadFile(*data); err == nil {
		var h struct {
			Schema int `json:"schema"`
			Users  []struct {
				Username string `json:"username"`
				IsAdmin  bool   `json:"isAdmin"`
				Active   bool   `json:"active"`
			} `json:"users"`
			Settings store.Settings `json:"settings"`
		}
		if err := json.Unmarshal(raw, &h); err != nil {
			return err
		}
		admins := []string{}
		for _, u := range h.Users {
			if u.IsAdmin && u.Active {
				admins = append(admins, u.Username)
			}
		}
		out["exists"], out["schema"], out["users"], out["publicUrl"], out["admins"] = true, h.Schema, len(h.Users), h.Settings.PublicURL, admins
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}

// ---- export / import (CLI) ----

func readArchivePassword(confirm bool) (string, error) {
	fd := int(os.Stdin.Fd())
	if !isTerminal(fd) {
		line, err := stdin.ReadString('\n')
		if err != nil && line == "" {
			return "", errors.New("archive password expected on stdin")
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	p1, err := promptNoEcho(fd, "Archive password: ")
	if err != nil || !confirm {
		return p1, err
	}
	p2, err := promptNoEcho(fd, "Repeat archive password: ")
	if err != nil {
		return "", err
	}
	if p1 != p2 {
		return "", errors.New("passwords do not match")
	}
	return p1, nil
}

func cmdExport(args []string) error {
	fs := flag.NewFlagSet("export", flag.ExitOnError)
	data := dataFlag(fs)
	out := fs.String("out", "", "output file")
	_ = fs.Parse(args)
	if *out == "" {
		return errors.New("--out is required")
	}
	pw, err := readArchivePassword(true)
	if err != nil {
		return err
	}
	// Read-only: works while the service runs (writes are atomic renames).
	dir := filepath.Dir(*data)
	raw, err := os.ReadFile(*data)
	if err != nil {
		return err
	}
	key, err := os.ReadFile(filepath.Join(dir, "master.key"))
	if err != nil {
		return err
	}
	_, schema, err := store.Migrate(raw)
	if err != nil {
		return err
	}
	files := []archive.File{{Name: "data.json", Data: raw}, {Name: "master.key", Data: key}}
	if env, err := system.ReadEnv(system.DefaultPaths().EnvFile()); err == nil {
		days, _ := strconv.Atoi(env["HESTIA_SESSION_DAYS"])
		b, _ := json.Marshal(updater.ImportConfig{SessionDays: days})
		files = append(files, archive.File{Name: "config.json", Data: b})
	}
	ents, _ := os.ReadDir(filepath.Join(dir, "avatars"))
	for _, e := range ents {
		if e.Type().IsRegular() && len(e.Name()) == 36 && strings.HasSuffix(e.Name(), ".jpg") {
			files = append(files, archive.File{Name: "avatars/" + e.Name(), Path: filepath.Join(dir, "avatars", e.Name())})
		}
	}
	f, err := os.OpenFile(*out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	err = archive.Write(f, pw, archive.Header{App: version.Version, Schema: schema, Created: time.Now().UTC(), Host: archive.SafeHost()}, files)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(*out)
		return err
	}
	fmt.Println("exported to", *out)
	return nil
}

func cmdImport(args []string) error {
	fs := flag.NewFlagSet("import", flag.ExitOnError)
	arch := fs.String("archive", "", "archive file")
	force := fs.Bool("force", false, "replace existing data (a backup copy is kept)")
	_ = fs.Parse(args)
	p := system.DefaultPaths()
	if os.Geteuid() != 0 && p.Root == "" {
		return errors.New("run as root")
	}
	if err := os.MkdirAll(p.DataDir(), 0o700); err != nil {
		return err
	}
	// One lock for the whole import (replace, load, restore on failure).
	lf, err := store.OpenLock(p.DataFile())
	if err != nil {
		if errors.Is(err, store.ErrLocked) {
			return errors.New("the service is running: stop it first (or import from the web UI)")
		}
		return err
	}
	defer lf.Close()
	existing := false
	if _, err := os.Stat(p.DataFile()); err == nil {
		if !*force {
			return errors.New("this instance already has data (use the web UI, or --force)")
		}
		existing = true
	}
	f, err := os.Open(*arch)
	if err != nil {
		return err
	}
	defer f.Close()
	pw, err := readArchivePassword(false)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "hestia-import-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	staged := filepath.Join(tmp, "x")
	h, err := archive.Extract(f, pw, staged)
	if err != nil {
		return err
	}
	if err := updater.ValidateStaged(staged); err != nil {
		return err
	}
	if err := os.MkdirAll(p.DataDir(), 0o700); err != nil {
		return err
	}
	// Existing data is kept aside (root-only, created 0600 before any byte
	// is written) and put back automatically if the import fails.
	// The service account must exist: the imported files are handed to it.
	uid, gid, err := system.LookupUser(system.ServiceUser)
	if err != nil {
		return fmt.Errorf("service account %q not found (install Hestia first), nothing changed: %w", system.ServiceUser, err)
	}
	bk := ""
	if existing {
		if bk, err = backupDataDir(p); err != nil {
			return fmt.Errorf("backup of existing data failed, nothing changed: %w", err)
		}
		fmt.Println("existing data saved to", bk)
	}
	// The import may also change the environment file (session length):
	// keep it to put it back together with the data.
	envBefore, envErr := os.ReadFile(p.EnvFile())
	if envErr != nil && !errors.Is(envErr, os.ErrNotExist) {
		return fmt.Errorf("cannot read %s, nothing changed: %w", p.EnvFile(), envErr)
	}
	restore := func(cause error) error {
		var errs []string
		if errors.Is(envErr, os.ErrNotExist) {
			if err := os.Remove(p.EnvFile()); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, err.Error())
			}
		} else if err := system.WriteFileAtomic(p.EnvFile(), envBefore, 0o640); err != nil {
			errs = append(errs, err.Error())
		}
		if bk != "" {
			if err := restoreDataDir(p, bk); err != nil {
				errs = append(errs, err.Error())
			}
		}
		if len(errs) > 0 {
			return fmt.Errorf("%v; automatic restore FAILED (%s): restore %s by hand", cause, strings.Join(errs, "; "), bk)
		}
		if bk == "" {
			return cause
		}
		return fmt.Errorf("%v; previous data and configuration restored", cause)
	}
	if err := updater.ApplyImportFiles(p, staged); err != nil {
		return restore(err)
	}
	st, err := store.OpenHeld(p.DataFile(), lf) // runs the data migrations
	if err != nil {
		return restore(err)
	}
	st.Close()
	// Success only if the service account can own every file: otherwise
	// the service would fail to read the data it was just given.
	err = filepath.WalkDir(p.DataDir(), func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Lchown(path, uid, gid)
	})
	if err != nil {
		return restore(fmt.Errorf("cannot give the data to %s: %w", system.ServiceUser, err))
	}
	// Same retention as the web updater: the newest copies of each family
	// are kept (this run's copy is the newest one).
	updater.PruneBackups(p)
	fmt.Printf("restored archive from %s (Hestia %s, schema %d -> %d)\n", h.Created.Format("2006-01-02 15:04"), h.App, h.Schema, store.SchemaVersion)
	return nil
}

// backupDataDir writes a root-only tar.gz of the data directory (without
// the spool) into the updater backup directory.
func backupDataDir(p system.Paths) (string, error) {
	if err := os.MkdirAll(p.BackupDir(), 0o700); err != nil {
		return "", err
	}
	_ = os.Chmod(p.BackupDir(), 0o700)
	bk := filepath.Join(p.BackupDir(), updater.PreImportPrefix+updater.BackupName(time.Now(), "data"))
	out, err := os.OpenFile(bk, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	var stderr strings.Builder
	cmd := exec.Command("tar", "-czf", "-", "-C", p.DataDir(), "--exclude=./spool", "--exclude=./data.json.lock", "--exclude=./.restore-*", ".")
	cmd.Stdout, cmd.Stderr = out, &stderr
	err = cmd.Run()
	if cerr := out.Sync(); err == nil {
		err = cerr
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(bk)
		return "", fmt.Errorf("%v %s", err, strings.TrimSpace(stderr.String()))
	}
	// Read it back completely: a copy that cannot be read is no copy.
	if err := checkTarGz(bk); err != nil {
		os.Remove(bk)
		return "", fmt.Errorf("the copy is not readable: %w", err)
	}
	return bk, nil
}

// checkTarGz reads a whole tar.gz (every entry and the gzip checksum).
func checkTarGz(path string) error {
	if out, err := exec.Command("tar", "-tzf", path).CombinedOutput(); err != nil {
		return fmt.Errorf("%v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// rename is os.Rename (replaced in tests to simulate a failure).
var rename = os.Rename

// restoreDataDir puts a backupDataDir archive back. The archive is checked
// and extracted into a staging directory INSIDE the data directory (same
// filesystem even when /var/lib/hestia is its own volume, so every rename
// below is atomic). The current files are first moved aside, also inside
// the data directory, and put back if any step fails; they are deleted only
// once the restored files are all in place.
func restoreDataDir(p system.Paths, bk string) error {
	if err := checkTarGz(bk); err != nil {
		return fmt.Errorf("backup %s unreadable, current files left as they are: %w", bk, err)
	}
	dir := p.DataDir()
	stage, err := os.MkdirTemp(dir, ".restore-new-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if out, err := exec.Command("tar", "-xzf", bk, "-C", stage).CombinedOutput(); err != nil {
		return fmt.Errorf("extracting %s failed, current files left as they are: %v %s", bk, err, out)
	}
	aside, err := os.MkdirTemp(dir, ".restore-old-")
	if err != nil {
		return err
	}
	// Never moved or replaced: the service's spool, the lock held by the
	// caller, and this function's own working directories.
	keep := func(name string) bool {
		return name == "spool" || name == "data.json.lock" || name == filepath.Base(stage) || name == filepath.Base(aside)
	}
	staged, err := os.ReadDir(stage)
	if err != nil {
		os.Remove(aside)
		return err
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		os.Remove(aside)
		return err
	}
	var moved []string  // current entries moved aside
	var placed []string // restored entries put in place
	undo := func(cause error) error {
		for _, n := range placed {
			os.RemoveAll(filepath.Join(dir, n))
		}
		var bad []string
		for _, n := range moved {
			if err := rename(filepath.Join(aside, n), filepath.Join(dir, n)); err != nil {
				bad = append(bad, n)
			}
		}
		if len(bad) > 0 {
			return fmt.Errorf("%v; the previous files %v are still in %s", cause, bad, aside)
		}
		os.RemoveAll(aside)
		return fmt.Errorf("%v; current files left as they were", cause)
	}
	for _, e := range ents {
		if keep(e.Name()) || strings.HasPrefix(e.Name(), ".restore-") {
			continue
		}
		if err := rename(filepath.Join(dir, e.Name()), filepath.Join(aside, e.Name())); err != nil {
			return undo(err)
		}
		moved = append(moved, e.Name())
	}
	for _, e := range staged {
		if e.Name() == "spool" || e.Name() == "data.json.lock" {
			continue
		}
		if err := rename(filepath.Join(stage, e.Name()), filepath.Join(dir, e.Name())); err != nil {
			return undo(err)
		}
		placed = append(placed, e.Name())
	}
	return os.RemoveAll(aside)
}

// ---- system integration (root) ----

func cmdSystem(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: hestia-server system configure|apply|render-nginx")
	}
	p := system.DefaultPaths()
	switch args[0] {
	case "configure":
		fs := flag.NewFlagSet("configure", flag.ExitOnError)
		domain := fs.String("domain", "", "public DNS name")
		tlsMode := fs.String("tls", "letsencrypt", "letsencrypt | custom")
		cert := fs.String("cert", "", "certificate (custom)")
		key := fs.String("key", "", "private key (custom)")
		nginx := fs.String("nginx", "managed", "managed | none")
		listen := fs.String("listen", "", "API listen address (127.0.0.1:PORT)")
		_ = fs.Parse(args[1:])
		c, _ := p.LoadConfig()
		d := strings.ToLower(strings.TrimSpace(*domain))
		if !system.ValidDomain(d) {
			return fmt.Errorf("invalid domain %q", *domain)
		}
		c.Domain = d
		c.TLS.Mode = *tlsMode
		c.TLS.Webroot = "/var/www/acme-hestia"
		switch *tlsMode {
		case "letsencrypt":
			c.TLS.Cert, c.TLS.Key = "/etc/letsencrypt/live/"+d+"/fullchain.pem", "/etc/letsencrypt/live/"+d+"/privkey.pem"
		case "custom":
			if !filepath.IsAbs(*cert) || !filepath.IsAbs(*key) {
				return errors.New("--cert and --key must be absolute paths")
			}
			c.TLS.Cert, c.TLS.Key = *cert, *key
		default:
			return fmt.Errorf("unknown tls mode %q", *tlsMode)
		}
		c.Nginx.Managed = *nginx == "managed"
		if c.Nginx.Managed && c.Nginx.Site == "" {
			c.Nginx.Site, c.Nginx.Enabled, c.Nginx.RateLimit = system.DefaultNginxPaths(p, d)
		}
		if err := os.MkdirAll(p.EtcDir(), 0o750); err != nil {
			return err
		}
		if *listen != "" {
			if !strings.HasPrefix(*listen, "127.0.0.1:") && !strings.HasPrefix(*listen, "[::1]:") {
				return errors.New("--listen must be a loopback address (nginx is the public side)")
			}
			if err := system.SetEnv(p.EnvFile(), map[string]string{"HESTIA_LISTEN": *listen}); err != nil {
				return err
			}
		}
		return p.SaveConfig(c)
	case "apply":
		fs := flag.NewFlagSet("apply", flag.ExitOnError)
		start := fs.Bool("start", false, "restart hestia.service at the end")
		_ = fs.Parse(args[1:])
		a := &system.Applier{P: p, Run: system.ExecRunner{}, Start: *start,
			Log: func(f string, a ...any) { fmt.Printf(f+"\n", a...) }}
		ch, err := a.Apply()
		if err == nil && len(ch) == 0 {
			fmt.Println("system already up to date")
		}
		return err
	case "render-nginx":
		c, err := p.LoadConfig()
		if err != nil {
			return err
		}
		rate, site, err := system.RenderNginx(p, c)
		fmt.Print(rate, "\n", site)
		return err
	}
	return fmt.Errorf("unknown system command %q", args[0])
}

// cmdAdopt upgrades an installation made with Hestia 1.x (binary in
// /usr/local/bin, no update helper) to this version as one transaction.
func cmdAdopt(args []string) error {
	fs := flag.NewFlagSet("adopt", flag.ExitOnError)
	domain := fs.String("domain", "", "public DNS name of the existing site")
	pubkey := fs.String("pubkey", "", "trusted update key to install (update.pub)")
	repo := fs.String("repo-url", "", "release repository for update checks")
	_ = fs.Parse(args)
	p := system.DefaultPaths()
	if os.Geteuid() != 0 && p.Root == "" {
		return errors.New("run as root")
	}
	d := strings.ToLower(strings.TrimSpace(*domain))
	if !system.ValidDomain(d) {
		return fmt.Errorf("invalid --domain %q", *domain)
	}
	if _, err := os.Stat(p.DataFile()); err != nil {
		return fmt.Errorf("no existing data at %s: use the installer instead", p.DataFile())
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	var pubText []byte
	if *pubkey != "" {
		if pubText, err = os.ReadFile(*pubkey); err != nil {
			return err
		}
		if _, err := release.ParsePublic(string(pubText)); err != nil {
			return err
		}
	}
	from := "unknown"
	for _, b := range []string{p.Binary(), p.BinLink()} {
		if out, err := exec.Command(b, "-version").Output(); err == nil {
			f := strings.Fields(string(out))
			from = f[len(f)-1]
			break
		}
	}
	c, _ := p.LoadConfig()
	c.Domain = d
	c.TLS.Mode, c.TLS.Webroot = "letsencrypt", "/var/www/acme-hestia"
	c.TLS.Cert, c.TLS.Key = "/etc/letsencrypt/live/"+d+"/fullchain.pem", "/etc/letsencrypt/live/"+d+"/privkey.pem"
	c.Nginx.Managed = true
	c.Nginx.TakeOver = true // adopt the 1.x site file
	c.Nginx.Site, c.Nginx.Enabled, c.Nginx.RateLimit = system.DefaultNginxPaths(p, d)
	if _, err := os.Stat(p.Abs(c.TLS.Cert)); err != nil {
		return fmt.Errorf("certificate %s not found: %w", c.TLS.Cert, err)
	}
	w := updater.New()
	w.P = p
	runAs := func(args ...string) error {
		cmd := exec.Command(p.Binary(), args...)
		if uid, gid, err := system.LookupUser(system.ServiceUser); err == nil && os.Geteuid() == 0 {
			cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid), Groups: []uint32{}}}
		}
		cmd.Dir = "/"
		out, err := cmd.CombinedOutput()
		if s := strings.TrimSpace(string(out)); s != "" {
			w.Logf("%s", s)
		}
		return err
	}
	return w.Adopt(from, []string{c.Nginx.Site, c.Nginx.Enabled, c.Nginx.RateLimit}, func() error {
		if err := p.SaveConfig(c); err != nil {
			return err
		}
		b, err := os.ReadFile(self)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(p.LibDir(), 0o755); err != nil {
			return err
		}
		if err := system.WriteFileAtomic(p.Binary(), b, 0o755); err != nil {
			return err
		}
		if pubText != nil {
			if err := system.WriteFileAtomic(p.UpdatePub(), pubText, 0o644); err != nil {
				return err
			}
		}
		if err := os.MkdirAll(p.SpoolDir(), 0o700); err != nil {
			return err
		}
		if uid, gid, err := system.LookupUser(system.ServiceUser); err == nil {
			_ = os.Lchown(p.SpoolDir(), uid, gid)
		}
		if err := runAs("migrate-data", "--data", p.DataFile()); err != nil {
			return fmt.Errorf("data migration: %w", err)
		}
		args := []string{"settings", "--data", p.DataFile(), "--public-url", "https://" + d}
		if *repo != "" {
			args = append(args, "--repo-url", *repo)
		}
		return runAs(args...)
	})
}

func cmdPackageVerify(args []string) error {
	fs := flag.NewFlagSet("package-verify", flag.ExitOnError)
	dir := fs.String("dir", ".", "extracted package directory")
	pub := fs.String("pub", "", "trusted public key file")
	allowUnsigned := fs.Bool("allow-unsigned", false, "accept a package without a valid signature")
	_ = fs.Parse(args)
	var keys []ed25519.PublicKey
	if *pub != "" {
		k, err := release.LoadTrusted(*pub)
		if err != nil {
			return err
		}
		keys = k
	}
	m, signed, err := release.VerifyDir(*dir, keys, !*allowUnsigned)
	if err != nil {
		return err
	}
	state := "checksums OK, NOT signature-checked"
	if signed {
		state = "checksums and signature OK"
	}
	fmt.Printf("package %s: %s\n", m.Version, state)
	return nil
}

// ---- legacy admin commands ----

func cliCreateAdmin(st *store.Store, username string) error {
	name, ok := normUser(username)
	if !ok {
		return errors.New("invalid username")
	}
	pw, err := readNewPassword()
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	err = st.Update(func(d *store.Data) error {
		if d.UserByName(name) != nil {
			return fmt.Errorf("user %q already exists", name)
		}
		d.Users = append(d.Users, &store.User{
			ID: auth.NewID(), Username: name, DisplayName: name, PassHash: hash,
			IsAdmin: true, Active: true, CanCreate: true, CanShare: true,
			CanDeleteOthers: true, CreatedAt: time.Now(), Color: "blue",
		})
		return nil
	})
	if err == nil {
		fmt.Printf("administrator %q created\n", name)
	}
	return err
}

// cliResetPassword is the emergency path (also clears the second factor,
// e.g. when the only admin lost the phone and the recovery codes).
func cliResetPassword(st *store.Store, username string) error {
	name := strings.ToLower(strings.TrimSpace(username))
	pw, err := readNewPassword()
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	err = st.Update(func(d *store.Data) error {
		u := d.UserByName(name)
		if u == nil {
			return fmt.Errorf("user %q not found", name)
		}
		u.PassHash = hash
		u.MFA = nil
		d.DropSessions(u.ID)
		// Account recovery: codes and links issued before it stop working
		// (already paired apps are kept: revoke them from the web UI).
		d.DropPairingCodes(u.ID)
		return nil
	})
	if err == nil {
		fmt.Printf("password of %q updated, second factor cleared, web sessions and pending pairing codes revoked\n", name)
	}
	return err
}

func readNewPassword() (string, error) {
	fd := int(os.Stdin.Fd())
	if !isTerminal(fd) {
		line, err := stdin.ReadString('\n')
		if err != nil && line == "" {
			return "", fmt.Errorf("read password from stdin: %w", err)
		}
		pw := strings.TrimRight(line, "\r\n")
		return pw, auth.ValidatePassword(pw)
	}
	// On a terminal a typo is answered with another try, not an error.
	for i := 0; i < 5; i++ {
		p1, err := promptNoEcho(fd, tr("New password: ", "Nuova password: "))
		if err != nil {
			return "", err
		}
		if err := auth.ValidatePassword(p1); err != nil {
			fmt.Fprintf(os.Stderr, tr("Too short or not valid: at least %d characters.\n", "Troppo corta o non valida: almeno %d caratteri.\n"), auth.MinPasswordLen)
			continue
		}
		p2, err := promptNoEcho(fd, tr("Repeat password: ", "Ripeti la password: "))
		if err != nil {
			return "", err
		}
		if p1 != p2 {
			fmt.Fprintln(os.Stderr, tr("The two passwords do not match, try again.", "Le due password non coincidono, riprova."))
			continue
		}
		return p1, nil
	}
	return "", errors.New(tr("too many attempts", "troppi tentativi"))
}

func isTerminal(fd int) bool {
	var t syscall.Termios
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.TCGETS, uintptr(unsafe.Pointer(&t)))
	return e == 0
}

func promptNoEcho(fd int, prompt string) (string, error) {
	var old syscall.Termios
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.TCGETS, uintptr(unsafe.Pointer(&old))); e != 0 {
		return "", e
	}
	nt := old
	nt.Lflag &^= syscall.ECHO
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.TCSETS, uintptr(unsafe.Pointer(&nt))); e != 0 {
		return "", e
	}
	defer func() {
		syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.TCSETS, uintptr(unsafe.Pointer(&old)))
		fmt.Fprintln(os.Stderr)
	}()
	fmt.Fprint(os.Stderr, prompt)
	line, err := stdin.ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
