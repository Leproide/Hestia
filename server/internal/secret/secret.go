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

// Package secret holds the instance master key (32 random bytes in
// "<data dir>/master.key", mode 0600) and seals small secrets such as TOTP
// seeds with AES-256-GCM. The key travels inside encrypted exports, so a
// restored or migrated instance can still read them.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
)

const KeyLen = 32

// Key is the master key.
type Key []byte

// LoadOrCreate reads the key, creating it (O_EXCL, 0600) when missing.
// created reports whether a new key was generated.
func LoadOrCreate(path string) (k Key, created bool, err error) {
	k, err = Load(path)
	if err == nil {
		return k, false, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, false, err
	}
	b := make([]byte, KeyLen)
	if _, err := rand.Read(b); err != nil {
		return nil, false, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, false, err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		os.Remove(path)
		return nil, false, err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(path)
		return nil, false, err
	}
	return b, true, f.Close()
}

// Load reads an existing key.
func Load(path string) (Key, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(b) != KeyLen {
		return nil, fmt.Errorf("master key %s: wrong length %d", path, len(b))
	}
	return b, nil
}

// Seal encrypts plaintext; aad binds the ciphertext to its owner (user id).
func (k Key) Seal(plaintext []byte, aad string) (string, error) {
	g, err := k.gcm()
	if err != nil {
		return "", err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return "v1:" + base64.RawStdEncoding.EncodeToString(g.Seal(nonce, nonce, plaintext, []byte(aad))), nil
}

// Open decrypts a value produced by Seal.
func (k Key) Open(sealed, aad string) ([]byte, error) {
	if len(sealed) < 4 || sealed[:3] != "v1:" {
		return nil, errors.New("unknown sealed format")
	}
	raw, err := base64.RawStdEncoding.DecodeString(sealed[3:])
	if err != nil {
		return nil, err
	}
	g, err := k.gcm()
	if err != nil {
		return nil, err
	}
	if len(raw) < g.NonceSize()+g.Overhead() {
		return nil, errors.New("sealed value too short")
	}
	return g.Open(nil, raw[:g.NonceSize()], raw[g.NonceSize():], []byte(aad))
}

func (k Key) gcm() (cipher.AEAD, error) {
	if len(k) != KeyLen {
		return nil, errors.New("master key not loaded")
	}
	b, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}
