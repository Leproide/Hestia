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

package release

import (
	"archive/zip"
	"crypto/ed25519"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func build(t *testing.T, sign bool) (string, []byte) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "bin"), 0o755)
	// Files deliberately without executable bits, as on Windows: the
	// package must still mark binaries and scripts executable.
	os.WriteFile(filepath.Join(dir, "bin", "hestia-server-linux-amd64"), []byte("#!/bin/sh\necho hi\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "install.sh"), []byte("#!/bin/sh\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "README.md"), []byte("readme"), 0o644)
	privT, pubT, _, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	priv, _ := ParsePrivate(privT)
	out := filepath.Join(t.TempDir(), "p.zip")
	var k = priv
	if !sign {
		k = nil
	}
	if _, err := Pack(dir, out, "2.1.0", 2, "notes", k); err != nil {
		t.Fatal(err)
	}
	return out, []byte(pubT)
}

func open(t *testing.T, pkg string, keys []ed25519.PublicKey, req bool) (*Package, error) {
	p, err := Open(pkg, keys, req)
	if err == nil {
		t.Cleanup(func() { p.Close() })
	}
	return p, err
}

// The executable bits are recorded in the archive itself (independent of
// the packing OS).
func TestArchiveModes(t *testing.T) {
	pkg, _ := build(t, true)
	zr, err := zip.OpenReader(pkg)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	want := map[string]os.FileMode{"bin/hestia-server-linux-amd64": 0o755, "install.sh": 0o755, "README.md": 0o644}
	for _, f := range zr.File {
		if m, ok := want[f.Name]; ok && f.Mode().Perm() != m {
			t.Fatalf("%s: mode %v in the archive, want %v", f.Name, f.Mode().Perm(), m)
		}
	}
}

func TestSignVerifyTamper(t *testing.T) {
	pkg, pubT := build(t, true)
	keys, err := ParsePublic(string(pubT))
	if err != nil || len(keys) != 1 {
		t.Fatal(err)
	}
	p, err := open(t, pkg, keys, true)
	if err != nil || !p.Signed || p.Manifest.Version != "2.1.0" {
		t.Fatalf("open: %v", err)
	}
	dst := filepath.Join(t.TempDir(), "bin")
	if err := p.ExtractFile("bin/hestia-server-linux-amd64", dst); err != nil {
		t.Fatal(err)
	}
	// POSIX permission check only where the file system has them.
	if runtime.GOOS != "windows" {
		if st, _ := os.Stat(dst); st.Mode()&0o100 == 0 {
			t.Fatal("extracted binary not executable")
		}
	}

	_, otherPub, _, _ := GenerateKey()
	other, _ := ParsePublic(otherPub)
	if _, err := open(t, pkg, other, true); !errors.Is(err, ErrSignature) {
		t.Fatalf("foreign key accepted: %v", err)
	}
	unsigned, _ := build(t, false)
	if _, err := open(t, unsigned, keys, true); !errors.Is(err, ErrUnsigned) {
		t.Fatalf("unsigned accepted: %v", err)
	}
	if p, err := open(t, unsigned, nil, false); err != nil || p.Signed {
		t.Fatalf("installer mode: %v", err)
	}

	// Rewrite the zip with a modified file but the original manifest.
	tampered := filepath.Join(t.TempDir(), "t.zip")
	func() {
		zr, err := zip.OpenReader(pkg)
		if err != nil {
			t.Fatal(err)
		}
		defer zr.Close()
		f, err := os.Create(tampered)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		zw := zip.NewWriter(f)
		defer zw.Close()
		for _, e := range zr.File {
			w, _ := zw.Create(e.Name)
			rc, _ := e.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			if e.Name == "README.md" {
				b = []byte("evil!!")
			}
			w.Write(b)
		}
		w, _ := zw.Create("extra.sh")
		w.Write([]byte("x"))
	}()
	if _, err := open(t, tampered, keys, true); err == nil {
		t.Fatal("tampered package accepted")
	}
	os.WriteFile(tampered, []byte("garbage"), 0o644)
	if _, err := open(t, tampered, keys, true); err == nil {
		t.Fatal("garbage accepted")
	}
}

func TestRepoURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/Leproide/Hestia":      "https://api.github.com/repos/Leproide/Hestia/releases/latest",
		"https://GitHub.com/Leproide/Hestia.git/": "https://api.github.com/repos/Leproide/Hestia/releases/latest",
		"https://git.example.org/me/hestia":       "https://git.example.org/api/v1/repos/me/hestia/releases/latest",
	} {
		got, err := LatestReleaseAPI(in)
		if err != nil || got != want {
			t.Fatalf("%s: %s %v", in, got, err)
		}
	}
	for _, bad := range []string{"http://github.com/a/b", "https://github.com/a", "https://u:p@github.com/a/b", "https://github.com/a/b/c", "file:///etc"} {
		if _, err := NormalizeRepoURL(bad); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}
