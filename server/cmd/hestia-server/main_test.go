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

package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Leproide/Hestia/server/internal/pairing"
	"github.com/Leproide/Hestia/server/internal/store"
	"github.com/Leproide/Hestia/server/internal/system"
)

// The pre-import copy is root-only from its first byte and nothing is left
// behind when tar fails.
func TestBackupDataDirPermissions(t *testing.T) {
	p := system.Paths{Root: t.TempDir()}
	os.MkdirAll(filepath.Join(p.DataDir(), "spool"), 0o700)
	os.WriteFile(p.DataFile(), []byte(`{"schema":2}`), 0o600)
	os.WriteFile(filepath.Join(p.DataDir(), "master.key"), make([]byte, 32), 0o600)
	old := 0
	old = syscallUmask(0o000) // most permissive umask: the mode must not depend on it
	defer syscallUmask(old)
	bk, err := backupDataDir(p)
	if err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(bk)
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("backup mode %v", st.Mode().Perm())
	}
	if dst, _ := os.Stat(p.BackupDir()); dst.Mode().Perm() != 0o700 {
		t.Fatalf("backup dir mode %v", dst.Mode().Perm())
	}
	os.WriteFile(p.DataFile(), []byte("changed"), 0o600)
	if err := restoreDataDir(p, bk); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p.DataFile()); string(b) != `{"schema":2}` {
		t.Fatalf("not restored: %s", b)
	}
	// tar failure (missing data dir): no partial file left.
	q := system.Paths{Root: t.TempDir()}
	if _, err := backupDataDir(q); err == nil {
		t.Fatal("backup of a missing dir succeeded")
	}
	if ents, _ := os.ReadDir(q.BackupDir()); len(ents) != 0 {
		t.Fatalf("partial backup left: %v", ents)
	}
}

// A pre-import copy that cannot be read back completely must not remove the
// current data: restoreDataDir checks and stages before replacing.
func TestRestoreDataDirRefusesDamagedCopy(t *testing.T) {
	p := system.Paths{Root: t.TempDir()}
	os.MkdirAll(filepath.Join(p.DataDir(), "spool"), 0o700)
	big := make([]byte, 512<<10)
	for i := range big {
		big[i] = byte(i*31 + i/7)
	}
	os.WriteFile(p.DataFile(), []byte(`{"schema":2}`), 0o600)
	os.WriteFile(filepath.Join(p.DataDir(), "master.key"), big, 0o600)
	bk, err := backupDataDir(p)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(bk)
	cut := bk + ".cut.tar.gz"
	os.WriteFile(cut, b[:len(b)/2], 0o600)
	os.WriteFile(p.DataFile(), []byte("imported"), 0o600)
	if err := restoreDataDir(p, cut); err == nil {
		t.Fatal("damaged copy accepted")
	}
	if got, _ := os.ReadFile(p.DataFile()); string(got) != "imported" {
		t.Fatalf("current data touched by a refused restore: %q", got)
	}
	if err := restoreDataDir(p, bk); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(p.DataFile()); string(got) != `{"schema":2}` {
		t.Fatalf("not restored: %q", got)
	}
	if _, err := os.Stat(filepath.Join(p.DataDir(), "spool")); err != nil {
		t.Fatal("spool removed")
	}
	if ents, _ := filepath.Glob(filepath.Join(filepath.Dir(p.DataDir()), ".hestia-restore-*")); len(ents) != 0 {
		t.Fatalf("staging left behind: %v", ents)
	}
}

// The console reset (lost access) also cancels pending pairing codes and
// links, like the web resets; paired devices are kept.
func TestCLIResetPasswordDropsPairingCodes(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	uid := "0123456789abcdef0123456789abcdef"
	st.Update(func(d *store.Data) error {
		d.Users = append(d.Users, &store.User{ID: uid, Username: "mauro", PassHash: "x", IsAdmin: true, Active: true})
		d.Devices = append(d.Devices, &store.Device{ID: "fedcba9876543210fedcba9876543210", UserID: uid, Digest: "d"})
		return pairing.Add(d, uid, "digest", time.Now(), 72*time.Hour, true, "")
	})
	old := stdin
	stdin = bufio.NewReader(strings.NewReader("a-new-long-password\n"))
	defer func() { stdin = old }()
	if err := cliResetPassword(st, "mauro"); err != nil {
		t.Fatal(err)
	}
	st.Read(func(d *store.Data) {
		if len(d.PairingCodes) != 0 {
			t.Fatal("pending pairing code survived the console reset")
		}
		if len(d.Devices) != 1 {
			t.Fatal("paired device removed")
		}
	})
}
