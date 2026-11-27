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
	"image"
	"image/jpeg"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Leproide/Hestia/server/internal/store"
)

// userColors is the avatar palette, in assignment order. All entries keep
// white initials readable (contrast >= 4.5:1).
var userColors = []string{"blue", "orange", "green", "purple", "red", "teal", "pink", "brown", "slate", "amber"}

func validUserColor(c string) bool {
	for _, x := range userColors {
		if x == c {
			return true
		}
	}
	return false
}

// leastUsedColor picks the palette entry used by the fewest users, so that
// new accounts get distinct colours while the palette lasts.
func leastUsedColor(d *store.Data) string {
	count := map[string]int{}
	for _, u := range d.Users {
		count[u.Color]++
	}
	best := userColors[0]
	for _, c := range userColors {
		if count[c] < count[best] {
			best = c
		}
	}
	return best
}

// AssignMissingColors gives a colour to users created before colours existed.
func (s *Server) AssignMissingColors() error {
	return s.st.Update(func(d *store.Data) error {
		for _, u := range d.Users {
			if !validUserColor(u.Color) {
				u.Color = leastUsedColor(d)
			}
		}
		return nil
	})
}

// ---- self-service profile ----

func (s *Server) handleUpdateMe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DisplayName *string `json:"displayName"`
		Color       *string `json:"color"`
	}
	if !decode(w, r, &in) {
		return
	}
	var display string
	if in.DisplayName != nil {
		var ok bool
		if display, ok = cleanText(*in.DisplayName, maxDisplayRunes, false); !ok {
			writeErr(w, http.StatusBadRequest, "invalid_display_name")
			return
		}
	}
	if in.Color != nil && !validUserColor(*in.Color) {
		writeErr(w, http.StatusBadRequest, "invalid_color")
		return
	}
	uid := currentSession(r).userID
	var out fullUser
	err := s.st.Update(func(d *store.Data) error {
		u := d.UserByID(uid)
		if u == nil {
			return fail(http.StatusUnauthorized, "unauthorized")
		}
		if in.DisplayName != nil {
			u.DisplayName = display
		}
		if in.Color != nil {
			u.Color = *in.Color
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

// ---- avatars ----

const (
	maxAvatarUpload = 512 << 10 // bytes accepted on upload
	maxAvatarSide   = 1024      // pixels, checked before decoding (decompression bombs)
	minAvatarSide   = 16
)

// readAvatar validates an uploaded JPEG and re-encodes it. Re-encoding drops
// every metadata block (EXIF GPS position, camera serials, comments) and any
// payload appended to the file, so only plain pixels are ever stored.
func readAvatar(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "image/jpeg") {
		writeErr(w, http.StatusUnsupportedMediaType, "jpeg_required")
		return nil, false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAvatarUpload))
	if err != nil {
		writeErr(w, http.StatusRequestEntityTooLarge, "body_too_large")
		return nil, false
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width < minAvatarSide || cfg.Height < minAvatarSide ||
		cfg.Width > maxAvatarSide || cfg.Height > maxAvatarSide {
		writeErr(w, http.StatusBadRequest, "invalid_image")
		return nil, false
	}
	img, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_image")
		return nil, false
	}
	img = downscale(img, 512)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 85}); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_image")
		return nil, false
	}
	return out.Bytes(), true
}

// downscale shrinks img so that its longest side is at most max (box filter).
func downscale(src image.Image, max int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= max && h <= max {
		return src
	}
	f := (w + max - 1) / max
	if g := (h + max - 1) / max; g > f {
		f = g
	}
	nw, nh := w/f, h/f
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		for x := 0; x < nw; x++ {
			var rr, gg, bb, n uint32
			for dy := 0; dy < f; dy++ {
				for dx := 0; dx < f; dx++ {
					c1, c2, c3, _ := src.At(b.Min.X+x*f+dx, b.Min.Y+y*f+dy).RGBA()
					rr, gg, bb, n = rr+c1, gg+c2, bb+c3, n+1
				}
			}
			i := dst.PixOffset(x, y)
			dst.Pix[i] = uint8(rr / n >> 8)
			dst.Pix[i+1] = uint8(gg / n >> 8)
			dst.Pix[i+2] = uint8(bb / n >> 8)
			dst.Pix[i+3] = 0xff
		}
	}
	return dst
}

// setAvatar writes (data != nil) or removes the avatar of userID and bumps
// its version. The file and the version change under the store's write lock.
func (s *Server) setAvatar(userID string, data []byte) (fullUser, error) {
	var out fullUser
	err := s.st.Update(func(d *store.Data) error {
		u := d.UserByID(userID)
		if u == nil {
			return fail(http.StatusNotFound, "not_found")
		}
		if data == nil {
			if err := s.st.RemoveAvatar(userID); err != nil {
				return err
			}
			u.AvatarVersion = 0
		} else {
			if err := s.st.WriteAvatar(userID, data); err != nil {
				return err
			}
			v := s.now().UnixMilli()
			if v <= u.AvatarVersion {
				v = u.AvatarVersion + 1
			}
			u.AvatarVersion = v
		}
		out = toFull(u)
		return nil
	})
	return out, err
}

func (s *Server) handlePutMyAvatar(w http.ResponseWriter, r *http.Request) {
	data, ok := readAvatar(w, r)
	if !ok {
		return
	}
	out, err := s.setAvatar(currentSession(r).userID, data)
	if err != nil {
		writeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDeleteMyAvatar(w http.ResponseWriter, r *http.Request) {
	out, err := s.setAvatar(currentSession(r).userID, nil)
	if err != nil {
		writeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAdminPutAvatar(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	data, ok := readAvatar(w, r)
	if !ok {
		return
	}
	out, err := s.setAvatar(id, data)
	if err != nil {
		writeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAdminDeleteAvatar(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	out, err := s.setAvatar(id, nil)
	if err != nil {
		writeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// handleGetAvatar serves a user's avatar to any signed-in user. The version
// is part of the ETag, so clients revalidate cheaply.
func (s *Server) handleGetAvatar(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	var version int64
	s.st.Read(func(d *store.Data) {
		if u := d.UserByID(id); u != nil {
			version = u.AvatarVersion
		}
	})
	if version == 0 {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	etag := `"a` + strconv.FormatInt(version, 10) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	data, err := os.ReadFile(s.st.AvatarPath(id))
	if err != nil {
		log.Printf("avatar %s: %v", id, err)
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Last-Modified", time.UnixMilli(version).UTC().Format(http.TimeFormat))
	_, _ = w.Write(data)
}
