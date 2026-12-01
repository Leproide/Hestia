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
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/Leproide/Hestia/server/internal/archive"
	"github.com/Leproide/Hestia/server/internal/ops"
	"github.com/Leproide/Hestia/server/internal/release"
	"github.com/Leproide/Hestia/server/internal/store"
	"github.com/Leproide/Hestia/server/internal/version"
)

func (s *Server) systemRoutes() {
	m := s.mux
	adm := func(h http.HandlerFunc) http.HandlerFunc { return s.authed(s.admin(webOnly(s.withOps(h))), false) }
	m.HandleFunc("GET /api/admin/system", adm(s.handleSystem))
	m.HandleFunc("POST /api/admin/update/check", adm(s.handleUpdateCheck))
	m.HandleFunc("POST /api/admin/update/upload", adm(s.handleUpdateUpload))
	m.HandleFunc("POST /api/admin/update/install", adm(s.handleUpdateInstall))
	m.HandleFunc("POST /api/admin/backup/export", adm(s.handleExport))
	m.HandleFunc("POST /api/admin/backup/import", adm(s.handleImport))
}

func (s *Server) withOps(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.Ops == nil {
			writeErr(w, http.StatusServiceUnavailable, "not_available")
			return
		}
		next(w, r)
	}
}

// longRequest lifts the server-wide deadlines for uploads and downloads.
func longRequest(w http.ResponseWriter) error {
	rc := http.NewResponseController(w)
	if err := rc.SetReadDeadline(time.Now().Add(15 * time.Minute)); err != nil {
		return err
	}
	return rc.SetWriteDeadline(time.Now().Add(15 * time.Minute))
}

func (s *Server) handleSystem(w http.ResponseWriter, r *http.Request) {
	out := s.cfg.Ops.Status()
	s.st.Read(func(d *store.Data) { out["settings"] = d.Settings })
	out["upload"] = s.cfg.Ops.HasUpload()
	out["uploadSha256"] = s.cfg.Ops.UploadSHA256()
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) opsErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ops.ErrBusy):
		writeErr(w, http.StatusConflict, "busy")
	case errors.Is(err, ops.ErrUploadChanged):
		writeErr(w, http.StatusConflict, "upload_changed")
	case errors.Is(err, ops.ErrVersion):
		writeErr(w, http.StatusBadRequest, "invalid_version")
	case err.Error() == "helper_missing":
		writeErr(w, http.StatusConflict, "helper_missing")
	case errors.Is(err, release.ErrNoKeys):
		writeErr(w, http.StatusConflict, "no_update_key")
	case errors.Is(err, release.ErrSignature), errors.Is(err, release.ErrUnsigned):
		writeErr(w, http.StatusBadRequest, "bad_signature")
	case errors.Is(err, archive.ErrPassword):
		writeErr(w, http.StatusBadRequest, "archive_password")
	case errors.Is(err, archive.ErrFormat), errors.Is(err, archive.ErrCorrupt):
		writeErr(w, http.StatusBadRequest, "archive_damaged")
	case errors.Is(err, store.ErrSchemaNewer):
		writeErr(w, http.StatusBadRequest, "archive_newer")
	case errors.Is(err, archive.ErrWeakPass):
		writeErr(w, http.StatusBadRequest, "archive_password_short")
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "rejected", "detail": err.Error()})
	}
}

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	var by string
	s.st.Read(func(d *store.Data) {
		if u := d.UserByID(currentSession(r).userID); u != nil {
			by = u.Username
		}
	})
	id, err := s.cfg.Ops.Request("check", by)
	if err != nil {
		s.opsErr(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"requestId": id})
}

func (s *Server) handleUpdateUpload(w http.ResponseWriter, r *http.Request) {
	if err := longRequest(w); err != nil {
		log.Printf("cannot extend deadlines: %v", err)
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, release.MaxPackage)
	info, err := s.cfg.Ops.StageUpload(r.Body)
	if err != nil {
		if info != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "not_newer", "package": info})
			return
		}
		s.opsErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) username(r *http.Request) string {
	var by string
	s.st.Read(func(d *store.Data) {
		if u := d.UserByID(currentSession(r).userID); u != nil {
			by = u.Username
		}
	})
	return by
}

func (s *Server) handleUpdateInstall(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Source   string `json:"source"`  // remote | upload
		SHA256   string `json:"sha256"`  // upload: hash shown when it was uploaded
		Version  string `json:"version"` // remote: the release version shown to the admin
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if !decode(w, r, &in) {
		return
	}
	action := map[string]string{"remote": "install-remote", "upload": "install-upload"}[in.Source]
	if action == "" {
		writeErr(w, http.StatusBadRequest, "invalid_source")
		return
	}
	if action == "install-remote" && !version.Valid(in.Version) {
		writeErr(w, http.StatusBadRequest, "invalid_version")
		return
	}
	if action == "install-upload" && !s.cfg.Ops.HasUpload() {
		writeErr(w, http.StatusConflict, "no_upload")
		return
	}
	if st, code := s.reauth(currentSession(r).userID, in.Password, in.Code); code != "" {
		writeErr(w, st, code)
		return
	}
	var id string
	var err error
	if action == "install-upload" {
		id, err = s.cfg.Ops.RequestUploadInstall(in.SHA256, s.username(r))
	} else {
		id, err = s.cfg.Ops.RequestRemoteInstall(in.Version, s.username(r))
	}
	if err != nil {
		s.opsErr(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"requestId": id})
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password        string `json:"password"`
		Code            string `json:"code"`
		ArchivePassword string `json:"archivePassword"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len([]rune(in.ArchivePassword)) < archive.MinPassword || len(in.ArchivePassword) > 1024 {
		writeErr(w, http.StatusBadRequest, "archive_password_short")
		return
	}
	if st, code := s.reauth(currentSession(r).userID, in.Password, in.Code); code != "" {
		writeErr(w, st, code)
		return
	}
	if err := longRequest(w); err != nil {
		log.Printf("cannot extend deadlines: %v", err)
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	name := fmt.Sprintf("hestia-backup-%s-v%s.hbk", time.Now().UTC().Format("20060102-150405"), version.Version)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	if err := s.cfg.Ops.Export(w, in.ArchivePassword); err != nil {
		// Headers are gone; the client sees a broken download (the
		// archive format detects truncation on import).
		panic(http.ErrAbortHandler)
	}
}

// handleImport reads a multipart form: password, code, archivePassword
// (in this order) and then the archive file.
func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	if err := longRequest(w); err != nil {
		log.Printf("cannot extend deadlines: %v", err)
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, archive.MaxArchive+64<<10)
	mr, err := r.MultipartReader()
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	fields := map[string]string{}
	for {
		part, err := mr.NextPart()
		if err != nil {
			writeErr(w, http.StatusBadRequest, "bad_request")
			return
		}
		name := part.FormName()
		if name == "file" {
			if st, code := s.reauth(currentSession(r).userID, fields["password"], fields["code"]); code != "" {
				writeErr(w, st, code)
				return
			}
			h, id, err := s.cfg.Ops.StageImportAndRequest(part, fields["archivePassword"], s.username(r))
			if err != nil {
				s.opsErr(w, err)
				return
			}
			writeJSON(w, http.StatusAccepted, map[string]any{"requestId": id, "archive": map[string]any{
				"app": h.App, "schema": h.Schema, "created": h.Created, "host": h.Host}})
			return
		}
		if name != "password" && name != "code" && name != "archivePassword" {
			writeErr(w, http.StatusBadRequest, "bad_request")
			return
		}
		b, err := io.ReadAll(io.LimitReader(part, 2048))
		if err != nil {
			writeErr(w, http.StatusBadRequest, "bad_request")
			return
		}
		fields[name] = string(b)
	}
}
