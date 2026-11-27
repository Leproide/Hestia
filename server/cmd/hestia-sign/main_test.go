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
	"runtime"
	"testing"
)

// keygen -> pack -> verify with throw-away keys outside the repository.
func TestKeygenPackVerify(t *testing.T) {
	keys := t.TempDir()
	if err := keygen(keys); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		st, _ := os.Stat(filepath.Join(keys, "update.key"))
		if st.Mode().Perm() != 0o600 {
			t.Fatalf("private key mode %v", st.Mode().Perm())
		}
	}
	before, _ := os.ReadFile(filepath.Join(keys, "update.key"))
	if err := keygen(keys); err == nil {
		t.Fatal("existing key overwritten")
	}
	if after, _ := os.ReadFile(filepath.Join(keys, "update.key")); string(after) != string(before) {
		t.Fatal("private key changed")
	}
	// Only the public half exists: keygen must not overwrite it either.
	other := t.TempDir()
	os.WriteFile(filepath.Join(other, "update.pub"), []byte("someone else's"), 0o644)
	if err := keygen(other); err == nil {
		t.Fatal("existing public key overwritten")
	}
	if _, err := os.Stat(filepath.Join(other, "update.key")); err == nil {
		t.Fatal("half-written pair left behind")
	}

	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "bin"), 0o755)
	os.WriteFile(filepath.Join(dir, "bin", "hestia-server-linux-amd64"), []byte("bin"), 0o644)
	out := filepath.Join(t.TempDir(), "hestia-2.0.1.zip")
	if err := pack(filepath.Join(keys, "update.key"), "2.0.1", "", out, dir); err != nil {
		t.Fatal(err)
	}
	if err := verify(filepath.Join(keys, "update.pub"), out); err != nil {
		t.Fatal(err)
	}
	if err := verify(filepath.Join(other, "update.pub"), out); err == nil {
		t.Fatal("verified with a bad key file")
	}
}
