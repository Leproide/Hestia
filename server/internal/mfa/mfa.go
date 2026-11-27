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

// Package mfa holds the TOTP enrolment and verification rules shared by the
// web API and the installer CLI (one implementation, one set of limits).
package mfa

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/Leproide/Hestia/server/internal/secret"
	"github.com/Leproide/Hestia/server/internal/store"
	"github.com/Leproide/Hestia/server/internal/totp"
)

const (
	Issuer        = "Hestia"
	RecoveryCount = 10
	// PendingTTL bounds how long an unconfirmed enrolment stays valid.
	PendingTTL = 15 * time.Minute
)

var (
	ErrNoPending   = errors.New("no_mfa_setup")
	ErrBadCode     = errors.New("invalid_code")
	ErrAlreadyOn   = errors.New("mfa_already_enabled")
	recoveryAlphab = base32.NewEncoding("abcdefghijkmnpqrstuvwxyz23456789").WithPadding(base32.NoPadding)
)

// Enrolment is what the user needs to add the account to an app.
type Enrolment struct {
	Secret []byte
	URI    string
}

// Begin creates a pending secret for u (replacing an older pending one).
// The caller persists the user afterwards.
func Begin(k secret.Key, u *store.User, now time.Time) (Enrolment, error) {
	if u.MFAOn() {
		return Enrolment{}, ErrAlreadyOn
	}
	sec, err := totp.NewSecret()
	if err != nil {
		return Enrolment{}, err
	}
	sealed, err := k.Seal(sec, "totp:"+u.ID)
	if err != nil {
		return Enrolment{}, err
	}
	if u.MFA == nil {
		u.MFA = &store.MFA{}
	}
	u.MFA.PendingEnc, u.MFA.PendingAt = sealed, now
	return Enrolment{Secret: sec, URI: totp.URI(Issuer, u.Username, sec)}, nil
}

// Confirm activates the pending secret when code matches and returns fresh
// recovery codes (shown once; only digests are stored).
func Confirm(k secret.Key, u *store.User, code string, now time.Time) ([]string, error) {
	if u.MFA == nil || u.MFA.PendingEnc == "" || now.Sub(u.MFA.PendingAt) > PendingTTL {
		return nil, ErrNoPending
	}
	sec, err := k.Open(u.MFA.PendingEnc, "totp:"+u.ID)
	if err != nil {
		return nil, err
	}
	step, ok := totp.Verify(sec, code, now, 0)
	if !ok {
		return nil, ErrBadCode
	}
	codes, digests, err := newRecovery()
	if err != nil {
		return nil, err
	}
	u.MFA = &store.MFA{Enabled: true, SecretEnc: u.MFA.PendingEnc, EnabledAt: now, LastStep: step, Recovery: digests}
	return codes, nil
}

// Check verifies a TOTP code or a recovery code for an enrolled user and
// updates replay / single-use state. The caller persists u on success.
func Check(k secret.Key, u *store.User, code string, now time.Time) bool {
	if !u.MFAOn() {
		return false
	}
	code = strings.TrimSpace(code)
	if n := totp.Normalize(code); len(n) == totp.Digits {
		sec, err := k.Open(u.MFA.SecretEnc, "totp:"+u.ID)
		if err != nil {
			return false
		}
		step, ok := totp.Verify(sec, n, now, u.MFA.LastStep)
		if ok {
			u.MFA.LastStep = step
		}
		return ok
	}
	d := recoveryDigest(code)
	if d == "" {
		return false
	}
	for i, x := range u.MFA.Recovery {
		if subtle.ConstantTimeCompare([]byte(x), []byte(d)) == 1 {
			u.MFA.Recovery = append(u.MFA.Recovery[:i:i], u.MFA.Recovery[i+1:]...)
			return true
		}
	}
	return false
}

// RegenerateRecovery replaces the recovery codes.
func RegenerateRecovery(u *store.User) ([]string, error) {
	if !u.MFAOn() {
		return nil, ErrNoPending
	}
	codes, digests, err := newRecovery()
	if err == nil {
		u.MFA.Recovery = digests
	}
	return codes, err
}

func newRecovery() (codes, digests []string, err error) {
	for i := 0; i < RecoveryCount; i++ {
		b := make([]byte, 7) // 56 bits -> 12 chars, 10 kept (50 bits)
		if _, err = rand.Read(b); err != nil {
			return nil, nil, err
		}
		s := recoveryAlphab.EncodeToString(b)[:10]
		c := s[:5] + "-" + s[5:]
		codes = append(codes, c)
		digests = append(digests, recoveryDigest(c))
	}
	return codes, digests, nil
}

func recoveryDigest(code string) string {
	c := strings.ToLower(strings.NewReplacer("-", "", " ", "").Replace(code))
	if len(c) != 10 {
		return ""
	}
	sum := sha256.Sum256([]byte("hestia-recovery:" + c))
	return hex.EncodeToString(sum[:])
}
