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

package updater

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// A backup is a tar.gz whose first entry ("hestia-backup.json") lists every
// covered path and whether it existed, so a restore can also remove files
// that the failed change created. Paths are stored relative to the root.

const backupIndex = "hestia-backup.json"

type bEntry struct {
	Path    string   `json:"path"` // absolute (production) path
	Kind    string   `json:"kind"` // absent | file | dir | link
	Exclude []string `json:"exclude,omitempty"`
}

type bIndex struct {
	Created time.Time `json:"created"`
	From    string    `json:"from"`
	Reason  string    `json:"reason"`
	Entries []bEntry  `json:"entries"`
}

// target is a path to back up; Exclude lists child names skipped in dirs.
type target struct {
	Path    string
	Exclude []string
}

// fsRoot maps the production root "" to "/": filepath.Rel("", p) fails
// and filepath.Join("", rel) would yield a relative path.
func fsRoot(root string) string {
	if root == "" {
		return "/"
	}
	return root
}

func createBackup(root, out, from, reason string, targets []target) error {
	root = fsRoot(root)
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		f.Close()
		if !ok {
			os.Remove(out)
		}
	}()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	idx := bIndex{Created: time.Now().UTC(), From: from, Reason: reason}
	for _, t := range targets {
		st, err := os.Lstat(filepath.Join(root, t.Path))
		switch {
		case errors.Is(err, os.ErrNotExist):
			idx.Entries = append(idx.Entries, bEntry{Path: t.Path, Kind: "absent"})
		case err != nil:
			return err
		case st.Mode()&os.ModeSymlink != 0:
			idx.Entries = append(idx.Entries, bEntry{Path: t.Path, Kind: "link"})
		case st.IsDir():
			idx.Entries = append(idx.Entries, bEntry{Path: t.Path, Kind: "dir", Exclude: t.Exclude})
		default:
			idx.Entries = append(idx.Entries, bEntry{Path: t.Path, Kind: "file"})
		}
	}
	ib, _ := json.Marshal(idx)
	if err := tw.WriteHeader(&tar.Header{Name: backupIndex, Mode: 0o600, Size: int64(len(ib)), Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	if _, err := tw.Write(ib); err != nil {
		return err
	}
	for _, e := range idx.Entries {
		if e.Kind == "absent" {
			continue
		}
		base := filepath.Join(root, e.Path)
		err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(base, p)
			if err != nil {
				return err
			}
			if e.Kind == "dir" && rel != "." {
				first := strings.Split(filepath.ToSlash(rel), "/")[0]
				for _, x := range e.Exclude {
					if first == x {
						if d.IsDir() {
							return filepath.SkipDir
						}
						return nil
					}
				}
			}
			return addTar(tw, root, p)
		})
		if err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	ok = true
	return nil
}

func addTar(tw *tar.Writer, root, p string) error {
	st, err := os.Lstat(p)
	if err != nil {
		return err
	}
	link := ""
	if st.Mode()&os.ModeSymlink != 0 {
		if link, err = os.Readlink(p); err != nil {
			return err
		}
	}
	h, err := tar.FileInfoHeader(st, link)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return err
	}
	if rel == "." || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("backup path %s is outside %s", p, root)
	}
	h.Name = filepath.ToSlash(rel)
	if st.IsDir() {
		h.Name += "/"
	}
	if err := tw.WriteHeader(h); err != nil {
		return err
	}
	if st.Mode().IsRegular() {
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		if _, err := io.Copy(tw, in); err != nil {
			return err
		}
	}
	return nil
}

// checkBackup reads the whole archive once without touching the disk: the
// index, every entry name and all the data, up to the gzip checksum at the
// end. A truncated or damaged backup is refused before anything is removed.
func checkBackup(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	h, err := tr.Next()
	if err != nil || h.Name != backupIndex {
		return errors.New("backup index missing")
	}
	var idx bIndex
	if err := json.NewDecoder(io.LimitReader(tr, 1<<20)).Decode(&idx); err != nil {
		return err
	}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("backup unreadable: %w", err)
		}
		name := filepath.FromSlash(strings.TrimSuffix(h.Name, "/"))
		if filepath.IsAbs(name) || strings.HasPrefix(filepath.Clean(name), "..") {
			return fmt.Errorf("bad path %q in backup", h.Name)
		}
		if _, err := io.Copy(io.Discard, tr); err != nil {
			return fmt.Errorf("backup unreadable: %w", err)
		}
	}
	// The gzip trailer (CRC and length) is verified when the stream ends.
	if _, err := io.Copy(io.Discard, gz); err != nil {
		return fmt.Errorf("backup unreadable: %w", err)
	}
	return gz.Close()
}

// restoreBackup puts every covered path back exactly as recorded. The
// archive is checked completely first: nothing is removed if it is damaged.
func restoreBackup(root, path string) error {
	if err := checkBackup(path); err != nil {
		return err
	}
	root = fsRoot(root)
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	h, err := tr.Next()
	if err != nil || h.Name != backupIndex {
		return errors.New("backup index missing")
	}
	var idx bIndex
	if err := json.NewDecoder(io.LimitReader(tr, 1<<20)).Decode(&idx); err != nil {
		return err
	}
	// 1. Clear what is there now.
	for _, e := range idx.Entries {
		p := filepath.Join(root, e.Path)
		if e.Kind != "dir" {
			if err := os.RemoveAll(p); err != nil {
				return err
			}
			continue
		}
		if st, err := os.Lstat(p); err == nil && !st.IsDir() {
			os.Remove(p)
		}
		ents, _ := os.ReadDir(p)
		for _, c := range ents {
			skip := false
			for _, x := range e.Exclude {
				skip = skip || c.Name() == x
			}
			if !skip {
				if err := os.RemoveAll(filepath.Join(p, c.Name())); err != nil {
					return err
				}
			}
		}
	}
	// 2. Extract.
	type dirTime struct {
		p string
		t time.Time
	}
	var dirs []dirTime
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("read backup: %w", err)
		}
		name := filepath.FromSlash(strings.TrimSuffix(h.Name, "/"))
		if filepath.IsAbs(name) || strings.HasPrefix(filepath.Clean(name), "..") {
			return fmt.Errorf("bad path %q in backup", h.Name)
		}
		dst := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dst, os.FileMode(h.Mode).Perm()); err != nil {
				return err
			}
			_ = os.Chmod(dst, os.FileMode(h.Mode).Perm())
			dirs = append(dirs, dirTime{dst, h.ModTime})
		case tar.TypeSymlink:
			os.RemoveAll(dst)
			if err := os.Symlink(h.Linkname, dst); err != nil {
				return err
			}
		case tar.TypeReg:
			os.RemoveAll(dst)
			out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, os.FileMode(h.Mode).Perm())
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			if err := out.Sync(); err != nil {
				out.Close()
				return err
			}
			out.Close()
			_ = os.Chmod(dst, os.FileMode(h.Mode).Perm())
			_ = os.Chtimes(dst, h.ModTime, h.ModTime)
		default:
			continue
		}
		_ = os.Lchown(dst, h.Uid, h.Gid)
	}
	for _, d := range dirs {
		_ = os.Chtimes(d.p, d.t, d.t)
	}
	return nil
}
