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
	"net/http"
	"sort"
	"time"

	"github.com/Leproide/Hestia/server/internal/auth"
	"github.com/Leproide/Hestia/server/internal/store"
)

// ---- views ----

type publicUser struct {
	ID            string `json:"id"`
	Username      string `json:"username"`
	DisplayName   string `json:"displayName"`
	Color         string `json:"color"`
	AvatarVersion int64  `json:"avatarVersion"`
}

type fullUser struct {
	publicUser
	IsAdmin            bool       `json:"isAdmin"`
	Active             bool       `json:"active"`
	CanCreate          bool       `json:"canCreate"`
	CanShare           bool       `json:"canShare"`
	CanDeleteOthers    bool       `json:"canDeleteOthers"`
	MustChangePassword bool       `json:"mustChangePassword"`
	CreatedAt          time.Time  `json:"createdAt"`
	LastLogin          *time.Time `json:"lastLogin"`
	MFAEnabled         bool       `json:"mfaEnabled"`
	MFARequired        bool       `json:"mfaRequired"`
}

func toPublic(u *store.User) publicUser {
	return publicUser{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName,
		Color: u.Color, AvatarVersion: u.AvatarVersion}
}

func toFull(u *store.User) fullUser {
	f := fullUser{publicUser: toPublic(u), IsAdmin: u.IsAdmin, Active: u.Active,
		CanCreate: u.CanCreate, CanShare: u.CanShare, CanDeleteOthers: u.CanDeleteOthers,
		MustChangePassword: u.MustChangePassword, CreatedAt: u.CreatedAt,
		MFAEnabled: u.MFAOn(), MFARequired: u.MFARequired}
	if !u.LastLogin.IsZero() {
		t := u.LastLogin
		f.LastLogin = &t
	}
	return f
}

// ---- session endpoints ----

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Web      bool   `json:"web"` // web UI: session in an HttpOnly cookie
	}
	if !decode(w, r, &in) {
		return
	}
	// Apps no longer sign in with a password: they pair with a one-time
	// code and get a device credential (so a password alone never
	// bypasses the second factor).
	if !in.Web {
		writeErr(w, http.StatusBadRequest, "pairing_required")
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
	name, okName := normUsername(in.Username)
	pair := name + "|" + ip
	if s.ipLim.blocked(ip, now) || s.globalLim.blocked("*", now) ||
		(okName && (s.pairLim.blocked(pair, now) || s.userLim.blocked(name, now))) {
		w.Header().Set("Retry-After", "900")
		writeErr(w, http.StatusTooManyRequests, "too_many_attempts")
		return
	}
	s.ipLim.hit(ip, now)
	if len(in.Password) > auth.MaxPasswordLen {
		writeErr(w, http.StatusUnauthorized, "invalid_credentials")
		return
	}

	var hash, uid string
	var active, mfaOn bool
	if okName {
		s.st.Read(func(d *store.Data) {
			if u := d.UserByName(name); u != nil {
				hash, uid, active, mfaOn = u.PassHash, u.ID, u.Active, u.MFAOn()
			}
		})
	}

	// Bound concurrent PBKDF2 work so a login flood cannot starve the CPU.
	select {
	case s.hashSem <- struct{}{}:
	case <-r.Context().Done():
		return
	}
	ok := false
	if hash != "" {
		ok = auth.VerifyPassword(hash, in.Password)
	} else {
		auth.BurnTime(in.Password)
	}
	<-s.hashSem

	if !ok || !active {
		s.globalLim.hit("*", now)
		if okName {
			s.pairLim.hit(pair, now)
		}
		// Only real accounts are counted, so random usernames cannot
		// fill the table; the response is identical either way.
		if hash != "" {
			s.userLim.hit(name, now)
		}
		writeErr(w, http.StatusUnauthorized, "invalid_credentials")
		return
	}
	s.pairLim.reset(pair)
	if mfaOn {
		// Password accepted: the session is created only after the
		// second factor (POST /api/login/mfa with this ticket).
		ticket, err := s.tickets.issue(uid, hash, now)
		if err != nil {
			writeErr(w, http.StatusServiceUnavailable, "busy")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"mfaRequired": true, "ticket": ticket})
		return
	}
	s.startSession(w, r, uid, hash, false)
}

// startSession creates a web session for uid and sets the cookie. The
// password hash that was verified and the second-factor result are checked
// again inside the transaction: a password reset or a second factor turned
// on while the (slow) password check ran must not yield a session.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, uid, verifiedHash string, mfaPassed bool) {
	now := s.now()
	token, digest, err := auth.NewToken()
	if err != nil {
		writeFail(w, err)
		return
	}
	var out fullUser
	expires := now.Add(s.cfg.SessionTTL)
	ua := r.UserAgent()
	if len(ua) > 160 {
		ua = ua[:160]
	}
	ua, _ = cleanText(ua, 160, false)
	err = s.st.Update(func(d *store.Data) error {
		u := d.UserByID(uid)
		if u == nil || !u.Active || u.PassHash != verifiedHash || (u.MFAOn() && !mfaPassed) {
			return fail(http.StatusUnauthorized, "invalid_credentials")
		}
		u.LastLogin = now
		// Cap sessions per user: drop the oldest ones.
		var mine []*store.Session
		for _, se := range d.Sessions {
			if se.UserID == uid {
				mine = append(mine, se)
			}
		}
		if len(mine) >= maxSessionsPerUser {
			sort.Slice(mine, func(i, j int) bool { return mine[i].CreatedAt.Before(mine[j].CreatedAt) })
			drop := map[string]bool{}
			for _, se := range mine[:len(mine)-maxSessionsPerUser+1] {
				drop[se.Digest] = true
			}
			kept := d.Sessions[:0]
			for _, se := range d.Sessions {
				if !drop[se.Digest] {
					kept = append(kept, se)
				}
			}
			d.Sessions = kept
		}
		d.Sessions = append(d.Sessions, &store.Session{ID: auth.NewID(), Digest: digest, UserID: uid,
			CreatedAt: now, ExpiresAt: expires, LastSeen: now, IP: s.clientIP(r), UserAgent: ua})
		out = toFull(u)
		return nil
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	setSessionCookie(w, token, expires)
	writeJSON(w, http.StatusOK, map[string]any{"expiresAt": expires, "user": out})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	sess := currentSession(r)
	digest := sess.digest
	if sess.cookie {
		clearSessionCookie(w)
	}
	err := s.st.Update(func(d *store.Data) error {
		if sess.deviceID != "" {
			// Logging out from the app unpairs that device.
			kept := d.Devices[:0]
			for _, dv := range d.Devices {
				if dv.ID != sess.deviceID {
					kept = append(kept, dv)
				}
			}
			d.Devices = kept
			return nil
		}
		kept := d.Sessions[:0]
		for _, se := range d.Sessions {
			if se.Digest != digest {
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

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	uid := currentSession(r).userID
	var out struct {
		fullUser
		MFASetupRequired bool   `json:"mfaSetupRequired"`
		Client           string `json:"client"` // "web" | "device"
	}
	found := false
	s.st.Read(func(d *store.Data) {
		if u := d.UserByID(uid); u != nil {
			out.fullUser, found = toFull(u), true
			out.MFASetupRequired = d.MFARequiredFor(u) && !u.MFAOn()
		}
	})
	if !found {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	out.Client = "web"
	if currentSession(r).deviceID != "" {
		out.Client = "device"
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !decode(w, r, &in) {
		return
	}
	sess := currentSession(r)
	now := s.now()
	if s.pwLim.blocked(sess.userID, now) {
		writeErr(w, http.StatusTooManyRequests, "too_many_attempts")
		return
	}
	if err := auth.ValidatePassword(in.New); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.New == in.Current {
		writeErr(w, http.StatusBadRequest, "password_unchanged")
		return
	}
	var hash string
	s.st.Read(func(d *store.Data) {
		if u := d.UserByID(sess.userID); u != nil {
			hash = u.PassHash
		}
	})
	if hash == "" {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	s.hashSem <- struct{}{}
	ok := len(in.Current) <= auth.MaxPasswordLen && auth.VerifyPassword(hash, in.Current)
	var newHash string
	var herr error
	if ok {
		newHash, herr = auth.HashPassword(in.New)
	}
	<-s.hashSem
	if !ok {
		s.pwLim.hit(sess.userID, now)
		writeErr(w, http.StatusForbidden, "wrong_password")
		return
	}
	if herr != nil {
		writeFail(w, herr)
		return
	}
	err := s.st.Update(func(d *store.Data) error {
		u := d.UserByID(sess.userID)
		if u == nil {
			return fail(http.StatusUnauthorized, "unauthorized")
		}
		// An admin reset (or another change) that happened while the
		// current password was being checked wins: do not undo it.
		if u.PassHash != hash {
			return fail(http.StatusConflict, "password_changed_meanwhile")
		}
		u.PassHash = newHash
		u.MustChangePassword = false
		// Sign out every other device; keep the current session.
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
		writeFail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleDirectory lists active users for the sharing picker.
func (s *Server) handleDirectory(w http.ResponseWriter, r *http.Request) {
	uid := currentSession(r).userID
	var out []publicUser
	allowed := false
	s.st.Read(func(d *store.Data) {
		me := d.UserByID(uid)
		allowed = me != nil && (me.IsAdmin || me.CanShare)
		if !allowed {
			return
		}
		for _, u := range d.Users {
			if u.Active {
				out = append(out, toPublic(u))
			}
		}
	})
	if !allowed {
		writeErr(w, http.StatusForbidden, "forbidden")
		return
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DisplayName < out[j].DisplayName })
	if out == nil {
		out = []publicUser{}
	}
	writeJSONCached(w, r, out)
}

// ---- admin endpoints ----

func (s *Server) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	var out []fullUser
	s.st.Read(func(d *store.Data) {
		for _, u := range d.Users {
			out = append(out, toFull(u))
		}
	})
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsAdmin != out[j].IsAdmin {
			return out[i].IsAdmin
		}
		return out[i].DisplayName < out[j].DisplayName
	})
	if out == nil {
		out = []fullUser{}
	}
	writeJSONCached(w, r, out)
}

type userInput struct {
	Username           *string `json:"username"`
	DisplayName        *string `json:"displayName"`
	Password           *string `json:"password"`
	IsAdmin            *bool   `json:"isAdmin"`
	Active             *bool   `json:"active"`
	CanCreate          *bool   `json:"canCreate"`
	CanShare           *bool   `json:"canShare"`
	CanDeleteOthers    *bool   `json:"canDeleteOthers"`
	MustChangePassword *bool   `json:"mustChangePassword"`
	Color              *string `json:"color"`
	MFARequired        *bool   `json:"mfaRequired"`
}

func (s *Server) handleAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	var in userInput
	if !decode(w, r, &in) {
		return
	}
	if in.Username == nil || in.Password == nil {
		writeErr(w, http.StatusBadRequest, "missing_fields")
		return
	}
	name, ok := normUsername(*in.Username)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid_username")
		return
	}
	display := name
	if in.DisplayName != nil {
		if display, ok = cleanText(*in.DisplayName, maxDisplayRunes, false); !ok {
			writeErr(w, http.StatusBadRequest, "invalid_display_name")
			return
		}
	}
	if err := auth.ValidatePassword(*in.Password); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.Color != nil && !validUserColor(*in.Color) {
		writeErr(w, http.StatusBadRequest, "invalid_color")
		return
	}
	s.hashSem <- struct{}{}
	hash, err := auth.HashPassword(*in.Password)
	<-s.hashSem
	if err != nil {
		writeFail(w, err)
		return
	}
	b := func(p *bool, def bool) bool {
		if p == nil {
			return def
		}
		return *p
	}
	u := &store.User{
		ID: auth.NewID(), Username: name, DisplayName: display, PassHash: hash,
		IsAdmin: b(in.IsAdmin, false), Active: b(in.Active, true),
		CanCreate: b(in.CanCreate, true), CanShare: b(in.CanShare, true),
		CanDeleteOthers:    b(in.CanDeleteOthers, false),
		MustChangePassword: b(in.MustChangePassword, true), CreatedAt: s.now(), MFARequired: b(in.MFARequired, false),
	}
	err = s.st.Update(func(d *store.Data) error {
		if len(d.Users) >= maxUsers {
			return fail(http.StatusConflict, "too_many_users")
		}
		if d.UserByName(name) != nil {
			return fail(http.StatusConflict, "username_taken")
		}
		if in.Color != nil {
			u.Color = *in.Color
		} else {
			u.Color = leastUsedColor(d)
		}
		d.Users = append(d.Users, u)
		return nil
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toFull(u))
}

func (s *Server) handleAdminPatchUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	var in userInput
	if !decode(w, r, &in) {
		return
	}
	var name, display, newHash string
	var ok bool
	if in.Username != nil {
		if name, ok = normUsername(*in.Username); !ok {
			writeErr(w, http.StatusBadRequest, "invalid_username")
			return
		}
	}
	if in.DisplayName != nil {
		if display, ok = cleanText(*in.DisplayName, maxDisplayRunes, false); !ok {
			writeErr(w, http.StatusBadRequest, "invalid_display_name")
			return
		}
	}
	if in.Color != nil && !validUserColor(*in.Color) {
		writeErr(w, http.StatusBadRequest, "invalid_color")
		return
	}
	if in.Password != nil {
		if err := auth.ValidatePassword(*in.Password); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		s.hashSem <- struct{}{}
		h, err := auth.HashPassword(*in.Password)
		<-s.hashSem
		if err != nil {
			writeFail(w, err)
			return
		}
		newHash = h
	}
	me := currentSession(r).userID
	var out fullUser
	err := s.st.Update(func(d *store.Data) error {
		u := d.UserByID(id)
		if u == nil {
			return fail(http.StatusNotFound, "not_found")
		}
		revoke := false
		if in.Username != nil && name != u.Username {
			if d.UserByName(name) != nil {
				return fail(http.StatusConflict, "username_taken")
			}
			u.Username = name
		}
		if in.DisplayName != nil {
			u.DisplayName = display
		}
		if newHash != "" {
			u.PassHash = newHash
			revoke = true
		}
		if in.IsAdmin != nil && *in.IsAdmin != u.IsAdmin {
			if !*in.IsAdmin && u.Active && d.ActiveAdmins() <= 1 {
				return fail(http.StatusConflict, "last_admin")
			}
			u.IsAdmin = *in.IsAdmin
			revoke = revoke || u.ID != me
		}
		if in.Active != nil && *in.Active != u.Active {
			if !*in.Active {
				if u.ID == me {
					return fail(http.StatusConflict, "cannot_disable_self")
				}
				if u.IsAdmin && d.ActiveAdmins() <= 1 {
					return fail(http.StatusConflict, "last_admin")
				}
				revoke = true
			}
			u.Active = *in.Active
		}
		if in.CanCreate != nil {
			u.CanCreate = *in.CanCreate
		}
		if in.CanShare != nil {
			u.CanShare = *in.CanShare
		}
		if in.CanDeleteOthers != nil {
			u.CanDeleteOthers = *in.CanDeleteOthers
		}
		if in.MustChangePassword != nil {
			u.MustChangePassword = *in.MustChangePassword
		}
		if in.Color != nil {
			u.Color = *in.Color
		}
		if in.MFARequired != nil {
			u.MFARequired = *in.MFARequired
		}
		if revoke {
			d.DropSessions(u.ID)
		}
		if newHash != "" {
			// Password reset: pending pairing codes and links issued before
			// it no longer work (paired devices are kept).
			d.DropPairingCodes(u.ID)
		}
		if !u.Active {
			// Disabling revokes every paired app immediately.
			d.DropDevices(u.ID)
		}
		out = toFull(u)
		return nil
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// handleAdminDeleteUser removes the account, its sessions and the lists it
// owns, and removes it from the visibility of other lists.
func (s *Server) handleAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	me := currentSession(r).userID
	now := s.now()
	err := s.st.Update(func(d *store.Data) error {
		u := d.UserByID(id)
		if u == nil {
			return fail(http.StatusNotFound, "not_found")
		}
		if u.ID == me {
			return fail(http.StatusConflict, "cannot_delete_self")
		}
		if u.IsAdmin && u.Active && d.ActiveAdmins() <= 1 {
			return fail(http.StatusConflict, "last_admin")
		}
		users := d.Users[:0]
		for _, x := range d.Users {
			if x.ID != id {
				users = append(users, x)
			}
		}
		d.Users = users
		d.DropSessions(id)
		d.DropDevices(id)
		if err := s.st.RemoveAvatar(id); err != nil {
			return err
		}
		lists := d.Lists[:0]
		for _, l := range d.Lists {
			if l.OwnerID == id {
				continue
			}
			vis := l.VisibleTo[:0]
			changed := false
			for _, v := range l.VisibleTo {
				if v == id {
					changed = true
					continue
				}
				vis = append(vis, v)
			}
			l.VisibleTo = vis
			if changed {
				l.Touch(now)
			}
			lists = append(lists, l)
		}
		d.Lists = lists
		return nil
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
