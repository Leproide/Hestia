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

package archive

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func sample(t *testing.T, pw string) []byte {
	var b bytes.Buffer
	big := bytes.Repeat([]byte("x"), 3*chunkSize+123) // several chunks
	err := Write(&b, pw, Header{App: "2.0.0", Schema: 2, Created: time.Now()}, []File{
		{Name: "data.json", Data: append([]byte(`{"schema":2,"pad":"`), append(big, []byte(`"}`)...)...)},
		{Name: "master.key", Data: bytes.Repeat([]byte{7}, 32)},
		{Name: "avatars/0123456789abcdef0123456789abcdef.jpg", Data: []byte("jpeg")},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestRoundTripAndFailures(t *testing.T) {
	pw := "correct horse battery"
	a := sample(t, pw)
	dir := filepath.Join(t.TempDir(), "x")
	h, err := Extract(bytes.NewReader(a), pw, dir)
	if err != nil || h.Schema != 2 || h.App != "2.0.0" {
		t.Fatalf("extract: %v %+v", err, h)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "master.key")); len(b) != 32 {
		t.Fatal("master key")
	}
	cases := map[string][]byte{
		"truncated":   a[:len(a)-10],
		"cut chunk":   a[:len(a)/2],
		"appended":    append(append([]byte{}, a...), 0),
		"flipped":     flip(a, len(a)-100),
		"header":      flip(a, 20),
		"not archive": []byte("PK\x03\x04garbage"),
	}
	for name, bad := range cases {
		d := filepath.Join(t.TempDir(), "y")
		if _, err := Extract(bytes.NewReader(bad), pw, d); err == nil {
			t.Fatalf("%s accepted", name)
		}
		if _, err := os.Stat(d); err == nil {
			t.Fatalf("%s: partial dir left", name)
		}
	}
	if _, err := Extract(bytes.NewReader(a), "wrong password!!", filepath.Join(t.TempDir(), "z")); !errors.Is(err, ErrPassword) {
		t.Fatalf("wrong password: %v", err)
	}
	var b bytes.Buffer
	if err := Write(&b, "short", Header{}, nil); !errors.Is(err, ErrWeakPass) {
		t.Fatal("weak password accepted")
	}
}

func flip(a []byte, i int) []byte {
	c := append([]byte{}, a...)
	c[i] ^= 0x40
	return c
}

// A tar stream ending exactly on a chunk boundary is followed by an empty,
// authenticated final chunk: dropping it (or appending after it) must fail.
func TestFinalChunkAtBoundary(t *testing.T) {
	// tar: data.json header (512) + body + master.key header (512) + body
	// (512) + end marker (1024) = chunkSize.
	body := chunkSize - 512 - 512 - 512 - 1024
	if body%512 != 0 {
		t.Fatal("bad arithmetic")
	}
	var b bytes.Buffer
	pw := "correct horse battery"
	err := Write(&b, pw, Header{App: "2.0.0", Schema: 2, Created: time.Now()}, []File{
		{Name: "data.json", Data: bytes.Repeat([]byte("a"), body)},
		{Name: "master.key", Data: bytes.Repeat([]byte{1}, 32)},
	})
	if err != nil {
		t.Fatal(err)
	}
	a := b.Bytes()
	if _, err := Extract(bytes.NewReader(a), pw, filepath.Join(t.TempDir(), "ok")); err != nil {
		t.Fatalf("aligned archive rejected: %v", err)
	}
	empty := 4 + 16 // length prefix + GCM tag of the empty final chunk
	if _, err := Extract(bytes.NewReader(a[:len(a)-empty]), pw, filepath.Join(t.TempDir(), "cut")); err == nil {
		t.Fatal("missing final chunk not detected")
	}
	if _, err := Extract(bytes.NewReader(append(append([]byte{}, a...), 9)), pw, filepath.Join(t.TempDir(), "app")); err == nil {
		t.Fatal("data after the final chunk not detected")
	}
}
