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

// Package system describes and converges everything Hestia installs outside
// its data directory: service user, directories and permissions, binary
// location, environment file, systemd units and the nginx site. Apply is
// idempotent ("desired state"), so the installer, the updater and a
// manual repair all run the same code, whatever version they start from.
package system

import (
	"bufio"
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"text/template"
	"time"
)

//go:embed templates/*
var templates embed.FS

// ServiceUser runs the API.
const ServiceUser = "hestia"

// Units installed and enabled by Apply.
var Units = []string{"hestia.service", "hestia-updater.service", "hestia-updater.path",
	"hestia-update-check.service", "hestia-update-check.timer", "hestia-update-recover.service"}

// Paths of the installation. Root is "" in production; tests point it to a
// temporary directory (HESTIA_TEST_ROOT).
type Paths struct{ Root string }

// DefaultPaths honours HESTIA_TEST_ROOT (test harnesses only).
func DefaultPaths() Paths { return Paths{Root: os.Getenv("HESTIA_TEST_ROOT")} }

func (p Paths) j(s string) string { return filepath.Join(p.Root, s) }

func (p Paths) EtcDir() string     { return p.j("/etc/hestia") }
func (p Paths) EnvFile() string    { return p.j("/etc/hestia/hestia.env") }
func (p Paths) SystemFile() string { return p.j("/etc/hestia/system.json") }
func (p Paths) UpdatePub() string  { return p.j("/etc/hestia/update.pub") }
func (p Paths) LibDir() string     { return p.j("/usr/local/lib/hestia") }
func (p Paths) Binary() string     { return p.j("/usr/local/lib/hestia/hestia-server") }
func (p Paths) BinLink() string    { return p.j("/usr/local/bin/hestia-server") }
func (p Paths) DataDir() string    { return p.j("/var/lib/hestia") }
func (p Paths) DataFile() string   { return p.j("/var/lib/hestia/data.json") }
func (p Paths) SpoolDir() string   { return p.j("/var/lib/hestia/spool") }
func (p Paths) UpdDir() string     { return p.j("/var/lib/hestia-updater") }
func (p Paths) BackupDir() string  { return p.j("/var/lib/hestia-updater/backups") }
func (p Paths) WorkDir() string    { return p.j("/var/lib/hestia-updater/work") }
func (p Paths) StatusFile() string { return p.j("/var/lib/hestia-updater/status.json") }
func (p Paths) LogFile() string    { return p.j("/var/lib/hestia-updater/update.log") }
func (p Paths) Journal() string    { return p.j("/var/lib/hestia-updater/journal.json") }
func (p Paths) LockFile() string   { return p.j("/var/lib/hestia-updater/lock") }
func (p Paths) UnitDir() string    { return p.j("/etc/systemd/system") }
func (p Paths) Unit(n string) string {
	return filepath.Join(p.UnitDir(), n)
}

// Abs maps a real absolute path into Root (for paths stored in system.json).
func (p Paths) Abs(s string) string { return p.j(s) }

// Config is /etc/hestia/system.json: machine-specific integration settings
// (never exported: a migrated instance is configured by its installer).
type Config struct {
	Domain string `json:"domain"`
	Nginx  struct {
		Managed bool `json:"managed"`
		// TakeOver allows replacing an existing (unmarked) site file and
		// link once: set only by "adopt" for a 1.x installation.
		TakeOver  bool   `json:"takeOver,omitempty"`
		Site      string `json:"site,omitempty"`      // vhost file
		Enabled   string `json:"enabled,omitempty"`   // sites-enabled link ("" on conf.d layouts)
		RateLimit string `json:"rateLimit,omitempty"` // http-level limit_req zones
	} `json:"nginx"`
	TLS struct {
		Mode    string `json:"mode"` // "letsencrypt" | "custom"
		Cert    string `json:"cert,omitempty"`
		Key     string `json:"key,omitempty"`
		Webroot string `json:"webroot,omitempty"` // ACME http-01
	} `json:"tls"`
}

var domainRe = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

// ValidDomain checks a DNS name.
func ValidDomain(d string) bool { return len(d) <= 253 && domainRe.MatchString(d) }

// LoadConfig reads system.json (missing file = zero config).
func (p Paths) LoadConfig() (Config, error) {
	var c Config
	b, err := os.ReadFile(p.SystemFile())
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	err = json.Unmarshal(b, &c)
	return c, err
}

// SaveConfig writes system.json (root:hestia 0640).
func (p Paths) SaveConfig(c Config) error {
	if c.Domain != "" && !ValidDomain(c.Domain) {
		return fmt.Errorf("invalid domain %q", c.Domain)
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	return writeFileAtomic(p.SystemFile(), append(b, '\n'), 0o640)
}

// DefaultNginxPaths picks the layout used by the distribution.
func DefaultNginxPaths(p Paths, domain string) (site, enabled, ratelimit string) {
	ratelimit = "/etc/nginx/conf.d/hestia-ratelimit.conf"
	if st, err := os.Stat(p.j("/etc/nginx/sites-available")); err == nil && st.IsDir() {
		return "/etc/nginx/sites-available/" + domain, "/etc/nginx/sites-enabled/" + domain, ratelimit
	}
	return "/etc/nginx/conf.d/hestia-" + domain + ".conf", "", ratelimit
}

// ---- command runner ----

// Runner executes system commands (faked in tests).
type Runner interface {
	Run(name string, args ...string) (string, error)
}

// ExecRunner runs real commands with a timeout.
type ExecRunner struct{}

func (ExecRunner) Run(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	s := strings.TrimSpace(string(out))
	if err != nil {
		return s, fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, s)
	}
	return s, nil
}

// ---- environment file ----

// EnvDefaults are written for missing keys only (existing values are kept).
var EnvDefaults = [][2]string{
	{"HESTIA_LISTEN", "127.0.0.1:8095"},
	{"HESTIA_DATA", "/var/lib/hestia/data.json"},
	{"HESTIA_TRUST_PROXY", "true"},
	{"HESTIA_SESSION_DAYS", "90"},
	{"HESTIA_REQUIRE_HTTPS", "true"},
}

// ReadEnv parses KEY=VALUE lines.
func ReadEnv(path string) (map[string]string, error) {
	out := map[string]string{}
	b, err := os.ReadFile(path)
	if err != nil {
		return out, err
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		ln := strings.TrimSpace(sc.Text())
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		k, v, ok := strings.Cut(ln, "=")
		if ok {
			out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return out, nil
}

// SetEnv sets (or adds) keys in the env file, keeping comments and order.
func SetEnv(path string, kv map[string]string) error {
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for k, v := range kv {
		if !regexp.MustCompile(`^HESTIA_[A-Z_]+$`).MatchString(k) || strings.ContainsAny(v, "\n\r\"'`$\\") {
			return fmt.Errorf("invalid env entry %s", k)
		}
	}
	var lines []string
	done := map[string]bool{}
	if len(b) > 0 {
		lines = strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	}
	for i, ln := range lines {
		k, _, ok := strings.Cut(strings.TrimSpace(ln), "=")
		k = strings.TrimSpace(k)
		if v, set := kv[k]; ok && set && !strings.HasPrefix(strings.TrimSpace(ln), "#") {
			lines[i] = k + "=" + v
			done[k] = true
		}
	}
	keys := make([]string, 0, len(kv))
	for k := range kv {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !done[k] {
			lines = append(lines, k+"="+kv[k])
		}
	}
	return writeFileAtomic(path, []byte(strings.Join(lines, "\n")+"\n"), 0o640)
}

// Listen returns the API address from the env file.
func (p Paths) Listen() string {
	env, _ := ReadEnv(p.EnvFile())
	if v := env["HESTIA_LISTEN"]; v != "" {
		return v
	}
	return "127.0.0.1:8095"
}

// ---- apply ----

// Applier converges the system.
type Applier struct {
	P      Paths
	Run    Runner
	Log    func(format string, args ...any)
	NoUser bool // tests: do not create the account / chown
	// Start enables and (re)starts hestia.service at the end.
	Start bool
}

func (a *Applier) logf(f string, args ...any) {
	if a.Log != nil {
		a.Log(f, args...)
	}
}

type unitData struct {
	Binary, DataDir, SpoolDir, EnvFile, User string
}

// RenderUnits returns the unit files for p.
func RenderUnits(p Paths) (map[string]string, error) {
	// Unit files always carry real (production) paths.
	d := unitData{Binary: "/usr/local/lib/hestia/hestia-server", DataDir: "/var/lib/hestia",
		SpoolDir: "/var/lib/hestia/spool", EnvFile: "/etc/hestia/hestia.env", User: ServiceUser}
	out := map[string]string{}
	for _, u := range Units {
		s, err := render("templates/"+u, d)
		if err != nil {
			return nil, err
		}
		out[u] = s
	}
	return out, nil
}

// NginxData feeds the site template.
type NginxData struct {
	Domain, Listen, Cert, Key, Webroot string
	TLS                                bool
	// IPv6: also listen on [::]. Off when the kernel has no IPv6 (booted
	// with ipv6.disable=1, some VPS and containers): nginx would refuse a
	// [::] listener there and the whole configuration test would fail.
	IPv6 bool
}

// ipv6Available reports whether the kernel supports IPv6 sockets
// (variable for tests).
var ipv6Available = func() bool {
	_, err := os.Stat("/proc/net/if_inet6")
	return err == nil
}

// ErrCertNotVisible: an own certificate configured in system.json cannot be
// seen by this process.
var ErrCertNotVisible = errors.New("own certificate or key not readable")

// RenderNginx returns the rate-limit snippet and the site file.
func RenderNginx(p Paths, c Config) (rate, site string, err error) {
	d := NginxData{Domain: c.Domain, Listen: p.Listen(), Cert: c.TLS.Cert, Key: c.TLS.Key, Webroot: c.TLS.Webroot, IPv6: ipv6Available()}
	if d.Webroot == "" {
		d.Webroot = "/var/www/acme-hestia"
	}
	// Let's Encrypt: HTTPS only once the certificate exists (the first run
	// needs the plain-HTTP site for the ACME challenge). Own certificate:
	// always HTTPS; if its files cannot be seen the configuration is
	// refused, never silently turned into an HTTP-only site (an update
	// would otherwise take HTTPS down and still report success).
	if c.TLS.Cert != "" && c.TLS.Key != "" {
		_, e1 := os.Stat(p.Abs(c.TLS.Cert))
		_, e2 := os.Stat(p.Abs(c.TLS.Key))
		switch {
		case e1 == nil && e2 == nil:
			d.TLS = true
		case c.TLS.Mode == "custom":
			return "", "", fmt.Errorf("%w: %s or %s: %v %v", ErrCertNotVisible, c.TLS.Cert, c.TLS.Key, e1, e2)
		}
	}
	if rate, err = render("templates/nginx-ratelimit.conf", d); err != nil {
		return
	}
	site, err = render("templates/nginx-site.conf", d)
	return
}

func render(name string, data any) (string, error) {
	t, err := template.ParseFS(templates, name)
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	err = t.Execute(&b, data)
	return b.String(), err
}

// Apply converges everything and returns a list of changes.
func (a *Applier) Apply() ([]string, error) {
	p := a.P
	var changes []string
	note := func(f string, args ...any) {
		m := fmt.Sprintf(f, args...)
		changes = append(changes, m)
		a.logf("%s", m)
	}
	uid, gid := -1, -1
	if !a.NoUser {
		var err error
		if uid, gid, err = LookupUser(ServiceUser); err == nil {
			if err := CheckServiceAccount(uid, gid); err != nil {
				return changes, err
			}
		} else {
			if _, err := a.Run.Run("useradd", "--system", "--home-dir", "/var/lib/hestia", "--no-create-home",
				"--shell", nologin(), "--user-group", ServiceUser); err != nil {
				return changes, err
			}
			note("created user %s", ServiceUser)
			if uid, gid, err = LookupUser(ServiceUser); err != nil {
				return changes, err
			}
			if err := CheckServiceAccount(uid, gid); err != nil {
				return changes, err
			}
		}
	}
	// Shared system directories are only created when missing: their
	// owner and mode belong to the distribution, never to Hestia.
	for _, d := range []string{filepath.Dir(p.BinLink()), p.UnitDir()} {
		if _, err := os.Stat(d); err != nil {
			if err := os.MkdirAll(d, 0o755); err != nil {
				return changes, err
			}
		}
	}
	dirs := []struct {
		path      string
		mode      os.FileMode
		uid, gid  int
		serviceOw bool
	}{
		{p.EtcDir(), 0o750, 0, gid, false},
		{p.DataDir(), 0o700, uid, gid, true},
		{p.SpoolDir(), 0o700, uid, gid, true},
		{p.UpdDir(), 0o755, 0, 0, false},
		{p.BackupDir(), 0o700, 0, 0, false},
		{p.WorkDir(), 0o700, 0, 0, false},
		{p.LibDir(), 0o755, 0, 0, false},
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d.path, d.mode); err != nil {
			return changes, err
		}
		st, err := os.Lstat(d.path)
		if err != nil {
			return changes, err
		}
		if !st.IsDir() {
			return changes, fmt.Errorf("%s is not a directory", d.path)
		}
		if st.Mode().Perm() != d.mode {
			_ = os.Chmod(d.path, d.mode)
		}
		if !a.NoUser {
			if err := os.Lchown(d.path, d.uid, d.gid); err != nil {
				return changes, err
			}
		}
	}
	// Data files belong to the service user (after a restore or import
	// performed as root).
	if !a.NoUser {
		err := filepath.WalkDir(p.DataDir(), func(path string, de fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if de.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("unexpected symlink %s in data dir", path)
			}
			return os.Lchown(path, uid, gid)
		})
		if err != nil {
			return changes, err
		}
	}
	// Binary and stable link.
	if _, err := os.Stat(p.Binary()); err != nil {
		return changes, fmt.Errorf("binary %s missing: %w", p.Binary(), err)
	}
	if t, err := os.Readlink(p.BinLink()); err != nil || t != "/usr/local/lib/hestia/hestia-server" {
		_ = os.Remove(p.BinLink())
		if err := os.Symlink("/usr/local/lib/hestia/hestia-server", p.BinLink()); err != nil {
			return changes, err
		}
		note("linked %s", "/usr/local/bin/hestia-server")
	}
	// Environment file: add missing keys, keep the rest.
	env, _ := ReadEnv(p.EnvFile())
	missing := map[string]string{}
	for _, kv := range EnvDefaults {
		if _, ok := env[kv[0]]; !ok {
			missing[kv[0]] = kv[1]
		}
	}
	if len(missing) > 0 {
		if err := SetEnv(p.EnvFile(), missing); err != nil {
			return changes, err
		}
		note("env file: added %d setting(s)", len(missing))
	}
	if !a.NoUser {
		for _, f := range []string{p.EnvFile(), p.SystemFile()} {
			if _, err := os.Stat(f); err == nil {
				_ = os.Chown(f, 0, gid)
				_ = os.Chmod(f, 0o640)
			}
		}
	}
	if _, err := os.Stat(p.UpdatePub()); err == nil {
		_ = os.Chmod(p.UpdatePub(), 0o644)
		if !a.NoUser {
			_ = os.Chown(p.UpdatePub(), 0, 0)
		}
	}
	// systemd units.
	units, err := RenderUnits(p)
	if err != nil {
		return changes, err
	}
	unitChanged := false
	for _, name := range Units {
		ch, err := writeIfChanged(p.Unit(name), []byte(units[name]), 0o644)
		if err != nil {
			return changes, err
		}
		if ch {
			unitChanged = true
			note("unit %s updated", name)
		}
	}
	if unitChanged {
		if _, err := a.Run.Run("systemctl", "daemon-reload"); err != nil {
			return changes, err
		}
	}
	if _, err := a.Run.Run("systemctl", "enable", "hestia.service", "hestia-updater.path",
		"hestia-update-check.timer", "hestia-update-recover.service"); err != nil {
		return changes, err
	}
	if _, err := a.Run.Run("systemctl", "start", "hestia-updater.path", "hestia-update-check.timer"); err != nil {
		return changes, err
	}
	// nginx.
	cfg, err := p.LoadConfig()
	if err != nil {
		return changes, fmt.Errorf("system.json: %w", err)
	}
	if cfg.Nginx.Managed {
		ch, err := a.applyNginx(cfg)
		if err != nil {
			return changes, err
		}
		changes = append(changes, ch...)
	}
	if a.Start {
		if _, err := a.Run.Run("systemctl", "restart", "hestia.service"); err != nil {
			return changes, err
		}
	}
	return changes, nil
}

func (a *Applier) applyNginx(c Config) ([]string, error) {
	p := a.P
	if !ValidDomain(c.Domain) || c.Nginx.Site == "" || c.Nginx.RateLimit == "" {
		return nil, errors.New("system.json: nginx is managed but domain/site paths are missing")
	}
	rate, site, err := RenderNginx(p, c)
	if errors.Is(err, ErrCertNotVisible) {
		// The update helper of versions up to 2.0.12 hid /root and /home
		// (ProtectHome=yes) and an own certificate may live there. If the
		// site already exists it is left exactly as it is (still HTTPS);
		// the next apply, from the new unit, renders it normally.
		if _, serr := os.Stat(p.Abs(c.Nginx.Site)); serr == nil {
			a.logf("own certificate not readable from here (%v): nginx site left unchanged", err)
			return nil, nil
		}
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	type file struct {
		path string
		data []byte
		old  []byte
		had  bool
	}
	files := []*file{{path: p.Abs(c.Nginx.RateLimit), data: []byte(rate)}, {path: p.Abs(c.Nginx.Site), data: []byte(site)}}
	changed := false
	for _, f := range files {
		if st, err := os.Lstat(f.path); err == nil && !st.Mode().IsRegular() {
			return nil, fmt.Errorf("%s exists and is not a regular file: not touching it", f.path)
		}
		old, err := os.ReadFile(f.path)
		f.old, f.had = old, err == nil
		// A file Hestia did not write is never overwritten, unless the
		// owner asked to take it over (adoption of a 1.x install).
		if f.had && !bytes.Contains(old, []byte(ManagedMarker)) && !c.Nginx.TakeOver {
			return nil, fmt.Errorf("%s already exists and is not managed by Hestia: move it away or choose another domain", f.path)
		}
		if !bytes.Equal(old, f.data) {
			changed = true
		}
	}
	link := ""
	createdLink := false
	if c.Nginx.Enabled != "" {
		link = p.Abs(c.Nginx.Enabled)
		if t, err := os.Readlink(link); err != nil || t != c.Nginx.Site {
			if st, lerr := os.Lstat(link); lerr == nil && !c.Nginx.TakeOver {
				return nil, fmt.Errorf("%s already exists (%v) and is not Hestia's link", link, st.Mode().Type())
			}
			changed = true
		}
	}
	if !changed {
		return nil, nil
	}
	if c.TLS.Webroot != "" {
		_ = os.MkdirAll(p.Abs(c.TLS.Webroot), 0o755)
	}
	restore := func() {
		for _, f := range files {
			if f.had {
				_ = writeFileAtomic(f.path, f.old, 0o644)
			} else {
				_ = os.Remove(f.path)
			}
		}
		if createdLink {
			_ = os.Remove(link)
		}
	}
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
			return nil, err
		}
		if err := writeFileAtomic(f.path, f.data, 0o644); err != nil {
			restore()
			return nil, err
		}
	}
	if link != "" {
		if t, err := os.Readlink(link); err != nil || t != c.Nginx.Site {
			if st, err := os.Lstat(link); err == nil && st.Mode()&os.ModeSymlink == 0 {
				restore()
				return nil, fmt.Errorf("%s exists and is not a symlink", link)
			}
			_ = os.Remove(link)
			if err := os.Symlink(c.Nginx.Site, link); err != nil {
				restore()
				return nil, err
			}
			createdLink = true
		}
	}
	if out, err := a.Run.Run("nginx", "-t"); err != nil {
		restore()
		return nil, fmt.Errorf("nginx configuration test failed, previous files restored: %s", out)
	}
	if _, err := a.Run.Run("systemctl", "reload", "nginx"); err != nil {
		restore()
		_, _ = a.Run.Run("systemctl", "reload", "nginx")
		return nil, err
	}
	a.logf("nginx site for %s updated and reloaded", c.Domain)
	return []string{"nginx site updated"}, nil
}

// ---- helpers ----

// ManagedMarker is the first-line marker of files Hestia generates.
const ManagedMarker = "Managed by Hestia"

// CheckServiceAccount refuses to use an existing "hestia" account that is
// not a system account with its own "hestia" primary group (a human user
// with that name must never own the data).
func CheckServiceAccount(uid, gid int) error {
	if uid == 0 || gid == 0 {
		return fmt.Errorf("account %q must not be root", ServiceUser)
	}
	if uid >= 1000 {
		return fmt.Errorf("account %q exists with uid %d (not a system account): rename it or remove it first", ServiceUser, uid)
	}
	g, err := user.LookupGroupId(strconv.Itoa(gid))
	if err != nil || g.Name != ServiceUser {
		return fmt.Errorf("account %q: primary group must be %q", ServiceUser, ServiceUser)
	}
	return nil
}

// LookupUser returns uid/gid of a local account.
func LookupUser(name string) (int, int, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return 0, 0, err
	}
	uid, err1 := strconv.Atoi(u.Uid)
	gid, err2 := strconv.Atoi(u.Gid)
	if err1 != nil || err2 != nil {
		return 0, 0, errors.New("bad uid/gid")
	}
	return uid, gid, nil
}

func nologin() string {
	for _, p := range []string{"/usr/sbin/nologin", "/sbin/nologin"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "/bin/false"
}

func writeIfChanged(path string, data []byte, mode os.FileMode) (bool, error) {
	old, err := os.ReadFile(path)
	if err == nil && bytes.Equal(old, data) {
		return false, nil
	}
	return true, writeFileAtomic(path, data, mode)
}

// writeFileAtomic writes via temp file + fsync + rename (never through a
// symlink at the destination).
func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".hestia-*.tmp")
	if err != nil {
		return err
	}
	name := f.Name()
	ok := false
	defer func() {
		if !ok {
			os.Remove(name)
		}
	}()
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(mode); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	ok = true
	return nil
}

// WriteFileAtomic is exported for the updater and CLI.
func WriteFileAtomic(path string, data []byte, mode os.FileMode) error {
	return writeFileAtomic(path, data, mode)
}

// Health polls GET /api/health on the local listener until it answers "ok"
// (and, when want != "", reports that version) or the timeout expires.
func Health(listen, want string, timeout time.Duration) (string, error) {
	cl := &http.Client{Timeout: 3 * time.Second}
	deadline := time.Now().Add(timeout)
	var last string
	for time.Now().Before(deadline) {
		res, err := cl.Get("http://" + listen + "/api/health")
		if err == nil {
			var h struct{ Status, Version string }
			_ = json.NewDecoder(res.Body).Decode(&h)
			res.Body.Close()
			if res.StatusCode == 200 && h.Status == "ok" {
				if want == "" || h.Version == want {
					return h.Version, nil
				}
				last = "running version " + h.Version + ", expected " + want
			}
		} else {
			last = err.Error()
		}
		time.Sleep(500 * time.Millisecond)
	}
	return "", fmt.Errorf("service not healthy after %s: %s", timeout, last)
}
