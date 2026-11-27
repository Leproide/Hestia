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

package system

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type nopRunner struct{ calls []string }

func (n *nopRunner) Run(name string, args ...string) (string, error) {
	n.calls = append(n.calls, name+" "+strings.Join(args, " "))
	return "", nil
}

func managedSetup(t *testing.T) (Paths, Config) {
	p := Paths{Root: t.TempDir()}
	os.MkdirAll(p.LibDir(), 0o755)
	os.WriteFile(p.Binary(), []byte("bin"), 0o755)
	os.MkdirAll(p.Abs("/etc/nginx/sites-available"), 0o755)
	os.MkdirAll(p.Abs("/etc/nginx/sites-enabled"), 0o755)
	var c Config
	c.Domain = "lists.example.org"
	c.Nginx.Managed = true
	c.Nginx.Site, c.Nginx.Enabled, c.Nginx.RateLimit = DefaultNginxPaths(p, c.Domain)
	c.TLS.Mode = "custom"
	os.MkdirAll(p.EtcDir(), 0o750)
	if err := p.SaveConfig(c); err != nil {
		t.Fatal(err)
	}
	return p, c
}

// An existing site file that Hestia did not write is never replaced.
func TestNginxForeignSiteKept(t *testing.T) {
	p, c := managedSetup(t)
	foreign := "server { listen 80; server_name lists.example.org; } # someone else's\n"
	os.WriteFile(p.Abs(c.Nginx.Site), []byte(foreign), 0o644)
	a := &Applier{P: p, Run: &nopRunner{}, NoUser: true}
	if _, err := a.Apply(); err == nil || !strings.Contains(err.Error(), "not managed by Hestia") {
		t.Fatalf("foreign site: %v", err)
	}
	if b, _ := os.ReadFile(p.Abs(c.Nginx.Site)); string(b) != foreign {
		t.Fatal("foreign site modified")
	}
	// A foreign enabled-link is refused too.
	os.Remove(p.Abs(c.Nginx.Site))
	os.Symlink("/etc/nginx/sites-available/other", p.Abs(c.Nginx.Enabled))
	if _, err := a.Apply(); err == nil {
		t.Fatal("foreign link replaced")
	}
	// Fresh paths: written and marked.
	os.Remove(p.Abs(c.Nginx.Enabled))
	if _, err := a.Apply(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p.Abs(c.Nginx.Site)); !strings.Contains(string(b), ManagedMarker) {
		t.Fatal("site not written")
	}
}

// Shared directories keep their owner and mode.
func TestSharedDirsUntouched(t *testing.T) {
	p, _ := managedSetup(t)
	for _, d := range []string{filepath.Dir(p.BinLink()), p.UnitDir()} {
		os.MkdirAll(d, 0o775)
		os.Chmod(d, 0o775)
	}
	a := &Applier{P: p, Run: &nopRunner{}, NoUser: true}
	if _, err := a.Apply(); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{filepath.Dir(p.BinLink()), p.UnitDir()} {
		if st, _ := os.Stat(d); st.Mode().Perm() != 0o775 {
			t.Fatalf("%s mode changed to %v", d, st.Mode().Perm())
		}
	}
}

func TestServiceAccountChecks(t *testing.T) {
	if CheckServiceAccount(0, 0) == nil || CheckServiceAccount(1001, 1001) == nil {
		t.Fatal("root or human account accepted")
	}
}
