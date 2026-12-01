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

// Package updater is the root-side helper that installs updates and
// restores imported archives as one transaction:
//
//	backup -> stop -> change -> data migrations -> system converge ->
//	start -> health check -> done        (any failure: restore the backup)
//
// A journal file records the transaction, so a crash or power loss in the
// middle is rolled back by hestia-update-recover.service at the next boot
// (or by the next helper run). The helper is the installed binary started by
// a systemd path unit; to update itself it verifies the package and then
// hands over (exec) to the NEW binary's "update-apply", so migrations and
// system changes always come from the version being installed.
package updater

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/Leproide/Hestia/server/internal/release"
	"github.com/Leproide/Hestia/server/internal/store"
	"github.com/Leproide/Hestia/server/internal/system"
	"github.com/Leproide/Hestia/server/internal/version"
)

// KeepBackups is how many automatic backups are kept.
const KeepBackups = 5

// Request is written by the web UI into the spool directory.
type Request struct {
	Action  string `json:"action"` // check | install-remote | install-upload | import
	ID      string `json:"id"`
	By      string `json:"by,omitempty"`
	Version string `json:"version,omitempty"`
	// SHA256 pins the uploaded package the admin confirmed
	// (install-upload): a different file in the spool is refused.
	SHA256 string `json:"sha256,omitempty"`
}

// Available describes the latest release found in the repository.
type Available struct {
	Version   string    `json:"version,omitempty"`
	Notes     string    `json:"notes,omitempty"`
	URL       string    `json:"url,omitempty"`
	Asset     string    `json:"asset,omitempty"`
	Size      int64     `json:"size,omitempty"`
	Newer     bool      `json:"newer"`
	CheckedAt time.Time `json:"checkedAt"`
	Error     string    `json:"error,omitempty"`
}

// Status is shown by the web UI (world-readable file, no secrets).
type Status struct {
	State      string     `json:"state"` // idle | running | done | failed | rolled-back
	Action     string     `json:"action,omitempty"`
	RequestID  string     `json:"requestId,omitempty"`
	Step       string     `json:"step,omitempty"`
	Progress   int        `json:"progress"`
	From       string     `json:"from,omitempty"`
	To         string     `json:"to,omitempty"`
	Error      string     `json:"error,omitempty"`
	StartedAt  time.Time  `json:"startedAt,omitzero"`
	FinishedAt time.Time  `json:"finishedAt,omitzero"`
	Installed  string     `json:"installed,omitempty"`
	Available  *Available `json:"available,omitempty"`
}

type journal struct {
	State     string    `json:"state"` // backup | applying
	Action    string    `json:"action"`
	From      string    `json:"from"`
	To        string    `json:"to"`
	Backup    string    `json:"backup"`
	StartedAt time.Time `json:"startedAt"`
}

// Worker runs as root.
type Worker struct {
	P             system.Paths
	Run           system.Runner
	Version       string
	HTTP          *http.Client
	HealthTimeout time.Duration
	// RunAsUser runs the data migration as the service account.
	RunAsUser bool
	// NoUser is for tests (no account creation / chown).
	NoUser bool
	// Exec replaces the process (handover to the new binary).
	Exec func(bin string, argv []string) error

	lock   *os.File
	logf   *os.File
	status Status
	reqID  string
}

// New returns a production worker.
func New() *Worker {
	return &Worker{P: system.DefaultPaths(), Run: system.ExecRunner{}, Version: version.Version,
		HTTP: newHTTPClient(), HealthTimeout: 45 * time.Second, RunAsUser: true,
		Exec: func(bin string, argv []string) error { return syscall.Exec(bin, argv, os.Environ()) }}
}

func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 15 * time.Minute,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if r.URL.Scheme != "https" || len(via) > 5 {
				return errors.New("refusing redirect")
			}
			return nil
		},
	}
}

// ---- plumbing ----

func (w *Worker) begin() error { return w.lockAndOpen(false) }

// errLocked: another updater process holds the lock.
var errLocked = errors.New("another updater process is running")

func (w *Worker) lockAndOpen(nonBlocking bool) error {
	for _, d := range []string{w.P.UpdDir(), w.P.BackupDir(), w.P.WorkDir()} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	_ = os.Chmod(w.P.UpdDir(), 0o755)
	lf, err := os.OpenFile(w.P.LockFile(), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	how := syscall.LOCK_EX
	if nonBlocking {
		how |= syscall.LOCK_NB
	}
	if err := syscall.Flock(int(lf.Fd()), how); err != nil {
		lf.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return errLocked
		}
		return err
	}
	w.lock = lf
	w.rotateLog()
	w.logf, _ = os.OpenFile(w.P.LogFile(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	w.status = w.readStatus()
	w.status.Installed = w.Version
	return nil
}

// startLock is held (flock) by an updater only while it runs "systemctl
// start hestia.service" with its journal open. The boot recovery unit uses
// it to tell that updater (which it must not wait for: the start waits for
// the recovery) from any other holder of the main lock, such as a release
// check, which it must wait for. A flock disappears with its process, so
// a crash never leaves a stale marker.
func (w *Worker) holdStartLock() (release func(), err error) {
	f, err := os.OpenFile(filepath.Join(w.P.UpdDir(), "start.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil
}

// serviceStarting reports whether an updater holds startLock right now.
func (w *Worker) serviceStarting() bool {
	f, err := os.OpenFile(filepath.Join(w.P.UpdDir(), "start.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return false
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.Is(err, syscall.EWOULDBLOCK)
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}

// bootPoll is how often the boot recovery re-checks a busy lock.
var bootPoll = 500 * time.Millisecond

func (w *Worker) end() {
	if w.logf != nil {
		w.logf.Close()
		w.logf = nil
	}
	if w.lock != nil {
		_ = syscall.Flock(int(w.lock.Fd()), syscall.LOCK_UN)
		w.lock.Close()
		w.lock = nil
	}
}

func (w *Worker) rotateLog() {
	st, err := os.Stat(w.P.LogFile())
	if err != nil || st.Size() < 512<<10 {
		return
	}
	b, err := os.ReadFile(w.P.LogFile())
	if err != nil {
		return
	}
	b = b[len(b)-128<<10:]
	if i := bytes.IndexByte(b, '\n'); i >= 0 {
		b = b[i+1:]
	}
	_ = system.WriteFileAtomic(w.P.LogFile(), b, 0o644)
}

// Logf writes a timestamped log line (readable in the web UI).
func (w *Worker) Logf(format string, args ...any) {
	line := time.Now().UTC().Format("2006-01-02 15:04:05Z ") + fmt.Sprintf(format, args...) + "\n"
	if w.logf != nil {
		_, _ = w.logf.WriteString(line)
	}
	fmt.Fprint(os.Stderr, line)
}

func (w *Worker) readStatus() Status {
	var s Status
	b, err := os.ReadFile(w.P.StatusFile())
	if err == nil {
		_ = json.Unmarshal(b, &s)
	}
	if s.State == "" {
		s.State = "idle"
	}
	return s
}

func (w *Worker) save() {
	b, _ := json.MarshalIndent(w.status, "", "  ")
	_ = system.WriteFileAtomic(w.P.StatusFile(), b, 0o644)
}

func (w *Worker) step(name string, progress int) {
	w.status.Step, w.status.Progress = name, progress
	w.Logf("%s", name)
	w.save()
}

func (w *Worker) start(action, from, to string) {
	w.status.State, w.status.Action, w.status.RequestID = "running", action, w.reqID
	w.status.From, w.status.To, w.status.Error = from, to, ""
	w.status.StartedAt, w.status.FinishedAt = time.Now().UTC(), time.Time{}
	w.save()
}

func (w *Worker) finish(state, errMsg string) {
	w.status.State, w.status.Error, w.status.FinishedAt = state, errMsg, time.Now().UTC()
	if state == "done" {
		w.status.Progress = 100
	}
	if errMsg != "" {
		w.Logf("ERROR: %s", errMsg)
	}
	w.save()
}

func (w *Worker) writeJournal(j journal) error {
	b, _ := json.Marshal(j)
	return system.WriteFileAtomic(w.P.Journal(), b, 0o600)
}

func (w *Worker) readJournal() (*journal, error) {
	b, err := os.ReadFile(w.P.Journal())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var j journal
	if err := json.Unmarshal(b, &j); err != nil {
		return nil, fmt.Errorf("journal unreadable: %w", err)
	}
	return &j, nil
}

// readSpool opens a file written by the service user without following
// symlinks and copies it (size-capped) to dst in the root-only work dir.
func readSpool(src, dst string, max int64) error {
	f, err := os.OpenFile(src, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || st.Size() > max {
		return fmt.Errorf("%s: not a regular file or too large", filepath.Base(src))
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(f, max+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > max {
		err = errors.New("file too large")
	}
	return err
}

// ---- entry points ----

// HandleRequests serves the pending web UI request (hestia-updater.service).
func (w *Worker) HandleRequests() error {
	if err := w.begin(); err != nil {
		return err
	}
	defer w.end()
	reqPath := filepath.Join(w.P.SpoolDir(), "request.json")
	if err := w.recoverLocked(false); err != nil {
		// Keep the backup reference: do not accept new work on top of a
		// transaction that could not be undone.
		_ = os.Remove(reqPath)
		w.Logf("recovery failed, request refused: %v", err)
		return err
	}
	tmp := filepath.Join(w.P.WorkDir(), "request.json")
	err := readSpool(reqPath, tmp, 4096)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		_ = os.Remove(reqPath) // always consume, or the path unit would loop
		w.finish("failed", "invalid request: "+err.Error())
		return err
	}
	var req Request
	b, _ := os.ReadFile(tmp)
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || len(req.ID) > 64 || len(req.By) > 64 || len(req.SHA256) > 64 || len(req.Version) > 32 {
		_ = os.Remove(reqPath)
		w.finish("failed", "invalid request")
		return errors.New("invalid request")
	}
	w.reqID = req.ID
	// Mark the helper busy BEFORE consuming the request: the web UI checks
	// either request.json or a running status, so there is no gap in which
	// a second request could be filed over this one.
	w.start(req.Action, w.Version, "")
	_ = os.Remove(reqPath)
	w.Logf("request %s: %s (by %s)", req.ID, req.Action, req.By)
	switch req.Action {
	case "check":
		w.start("check", w.Version, "")
		if err := w.check(); err != nil {
			w.finish("failed", err.Error())
			return err
		}
		w.finish("done", "")
		return nil
	case "install-remote":
		return w.installRemote(req.Version)
	case "install-upload":
		w.start("install", w.Version, "")
		dst := filepath.Join(w.P.WorkDir(), "upload.zip")
		err := readSpool(filepath.Join(w.P.SpoolDir(), "upload.zip"), dst, release.MaxPackage)
		_ = os.Remove(filepath.Join(w.P.SpoolDir(), "upload.zip"))
		if err != nil {
			w.finish("failed", "uploaded package: "+err.Error())
			return err
		}
		if got, err := fileSHA256(dst); err != nil || req.SHA256 == "" || got != req.SHA256 {
			msg := "the uploaded package is not the one that was confirmed"
			w.finish("failed", msg)
			return errors.New(msg)
		}
		return w.handover(dst, "") // the digest the admin confirmed pins the upload
	case "import":
		return w.importStaged()
	default:
		w.finish("failed", "unknown action")
		return errors.New("unknown action")
	}
}

// CheckOnly is run by the daily timer.
func (w *Worker) CheckOnly() error {
	if err := w.begin(); err != nil {
		return err
	}
	defer w.end()
	if w.status.State == "running" {
		return nil
	}
	err := w.check()
	w.save()
	return err
}

// Recover rolls back an interrupted transaction (boot-time unit). In boot
// mode the service is not started here: it starts after this unit.
func (w *Worker) Recover(boot bool) error {
	if _, err := os.Lstat(w.P.Journal()); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		// Not "no journal": an unreadable state must not start the service.
		return fmt.Errorf("cannot read %s: %w", w.P.Journal(), err)
	}
	if boot {
		// The boot unit runs before hestia.service (Requires=). An updater
		// that is starting the service right now owns the journal: waiting
		// for it would deadlock both (it waits for "systemctl start", the
		// start waits for us), so we leave the journal to it. Any other
		// holder of the lock (a release check, a queued request) is waited
		// for: the journal must be handled before the service starts.
		for {
			err := w.lockAndOpen(true)
			if err == nil {
				break
			}
			if !errors.Is(err, errLocked) {
				return err
			}
			if w.serviceStarting() {
				return nil
			}
			time.Sleep(bootPoll)
		}
		defer w.end()
		return w.recoverLocked(boot)
	}
	if err := w.begin(); err != nil {
		return err
	}
	defer w.end()
	return w.recoverLocked(boot)
}

func (w *Worker) recoverLocked(boot bool) error {
	j, err := w.readJournal()
	if err != nil {
		w.finish("failed", "unreadable journal "+w.P.Journal()+": manual recovery needed ("+err.Error()+")")
		return err
	}
	if j == nil {
		return nil
	}
	w.Logf("found interrupted %s (%s -> %s, state %s)", j.Action, j.From, j.To, j.State)
	if j.State == "backup" {
		// Nothing was changed yet: drop the partial backup.
		os.Remove(j.Backup)
		os.Remove(w.P.Journal())
		if !boot {
			_, _ = w.Run.Run("systemctl", "start", "hestia.service")
		}
		w.finish("failed", "interrupted before any change; nothing to undo")
		return nil
	}
	err = w.rollback(j.Backup, errors.New("interrupted (crash or power loss); previous state restored"), boot)
	if _, statErr := os.Lstat(w.P.Journal()); statErr == nil {
		return err // restore failed: the journal stays and blocks new work
	}
	return nil
}

// ---- release check / download ----

func (w *Worker) check() error {
	settings, _ := store.ReadSettings(w.P.DataFile())
	av := &Available{CheckedAt: time.Now().UTC()}
	w.status.Available = av
	if settings.RepoURL == "" {
		av.Error = "no repository configured"
		return nil
	}
	api, err := release.LatestReleaseAPI(settings.RepoURL)
	if err != nil {
		av.Error = err.Error()
		return err
	}
	req, _ := http.NewRequest("GET", api, nil)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "hestia-updater/"+w.Version)
	res, err := w.HTTP.Do(req)
	if err != nil {
		av.Error = "repository not reachable"
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		av.Error = fmt.Sprintf("repository answered HTTP %d", res.StatusCode)
		return errors.New(av.Error)
	}
	var rel struct {
		Tag    string `json:"tag_name"`
		Body   string `json:"body"`
		URL    string `json:"html_url"`
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
			Size int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&rel); err != nil {
		av.Error = "unexpected repository answer"
		return err
	}
	v := version.Clean(rel.Tag)
	if !version.Valid(v) {
		av.Error = "latest release tag is not a version: " + rel.Tag
		return errors.New(av.Error)
	}
	av.Version, av.URL = v, rel.URL
	if len(rel.Body) > 4000 {
		rel.Body = rel.Body[:4000]
	}
	av.Notes = strings.ToValidUTF8(rel.Body, "")
	for _, a := range rel.Assets {
		if a.Name == release.AssetName(v) && strings.HasPrefix(a.URL, "https://") {
			av.Asset, av.Size = a.URL, a.Size
		}
	}
	av.Newer = version.Compare(v, w.Version) > 0
	if av.Newer && av.Asset == "" {
		av.Error = "release " + v + " has no " + release.AssetName(v) + " asset"
	}
	w.Logf("latest release %s (installed %s)", v, w.Version)
	return nil
}

// installRemote installs the latest release. want is the version the admin
// confirmed ("" only for older requests): if the latest release is another
// one by now, nothing is installed and the admin has to confirm again.
func (w *Worker) installRemote(want string) error {
	w.start("install", w.Version, "")
	w.step("checking the repository", 5)
	if err := w.check(); err != nil {
		w.finish("failed", err.Error())
		return err
	}
	av := w.status.Available
	if !av.Newer || av.Asset == "" {
		msg := "no newer release to install"
		if av.Error != "" {
			msg = av.Error
		}
		w.finish("failed", msg)
		return errors.New(msg)
	}
	if want != "" && av.Version != want {
		msg := fmt.Sprintf("the latest release is now %s, not the confirmed %s: check again and confirm", av.Version, want)
		w.finish("failed", msg)
		return errors.New(msg)
	}
	w.status.To = av.Version
	w.step("downloading "+release.AssetName(av.Version), 10)
	dst := filepath.Join(w.P.WorkDir(), "download.zip")
	res, err := w.HTTP.Get(av.Asset)
	if err != nil {
		w.finish("failed", "download failed: "+err.Error())
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		w.finish("failed", fmt.Sprintf("download answered HTTP %d", res.StatusCode))
		return errors.New("download failed")
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		w.finish("failed", err.Error())
		return err
	}
	n, err := io.Copy(f, io.LimitReader(res.Body, release.MaxPackage+1))
	f.Close()
	if err != nil || n > release.MaxPackage {
		w.finish("failed", "download failed or package too large")
		return errors.New("download failed")
	}
	return w.handover(dst, av.Version)
}

// handover verifies the package with the installed code, extracts the new
// binary and execs its "update-apply". This command line is a stable
// contract between versions: update-apply --package <zip> --from <version>.
func (w *Worker) handover(pkgPath, want string) error {
	w.step("verifying signature and checksums", 20)
	keys, err := release.LoadTrusted(w.P.UpdatePub())
	if err != nil {
		w.finish("failed", err.Error())
		return err
	}
	pkg, err := release.Open(pkgPath, keys, true)
	if err != nil {
		w.finish("failed", err.Error())
		return err
	}
	ver := pkg.Manifest.Version
	w.status.To = ver
	if want != "" && ver != want {
		pkg.Close()
		msg := fmt.Sprintf("the package is version %s, expected %s", ver, want)
		w.finish("failed", msg)
		return errors.New(msg)
	}
	if version.Compare(ver, w.Version) <= 0 {
		pkg.Close()
		msg := fmt.Sprintf("package %s is not newer than the installed %s", ver, w.Version)
		w.finish("failed", msg)
		return errors.New(msg)
	}
	newBin := filepath.Join(w.P.WorkDir(), "hestia-server-"+ver)
	err = pkg.ExtractFile(release.BinaryName(), newBin)
	pkg.Close()
	if err != nil {
		w.finish("failed", "package has no binary for this machine: "+err.Error())
		return err
	}
	out, err := exec.Command(newBin, "version").Output()
	if err != nil || !strings.Contains(string(out), ver) {
		w.finish("failed", "new binary does not run on this machine")
		return errors.New("new binary does not run")
	}
	w.step("handing over to version "+ver, 25)
	w.end() // release the lock; the new process takes it again
	return w.Exec(newBin, []string{"hestia-server", "update-apply", "--package", pkgPath, "--from", w.Version, "--request", w.reqID})
}

// ApplyUpdate runs inside the NEW binary after the handover.
func (w *Worker) ApplyUpdate(pkgPath, from, reqID string) error {
	if err := w.begin(); err != nil {
		return err
	}
	defer w.end()
	w.reqID = reqID
	w.start("install", from, w.Version)
	keys, err := release.LoadTrusted(w.P.UpdatePub())
	if err != nil {
		w.finish("failed", err.Error())
		return err
	}
	pkg, err := release.Open(pkgPath, keys, true)
	if err != nil {
		w.finish("failed", err.Error())
		return err
	}
	defer pkg.Close()
	if pkg.Manifest.Version != w.Version {
		w.finish("failed", "package version does not match this binary")
		return errors.New("version mismatch")
	}
	staged := filepath.Join(w.P.WorkDir(), "hestia-server.new")
	if err := pkg.ExtractFile(release.BinaryName(), staged); err != nil {
		w.finish("failed", err.Error())
		return err
	}
	err = w.Transact(Txn{Action: "update", From: from, To: w.Version, Want: w.Version, Mutate: func() error {
		w.step("installing the new binary", 55)
		return installBinary(staged, w.P.Binary())
	}})
	os.Remove(pkgPath)
	cleanWork(w.P.WorkDir())
	return err
}

func installBinary(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return system.WriteFileAtomic(dst, b, 0o755)
}

func cleanWork(dir string) {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		os.RemoveAll(filepath.Join(dir, e.Name()))
	}
}

// ---- the transaction ----

// Txn describes one change.
type Txn struct {
	Action string
	From   string
	To     string
	Want   string // version the health check must report ("" = any)
	Mutate func() error
	// Extra paths to back up (e.g. legacy files touched by an adoption).
	Extra []string
}

func (w *Worker) targets(extra []string) ([]target, error) {
	p := w.P
	// Targets are production paths ("/var/lib/hestia", ...); with a test
	// root they are made relative to it. Never "/" itself.
	var relErr error
	rel := func(s string) string {
		if p.Root == "" {
			return filepath.Clean(s)
		}
		r, err := filepath.Rel(p.Root, s)
		if err != nil || r == "." || strings.HasPrefix(r, "..") {
			relErr = fmt.Errorf("backup target %s outside root %s", s, p.Root)
			return ""
		}
		return "/" + filepath.ToSlash(r)
	}
	t := []target{
		{Path: rel(p.DataDir()), Exclude: []string{"spool"}},
		{Path: rel(p.EtcDir())},
		{Path: rel(p.Binary())},
		{Path: rel(p.BinLink())},
	}
	for _, u := range system.Units {
		t = append(t, target{Path: rel(p.Unit(u))})
	}
	seen := map[string]bool{}
	for _, x := range t {
		seen[x.Path] = true
	}
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			t = append(t, target{Path: s})
		}
	}
	if c, err := p.LoadConfig(); err == nil && c.Nginx.Managed {
		add(c.Nginx.Site)
		add(c.Nginx.Enabled)
		add(c.Nginx.RateLimit)
	}
	for _, e := range extra {
		add(e)
	}
	if relErr != nil {
		return nil, relErr
	}
	for _, x := range t {
		if !filepath.IsAbs(x.Path) || filepath.Clean(x.Path) == "/" {
			return nil, fmt.Errorf("invalid backup target %q", x.Path)
		}
	}
	return t, nil
}

// Transact runs a change with backup, health check and rollback.
func (w *Worker) Transact(t Txn) error {
	if w.status.State != "running" {
		w.start(t.Action, t.From, t.To)
	}
	// Never start over an unresolved transaction: its journal is the only
	// pointer to the backup that must be restored first.
	if _, err := os.Lstat(w.P.Journal()); err == nil {
		msg := "a previous update/restore was not rolled back; fix it first (see the log), then retry"
		w.finish("failed", msg)
		return errors.New(msg)
	}
	backup := filepath.Join(w.P.BackupDir(), BackupName(time.Now(), t.Action+"-"+safeName(t.From)))
	j := journal{State: "backup", Action: t.Action, From: t.From, To: t.To, Backup: backup, StartedAt: time.Now().UTC()}
	if err := w.writeJournal(j); err != nil {
		w.finish("failed", err.Error())
		return err
	}
	// Stop first: the backup must contain every write the API confirmed,
	// otherwise a rollback would silently drop them.
	w.step("stopping the service", 30)
	if _, err := w.Run.Run("systemctl", "stop", "hestia.service"); err != nil {
		os.Remove(w.P.Journal())
		w.finish("failed", "cannot stop the service, nothing changed: "+err.Error())
		return err
	}
	w.step("backing up data and configuration", 35)
	targets, err := w.targets(t.Extra)
	if err == nil {
		err = createBackup(w.P.Root, backup, t.From, t.Action, targets)
	}
	if err != nil {
		// createBackup removes its own partial file; never remove a file
		// this transaction did not create.
		os.Remove(w.P.Journal())
		_, _ = w.Run.Run("systemctl", "start", "hestia.service")
		w.finish("failed", "backup failed, nothing changed: "+err.Error())
		return err
	}
	j.State = "applying"
	if err := w.writeJournal(j); err != nil {
		// Nothing was changed yet: undo the stop.
		os.Remove(backup)
		os.Remove(w.P.Journal())
		_, _ = w.Run.Run("systemctl", "start", "hestia.service")
		w.finish("failed", "cannot record the transaction, nothing changed: "+err.Error())
		return err
	}
	w.Logf("backup %s", filepath.Base(backup))
	fail := func(err error) error { return w.rollback(backup, err, false) }

	if t.Mutate != nil {
		if err := t.Mutate(); err != nil {
			return fail(err)
		}
	}
	// Files written by the change (an import, done as root) must belong to
	// the service user before the migration runs as that user.
	if !w.NoUser {
		if err := chownTree(w.P.DataDir()); err != nil {
			return fail(err)
		}
	}
	w.step("migrating data", 65)
	if err := w.migrateData(); err != nil {
		return fail(err)
	}
	w.step("updating services and configuration", 75)
	ap := &system.Applier{P: w.P, Run: w.Run, Log: w.Logf, NoUser: w.NoUser}
	if _, err := ap.Apply(); err != nil {
		return fail(err)
	}
	w.step("starting the service", 85)
	release, err := w.holdStartLock()
	if err != nil {
		return fail(err)
	}
	_, err = w.Run.Run("systemctl", "start", "hestia.service")
	release()
	if err != nil {
		return fail(err)
	}
	w.step("health check", 92)
	if _, err := system.Health(w.P.Listen(), t.Want, w.HealthTimeout); err != nil {
		return fail(err)
	}
	os.Remove(w.P.Journal())
	w.pruneBackups()
	w.status.Installed = t.To
	if av := w.status.Available; av != nil && av.Version != "" {
		av.Newer = version.Compare(av.Version, t.To) > 0
	}
	w.Logf("%s completed (%s -> %s)", t.Action, t.From, t.To)
	w.finish("done", "")
	return nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// chownTree gives the data directory to the service user (no symlinks).
func chownTree(dir string) error {
	uid, gid, err := system.LookupUser(system.ServiceUser)
	if err != nil {
		return err
	}
	return filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("unexpected symlink %s in data dir", path)
		}
		return os.Lchown(path, uid, gid)
	})
}

func (w *Worker) migrateData() error {
	cmd := exec.Command(w.P.Binary(), "migrate-data", "--data", w.P.DataFile())
	if w.RunAsUser {
		uid, gid, err := system.LookupUser(system.ServiceUser)
		if err != nil {
			return err
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid), Groups: []uint32{}}}
		cmd.Dir = "/"
	}
	out, err := cmd.CombinedOutput()
	if s := strings.TrimSpace(string(out)); s != "" {
		w.Logf("%s", s)
	}
	if err != nil {
		return fmt.Errorf("data migration failed: %w", err)
	}
	return nil
}

func (w *Worker) rollback(backup string, cause error, boot bool) error {
	w.status.State = "running"
	w.step("rolling back: "+cause.Error(), 95)
	if _, err := w.Run.Run("systemctl", "stop", "hestia.service"); err != nil && !boot {
		// Restoring under a running service could mix old and new data:
		// keep the journal so the next run (or the boot unit) retries.
		w.finish("failed", fmt.Sprintf("%v; rollback NOT done, the service could not be stopped: %v", cause, err))
		return err
	}
	if err := restoreBackup(w.P.Root, backup); err != nil {
		w.finish("failed", fmt.Sprintf("%v; ROLLBACK FAILED: %v (backup kept: %s)", cause, err, backup))
		return err
	}
	_, _ = w.Run.Run("systemctl", "daemon-reload")
	if c, err := w.P.LoadConfig(); err == nil && c.Nginx.Managed {
		if _, err := w.Run.Run("nginx", "-t"); err == nil {
			_, _ = w.Run.Run("systemctl", "reload", "nginx")
		}
	}
	os.Remove(w.P.Journal())
	if !boot {
		if _, err := w.Run.Run("systemctl", "start", "hestia.service"); err != nil {
			w.finish("failed", fmt.Sprintf("%v; previous files restored but the service does not start: %v", cause, err))
			return cause
		}
		v, err := system.Health(w.P.Listen(), "", w.HealthTimeout)
		if err != nil {
			w.finish("failed", fmt.Sprintf("%v; previous files restored but the service is not healthy: %v", cause, err))
			return cause
		}
		w.Logf("previous version %s is running again", v)
	}
	w.finish("rolled-back", cause.Error())
	return cause
}

// BackupName is a unique, chronologically sortable backup file name:
// UTC time to the microsecond plus a random suffix, so two operations in
// the same second never share (or delete) a file.
func BackupName(now time.Time, what string) string {
	var r [4]byte
	_, _ = rand.Read(r[:])
	return fmt.Sprintf("%s-%s-%s.tar.gz", now.UTC().Format("20060102-150405.000000"), what, hex.EncodeToString(r[:]))
}

// PreImportPrefix marks the copies taken by the "import" command.
const PreImportPrefix = "pre-import-"

// pruneBackups keeps the newest KeepBackups of each family separately:
// update/restore snapshots (named by time) and pre-import copies, so a
// series of imports can never push out the snapshot of the last update.
func (w *Worker) pruneBackups() { PruneBackups(w.P) }

// PruneBackups applies the retention to p's backup directory (also used by
// the console import after a successful run).
func PruneBackups(p system.Paths) {
	ents, _ := os.ReadDir(p.BackupDir())
	fam := map[bool][]string{}
	for _, e := range ents {
		n := e.Name()
		if e.Type().IsRegular() && strings.HasSuffix(n, ".tar.gz") {
			pre := strings.HasPrefix(n, PreImportPrefix)
			fam[pre] = append(fam[pre], n)
		}
	}
	for _, names := range fam {
		sort.Strings(names) // names start with the UTC time
		for len(names) > KeepBackups {
			os.Remove(filepath.Join(p.BackupDir(), names[0]))
			names = names[1:]
		}
	}
}

func safeName(s string) string {
	if !version.Valid(s) {
		return "unknown"
	}
	return s
}

// Adopt upgrades a 1.x installation: mutate installs this binary, the
// configuration, the trusted key and migrates the data; the rest is the
// usual transaction (backup, converge, start, health check, rollback).
func (w *Worker) Adopt(from string, extra []string, mutate func() error) error {
	if err := w.begin(); err != nil {
		return err
	}
	defer w.end()
	if err := w.recoverLocked(false); err != nil {
		return err
	}
	return w.Transact(Txn{Action: "adopt", From: from, To: w.Version, Want: w.Version, Extra: extra, Mutate: func() error {
		w.step("installing "+w.Version+" and converting the installation", 55)
		return mutate()
	}})
}
