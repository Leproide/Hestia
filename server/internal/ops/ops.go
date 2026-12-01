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

// Package ops is the service-side half of updates, exports and imports. It
// runs inside hestia.service (unprivileged): it reads the helper status,
// files requests in the spool directory, verifies uploaded packages for
// immediate feedback and builds / decrypts archives. Everything that needs
// root is done by the updater helper.
package ops

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Leproide/Hestia/server/internal/archive"
	"github.com/Leproide/Hestia/server/internal/release"
	"github.com/Leproide/Hestia/server/internal/store"
	"github.com/Leproide/Hestia/server/internal/system"
	"github.com/Leproide/Hestia/server/internal/updater"
	"github.com/Leproide/Hestia/server/internal/version"
)

// ErrBusy means another request is pending or running.
var ErrBusy = errors.New("busy")

// ErrUploadChanged means the waiting upload is not the confirmed one.
var ErrUploadChanged = errors.New("upload_changed")

// Ops is bound to the running store.
type Ops struct {
	P  system.Paths
	St *store.Store
	// mu serialises the producers (HTTP handlers): the busy check, the
	// staging and request.json are one step. TryLock: a second admin gets
	// "busy" instead of waiting for a long upload.
	mu sync.Mutex
}

func (o *Ops) spool(name string) string { return filepath.Join(o.P.SpoolDir(), name) }

// Status collects what the update page shows.
func (o *Ops) Status() map[string]any {
	var st updater.Status
	if b, err := os.ReadFile(o.P.StatusFile()); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	if st.State == "" {
		st.State = "idle"
	}
	// "newer" was computed by the last check against the version installed
	// at that time: after an update it would still offer the release that
	// is now running. Compare with the running version instead.
	if av := st.Available; av != nil && av.Version != "" {
		av.Newer = version.Compare(av.Version, version.Version) > 0
	}
	out := map[string]any{"installed": version.Version, "schema": store.SchemaVersion, "status": st}
	if keys, err := release.LoadTrusted(o.P.UpdatePub()); err == nil {
		ids := []string{}
		for _, k := range keys {
			ids = append(ids, release.KeyID(k))
		}
		out["keys"] = ids
	} else {
		out["keys"] = []string{}
		out["keyError"] = err.Error()
	}
	_, err := os.Stat(o.P.Unit("hestia-updater.path"))
	out["helper"] = err == nil
	_, err = os.Stat(o.spool("request.json"))
	out["pending"] = err == nil
	out["log"] = tail(o.P.LogFile(), 150)
	return out
}

func tail(path string, n int) []string {
	f, err := os.Open(path)
	if err != nil {
		return []string{}
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > 256<<10 {
		_, _ = f.Seek(st.Size()-256<<10, io.SeekStart)
	}
	var lines []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		lines = append(lines, sc.Text())
		if len(lines) > n {
			lines = lines[1:]
		}
	}
	if lines == nil {
		lines = []string{}
	}
	return lines
}

// busy reports whether the helper has work pending or running.
func (o *Ops) busy() bool {
	if _, err := os.Stat(o.spool("request.json")); err == nil {
		return true
	}
	var st updater.Status
	if b, err := os.ReadFile(o.P.StatusFile()); err == nil && json.Unmarshal(b, &st) == nil {
		// A run that never finished within an hour is stale (helper killed).
		return st.State == "running" && time.Since(st.StartedAt) < time.Hour
	}
	return false
}

// Request files a request for the root helper.
func (o *Ops) Request(action, by string) (string, error) {
	if !o.mu.TryLock() {
		return "", ErrBusy
	}
	defer o.mu.Unlock()
	return o.request(action, by, "")
}

// RequestRemoteInstall files "install-remote" for the release version the
// admin saw and confirmed: the helper refuses to install any other one.
func (o *Ops) RequestRemoteInstall(ver, by string) (string, error) {
	if !version.Valid(ver) {
		return "", ErrVersion
	}
	if !o.mu.TryLock() {
		return "", ErrBusy
	}
	defer o.mu.Unlock()
	return o.requestFull(updater.Request{Action: "install-remote", By: by, Version: ver})
}

// ErrVersion: not a MAJOR.MINOR.PATCH version.
var ErrVersion = errors.New("invalid_version")

// RequestUploadInstall files "install-upload" for the upload whose SHA-256
// the admin confirmed; it fails if the waiting upload is another file.
func (o *Ops) RequestUploadInstall(sha, by string) (string, error) {
	if !o.mu.TryLock() {
		return "", ErrBusy
	}
	defer o.mu.Unlock()
	if cur := o.UploadSHA256(); cur == "" || cur != sha {
		return "", ErrUploadChanged
	}
	return o.request("install-upload", by, sha)
}

func (o *Ops) request(action, by, sha string) (string, error) {
	return o.requestFull(updater.Request{Action: action, By: by, SHA256: sha})
}

func (o *Ops) requestFull(r updater.Request) (string, error) {
	if o.busy() {
		return "", ErrBusy
	}
	if _, err := os.Stat(o.P.Unit("hestia-updater.path")); err != nil {
		return "", errors.New("helper_missing")
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	r.ID = id
	req, _ := json.Marshal(r)
	if err := os.MkdirAll(o.P.SpoolDir(), 0o700); err != nil {
		return "", err
	}
	// Written last and atomically: its appearance triggers the path unit.
	return id, system.WriteFileAtomic(o.spool("request.json"), req, 0o600)
}

// UploadInfo is returned after a package upload.
type UploadInfo struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
	Signed  bool   `json:"signed"`
	KeyID   string `json:"keyId"`
	Newer   bool   `json:"newer"`
	SHA256  string `json:"sha256"`
}

// StageUpload stores and verifies an uploaded package.
func (o *Ops) StageUpload(r io.Reader) (*UploadInfo, error) {
	if !o.mu.TryLock() {
		return nil, ErrBusy
	}
	defer o.mu.Unlock()
	if o.busy() {
		return nil, ErrBusy
	}
	if err := os.MkdirAll(o.P.SpoolDir(), 0o700); err != nil {
		return nil, err
	}
	tmp := o.spool("upload.zip.tmp")
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}
	hasher := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, hasher), io.LimitReader(r, release.MaxPackage+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > release.MaxPackage {
		err = errors.New("package too large")
	}
	if err != nil {
		os.Remove(tmp)
		return nil, err
	}
	keys, err := release.LoadTrusted(o.P.UpdatePub())
	if err != nil {
		os.Remove(tmp)
		return nil, err
	}
	pkg, err := release.Open(tmp, keys, true)
	if err != nil {
		os.Remove(tmp)
		return nil, err
	}
	m := pkg.Manifest
	info := &UploadInfo{Version: m.Version, Notes: m.Notes, Signed: pkg.Signed, KeyID: pkg.KeyID,
		Newer: version.Compare(m.Version, version.Version) > 0, SHA256: hex.EncodeToString(hasher.Sum(nil))}
	pkg.Close()
	if !info.Newer {
		os.Remove(tmp)
		return info, fmt.Errorf("version %s is not newer than %s", m.Version, version.Version)
	}
	if err := system.WriteFileAtomic(o.spool("upload.sha256"), []byte(info.SHA256), 0o600); err != nil {
		os.Remove(tmp)
		return nil, err
	}
	return info, os.Rename(tmp, o.spool("upload.zip"))
}

// UploadSHA256 is the hash of the waiting upload ("" if none).
func (o *Ops) UploadSHA256() string {
	if !o.HasUpload() {
		return ""
	}
	b, err := os.ReadFile(o.spool("upload.sha256"))
	if err != nil || len(b) != 64 {
		return ""
	}
	return string(b)
}

// HasUpload reports whether a verified upload is waiting.
func (o *Ops) HasUpload() bool {
	_, err := os.Stat(o.spool("upload.zip"))
	return err == nil
}

// Export writes an encrypted archive of the whole instance.
func (o *Ops) Export(w io.Writer, password string) error {
	data, err := o.St.Snapshot()
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	meta, _ := json.Marshal(map[string]any{"app": version.Version, "schema": store.SchemaVersion, "created": now})
	days := 0
	if env, err := system.ReadEnv(o.P.EnvFile()); err == nil {
		days, _ = strconv.Atoi(env["HESTIA_SESSION_DAYS"])
	}
	cfg, _ := json.Marshal(updater.ImportConfig{SessionDays: days})
	files := []archive.File{
		{Name: "meta.json", Data: meta},
		{Name: "config.json", Data: cfg},
		{Name: "data.json", Data: data},
		{Name: "master.key", Data: o.St.Key()},
	}
	ents, _ := os.ReadDir(filepath.Join(o.St.Dir(), "avatars"))
	for _, e := range ents {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".jpg") && len(e.Name()) == 36 {
			files = append(files, archive.File{Name: "avatars/" + e.Name(), Path: filepath.Join(o.St.Dir(), "avatars", e.Name())})
		}
	}
	return archive.Write(w, password, archive.Header{App: version.Version, Schema: store.SchemaVersion, Created: now, Host: archive.SafeHost()}, files)
}

// StageImportAndRequest stages an archive and files the import request as
// one step (no other producer can interleave).
func (o *Ops) StageImportAndRequest(r io.Reader, password, by string) (archive.Header, string, error) {
	if !o.mu.TryLock() {
		return archive.Header{}, "", ErrBusy
	}
	defer o.mu.Unlock()
	h, err := o.stageImport(r, password)
	if err != nil {
		return h, "", err
	}
	id, err := o.request("import", by, "")
	if err != nil {
		os.RemoveAll(o.spool("import"))
	}
	return h, id, err
}

// stageImport decrypts and validates an archive into spool/import.
func (o *Ops) stageImport(r io.Reader, password string) (archive.Header, error) {
	if o.busy() {
		return archive.Header{}, ErrBusy
	}
	tmp := o.spool("import.tmp")
	os.RemoveAll(tmp)
	h, err := archive.Extract(io.LimitReader(r, archive.MaxArchive), password, tmp)
	if err != nil {
		return h, err
	}
	if h.Schema > store.SchemaVersion {
		os.RemoveAll(tmp)
		return h, fmt.Errorf("%w (archive schema %d, this version %d)", store.ErrSchemaNewer, h.Schema, store.SchemaVersion)
	}
	if err := updater.ValidateStaged(tmp); err != nil {
		os.RemoveAll(tmp)
		return h, err
	}
	dst := o.spool("import")
	os.RemoveAll(dst)
	return h, os.Rename(tmp, dst)
}

// HoldForTest takes the producer lock (tests only) and returns its release.
func (o *Ops) HoldForTest() func() {
	o.mu.Lock()
	return o.mu.Unlock
}
