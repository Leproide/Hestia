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

// Package store keeps all application state in memory and persists it to a
// single JSON file with atomic replace (write temp + fsync + rename).
//
// The data set of a household list app is tiny, so a JSON file is simpler and
// safer to operate than a database. An exclusive flock on "<file>.lock"
// guarantees that only one process (server or admin CLI) owns the file.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Leproide/Hestia/server/internal/secret"
	"github.com/Leproide/Hestia/server/internal/version"
)

// SchemaVersion is the data file layout written by this build. Older files
// are migrated on Open (see migrate.go); newer ones are refused.
const SchemaVersion = version.Schema

const schemaVersion = SchemaVersion

// MaxDataBytes caps the serialized state. Every mutation rewrites the whole
// file, so an unbounded file would let one user exhaust memory, disk and I/O.
const MaxDataBytes = 32 << 20

// User is an account. PassHash never leaves the server.
type User struct {
	ID                 string    `json:"id"`
	Username           string    `json:"username"`
	DisplayName        string    `json:"displayName"`
	PassHash           string    `json:"passHash"`
	IsAdmin            bool      `json:"isAdmin"`
	Active             bool      `json:"active"`
	CanCreate          bool      `json:"canCreate"`
	CanShare           bool      `json:"canShare"`
	CanDeleteOthers    bool      `json:"canDeleteOthers"`
	MustChangePassword bool      `json:"mustChangePassword"`
	CreatedAt          time.Time `json:"createdAt"`
	LastLogin          time.Time `json:"lastLogin,omitzero"`
	// Color is a palette key chosen by the user or the admin.
	Color string `json:"color,omitempty"`
	// AvatarVersion is 0 when there is no avatar, otherwise the upload time
	// in milliseconds (used by clients as a cache key).
	AvatarVersion int64 `json:"avatarVersion,omitempty"`
	// Personal home screen: list order and favourite lists (ids).
	ListOrder []string `json:"listOrder,omitempty"`
	Favorites []string `json:"favorites,omitempty"`
	// MFARequired forces this user to use a second factor on the web UI
	// (in addition to the instance-wide setting).
	MFARequired bool `json:"mfaRequired,omitempty"`
	MFA         *MFA `json:"mfa,omitempty"`
}

// MFA is the TOTP state of a user. Secrets are sealed with the master key.
type MFA struct {
	Enabled    bool      `json:"enabled"`
	SecretEnc  string    `json:"secretEnc,omitempty"`
	EnabledAt  time.Time `json:"enabledAt,omitzero"`
	LastStep   int64     `json:"lastStep,omitempty"`
	PendingEnc string    `json:"pendingEnc,omitempty"` // enrolment not yet confirmed
	PendingAt  time.Time `json:"pendingAt,omitzero"`
	// Recovery holds SHA-256 digests of unused one-time recovery codes.
	Recovery []string `json:"recovery,omitempty"`
}

// MFAOn reports whether the user has a confirmed second factor.
func (u *User) MFAOn() bool { return u.MFA != nil && u.MFA.Enabled && u.MFA.SecretEnc != "" }

// IsFavorite reports whether listID is one of the user's favourites.
func (u *User) IsFavorite(listID string) bool {
	for _, id := range u.Favorites {
		if id == listID {
			return true
		}
	}
	return false
}

// ForgetList removes a list from the user's order and favourites.
func (u *User) ForgetList(listID string) {
	u.ListOrder = without(u.ListOrder, listID)
	u.Favorites = without(u.Favorites, listID)
}

func without(ids []string, id string) []string {
	out := ids[:0]
	for _, x := range ids {
		if x != id {
			out = append(out, x)
		}
	}
	return out
}

// Session is a web UI login, stored only as the SHA-256 digest of its token.
type Session struct {
	ID        string    `json:"id"` // public id used to list and revoke
	Digest    string    `json:"digest"`
	UserID    string    `json:"userId"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	LastSeen  time.Time `json:"lastSeen,omitzero"`
	IP        string    `json:"ip,omitempty"`
	UserAgent string    `json:"userAgent,omitempty"`
}

// Device is a paired Android app with its own API credential (digest only).
type Device struct {
	ID        string    `json:"id"`
	UserID    string    `json:"userId"`
	Name      string    `json:"name"`
	Platform  string    `json:"platform,omitempty"`
	Digest    string    `json:"digest"`
	CreatedAt time.Time `json:"createdAt"`
	LastSeen  time.Time `json:"lastSeen,omitzero"`
	LastIP    string    `json:"lastIp,omitempty"`
	// PairedBy is the administrator who issued the pairing code, when it
	// was created for this user by someone else.
	PairedBy string `json:"pairedBy,omitempty"`
}

// Settings are instance-wide options edited by administrators.
type Settings struct {
	// PublicURL is the https:// address put in pairing QR codes.
	PublicURL string `json:"publicUrl,omitempty"`
	// RepoURL enables the update check (GitHub / Gitea / Forgejo releases).
	RepoURL string `json:"repoUrl,omitempty"`
	// MFARequired forces a second factor for every web login.
	MFARequired bool `json:"mfaRequired,omitempty"`
}

// Item is a list entry: a checkbox or a free-text note.
type Item struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"` // "check" | "note"
	Text      string    `json:"text"`
	Done      bool      `json:"done"`
	DoneBy    string    `json:"doneBy,omitempty"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// List is a shared list. VisibleTo never contains the owner.
type List struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Color     string    `json:"color"`
	OwnerID   string    `json:"ownerId"`
	VisibleTo []string  `json:"visibleTo"`
	Items     []*Item   `json:"items"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Data is the whole persisted state.
type Data struct {
	Schema   int        `json:"schema"`
	Users    []*User    `json:"users"`
	Sessions []*Session `json:"sessions"`
	Lists    []*List    `json:"lists"`
	Devices  []*Device  `json:"devices"`
	Settings Settings   `json:"settings"`
	// PairingCodes are pending one-time device pairing codes (digests).
	PairingCodes []*PairingCode `json:"pairingCodes,omitempty"`
}

// PairingCode is a short-lived, single-use code that lets an app obtain a
// device credential for UserID. Only its SHA-256 digest is stored.
type PairingCode struct {
	Digest    string    `json:"digest"`
	UserID    string    `json:"userId"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	// Link marks a code created as a shareable invite link (longer life).
	Link bool `json:"link,omitempty"`
	// IssuedBy is the administrator who created it for another user.
	IssuedBy string `json:"issuedBy,omitempty"`
}

// Store guards Data with a RWMutex and persists every mutation.
type Store struct {
	mu       sync.RWMutex
	path     string
	lockFile *os.File
	data     *Data
	lastGood []byte
	key      secret.Key
	ownLock  bool

	// Change notification for long-polling clients: rev changes after every
	// persisted Update and the "changed" channel is closed (then replaced).
	// rev starts from the clock (ms, JSON-safe) so it does not repeat across restarts.
	rev     int64
	changed chan struct{}
}

// ErrLocked is returned when another process holds the data file.
var ErrLocked = errors.New("data file is in use by another process (stop the service first)")

// ErrTooLarge is returned when a change would exceed MaxDataBytes.
var ErrTooLarge = errors.New("data file size limit reached")

// Open loads (or initialises) the data file and takes an exclusive lock.
func Open(path string) (*Store, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	lf, err := OpenLock(path)
	if err != nil {
		return nil, err
	}
	return open(path, lf, true)
}

// OpenLock takes the exclusive lock of a data file ("<path>.lock").
func OpenLock(path string) (*os.File, error) {
	lf, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open lock: %w", err)
	}
	if err := syscall.Flock(int(lf.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lf.Close()
		return nil, ErrLocked
	}
	return lf, nil
}

// OpenHeld opens the store under a lock the caller already holds (from
// OpenLock) and keeps holding after Close (CLI import: the lock must not
// be released between replacing the files and loading them).
func OpenHeld(path string, lock *os.File) (*Store, error) {
	return open(path, lock, false)
}

func open(path string, lf *os.File, ownLock bool) (*Store, error) {
	dir := filepath.Dir(path)
	s := &Store{path: path, lockFile: lf, ownLock: ownLock, rev: time.Now().UnixMilli(), changed: make(chan struct{})}

	raw, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		s.data = &Data{Schema: schemaVersion}
		if err := s.persistLocked(); err != nil {
			s.Close()
			return nil, err
		}
	case err != nil:
		s.Close()
		return nil, fmt.Errorf("read data: %w", err)
	default:
		migrated, from, err := Migrate(raw)
		if err != nil {
			s.Close()
			return nil, fmt.Errorf("data file %s: %w", path, err)
		}
		d := &Data{}
		if err := json.Unmarshal(migrated, d); err != nil {
			s.Close()
			return nil, fmt.Errorf("parse data file %s: %w", path, err)
		}
		s.data = d
		s.lastGood = raw
		if from != schemaVersion {
			// Keep the pre-migration file, then write the new layout in
			// one atomic replace: a crash leaves either the old or the
			// new file, never a half-migrated one.
			if err := os.WriteFile(fmt.Sprintf("%s.schema%d.bak", path, from), raw, 0o600); err != nil {
				s.Close()
				return nil, fmt.Errorf("keep pre-migration copy: %w", err)
			}
			if err := s.persistLocked(); err != nil {
				s.Close()
				return nil, fmt.Errorf("write migrated data: %w", err)
			}
		}
	}
	key, _, err := secret.LoadOrCreate(filepath.Join(dir, "master.key"))
	if err != nil {
		s.Close()
		return nil, fmt.Errorf("master key: %w", err)
	}
	s.key = key
	return s, nil
}

// Key returns the instance master key.
func (s *Store) Key() secret.Key { return s.key }

// Path returns the data file path; Dir its directory.
func (s *Store) Path() string { return s.path }
func (s *Store) Dir() string  { return filepath.Dir(s.path) }

// Snapshot returns the current data serialised (consistent copy).
func (s *Store) Snapshot() ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return json.Marshal(s.data)
}

// Close releases the lock.
func (s *Store) Close() {
	if !s.ownLock {
		s.lockFile = nil
		return
	}
	if s.lockFile != nil {
		_ = syscall.Flock(int(s.lockFile.Fd()), syscall.LOCK_UN)
		_ = s.lockFile.Close()
		s.lockFile = nil
	}
}

// Read runs fn with a read lock. fn must not keep references after returning.
func (s *Store) Read(fn func(d *Data)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.data)
}

// Update runs fn with the write lock and persists the result if fn returns
// nil. If fn fails or persisting fails, the in-memory state is rolled back
// to the last successfully written version.
func (s *Store) Update(fn func(d *Data) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(s.data); err != nil {
		s.rollbackLocked()
		return err
	}
	if err := s.persistLocked(); err != nil {
		s.rollbackLocked()
		return fmt.Errorf("persist: %w", err)
	}
	s.rev++
	close(s.changed)
	s.changed = make(chan struct{})
	return nil
}

// Revision returns the current change counter.
func (s *Store) Revision() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.rev
}

// WaitChange blocks until the revision differs from since, the timeout
// expires or ctx is done, then returns the current revision.
func (s *Store) WaitChange(ctx context.Context, since int64, timeout time.Duration) int64 {
	s.mu.RLock()
	rev, ch := s.rev, s.changed
	s.mu.RUnlock()
	if rev != since {
		return rev
	}
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case <-ch:
	case <-t.C:
	case <-ctx.Done():
	}
	return s.Revision()
}

// UpdateVolatile mutates in memory without forcing a write (used for cheap
// housekeeping such as dropping expired sessions); the change is persisted
// with the next regular Update.
func (s *Store) UpdateVolatile(fn func(d *Data)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s.data)
}

func (s *Store) rollbackLocked() {
	if s.lastGood == nil {
		s.data = &Data{Schema: schemaVersion}
		return
	}
	d := &Data{}
	if err := json.Unmarshal(s.lastGood, d); err == nil {
		s.data = d
	}
}

func (s *Store) persistLocked() error {
	raw, err := json.Marshal(s.data)
	if err != nil {
		return err
	}
	if len(raw) > MaxDataBytes {
		return ErrTooLarge
	}
	dir := filepath.Dir(s.path)
	tmp, err := os.CreateTemp(dir, ".hestia-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		cleanup()
		return err
	}
	if df, err := os.Open(dir); err == nil {
		_ = df.Sync()
		df.Close()
	}
	s.lastGood = raw
	return nil
}

// ---- avatars ----
//
// Avatars are small JPEG files kept next to the data file, in
// "<dir>/avatars/<userID>.jpg", so that data.json stays small.

func (s *Store) avatarDir() string { return filepath.Join(filepath.Dir(s.path), "avatars") }

// AvatarPath returns the file path of a user's avatar. The id must already
// be validated as hex (no path separators).
func (s *Store) AvatarPath(userID string) string {
	return filepath.Join(s.avatarDir(), userID+".jpg")
}

// WriteAvatar stores an avatar atomically (temp file + fsync + rename).
func (s *Store) WriteAvatar(userID string, data []byte) error {
	dir := s.avatarDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".avatar-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, s.AvatarPath(userID)); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// RemoveAvatar deletes a user's avatar file (missing file is not an error).
func (s *Store) RemoveAvatar(userID string) error {
	err := os.Remove(s.AvatarPath(userID))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// ---- lookup helpers (call with a lock held) ----

// UserByID returns the user or nil.
func (d *Data) UserByID(id string) *User {
	for _, u := range d.Users {
		if u.ID == id {
			return u
		}
	}
	return nil
}

// usernameRe is the only accepted form of a username (lower case, as the
// login normalises it before an exact match).
var usernameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,31}$`)

// NormUsername lower-cases and trims s and reports whether the result is a
// valid username. Shared by the API, the console commands and the import
// check, so a stored name is always one the login can reach.
func NormUsername(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	return s, usernameRe.MatchString(s)
}

// CheckWritable reports whether d can be saved: the serialized state must
// fit MaxDataBytes (with room for the colours the service assigns at start).
func CheckWritable(d *Data) error {
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if len(raw)+16*len(d.Users) > MaxDataBytes {
		return fmt.Errorf("%w: %d bytes, the limit is %d", ErrTooLarge, len(raw), MaxDataBytes)
	}
	return nil
}

// UserByName returns the user with that (already normalised) username or nil.
func (d *Data) UserByName(name string) *User {
	for _, u := range d.Users {
		if u.Username == name {
			return u
		}
	}
	return nil
}

// ListByID returns the list or nil.
func (d *Data) ListByID(id string) *List {
	for _, l := range d.Lists {
		if l.ID == id {
			return l
		}
	}
	return nil
}

// ActiveAdmins counts active administrators.
func (d *Data) ActiveAdmins() int {
	n := 0
	for _, u := range d.Users {
		if u.IsAdmin && u.Active {
			n++
		}
	}
	return n
}

// DropSessions removes every session of a user.
func (d *Data) DropSessions(userID string) {
	out := d.Sessions[:0]
	for _, s := range d.Sessions {
		if s.UserID != userID {
			out = append(out, s)
		}
	}
	d.Sessions = out
}

// DropDevices removes every paired device and pending pairing code of a user.
func (d *Data) DropDevices(userID string) {
	out := d.Devices[:0]
	for _, x := range d.Devices {
		if x.UserID != userID {
			out = append(out, x)
		}
	}
	d.Devices = out
	d.DropPairingCodes(userID)
}

// DropPairingCodes removes the pending pairing codes and links of a user
// (already paired devices are kept).
func (d *Data) DropPairingCodes(userID string) {
	pc := d.PairingCodes[:0]
	for _, x := range d.PairingCodes {
		if x.UserID != userID {
			pc = append(pc, x)
		}
	}
	d.PairingCodes = pc
}

// MFARequiredFor reports whether u must use a second factor on the web UI.
func (d *Data) MFARequiredFor(u *User) bool { return d.Settings.MFARequired || u.MFARequired }

// CanSee reports whether user u may access list l.
func (l *List) CanSee(userID string) bool {
	if l.OwnerID == userID {
		return true
	}
	for _, id := range l.VisibleTo {
		if id == userID {
			return true
		}
	}
	return false
}

// Touch bumps version and timestamp after a change.
func (l *List) Touch(now time.Time) {
	l.Version++
	l.UpdatedAt = now
}

// Validate checks the invariants the server relies on (used before an
// imported data set replaces the current one).
func (d *Data) Validate() error {
	hexID := func(s string) bool {
		if len(s) != 32 {
			return false
		}
		for _, c := range s {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
				return false
			}
		}
		return true
	}
	if d.Schema != SchemaVersion {
		return fmt.Errorf("schema %d, expected %d", d.Schema, SchemaVersion)
	}
	users := map[string]bool{}
	names := map[string]bool{}
	admins := 0
	for _, u := range d.Users {
		if u == nil || !hexID(u.ID) || u.Username == "" || users[u.ID] || names[u.Username] || u.PassHash == "" {
			return errors.New("invalid or duplicate user")
		}
		users[u.ID], names[u.Username] = true, true
		if u.IsAdmin && u.Active {
			admins++
		}
		if u.MFA != nil && u.MFA.Enabled && u.MFA.SecretEnc == "" {
			return fmt.Errorf("user %s: second factor without secret", u.Username)
		}
	}
	if admins == 0 {
		return errors.New("no active administrator")
	}
	lists := map[string]bool{}
	for _, l := range d.Lists {
		if l == nil || !hexID(l.ID) || lists[l.ID] || !users[l.OwnerID] {
			return errors.New("invalid or orphan list")
		}
		lists[l.ID] = true
		for _, v := range l.VisibleTo {
			if !users[v] {
				return fmt.Errorf("list %s visible to an unknown user", l.ID)
			}
		}
		items := map[string]bool{}
		for _, it := range l.Items {
			if it == nil || it.ID == "" || items[it.ID] || (it.Kind != "check" && it.Kind != "note") {
				return fmt.Errorf("list %s: invalid item", l.ID)
			}
			items[it.ID] = true
		}
	}
	for _, se := range d.Sessions {
		if se == nil || !users[se.UserID] || se.Digest == "" {
			return errors.New("invalid session")
		}
	}
	for _, dv := range d.Devices {
		if dv == nil || !users[dv.UserID] || dv.Digest == "" || !hexID(dv.ID) {
			return errors.New("invalid device")
		}
	}
	for _, pc := range d.PairingCodes {
		if pc == nil || !users[pc.UserID] {
			return errors.New("invalid pairing code")
		}
	}
	return nil
}
