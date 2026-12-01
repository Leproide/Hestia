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
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"syscall"

	"github.com/Leproide/Hestia/server/internal/auth"
	"github.com/Leproide/Hestia/server/internal/secret"
	"github.com/Leproide/Hestia/server/internal/store"
	"github.com/Leproide/Hestia/server/internal/system"
)

var avatarRe = regexp.MustCompile(`^[0-9a-f]{32}\.jpg$`)

// ImportConfig is the whitelisted server configuration carried by an
// export (config.json). Machine-specific integration (domain, nginx, TLS)
// is deliberately not included.
type ImportConfig struct {
	SessionDays int `json:"sessionDays,omitempty"`
}

// ValidateStaged checks a decrypted archive directory: expected names only,
// regular files, master key size and data compatible with this version.
func ValidateStaged(dir string) error {
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == "." || rel == "avatars" {
				return nil
			}
			return fmt.Errorf("unexpected directory %s", rel)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("unexpected entry %s", rel)
		}
		switch {
		case rel == "data.json", rel == "master.key", rel == "meta.json", rel == "config.json":
		case len(rel) > 8 && rel[:8] == "avatars/" && avatarRe.MatchString(rel[8:]):
		default:
			return fmt.Errorf("unexpected file %s", rel)
		}
		return nil
	})
	if err != nil {
		return err
	}
	key, err := os.ReadFile(filepath.Join(dir, "master.key"))
	if err != nil || len(key) != 32 {
		return errors.New("master key missing or invalid")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "data.json"))
	if err != nil {
		return err
	}
	migrated, _, err := store.Migrate(raw)
	if err != nil {
		return fmt.Errorf("data: %w", err)
	}
	// Decode exactly as the server will: a field of the wrong type must be
	// refused here, before any existing file is replaced.
	var d store.Data
	if err := json.Unmarshal(migrated, &d); err != nil {
		return fmt.Errorf("data does not match this version: %w", err)
	}
	if err := d.Validate(); err != nil {
		return fmt.Errorf("data rejected: %w", err)
	}
	// Every account must be reachable by the login: a canonical username
	// (the login lower-cases before an exact match, so two names that
	// normalise alike would also collide) and a password hash it can verify.
	for _, u := range d.Users {
		if u == nil {
			continue
		}
		if n, ok := store.NormUsername(u.Username); !ok || n != u.Username {
			return fmt.Errorf("username %q is not in a form the login accepts", u.Username)
		}
		if !auth.ValidHash(u.PassHash) {
			return fmt.Errorf("the password of %q is stored in a format this version cannot verify", u.Username)
		}
	}
	// The service must be able to save this state on its first change.
	if err := store.CheckWritable(&d); err != nil {
		return fmt.Errorf("data too large for this version: %w", err)
	}
	// The master key must be the one that encrypted this data: otherwise the
	// second factor of every enrolled user would stop working after the
	// restore. Only decryptability is checked; nothing is kept or logged.
	k := secret.Key(key)
	for _, u := range d.Users {
		if u == nil || u.MFA == nil {
			continue
		}
		for _, enc := range []string{u.MFA.SecretEnc} { // a pending enrolment can simply be restarted
			if enc == "" {
				continue
			}
			if _, err := k.Open(enc, "totp:"+u.ID); err != nil {
				return fmt.Errorf("the master key does not match the data (second factor of %q cannot be read)", u.Username)
			}
		}
	}
	return nil
}

// copyTree copies a validated staged tree (no symlinks are followed).
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(src, p)
		if rerr != nil {
			return rerr
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		f, err := os.OpenFile(p, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
		if err != nil {
			return err
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil || !st.Mode().IsRegular() || st.Size() > 64<<20 {
			return fmt.Errorf("%s: not a regular file", rel)
		}
		b := make([]byte, st.Size())
		if _, err := f.ReadAt(b, 0); err != nil && st.Size() > 0 {
			return err
		}
		return os.WriteFile(target, b, 0o600)
	})
}

// dropTransientCredentials removes browser sessions and pending pairing
// codes from an archive's data: something revoked after the export (a
// stolen session, a leaked invite) must not come back with a restore. This
// also covers archives made by older versions. Paired apps are kept, as
// is every other field (numbers are copied exactly).
func dropTransientCredentials(raw []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc map[string]json.RawMessage
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("data: %w", err)
	}
	delete(doc, "sessions")
	delete(doc, "pairingCodes")
	return json.Marshal(doc)
}

// ApplyImportFiles replaces the data directory content (except the spool)
// with a validated staged archive and applies the whitelisted config.
func ApplyImportFiles(p system.Paths, staged string) error {
	ents, err := os.ReadDir(p.DataDir())
	if err != nil {
		return err
	}
	for _, e := range ents {
		// The spool belongs to the service; the lock file must survive so
		// that whoever holds the lock keeps holding the same file.
		if e.Name() == "spool" || e.Name() == "data.json.lock" {
			continue
		}
		if err := os.RemoveAll(filepath.Join(p.DataDir(), e.Name())); err != nil {
			return err
		}
	}
	for _, name := range []string{"data.json", "master.key"} {
		b, err := os.ReadFile(filepath.Join(staged, name))
		if err != nil {
			return err
		}
		if name == "data.json" {
			if b, err = dropTransientCredentials(b); err != nil {
				return err
			}
		}
		if err := system.WriteFileAtomic(filepath.Join(p.DataDir(), name), b, 0o600); err != nil {
			return err
		}
	}
	if _, err := os.Stat(filepath.Join(staged, "avatars")); err == nil {
		if err := copyTree(filepath.Join(staged, "avatars"), filepath.Join(p.DataDir(), "avatars")); err != nil {
			return err
		}
	}
	if b, err := os.ReadFile(filepath.Join(staged, "config.json")); err == nil {
		var c ImportConfig
		if json.Unmarshal(b, &c) == nil && c.SessionDays >= 1 && c.SessionDays <= 365 {
			if err := system.SetEnv(p.EnvFile(), map[string]string{"HESTIA_SESSION_DAYS": strconv.Itoa(c.SessionDays)}); err != nil {
				return err
			}
		}
	}
	return nil
}

// importStaged applies the archive the web UI decrypted into spool/import.
func (w *Worker) importStaged() error {
	w.start("import", w.Version, w.Version)
	src := filepath.Join(w.P.SpoolDir(), "import")
	dst := filepath.Join(w.P.WorkDir(), "import")
	os.RemoveAll(dst)
	defer os.RemoveAll(src)
	defer os.RemoveAll(dst)
	w.step("checking the archive", 15)
	if st, err := os.Lstat(src); err != nil || !st.IsDir() {
		w.finish("failed", "no staged archive")
		return errors.New("no staged archive")
	}
	if err := copyTree(src, dst); err != nil {
		w.finish("failed", "staged archive: "+err.Error())
		return err
	}
	if err := ValidateStaged(dst); err != nil {
		w.finish("failed", "archive rejected: "+err.Error())
		return err
	}
	return w.Transact(Txn{Action: "import", From: w.Version, To: w.Version, Want: w.Version, Mutate: func() error {
		w.step("replacing data with the archive", 55)
		return ApplyImportFiles(w.P, dst)
	}})
}
