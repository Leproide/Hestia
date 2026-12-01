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

package ops

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Leproide/Hestia/server/internal/system"
	"github.com/Leproide/Hestia/server/internal/updater"
	"github.com/Leproide/Hestia/server/internal/version"
)

// After an update the status file still holds the last check, made with the
// previous version: the release now running must not be offered again.
func TestStatusNewerUsesRunningVersion(t *testing.T) {
	p := system.Paths{Root: t.TempDir()}
	o := &Ops{P: p}
	write := func(v string, newer bool) {
		st := updater.Status{State: "done", Available: &updater.Available{Version: v, Newer: newer}}
		b, _ := json.Marshal(st)
		if err := os.MkdirAll(filepath.Dir(p.StatusFile()), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p.StatusFile(), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	newer := func() bool { return o.Status()["status"].(updater.Status).Available.Newer }

	write(version.Version, true) // stale: checked before updating to it
	if newer() {
		t.Fatal("the running version is offered as an update")
	}
	write("999.0.0", false)
	if !newer() {
		t.Fatal("a newer release is not offered")
	}
}
