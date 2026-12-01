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

// Package api implements the HTTP JSON API.
package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Leproide/Hestia/server/internal/auth"
	"github.com/Leproide/Hestia/server/internal/ops"
	"github.com/Leproide/Hestia/server/internal/store"
	"github.com/Leproide/Hestia/server/internal/version"
	"github.com/Leproide/Hestia/server/internal/web"
)

// Limits on stored data (abuse / resource exhaustion protection).
const (
	maxBodyBytes       = 64 << 10
	maxUsers           = 200
	maxListsTotal      = 5000
	maxListsPerOwner   = 300
	maxItemsPerList    = 1000
	maxSessionsPerUser = 20
	maxNameRunes       = 80
	maxDisplayRunes    = 40
	maxItemRunes       = 1000
	maxNoteRunes       = 4000
)

var (
	usernameRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,31}$`)
	validColors = map[string]bool{"blue": true, "orange": true, "yellow": true,
		"green": true, "purple": true, "red": true, "teal": true, "gray": true}
)

// Config holds runtime options.
type Config struct {
	SessionTTL time.Duration
	TrustProxy bool // take client IP from X-Real-IP (only behind a local reverse proxy)
	// RequireHTTPS refuses logins and device pairing that did not arrive
	// over TLS (checked on X-Forwarded-Proto from the local proxy).
	RequireHTTPS bool
	// Ops gives access to updates, exports and imports (nil disables
	// those endpoints).
	Ops *ops.Ops
}

// Server is the HTTP handler.
type Server struct {
	st        *store.Store
	cfg       Config
	mux       *http.ServeMux
	ipLim     *limiter // login attempts per client IP
	pairLim   *limiter // failed logins per username+IP (short lockout)
	userLim   *limiter // failed logins per existing username, all IPs
	globalLim *limiter // failed logins server-wide (distributed attacks)
	pwLim     *limiter // wrong current password on password change
	pairIPLim *limiter // device pairing attempts per client IP
	tickets   *ticketStore
	hashSem   chan struct{}
	waiters   chan struct{} // caps concurrent long-poll requests
	now       func() time.Time
}

// New builds the server and its routes.
func New(st *store.Store, cfg Config) *Server {
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = 90 * 24 * time.Hour
	}
	s := &Server{
		st:        st,
		cfg:       cfg,
		mux:       http.NewServeMux(),
		ipLim:     newLimiter(10*time.Minute, 20, 0),
		pairLim:   newLimiter(15*time.Minute, 8, 15*time.Minute),
		userLim:   newLimiter(time.Hour, 50, time.Hour),
		globalLim: newLimiter(10*time.Minute, 300, 0),
		pwLim:     newLimiter(15*time.Minute, 8, 15*time.Minute),
		pairIPLim: newLimiter(10*time.Minute, 10, 0),
		tickets:   newTicketStore(),
		hashSem:   make(chan struct{}, 2),
		waiters:   make(chan struct{}, 256),
		now:       time.Now,
	}
	m := s.mux
	m.HandleFunc("GET /api/health", s.handleHealth)
	// Web UI ("/" and "/assets/*"); unknown /api/ paths stay JSON 404s.
	ui := web.Handler()
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeErr(w, http.StatusNotFound, "not_found")
			return
		}
		ui.ServeHTTP(w, r)
	})
	m.HandleFunc("POST /api/login", s.handleLogin)
	m.HandleFunc("POST /api/login/mfa", s.handleLoginMFA)
	m.HandleFunc("POST /api/pair", s.handlePair)
	s.securityRoutes()
	s.systemRoutes()

	m.HandleFunc("POST /api/logout", s.authed(s.handleLogout, true))
	m.HandleFunc("GET /api/me", s.authed(s.handleMe, true))
	m.HandleFunc("GET /api/version", s.authed(s.handleVersion, true))
	m.HandleFunc("POST /api/me/password", s.authed(s.handleChangePassword, true))
	m.HandleFunc("PUT /api/me", s.authed(s.handleUpdateMe, false))
	m.HandleFunc("PUT /api/me/avatar", s.authed(s.handlePutMyAvatar, false))
	m.HandleFunc("DELETE /api/me/avatar", s.authed(s.handleDeleteMyAvatar, false))
	m.HandleFunc("GET /api/users", s.authed(s.handleDirectory, false))
	m.HandleFunc("GET /api/users/{id}/avatar", s.authed(s.handleGetAvatar, false))

	m.HandleFunc("GET /api/admin/users", s.authed(s.admin(s.handleAdminListUsers), false))
	m.HandleFunc("POST /api/admin/users", s.authed(s.admin(s.handleAdminCreateUser), false))
	m.HandleFunc("PUT /api/admin/users/{id}", s.authed(s.admin(s.handleAdminPatchUser), false))
	m.HandleFunc("DELETE /api/admin/users/{id}", s.authed(s.admin(s.handleAdminDeleteUser), false))
	m.HandleFunc("PUT /api/admin/users/{id}/avatar", s.authed(s.admin(s.handleAdminPutAvatar), false))
	m.HandleFunc("DELETE /api/admin/users/{id}/avatar", s.authed(s.admin(s.handleAdminDeleteAvatar), false))

	m.HandleFunc("GET /api/changes", s.authed(s.handleChanges, false))
	m.HandleFunc("GET /api/lists", s.authed(s.handleLists, false))
	m.HandleFunc("POST /api/lists", s.authed(s.handleCreateList, false))
	m.HandleFunc("GET /api/lists/{id}", s.authed(s.handleGetList, false))
	m.HandleFunc("PUT /api/lists/{id}", s.authed(s.handlePatchList, false))
	m.HandleFunc("DELETE /api/lists/{id}", s.authed(s.handleDeleteList, false))
	m.HandleFunc("POST /api/lists/{id}/items", s.authed(s.handleAddItem, false))
	m.HandleFunc("PUT /api/lists/{id}/items/{itemId}", s.authed(s.handlePatchItem, false))
	m.HandleFunc("DELETE /api/lists/{id}/items/{itemId}", s.authed(s.handleDeleteItem, false))
	m.HandleFunc("POST /api/lists/{id}/clear-done", s.authed(s.handleClearDone, false))
	m.HandleFunc("POST /api/lists/{id}/order", s.authed(s.handleReorder, false))
	m.HandleFunc("PUT /api/lists/{id}/favorite", s.authed(s.handleFavorite, false))
	m.HandleFunc("POST /api/me/list-order", s.authed(s.handleListOrder, false))
	return s
}

// ServeHTTP adds security headers, panic recovery and access logging.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	h.Set("Cache-Control", "no-store")
	rec := &statusRecorder{ResponseWriter: w, status: 200}
	defer func() {
		if v := recover(); v != nil {
			log.Printf("panic serving %s %s: %v", r.Method, r.URL.Path, v)
			writeErr(rec, http.StatusInternalServerError, "internal")
		}
		log.Printf("%s %s %d %s %s", r.Method, r.URL.Path, rec.status,
			time.Since(start).Round(time.Millisecond), s.clientIP(r))
	}()
	s.mux.ServeHTTP(rec, r)
}

// Housekeeping drops expired sessions and stale limiter entries until ctx ends.
func (s *Server) Housekeeping(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			now := s.now()
			for _, l := range []*limiter{s.ipLim, s.pairLim, s.userLim, s.globalLim, s.pwLim, s.pairIPLim} {
				l.prune(now)
			}
			s.tickets.prune(now)
			s.st.UpdateVolatile(func(d *store.Data) {
				out := d.Sessions[:0]
				for _, se := range d.Sessions {
					if now.Before(se.ExpiresAt) {
						out = append(out, se)
					}
				}
				d.Sessions = out
				pc := d.PairingCodes[:0]
				for _, x := range d.PairingCodes {
					if now.Before(x.ExpiresAt) {
						pc = append(pc, x)
					}
				}
				d.PairingCodes = pc
			})
		}
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

// Unwrap lets http.ResponseController reach the connection (deadlines for
// long uploads and downloads, flushing).
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// ---- request context ----

type ctxKey struct{}

type session struct {
	userID    string
	digest    string
	sessionID string // web session id ("" for devices)
	deviceID  string // paired app ("" for web sessions)
	cookie    bool   // authenticated with the web session cookie
}

// DeviceTokenPrefix marks device credentials (Authorization: Bearer hsd_...).
const DeviceTokenPrefix = "hsd_"

const (
	// SessionCookie: the __Host- prefix forces Secure, Path=/ and no Domain.
	SessionCookie = "__Host-hestia"
	csrfHeader    = "X-Hestia"
)

func setSessionCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name: SessionCookie, Value: token, Path: "/", Expires: expires,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: SessionCookie, Value: "", Path: "/", MaxAge: -1,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}

func currentSession(r *http.Request) session {
	v, _ := r.Context().Value(ctxKey{}).(session)
	return v
}

// authed resolves the caller: paired apps send "Authorization: Bearer
// hsd_..." (device credential), the web UI an HttpOnly session cookie.
// When allowPending is false, users who must change their password or set up
// a required second factor are rejected with 403 password_change_required /
// mfa_setup_required.
func (s *Server) authed(next http.HandlerFunc, allowPending bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hdr := r.Header.Get("Authorization")
		tok, bearer := strings.CutPrefix(hdr, "Bearer ")
		viaCookie := false
		if !bearer {
			if c, err := r.Cookie(SessionCookie); err == nil {
				tok, viaCookie = c.Value, true
			}
		}
		if tok == "" || len(tok) > 200 || (bearer && !strings.HasPrefix(tok, DeviceTokenPrefix)) {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		// CSRF: cookie-authenticated changes must carry a custom header,
		// which a cross-site page cannot add without a CORS preflight
		// (never granted). SameSite=Strict on the cookie is the first layer.
		if viaCookie && r.Method != http.MethodGet && r.Method != http.MethodHead &&
			r.Header.Get(csrfHeader) != "1" {
			writeErr(w, http.StatusForbidden, "csrf")
			return
		}
		digest := auth.TokenDigest(tok)
		now := s.now()
		ip := s.clientIP(r)
		var sess session
		var pwPending, mfaPending, valid, touch bool
		s.st.Read(func(d *store.Data) {
			if bearer {
				for _, dv := range d.Devices {
					if dv.Digest == digest {
						if u := d.UserByID(dv.UserID); u != nil && u.Active {
							valid, pwPending = true, u.MustChangePassword
							sess = session{userID: u.ID, digest: digest, deviceID: dv.ID}
							touch = now.Sub(dv.LastSeen) > time.Minute || dv.LastIP != ip
						}
						return
					}
				}
				return
			}
			for _, se := range d.Sessions {
				if se.Digest == digest && now.Before(se.ExpiresAt) {
					if u := d.UserByID(se.UserID); u != nil && u.Active {
						valid = true
						pwPending = u.MustChangePassword
						mfaPending = d.MFARequiredFor(u) && !u.MFAOn()
						sess = session{userID: u.ID, digest: digest, sessionID: se.ID, cookie: true}
						touch = now.Sub(se.LastSeen) > time.Minute || se.IP != ip
					}
					return
				}
			}
		})
		if !valid {
			if viaCookie {
				clearSessionCookie(w)
			}
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if touch {
			// Last-seen bookkeeping is persisted with the next real write.
			s.st.UpdateVolatile(func(d *store.Data) {
				if sess.deviceID != "" {
					for _, dv := range d.Devices {
						if dv.ID == sess.deviceID {
							dv.LastSeen, dv.LastIP = now, ip
						}
					}
					return
				}
				for _, se := range d.Sessions {
					if se.ID == sess.sessionID {
						se.LastSeen, se.IP = now, ip
					}
				}
			})
		}
		if !allowPending {
			if pwPending {
				writeErr(w, http.StatusForbidden, "password_change_required")
				return
			}
			if mfaPending {
				writeErr(w, http.StatusForbidden, "mfa_setup_required")
				return
			}
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess)))
	}
}

// webOnly restricts a handler to web UI sessions (not paired apps).
func webOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !currentSession(r).cookie {
			writeErr(w, http.StatusForbidden, "web_only")
			return
		}
		next(w, r)
	}
}

// secureTransport reports whether the request reached us over HTTPS.
func (s *Server) secureTransport(r *http.Request) bool {
	if !s.cfg.RequireHTTPS || r.TLS != nil {
		return true
	}
	return s.cfg.TrustProxy && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// admin requires the current user to be an administrator.
func (s *Server) admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uid := currentSession(r).userID
		isAdmin := false
		s.st.Read(func(d *store.Data) {
			if u := d.UserByID(uid); u != nil {
				isAdmin = u.IsAdmin
			}
		})
		if !isAdmin {
			writeErr(w, http.StatusForbidden, "forbidden")
			return
		}
		next(w, r)
	}
}

// clientIP returns the address used for rate limiting.
func (s *Server) clientIP(r *http.Request) string {
	if s.cfg.TrustProxy {
		if ip := strings.TrimSpace(r.Header.Get("X-Real-IP")); ip != "" && net.ParseIP(ip) != nil {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ---- JSON helpers ----

type apiError struct {
	code   int
	reason string
}

func (e *apiError) Error() string { return e.reason }

func fail(code int, reason string) error { return &apiError{code: code, reason: reason} }

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// writeJSONCached serves v with a strong ETag and honours If-None-Match,
// so clients that poll get a cheap 304 when nothing changed.
func writeJSONCached(w http.ResponseWriter, r *http.Request, v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	sum := sha256.Sum256(raw)
	etag := `"` + hex.EncodeToString(sum[:12]) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
	_, _ = w.Write([]byte("\n"))
}

func writeErr(w http.ResponseWriter, code int, reason string) {
	writeJSON(w, code, map[string]string{"error": reason})
}

// writeFail maps an error returned from a store update to a response.
func writeFail(w http.ResponseWriter, err error) {
	var ae *apiError
	if errors.As(err, &ae) {
		writeErr(w, ae.code, ae.reason)
		return
	}
	if errors.Is(err, store.ErrTooLarge) {
		writeErr(w, http.StatusInsufficientStorage, "storage_full")
		return
	}
	log.Printf("internal error: %v", err)
	writeErr(w, http.StatusInternalServerError, "internal")
}

// decode reads exactly one JSON object with unknown fields rejected.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		writeErr(w, http.StatusUnsupportedMediaType, "json_required")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeErr(w, http.StatusRequestEntityTooLarge, "body_too_large")
		} else {
			writeErr(w, http.StatusBadRequest, "bad_json")
		}
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeErr(w, http.StatusBadRequest, "bad_json")
		return false
	}
	return true
}

// ---- validation helpers ----

// cleanText trims, rejects invalid UTF-8 and control characters (newlines
// allowed only when multiline) and enforces a rune limit.
func cleanText(s string, maxRunes int, multiline bool) (string, bool) {
	if !utf8.ValidString(s) {
		return "", false
	}
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > maxRunes {
		return "", false
	}
	for _, r := range s {
		if r == '\n' && multiline {
			continue
		}
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return "", false
		}
		// Format characters (bidi overrides, zero-width, BOM) allow visual
		// spoofing of names; keep only the emoji zero-width joiner.
		if unicode.Is(unicode.Cf, r) && r != '\u200d' {
			return "", false
		}
	}
	return s, true
}

func normUsername(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	return s, usernameRe.MatchString(s)
}

func validID(s string) bool {
	if len(s) != 32 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// longPollTimeout stays below nginx's proxy_read_timeout (30 s) and the
// server's WriteTimeout (30 s).
const longPollTimeout = 25 * time.Second

// handleChanges is a long-poll: it answers as soon as anything is saved on
// the server (or after longPollTimeout) with the current revision. Clients
// then refetch what they show, cheaply thanks to ETags.
func (s *Server) handleChanges(w http.ResponseWriter, r *http.Request) {
	since, err := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]int64{"rev": s.st.Revision()})
		return
	}
	select {
	case s.waiters <- struct{}{}:
		defer func() { <-s.waiters }()
	default:
		// Too many open long-polls: answer now, the client retries later.
		writeJSON(w, http.StatusOK, map[string]int64{"rev": s.st.Revision()})
		return
	}
	rev := s.st.WaitChange(r.Context(), since, longPollTimeout)
	writeJSON(w, http.StatusOK, map[string]int64{"rev": rev})
}

// handleVersion tells signed-in clients which version the server runs. The
// Android app offers its own update when the server is newer, so the phones
// ask their server and not the GitHub API (no rate limit, no third party on
// every app opening). Unauthenticated callers never see the version.
func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"version": version.Version})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	out := map[string]string{"status": "ok"}
	// The version is only reported to local callers (the update helper's
	// health check), not through the reverse proxy.
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() && r.Header.Get("X-Real-IP") == "" && r.Header.Get("X-Forwarded-For") == "" {
		out["version"] = version.Version
	}
	writeJSON(w, http.StatusOK, out)
}
