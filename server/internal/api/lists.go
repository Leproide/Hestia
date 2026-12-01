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
	"time"

	"github.com/Leproide/Hestia/server/internal/auth"
	"github.com/Leproide/Hestia/server/internal/store"
)

// ---- views ----

type listSummary struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	Color     string       `json:"color"`
	Owner     publicUser   `json:"owner"`
	VisibleTo []publicUser `json:"visibleTo"`
	Total     int          `json:"total"`
	Done      int          `json:"done"`
	Notes     int          `json:"notes"`
	Version   int64        `json:"version"`
	UpdatedAt time.Time    `json:"updatedAt"`
	CanManage bool         `json:"canManage"`
	CanDelete bool         `json:"canDelete"`
	Favorite  bool         `json:"favorite"`
}

type itemView struct {
	ID            string    `json:"id"`
	Kind          string    `json:"kind"`
	Text          string    `json:"text"`
	Done          bool      `json:"done"`
	DoneByName    string    `json:"doneByName,omitempty"`
	CreatedByName string    `json:"createdByName"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type listFull struct {
	listSummary
	Items []itemView `json:"items"`
}

func nameOf(d *store.Data, id string) string {
	if u := d.UserByID(id); u != nil {
		return u.DisplayName
	}
	return "?"
}

func summarize(d *store.Data, l *store.List, me *store.User) listSummary {
	s := listSummary{ID: l.ID, Name: l.Name, Color: l.Color, Version: l.Version,
		UpdatedAt: l.UpdatedAt, VisibleTo: []publicUser{}}
	if o := d.UserByID(l.OwnerID); o != nil {
		s.Owner = toPublic(o)
	}
	for _, id := range l.VisibleTo {
		if u := d.UserByID(id); u != nil {
			s.VisibleTo = append(s.VisibleTo, toPublic(u))
		}
	}
	for _, it := range l.Items {
		if it.Kind == "note" {
			s.Notes++
			continue
		}
		s.Total++
		if it.Done {
			s.Done++
		}
	}
	s.Favorite = me.IsFavorite(l.ID)
	s.CanManage = l.OwnerID == me.ID
	s.CanDelete = s.CanManage || me.CanDeleteOthers
	return s
}

func full(d *store.Data, l *store.List, me *store.User) listFull {
	f := listFull{listSummary: summarize(d, l, me), Items: make([]itemView, 0, len(l.Items))}
	for _, it := range l.Items {
		v := itemView{ID: it.ID, Kind: it.Kind, Text: it.Text, Done: it.Done,
			CreatedByName: nameOf(d, it.CreatedBy), CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt}
		if it.Done && it.DoneBy != "" {
			v.DoneByName = nameOf(d, it.DoneBy)
		}
		f.Items = append(f.Items, v)
	}
	return f
}

// ---- helpers ----

// withList runs fn in a write transaction with the list the current user
// can see; 404 is returned for lists that do not exist or are not visible,
// so their existence is not disclosed.
func (s *Server) withList(r *http.Request, fn func(d *store.Data, l *store.List, me *store.User) error) error {
	id := r.PathValue("id")
	if !validID(id) {
		return fail(http.StatusNotFound, "not_found")
	}
	uid := currentSession(r).userID
	return s.st.Update(func(d *store.Data) error {
		me := d.UserByID(uid)
		l := d.ListByID(id)
		if me == nil || l == nil || !l.CanSee(me.ID) {
			return fail(http.StatusNotFound, "not_found")
		}
		return fn(d, l, me)
	})
}

// resolveVisibility validates the requested sharing set for owner.
func resolveVisibility(d *store.Data, owner *store.User, ids []string, current []string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, id := range ids {
		if id == owner.ID || seen[id] {
			continue
		}
		if !validID(id) || d.UserByID(id) == nil {
			return nil, fail(http.StatusBadRequest, "unknown_user")
		}
		seen[id] = true
		out = append(out, id)
	}
	if len(out) > maxUsers {
		return nil, fail(http.StatusBadRequest, "too_many_users")
	}
	if !owner.CanShare && !owner.IsAdmin {
		// Without the share permission a user may only narrow visibility.
		cur := map[string]bool{}
		for _, id := range current {
			cur[id] = true
		}
		for _, id := range out {
			if !cur[id] {
				return nil, fail(http.StatusForbidden, "share_not_allowed")
			}
		}
	}
	return out, nil
}

// ---- list endpoints ----

func (s *Server) handleLists(w http.ResponseWriter, r *http.Request) {
	uid := currentSession(r).userID
	out := []listSummary{}
	pos := map[string]int{}
	s.st.Read(func(d *store.Data) {
		me := d.UserByID(uid)
		if me == nil {
			return
		}
		for i, id := range me.ListOrder {
			pos[id] = i
		}
		for _, l := range d.Lists {
			if l.CanSee(uid) {
				out = append(out, summarize(d, l, me))
			}
		}
	})
	// Personal order: favourites first; inside each group, lists the user
	// never placed (new ones) first by last change, then the user's order.
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Favorite != b.Favorite {
			return a.Favorite
		}
		pa, oka := pos[a.ID]
		pb, okb := pos[b.ID]
		switch {
		case oka && okb:
			return pa < pb
		case oka != okb:
			return !oka
		default:
			return a.UpdatedAt.After(b.UpdatedAt)
		}
	})
	writeJSONCached(w, r, out)
}

type listInput struct {
	Name      *string   `json:"name"`
	Color     *string   `json:"color"`
	VisibleTo *[]string `json:"visibleTo"`
}

func (s *Server) handleCreateList(w http.ResponseWriter, r *http.Request) {
	var in listInput
	if !decode(w, r, &in) {
		return
	}
	if in.Name == nil {
		writeErr(w, http.StatusBadRequest, "missing_fields")
		return
	}
	name, ok := cleanText(*in.Name, maxNameRunes, false)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid_name")
		return
	}
	color := "blue"
	if in.Color != nil {
		if !validColors[*in.Color] {
			writeErr(w, http.StatusBadRequest, "invalid_color")
			return
		}
		color = *in.Color
	}
	uid := currentSession(r).userID
	now := s.now()
	var out listFull
	err := s.st.Update(func(d *store.Data) error {
		me := d.UserByID(uid)
		if me == nil {
			return fail(http.StatusUnauthorized, "unauthorized")
		}
		if !me.CanCreate && !me.IsAdmin {
			return fail(http.StatusForbidden, "create_not_allowed")
		}
		if len(d.Lists) >= maxListsTotal {
			return fail(http.StatusConflict, "too_many_lists")
		}
		owned := 0
		for _, l := range d.Lists {
			if l.OwnerID == uid {
				owned++
			}
		}
		if owned >= maxListsPerOwner {
			return fail(http.StatusConflict, "too_many_lists")
		}
		vis := []string{}
		if in.VisibleTo != nil {
			v, err := resolveVisibility(d, me, *in.VisibleTo, nil)
			if err != nil {
				return err
			}
			vis = v
		}
		l := &store.List{ID: auth.NewID(), Name: name, Color: color, OwnerID: uid,
			VisibleTo: vis, Items: []*store.Item{}, Version: 1, CreatedAt: now, UpdatedAt: now}
		d.Lists = append(d.Lists, l)
		out = full(d, l, me)
		return nil
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) handleGetList(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	uid := currentSession(r).userID
	var out listFull
	found := false
	if validID(id) {
		s.st.Read(func(d *store.Data) {
			l := d.ListByID(id)
			if me := d.UserByID(uid); me != nil && l != nil && l.CanSee(uid) {
				out = full(d, l, me)
				found = true
			}
		})
	}
	if !found {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	writeJSONCached(w, r, out)
}

func (s *Server) handlePatchList(w http.ResponseWriter, r *http.Request) {
	var in listInput
	if !decode(w, r, &in) {
		return
	}
	var name string
	var ok bool
	if in.Name != nil {
		if name, ok = cleanText(*in.Name, maxNameRunes, false); !ok {
			writeErr(w, http.StatusBadRequest, "invalid_name")
			return
		}
	}
	if in.Color != nil && !validColors[*in.Color] {
		writeErr(w, http.StatusBadRequest, "invalid_color")
		return
	}
	now := s.now()
	var out listFull
	err := s.withList(r, func(d *store.Data, l *store.List, me *store.User) error {
		if l.OwnerID != me.ID {
			return fail(http.StatusForbidden, "not_owner")
		}
		if in.Name != nil {
			l.Name = name
		}
		if in.Color != nil {
			l.Color = *in.Color
		}
		if in.VisibleTo != nil {
			v, err := resolveVisibility(d, me, *in.VisibleTo, l.VisibleTo)
			if err != nil {
				return err
			}
			l.VisibleTo = v
		}
		l.Touch(now)
		out = full(d, l, me)
		return nil
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDeleteList(w http.ResponseWriter, r *http.Request) {
	err := s.withList(r, func(d *store.Data, l *store.List, me *store.User) error {
		if l.OwnerID != me.ID && !me.CanDeleteOthers {
			return fail(http.StatusForbidden, "delete_not_allowed")
		}
		kept := d.Lists[:0]
		for _, x := range d.Lists {
			if x.ID != l.ID {
				kept = append(kept, x)
			}
		}
		d.Lists = kept
		for _, u := range d.Users {
			u.ForgetList(l.ID)
		}
		return nil
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- item endpoints ----

func (s *Server) handleAddItem(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind string `json:"kind"`
		Text string `json:"text"`
	}
	if !decode(w, r, &in) {
		return
	}
	var text string
	var ok bool
	switch in.Kind {
	case "check":
		text, ok = cleanText(in.Text, maxItemRunes, false)
	case "note":
		text, ok = cleanText(in.Text, maxNoteRunes, true)
	default:
		writeErr(w, http.StatusBadRequest, "invalid_kind")
		return
	}
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid_text")
		return
	}
	now := s.now()
	var out listFull
	err := s.withList(r, func(d *store.Data, l *store.List, me *store.User) error {
		if len(l.Items) >= maxItemsPerList {
			return fail(http.StatusConflict, "too_many_items")
		}
		l.Items = append(l.Items, &store.Item{ID: auth.NewID(), Kind: in.Kind, Text: text,
			CreatedBy: me.ID, CreatedAt: now, UpdatedAt: now})
		l.Touch(now)
		out = full(d, l, me)
		return nil
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

// errTextConflict: the item text changed since the client opened its
// editor (see handlePatchItem).
var errTextConflict = errors.New("item_text_conflict")

// handlePatchItem changes the text and/or the done flag of an item.
//
// Concurrent text edits: a client sends expectedText, the text it showed
// when the editor opened. If the stored text is already the new text the
// edit is a success (two identical saves); if it differs from expectedText
// the whole request is refused with 409 item_text_conflict and the current
// text, nothing applied. Requests that only change "done" are independent.
// expectedText is optional for compatibility: clients that do not send it
// (older apps) overwrite without this protection.
func (s *Server) handlePatchItem(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text         *string `json:"text"`
		ExpectedText *string `json:"expectedText"`
		Done         *bool   `json:"done"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.ExpectedText != nil && (in.Text == nil || len(*in.ExpectedText) > 4*maxNoteRunes) {
		writeErr(w, http.StatusBadRequest, "invalid_text")
		return
	}
	itemID := r.PathValue("itemId")
	if !validID(itemID) {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	now := s.now()
	var out listFull
	var current string // the stored text, for a conflict answer
	err := s.withList(r, func(d *store.Data, l *store.List, me *store.User) error {
		var it *store.Item
		for _, x := range l.Items {
			if x.ID == itemID {
				it = x
				break
			}
		}
		if it == nil {
			return fail(http.StatusNotFound, "not_found")
		}
		// Everything is checked before anything is changed: a refused
		// request leaves the item exactly as it was.
		newText, setText := "", false
		if in.Text != nil {
			limit, multi := maxItemRunes, false
			if it.Kind == "note" {
				limit, multi = maxNoteRunes, true
			}
			t, ok := cleanText(*in.Text, limit, multi)
			if !ok {
				return fail(http.StatusBadRequest, "invalid_text")
			}
			switch {
			case t == it.Text:
				// Already the requested text (e.g. the same save twice).
			case in.ExpectedText != nil && *in.ExpectedText != it.Text:
				current = it.Text
				return errTextConflict
			default:
				newText, setText = t, true
			}
		}
		if in.Done != nil && it.Kind != "check" {
			return fail(http.StatusBadRequest, "not_a_checkbox")
		}
		changed := false
		if setText {
			it.Text = newText
			changed = true
		}
		if in.Done != nil { // as before: the last one who ticks it is recorded
			it.Done = *in.Done
			it.DoneBy = ""
			if it.Done {
				it.DoneBy = me.ID
			}
			changed = true
		}
		if changed {
			it.UpdatedAt = now
			l.Touch(now)
		}
		out = full(d, l, me)
		return nil
	})
	if errors.Is(err, errTextConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "item_text_conflict", "currentText": current})
		return
	}
	if err != nil {
		writeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDeleteItem(w http.ResponseWriter, r *http.Request) {
	itemID := r.PathValue("itemId")
	if !validID(itemID) {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	now := s.now()
	var out listFull
	err := s.withList(r, func(d *store.Data, l *store.List, me *store.User) error {
		kept := l.Items[:0]
		found := false
		for _, x := range l.Items {
			if x.ID == itemID {
				found = true
				continue
			}
			kept = append(kept, x)
		}
		if !found {
			return fail(http.StatusNotFound, "not_found")
		}
		l.Items = kept
		l.Touch(now)
		out = full(d, l, me)
		return nil
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleClearDone(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	var out listFull
	err := s.withList(r, func(d *store.Data, l *store.List, me *store.User) error {
		kept := l.Items[:0]
		for _, x := range l.Items {
			if x.Kind == "check" && x.Done {
				continue
			}
			kept = append(kept, x)
		}
		l.Items = kept
		l.Touch(now)
		out = full(d, l, me)
		return nil
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// handleReorder sets the order of a list's items. The body lists item ids in
// the wanted order; unknown ids are ignored and items not mentioned (e.g.
// added meanwhile by someone else) keep their relative order at the end, so
// concurrent edits never lose items.
func (s *Server) handleReorder(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ItemIDs []string `json:"itemIds"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.ItemIDs) > maxItemsPerList {
		writeErr(w, http.StatusBadRequest, "too_many_items")
		return
	}
	now := s.now()
	var out listFull
	err := s.withList(r, func(d *store.Data, l *store.List, me *store.User) error {
		byID := make(map[string]*store.Item, len(l.Items))
		for _, it := range l.Items {
			byID[it.ID] = it
		}
		ordered := make([]*store.Item, 0, len(l.Items))
		used := make(map[string]bool, len(l.Items))
		for _, id := range in.ItemIDs {
			if it, ok := byID[id]; ok && !used[id] {
				ordered = append(ordered, it)
				used[id] = true
			}
		}
		for _, it := range l.Items {
			if !used[it.ID] {
				ordered = append(ordered, it)
			}
		}
		l.Items = ordered
		l.Touch(now)
		out = full(d, l, me)
		return nil
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// handleListOrder stores the user's personal order of the home screen.
// Only lists the user can see are kept, so ids of other people's private
// lists cannot be stored or probed.
func (s *Server) handleListOrder(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ListIDs []string `json:"listIds"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.ListIDs) > maxListsTotal {
		writeErr(w, http.StatusBadRequest, "too_many_lists")
		return
	}
	uid := currentSession(r).userID
	err := s.st.Update(func(d *store.Data) error {
		me := d.UserByID(uid)
		if me == nil {
			return fail(http.StatusUnauthorized, "unauthorized")
		}
		seen := map[string]bool{}
		order := make([]string, 0, len(in.ListIDs))
		for _, id := range in.ListIDs {
			if seen[id] || !validID(id) {
				continue
			}
			if l := d.ListByID(id); l != nil && l.CanSee(uid) {
				order = append(order, id)
				seen[id] = true
			}
		}
		me.ListOrder = order
		return nil
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleFavorite marks or unmarks a visible list as one of my favourites.
func (s *Server) handleFavorite(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Favorite bool `json:"favorite"`
	}
	if !decode(w, r, &in) {
		return
	}
	err := s.withList(r, func(d *store.Data, l *store.List, me *store.User) error {
		me.Favorites = without(me.Favorites, l.ID)
		if in.Favorite {
			me.Favorites = append(me.Favorites, l.ID)
		}
		return nil
	})
	if err != nil {
		writeFail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func without(ids []string, id string) []string {
	out := make([]string, 0, len(ids))
	for _, x := range ids {
		if x != id {
			out = append(out, x)
		}
	}
	return out
}
