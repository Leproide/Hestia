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

// Package auth contains password hashing and session token helpers.
//
// Passwords are hashed with PBKDF2-HMAC-SHA256 from the Go standard library
// (crypto/pbkdf2, Go 1.24+) so the server has no third-party dependencies.
// The iteration count follows the OWASP Password Storage Cheat Sheet
// recommendation for PBKDF2-HMAC-SHA256 (600,000).
package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	// Iterations is the PBKDF2 work factor for newly created hashes.
	Iterations = 600_000
	saltLen    = 16
	keyLen     = 32
	prefix     = "pbkdf2-sha256"

	// MinPasswordLen and MaxPasswordLen bound accepted passwords (in runes / bytes).
	MinPasswordLen = 10
	MaxPasswordLen = 256
)

var (
	ErrPasswordTooShort = errors.New("password_too_short")
	ErrPasswordTooLong  = errors.New("password_too_long")
)

// dummyHash is verified against when a username does not exist, so that
// "unknown user" and "wrong password" take roughly the same time.
var dummyHash string

func init() {
	h, err := HashPassword("dummy-password-for-timing")
	if err != nil {
		panic(err)
	}
	dummyHash = h
}

// ValidatePassword enforces the password policy.
func ValidatePassword(pw string) error {
	if len(pw) > MaxPasswordLen {
		return ErrPasswordTooLong
	}
	if utf8.RuneCountInString(pw) < MinPasswordLen {
		return ErrPasswordTooShort
	}
	return nil
}

// HashPassword returns an encoded hash "pbkdf2-sha256$iter$salt$key".
func HashPassword(pw string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, pw, salt, Iterations, keyLen)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s$%d$%s$%s", prefix, Iterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

// parseHash decodes an encoded hash; ok is false for any format the login
// would refuse. Shared by VerifyPassword and ValidHash.
func parseHash(encoded string) (iter int, salt, want []byte, ok bool) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != prefix {
		return 0, nil, nil, false
	}
	iter, err := strconv.Atoi(parts[1])
	// Upper bound protects against a tampered data file causing huge CPU use.
	if err != nil || iter < 10_000 || iter > 10_000_000 {
		return 0, nil, nil, false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[2])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[3])
	// Sizes the generator has always used (salt 16, key 32): a shorter
	// verifier in a tampered or inconsistent file would weaken the check.
	if err1 != nil || err2 != nil || len(salt) < saltLen || len(salt) > 64 || len(want) < keyLen || len(want) > 64 {
		return 0, nil, nil, false
	}
	return iter, salt, want, true
}

// ValidHash reports whether encoded is a hash the login can verify (format
// only: no password is needed).
func ValidHash(encoded string) bool {
	_, _, _, ok := parseHash(encoded)
	return ok
}

// VerifyPassword checks pw against an encoded hash in constant time.
func VerifyPassword(encoded, pw string) bool {
	iter, salt, want, ok := parseHash(encoded)
	if !ok {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, pw, salt, iter, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}

// BurnTime runs a verification against a dummy hash (timing equalisation).
func BurnTime(pw string) {
	_ = VerifyPassword(dummyHash, pw)
}

// NewToken returns a random session token (sent to the client) and its
// SHA-256 hex digest (the only form stored on disk).
func NewToken() (token, digest string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, TokenDigest(token), nil
}

// TokenDigest hashes a client token for lookup.
func TokenDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// NewID returns a random 16-byte hex identifier.
func NewID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand failing is unrecoverable for a security-sensitive server.
		panic(err)
	}
	return hex.EncodeToString(b)
}

// GeneratePassword returns a random password suitable for a first login.
func GeneratePassword() (string, error) {
	const alphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	out := make([]byte, len(b))
	for i, v := range b {
		// 256 % 57 bias is negligible for a temporary password.
		out[i] = alphabet[int(v)%len(alphabet)]
	}
	return string(out), nil
}
