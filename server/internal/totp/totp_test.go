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

package totp

import (
	"testing"
	"time"
)

// RFC 6238 appendix B, SHA1 (8-digit values truncated to the last 6).
func TestRFCVectors(t *testing.T) {
	secret := []byte("12345678901234567890")
	for _, v := range []struct {
		unix int64
		want string
	}{{59, "287082"}, {1111111109, "081804"}, {1111111111, "050471"}, {1234567890, "005924"}, {2000000000, "279037"}} {
		if got := Code(secret, v.unix/Period); got != v.want {
			t.Fatalf("t=%d got %s want %s", v.unix, got, v.want)
		}
	}
}

func TestVerifyWindowAndReplay(t *testing.T) {
	s, _ := NewSecret()
	now := time.Unix(1_800_000_000, 0)
	code := Code(s, Step(now)-1)
	st, ok := Verify(s, code[:3]+" "+code[3:], now, 0)
	if !ok || st != Step(now)-1 {
		t.Fatal("previous step should be accepted")
	}
	if _, ok := Verify(s, code, now, st); ok {
		t.Fatal("replay accepted")
	}
	if _, ok := Verify(s, Code(s, Step(now)-2), now, 0); ok {
		t.Fatal("too old accepted")
	}
	if _, ok := Verify(s, "12345a", now, 0); ok {
		t.Fatal("garbage accepted")
	}
}
