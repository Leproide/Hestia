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

// Without IPv6 in the kernel the site has no [::] listeners (nginx -t would
// fail); with it, both families are served.
func TestNginxSiteIPv6(t *testing.T) {
	p := Paths{Root: t.TempDir()}
	os.MkdirAll(filepath.Dir(p.Abs("/etc/ssl/h.pem")), 0o755)
	os.WriteFile(p.Abs("/etc/ssl/h.pem"), []byte("x"), 0o600)
	os.WriteFile(p.Abs("/etc/ssl/h.key"), []byte("x"), 0o600)
	c := Config{Domain: "hestia.example.org"}
	c.TLS.Cert, c.TLS.Key = "/etc/ssl/h.pem", "/etc/ssl/h.key"
	old := ipv6Available
	defer func() { ipv6Available = old }()
	for _, v6 := range []bool{false, true} {
		ipv6Available = func() bool { return v6 }
		_, site, err := RenderNginx(p, c)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(site, "[::]:80") && strings.Contains(site, "[::]:443"); got != v6 {
			t.Fatalf("ipv6=%v but site:\n%s", v6, site)
		}
		if !strings.Contains(site, "listen 80;") || !strings.Contains(site, "listen 443 ssl;") {
			t.Fatalf("IPv4 listeners missing:\n%s", site)
		}
	}
}

// An own certificate that cannot be read is an error, not an HTTP-only site.
func TestNginxCustomCertMissingIsError(t *testing.T) {
	p := Paths{Root: t.TempDir()}
	c := Config{Domain: "hestia.example.org"}
	c.TLS.Mode, c.TLS.Cert, c.TLS.Key = "custom", "/root/tls/fullchain.pem", "/root/tls/key.pem"
	if _, site, err := RenderNginx(p, c); err == nil {
		t.Fatalf("missing own certificate rendered a site:\n%s", site)
	}
	c.TLS.Mode = "letsencrypt" // first run: plain HTTP for the challenge
	if _, site, err := RenderNginx(p, c); err != nil || strings.Contains(site, "443") {
		t.Fatalf("letsencrypt first run: %v\n%s", err, site)
	}
}

// From the old update helper (ProtectHome=yes) an own certificate under
// /root is invisible: an existing site is left unchanged instead of
// failing the update or dropping HTTPS.
func TestApplyNginxKeepsSiteWhenCertHidden(t *testing.T) {
	p := Paths{Root: t.TempDir()}
	c := Config{Domain: "hestia.example.org"}
	c.TLS.Mode, c.TLS.Cert, c.TLS.Key = "custom", "/root/tls/fullchain.pem", "/root/tls/key.pem"
	c.Nginx.Site, c.Nginx.RateLimit = "/etc/nginx/sites-available/hestia.conf", "/etc/nginx/conf.d/hestia-ratelimit.conf"
	site := p.Abs(c.Nginx.Site)
	os.MkdirAll(filepath.Dir(site), 0o755)
	old := "# " + ManagedMarker + "\nserver { listen 443 ssl; }\n"
	os.WriteFile(site, []byte(old), 0o644)
	a := &Applier{P: p}
	if _, err := a.applyNginx(c); err != nil {
		t.Fatalf("apply failed: %v", err)
	}
	if b, _ := os.ReadFile(site); string(b) != old {
		t.Fatalf("site changed:\n%s", b)
	}
	os.Remove(site)
	if _, err := a.applyNginx(c); err == nil {
		t.Fatal("first configuration without a readable certificate accepted")
	}
}
