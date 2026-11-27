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
	"sync"
	"time"
)

// limiter counts events per key inside a fixed window and can impose a
// lockout. It is bounded in size to avoid memory exhaustion; when the table
// is full and cannot be pruned it fails CLOSED (new keys are treated as
// blocked), so flooding it with fresh keys cannot disable the protection.
type limiter struct {
	mu      sync.Mutex
	window  time.Duration
	max     int
	lockout time.Duration
	maxKeys int
	entries map[string]*limEntry
}

type limEntry struct {
	start       time.Time
	count       int
	lockedUntil time.Time
}

func newLimiter(window time.Duration, max int, lockout time.Duration) *limiter {
	return &limiter{window: window, max: max, lockout: lockout, maxKeys: 10_000,
		entries: make(map[string]*limEntry)}
}

// blocked reports whether key is currently locked out or over the limit.
func (l *limiter) blocked(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entries[key]
	if e == nil {
		if len(l.entries) >= l.maxKeys {
			l.pruneLocked(now)
			return len(l.entries) >= l.maxKeys
		}
		return false
	}
	if now.Before(e.lockedUntil) {
		return true
	}
	if now.Sub(e.start) > l.window {
		delete(l.entries, key)
		return false
	}
	return e.count >= l.max
}

// hit records an event (an attempt or a failure) for key.
func (l *limiter) hit(key string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entries[key]
	if e == nil || now.Sub(e.start) > l.window {
		if e == nil && len(l.entries) >= l.maxKeys {
			l.pruneLocked(now)
			if len(l.entries) >= l.maxKeys {
				// Still full: not tracked, but blocked() fails closed
				// for unknown keys while the table is full.
				return
			}
		}
		e = &limEntry{start: now}
		l.entries[key] = e
	}
	e.count++
	if l.lockout > 0 && e.count >= l.max {
		e.lockedUntil = now.Add(l.lockout)
	}
}

// reset clears the key (e.g. after a successful login).
func (l *limiter) reset(key string) {
	l.mu.Lock()
	delete(l.entries, key)
	l.mu.Unlock()
}

func (l *limiter) prune(now time.Time) {
	l.mu.Lock()
	l.pruneLocked(now)
	l.mu.Unlock()
}

func (l *limiter) pruneLocked(now time.Time) {
	for k, e := range l.entries {
		if now.Sub(e.start) > l.window && now.After(e.lockedUntil) {
			delete(l.entries, k)
		}
	}
}
