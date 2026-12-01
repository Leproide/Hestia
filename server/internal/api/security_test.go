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

package api

import (
	"bytes"
	"encoding/base32"
	"encoding/json"
	"github.com/Leproide/Hestia/server/internal/auth"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Leproide/Hestia/server/internal/ops"
	"github.com/Leproide/Hestia/server/internal/release"
	"github.com/Leproide/Hestia/server/internal/store"
	"github.com/Leproide/Hestia/server/internal/system"
	"github.com/Leproide/Hestia/server/internal/totp"
)

func secretFrom(t *testing.T, grouped string) []byte {
	b, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ReplaceAll(grouped, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func enrol(t *testing.T, c *tc, tok string) ([]byte, []any) {
	code, out, _, _ := c.do("POST", "/api/me/mfa/setup", tok, nil, nil)
	if code != 200 || !strings.HasPrefix(out["qr"].(string), "data:image/svg+xml;base64,") || !strings.HasPrefix(out["uri"].(string), "otpauth://totp/") {
		t.Fatalf("setup: %d %v", code, out)
	}
	sec := secretFrom(t, out["secret"].(string))
	if code, _, _, _ := c.do("POST", "/api/me/mfa/enable", tok, map[string]string{"code": "000000"}, nil); code != 400 {
		t.Fatalf("wrong code enabled MFA: %d", code)
	}
	code, out, _, _ = c.do("POST", "/api/me/mfa/enable", tok, map[string]string{"code": totp.Code(sec, totp.Step(time.Now()))}, nil)
	if code != 200 || len(out["recoveryCodes"].([]any)) != 10 {
		t.Fatalf("enable: %d %v", code, out)
	}
	return sec, out["recoveryCodes"].([]any)
}

func TestMFALoginRecoveryAndRequired(t *testing.T) {
	c, st := setup(t)
	admin, _ := c.login("admin", "admin-password-1")
	other, _ := c.login("admin", "admin-password-1")
	sec, rec := enrol(t, c, admin)
	// Enabling MFA signs out the other browsers.
	if code, _, _, _ := c.do("GET", "/api/me", other, nil, nil); code != 401 {
		t.Fatalf("other session kept: %d", code)
	}
	// Password alone now yields a ticket, not a session.
	code, out, _, hdr := c.do("POST", "/api/login", "", map[string]any{"username": "admin", "password": "admin-password-1", "web": true}, webHdr)
	if code != 200 || out["mfaRequired"] != true || cookieValue(hdr) != "" {
		t.Fatalf("login step 1: %d %v", code, out)
	}
	ticket := out["ticket"].(string)
	if code, _, _, _ := c.do("POST", "/api/login/mfa", "", map[string]string{"ticket": ticket, "code": "123456"}, webHdr); code != 401 {
		t.Fatalf("bad code: %d", code)
	}
	// The code used at enrolment cannot be replayed.
	now := time.Now()
	code, _, _, hdr = c.do("POST", "/api/login/mfa", "", map[string]string{"ticket": ticket, "code": totp.Code(sec, totp.Step(now))}, webHdr)
	if code == 200 {
		t.Fatal("replayed TOTP accepted")
	}
	// Recovery code works once.
	code, _, _, hdr = c.do("POST", "/api/login/mfa", "", map[string]string{"ticket": ticket, "code": rec[0].(string)}, webHdr)
	if code != 200 || cookieValue(hdr) == "" {
		t.Fatalf("recovery login: %d", code)
	}
	code, out, _, _ = c.do("POST", "/api/login", "", map[string]any{"username": "admin", "password": "admin-password-1", "web": true}, webHdr)
	if code, _, _, _ := c.do("POST", "/api/login/mfa", "", map[string]string{"ticket": out["ticket"].(string), "code": rec[0].(string)}, webHdr); code != 401 {
		t.Fatalf("recovery code reused: %d", code)
	}
	// A ticket dies after 5 attempts.
	code, out, _, _ = c.do("POST", "/api/login", "", map[string]any{"username": "admin", "password": "admin-password-1", "web": true}, webHdr)
	tk := out["ticket"].(string)
	for i := 0; i < 6; i++ {
		c.do("POST", "/api/login/mfa", "", map[string]string{"ticket": tk, "code": "000000"}, webHdr)
	}
	if code, _, _, _ := c.do("POST", "/api/login/mfa", "", map[string]string{"ticket": tk, "code": rec[1].(string)}, webHdr); code != 401 {
		t.Fatalf("ticket survived brute force: %d", code)
	}

	// Instance-wide requirement: users without MFA must enrol first.
	tok := "cookie:" + cookieValue(hdr)
	if code, _, _, _ := c.do("PUT", "/api/admin/settings", tok, map[string]any{"mfaRequired": true}, nil); code != 200 {
		t.Fatalf("require MFA: %d", code)
	}
	c.do("POST", "/api/admin/users", tok, map[string]any{"username": "sara", "password": "sara-password-1", "mustChangePassword": false}, nil)
	sara, me := c.login("sara", "sara-password-1")
	_ = me
	if code, obj, _, _ := c.do("GET", "/api/lists", sara, nil, nil); code != 403 || obj["error"] != "mfa_setup_required" {
		t.Fatalf("lists without MFA: %d %v", code, obj)
	}
	if code, obj, _, _ := c.do("GET", "/api/me", sara, nil, nil); code != 200 || obj["mfaSetupRequired"] != true {
		t.Fatalf("me: %d %v", code, obj)
	}
	enrol(t, c, sara)
	if code, _, _, _ := c.do("GET", "/api/lists", sara, nil, nil); code != 200 {
		t.Fatalf("lists after enrolment: %d", code)
	}
	// Disabling is refused while required.
	if code, obj, _, _ := c.do("POST", "/api/me/mfa/disable", sara, map[string]string{"password": "sara-password-1", "code": "x"}, nil); code != 409 || obj["error"] != "mfa_required" {
		t.Fatalf("disable while required: %d %v", code, obj)
	}
	// Secrets are sealed on disk.
	raw, _ := os.ReadFile(st.Path())
	if bytes.Contains(raw, []byte(totp.Encode(sec))) {
		t.Fatal("TOTP secret stored in clear")
	}
	// Admin reset clears the factor and signs the user out.
	var saraID string
	st.Read(func(d *store.Data) { saraID = d.UserByName("sara").ID })
	if code, _, _, _ := c.do("POST", "/api/admin/users/"+saraID+"/mfa/reset", tok, map[string]string{"password": "admin-password-1"}, nil); code != 403 {
		t.Fatalf("reset without second factor: %d", code)
	}
	if code, _, _, _ := c.do("POST", "/api/admin/users/"+saraID+"/mfa/reset", tok, map[string]string{"password": "admin-password-1", "code": rec[2].(string)}, nil); code != 204 {
		t.Fatalf("reset: %d", code)
	}
	if code, _, _, _ := c.do("GET", "/api/me", sara, nil, nil); code != 401 {
		t.Fatalf("session after reset: %d", code)
	}
}

func TestPairingDevicesAndSessions(t *testing.T) {
	c, st := setup(t)
	admin, _ := c.login("admin", "admin-password-1")
	// App password login is gone.
	if code, obj, _, _ := c.do("POST", "/api/login", "", map[string]string{"username": "admin", "password": "admin-password-1"}, nil); code != 400 || obj["error"] != "pairing_required" {
		t.Fatalf("app login: %d %v", code, obj)
	}
	if code, obj, _, _ := c.do("POST", "/api/me/pairing", admin, nil, nil); code != 409 || obj["error"] != "public_url_missing" {
		t.Fatalf("pairing without url: %d %v", code, obj)
	}
	if code, _, _, _ := c.do("PUT", "/api/admin/settings", admin, map[string]any{"publicUrl": "http://x.org"}, nil); code != 400 {
		t.Fatal("http public url accepted")
	}
	c.do("PUT", "/api/admin/settings", admin, map[string]any{"publicUrl": "https://Hestia.Example.org/"}, nil)
	code, p, _, _ := c.do("POST", "/api/me/pairing", admin, nil, nil)
	if code != 200 || p["server"] != "https://hestia.example.org" || !strings.HasPrefix(p["uri"].(string), "hestia://pair?") {
		t.Fatalf("pairing: %d %v", code, p)
	}
	pcode := p["code"].(string)
	code, dev, _, _ := c.do("POST", "/api/pair", "", map[string]string{"code": strings.ToLower(pcode), "name": "Pixel 9", "platform": "android"}, nil)
	if code != 200 || !strings.HasPrefix(dev["token"].(string), DeviceTokenPrefix) {
		t.Fatalf("pair: %d %v", code, dev)
	}
	devTok := dev["token"].(string)
	// Single use.
	if code, _, _, _ := c.do("POST", "/api/pair", "", map[string]string{"code": pcode}, nil); code != 401 {
		t.Fatalf("code reused: %d", code)
	}
	// The device works with the user's permissions, without password/MFA.
	if code, obj, _, _ := c.do("GET", "/api/me", devTok, nil, nil); code != 200 || obj["client"] != "device" {
		t.Fatalf("device me: %d %v", code, obj)
	}
	if code, _, _, _ := c.do("GET", "/api/admin/users", devTok, nil, nil); code != 200 {
		t.Fatalf("device admin: %d", code)
	}
	// ...but not web-only actions.
	if code, _, _, _ := c.do("POST", "/api/me/pairing", devTok, nil, nil); code != 403 {
		t.Fatalf("device created pairing: %d", code)
	}
	// Listing, rename, revoke.
	code, acc, _, _ := c.do("GET", "/api/me/access", admin, nil, nil)
	devs := acc["devices"].([]any)
	if code != 200 || len(devs) != 1 || len(acc["sessions"].([]any)) != 1 {
		t.Fatalf("access: %d %v", code, acc)
	}
	did := devs[0].(map[string]any)["id"].(string)
	if code, _, _, _ := c.do("PUT", "/api/me/devices/"+did, admin, map[string]string{"name": "Telefono"}, nil); code != 204 {
		t.Fatalf("rename: %d", code)
	}
	if code, _, _, _ := c.do("DELETE", "/api/me/devices/"+did, admin, nil, nil); code != 204 {
		t.Fatalf("revoke: %d", code)
	}
	if code, _, _, _ := c.do("GET", "/api/me", devTok, nil, nil); code != 401 {
		t.Fatalf("revoked device still works: %d", code)
	}

	// Disabling a user revokes their devices at once.
	code, sara, _, _ := c.do("POST", "/api/admin/users", admin, map[string]any{"username": "sara", "password": "sara-password-1", "mustChangePassword": false}, nil)
	saraWeb, _ := c.login("sara", "sara-password-1")
	_, p, _, _ = c.do("POST", "/api/me/pairing", saraWeb, nil, nil)
	_, dev, _, _ = c.do("POST", "/api/pair", "", map[string]string{"code": p["code"].(string)}, nil)
	saraDev := dev["token"].(string)
	if code, _, _, _ := c.do("GET", "/api/lists", saraDev, nil, nil); code != 200 {
		t.Fatalf("sara device: %d", code)
	}
	c.do("PUT", "/api/admin/users/"+sara["id"].(string), admin, map[string]any{"active": false}, nil)
	if code, _, _, _ := c.do("GET", "/api/lists", saraDev, nil, nil); code != 401 {
		t.Fatalf("disabled user's device: %d", code)
	}
	st.Read(func(d *store.Data) {
		if len(d.Devices) != 0 {
			t.Fatalf("devices left: %d", len(d.Devices))
		}
	})

	// Sessions: revoke another browser.
	second, _ := c.login("admin", "admin-password-1")
	_, acc, _, _ = c.do("GET", "/api/me/access", admin, nil, nil)
	for _, s := range acc["sessions"].([]any) {
		m := s.(map[string]any)
		if m["current"] != true {
			if code, _, _, _ := c.do("DELETE", "/api/me/sessions/"+m["id"].(string), admin, nil, nil); code != 204 {
				t.Fatalf("revoke session: %d", code)
			}
		}
	}
	if code, _, _, _ := c.do("GET", "/api/me", second, nil, nil); code != 401 {
		t.Fatalf("revoked session alive: %d", code)
	}

	// Brute force on /api/pair is limited per IP.
	limited := false
	for i := 0; i < 15; i++ {
		code, _, _, _ := c.do("POST", "/api/pair", "", map[string]string{"code": "AAAAA-BBBBB-CCCCC-DDDDD"}, nil)
		if code == 429 {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("pairing not rate limited")
	}
}

func TestHTTPSRequired(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	st, _ := store.Open(path)
	defer st.Close()
	h := New(st, Config{RequireHTTPS: true, TrustProxy: true})
	for _, proto := range []string{"", "http"} {
		req, _ := http.NewRequest("POST", "/api/pair", strings.NewReader(`{"code":"x"}`))
		req.Header.Set("X-Forwarded-Proto", proto)
		req.Header.Set("Content-Type", "application/json")
		rec := newRecorder()
		h.ServeHTTP(rec, req)
		if rec.code != 400 || !strings.Contains(rec.body.String(), "https_required") {
			t.Fatalf("proto %q: %d %s", proto, rec.code, rec.body.String())
		}
	}
}

type recorder struct {
	h    http.Header
	code int
	body bytes.Buffer
}

func newRecorder() *recorder                    { return &recorder{h: http.Header{}, code: 200} }
func (r *recorder) Header() http.Header         { return r.h }
func (r *recorder) WriteHeader(c int)           { r.code = c }
func (r *recorder) Write(b []byte) (int, error) { return r.body.Write(b) }

// TestBackupAndUpdateEndpoints exercises export/import staging and package
// upload through the API (the root helper is tested in package updater).
func TestBackupAndUpdateEndpoints(t *testing.T) {
	root := t.TempDir()
	p := system.Paths{Root: root}
	os.MkdirAll(p.DataDir(), 0o700)
	os.MkdirAll(p.UnitDir(), 0o755)
	os.WriteFile(p.Unit("hestia-updater.path"), []byte("x"), 0o644)
	st, err := store.Open(p.DataFile())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	c, _ := setup(t)
	c.srv.Config.Handler = New(st, Config{Ops: &ops.Ops{P: p, St: st}})
	// fresh admin in this store
	cliAdmin(t, st)
	admin, _ := c.login("admin", "admin-password-1")

	// Export needs re-authentication and a long archive password.
	if code, _, _, _ := c.do("POST", "/api/admin/backup/export", admin, map[string]string{"password": "admin-password-1", "archivePassword": "short"}, nil); code != 400 {
		t.Fatalf("short archive password: %d", code)
	}
	if code, _, _, _ := c.do("POST", "/api/admin/backup/export", admin, map[string]string{"password": "wrong-password-1", "archivePassword": "a long archive password"}, nil); code != 403 {
		t.Fatalf("export without password: %d", code)
	}
	code, body, hdr := c.raw("POST", "/api/admin/backup/export", admin, "application/json", []byte(`{"password":"admin-password-1","archivePassword":"a long archive password"}`), nil)
	if code != 200 || !strings.Contains(hdr.Get("Content-Disposition"), ".hbk") || !bytes.HasPrefix(body, []byte("HESTIA-BACKUP\n")) {
		t.Fatalf("export: %d %q", code, hdr)
	}

	importReq := func(archivePw string, data []byte) (int, map[string]any) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		mw.WriteField("password", "admin-password-1")
		mw.WriteField("archivePassword", archivePw)
		fw, _ := mw.CreateFormFile("file", "x.hbk")
		fw.Write(data)
		mw.Close()
		code, out, _ := c.raw("POST", "/api/admin/backup/import", admin, mw.FormDataContentType(), buf.Bytes(), nil)
		var m map[string]any
		_ = jsonUnmarshal(out, &m)
		return code, m
	}
	if code, m := importReq("not the password!", body); code != 400 || m["error"] != "archive_password" {
		t.Fatalf("wrong archive password: %d %v", code, m)
	}
	if code, m := importReq("a long archive password", body[:len(body)-50]); code != 400 || m["error"] != "archive_damaged" {
		t.Fatalf("truncated archive: %d %v", code, m)
	}
	if code, m := importReq("a long archive password", body); code != 202 {
		t.Fatalf("import: %d %v", code, m)
	}
	if _, err := os.Stat(filepath.Join(p.SpoolDir(), "import", "data.json")); err != nil {
		t.Fatal("import not staged")
	}
	if _, err := os.Stat(filepath.Join(p.SpoolDir(), "request.json")); err != nil {
		t.Fatal("request not filed")
	}
	// A second request while one is pending is refused.
	if code, obj, _, _ := c.do("POST", "/api/admin/update/check", admin, nil, nil); code != 409 || obj["error"] != "busy" {
		t.Fatalf("busy: %d %v", code, obj)
	}
	os.Remove(filepath.Join(p.SpoolDir(), "request.json"))

	// Package upload: no trusted key -> refused; foreign key -> refused.
	pkgDir := t.TempDir()
	os.MkdirAll(filepath.Join(pkgDir, "bin"), 0o755)
	os.WriteFile(filepath.Join(pkgDir, "bin", "hestia-server-linux-amd64"), []byte("bin"), 0o755)
	privT, pubT, _, _ := release.GenerateKey()
	priv, _ := release.ParsePrivate(privT)
	pkg := filepath.Join(t.TempDir(), "hestia-9.0.0.zip")
	release.Pack(pkgDir, pkg, "9.0.0", 2, "", priv)
	zip, _ := os.ReadFile(pkg)
	if code, obj, _ := c.raw("POST", "/api/admin/update/upload", admin, "application/zip", zip, nil); code != 409 || !strings.Contains(string(obj), "no_update_key") {
		t.Fatalf("upload without key: %d %s", code, obj)
	}
	_, otherPub, _, _ := release.GenerateKey()
	os.MkdirAll(p.EtcDir(), 0o755)
	os.WriteFile(p.UpdatePub(), []byte(otherPub), 0o644)
	if code, obj, _ := c.raw("POST", "/api/admin/update/upload", admin, "application/zip", zip, nil); code != 400 || !strings.Contains(string(obj), "bad_signature") {
		t.Fatalf("foreign signature: %d %s", code, obj)
	}
	os.WriteFile(p.UpdatePub(), []byte(pubT), 0o644)
	code, obj, _ := c.raw("POST", "/api/admin/update/upload", admin, "application/zip", zip, nil)
	if code != 200 || !strings.Contains(string(obj), `"version":"9.0.0"`) {
		t.Fatalf("upload: %d %s", code, obj)
	}
	var up struct{ SHA256 string }
	_ = json.Unmarshal(obj, &up)
	if len(up.SHA256) != 64 {
		t.Fatalf("no hash in upload answer: %s", obj)
	}
	// Confirming another file than the one uploaded is refused.
	if code, o, _, _ := c.do("POST", "/api/admin/update/install", admin, map[string]string{"source": "upload", "sha256": strings.Repeat("0", 64), "password": "admin-password-1"}, nil); code != 409 || o["error"] != "upload_changed" {
		t.Fatalf("wrong hash: %d %v", code, o)
	}
	if code, _, _, _ := c.do("POST", "/api/admin/update/install", admin, map[string]string{"source": "upload", "password": "nope-nope-nope"}, nil); code != 403 {
		t.Fatalf("install without password: %d", code)
	}
	// A remote install must name the version the admin saw.
	if code, o, _, _ := c.do("POST", "/api/admin/update/install", admin, map[string]string{"source": "remote", "password": "admin-password-1"}, nil); code != 400 || o["error"] != "invalid_version" {
		t.Fatalf("remote install without version: %d %v", code, o)
	}
	if code, _, _, _ := c.do("POST", "/api/admin/update/install", admin, map[string]string{"source": "upload", "sha256": up.SHA256, "password": "admin-password-1"}, nil); code != 202 {
		t.Fatalf("install: %d", code)
	}
	code, sys, _, _ := c.do("GET", "/api/admin/system", admin, nil, nil)
	if code != 200 || sys["pending"] != true || sys["helper"] != true {
		t.Fatalf("system: %d %v", code, sys)
	}
}

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

func cliAdmin(t *testing.T, st *store.Store) {
	hash, _ := auth.HashPassword("admin-password-1")
	_ = st.Update(func(d *store.Data) error {
		d.Users = append(d.Users, &store.User{ID: auth.NewID(), Username: "admin", DisplayName: "Admin",
			PassHash: hash, IsAdmin: true, Active: true, CanCreate: true, CanShare: true, CreatedAt: time.Now()})
		return nil
	})
}

// startSession re-checks the verified password hash and the second factor
// inside the transaction (login racing a reset or an MFA activation).
func TestStartSessionRechecks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	st, _ := store.Open(path)
	defer st.Close()
	cliAdmin(t, st)
	s := New(st, Config{})
	var u store.User
	st.Read(func(d *store.Data) { u = *d.Users[0] })
	try := func(hash string, mfaOK bool) int {
		rec := newRecorder()
		req, _ := http.NewRequest("POST", "/api/login", nil)
		s.startSession(rec, req, u.ID, hash, mfaOK)
		return rec.code
	}
	if c := try("stale-hash", false); c != 401 {
		t.Fatalf("stale hash: %d", c)
	}
	if c := try(u.PassHash, false); c != 200 {
		t.Fatalf("valid: %d", c)
	}
	st.Update(func(d *store.Data) error {
		d.Users[0].MFA = &store.MFA{Enabled: true, SecretEnc: "v1:x"}
		return nil
	})
	if c := try(u.PassHash, false); c != 401 {
		t.Fatalf("MFA turned on meanwhile: %d", c)
	}
	if c := try(u.PassHash, true); c != 200 {
		t.Fatalf("after MFA: %d", c)
	}
}

// Deadlines can be extended through the logging wrapper.
func TestLongRequestDeadlines(t *testing.T) {
	var got error
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = longRequest(&statusRecorder{ResponseWriter: w, status: 200})
	}))
	defer srv.Close()
	res, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if got != nil {
		t.Fatalf("deadline not extended: %v", got)
	}
}

// Producers are serialised: a second request while one is being staged is
// refused instead of overwriting the staging area or request.json.
func TestOpsProducersSerialised(t *testing.T) {
	root := t.TempDir()
	p := system.Paths{Root: root}
	os.MkdirAll(p.UnitDir(), 0o755)
	os.WriteFile(p.Unit("hestia-updater.path"), []byte("x"), 0o644)
	o := &ops.Ops{P: p}
	release := o.HoldForTest()
	if _, err := o.Request("check", "a"); err != ops.ErrBusy {
		t.Fatalf("concurrent request: %v", err)
	}
	release()
	if _, err := o.Request("check", "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := o.Request("check", "b"); err != ops.ErrBusy {
		t.Fatalf("pending request overwritten: %v", err)
	}
}

// An administrator pairing an app for another user confirms with password
// (and second factor); the issuer is recorded on the code and the device;
// a password or second-factor reset invalidates pending codes and links.
func TestDelegatedPairing(t *testing.T) {
	c, _ := setup(t)
	admin, _ := c.login("admin", "admin-password-1")
	c.do("PUT", "/api/admin/settings", admin, map[string]any{"publicUrl": "https://hestia.example.org"}, nil)
	code, u, _, _ := c.do("POST", "/api/admin/users", admin, map[string]any{"username": "sara", "password": "sara-password-1"}, nil)
	if code != 201 {
		t.Fatalf("create user: %d %v", code, u)
	}
	sara := u["id"].(string)
	base := "/api/admin/users/" + sara

	if code, obj, _, _ := c.do("POST", base+"/pairing", admin, map[string]any{"hours": 24}, nil); code != 403 || obj["error"] != "wrong_password" {
		t.Fatalf("delegated pairing without reauth: %d %v", code, obj)
	}
	if code, _, _, _ := c.do("POST", base+"/pairing", admin, map[string]any{"hours": 24, "password": "wrong"}, nil); code != 403 {
		t.Fatalf("delegated pairing with a wrong password: %d", code)
	}
	code, p, _, _ := c.do("POST", base+"/pairing", admin, map[string]any{"hours": 24, "password": "admin-password-1"}, nil)
	if code != 200 || p["link"] == nil {
		t.Fatalf("delegated pairing: %d %v", code, p)
	}
	_, acc, _, _ := c.do("GET", base+"/access", admin, nil, nil)
	inv := acc["invites"].([]any)
	if len(inv) != 1 || inv[0].(map[string]any)["issuedBy"] != "admin" {
		t.Fatalf("issuer not shown on the invite: %v", inv)
	}
	if code, _, _, _ := c.do("POST", "/api/pair", "", map[string]string{"code": p["code"].(string), "name": "Phone", "platform": "android"}, nil); code != 200 {
		t.Fatalf("redeem: %d", code)
	}
	_, acc, _, _ = c.do("GET", base+"/access", admin, nil, nil)
	devs := acc["devices"].([]any)
	if len(devs) != 1 || devs[0].(map[string]any)["pairedBy"] != "admin" {
		t.Fatalf("issuer not recorded on the device: %v", devs)
	}

	// Password reset: the pending link stops working, the device stays.
	_, p, _, _ = c.do("POST", base+"/pairing", admin, map[string]any{"hours": 72, "password": "admin-password-1"}, nil)
	if code, obj, _, _ := c.do("PUT", base, admin, map[string]any{"password": "sara-password-2"}, nil); code != 200 {
		t.Fatalf("password reset: %d %v", code, obj)
	}
	if code, _, _, _ := c.do("POST", "/api/pair", "", map[string]string{"code": p["code"].(string)}, nil); code != 401 {
		t.Fatalf("link issued before a password reset still works: %d", code)
	}
	_, acc, _, _ = c.do("GET", base+"/access", admin, nil, nil)
	if len(acc["devices"].([]any)) != 1 || len(acc["invites"].([]any)) != 0 {
		t.Fatalf("after password reset: %v", acc)
	}

	// Second-factor reset: same.
	_, p, _, _ = c.do("POST", base+"/pairing", admin, map[string]any{"password": "admin-password-1"}, nil)
	if code, _, _, _ := c.do("POST", base+"/mfa/reset", admin, map[string]string{"password": "admin-password-1"}, nil); code != 204 {
		t.Fatalf("mfa reset: %d", code)
	}
	if code, _, _, _ := c.do("POST", "/api/pair", "", map[string]string{"code": p["code"].(string)}, nil); code != 401 {
		t.Fatalf("code issued before a second-factor reset still works: %d", code)
	}

	// A disabled user gets no code.
	c.do("PUT", base, admin, map[string]any{"active": false}, nil)
	if code, _, _, _ := c.do("POST", base+"/pairing", admin, map[string]any{"password": "admin-password-1"}, nil); code != 409 {
		t.Fatalf("pairing for a disabled user: %d", code)
	}
}
