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

// Package archive writes and reads encrypted, versioned instance exports.
//
// Layout: "HESTIA-BACKUP\n", uint32 header length, header JSON (format,
// app version, schema, KDF parameters), then AES-256-GCM chunks of a tar
// stream. Each chunk is "uint32 length | ciphertext"; the nonce is a random
// prefix, the chunk counter and a final-chunk flag, and the SHA-256 of the
// header is authenticated with every chunk. Reordering, truncation,
// appended data, a wrong password or any flipped bit make Read fail before
// anything is applied.
package archive

import (
	"archive/tar"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	magic        = "HESTIA-BACKUP\n"
	FormatVer    = 1
	chunkSize    = 1 << 20
	kdfIter      = 600_000
	maxHeader    = 4096
	MinPassword  = 12
	maxEntries   = 2000
	maxDataBytes = 40 << 20
	maxAvatar    = 1 << 20
	// MaxArchive bounds an uploaded archive.
	MaxArchive = 300 << 20
)

// Errors callers map to user messages.
var (
	ErrPassword  = errors.New("wrong password or damaged archive")
	ErrFormat    = errors.New("not a Hestia backup archive")
	ErrCorrupt   = errors.New("archive is damaged or truncated")
	ErrWeakPass  = fmt.Errorf("archive password must have at least %d characters", MinPassword)
	avatarNameRe = regexp.MustCompile(`^avatars/[0-9a-f]{32}\.jpg$`)
)

// Header is stored in clear before the encrypted body.
type Header struct {
	Format      int       `json:"format"`
	App         string    `json:"app"`
	Schema      int       `json:"schema"`
	Created     time.Time `json:"created"`
	Host        string    `json:"host,omitempty"`
	KDF         string    `json:"kdf"`
	Iter        int       `json:"iter"`
	Salt        []byte    `json:"salt"`
	NoncePrefix []byte    `json:"noncePrefix"`
}

// File is one entry to export.
type File struct {
	Name string
	Data []byte
	Path string // read from disk when Data is nil
}

func deriveKey(pw string, salt []byte, iter int) ([]byte, error) {
	return pbkdf2.Key(sha256.New, pw, salt, iter, 32)
}

// Write encrypts files into w.
func Write(w io.Writer, password string, h Header, files []File) error {
	if len([]rune(password)) < MinPassword {
		return ErrWeakPass
	}
	h.Format, h.KDF, h.Iter = FormatVer, "pbkdf2-sha256", kdfIter
	h.Salt = make([]byte, 16)
	h.NoncePrefix = make([]byte, 7)
	if _, err := rand.Read(h.Salt); err != nil {
		return err
	}
	if _, err := rand.Read(h.NoncePrefix); err != nil {
		return err
	}
	hb, err := json.Marshal(h)
	if err != nil {
		return err
	}
	key, err := deriveKey(password, h.Salt, h.Iter)
	if err != nil {
		return err
	}
	g, err := newGCM(key)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(w, magic); err != nil {
		return err
	}
	if err := binary.Write(w, binary.BigEndian, uint32(len(hb))); err != nil {
		return err
	}
	if _, err := w.Write(hb); err != nil {
		return err
	}
	cw := &chunkWriter{w: w, g: g, prefix: h.NoncePrefix, aad: sum(hb)}
	tw := tar.NewWriter(cw)
	for _, f := range files {
		data := f.Data
		if data == nil {
			if data, err = os.ReadFile(f.Path); err != nil {
				return fmt.Errorf("read %s: %w", f.Path, err)
			}
		}
		if err := tw.WriteHeader(&tar.Header{Name: f.Name, Mode: 0o600, Size: int64(len(data)), ModTime: h.Created, Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		if _, err := tw.Write(data); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return cw.close()
}

func sum(b []byte) []byte { s := sha256.Sum256(b); return s[:] }

func newGCM(key []byte) (cipher.AEAD, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

func nonce(prefix []byte, n uint32, last bool) []byte {
	out := make([]byte, 12)
	copy(out, prefix)
	binary.BigEndian.PutUint32(out[7:11], n)
	if last {
		out[11] = 1
	}
	return out
}

type chunkWriter struct {
	w      io.Writer
	g      cipher.AEAD
	prefix []byte
	aad    []byte
	buf    []byte
	n      uint32
}

func (c *chunkWriter) Write(p []byte) (int, error) {
	total := len(p)
	for len(p) > 0 {
		room := chunkSize - len(c.buf)
		k := min(room, len(p))
		c.buf = append(c.buf, p[:k]...)
		p = p[k:]
		if len(c.buf) == chunkSize {
			if err := c.flush(false); err != nil {
				return 0, err
			}
		}
	}
	return total, nil
}

func (c *chunkWriter) flush(last bool) error {
	ct := c.g.Seal(nil, nonce(c.prefix, c.n, last), c.buf, c.aad)
	c.n++
	c.buf = c.buf[:0]
	if err := binary.Write(c.w, binary.BigEndian, uint32(len(ct))); err != nil {
		return err
	}
	_, err := c.w.Write(ct)
	return err
}

func (c *chunkWriter) close() error { return c.flush(true) }

// ReadHeader parses the clear header (no password needed).
func ReadHeader(r io.Reader) (Header, []byte, error) {
	var h Header
	m := make([]byte, len(magic))
	if _, err := io.ReadFull(r, m); err != nil || string(m) != magic {
		return h, nil, ErrFormat
	}
	var n uint32
	if err := binary.Read(r, binary.BigEndian, &n); err != nil || n == 0 || n > maxHeader {
		return h, nil, ErrFormat
	}
	hb := make([]byte, n)
	if _, err := io.ReadFull(r, hb); err != nil {
		return h, nil, ErrCorrupt
	}
	if err := json.Unmarshal(hb, &h); err != nil {
		return h, nil, ErrFormat
	}
	if h.Format != FormatVer {
		return h, nil, fmt.Errorf("archive format %d is not supported by this version", h.Format)
	}
	if h.KDF != "pbkdf2-sha256" || h.Iter < 100_000 || h.Iter > 10_000_000 || len(h.Salt) < 16 || len(h.NoncePrefix) != 7 {
		return h, nil, ErrFormat
	}
	return h, hb, nil
}

type chunkReader struct {
	r    io.Reader
	g    cipher.AEAD
	h    Header
	aad  []byte
	buf  []byte
	n    uint32
	done bool
}

func (c *chunkReader) Read(p []byte) (int, error) {
	for len(c.buf) == 0 {
		if c.done {
			return 0, io.EOF
		}
		var n uint32
		if err := binary.Read(c.r, binary.BigEndian, &n); err != nil {
			return 0, ErrCorrupt // truncated: final chunk never seen
		}
		if n < uint32(c.g.Overhead()) || n > chunkSize+uint32(c.g.Overhead()) {
			return 0, ErrCorrupt
		}
		ct := make([]byte, n)
		if _, err := io.ReadFull(c.r, ct); err != nil {
			return 0, ErrCorrupt
		}
		pt, err := c.g.Open(nil, nonce(c.h.NoncePrefix, c.n, false), ct, c.aad)
		if err != nil {
			pt, err = c.g.Open(nil, nonce(c.h.NoncePrefix, c.n, true), ct, c.aad)
			if err != nil {
				if c.n == 0 {
					return 0, ErrPassword
				}
				return 0, ErrCorrupt
			}
			c.done = true
			var extra [1]byte
			if k, _ := c.r.Read(extra[:]); k > 0 {
				return 0, ErrCorrupt // data after the final chunk
			}
		}
		c.n++
		c.buf = pt
	}
	k := copy(p, c.buf)
	c.buf = c.buf[k:]
	return k, nil
}

// Extract decrypts r into dir (which must be empty or missing) and returns
// the header. Only the expected names are accepted; on any error the
// partially written directory is removed.
func Extract(r io.Reader, password, dir string) (h Header, err error) {
	h, hb, err := ReadHeader(r)
	if err != nil {
		return h, err
	}
	key, err := deriveKey(password, h.Salt, h.Iter)
	if err != nil {
		return h, err
	}
	g, err := newGCM(key)
	if err != nil {
		return h, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return h, err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(dir)
		}
	}()
	if ents, _ := os.ReadDir(dir); len(ents) > 0 {
		return h, errors.New("extract dir not empty")
	}
	cr := &chunkReader{r: r, g: g, h: h, aad: sum(hb)}
	tr := tar.NewReader(cr)
	seen := map[string]bool{}
	for i := 0; ; i++ {
		th, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if errors.Is(err, ErrPassword) || errors.Is(err, ErrCorrupt) {
				return h, err
			}
			return h, ErrCorrupt
		}
		if i >= maxEntries || th.Typeflag != tar.TypeReg {
			return h, ErrCorrupt
		}
		name := th.Name
		limit := int64(maxAvatar)
		switch {
		case name == "data.json":
			limit = maxDataBytes
		case name == "master.key" || name == "meta.json" || name == "config.json":
			limit = 64 << 10
		case avatarNameRe.MatchString(name):
		default:
			return h, fmt.Errorf("%w: unexpected entry %q", ErrCorrupt, name)
		}
		if seen[name] || th.Size < 0 || th.Size > limit || path.Clean(name) != name {
			return h, ErrCorrupt
		}
		seen[name] = true
		var buf bytes.Buffer
		if _, err := io.Copy(&buf, io.LimitReader(tr, limit+1)); err != nil {
			if errors.Is(err, ErrPassword) {
				return h, err
			}
			return h, ErrCorrupt
		}
		if int64(buf.Len()) != th.Size {
			return h, ErrCorrupt
		}
		dst := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return h, err
		}
		if err := os.WriteFile(dst, buf.Bytes(), 0o600); err != nil {
			return h, err
		}
	}
	// tar stops at its end marker: read the rest of the stream so that the
	// authenticated final chunk (empty when the tar ends on a chunk
	// boundary) is required and nothing may follow it.
	if _, err := io.Copy(io.Discard, cr); err != nil {
		if errors.Is(err, ErrPassword) {
			return h, err
		}
		return h, ErrCorrupt
	}
	if !cr.done {
		return h, ErrCorrupt
	}
	for _, need := range []string{"data.json", "master.key"} {
		if !seen[need] {
			return h, fmt.Errorf("%w: %s missing", ErrCorrupt, need)
		}
	}
	return h, nil
}

// SafeHost trims a host name for the header.
func SafeHost() string {
	h, _ := os.Hostname()
	if len(h) > 64 {
		h = h[:64]
	}
	return strings.ToValidUTF8(h, "")
}
