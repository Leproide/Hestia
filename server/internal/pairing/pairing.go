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

// Package pairing creates the one-time codes that let the Android app obtain
// a device credential, shared by the web API and the installer CLI.
package pairing

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/Leproide/Hestia/server/internal/store"
)

// LinkHours are the lifetimes allowed for invite links (the QR code shown
// on screen keeps the short TTL).
var LinkHours = map[int]bool{12: true, 24: true, 48: true, 72: true}

const (
	TTL         = 10 * time.Minute
	MaxPerUser  = 5
	MaxPending  = 500
	codeLetters = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // no 0/O, 1/I
)

var (
	enc         = base32.NewEncoding(codeLetters).WithPadding(base32.NoPadding)
	ErrTooMany  = errors.New("too_many_pairing_codes")
	ErrNoServer = errors.New("public_url_missing")
)

// New returns a code like "ABCDE-FGHJK-LMNPQ-RSTUV" (100 random bits).
func New() (code, digest string, err error) {
	b := make([]byte, 13)
	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}
	s := enc.EncodeToString(b)[:20]
	code = s[0:5] + "-" + s[5:10] + "-" + s[10:15] + "-" + s[15:20]
	return code, Digest(code), nil
}

// Normalize uppercases and strips separators; "" when malformed.
func Normalize(code string) string {
	c := strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(strings.TrimSpace(code)))
	if len(c) != 20 {
		return ""
	}
	for _, r := range c {
		if !strings.ContainsRune(codeLetters, r) {
			return ""
		}
	}
	return c
}

// Digest is the stored form of a code ("" when malformed).
func Digest(code string) string {
	c := Normalize(code)
	if c == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("hestia-pair:" + c))
	return hex.EncodeToString(sum[:])
}

// ErrUser: the user does not exist (any more) or is disabled.
var ErrUser = errors.New("user missing or inactive")

// Add stores a pending code for userID (call inside store.Update, which also
// re-checks the user: a deletion or a deactivation that happened since the
// request was checked wins). ttl is TTL for a QR code or LinkHours for an
// invite link; issuedBy is the administrator creating it for someone else
// ("" for your own).
func Add(d *store.Data, userID, digest string, now time.Time, ttl time.Duration, link bool, issuedBy string) error {
	if u := d.UserByID(userID); u == nil || !u.Active {
		return ErrUser
	}
	n, kept := 0, d.PairingCodes[:0]
	for _, p := range d.PairingCodes {
		if now.After(p.ExpiresAt) {
			continue
		}
		kept = append(kept, p)
		if p.UserID == userID {
			n++
		}
	}
	d.PairingCodes = kept
	if n >= MaxPerUser || len(kept) >= MaxPending {
		return ErrTooMany
	}
	d.PairingCodes = append(d.PairingCodes, &store.PairingCode{Digest: digest, UserID: userID, CreatedAt: now,
		ExpiresAt: now.Add(ttl), Link: link, IssuedBy: issuedBy})
	return nil
}

// ID is the public handle of a pending code (a prefix of its digest, which
// itself is a hash of the code): enough to list and cancel it.
func ID(digest string) string {
	if len(digest) < 16 {
		return digest
	}
	return digest[:16]
}

// Cancel removes a pending code of userID by ID; false if not found.
func Cancel(d *store.Data, userID, id string) bool {
	for i, p := range d.PairingCodes {
		if p.UserID == userID && ID(p.Digest) == id {
			d.PairingCodes = append(d.PairingCodes[:i:i], d.PairingCodes[i+1:]...)
			return true
		}
	}
	return false
}

// LinkURL is the invite page; the code travels in the fragment, which the
// browser never sends to the server (nor to logs or Referer headers).
func LinkURL(server, code string) string {
	return server + "/pair#v=1&c=" + url.QueryEscape(code)
}

// Take removes and returns a pending code (single use); ok is false when
// it is unknown or expired.
func Take(d *store.Data, digest string, now time.Time) (*store.PairingCode, bool) {
	for i, p := range d.PairingCodes {
		if p.Digest == digest {
			d.PairingCodes = append(d.PairingCodes[:i:i], d.PairingCodes[i+1:]...)
			return p, now.Before(p.ExpiresAt)
		}
	}
	return nil, false
}

// URI is the QR payload read by the app.
func URI(server, code string) string {
	q := url.Values{}
	q.Set("v", "1")
	q.Set("s", server)
	q.Set("c", code)
	return "hestia://pair?" + q.Encode()
}

// ValidServer checks a public https:// origin (no path, query or userinfo).
func ValidServer(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(raw), "/"))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", false
	}
	if len(raw) > 200 {
		return "", false
	}
	return "https://" + strings.ToLower(u.Host), true
}
