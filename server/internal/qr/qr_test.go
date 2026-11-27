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

package qr

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersions(t *testing.T) {
	for _, n := range []int{1, 14, 30, 60, 120, 200, 300, 412} {
		c, err := Encode(strings.Repeat("a", n))
		if err != nil {
			t.Fatalf("len %d: %v", n, err)
		}
		if c.Size < 21 || c.Size > 77 {
			t.Fatalf("size %d", c.Size)
		}
	}
	if _, err := Encode(strings.Repeat("a", 413)); err != ErrTooLong {
		t.Fatal("expected ErrTooLong")
	}
}

// TestDecodeWithOpenCV round-trips through an independent decoder when
// python3 + OpenCV are available (skipped otherwise).
func TestDecodeWithOpenCV(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not available")
	}
	if exec.Command("python3", "-c", "import cv2").Run() != nil {
		t.Skip("OpenCV not available")
	}
	texts := []string{
		"hello",
		"otpauth://totp/Hestia:mauro?algorithm=SHA1&digits=6&issuer=Hestia&period=30&secret=JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP",
		"hestia://pair?v=1&s=https%3A%2F%2Fhestia.example.org&c=ABCDE-FGHIJ-KLMNO-PQRST",
		strings.Repeat("0123456789abcdef", 18),
	}
	dir := t.TempDir()
	for i, txt := range texts {
		c, err := Encode(txt)
		if err != nil {
			t.Fatal(err)
		}
		const scale, q = 8, 4
		n := (c.Size + 2*q) * scale
		img := image.NewGray(image.Rect(0, 0, n, n))
		for y := 0; y < n; y++ {
			for x := 0; x < n; x++ {
				mx, my := x/scale-q, y/scale-q
				v := uint8(255)
				if mx >= 0 && my >= 0 && mx < c.Size && my < c.Size && c.Modules[my][mx] {
					v = 0
				}
				img.SetGray(x, y, color.Gray{v})
			}
		}
		p := filepath.Join(dir, "q.png")
		f, _ := os.Create(p)
		_ = png.Encode(f, img)
		f.Close()
		out, err := exec.Command("python3", "-c",
			"import cv2,sys;d,_,_=cv2.QRCodeDetector().detectAndDecode(cv2.imread(sys.argv[1]));sys.stdout.write(d)", p).Output()
		if err != nil {
			t.Fatal(err)
		}
		if string(out) != txt {
			t.Fatalf("case %d: decoded %q", i, out)
		}
	}
}
