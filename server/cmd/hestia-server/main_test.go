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
	"os"
	"path/filepath"
	"testing"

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
