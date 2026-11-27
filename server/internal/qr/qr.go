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

// Package qr is a small QR Code encoder (ISO/IEC 18004): byte mode, error
// correction level M, versions 1-15 (up to 412 bytes), automatic mask
// choice. It follows the structure of Project Nayuki's reference encoder and
// is used for TOTP enrolment and device pairing codes, both on the web page
// (SVG) and in the installer terminal (Unicode half blocks).
package qr

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// Code is a square matrix of modules; true = dark.
type Code struct {
	Size    int
	Modules [][]bool
	fn      [][]bool
	version int
}

// ErrTooLong is returned when the text does not fit version 15-M.
var ErrTooLong = errors.New("qr: text too long")

// Level M tables, index = version (1..15).
var eccPerBlock = [16]int{0, 10, 16, 26, 18, 24, 16, 18, 22, 22, 26, 30, 22, 22, 24, 24}
var numBlocks = [16]int{0, 1, 1, 1, 2, 2, 4, 4, 4, 5, 5, 5, 8, 9, 9, 10}

const maxVersion = 15

func rawModules(ver int) int {
	r := (16*ver+128)*ver + 64
	if ver >= 2 {
		na := ver/7 + 2
		r -= (25*na-10)*na - 55
		if ver >= 7 {
			r -= 36
		}
	}
	return r
}

func dataCodewords(ver int) int {
	return rawModules(ver)/8 - eccPerBlock[ver]*numBlocks[ver]
}

// Encode builds the symbol for text.
func Encode(text string) (*Code, error) {
	data := []byte(text)
	ver := 0
	for v := 1; v <= maxVersion; v++ {
		cc := 8
		if v >= 10 {
			cc = 16
		}
		if 4+cc+8*len(data) <= dataCodewords(v)*8 {
			ver = v
			break
		}
	}
	if ver == 0 {
		return nil, ErrTooLong
	}
	// Bit stream: mode 0100, count, payload, terminator, padding.
	var bits []bool
	put := func(v, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, (v>>i)&1 == 1)
		}
	}
	put(4, 4)
	if ver >= 10 {
		put(len(data), 16)
	} else {
		put(len(data), 8)
	}
	for _, b := range data {
		put(int(b), 8)
	}
	capBits := dataCodewords(ver) * 8
	for i := 0; i < 4 && len(bits) < capBits; i++ {
		bits = append(bits, false)
	}
	for len(bits)%8 != 0 {
		bits = append(bits, false)
	}
	for pad := 0xEC; len(bits) < capBits; pad ^= 0xEC ^ 0x11 {
		put(pad, 8)
	}
	cw := make([]byte, len(bits)/8)
	for i, b := range bits {
		if b {
			cw[i/8] |= 1 << (7 - i%8)
		}
	}

	c := newCode(ver)
	c.drawFunctionPatterns()
	c.drawCodewords(interleave(ver, cw))
	best, bestScore := 0, -1
	for m := 0; m < 8; m++ {
		c.applyMask(m)
		c.drawFormat(m)
		if s := c.penalty(); bestScore < 0 || s < bestScore {
			best, bestScore = m, s
		}
		c.applyMask(m) // XOR again = undo
	}
	c.applyMask(best)
	c.drawFormat(best)
	c.fn = nil
	return c, nil
}

func newCode(ver int) *Code {
	size := ver*4 + 17
	c := &Code{Size: size, version: ver}
	c.Modules = make([][]bool, size)
	c.fn = make([][]bool, size)
	for i := range c.Modules {
		c.Modules[i] = make([]bool, size)
		c.fn[i] = make([]bool, size)
	}
	return c
}

func (c *Code) set(x, y int, dark bool) {
	c.Modules[y][x] = dark
	c.fn[y][x] = true
}

func (c *Code) drawFunctionPatterns() {
	n := c.Size
	for i := 0; i < n; i++ {
		c.set(6, i, i%2 == 0)
		c.set(i, 6, i%2 == 0)
	}
	c.finder(3, 3)
	c.finder(n-4, 3)
	c.finder(3, n-4)
	pos := alignmentPositions(c.version)
	for i, a := range pos {
		for j, b := range pos {
			if (i == 0 && j == 0) || (i == 0 && j == len(pos)-1) || (i == len(pos)-1 && j == 0) {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					c.set(a+dx, b+dy, max(abs(dx), abs(dy)) != 1)
				}
			}
		}
	}
	c.drawFormat(0) // reserve; overwritten after masking
	if c.version >= 7 {
		rem := c.version
		for i := 0; i < 12; i++ {
			rem = (rem << 1) ^ ((rem >> 11) * 0x1F25)
		}
		v := c.version<<12 | rem
		for i := 0; i < 18; i++ {
			bit := (v>>i)&1 == 1
			a, b := n-11+i%3, i/3
			c.set(a, b, bit)
			c.set(b, a, bit)
		}
	}
}

func (c *Code) finder(cx, cy int) {
	for dy := -4; dy <= 4; dy++ {
		for dx := -4; dx <= 4; dx++ {
			x, y := cx+dx, cy+dy
			if x < 0 || y < 0 || x >= c.Size || y >= c.Size {
				continue
			}
			d := max(abs(dx), abs(dy))
			c.set(x, y, d != 2 && d != 4)
		}
	}
}

func alignmentPositions(ver int) []int {
	if ver == 1 {
		return nil
	}
	na := ver/7 + 2
	step := (ver*4 + na*2 + 1) / (na*2 - 2) * 2
	size := ver*4 + 17
	res := []int{6}
	for pos := size - 7; len(res) < na; pos -= step {
		res = append([]int{6}, append([]int{pos}, res[1:]...)...)
	}
	return res
}

func (c *Code) drawFormat(mask int) {
	data := 0<<3 | mask // level M = 00
	rem := data
	for i := 0; i < 10; i++ {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	bits := (data<<10 | rem) ^ 0x5412
	bit := func(i int) bool { return (bits>>i)&1 == 1 }
	for i := 0; i <= 5; i++ {
		c.set(8, i, bit(i))
	}
	c.set(8, 7, bit(6))
	c.set(8, 8, bit(7))
	c.set(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		c.set(14-i, 8, bit(i))
	}
	n := c.Size
	for i := 0; i < 8; i++ {
		c.set(n-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		c.set(8, n-15+i, bit(i))
	}
	c.set(8, n-8, true)
}

func interleave(ver int, data []byte) []byte {
	nb, ecc := numBlocks[ver], eccPerBlock[ver]
	raw := rawModules(ver) / 8
	short := nb - raw%nb
	shortLen := raw / nb // total length (data+ecc) of a short block
	div := rsDivisor(ecc)
	var blocks, eccs [][]byte
	k := 0
	for i := 0; i < nb; i++ {
		n := shortLen - ecc
		if i >= short {
			n++
		}
		d := data[k : k+n]
		k += n
		blocks = append(blocks, d)
		eccs = append(eccs, rsRemainder(d, div))
	}
	var out []byte
	for i := 0; i <= shortLen-ecc; i++ {
		for _, b := range blocks {
			if i < len(b) {
				out = append(out, b[i])
			}
		}
	}
	for i := 0; i < ecc; i++ {
		for _, e := range eccs {
			out = append(out, e[i])
		}
	}
	return out
}

func gfMul(x, y byte) byte {
	z := 0
	for i := 7; i >= 0; i-- {
		z = (z << 1) ^ ((z >> 7) * 0x11D)
		z ^= int((y>>i)&1) * int(x)
	}
	return byte(z)
}

func rsDivisor(degree int) []byte {
	r := make([]byte, degree)
	r[degree-1] = 1
	root := byte(1)
	for i := 0; i < degree; i++ {
		for j := range r {
			r[j] = gfMul(r[j], root)
			if j+1 < len(r) {
				r[j] ^= r[j+1]
			}
		}
		root = gfMul(root, 2)
	}
	return r
}

func rsRemainder(data, div []byte) []byte {
	r := make([]byte, len(div))
	for _, b := range data {
		f := b ^ r[0]
		copy(r, r[1:])
		r[len(r)-1] = 0
		for i := range r {
			r[i] ^= gfMul(div[i], f)
		}
	}
	return r
}

func (c *Code) drawCodewords(data []byte) {
	i := 0
	n := c.Size
	for right := n - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := 0; vert < n; vert++ {
			for j := 0; j < 2; j++ {
				x := right - j
				y := vert
				if (right+1)&2 == 0 {
					y = n - 1 - vert
				}
				if !c.fn[y][x] && i < len(data)*8 {
					c.Modules[y][x] = (data[i>>3]>>(7-i&7))&1 == 1
					i++
				}
			}
		}
	}
}

func (c *Code) applyMask(m int) {
	for y := 0; y < c.Size; y++ {
		for x := 0; x < c.Size; x++ {
			if c.fn[y][x] {
				continue
			}
			var inv bool
			switch m {
			case 0:
				inv = (x+y)%2 == 0
			case 1:
				inv = y%2 == 0
			case 2:
				inv = x%3 == 0
			case 3:
				inv = (x+y)%3 == 0
			case 4:
				inv = (x/3+y/2)%2 == 0
			case 5:
				inv = x*y%2+x*y%3 == 0
			case 6:
				inv = (x*y%2+x*y%3)%2 == 0
			case 7:
				inv = ((x+y)%2+x*y%3)%2 == 0
			}
			if inv {
				c.Modules[y][x] = !c.Modules[y][x]
			}
		}
	}
}

// penalty implements the four ISO rules (runs, 2x2 blocks, finder-like
// patterns, dark balance).
func (c *Code) penalty() int {
	n := c.Size
	at := func(x, y int, col bool) bool {
		if col {
			return c.Modules[x][y]
		}
		return c.Modules[y][x]
	}
	score := 0
	pat := []bool{true, false, true, true, true, false, true}
	for _, col := range []bool{false, true} {
		for y := 0; y < n; y++ {
			run := 1
			for x := 1; x <= n; x++ {
				if x < n && at(x, y, col) == at(x-1, y, col) {
					run++
					continue
				}
				if run >= 5 {
					score += 3 + run - 5
				}
				run = 1
			}
			for x := 0; x+7 <= n; x++ {
				match := true
				for k, p := range pat {
					if at(x+k, y, col) != p {
						match = false
						break
					}
				}
				if !match {
					continue
				}
				light := func(from, to int) bool {
					for k := from; k < to; k++ {
						if k >= 0 && k < n && at(k, y, col) {
							return false
						}
					}
					return true
				}
				if light(x-4, x) || light(x+7, x+11) {
					score += 40
				}
			}
		}
	}
	dark := 0
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if c.Modules[y][x] {
				dark++
			}
			if x+1 < n && y+1 < n {
				v := c.Modules[y][x]
				if c.Modules[y][x+1] == v && c.Modules[y+1][x] == v && c.Modules[y+1][x+1] == v {
					score += 3
				}
			}
		}
	}
	total := n * n
	k := (abs(dark*20-total*10)+total-1)/total - 1
	if k > 0 {
		score += k * 10
	}
	return score
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// SVG renders the code with a 4-module quiet zone.
func (c *Code) SVG() string {
	const q = 4
	n := c.Size + 2*q
	var p strings.Builder
	for y := 0; y < c.Size; y++ {
		for x := 0; x < c.Size; x++ {
			if c.Modules[y][x] {
				fmt.Fprintf(&p, "M%d %dh1v1h-1z", x+q, y+q)
			}
		}
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="%s"/></svg>`,
		n, n, n, n, p.String())
}

// DataURI returns the SVG as a data: URI (usable in <img src>).
func (c *Code) DataURI() string {
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(c.SVG()))
}

// Terminal renders the code with Unicode upper half blocks and explicit
// ANSI black/white colours, so it scans on dark and light terminals alike.
func (c *Code) Terminal() string {
	const q = 2
	n := c.Size + 2*q
	dark := func(x, y int) bool {
		x, y = x-q, y-q
		return x >= 0 && y >= 0 && x < c.Size && y < c.Size && c.Modules[y][x]
	}
	var b strings.Builder
	for y := 0; y < n; y += 2 {
		for x := 0; x < n; x++ {
			fg, bg := 97, 107 // white
			if dark(x, y) {
				fg = 30
			}
			if dark(x, y+1) {
				bg = 40
			}
			fmt.Fprintf(&b, "\x1b[%d;%dm▀", fg, bg)
		}
		b.WriteString("\x1b[0m\n")
	}
	return b.String()
}
