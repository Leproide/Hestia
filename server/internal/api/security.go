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
	"errors"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Leproide/Hestia/server/internal/auth"
	"github.com/Leproide/Hestia/server/internal/mfa"
	"github.com/Leproide/Hestia/server/internal/pairing"
	"github.com/Leproide/Hestia/server/internal/qr"
	"github.com/Leproide/Hestia/server/internal/release"
	"github.com/Leproide/Hestia/server/internal/store"
	"github.com/Leproide/Hestia/server/internal/totp"
)

const (
	maxDevicesPerUser = 20
	ticketTTL         = 5 * time.Minute
	ticketAttempts    = 5
	maxTickets        = 1000
)

// ---- login tickets (password accepted, second factor pending) ----

type ticket struct {
	userID   string
	passHash string // hash verified at step 1 (re-checked at step 2)
	exp      time.Time
	attempts int
}

type ticketStore struct {
	mu sync.Mutex
	m  map[string]*ticket // by digest
}

func newTicketStore() *ticketStore { return &ticketStore{m: map[string]*ticket{}} }

func (t *ticketStore) issue(userID, passHash string, now time.Time) (string, error) {
	tok, digest, err := auth.NewToken()
	if err != nil {
		return "", err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, v := range t.m {
		if v.userID == userID || now.After(v.exp) {
			delete(t.m, k)
		}
	}
	if len(t.m) >= maxTickets {
		return "", errors.New("ticket table full")
	}
	t.m[digest] = &ticket{userID: userID, passHash: passHash, exp: now.Add(ticketTTL)}
	return tok, nil
}

// use counts an attempt and returns the user id and verified password hash
// while the ticket is valid.
func (t *ticketStore) use(tok string, now time.Time) (string, string, bool) {
	if tok == "" || len(tok) > 100 {
		return "", "", false
	}
	d := auth.TokenDigest(tok)
	t.mu.Lock()
	defer t.mu.Unlock()
	v, ok := t.m[d]
	if !ok || now.After(v.exp) {
		delete(t.m, d)
		return "", "", false
	}
	v.attempts++
	if v.attempts > ticketAttempts {
		delete(t.m, d)
		return "", "", false
	}
	return v.userID, v.passHash, true
}

func (t *ticketStore) drop(tok string) {
	t.mu.Lock()
	delete(t.m, auth.TokenDigest(tok))
	t.mu.Unlock()
}

func (t *ticketStore) prune(now time.Time) {
	t.mu.Lock()
	for k, v := range t.m {
		if now.After(v.exp) {
			delete(t.m, k)
		}
	}
	t.mu.Unlock()
}

func (s *Server) handleLoginMFA(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Ticket string `json:"ticket"`
		Code   string `json:"code"`
	}
	if !decode(w, r, &in) {
		return
	}
	if r.Header.Get(csrfHeader) != "1" {
		writeErr(w, http.StatusForbidden, "csrf")
		return
	}
	if !s.secureTransport(r) {
		writeErr(w, http.StatusBadRequest, "https_required")
		return
	}
	now := s.now()
	ip := s.clientIP(r)
	uid, passHash, ok := s.tickets.use(in.Ticket, now)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "login_expired")
		return
	}
	if s.userLim.blocked("mfa:"+uid, now) || s.globalLim.blocked("*", now) {
		writeErr(w, http.StatusTooManyRequests, "too_many_attempts")
		return
	}
	good := false
	err := s.st.Update(func(d *store.Data) error {
		u := d.UserByID(uid)
		if u == nil || !u.Active {
			return fail(http.StatusUnauthorized, "login_expired")
		}
		if !mfa.Check(s.st.Key(), u, in.Code, now) {
			return fail(http.StatusUnauthorized, "invalid_code")
		}
		good = true
		return nil
	})
	if good && err != nil {
		// The code was accepted but its use could not be recorded.
		writeFail(w, err)
		return
	}
	if !good {
		s.userLim.hit("mfa:"+uid, now)
		s.globalLim.hit("*", now)
		s.pairLim.hit("mfa|"+ip, now)
		writeFail(w, err)
		return
	}
	s.tickets.drop(in.Ticket)
	s.startSession(w, r, uid, passHash, true)
}

// ---- routes ----

func (s *Server) securityRoutes() {
	m := s.mux
	m.HandleFunc("GET /api/me/mfa", s.authed(s.handleMFAStatus, true))
	m.HandleFunc("POST /api/me/mfa/setup", s.authed(webOnly(s.handleMFASetup), true))
	m.HandleFunc("POST /api/me/mfa/enable", s.authed(webOnly(s.handleMFAEnable), true))
	m.HandleFunc("POST /api/me/mfa/disable", s.authed(webOnly(s.handleMFADisable), false))
	m.HandleFunc("POST /api/me/mfa/recovery", s.authed(webOnly(s.handleMFARecovery), false))

	m.HandleFunc("GET /api/me/access", s.authed(s.handleMyAccess, false))
	m.HandleFunc("DELETE /api/me/sessions/{sid}", s.authed(webOnly(s.handleRevokeMySession), false))
	m.HandleFunc("POST /api/me/sessions/revoke-others", s.authed(webOnly(s.handleRevokeOtherSessions), false))
	m.HandleFunc("PUT /api/me/devices/{did}", s.authed(s.handleRenameMyDevice, false))
	m.HandleFunc("DELETE /api/me/devices/{did}", s.authed(s.handleRevokeMyDevice, false))
	m.HandleFunc("POST /api/me/pairing", s.authed(webOnly(s.handleNewPairing), false))
	m.HandleFunc("DELETE /api/me/pairing/{pid}", s.authed(webOnly(s.handleCancelPairing), false))

	m.HandleFunc("GET /api/admin/users/{id}/access", s.authed(s.admin(s.handleUserAccess), false))
	m.HandleFunc("DELETE /api/admin/users/{id}/sessions/{sid}", s.authed(s.admin(s.handleAdminRevokeSession), false))
	m.HandleFunc("PUT /api/admin/users/{id}/devices/{did}", s.authed(s.admin(s.handleAdminRenameDevice), false))
	m.HandleFunc("DELETE /api/admin/users/{id}/devices/{did}", s.authed(s.admin(s.handleAdminRevokeDevice), false))
	m.HandleFunc("POST /api/admin/users/{id}/pairing", s.authed(s.admin(webOnly(s.handleAdminNewPairing)), false))
	m.HandleFunc("DELETE /api/admin/users/{id}/pairing/{pid}", s.authed(s.admin(webOnly(s.handleAdminCancelPairing)), false))
	m.HandleFunc("POST /api/admin/users/{id}/mfa/reset", s.authed(s.admin(webOnly(s.handleAdminResetMFA)), false))
	m.HandleFunc("GET /api/admin/settings", s.authed(s.admin(s.handleGetSettings), false))
	m.HandleFunc("PUT /api/admin/settings", s.authed(s.admin(webOnly(s.handlePutSettings)), false))
}

// ---- MFA ----

func (s *Server) handleMFAStatus(w http.ResponseWriter, r *http.Request) {
	uid := currentSession(r).userID
	out := map[string]any{}
	s.st.Read(func(d *store.Data) {
		u := d.UserByID(uid)
		if u == nil {
			return
		}
		out["enabled"] = u.MFAOn()
		out["required"] = d.MFARequiredFor(u)
		left := 0
		if u.MFAOn() {
			left = len(u.MFA.Recovery)
			out["enabledAt"] = u.MFA.EnabledAt
		}
		out["recoveryLeft"] = left
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleMFASetup(w http.ResponseWriter, r *http.Request) {
	uid := currentSession(r).userID
	var en mfa.Enrolment
	err := s.st.Update(func(d *store.Data) error {
		u := d.UserByID(uid)
		if u == nil {
			return fail(http.StatusUnauthorized, "unauthorized")
		}
		var err error
		en, err = mfa.Begin(s.st.Key(), u, s.now())
		if errors.Is(err, mfa.ErrAlreadyOn) {
			return fail(http.StatusConflict, "mfa_already_enabled")
		}
		return err
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	code, err := qr.Encode(en.URI)
	if err != nil {
		writeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"secret": totp.Group(en.Secret), "uri": en.URI, "qr": code.DataURI()})
}

func (s *Server) handleMFAEnable(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if !decode(w, r, &in) {
		return
	}
	sess := currentSession(r)
	now := s.now()
	if s.pwLim.blocked("mfa:"+sess.userID, now) {
		writeErr(w, http.StatusTooManyRequests, "too_many_attempts")
		return
	}
	var codes []string
	err := s.st.Update(func(d *store.Data) error {
		u := d.UserByID(sess.userID)
		if u == nil {
			return fail(http.StatusUnauthorized, "unauthorized")
		}
		var err error
		codes, err = mfa.Confirm(s.st.Key(), u, in.Code, now)
		switch {
		case errors.Is(err, mfa.ErrBadCode):
			return fail(http.StatusBadRequest, "invalid_code")
		case errors.Is(err, mfa.ErrNoPending):
			return fail(http.StatusConflict, "no_mfa_setup")
		case err != nil:
			return err
		}
		// Second factor turned on: sign out the other browsers.
		kept := d.Sessions[:0]
		for _, se := range d.Sessions {
			if se.UserID != u.ID || se.Digest == sess.digest {
				kept = append(kept, se)
			}
		}
		d.Sessions = kept
		return nil
	})
	if err != nil {
		var ae *apiError
		if errors.As(err, &ae) && ae.reason == "invalid_code" {
			s.pwLim.hit("mfa:"+sess.userID, now)
		}
		writeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recoveryCodes": codes})
}

// reauth confirms a sensitive action with the password and, when enabled,
// the second factor. It returns "" or an API error code.
func (s *Server) reauth(uid, password, code string) (int, string) {
	now := s.now()
	if s.pwLim.blocked(uid, now) {
		return http.StatusTooManyRequests, "too_many_attempts"
	}
	var hash string
	var mfaOn bool
	s.st.Read(func(d *store.Data) {
		if u := d.UserByID(uid); u != nil {
			hash, mfaOn = u.PassHash, u.MFAOn()
		}
	})
	s.hashSem <- struct{}{}
	ok := hash != "" && len(password) <= auth.MaxPasswordLen && auth.VerifyPassword(hash, password)
	<-s.hashSem
	if !ok {
		s.pwLim.hit(uid, now)
		return http.StatusForbidden, "wrong_password"
	}
	if !mfaOn {
		return 0, ""
	}
	good := false
	err := s.st.Update(func(d *store.Data) error {
		u := d.UserByID(uid)
		if u != nil && mfa.Check(s.st.Key(), u, code, now) {
			good = true
			return nil
		}
		return fail(http.StatusForbidden, "invalid_code")
	})
	if good && err != nil {
		// Accepted but not recorded: refuse, or the code could be replayed.
		return http.StatusInternalServerError, "internal"
	}
	if !good {
		s.pwLim.hit(uid, now)
		return http.StatusForbidden, "invalid_code"
	}
	return 0, ""
}

type reauthInput struct {
	Password string `json:"password"`
	Code     string `json:"code"`
}

func (s *Server) handleMFADisable(w http.ResponseWriter, r *http.Request) {
	var in reauthInput
	if !decode(w, r, &in) {
		return
	}
	uid := currentSession(r).userID
	required := false
	s.st.Read(func(d *store.Data) {
		if u := d.UserByID(uid); u != nil {
			required = d.MFARequiredFor(u)
		}
	})
	if required {
		writeErr(w, http.StatusConflict, "mfa_required")
		return
	}
	if st, code := s.reauth(uid, in.Password, in.Code); code != "" {
		writeErr(w, st, code)
		return
	}
	err := s.st.Update(func(d *store.Data) error {
		if u := d.UserByID(uid); u != nil {
			u.MFA = nil
		}
		return nil
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMFARecovery(w http.ResponseWriter, r *http.Request) {
	var in reauthInput
	if !decode(w, r, &in) {
		return
	}
	uid := currentSession(r).userID
	if st, code := s.reauth(uid, in.Password, in.Code); code != "" {
		writeErr(w, st, code)
		return
	}
	var codes []string
	err := s.st.Update(func(d *store.Data) error {
		u := d.UserByID(uid)
		if u == nil {
			return fail(http.StatusUnauthorized, "unauthorized")
		}
		var err error
		codes, err = mfa.RegenerateRecovery(u)
		if err != nil {
			return fail(http.StatusConflict, "mfa_not_enabled")
		}
		return nil
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recoveryCodes": codes})
}

func (s *Server) handleAdminResetMFA(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	var in reauthInput
	if !decode(w, r, &in) {
		return
	}
	// Your own factor is changed from Settings (password + code required).
	if id == currentSession(r).userID {
		writeErr(w, http.StatusConflict, "cannot_reset_self")
		return
	}
	// Removing someone's second factor is as sensitive as removing your
	// own: the admin confirms with password and second factor.
	if st, code := s.reauth(currentSession(r).userID, in.Password, in.Code); code != "" {
		writeErr(w, st, code)
		return
	}
	err := s.st.Update(func(d *store.Data) error {
		u := d.UserByID(id)
		if u == nil {
			return fail(http.StatusNotFound, "not_found")
		}
		u.MFA = nil
		d.DropSessions(u.ID)
		// Account recovery: codes and links issued before it no longer work
		// (paired devices are kept; revoke them from the same page).
		d.DropPairingCodes(u.ID)
		return nil
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- sessions and devices ----

type sessionView struct {
	ID        string    `json:"id"`
	Current   bool      `json:"current"`
	CreatedAt time.Time `json:"createdAt"`
	LastSeen  time.Time `json:"lastSeen"`
	ExpiresAt time.Time `json:"expiresAt"`
	IP        string    `json:"ip"`
	UserAgent string    `json:"userAgent"`
}

type deviceView struct {
	ID        string    `json:"id"`
	Current   bool      `json:"current"`
	Name      string    `json:"name"`
	Platform  string    `json:"platform"`
	CreatedAt time.Time `json:"createdAt"`
	LastSeen  time.Time `json:"lastSeen"`
	LastIP    string    `json:"lastIp"`
	// PairedBy: username of the administrator who issued the code.
	PairedBy string `json:"pairedBy,omitempty"`
}

func (s *Server) accessOf(uid string, cur session) map[string]any {
	sessions := []sessionView{}
	devices := []deviceView{}
	invites := []inviteView{}
	now := s.now()
	s.st.Read(func(d *store.Data) {
		nameOf := func(id string) string {
			if id == "" {
				return ""
			}
			if u := d.UserByID(id); u != nil {
				return u.Username
			}
			return "?" // the administrator was deleted since
		}
		for _, se := range d.Sessions {
			if se.UserID == uid && now.Before(se.ExpiresAt) {
				sessions = append(sessions, sessionView{ID: se.ID, Current: se.ID == cur.sessionID && cur.sessionID != "",
					CreatedAt: se.CreatedAt, LastSeen: se.LastSeen, ExpiresAt: se.ExpiresAt, IP: se.IP, UserAgent: se.UserAgent})
			}
		}
		for _, dv := range d.Devices {
			if dv.UserID == uid {
				devices = append(devices, deviceView{ID: dv.ID, Current: dv.ID == cur.deviceID && cur.deviceID != "",
					Name: dv.Name, Platform: dv.Platform, CreatedAt: dv.CreatedAt, LastSeen: dv.LastSeen, LastIP: dv.LastIP,
					PairedBy: nameOf(dv.PairedBy)})
			}
		}
		for _, pc := range d.PairingCodes {
			if pc.UserID == uid && now.Before(pc.ExpiresAt) {
				invites = append(invites, inviteView{ID: pairing.ID(pc.Digest), Link: pc.Link, CreatedAt: pc.CreatedAt, ExpiresAt: pc.ExpiresAt,
					IssuedBy: nameOf(pc.IssuedBy)})
			}
		}
	})
	sort.Slice(invites, func(i, j int) bool { return invites[i].ExpiresAt.Before(invites[j].ExpiresAt) })
	sort.Slice(sessions, func(i, j int) bool { return sessions[i].LastSeen.After(sessions[j].LastSeen) })
	sort.Slice(devices, func(i, j int) bool { return devices[i].CreatedAt.Before(devices[j].CreatedAt) })
	return map[string]any{"sessions": sessions, "devices": devices, "invites": invites}
}

// inviteView is a pending pairing code or invite link (never the code itself).
type inviteView struct {
	ID        string    `json:"id"`
	Link      bool      `json:"link"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	IssuedBy  string    `json:"issuedBy,omitempty"`
}

func (s *Server) handleMyAccess(w http.ResponseWriter, r *http.Request) {
	sess := currentSession(r)
	writeJSON(w, http.StatusOK, s.accessOf(sess.userID, sess))
}

func (s *Server) handleUserAccess(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	writeJSON(w, http.StatusOK, s.accessOf(id, currentSession(r)))
}

func (s *Server) revokeSession(w http.ResponseWriter, uid, sid string) {
	if !validID(sid) {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	err := s.st.Update(func(d *store.Data) error {
		for i, se := range d.Sessions {
			if se.ID == sid && se.UserID == uid {
				d.Sessions = append(d.Sessions[:i:i], d.Sessions[i+1:]...)
				return nil
			}
		}
		return fail(http.StatusNotFound, "not_found")
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRevokeMySession(w http.ResponseWriter, r *http.Request) {
	s.revokeSession(w, currentSession(r).userID, r.PathValue("sid"))
}

func (s *Server) handleAdminRevokeSession(w http.ResponseWriter, r *http.Request) {
	s.revokeSession(w, r.PathValue("id"), r.PathValue("sid"))
}

func (s *Server) handleRevokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	sess := currentSession(r)
	err := s.st.Update(func(d *store.Data) error {
		kept := d.Sessions[:0]
		for _, se := range d.Sessions {
			if se.UserID != sess.userID || se.ID == sess.sessionID {
				kept = append(kept, se)
			}
		}
		d.Sessions = kept
		return nil
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) renameDevice(w http.ResponseWriter, r *http.Request, uid string) {
	did := r.PathValue("did")
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	name, ok := cleanText(in.Name, maxDisplayRunes, false)
	if !ok || !validID(did) {
		writeErr(w, http.StatusBadRequest, "invalid_name")
		return
	}
	err := s.st.Update(func(d *store.Data) error {
		for _, dv := range d.Devices {
			if dv.ID == did && dv.UserID == uid {
				dv.Name = name
				return nil
			}
		}
		return fail(http.StatusNotFound, "not_found")
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) revokeDevice(w http.ResponseWriter, uid, did string) {
	if !validID(did) {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	err := s.st.Update(func(d *store.Data) error {
		for i, dv := range d.Devices {
			if dv.ID == did && dv.UserID == uid {
				d.Devices = append(d.Devices[:i:i], d.Devices[i+1:]...)
				return nil
			}
		}
		return fail(http.StatusNotFound, "not_found")
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRenameMyDevice(w http.ResponseWriter, r *http.Request) {
	s.renameDevice(w, r, currentSession(r).userID)
}
func (s *Server) handleRevokeMyDevice(w http.ResponseWriter, r *http.Request) {
	s.revokeDevice(w, currentSession(r).userID, r.PathValue("did"))
}
func (s *Server) handleAdminRenameDevice(w http.ResponseWriter, r *http.Request) {
	s.renameDevice(w, r, r.PathValue("id"))
}
func (s *Server) handleAdminRevokeDevice(w http.ResponseWriter, r *http.Request) {
	s.revokeDevice(w, r.PathValue("id"), r.PathValue("did"))
}

// ---- pairing ----

// pairingInput: optional {"hours": 12|24|48|72} for a shareable invite link
// instead of the 10-minute QR code (no body = QR code, older clients). An
// administrator creating one for someone else also confirms with password
// and second factor.
type pairingInput struct {
	Hours    int    `json:"hours"`
	Password string `json:"password"`
	Code     string `json:"code"`
}

func (s *Server) handleNewPairing(w http.ResponseWriter, r *http.Request) {
	var in pairingInput
	if r.ContentLength != 0 && !decode(w, r, &in) {
		return
	}
	s.newPairing(w, currentSession(r).userID, "", in.Hours)
}

// handleAdminNewPairing: an administrator creates a QR code or a pairing
// link for another user (e.g. to set up a family member's phone). The
// resulting device appears in that user's own list and can be revoked there.
// It creates a credential for another account (possibly an administrator):
// the admin confirms with password and second factor, and the issuer is
// recorded on the code and on the device it pairs.
func (s *Server) handleAdminNewPairing(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in pairingInput
	if !decode(w, r, &in) {
		return
	}
	active, found := false, false
	if validID(id) {
		s.st.Read(func(d *store.Data) {
			if u := d.UserByID(id); u != nil {
				found, active = true, u.Active
			}
		})
	}
	if !found {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	if !active {
		writeErr(w, http.StatusConflict, "user_inactive")
		return
	}
	if in.Hours != 0 && !pairing.LinkHours[in.Hours] {
		writeErr(w, http.StatusBadRequest, "invalid_duration")
		return
	}
	me := currentSession(r).userID
	if st, code := s.reauth(me, in.Password, in.Code); code != "" {
		writeErr(w, st, code)
		return
	}
	issuer := me
	if id == me {
		issuer = ""
	}
	s.newPairing(w, id, issuer, in.Hours)
}

func (s *Server) handleAdminCancelPairing(w http.ResponseWriter, r *http.Request) {
	s.cancelPairing(w, r.PathValue("id"), r.PathValue("pid"))
}

// newPairing creates a pending code for uid (hours 0 = QR code) and answers
// with it. issuedBy is the administrator creating it for someone else.
func (s *Server) newPairing(w http.ResponseWriter, uid, issuedBy string, hours int) {
	ttl, link := pairing.TTL, false
	if hours != 0 {
		if !pairing.LinkHours[hours] {
			writeErr(w, http.StatusBadRequest, "invalid_duration")
			return
		}
		ttl, link = time.Duration(hours)*time.Hour, true
	}
	var server string
	s.st.Read(func(d *store.Data) { server = d.Settings.PublicURL })
	if server == "" {
		writeErr(w, http.StatusConflict, "public_url_missing")
		return
	}
	code, digest, err := pairing.New()
	if err != nil {
		writeFail(w, err)
		return
	}
	now := s.now()
	err = s.st.Update(func(d *store.Data) error {
		switch err := pairing.Add(d, uid, digest, now, ttl, link, issuedBy); {
		case errors.Is(err, pairing.ErrUser):
			return fail(http.StatusConflict, "user_inactive")
		case err != nil:
			return fail(http.StatusTooManyRequests, "too_many_pairing_codes")
		}
		return nil
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	uri := pairing.URI(server, code)
	img, err := qr.Encode(uri)
	if err != nil {
		writeFail(w, err)
		return
	}
	out := map[string]any{"id": pairing.ID(digest), "code": code, "server": server, "uri": uri,
		"qr": img.DataURI(), "expiresAt": now.Add(ttl)}
	if link {
		out["link"] = pairing.LinkURL(server, code)
	}
	writeJSON(w, http.StatusOK, out)
}

// handleCancelPairing removes one of the caller's pending codes or links.
func (s *Server) handleCancelPairing(w http.ResponseWriter, r *http.Request) {
	s.cancelPairing(w, currentSession(r).userID, r.PathValue("pid"))
}

func (s *Server) cancelPairing(w http.ResponseWriter, uid, id string) {
	if len(id) != 16 {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	err := s.st.Update(func(d *store.Data) error {
		if !pairing.Cancel(d, uid, id) {
			return fail(http.StatusNotFound, "not_found")
		}
		return nil
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handlePair exchanges a one-time pairing code for a device credential.
func (s *Server) handlePair(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code     string `json:"code"`
		Name     string `json:"name"`
		Platform string `json:"platform"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !s.secureTransport(r) {
		writeErr(w, http.StatusBadRequest, "https_required")
		return
	}
	now := s.now()
	ip := s.clientIP(r)
	if s.pairIPLim.blocked(ip, now) || s.globalLim.blocked("*", now) {
		w.Header().Set("Retry-After", "600")
		writeErr(w, http.StatusTooManyRequests, "too_many_attempts")
		return
	}
	s.pairIPLim.hit(ip, now)
	name, ok := cleanText(in.Name, maxDisplayRunes, false)
	if !ok {
		name = "Android"
	}
	platform := strings.ToLower(strings.TrimSpace(in.Platform))
	if platform != "android" {
		platform = "other"
	}
	digest := pairing.Digest(in.Code)
	token, tokDigest, err := auth.NewToken()
	if err != nil {
		writeFail(w, err)
		return
	}
	token = DeviceTokenPrefix + token
	tokDigest = auth.TokenDigest(token)
	var out fullUser
	var server, devID string
	err = s.st.Update(func(d *store.Data) error {
		if digest == "" {
			return fail(http.StatusUnauthorized, "invalid_pairing_code")
		}
		pc, ok := pairing.Take(d, digest, now)
		if !ok {
			return fail(http.StatusUnauthorized, "invalid_pairing_code")
		}
		uid := pc.UserID
		u := d.UserByID(uid)
		if u == nil || !u.Active {
			return fail(http.StatusUnauthorized, "invalid_pairing_code")
		}
		n := 0
		for _, dv := range d.Devices {
			if dv.UserID == uid {
				n++
			}
		}
		if n >= maxDevicesPerUser {
			return fail(http.StatusConflict, "too_many_devices")
		}
		devID = auth.NewID()
		d.Devices = append(d.Devices, &store.Device{ID: devID, UserID: uid, Name: name, Platform: platform,
			Digest: tokDigest, CreatedAt: now, LastSeen: now, LastIP: ip, PairedBy: pc.IssuedBy})
		out, server = toFull(u), d.Settings.PublicURL
		return nil
	})
	if err != nil {
		var ae *apiError
		if errors.As(err, &ae) && ae.reason == "invalid_pairing_code" {
			s.globalLim.hit("*", now)
		}
		writeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "deviceId": devID, "server": server, "user": out})
}

// ---- settings ----

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	var out store.Settings
	s.st.Read(func(d *store.Data) { out = d.Settings })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PublicURL   *string `json:"publicUrl"`
		RepoURL     *string `json:"repoUrl"`
		MFARequired *bool   `json:"mfaRequired"`
	}
	if !decode(w, r, &in) {
		return
	}
	var pub, repo string
	if in.PublicURL != nil && *in.PublicURL != "" {
		var ok bool
		if pub, ok = pairing.ValidServer(*in.PublicURL); !ok {
			writeErr(w, http.StatusBadRequest, "invalid_public_url")
			return
		}
	}
	if in.RepoURL != nil && *in.RepoURL != "" {
		var err error
		if repo, err = release.NormalizeRepoURL(*in.RepoURL); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid_repo_url")
			return
		}
	}
	uid := currentSession(r).userID
	var out store.Settings
	err := s.st.Update(func(d *store.Data) error {
		if in.PublicURL != nil {
			d.Settings.PublicURL = pub
		}
		if in.RepoURL != nil {
			d.Settings.RepoURL = repo
		}
		if in.MFARequired != nil {
			if *in.MFARequired {
				// Avoid locking every admin out at once: the admin who
				// turns it on must already use a second factor.
				if u := d.UserByID(uid); u == nil || !u.MFAOn() {
					return fail(http.StatusConflict, "enable_own_mfa_first")
				}
			}
			d.Settings.MFARequired = *in.MFARequired
		}
		out = d.Settings
		return nil
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
