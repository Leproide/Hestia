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

package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Leproide/Hestia/server/internal/auth"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Leproide/Hestia/server/internal/archive"
	"github.com/Leproide/Hestia/server/internal/release"
	"github.com/Leproide/Hestia/server/internal/secret"
	"github.com/Leproide/Hestia/server/internal/store"
	"github.com/Leproide/Hestia/server/internal/system"
)

// fakeSystemd runs hestia.service as a real child process of the test and
// accepts every other systemctl / nginx command.
type fakeSystemd struct {
	p      system.Paths
	mu     sync.Mutex
	proc   *exec.Cmd
	calls  []string
	t      *testing.T
	onStop func()
}

func (f *fakeSystemd) Run(name string, args ...string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	call := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, call)
	if name != "systemctl" || len(args) < 2 || args[1] != "hestia.service" {
		return "", nil
	}
	switch args[0] {
	case "stop":
		if f.onStop != nil {
			f.onStop()
		}
		f.stopLocked()
	case "start", "restart":
		f.stopLocked()
		cmd := exec.Command(f.p.Binary(), "serve")
		env, _ := system.ReadEnv(f.p.EnvFile())
		cmd.Env = append(os.Environ(), "HESTIA_LISTEN="+env["HESTIA_LISTEN"], "HESTIA_DATA="+f.p.DataFile(),
			"HESTIA_TEST_ROOT="+f.p.Root, "HESTIA_REQUIRE_HTTPS=false")
		if err := cmd.Start(); err != nil {
			return "", err
		}
		f.proc = cmd
	}
	return "", nil
}

func (f *fakeSystemd) stopLocked() {
	if f.proc != nil {
		_ = f.proc.Process.Kill()
		_, _ = f.proc.Process.Wait()
		f.proc = nil
	}
}

var buildOnce sync.Once
var bins = map[string]string{}
var buildErr error

func buildBinaries(t *testing.T) {
	buildOnce.Do(func() {
		dir, _ := os.MkdirTemp("", "hestia-bins-")
		for _, v := range []string{"2.0.0", "2.1.0"} {
			out := filepath.Join(dir, "hestia-"+v)
			cmd := exec.Command("go", "build", "-ldflags", "-X github.com/Leproide/Hestia/server/internal/version.Version="+v, "-o", out, "../../cmd/hestia-server")
			if b, err := cmd.CombinedOutput(); err != nil {
				buildErr = fmt.Errorf("build %s: %v %s", v, err, b)
				return
			}
			bins[v] = out
		}
		broken := filepath.Join(dir, "broken")
		os.WriteFile(broken, []byte("#!/bin/sh\ncase \"$1\" in version) echo hestia-server 2.1.0;; migrate-data) exit 0;; *) exit 1;; esac\n"), 0o755)
		bins["broken"] = broken
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
}

func freePort(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

type env struct {
	p    system.Paths
	sd   *fakeSystemd
	priv string
	pub  string
}

// newInstall lays out a 2.0.0 installation in a temporary root and starts it.
func newInstall(t *testing.T) *env {
	buildBinaries(t)
	root := t.TempDir()
	p := system.Paths{Root: root}
	for _, d := range []string{p.EtcDir(), p.DataDir(), p.SpoolDir(), p.LibDir(), p.UnitDir()} {
		os.MkdirAll(d, 0o755)
	}
	b, _ := os.ReadFile(bins["2.0.0"])
	os.WriteFile(p.Binary(), b, 0o755)
	system.SetEnv(p.EnvFile(), map[string]string{"HESTIA_LISTEN": freePort(t)})
	priv, pub, _, _ := release.GenerateKey()
	os.WriteFile(p.UpdatePub(), []byte(pub), 0o644)
	st, err := store.Open(p.DataFile())
	if err != nil {
		t.Fatal(err)
	}
	st.Update(func(d *store.Data) error {
		d.Users = append(d.Users, &store.User{ID: "0123456789abcdef0123456789abcdef", Username: "mauro", Active: true, IsAdmin: true})
		d.Settings.PublicURL = "https://hestia.example.org"
		return nil
	})
	st.Close()
	e := &env{p: p, sd: &fakeSystemd{p: p, t: t}, priv: priv, pub: pub}
	// Converge once like the installer does, then start 2.0.0.
	ap := &system.Applier{P: p, Run: e.sd, NoUser: true}
	if _, err := ap.Apply(); err != nil {
		t.Fatal(err)
	}
	e.sd.Run("systemctl", "start", "hestia.service")
	if _, err := system.Health(p.Listen(), "2.0.0", 10*time.Second); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.sd.mu.Lock(); e.sd.stopLocked(); e.sd.mu.Unlock() })
	return e
}

func (e *env) worker(ver string) *Worker {
	return &Worker{P: e.p, Run: e.sd, Version: ver, HealthTimeout: 8 * time.Second, NoUser: true}
}

func (e *env) pack(t *testing.T, ver, bin string, sign bool) string {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "bin"), 0o755)
	b, _ := os.ReadFile(bins[bin])
	os.WriteFile(filepath.Join(dir, release.BinaryName()), b, 0o755)
	out := filepath.Join(t.TempDir(), release.AssetName(ver))
	var key = func() []byte { return nil }()
	_ = key
	if sign {
		k, _ := release.ParsePrivate(e.priv)
		if _, err := release.Pack(dir, out, ver, 2, "test", k); err != nil {
			t.Fatal(err)
		}
	} else if _, err := release.Pack(dir, out, ver, 2, "test", nil); err != nil {
		t.Fatal(err)
	}
	return out
}

func (e *env) request(t *testing.T, action string, pkg string) {
	sha := ""
	if pkg != "" {
		b, _ := os.ReadFile(pkg)
		os.WriteFile(filepath.Join(e.p.SpoolDir(), "upload.zip"), b, 0o600)
		sha, _ = fileSHA256(pkg)
	}
	r, _ := json.Marshal(Request{Action: action, ID: "t1", By: "mauro", SHA256: sha})
	os.WriteFile(filepath.Join(e.p.SpoolDir(), "request.json"), r, 0o600)
}

func (e *env) status(t *testing.T) Status {
	var s Status
	b, _ := os.ReadFile(e.p.StatusFile())
	json.Unmarshal(b, &s)
	return s
}

// runUpdate plays the helper: old binary verifies and hands over, the "new
// binary" (a worker with the new version) applies.
func (e *env) runUpdate(t *testing.T, newVer string) error {
	var handed []string
	w := e.worker("2.0.0")
	w.Exec = func(bin string, argv []string) error { handed = argv; return nil }
	if err := w.HandleRequests(); err != nil {
		return err
	}
	if len(handed) == 0 {
		return errors.New("no handover")
	}
	if handed[1] != "update-apply" || handed[2] != "--package" || handed[4] != "--from" || handed[5] != "2.0.0" {
		t.Fatalf("handover contract changed: %v", handed)
	}
	return e.worker(newVer).ApplyUpdate(handed[3], handed[5], handed[7])
}

func TestUpdateSuccess(t *testing.T) {
	e := newInstall(t)
	e.request(t, "install-upload", e.pack(t, "2.1.0", "2.1.0", true))
	if err := e.runUpdate(t, "2.1.0"); err != nil {
		t.Fatal(err)
	}
	if v, err := system.Health(e.p.Listen(), "2.1.0", 5*time.Second); err != nil {
		t.Fatalf("not running 2.1.0: %v %s", err, v)
	}
	s := e.status(t)
	if s.State != "done" || s.From != "2.0.0" || s.To != "2.1.0" {
		t.Fatalf("status %+v", s)
	}
	if _, err := os.Stat(e.p.Journal()); err == nil {
		t.Fatal("journal left")
	}
	if ents, _ := os.ReadDir(e.p.BackupDir()); len(ents) != 1 {
		t.Fatalf("backups: %d", len(ents))
	}
	if _, err := os.Stat(filepath.Join(e.p.SpoolDir(), "request.json")); err == nil {
		t.Fatal("request not consumed")
	}
}

func TestUpdateFailedHealthRollsBack(t *testing.T) {
	e := newInstall(t)
	before, _ := os.ReadFile(e.p.DataFile())
	e.request(t, "install-upload", e.pack(t, "2.1.0", "broken", true))
	if err := e.runUpdate(t, "2.1.0"); err == nil {
		t.Fatal("broken update succeeded")
	}
	s := e.status(t)
	if s.State != "rolled-back" || !strings.Contains(s.Error, "not healthy") {
		t.Fatalf("status %+v", s)
	}
	if _, err := system.Health(e.p.Listen(), "2.0.0", 5*time.Second); err != nil {
		t.Fatalf("old version not restored: %v", err)
	}
	after, _ := os.ReadFile(e.p.DataFile())
	if string(before) != string(after) {
		t.Fatal("data changed by a failed update")
	}
}

func TestRejectedPackagesChangeNothing(t *testing.T) {
	e := newInstall(t)
	binBefore, _ := os.ReadFile(e.p.Binary())
	for name, pkg := range map[string]string{
		"unsigned":  e.pack(t, "2.1.0", "2.1.0", false),
		"downgrade": e.pack(t, "1.9.0", "2.1.0", true),
		"garbage": func() string {
			p := filepath.Join(t.TempDir(), "g.zip")
			os.WriteFile(p, []byte("PK\x03\x04 not a zip"), 0o600)
			return p
		}(),
	} {
		e.request(t, "install-upload", pkg)
		err := e.runUpdate(t, "2.1.0")
		if err == nil {
			t.Fatalf("%s accepted", name)
		}
		if s := e.status(t); s.State != "failed" {
			t.Fatalf("%s: status %+v", name, s)
		}
		if b, _ := os.ReadFile(e.p.Binary()); string(b) != string(binBefore) {
			t.Fatalf("%s: binary changed", name)
		}
	}
	// Symlinked upload is refused (the spool is writable by the service).
	os.Symlink("/etc/passwd", filepath.Join(e.p.SpoolDir(), "upload.zip"))
	r, _ := json.Marshal(Request{Action: "install-upload", ID: "x"})
	os.WriteFile(filepath.Join(e.p.SpoolDir(), "request.json"), r, 0o600)
	if err := e.worker("2.0.0").HandleRequests(); err == nil {
		t.Fatal("symlink followed")
	}
	if _, err := system.Health(e.p.Listen(), "2.0.0", 3*time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestInterruptedUpdateRecovers(t *testing.T) {
	e := newInstall(t)
	w := e.worker("2.0.0")
	w.begin()
	data0, _ := os.ReadFile(e.p.DataFile())
	bin0, _ := os.ReadFile(e.p.Binary())
	backup := filepath.Join(e.p.BackupDir(), "crash.tar.gz")
	tg, err := w.targets(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := createBackup(e.p.Root, backup, "2.0.0", "update", tg); err != nil {
		t.Fatal(err)
	}
	w.writeJournal(journal{State: "applying", Action: "update", From: "2.0.0", To: "2.1.0", Backup: backup})
	w.end()
	// "Power loss" halfway: binary replaced, data rewritten, a new file.
	e.sd.Run("systemctl", "stop", "hestia.service")
	os.WriteFile(e.p.Binary(), []byte("half-written"), 0o755)
	os.WriteFile(e.p.DataFile(), []byte("{garbage"), 0o600)
	os.WriteFile(filepath.Join(e.p.DataDir(), "new-file"), []byte("x"), 0o600)
	// Boot: the recover unit runs before the service.
	if err := e.worker("2.0.0").Recover(true); err != nil && !strings.Contains(err.Error(), "interrupted") {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(e.p.Binary()); string(b) != string(bin0) {
		t.Fatal("binary not restored")
	}
	if b, _ := os.ReadFile(e.p.DataFile()); string(b) != string(data0) {
		t.Fatal("data not restored")
	}
	if _, err := os.Stat(filepath.Join(e.p.DataDir(), "new-file")); err == nil {
		t.Fatal("file created by the failed change survived")
	}
	if _, err := os.Stat(e.p.Journal()); err == nil {
		t.Fatal("journal left")
	}
	e.sd.Run("systemctl", "start", "hestia.service")
	if _, err := system.Health(e.p.Listen(), "2.0.0", 5*time.Second); err != nil {
		t.Fatal(err)
	}
	// Crash while the backup was being written: nothing to undo.
	w = e.worker("2.0.0")
	w.begin()
	w.writeJournal(journal{State: "backup", Backup: filepath.Join(e.p.BackupDir(), "partial.tar.gz")})
	w.end()
	if err := e.worker("2.0.0").Recover(false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(e.p.DataFile()); string(b) != string(data0) {
		t.Fatal("data touched")
	}
}

func exportArchive(t *testing.T, e *env, pw string, mutate func(d *store.Data)) []byte {
	dir := t.TempDir()
	st, _ := store.Open(filepath.Join(dir, "data.json"))
	st.Update(func(d *store.Data) error {
		d.Users = append(d.Users, &store.User{ID: "fedcba9876543210fedcba9876543210", Username: "imported", PassHash: validHash, Active: true, IsAdmin: true})
		if mutate != nil {
			mutate(d)
		}
		return nil
	})
	raw, _ := os.ReadFile(st.Path())
	key := st.Key()
	st.Close()
	f, _ := os.CreateTemp(t.TempDir(), "a")
	defer f.Close()
	archive.Write(f, pw, archive.Header{App: "2.0.0", Schema: 2, Created: time.Now()}, []archive.File{
		{Name: "data.json", Data: raw}, {Name: "master.key", Data: key}, {Name: "config.json", Data: []byte(`{"sessionDays":30}`)}})
	b, _ := os.ReadFile(f.Name())
	return b
}

func TestImportAndRollback(t *testing.T) {
	e := newInstall(t)
	a := exportArchive(t, e, "a long archive password", nil)
	stage := func(b []byte) {
		os.RemoveAll(filepath.Join(e.p.SpoolDir(), "import"))
		if _, err := archive.Extract(strings.NewReader(string(b)), "a long archive password", filepath.Join(e.p.SpoolDir(), "import")); err != nil {
			t.Fatal(err)
		}
	}
	stage(a)
	e.request(t, "import", "")
	if err := e.worker("2.0.0").HandleRequests(); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(e.p.DataFile())
	if !strings.Contains(string(raw), `"imported"`) || strings.Contains(string(raw), `"mauro"`) {
		t.Fatal("data not replaced")
	}
	if env, _ := system.ReadEnv(e.p.EnvFile()); env["HESTIA_SESSION_DAYS"] != "30" {
		t.Fatal("config not applied")
	}
	if _, err := system.Health(e.p.Listen(), "2.0.0", 5*time.Second); err != nil {
		t.Fatal(err)
	}
	// An archive whose data the service cannot load is rolled back.
	before, _ := os.ReadFile(e.p.DataFile())
	stage(a)
	os.WriteFile(filepath.Join(e.p.SpoolDir(), "import", "master.key"), []byte("short"), 0o600)
	e.request(t, "import", "")
	if err := e.worker("2.0.0").HandleRequests(); err == nil {
		t.Fatal("bad staged archive accepted")
	}
	if after, _ := os.ReadFile(e.p.DataFile()); string(after) != string(before) {
		t.Fatal("data changed by a rejected import")
	}
}

// TestAdoptLegacy upgrades a 1.x layout (binary in /usr/local/bin, schema 1
// data, old units, legacy nginx site) in one transaction.
func TestAdoptLegacy(t *testing.T) {
	buildBinaries(t)
	root := t.TempDir()
	p := system.Paths{Root: root}
	for _, d := range []string{p.EtcDir(), p.DataDir(), filepath.Dir(p.BinLink()), p.UnitDir(), root + "/etc/nginx/sites-available", root + "/etc/nginx/sites-enabled", root + "/etc/nginx/conf.d", root + "/etc/letsencrypt/live/hestia.example.org"} {
		os.MkdirAll(d, 0o755)
	}
	os.WriteFile(p.BinLink(), []byte("#!/bin/sh\necho hestia-server dev\n"), 0o755)
	os.WriteFile(p.Unit("hestia.service"), []byte("[Service]\nExecStart=/usr/local/bin/hestia-server\n"), 0o644)
	legacySite := "server { listen 80; }\n"
	os.WriteFile(root+"/etc/nginx/sites-available/hestia.example.org", []byte(legacySite), 0o644)
	os.Symlink("/etc/nginx/sites-available/hestia.example.org", root+"/etc/nginx/sites-enabled/hestia.example.org")
	os.WriteFile(root+"/etc/letsencrypt/live/hestia.example.org/fullchain.pem", []byte("c"), 0o644)
	os.WriteFile(root+"/etc/letsencrypt/live/hestia.example.org/privkey.pem", []byte("k"), 0o600)
	system.SetEnv(p.EnvFile(), map[string]string{"HESTIA_LISTEN": freePort(t), "HESTIA_DATA": "/var/lib/hestia/data.json"})
	os.WriteFile(p.DataFile(), []byte(`{"schema":1,"users":[{"id":"aa","username":"mauro","displayName":"Mauro","passHash":"`+validHash+`","isAdmin":true,"active":true,"createdAt":"2026-11-01T10:00:00Z"}],"sessions":[],"lists":[]}`), 0o600)

	sd := &fakeSystemd{p: p, t: t}
	t.Cleanup(func() { sd.mu.Lock(); sd.stopLocked(); sd.mu.Unlock() })
	w := &Worker{P: p, Run: sd, Version: "2.1.0", HealthTimeout: 8 * time.Second, NoUser: true}
	newBin, _ := os.ReadFile(bins["2.1.0"])
	var c system.Config
	c.Domain = "hestia.example.org"
	c.Nginx.Managed = true
	c.Nginx.TakeOver = true // adopt the 1.x site file
	c.Nginx.Site, c.Nginx.Enabled, c.Nginx.RateLimit = system.DefaultNginxPaths(p, c.Domain)
	c.TLS.Mode, c.TLS.Cert, c.TLS.Key, c.TLS.Webroot = "letsencrypt", "/etc/letsencrypt/live/hestia.example.org/fullchain.pem", "/etc/letsencrypt/live/hestia.example.org/privkey.pem", "/var/www/acme-hestia"
	err := w.Adopt("dev", []string{c.Nginx.Site, c.Nginx.Enabled, c.Nginx.RateLimit}, func() error {
		if err := p.SaveConfig(c); err != nil {
			return err
		}
		os.MkdirAll(p.LibDir(), 0o755)
		return system.WriteFileAtomic(p.Binary(), newBin, 0o755)
	})
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := store.FileSchema(p.DataFile()); n != 2 {
		t.Fatalf("schema %d", n)
	}
	if l, _ := os.Readlink(p.BinLink()); l != "/usr/local/lib/hestia/hestia-server" {
		t.Fatalf("link %q", l)
	}
	site, _ := os.ReadFile(root + "/etc/nginx/sites-available/hestia.example.org")
	if !strings.Contains(string(site), "Managed by Hestia") || !strings.Contains(string(site), "ssl_certificate") {
		t.Fatalf("site not converged:\n%s", site)
	}
	unit, _ := os.ReadFile(p.Unit("hestia.service"))
	if !strings.Contains(string(unit), "/usr/local/lib/hestia/hestia-server serve") {
		t.Fatal("unit not converged")
	}
	for _, u := range system.Units {
		if _, err := os.Stat(p.Unit(u)); err != nil {
			t.Fatalf("unit %s missing", u)
		}
	}
	if _, err := system.Health(p.Listen(), "2.1.0", 5*time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestAdoptFailureRestoresLegacy(t *testing.T) {
	buildBinaries(t)
	root := t.TempDir()
	p := system.Paths{Root: root}
	for _, d := range []string{p.EtcDir(), p.DataDir(), filepath.Dir(p.BinLink()), p.UnitDir(), root + "/etc/nginx/sites-available", root + "/etc/nginx/sites-enabled"} {
		os.MkdirAll(d, 0o755)
	}
	legacyBin := "#!/bin/sh\necho hestia-server dev\n"
	os.WriteFile(p.BinLink(), []byte(legacyBin), 0o755)
	legacyUnit := "[Service]\nExecStart=/usr/local/bin/hestia-server\n"
	os.WriteFile(p.Unit("hestia.service"), []byte(legacyUnit), 0o644)
	system.SetEnv(p.EnvFile(), map[string]string{"HESTIA_LISTEN": freePort(t)})
	data := `{"schema":1,"users":[],"sessions":[],"lists":[]}`
	os.WriteFile(p.DataFile(), []byte(data), 0o600)
	sd := &fakeSystemd{p: p, t: t}
	t.Cleanup(func() { sd.mu.Lock(); sd.stopLocked(); sd.mu.Unlock() })
	w := &Worker{P: p, Run: sd, Version: "2.1.0", HealthTimeout: 3 * time.Second, NoUser: true}
	broken, _ := os.ReadFile(bins["broken"])
	err := w.Adopt("dev", nil, func() error {
		os.MkdirAll(p.LibDir(), 0o755)
		return system.WriteFileAtomic(p.Binary(), broken, 0o755)
	})
	if err == nil {
		t.Fatal("broken adoption succeeded")
	}
	if b, _ := os.ReadFile(p.BinLink()); string(b) != legacyBin {
		t.Fatal("legacy binary not restored")
	}
	if st, _ := os.Lstat(p.BinLink()); st.Mode()&os.ModeSymlink != 0 {
		t.Fatal("legacy binary still a link")
	}
	if _, err := os.Stat(p.Binary()); err == nil {
		t.Fatal("new binary left behind")
	}
	if b, _ := os.ReadFile(p.Unit("hestia.service")); string(b) != legacyUnit {
		t.Fatal("legacy unit not restored")
	}
	if _, err := os.Stat(p.Unit("hestia-updater.path")); err == nil {
		t.Fatal("new unit left behind")
	}
	if b, _ := os.ReadFile(p.DataFile()); string(b) != data {
		t.Fatal("data not restored")
	}
}

// TestProductionRootPaths: with Paths{Root: ""} (production) the targets
// are the real absolute paths, never "/", and the tar entries are named
// relative to "/" (filepath.Rel("", p) would fail).
func TestProductionRootPaths(t *testing.T) {
	w := &Worker{P: system.Paths{}}
	tg, err := w.targets([]string{"/etc/nginx/sites-available/hestia.example.org"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"/var/lib/hestia": true, "/etc/hestia": true, "/usr/local/lib/hestia/hestia-server": true,
		"/usr/local/bin/hestia-server": true, "/etc/nginx/sites-available/hestia.example.org": true}
	for _, u := range system.Units {
		want["/etc/systemd/system/"+u] = true
	}
	for _, x := range tg {
		if x.Path == "/" || !want[x.Path] {
			t.Fatalf("unexpected target %q", x.Path)
		}
		delete(want, x.Path)
	}
	if len(want) != 0 {
		t.Fatalf("missing targets %v", want)
	}

	// Backup and restore of an absolute path with root "".
	dir := t.TempDir()
	f := filepath.Join(dir, "sub", "file.txt")
	os.MkdirAll(filepath.Dir(f), 0o755)
	os.WriteFile(f, []byte("original"), 0o640)
	out := filepath.Join(t.TempDir(), "b.tar.gz")
	if err := createBackup("", out, "2.0.0", "test", []target{{Path: filepath.Join(dir, "sub")}}); err != nil {
		t.Fatal(err)
	}
	names := tarNames(t, out)
	wantName := strings.TrimPrefix(filepath.ToSlash(f), "/")
	found := false
	for _, n := range names {
		if n == "" || strings.HasPrefix(n, "/") || strings.HasPrefix(n, "..") {
			t.Fatalf("bad tar name %q", n)
		}
		found = found || n == wantName
	}
	if !found {
		t.Fatalf("%s not in %v", wantName, names)
	}
	os.WriteFile(f, []byte("changed"), 0o640)
	os.WriteFile(filepath.Join(dir, "sub", "new"), []byte("x"), 0o640)
	if err := restoreBackup("", out); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(f); string(b) != "original" {
		t.Fatalf("not restored: %q", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "sub", "new")); err == nil {
		t.Fatal("new file survived restore")
	}
}

func tarNames(t *testing.T, path string) []string {
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	var names []string
	for {
		h, err := tr.Next()
		if err != nil {
			break
		}
		names = append(names, strings.TrimSuffix(h.Name, "/"))
	}
	return names
}

// A data file of the right schema but with a field of the wrong type is
// rejected by validation, before anything is replaced.
func TestValidateStagedDecodes(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "master.key"), bytes.Repeat([]byte{1}, 32), 0o600)
	os.WriteFile(filepath.Join(dir, "data.json"), []byte(`{"schema":2,"users":"oops"}`), 0o600)
	if err := ValidateStaged(dir); err == nil {
		t.Fatal("type-incompatible data accepted")
	}
	os.WriteFile(filepath.Join(dir, "data.json"), []byte(`{"schema":2,"users":[]}`), 0o600)
	if err := ValidateStaged(dir); err == nil {
		t.Fatal("data without an administrator accepted")
	}
	os.WriteFile(filepath.Join(dir, "data.json"), []byte(`{"schema":2,"users":[{"id":"0123456789abcdef0123456789abcdef","username":"admin","passHash":"`+validHash+`","isAdmin":true,"active":true}],"lists":[{"id":"fedcba9876543210fedcba9876543210","ownerId":"ffffffffffffffffffffffffffffffff","items":[]}]}`), 0o600)
	if err := ValidateStaged(dir); err == nil {
		t.Fatal("orphan list accepted")
	}
	os.WriteFile(filepath.Join(dir, "data.json"), []byte(`{"schema":2,"users":[{"id":"0123456789abcdef0123456789abcdef","username":"admin","passHash":"`+validHash+`","isAdmin":true,"active":true}]}`), 0o600)
	if err := ValidateStaged(dir); err != nil {
		t.Fatal(err)
	}
}

// The service is stopped before the backup is taken, so a rollback cannot
// drop writes the API had confirmed.
func TestStopBeforeBackup(t *testing.T) {
	e := newInstall(t)
	backupsAtStop := -1
	e.sd.onStop = func() {
		if backupsAtStop < 0 {
			ents, _ := os.ReadDir(e.p.BackupDir())
			backupsAtStop = len(ents)
		}
	}
	e.request(t, "install-upload", e.pack(t, "2.1.0", "2.1.0", true))
	if err := e.runUpdate(t, "2.1.0"); err != nil {
		t.Fatal(err)
	}
	if backupsAtStop != 0 {
		t.Fatalf("backup existed before the service was stopped (%d)", backupsAtStop)
	}
}

// A transaction that could not be rolled back blocks new requests and its
// journal (the pointer to the backup) is kept.
func TestFailedRecoveryBlocksNewWork(t *testing.T) {
	e := newInstall(t)
	w := e.worker("2.0.0")
	w.begin()
	w.writeJournal(journal{State: "applying", Action: "update", From: "2.0.0", To: "2.1.0", Backup: filepath.Join(e.p.BackupDir(), "missing.tar.gz")})
	w.end()
	before, _ := os.ReadFile(e.p.Journal())
	bin0, _ := os.ReadFile(e.p.Binary())
	e.request(t, "install-upload", e.pack(t, "2.1.0", "2.1.0", true))
	var handed bool
	w = e.worker("2.0.0")
	w.Exec = func(string, []string) error { handed = true; return nil }
	if err := w.HandleRequests(); err == nil || handed {
		t.Fatalf("new request accepted over a failed recovery (err %v, handed %v)", err, handed)
	}
	if after, _ := os.ReadFile(e.p.Journal()); string(after) != string(before) {
		t.Fatal("journal overwritten")
	}
	if b, _ := os.ReadFile(e.p.Binary()); string(b) != string(bin0) {
		t.Fatal("binary changed")
	}
	if _, err := os.Stat(filepath.Join(e.p.SpoolDir(), "request.json")); err == nil {
		t.Fatal("request left in the spool (path unit would loop)")
	}
	// A direct transaction is refused too.
	if err := e.worker("2.0.0").Transact(Txn{Action: "import", From: "2.0.0", To: "2.0.0"}); err == nil {
		t.Fatal("transaction started over an unresolved journal")
	}
}

// Import with the real service user: files written as root must be handed
// to "hestia" before the migration runs as that user (production setting).
func TestImportAsServiceUser(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("needs root")
	}
	if _, _, err := system.LookupUser(system.ServiceUser); err != nil {
		t.Skip("no hestia user")
	}
	e := newInstall(t)
	// The service user must be able to traverse the test root.
	for d := e.p.Root; d != "/" && d != "."; d = filepath.Dir(d) {
		os.Chmod(d, 0o755)
	}
	if err := chownTree(e.p.DataDir()); err != nil {
		t.Fatal(err)
	}
	a := exportArchive(t, e, "a long archive password", nil)
	os.RemoveAll(filepath.Join(e.p.SpoolDir(), "import"))
	if _, err := archive.Extract(strings.NewReader(string(a)), "a long archive password", filepath.Join(e.p.SpoolDir(), "import")); err != nil {
		t.Fatal(err)
	}
	e.request(t, "import", "")
	w := e.worker("2.0.0")
	w.RunAsUser, w.NoUser = true, false // production settings
	if err := w.HandleRequests(); err != nil {
		b, _ := os.ReadFile(e.p.LogFile())
		t.Fatalf("import as service user failed: %v\n%s", err, b)
	}
	uid, _, _ := system.LookupUser(system.ServiceUser)
	// (data.json is rewritten afterwards by the test server, which the fake
	// systemd runs as root; master.key is not.)
	for _, f := range []string{"master.key"} {
		st, _ := os.Stat(filepath.Join(e.p.DataDir(), f))
		if int(st.Sys().(*syscall.Stat_t).Uid) != uid {
			t.Fatalf("%s not owned by the service user", f)
		}
	}
}

// An upload replaced after the admin confirmed it is refused.
func TestUploadHashPinned(t *testing.T) {
	e := newInstall(t)
	good := e.pack(t, "2.1.0", "2.1.0", true)
	e.request(t, "install-upload", good)
	// Another (also signed) package lands in the spool after confirmation.
	b, _ := os.ReadFile(e.pack(t, "2.2.0", "2.1.0", true))
	os.WriteFile(filepath.Join(e.p.SpoolDir(), "upload.zip"), b, 0o600)
	var handed bool
	w := e.worker("2.0.0")
	w.Exec = func(string, []string) error { handed = true; return nil }
	if err := w.HandleRequests(); err == nil || handed {
		t.Fatal("unconfirmed upload installed")
	}
}

// Rollback that cannot restart the previous version reports "failed".
func TestRollbackRestartFailure(t *testing.T) {
	e := newInstall(t)
	e.request(t, "install-upload", e.pack(t, "2.1.0", "broken", true))
	// After the new binary fails, make the "previous" binary fail too by
	// breaking the listener port: occupy it.
	var handed []string
	w := e.worker("2.0.0")
	w.Exec = func(bin string, argv []string) error { handed = argv; return nil }
	if err := w.HandleRequests(); err != nil {
		t.Fatal(err)
	}
	e.sd.mu.Lock()
	e.sd.stopLocked()
	e.sd.mu.Unlock()
	l, err := net.Listen("tcp", e.p.Listen())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	w2 := e.worker("2.1.0")
	w2.HealthTimeout = 2 * time.Second
	if err := w2.ApplyUpdate(handed[3], handed[5], handed[7]); err == nil {
		t.Fatal("update succeeded")
	}
	if s := e.status(t); s.State != "failed" || !strings.Contains(s.Error, "not healthy") {
		t.Fatalf("status %+v", s)
	}
}

// The boot recovery unit is a dependency of hestia.service: while an
// updater holds the lock (and is itself running "systemctl start hestia")
// it must return at once instead of waiting, or both deadlock.
func TestBootRecoverDoesNotWaitForRunningUpdater(t *testing.T) {
	e := newInstall(t)
	w := e.worker("2.0.0")
	w.begin()
	w.writeJournal(journal{State: "applying", Action: "update", From: "2.0.0", To: "2.1.0", Backup: filepath.Join(e.p.BackupDir(), "x.tar.gz")})
	defer w.end()                     // the "running updater" keeps the lock
	release, err := w.holdStartLock() // ... and is running "systemctl start"
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	before, _ := os.ReadFile(e.p.Journal())
	done := make(chan error, 1)
	go func() { done <- e.worker("2.0.0").Recover(true) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("boot recovery: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("boot recovery waits for the running updater (deadlock with systemctl start)")
	}
	if after, _ := os.ReadFile(e.p.Journal()); string(after) != string(before) {
		t.Fatal("journal touched while another updater owns it")
	}
}

// A backup whose index is readable but whose data is cut short must be
// refused before anything is removed (the current files stay as they are).
func TestRestoreRefusesTruncatedBackup(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	os.MkdirAll(sub, 0o755)
	big := make([]byte, 256<<10)
	for i := range big {
		big[i] = byte(i*7 + i/13) // not very compressible
	}
	os.WriteFile(filepath.Join(sub, "a.bin"), big, 0o640)
	os.WriteFile(filepath.Join(sub, "b.txt"), []byte("original"), 0o640)
	out := filepath.Join(t.TempDir(), "b.tar.gz")
	if err := createBackup("", out, "2.0.0", "test", []target{{Path: sub}}); err != nil {
		t.Fatal(err)
	}
	if err := checkBackup(out); err != nil {
		t.Fatalf("intact backup refused: %v", err)
	}
	data, _ := os.ReadFile(out)
	cut := filepath.Join(t.TempDir(), "cut.tar.gz")
	os.WriteFile(cut, data[:len(data)*2/3], 0o600)

	// State after a failed update: changed and new files.
	os.WriteFile(filepath.Join(sub, "b.txt"), []byte("new version"), 0o640)
	os.WriteFile(filepath.Join(sub, "c.txt"), []byte("added"), 0o640)
	if err := restoreBackup("", cut); err == nil {
		t.Fatal("truncated backup accepted")
	}
	for name, want := range map[string]string{"b.txt": "new version", "c.txt": "added"} {
		if b, err := os.ReadFile(filepath.Join(sub, name)); err != nil || string(b) != want {
			t.Fatalf("%s touched by a refused restore: %q %v", name, b, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(sub, "a.bin")); len(b) != len(big) {
		t.Fatal("a.bin touched by a refused restore")
	}
}

// A release check (or any updater not starting the service) holding the
// lock at boot must not make the recovery skip the journal: it waits, then
// handles the journal before the service starts.
func TestBootRecoverWaitsForCheckOnly(t *testing.T) {
	old := bootPoll
	bootPoll = 20 * time.Millisecond
	defer func() { bootPoll = old }()
	e := newInstall(t)
	checker := e.worker("2.0.0")
	if err := checker.begin(); err != nil { // the lock CheckOnly takes
		t.Fatal(err)
	}
	// Interrupted before any change: recovery only drops the journal.
	w := e.worker("2.0.0")
	if err := w.writeJournal(journal{State: "backup", Action: "update", From: "2.0.0", To: "2.1.0", Backup: filepath.Join(e.p.BackupDir(), "x.tar.gz")}); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- e.worker("2.0.0").Recover(true) }()
	select {
	case err := <-done:
		t.Fatalf("recovery returned while a check held the lock: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	checker.end()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("boot recovery: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("boot recovery never ran")
	}
	if _, err := os.Lstat(e.p.Journal()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("journal not handled: %v", err)
	}
}

// An unreadable journal path is an error, not "no journal".
func TestRecoverJournalStatError(t *testing.T) {
	e := newInstall(t)
	if os.Geteuid() == 0 {
		// root ignores directory permissions: use a path through a file.
		w := e.worker("2.0.0")
		w.P.Root = filepath.Join(e.p.Journal(), "x") // parent is not a directory once created
		os.MkdirAll(filepath.Dir(e.p.Journal()), 0o755)
		os.WriteFile(e.p.Journal(), []byte("{}"), 0o600)
		if err := w.Recover(true); err == nil {
			t.Skip("cannot build an unreadable journal path here")
		}
		return
	}
	os.MkdirAll(e.p.UpdDir(), 0o755)
	os.Chmod(e.p.UpdDir(), 0o000)
	defer os.Chmod(e.p.UpdDir(), 0o755)
	if err := e.worker("2.0.0").Recover(true); err == nil {
		t.Fatal("unreadable journal treated as absent")
	}
}

// A master key of the right size but from another instance is refused: the
// second factor of enrolled users could not be read after the restore.
func TestValidateStagedMasterKeyMatchesData(t *testing.T) {
	dir := t.TempDir()
	good := secret.Key(bytes.Repeat([]byte{7}, 32))
	id := "0123456789abcdef0123456789abcdef"
	enc, err := good.Seal([]byte("JBSWY3DPEHPK3PXP"), "totp:"+id)
	if err != nil {
		t.Fatal(err)
	}
	data := `{"schema":2,"users":[{"id":"` + id + `","username":"admin","passHash":"` + validHash + `","isAdmin":true,"active":true,` +
		`"mfa":{"enabled":true,"secretEnc":"` + enc + `"}}]}`
	os.WriteFile(filepath.Join(dir, "data.json"), []byte(data), 0o600)
	os.WriteFile(filepath.Join(dir, "master.key"), good, 0o600)
	if err := ValidateStaged(dir); err != nil {
		t.Fatalf("consistent archive refused: %v", err)
	}
	os.WriteFile(filepath.Join(dir, "master.key"), bytes.Repeat([]byte{8}, 32), 0o600)
	if err := ValidateStaged(dir); err == nil {
		t.Fatal("master key of another instance accepted")
	}
}

type fakeRelease struct{ tag string }

func (f fakeRelease) RoundTrip(r *http.Request) (*http.Response, error) {
	body := `{"tag_name":"v` + f.tag + `","body":"","html_url":"https://github.com/x/y/releases/v` + f.tag + `","assets":[{"name":"hestia-` + f.tag + `.zip","browser_download_url":"https://github.com/x/y/releases/download/v` + f.tag + `/hestia-` + f.tag + `.zip","size":10}]}`
	if !strings.Contains(r.URL.Path, "/releases/latest") {
		return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}, Request: r}, nil
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
}

// The admin confirmed one version; a release published in between is not
// installed in its place.
func TestInstallRemoteKeepsConfirmedVersion(t *testing.T) {
	e := newInstall(t)
	// The running 2.0.0 service holds the store: set the repository in the
	// file directly (the worker only reads it).
	raw, err := os.ReadFile(e.p.DataFile())
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	set, _ := doc["settings"].(map[string]any)
	if set == nil {
		set = map[string]any{}
	}
	set["repoUrl"] = "https://github.com/x/y"
	doc["settings"] = set
	raw, _ = json.Marshal(doc)
	os.WriteFile(e.p.DataFile(), raw, 0o600)
	w := e.worker("2.0.0")
	w.HTTP = &http.Client{Transport: fakeRelease{tag: "2.2.0"}}
	if err := w.begin(); err != nil {
		t.Fatal(err)
	}
	defer w.end()
	err = w.installRemote("2.1.0")
	if err == nil || !strings.Contains(err.Error(), "not the confirmed 2.1.0") {
		t.Fatalf("installed a version the admin did not confirm: %v", err)
	}
	if _, err := os.Stat(filepath.Join(e.p.WorkDir(), "download.zip")); err == nil {
		t.Fatal("downloaded anyway")
	}
}

// validHash is a password hash the login accepts (for staged-data tests).
var validHash = func() string {
	h, err := auth.HashPassword("a-test-password-1")
	if err != nil {
		panic(err)
	}
	return h
}()

// A record the login cannot verify (here: the only administrator) is
// refused before anything is replaced.
func TestValidateStagedRejectsUnreadablePasswordHash(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "master.key"), bytes.Repeat([]byte{1}, 32), 0o600)
	for _, h := range []string{"x", "pbkdf2-sha256$1$c2FsdA$a2V5", "bcrypt$whatever"} {
		os.WriteFile(filepath.Join(dir, "data.json"), []byte(`{"schema":2,"users":[{"id":"0123456789abcdef0123456789abcdef","username":"admin","passHash":"`+h+`","isAdmin":true,"active":true}]}`), 0o600)
		if err := ValidateStaged(dir); err == nil {
			t.Fatalf("hash %q accepted", h)
		}
	}
}

// Pre-import copies and update snapshots are kept separately: five imports
// can never push out the snapshot of the update that just finished.
func TestPruneBackupsPerFamily(t *testing.T) {
	p := system.Paths{Root: t.TempDir()}
	os.MkdirAll(p.BackupDir(), 0o700)
	w := &Worker{P: p}
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for i := 0; i < KeepBackups+2; i++ {
		os.WriteFile(filepath.Join(p.BackupDir(), PreImportPrefix+BackupName(base.Add(time.Duration(i)*time.Hour), "data")), nil, 0o600)
	}
	// An update snapshot older than every import copy.
	snap := BackupName(base.Add(-time.Hour), "update-2.0.9")
	os.WriteFile(filepath.Join(p.BackupDir(), snap), nil, 0o600)
	w.pruneBackups()
	if _, err := os.Stat(filepath.Join(p.BackupDir(), snap)); err != nil {
		t.Fatal("the update snapshot was removed by import copies")
	}
	ents, _ := os.ReadDir(p.BackupDir())
	if len(ents) != KeepBackups+1 {
		t.Fatalf("%d files kept, want %d", len(ents), KeepBackups+1)
	}
	if a, b := BackupName(base, "x"), BackupName(base, "x"); a == b {
		t.Fatal("two backups in the same instant share a name")
	}
}

// Usernames must be in the form the login reaches; the state must fit what
// the store can write.
func TestValidateStagedLoginInvariants(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "master.key"), bytes.Repeat([]byte{1}, 32), 0o600)
	user := func(id, name string) string {
		return `{"id":"` + id + `","username":"` + name + `","passHash":"` + validHash + `","isAdmin":true,"active":true}`
	}
	write := func(users ...string) {
		os.WriteFile(filepath.Join(dir, "data.json"), []byte(`{"schema":2,"users":[`+strings.Join(users, ",")+`]}`), 0o600)
	}
	write(user("0123456789abcdef0123456789abcdef", "mauro"))
	if err := ValidateStaged(dir); err != nil {
		t.Fatalf("valid data refused: %v", err)
	}
	for _, name := range []string{"Mauro", " mauro", "m", "mau ro", "-mauro"} {
		write(user("0123456789abcdef0123456789abcdef", name))
		if err := ValidateStaged(dir); err == nil {
			t.Fatalf("username %q accepted", name)
		}
	}
	// Two names that normalise alike: "Mauro" is refused already, so the
	// stored set can never hold both.
	write(user("0123456789abcdef0123456789abcdef", "mauro"), user("fedcba9876543210fedcba9876543210", "MAURO"))
	if err := ValidateStaged(dir); err == nil {
		t.Fatal("colliding usernames accepted")
	}
	// Bigger than the store can write (but a valid document).
	big := strings.Repeat("x", store.MaxDataBytes)
	os.WriteFile(filepath.Join(dir, "data.json"), []byte(`{"schema":2,"users":[`+user("0123456789abcdef0123456789abcdef", "mauro")+`],"lists":[{"id":"fedcba9876543210fedcba9876543210","ownerId":"0123456789abcdef0123456789abcdef","name":"`+big+`","items":[]}]}`), 0o600)
	if err := ValidateStaged(dir); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("state larger than the store limit accepted: %v", err)
	}
}

// Sessions and pending pairing codes in an archive are not restored; other
// fields are copied exactly.
func TestApplyImportDropsTransientCredentials(t *testing.T) {
	p := system.Paths{Root: t.TempDir()}
	os.MkdirAll(p.DataDir(), 0o700)
	staged := t.TempDir()
	os.WriteFile(filepath.Join(staged, "master.key"), bytes.Repeat([]byte{1}, 32), 0o600)
	os.WriteFile(filepath.Join(staged, "data.json"), []byte(`{"schema":2,"revision":9007199254740993,"users":[],"sessions":[{"id":"s"}],"pairingCodes":[{"digest":"c"}]}`), 0o600)
	if err := ApplyImportFiles(p, staged); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(p.DataFile())
	if strings.Contains(string(raw), "sessions") || strings.Contains(string(raw), "pairingCodes") {
		t.Fatalf("transient credentials kept: %s", raw)
	}
	if !strings.Contains(string(raw), "9007199254740993") {
		t.Fatalf("other fields changed: %s", raw)
	}
}
