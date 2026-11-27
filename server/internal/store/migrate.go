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

package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

// ErrSchemaNewer means the data was written by a newer Hestia.
var ErrSchemaNewer = errors.New("data written by a newer Hestia version (update the server first)")

// migration upgrades a decoded data file from schema "from" to from+1. It
// works on the generic JSON tree, so old Go types are never needed.
type migration struct {
	from int
	desc string
	fn   func(m map[string]any) error
}

// migrations is the single, ordered list used by the server, the installer,
// the updater and the import of exported archives. Never edit a released
// step: append a new one and bump SchemaVersion.
var migrations = []migration{
	{1, "web sessions get ids (old app tokens are dropped: apps now pair), settings, devices", func(m map[string]any) error {
		m["sessions"] = []any{}
		if _, ok := m["settings"]; !ok {
			m["settings"] = map[string]any{}
		}
		if _, ok := m["devices"]; !ok {
			m["devices"] = []any{}
		}
		return nil
	}},
}

// Migrate brings raw data to SchemaVersion, applying every intermediate step
// in order (so any older version can be upgraded in one go). It returns the
// original schema number.
func Migrate(raw []byte) ([]byte, int, error) {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, 0, fmt.Errorf("parse: %w", err)
	}
	f, _ := m["schema"].(float64)
	from := int(f)
	if from < 1 || float64(from) != f {
		return nil, 0, fmt.Errorf("invalid schema field %v", m["schema"])
	}
	if from > SchemaVersion {
		return nil, from, fmt.Errorf("%w: schema %d > %d", ErrSchemaNewer, from, SchemaVersion)
	}
	if from == SchemaVersion {
		return raw, from, nil
	}
	cur := from
	for _, st := range migrations {
		if st.from < cur {
			continue
		}
		if st.from != cur {
			return nil, from, fmt.Errorf("no migration from schema %d", cur)
		}
		if err := st.fn(m); err != nil {
			return nil, from, fmt.Errorf("migration %d->%d (%s): %w", cur, cur+1, st.desc, err)
		}
		cur++
		m["schema"] = cur
	}
	if cur != SchemaVersion {
		return nil, from, fmt.Errorf("migrations stop at schema %d, want %d", cur, SchemaVersion)
	}
	out, err := json.Marshal(m)
	return out, from, err
}

// FileSchema reads only the schema number of a data file.
func FileSchema(path string) (int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	var h struct {
		Schema int `json:"schema"`
	}
	if err := json.Unmarshal(raw, &h); err != nil {
		return 0, err
	}
	return h.Schema, nil
}

// ReadSettings reads the settings of a data file without locking it (used
// by the root update helper; the file is never written here).
func ReadSettings(path string) (Settings, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Settings{}, err
	}
	var h struct {
		Settings Settings `json:"settings"`
	}
	err = json.Unmarshal(raw, &h)
	return h.Settings, err
}
