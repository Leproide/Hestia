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

// Package version is the single source of truth for the application
// version. Installer, updater, package builder and export archives all read
// it from here (the build may override it with -ldflags for dev builds).
package version

import (
	"strconv"
	"strings"
)

// Version of this build. Bump it for every release (MAJOR.MINOR.PATCH).
var Version = "2.0.13"

// Schema is the data file layout written by this build; bump it together
// with a new step in store/migrate.go.
const Schema = 2

// Parse splits "MAJOR.MINOR.PATCH" (an optional leading "v" is accepted).
func Parse(v string) (maj, min, pat int, ok bool) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return 0, 0, 0, false
	}
	var n [3]int
	for i, p := range parts {
		x, err := strconv.Atoi(p)
		if err != nil || x < 0 || x > 99999 || p == "" || (len(p) > 1 && p[0] == '0') {
			return 0, 0, 0, false
		}
		n[i] = x
	}
	return n[0], n[1], n[2], true
}

// Valid reports whether v is a release version.
func Valid(v string) bool {
	_, _, _, ok := Parse(v)
	return ok
}

// Compare returns -1, 0 or 1. Unparsable versions (e.g. "dev", the first
// Muninn build) sort before every release.
func Compare(a, b string) int {
	a1, a2, a3, okA := Parse(a)
	b1, b2, b3, okB := Parse(b)
	switch {
	case !okA && !okB:
		return 0
	case !okA:
		return -1
	case !okB:
		return 1
	}
	for _, d := range [][2]int{{a1, b1}, {a2, b2}, {a3, b3}} {
		if d[0] < d[1] {
			return -1
		}
		if d[0] > d[1] {
			return 1
		}
	}
	return 0
}

// Clean normalises a version string (drops a leading "v").
func Clean(v string) string { return strings.TrimPrefix(strings.TrimSpace(v), "v") }
