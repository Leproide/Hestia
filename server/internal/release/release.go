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

// Package release builds and verifies signed update packages.
//
// A package is a zip with manifest.json (version + SHA-256 of every file),
// manifest.sig (Ed25519 signature of the exact manifest bytes) and the
// files: bin/hestia-server-linux-{amd64,arm64,armv7}, install.sh, docs.
// The trusted public keys live in /etc/hestia/update.pub (root-owned): the
// web UI can never change them.
package release

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/Leproide/Hestia/server/internal/version"
)

const (
	MaxPackage  = 150 << 20
	maxFile     = 80 << 20
	maxTotal    = 300 << 20
	maxFiles    = 64
	ManifestSig = "manifest.sig"
	ManifestJS  = "manifest.json"
	pubHeader   = "hestia-update-pub-v1"
	keyHeader   = "hestia-update-key-v1"
)

var (
	ErrUnsigned  = errors.New("package is not signed")
	ErrSignature = errors.New("package signature is not valid for the trusted keys")
	ErrNoKeys    = errors.New("no trusted update key configured (/etc/hestia/update.pub)")
	fileNameRe   = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$`)
)

// FileEntry describes one packaged file.
type FileEntry struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	Exec   bool   `json:"exec,omitempty"`
}

// Manifest is the signed description of a package.
type Manifest struct {
	Name    string      `json:"name"`
	Version string      `json:"version"`
	Schema  int         `json:"schema"`
	Created time.Time   `json:"created"`
	Notes   string      `json:"notes,omitempty"`
	Files   []FileEntry `json:"files"`
}

// Signature file content.
type Signature struct {
	KeyID string `json:"keyId"`
	Sig   string `json:"sig"`
}

// ---- keys ----

// KeyID is a short fingerprint of a public key.
func KeyID(pub ed25519.PublicKey) string {
	s := sha256.Sum256(pub)
	return hex.EncodeToString(s[:8])
}

// GenerateKey returns PEM-like text files for the private and public key.
func GenerateKey() (privText, pubText string, id string, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", "", err
	}
	id = KeyID(pub)
	privText = fmt.Sprintf("%s %s\n%s\n", keyHeader, id, base64.StdEncoding.EncodeToString(priv.Seed()))
	pubText = fmt.Sprintf("# Hestia update signing key %s\n%s %s\n", id, pubHeader, base64.StdEncoding.EncodeToString(pub))
	return privText, pubText, id, nil
}

// ParsePrivate reads a key written by GenerateKey.
func ParsePrivate(text string) (ed25519.PrivateKey, error) {
	lines := strings.Fields(text)
	if len(lines) < 3 || lines[0] != keyHeader {
		return nil, errors.New("not a hestia update private key")
	}
	seed, err := base64.StdEncoding.DecodeString(lines[2])
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("bad private key")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

// ParsePublic reads every trusted key in text (comments allowed).
func ParsePublic(text string) ([]ed25519.PublicKey, error) {
	var keys []ed25519.PublicKey
	for _, ln := range strings.Split(text, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		f := strings.Fields(ln)
		if len(f) != 2 || f[0] != pubHeader {
			return nil, fmt.Errorf("bad public key line %q", ln)
		}
		b, err := base64.StdEncoding.DecodeString(f[1])
		if err != nil || len(b) != ed25519.PublicKeySize {
			return nil, errors.New("bad public key")
		}
		keys = append(keys, ed25519.PublicKey(b))
	}
	return keys, nil
}

// LoadTrusted reads the trusted key file; a missing file yields ErrNoKeys.
func LoadTrusted(path string) ([]ed25519.PublicKey, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNoKeys
	}
	if err != nil {
		return nil, err
	}
	keys, err := ParsePublic(string(b))
	if err == nil && len(keys) == 0 {
		err = ErrNoKeys
	}
	return keys, err
}

// ---- packing ----

// Pack builds a package zip from dir (all regular files below it). When
// priv is nil the package is unsigned (installable only by the installer
// with --allow-unsigned, never by the web updater).
func Pack(dir, out, ver string, schema int, notes string, priv ed25519.PrivateKey) (*Manifest, error) {
	if !version.Valid(ver) {
		return nil, fmt.Errorf("invalid version %q", ver)
	}
	m := &Manifest{Name: "hestia", Version: version.Clean(ver), Schema: schema, Created: time.Now().UTC(), Notes: notes}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s: not a regular file", p)
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		if rel == ManifestJS || rel == ManifestSig || !fileNameRe.MatchString(rel) {
			return fmt.Errorf("unexpected file name %q", rel)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		s := sha256.Sum256(b)
		// Executable bits come from the package layout, not from the file
		// system of the machine that packs (Windows has none).
		m.Files = append(m.Files, FileEntry{Path: rel, SHA256: hex.EncodeToString(s[:]), Size: int64(len(b)), Exec: ExecPath(rel)})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(m.Files, func(i, j int) bool { return m.Files[i].Path < m.Files[j].Path })
	mb, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	f, err := os.Create(out)
	if err != nil {
		return nil, err
	}
	zw := zip.NewWriter(f)
	add := func(name string, data []byte, mode os.FileMode) error {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: m.Created}
		h.SetMode(mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	err = add(ManifestJS, mb, 0o644)
	if err == nil && priv != nil {
		sig := Signature{KeyID: KeyID(priv.Public().(ed25519.PublicKey)), Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(priv, mb))}
		sb, _ := json.Marshal(sig)
		err = add(ManifestSig, sb, 0o644)
	}
	for _, fe := range m.Files {
		if err != nil {
			break
		}
		var b []byte
		if b, err = os.ReadFile(filepath.Join(dir, filepath.FromSlash(fe.Path))); err == nil {
			mode := os.FileMode(0o644)
			if fe.Exec {
				mode = 0o755
			}
			err = add(fe.Path, b, mode)
		}
	}
	if cerr := zw.Close(); err == nil {
		err = cerr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(out)
		return nil, err
	}
	return m, nil
}

// ExecPath tells which packaged files are executables: the binaries under
// bin/ and the shell scripts.
func ExecPath(rel string) bool {
	return strings.HasPrefix(rel, "bin/") || strings.HasSuffix(rel, ".sh")
}

// ---- verification ----

// Package is an opened, verified package.
type Package struct {
	Manifest Manifest
	Signed   bool
	KeyID    string
	zr       *zip.ReadCloser
	files    map[string]*zip.File
}

// Close releases the zip.
func (p *Package) Close() error { return p.zr.Close() }

// Open verifies the package at path. keys == nil skips the signature check
// (only the installer does that, with --allow-unsigned); otherwise a valid
// signature from one of keys is mandatory. Every listed file is hashed and
// files not listed in the manifest are refused.
func Open(pkgPath string, keys []ed25519.PublicKey, requireSig bool) (*Package, error) {
	st, err := os.Stat(pkgPath)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > MaxPackage {
		return nil, errors.New("package too large or not a regular file")
	}
	zr, err := zip.OpenReader(pkgPath)
	if err != nil {
		return nil, fmt.Errorf("not a valid package: %w", err)
	}
	p := &Package{zr: zr, files: map[string]*zip.File{}}
	fail := func(e error) (*Package, error) { zr.Close(); return nil, e }
	if len(zr.File) > maxFiles+2 {
		return fail(errors.New("too many files in package"))
	}
	for _, f := range zr.File {
		if !fileNameRe.MatchString(f.Name) || path.Clean(f.Name) != f.Name || p.files[f.Name] != nil || !f.Mode().IsRegular() {
			return fail(fmt.Errorf("bad entry %q in package", f.Name))
		}
		p.files[f.Name] = f
	}
	mb, err := p.read(ManifestJS, 1<<20)
	if err != nil {
		return fail(fmt.Errorf("manifest: %w", err))
	}
	if sf := p.files[ManifestSig]; sf != nil {
		sb, err := p.read(ManifestSig, 4096)
		if err != nil {
			return fail(err)
		}
		var sig Signature
		raw, derr := []byte(nil), json.Unmarshal(sb, &sig)
		if derr == nil {
			raw, derr = base64.StdEncoding.DecodeString(sig.Sig)
		}
		if derr != nil {
			return fail(ErrSignature)
		}
		for _, k := range keys {
			if ed25519.Verify(k, mb, raw) {
				p.Signed, p.KeyID = true, KeyID(k)
				break
			}
		}
		if requireSig && !p.Signed {
			return fail(ErrSignature)
		}
	} else if requireSig {
		return fail(ErrUnsigned)
	}
	if err := json.Unmarshal(mb, &p.Manifest); err != nil {
		return fail(errors.New("manifest is not valid JSON"))
	}
	m := &p.Manifest
	if m.Name != "hestia" || !version.Valid(m.Version) || len(m.Files) == 0 || len(m.Files) > maxFiles {
		return fail(errors.New("manifest is not a Hestia package"))
	}
	listed := map[string]bool{ManifestJS: true, ManifestSig: true}
	var total int64
	for _, fe := range m.Files {
		f := p.files[fe.Path]
		if f == nil || listed[fe.Path] || fe.Size < 0 || fe.Size > maxFile {
			return fail(fmt.Errorf("manifest entry %q missing or invalid", fe.Path))
		}
		listed[fe.Path] = true
		total += fe.Size
		b, err := p.read(fe.Path, maxFile)
		if err != nil {
			return fail(err)
		}
		s := sha256.Sum256(b)
		if int64(len(b)) != fe.Size || hex.EncodeToString(s[:]) != fe.SHA256 {
			return fail(fmt.Errorf("checksum mismatch for %s", fe.Path))
		}
	}
	if total > maxTotal {
		return fail(errors.New("package too large"))
	}
	for name := range p.files {
		if !listed[name] {
			return fail(fmt.Errorf("file %q is not in the manifest", name))
		}
	}
	return p, nil
}

func (p *Package) read(name string, limit int64) ([]byte, error) {
	f := p.files[name]
	if f == nil {
		return nil, fmt.Errorf("%s missing", name)
	}
	if f.UncompressedSize64 > uint64(limit) {
		return nil, fmt.Errorf("%s too large", name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	var b bytes.Buffer
	if _, err := io.Copy(&b, io.LimitReader(rc, limit+1)); err != nil {
		return nil, err
	}
	if int64(b.Len()) > limit {
		return nil, fmt.Errorf("%s too large", name)
	}
	return b.Bytes(), nil
}

// ExtractFile writes one verified file to dst (mode 0755 for executables).
func (p *Package) ExtractFile(name, dst string) error {
	var fe *FileEntry
	for i := range p.Manifest.Files {
		if p.Manifest.Files[i].Path == name {
			fe = &p.Manifest.Files[i]
		}
	}
	if fe == nil {
		return fmt.Errorf("%s not in package", name)
	}
	b, err := p.read(name, maxFile)
	if err != nil {
		return err
	}
	s := sha256.Sum256(b)
	if hex.EncodeToString(s[:]) != fe.SHA256 {
		return fmt.Errorf("checksum mismatch for %s", name)
	}
	mode := os.FileMode(0o644)
	if fe.Exec {
		mode = 0o755
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, b, mode); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// BinaryName is the packaged server binary for this machine.
func BinaryName() string {
	arch := runtime.GOARCH
	if arch == "arm" {
		arch = "armv7"
	}
	return "bin/hestia-server-linux-" + arch
}

// ---- repositories ----

// NormalizeRepoURL accepts https://host/owner/repo(.git) and returns the
// canonical form.
func NormalizeRepoURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || len(raw) > 200 {
		return "", errors.New("invalid repository URL")
	}
	parts := strings.Split(strings.TrimSuffix(strings.Trim(u.Path, "/"), ".git"), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", errors.New("repository URL must be https://host/owner/repo")
	}
	seg := regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	if !seg.MatchString(parts[0]) || !seg.MatchString(parts[1]) {
		return "", errors.New("invalid repository URL")
	}
	return "https://" + strings.ToLower(u.Host) + "/" + parts[0] + "/" + parts[1], nil
}

// LatestReleaseAPI returns the JSON endpoint describing the latest release
// (GitHub, or Gitea / Forgejo for any other host).
func LatestReleaseAPI(repo string) (string, error) {
	n, err := NormalizeRepoURL(repo)
	if err != nil {
		return "", err
	}
	u, _ := url.Parse(n)
	if u.Host == "github.com" {
		return "https://api.github.com/repos" + u.Path + "/releases/latest", nil
	}
	return "https://" + u.Host + "/api/v1/repos" + u.Path + "/releases/latest", nil
}

// AssetName is the expected package file name in a release.
func AssetName(ver string) string { return "hestia-" + version.Clean(ver) + ".zip" }

// VerifyDir checks an extracted package (the installer runs from one):
// every manifest file must match, and the signature is checked when keys
// are given. It returns the manifest and whether it was signed by keys.
func VerifyDir(dir string, keys []ed25519.PublicKey, requireSig bool) (*Manifest, bool, error) {
	mb, err := os.ReadFile(filepath.Join(dir, ManifestJS))
	if err != nil {
		return nil, false, fmt.Errorf("manifest: %w", err)
	}
	signed := false
	if sb, err := os.ReadFile(filepath.Join(dir, ManifestSig)); err == nil {
		var sig Signature
		if json.Unmarshal(sb, &sig) == nil {
			if raw, err := base64.StdEncoding.DecodeString(sig.Sig); err == nil {
				for _, k := range keys {
					if ed25519.Verify(k, mb, raw) {
						signed = true
					}
				}
			}
		}
	}
	if requireSig && !signed {
		return nil, false, ErrSignature
	}
	var m Manifest
	if err := json.Unmarshal(mb, &m); err != nil || m.Name != "hestia" || !version.Valid(m.Version) {
		return nil, false, errors.New("not a Hestia package manifest")
	}
	for _, fe := range m.Files {
		if !fileNameRe.MatchString(fe.Path) {
			return nil, false, fmt.Errorf("bad path %q", fe.Path)
		}
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(fe.Path)))
		if err != nil {
			return nil, false, err
		}
		s := sha256.Sum256(b)
		if hex.EncodeToString(s[:]) != fe.SHA256 || int64(len(b)) != fe.Size {
			return nil, false, fmt.Errorf("checksum mismatch for %s", fe.Path)
		}
	}
	return &m, signed, nil
}
