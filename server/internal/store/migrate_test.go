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

package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A data file as written by Hestia 1.x (the first install on Muninn).
const schema1 = `{"schema":1,"users":[{"id":"aa","username":"mauro","displayName":"Mauro","passHash":"x","isAdmin":true,"active":true,"canCreate":true,"canShare":true,"canDeleteOthers":true,"mustChangePassword":false,"createdAt":"2026-11-01T10:00:00Z"}],"sessions":[{"digest":"d","userId":"aa","createdAt":"2026-11-01T10:00:00Z","expiresAt":"2027-01-01T10:00:00Z"}],"lists":[{"id":"l1","name":"Spesa","color":"blue","ownerId":"aa","visibleTo":[],"items":[],"version":1,"createdAt":"2026-11-01T10:00:00Z","updatedAt":"2026-11-01T10:00:00Z"}]}`

func TestMigrateFromSchema1(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "data.json")
	os.WriteFile(p, []byte(schema1), 0o600)
	st, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	st.Read(func(d *Data) {
		if d.Schema != SchemaVersion || len(d.Sessions) != 0 || len(d.Users) != 1 || len(d.Lists) != 1 || d.Devices == nil {
			t.Fatalf("bad migration: %+v", d)
		}
	})
	st.Close()
	if _, err := os.Stat(p + ".schema1.bak"); err != nil {
		t.Fatal("pre-migration copy missing")
	}
	if n, _ := FileSchema(p); n != SchemaVersion {
		t.Fatalf("file schema %d", n)
	}
	if _, err := os.Stat(filepath.Join(dir, "master.key")); err != nil {
		t.Fatal("master key not created")
	}
	// Re-opening is a no-op.
	st, err = Open(p)
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
}

func TestRefuseNewerAndGarbage(t *testing.T) {
	if _, _, err := Migrate([]byte(`{"schema":99}`)); !errors.Is(err, ErrSchemaNewer) {
		t.Fatalf("newer: %v", err)
	}
	for _, bad := range []string{`{}`, `{"schema":"1"}`, `{"schema":1.5}`, `not json`} {
		if _, _, err := Migrate([]byte(bad)); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	// A failed open leaves the file untouched.
	dir := t.TempDir()
	p := filepath.Join(dir, "data.json")
	os.WriteFile(p, []byte(strings.Replace(schema1, `"schema":1`, `"schema":7`, 1)), 0o600)
	if _, err := Open(p); err == nil {
		t.Fatal("opened newer schema")
	}
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), `"schema":7`) {
		t.Fatal("file modified")
	}
}
