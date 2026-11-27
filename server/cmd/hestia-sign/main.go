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

// Command hestia-sign creates the update signing key and signs packages.
// It runs on the release machine (Linux, Windows, macOS); the private key
// never goes to the server.
//
//	hestia-sign keygen -dir DIR                       update.key + update.pub
//	hestia-sign pack -key update.key -version X.Y.Z [-notes FILE] -out hestia-X.Y.Z.zip DIR
//	hestia-sign verify -pub update.pub PACKAGE.zip
//	hestia-sign id -pub update.pub
package main

import (
	"crypto/ed25519"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Leproide/Hestia/server/internal/release"
	"github.com/Leproide/Hestia/server/internal/version"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "keygen":
		fs := flag.NewFlagSet("keygen", flag.ExitOnError)
		dir := fs.String("dir", ".", "output directory")
		_ = fs.Parse(os.Args[2:])
		err = keygen(*dir)
	case "pack":
		fs := flag.NewFlagSet("pack", flag.ExitOnError)
		key := fs.String("key", "", "private key (omit for an unsigned package)")
		ver := fs.String("version", "", "version X.Y.Z")
		notes := fs.String("notes", "", "release notes file")
		out := fs.String("out", "", "output zip")
		_ = fs.Parse(os.Args[2:])
		if fs.NArg() != 1 || *ver == "" || *out == "" {
			usage()
		}
		err = pack(*key, *ver, *notes, *out, fs.Arg(0))
	case "verify":
		fs := flag.NewFlagSet("verify", flag.ExitOnError)
		pub := fs.String("pub", "", "trusted public key file")
		_ = fs.Parse(os.Args[2:])
		if fs.NArg() != 1 || *pub == "" {
			usage()
		}
		err = verify(*pub, fs.Arg(0))
	case "id":
		fs := flag.NewFlagSet("id", flag.ExitOnError)
		pub := fs.String("pub", "", "public key file")
		_ = fs.Parse(os.Args[2:])
		var keys []ed25519.PublicKey
		if keys, err = release.LoadTrusted(*pub); err == nil {
			for _, k := range keys {
				fmt.Println(release.KeyID(k))
			}
		}
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  hestia-sign keygen -dir DIR
  hestia-sign pack -key update.key -version X.Y.Z [-notes FILE] -out hestia-X.Y.Z.zip DIR
  hestia-sign verify -pub update.pub PACKAGE.zip
  hestia-sign id -pub update.pub`)
	os.Exit(2)
}

func keygen(dir string) error {
	priv, pub, id, err := release.GenerateKey()
	if err != nil {
		return err
	}
	kp, pp := filepath.Join(dir, "update.key"), filepath.Join(dir, "update.pub")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// Exclusive creation: an existing key (or one created concurrently)
	// is never overwritten; a half-written pair is removed.
	if err := writeExclusive(kp, []byte(priv), 0o600); err != nil {
		return err
	}
	if err := writeExclusive(pp, []byte(pub), 0o644); err != nil {
		os.Remove(kp)
		return err
	}
	fmt.Printf("key id %s\nprivate: %s (keep it secret, with an offline copy)\npublic:  %s (install as /etc/hestia/update.pub)\n", id, kp, pp)
	return nil
}

func writeExclusive(path string, data []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%s already exists (refusing to overwrite a key)", path)
		}
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}

func pack(keyPath, ver, notesPath, out, dir string) error {
	var priv ed25519.PrivateKey
	if keyPath != "" {
		b, err := os.ReadFile(keyPath)
		if err != nil {
			return err
		}
		if priv, err = release.ParsePrivate(string(b)); err != nil {
			return err
		}
	}
	notes := ""
	if notesPath != "" {
		b, err := os.ReadFile(notesPath)
		if err != nil {
			return err
		}
		notes = string(b)
	}
	m, err := release.Pack(dir, out, ver, version.Schema, notes, priv)
	if err != nil {
		return err
	}
	state := "UNSIGNED (installer only)"
	if priv != nil {
		state = "signed by " + release.KeyID(priv.Public().(ed25519.PublicKey))
	}
	fmt.Printf("%s: version %s, %d files, %s\n", out, m.Version, len(m.Files), state)
	return nil
}

func verify(pubPath, pkg string) error {
	keys, err := release.LoadTrusted(pubPath)
	if err != nil {
		return err
	}
	p, err := release.Open(pkg, keys, true)
	if err != nil {
		return err
	}
	defer p.Close()
	if !p.Signed {
		return errors.New("not signed")
	}
	fmt.Printf("OK: %s version %s signed by %s\n", filepath.Base(pkg), p.Manifest.Version, p.KeyID)
	return nil
}
