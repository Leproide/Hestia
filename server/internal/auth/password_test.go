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

package auth

import (
	"encoding/base64"
	"strings"
	"testing"
)

// The parser shared by the login and the import accepts the sizes the
// generator produces and refuses shorter salts or verifiers.
func TestValidHashSizes(t *testing.T) {
	h, err := HashPassword("a-test-password-1")
	if err != nil {
		t.Fatal(err)
	}
	if !ValidHash(h) || !VerifyPassword(h, "a-test-password-1") {
		t.Fatal("generated hash refused")
	}
	b := func(n int) string { return base64.RawStdEncoding.EncodeToString(make([]byte, n)) }
	for name, enc := range map[string]string{
		"one-byte key":  strings.Join([]string{prefix, "600000", b(16), b(1)}, "$"),
		"short key":     strings.Join([]string{prefix, "600000", b(16), b(31)}, "$"),
		"empty salt":    strings.Join([]string{prefix, "600000", "", b(32)}, "$"),
		"short salt":    strings.Join([]string{prefix, "600000", b(8), b(32)}, "$"),
		"few rounds":    strings.Join([]string{prefix, "1000", b(16), b(32)}, "$"),
		"other format":  "bcrypt$x$y$z",
		"missing parts": prefix + "$600000",
	} {
		if ValidHash(enc) || VerifyPassword(enc, "") {
			t.Errorf("%s accepted", name)
		}
	}
	if !ValidHash(strings.Join([]string{prefix, "600000", b(16), b(32)}, "$")) {
		t.Fatal("minimum sizes refused")
	}
}
