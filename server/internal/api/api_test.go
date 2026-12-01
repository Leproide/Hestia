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
	"encoding/json"
	"errors"
	"github.com/Leproide/Hestia/server/internal/version"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Leproide/Hestia/server/internal/auth"
	"github.com/Leproide/Hestia/server/internal/store"
)

type tc struct {
	t   *testing.T
	srv *httptest.Server
}

func setup(t *testing.T) (*tc, *store.Store) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.json")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	hash, _ := auth.HashPassword("admin-password-1")
	_ = st.Update(func(d *store.Data) error {
		d.Users = append(d.Users, &store.User{ID: auth.NewID(), Username: "admin", DisplayName: "Admin",
			PassHash: hash, IsAdmin: true, Active: true, CanCreate: true, CanShare: true, CreatedAt: time.Now()})
		return nil
	})
	h := New(st, Config{})
	srv := httptest.NewServer(h)
	t.Cleanup(func() { srv.Close(); st.Close() })
	return &tc{t: t, srv: srv}, st
}

func (c *tc) do(method, path, token string, body any, hdr map[string]string) (int, map[string]any, []any, http.Header) {
	c.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req, _ := http.NewRequest(method, c.srv.URL+path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if v, ok := strings.CutPrefix(token, "cookie:"); ok {
		req.Header.Set("Cookie", SessionCookie+"="+v)
		req.Header.Set("X-Hestia", "1")
	} else if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var raw json.RawMessage
	_ = json.NewDecoder(res.Body).Decode(&raw)
	var obj map[string]any
	var arr []any
	_ = json.Unmarshal(raw, &obj)
	_ = json.Unmarshal(raw, &arr)
	return res.StatusCode, obj, arr, res.Header
}

var webHdr = map[string]string{"X-Hestia": "1"}

// login signs in like the web UI and returns "cookie:<token>"; do() sends
// such tokens as the session cookie (with the CSRF header).
func (c *tc) login(user, pw string) (string, map[string]any) {
	code, obj, _, hdr := c.do("POST", "/api/login", "", map[string]any{"username": user, "password": pw, "web": true}, webHdr)
	if code != 200 {
		c.t.Fatalf("login %s: %d %v", user, code, obj)
	}
	return "cookie:" + cookieValue(hdr), obj["user"].(map[string]any)
}

func cookieValue(h http.Header) string {
	for _, sc := range h.Values("Set-Cookie") {
		if v, ok := strings.CutPrefix(sc, SessionCookie+"="); ok {
			return strings.SplitN(v, ";", 2)[0]
		}
	}
	return ""
}

func TestFlow(t *testing.T) {
	c, _ := setup(t)
	admin, _ := c.login("admin", "admin-password-1")

	// Wrong password and unknown user give the same answer.
	if code, obj, _, _ := c.do("POST", "/api/login", "", map[string]any{"username": "admin", "password": "nope-nope-nope", "web": true}, webHdr); code != 401 || obj["error"] != "invalid_credentials" {
		t.Fatalf("bad login: %d %v", code, obj)
	}
	if code, _, _, _ := c.do("POST", "/api/login", "", map[string]any{"username": "ghost", "password": "nope-nope-nope", "web": true}, webHdr); code != 401 {
		t.Fatalf("ghost login: %d", code)
	}

	// Unknown JSON fields are rejected.
	if code, _, _, _ := c.do("POST", "/api/login", "", map[string]any{"username": "a", "password": "b", "x": 1}, nil); code != 400 {
		t.Fatalf("unknown field accepted: %d", code)
	}

	// Admin creates two users.
	code, sara, _, _ := c.do("POST", "/api/admin/users", admin, map[string]any{"username": "Sara", "displayName": "Sara", "password": "sara-password-1"}, nil)
	if code != 201 || sara["username"] != "sara" || sara["mustChangePassword"] != true {
		t.Fatalf("create sara: %d %v", code, sara)
	}
	code, gio, _, _ := c.do("POST", "/api/admin/users", admin, map[string]any{"username": "giorgio", "password": "giorgio-password-1", "mustChangePassword": false, "canShare": false}, nil)
	if code != 201 {
		t.Fatalf("create giorgio: %d %v", code, gio)
	}
	if code, _, _, _ := c.do("POST", "/api/admin/users", admin, map[string]any{"username": "sara", "password": "another-pass-1"}, nil); code != 409 {
		t.Fatalf("duplicate username: %d", code)
	}
	if code, _, _, _ := c.do("POST", "/api/admin/users", admin, map[string]any{"username": "short", "password": "short"}, nil); code != 400 {
		t.Fatalf("short password accepted: %d", code)
	}

	// Sara must change password before using the API.
	saraTok, _ := c.login("sara", "sara-password-1")
	if code, obj, _, _ := c.do("GET", "/api/lists", saraTok, nil, nil); code != 403 || obj["error"] != "password_change_required" {
		t.Fatalf("pending sara: %d %v", code, obj)
	}
	if code, _, _, _ := c.do("POST", "/api/me/password", saraTok, map[string]string{"current": "sara-password-1", "new": "sara-new-password"}, nil); code != 204 {
		t.Fatalf("change pw: %d", code)
	}

	// Non-admins cannot reach admin endpoints.
	gioTok, _ := c.login("giorgio", "giorgio-password-1")
	if code, _, _, _ := c.do("GET", "/api/admin/users", gioTok, nil, nil); code != 403 {
		t.Fatalf("giorgio admin: %d", code)
	}
	// Giorgio has no share permission: no directory, no sharing.
	if code, _, _, _ := c.do("GET", "/api/users", gioTok, nil, nil); code != 403 {
		t.Fatalf("giorgio directory: %d", code)
	}
	if code, _, _, _ := c.do("POST", "/api/lists", gioTok, map[string]any{"name": "x", "visibleTo": []string{sara["id"].(string)}}, nil); code != 403 {
		t.Fatalf("giorgio share: %d", code)
	}

	// Sara creates a list shared with admin only.
	_, me, _, _ := c.do("GET", "/api/me", admin, nil, nil)
	code, list, _, _ := c.do("POST", "/api/lists", saraTok, map[string]any{"name": "Spesa", "color": "green", "visibleTo": []string{me["id"].(string)}}, nil)
	if code != 201 {
		t.Fatalf("create list: %d %v", code, list)
	}
	lid := list["id"].(string)

	// Giorgio cannot see it (404, not 403).
	if code, _, _, _ := c.do("GET", "/api/lists/"+lid, gioTok, nil, nil); code != 404 {
		t.Fatalf("giorgio sees list: %d", code)
	}
	// Admin can add items, but cannot change visibility (not owner).
	code, l2, _, _ := c.do("POST", "/api/lists/"+lid+"/items", admin, map[string]string{"kind": "check", "text": "Latte"}, nil)
	if code != 201 || l2["total"].(float64) != 1 {
		t.Fatalf("add item: %d %v", code, l2)
	}
	if code, _, _, _ := c.do("PUT", "/api/lists/"+lid, admin, map[string]any{"visibleTo": []string{}}, nil); code != 403 {
		t.Fatalf("admin changed visibility: %d", code)
	}
	if code, _, _, _ := c.do("POST", "/api/lists/"+lid+"/items", admin, map[string]string{"kind": "note", "text": "riga1\nriga2"}, nil); code != 201 {
		t.Fatalf("add note: %d", code)
	}
	if code, _, _, _ := c.do("POST", "/api/lists/"+lid+"/items", admin, map[string]string{"kind": "check", "text": "bad\u0000"}, nil); code != 400 {
		t.Fatalf("control char accepted: %d", code)
	}

	// ETag / 304 for polling.
	_, full1, _, hdr := c.do("GET", "/api/lists/"+lid, saraTok, nil, nil)
	etag := hdr.Get("ETag")
	if code, _, _, _ := c.do("GET", "/api/lists/"+lid, saraTok, nil, map[string]string{"If-None-Match": etag}); code != 304 {
		t.Fatalf("expected 304, got %d", code)
	}
	items := full1["items"].([]any)
	itemID := items[0].(map[string]any)["id"].(string)
	code, l3, _, _ := c.do("PUT", "/api/lists/"+lid+"/items/"+itemID, saraTok, map[string]any{"done": true}, nil)
	if code != 200 || l3["done"].(float64) != 1 {
		t.Fatalf("toggle: %d %v", code, l3)
	}
	if code, _, _, _ := c.do("GET", "/api/lists/"+lid, saraTok, nil, map[string]string{"If-None-Match": etag}); code != 200 {
		t.Fatalf("expected 200 after change, got %d", code)
	}

	// Deleting Sara deletes her lists.
	if code, _, _, _ := c.do("DELETE", "/api/admin/users/"+sara["id"].(string), admin, nil, nil); code != 204 {
		t.Fatalf("delete sara: %d", code)
	}
	if code, _, _, _ := c.do("GET", "/api/lists/"+lid, admin, nil, nil); code != 404 {
		t.Fatalf("list survived owner deletion: %d", code)
	}
	if code, v, _, _ := c.do("GET", "/api/version", admin, nil, nil); code != 200 || v["version"] != version.Version {
		t.Fatalf("version for a signed-in user: %d %v", code, v)
	}
	if code, _, _, _ := c.do("GET", "/api/version", "", nil, nil); code != 401 {
		t.Fatalf("version without a session must be refused: %d", code)
	}
	if code, _, _, _ := c.do("GET", "/api/me", saraTok, nil, nil); code != 401 {
		t.Fatalf("deleted user's token still valid: %d", code)
	}

	// The last admin cannot be demoted or deleted.
	if code, _, _, _ := c.do("PUT", "/api/admin/users/"+me["id"].(string), admin, map[string]any{"isAdmin": false}, nil); code != 409 {
		t.Fatalf("last admin demoted: %d", code)
	}

	// Logout invalidates the token.
	if code, _, _, _ := c.do("POST", "/api/logout", gioTok, nil, nil); code != 204 {
		t.Fatalf("logout: %d", code)
	}
	if code, _, _, _ := c.do("GET", "/api/lists", gioTok, nil, nil); code != 401 {
		t.Fatalf("token valid after logout: %d", code)
	}
}

func TestLoginLockout(t *testing.T) {
	c, _ := setup(t)
	for i := 0; i < 8; i++ {
		c.do("POST", "/api/login", "", map[string]any{"username": "admin", "password": "wrong-password-x", "web": true}, webHdr)
	}
	code, obj, _, _ := c.do("POST", "/api/login", "", map[string]any{"username": "admin", "password": "admin-password-1", "web": true}, webHdr)
	if code != 429 {
		t.Fatalf("expected lockout, got %d %v", code, obj)
	}
}

func TestPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Open(path); err != store.ErrLocked {
		t.Fatalf("second open should be locked, got %v", err)
	}
	_ = st.Update(func(d *store.Data) error {
		d.Users = append(d.Users, &store.User{ID: auth.NewID(), Username: "x"})
		return nil
	})
	// A failing update must roll back.
	_ = st.Update(func(d *store.Data) error {
		d.Users = nil
		return fail(400, "nope")
	})
	st.Close()
	st2, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	st2.Read(func(d *store.Data) {
		if len(d.Users) != 1 {
			t.Fatalf("expected 1 user, got %d", len(d.Users))
		}
	})
}

func TestLimiterFailsClosedWhenFull(t *testing.T) {
	l := newLimiter(time.Hour, 3, time.Hour)
	l.maxKeys = 2
	now := time.Now()
	l.hit("a", now)
	l.hit("b", now)
	if !l.blocked("c", now) {
		t.Fatal("full limiter must block unknown keys")
	}
	if l.blocked("a", now) {
		t.Fatal("tracked key under the limit must not be blocked")
	}
	if l.blocked("c", now.Add(2*time.Hour)) {
		t.Fatal("after the window the table is pruned and new keys pass")
	}
}

func TestCleanTextRejectsFormatChars(t *testing.T) {
	for _, bad := range []string{"abc\u202edcba", "zero\u200bwidth", "\ufeffbom"} {
		if _, ok := cleanText(bad, 100, false); ok {
			t.Fatalf("accepted %q", bad)
		}
	}
	for _, good := range []string{"Spesa 🛒", "Famiglia 👨\u200d👩\u200d👧", "Caffè"} {
		if _, ok := cleanText(good, 100, false); !ok {
			t.Fatalf("rejected %q", good)
		}
	}
}

func TestUnknownUsernamesDoNotFillUserLimiter(t *testing.T) {
	c, _ := setup(t)
	for i := 0; i < 5; i++ {
		c.do("POST", "/api/login", "", map[string]any{"username": "ghost" + string(rune('a'+i)), "password": "wrong-password-x", "web": true}, webHdr)
	}
	srv := c.srv.Config.Handler.(*Server)
	if n := len(srv.userLim.entries); n != 0 {
		t.Fatalf("unknown usernames tracked in userLim: %d", n)
	}
}

func TestStorageCap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	big := make([]byte, store.MaxDataBytes)
	for i := range big {
		big[i] = 'x'
	}
	err = st.Update(func(d *store.Data) error {
		d.Users = append(d.Users, &store.User{ID: "x", Username: string(big)})
		return nil
	})
	if !errors.Is(err, store.ErrTooLarge) {
		t.Fatalf("expected ErrTooLarge, got %v", err)
	}
	st.Read(func(d *store.Data) {
		if len(d.Users) != 0 {
			t.Fatal("oversized change was not rolled back")
		}
	})
}

func testJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = byte(i)
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	raw := b.Bytes()
	// Inject an EXIF (APP1) segment with a fake GPS marker after SOI.
	app1 := append([]byte{0xFF, 0xE1, 0x00, 0x16}, []byte("Exif\x00\x00SECRET-GPS-DATA")...)
	app1[3] = byte(len(app1) - 2)
	return append(append([]byte{0xFF, 0xD8}, app1...), raw[2:]...)
}

func (c *tc) raw(method, path, token, ctype string, body []byte, hdr map[string]string) (int, []byte, http.Header) {
	c.t.Helper()
	req, _ := http.NewRequest(method, c.srv.URL+path, bytes.NewReader(body))
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	if v, ok := strings.CutPrefix(token, "cookie:"); ok {
		req.Header.Set("Cookie", SessionCookie+"="+v)
		req.Header.Set("X-Hestia", "1")
	} else if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b, res.Header
}

func TestColorsAndAvatars(t *testing.T) {
	c, _ := setup(t)
	admin, _ := c.login("admin", "admin-password-1")

	// New users get distinct colours while the palette lasts.
	seen := map[string]bool{}
	for _, n := range []string{"anna", "bruno", "carla"} {
		code, u, _, _ := c.do("POST", "/api/admin/users", admin, map[string]any{"username": n, "password": "password-123456", "mustChangePassword": false}, nil)
		if code != 201 {
			t.Fatalf("create %s: %d %v", n, code, u)
		}
		col := u["color"].(string)
		if seen[col] {
			t.Fatalf("duplicate colour %s", col)
		}
		seen[col] = true
	}
	if code, _, _, _ := c.do("PUT", "/api/me", admin, map[string]any{"color": "nope"}, nil); code != 400 {
		t.Fatalf("invalid colour accepted: %d", code)
	}
	if code, me, _, _ := c.do("PUT", "/api/me", admin, map[string]any{"color": "pink"}, nil); code != 200 || me["color"] != "pink" {
		t.Fatalf("set colour: %d %v", code, me)
	}

	// Avatar: wrong type and oversized images are rejected.
	if code, _, _ := c.raw("PUT", "/api/me/avatar", admin, "image/png", []byte("x"), nil); code != 415 {
		t.Fatalf("png accepted: %d", code)
	}
	if code, _, _ := c.raw("PUT", "/api/me/avatar", admin, "image/jpeg", []byte("not a jpeg"), nil); code != 400 {
		t.Fatalf("garbage accepted: %d", code)
	}
	if code, _, _ := c.raw("PUT", "/api/me/avatar", admin, "image/jpeg", testJPEG(t, 2000, 20), nil); code != 400 {
		t.Fatalf("huge image accepted: %d", code)
	}
	// Valid upload: stored without metadata, downscaled to 512 px.
	code, body, _ := c.raw("PUT", "/api/me/avatar", admin, "image/jpeg", testJPEG(t, 1000, 800), nil)
	if code != 200 {
		t.Fatalf("upload: %d %s", code, body)
	}
	var me map[string]any
	_ = json.Unmarshal(body, &me)
	id := me["id"].(string)
	code, img, hdr := c.raw("GET", "/api/users/"+id+"/avatar", admin, "", nil, nil)
	if code != 200 || hdr.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("get avatar: %d %s", code, hdr.Get("Content-Type"))
	}
	if bytes.Contains(img, []byte("SECRET-GPS-DATA")) || bytes.Contains(img, []byte("Exif")) {
		t.Fatal("metadata not stripped")
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(img))
	if err != nil || cfg.Width > 512 || cfg.Height > 512 {
		t.Fatalf("not downscaled: %v %dx%d", err, cfg.Width, cfg.Height)
	}
	if code, _, _ := c.raw("GET", "/api/users/"+id+"/avatar", admin, "", nil, map[string]string{"If-None-Match": hdr.Get("ETag")}); code != 304 {
		t.Fatalf("expected 304, got %d", code)
	}
	// Remove: 404 afterwards.
	if code, _, _ := c.raw("DELETE", "/api/me/avatar", admin, "", nil, nil); code != 200 {
		t.Fatalf("delete avatar: %d", code)
	}
	if code, _, _ := c.raw("GET", "/api/users/"+id+"/avatar", admin, "", nil, nil); code != 404 {
		t.Fatalf("avatar still served: %d", code)
	}
	// Unauthenticated access is refused.
	req, _ := http.NewRequest("GET", c.srv.URL+"/api/users/"+id+"/avatar", nil)
	res, _ := http.DefaultClient.Do(req)
	if res.StatusCode != 401 {
		t.Fatalf("anonymous avatar access: %d", res.StatusCode)
	}
}

func TestChangesLongPoll(t *testing.T) {
	c, _ := setup(t)
	admin, _ := c.login("admin", "admin-password-1")
	_, first, _, _ := c.do("GET", "/api/changes", admin, nil, nil)
	rev := int64(first["rev"].(float64))

	done := make(chan int64, 1)
	start := time.Now()
	go func() {
		_, out, _, _ := c.do("GET", "/api/changes?since="+strconv.FormatInt(rev, 10), admin, nil, nil)
		done <- int64(out["rev"].(float64))
	}()
	time.Sleep(300 * time.Millisecond)
	c.do("POST", "/api/lists", admin, map[string]any{"name": "Spesa"}, nil)
	select {
	case got := <-done:
		if got == rev {
			t.Fatal("revision did not change")
		}
		if time.Since(start) > 5*time.Second {
			t.Fatal("long-poll did not wake up promptly")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("long-poll did not return")
	}
}

func TestReorderItems(t *testing.T) {
	c, _ := setup(t)
	admin, _ := c.login("admin", "admin-password-1")
	_, l, _, _ := c.do("POST", "/api/lists", admin, map[string]any{"name": "Spesa"}, nil)
	lid := l["id"].(string)
	var ids []string
	for _, n := range []string{"a", "b", "c"} {
		_, out, _, _ := c.do("POST", "/api/lists/"+lid+"/items", admin, map[string]string{"kind": "check", "text": n}, nil)
		items := out["items"].([]any)
		ids = append(ids, items[len(items)-1].(map[string]any)["id"].(string))
	}
	// New order c, a; b is not mentioned (as if added concurrently) and an
	// unknown id is ignored.
	code, out, _, _ := c.do("POST", "/api/lists/"+lid+"/order", admin,
		map[string]any{"itemIds": []string{ids[2], "00000000000000000000000000000000", ids[0]}}, nil)
	if code != 200 {
		t.Fatalf("reorder: %d %v", code, out)
	}
	var got []string
	for _, it := range out["items"].([]any) {
		got = append(got, it.(map[string]any)["text"].(string))
	}
	if strings.Join(got, "") != "cab" {
		t.Fatalf("unexpected order %v", got)
	}
}

func TestListOrderAndFavorites(t *testing.T) {
	c, _ := setup(t)
	admin, _ := c.login("admin", "admin-password-1")
	_, sara, _, _ := c.do("POST", "/api/admin/users", admin, map[string]any{"username": "sara", "password": "password-123456", "mustChangePassword": false}, nil)
	saraTok, _ := c.login("sara", "password-123456")
	var ids []string
	for _, n := range []string{"A", "B", "C"} {
		_, l, _, _ := c.do("POST", "/api/lists", admin, map[string]any{"name": n}, nil)
		ids = append(ids, l["id"].(string))
	}
	// Sara's private list: its id must not be storable in admin's order.
	_, priv, _, _ := c.do("POST", "/api/lists", saraTok, map[string]any{"name": "private"}, nil)
	_ = sara

	names := func() string {
		_, _, arr, _ := c.do("GET", "/api/lists", admin, nil, nil)
		out := ""
		for _, x := range arr {
			out += x.(map[string]any)["name"].(string)
		}
		return out
	}
	if code, _, _, _ := c.do("POST", "/api/me/list-order", admin,
		map[string]any{"listIds": []string{ids[1], priv["id"].(string), ids[0], ids[2]}}, nil); code != 204 {
		t.Fatalf("order: %d", code)
	}
	if got := names(); got != "BAC" {
		t.Fatalf("order not applied: %s", got)
	}
	if code, _, _, _ := c.do("PUT", "/api/lists/"+ids[2]+"/favorite", admin, map[string]any{"favorite": true}, nil); code != 204 {
		t.Fatalf("favorite: %d", code)
	}
	if got := names(); got != "CBA" {
		t.Fatalf("favorite not first: %s", got)
	}
	// Favourite on a list I cannot see: 404.
	if code, _, _, _ := c.do("PUT", "/api/lists/"+priv["id"].(string)+"/favorite", admin, map[string]any{"favorite": true}, nil); code != 404 {
		t.Fatalf("favorite on invisible list: %d", code)
	}
	// Other users' views are unaffected.
	_, _, arr, _ := c.do("GET", "/api/lists", saraTok, nil, nil)
	if len(arr) != 1 || arr[0].(map[string]any)["favorite"] != false {
		t.Fatalf("sara sees %v", arr)
	}
}

func TestWebCookieSessionAndCSRF(t *testing.T) {
	c, _ := setup(t)
	// Web login without the CSRF header is refused.
	code, _, _, _ := c.do("POST", "/api/login", "", map[string]any{"username": "admin", "password": "admin-password-1", "web": true}, nil)
	if code != 403 {
		t.Fatalf("web login without header: %d", code)
	}
	code, out, _, hdr := c.do("POST", "/api/login", "", map[string]any{"username": "admin", "password": "admin-password-1", "web": true},
		map[string]string{"X-Hestia": "1"})
	if code != 200 || out["token"] != nil {
		t.Fatalf("web login: %d %v", code, out)
	}
	setCookie := hdr.Get("Set-Cookie")
	for _, want := range []string{"__Host-hestia=", "HttpOnly", "Secure", "SameSite=Strict", "Path=/"} {
		if !strings.Contains(setCookie, want) {
			t.Fatalf("cookie missing %q: %s", want, setCookie)
		}
	}
	cookie := strings.SplitN(setCookie, ";", 2)[0]

	call := func(method, path string, body any, csrf bool) int {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req, _ := http.NewRequest(method, c.srv.URL+path, &buf)
		req.Header.Set("Cookie", cookie)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if csrf {
			req.Header.Set("X-Hestia", "1")
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if code := call("GET", "/api/me", nil, false); code != 200 {
		t.Fatalf("cookie GET: %d", code)
	}
	if code := call("POST", "/api/lists", map[string]any{"name": "x"}, false); code != 403 {
		t.Fatalf("cookie POST without CSRF header: %d", code)
	}
	if code := call("POST", "/api/lists", map[string]any{"name": "x"}, true); code != 201 {
		t.Fatalf("cookie POST with header: %d", code)
	}
	if code := call("POST", "/api/logout", nil, true); code != 204 {
		t.Fatalf("logout: %d", code)
	}
	if code := call("GET", "/api/me", nil, false); code != 401 {
		t.Fatalf("cookie still valid after logout: %d", code)
	}
}

func TestWebUIServed(t *testing.T) {
	c, _ := setup(t)
	for _, p := range []string{"/", "/assets/app.js", "/assets/app.css", "/assets/icon-192.png", "/assets/apple-touch-icon.png"} {
		res, err := http.Get(c.srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatalf("%s: %d", p, res.StatusCode)
		}
		if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe") {
			t.Fatalf("%s: bad CSP %q", p, csp)
		}
	}
	for _, p := range []string{"/assets/../../go.mod", "/etc/passwd", "/assets/nope.js", "/api/nope"} {
		res, err := http.Get(c.srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 404 {
			t.Fatalf("%s: expected 404, got %d", p, res.StatusCode)
		}
	}
}

// Concurrent edits of an item's text: two editors on the same note, a text
// edit racing a tick, two identical saves, and old clients without
// expectedText.
func TestItemTextConflict(t *testing.T) {
	c, _ := setup(t)
	admin, _ := c.login("admin", "admin-password-1")
	_, l, _, _ := c.do("POST", "/api/lists", admin, map[string]any{"name": "Casa"}, nil)
	lid := l["id"].(string)
	add := func(kind, text string) string {
		_, out, _, _ := c.do("POST", "/api/lists/"+lid+"/items", admin, map[string]string{"kind": kind, "text": text}, nil)
		items := out["items"].([]any)
		for _, it := range items {
			if m := it.(map[string]any); m["text"] == text {
				return m["id"].(string)
			}
		}
		t.Fatal("item not added")
		return ""
	}
	textOf := func(out map[string]any, id string) (string, bool) {
		for _, it := range out["items"].([]any) {
			if m := it.(map[string]any); m["id"] == id {
				return m["text"].(string), m["done"] == true
			}
		}
		return "", false
	}
	note := add("note", "latte\nuova")
	path := "/api/lists/" + lid + "/items/" + note

	// Two editors open the note with the same text; A saves first.
	code, out, _, _ := c.do("PUT", path, admin, map[string]any{"text": "latte\nuova\npane", "expectedText": "latte\nuova"}, nil)
	if code != 200 {
		t.Fatalf("first editor: %d %v", code, out)
	}
	// B still has the old text: refused, current text returned, nothing applied.
	code, out, _, _ = c.do("PUT", path, admin, map[string]any{"text": "latte\nuova\nburro", "expectedText": "latte\nuova"}, nil)
	if code != 409 || out["error"] != "item_text_conflict" || out["currentText"] != "latte\nuova\npane" {
		t.Fatalf("second editor: %d %v", code, out)
	}
	_, cur, _, _ := c.do("GET", "/api/lists/"+lid, admin, nil, nil)
	if txt, _ := textOf(cur, note); txt != "latte\nuova\npane" {
		t.Fatalf("conflicting save applied: %q", txt)
	}
	// B chooses to keep its version knowing the current one.
	if code, _, _, _ := c.do("PUT", path, admin, map[string]any{"text": "latte\nuova\nburro", "expectedText": "latte\nuova\npane"}, nil); code != 200 {
		t.Fatalf("overwrite after seeing the conflict: %d", code)
	}

	// Two identical saves: the second one finds the text already there.
	if code, _, _, _ := c.do("PUT", path, admin, map[string]any{"text": "uova", "expectedText": "latte\nuova\nburro"}, nil); code != 200 {
		t.Fatal("first identical save")
	}
	if code, out, _, _ := c.do("PUT", path, admin, map[string]any{"text": "uova", "expectedText": "latte\nuova\nburro"}, nil); code != 200 {
		t.Fatalf("second identical save refused: %d %v", code, out)
	}

	// Text edit and tick at the same time on a checkbox: independent.
	chk := add("check", "pane")
	cpath := "/api/lists/" + lid + "/items/" + chk
	if code, _, _, _ := c.do("PUT", cpath, admin, map[string]any{"done": true}, nil); code != 200 {
		t.Fatal("tick")
	}
	code, out, _, _ = c.do("PUT", cpath, admin, map[string]any{"text": "pane integrale", "expectedText": "pane"}, nil)
	if txt, done := textOf(out, chk); code != 200 || txt != "pane integrale" || !done {
		t.Fatalf("text after a tick: %d %q done=%v", code, txt, done)
	}
	// A refused text edit does not apply the tick sent with it either.
	code, _, _, _ = c.do("PUT", cpath, admin, map[string]any{"text": "pane nero", "expectedText": "pane", "done": false}, nil)
	_, cur, _, _ = c.do("GET", "/api/lists/"+lid, admin, nil, nil)
	if txt, done := textOf(cur, chk); code != 409 || txt != "pane integrale" || !done {
		t.Fatalf("partially applied conflicting request: %d %q done=%v", code, txt, done)
	}

	// Old clients (no expectedText) still overwrite: no protection for them.
	if code, _, _, _ := c.do("PUT", cpath, admin, map[string]any{"text": "pane bianco"}, nil); code != 200 {
		t.Fatal("old client edit refused")
	}
	// expectedText alone is not a change.
	if code, _, _, _ := c.do("PUT", cpath, admin, map[string]any{"expectedText": "x"}, nil); code != 400 {
		t.Fatal("expectedText without text accepted")
	}
}

// Two editors saving different texts at the same moment from the same
// starting text: exactly one wins, the other gets the conflict.
func TestItemTextConflictSimultaneous(t *testing.T) {
	c, _ := setup(t)
	admin, _ := c.login("admin", "admin-password-1")
	_, l, _, _ := c.do("POST", "/api/lists", admin, map[string]any{"name": "Casa"}, nil)
	lid := l["id"].(string)
	_, out, _, _ := c.do("POST", "/api/lists/"+lid+"/items", admin, map[string]string{"kind": "note", "text": "base"}, nil)
	id := out["items"].([]any)[0].(map[string]any)["id"].(string)
	url := c.srv.URL + "/api/lists/" + lid + "/items/" + id
	cookie := strings.TrimPrefix(admin, "cookie:")
	codes := make(chan int, 2)
	for _, txt := range []string{"versione A", "versione B"} {
		go func(txt string) {
			body, _ := json.Marshal(map[string]string{"text": txt, "expectedText": "base"})
			req, _ := http.NewRequest("PUT", url, bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Hestia", "1")
			req.Header.Set("Cookie", SessionCookie+"="+cookie)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				codes <- 0
				return
			}
			res.Body.Close()
			codes <- res.StatusCode
		}(txt)
	}
	a, b := <-codes, <-codes
	if !((a == 200 && b == 409) || (a == 409 && b == 200)) {
		t.Fatalf("simultaneous saves: %d and %d, want one 200 and one 409", a, b)
	}
}
