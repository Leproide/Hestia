// Hestia - shared lists for small groups
// Copyright (C) 2026 Leproide
// Author: https://github.com/Leproide
// SPDX-License-Identifier: GPL-3.0-or-later

package pairing

import (
	"strings"
	"testing"
	"time"

	"github.com/Leproide/Hestia/server/internal/store"
)

func TestLinkLifetimeAndCancel(t *testing.T) {
	d := &store.Data{Users: []*store.User{{ID: "u1", Active: true}, {ID: "u2", Active: true}}}
	now := time.Now()
	code, dig, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if err := Add(d, "u1", dig, now, 48*time.Hour, true, ""); err != nil {
		t.Fatal(err)
	}
	// Still valid after the QR lifetime, expired after 48 hours.
	if uid, ok := Take(&store.Data{PairingCodes: append([]*store.PairingCode(nil), d.PairingCodes...)}, dig, now.Add(47*time.Hour)); !ok || uid.UserID != "u1" {
		t.Fatal("link should be valid for 47h")
	}
	if _, ok := Take(&store.Data{PairingCodes: append([]*store.PairingCode(nil), d.PairingCodes...)}, dig, now.Add(49*time.Hour)); ok {
		t.Fatal("link must expire after 48h")
	}
	if Cancel(d, "u2", ID(dig)) {
		t.Fatal("another user cancelled the code")
	}
	if !Cancel(d, "u1", ID(dig)) || len(d.PairingCodes) != 0 {
		t.Fatal("owner could not cancel")
	}
	l := LinkURL("https://h.example.org", code)
	if !strings.HasPrefix(l, "https://h.example.org/pair#v=1&c=") || strings.Contains(l, "?") {
		t.Fatalf("code must be in the fragment only: %s", l)
	}
}

// The user is re-checked in the same store update: a code is never added
// for a user deleted or disabled after the request was validated.
func TestAddRefusesMissingOrInactiveUser(t *testing.T) {
	d := &store.Data{Users: []*store.User{{ID: "on", Active: true}, {ID: "off", Active: false}}}
	now := time.Now()
	for _, uid := range []string{"gone", "off"} {
		_, dig, _ := New()
		if err := Add(d, uid, dig, now, TTL, false, ""); err != ErrUser {
			t.Fatalf("%s: %v", uid, err)
		}
	}
	_, dig, _ := New()
	if err := Add(d, "on", dig, now, TTL, false, "admin1"); err != nil {
		t.Fatal(err)
	}
	if pc, ok := Take(d, dig, now); !ok || pc.IssuedBy != "admin1" {
		t.Fatal("issuer not recorded")
	}
}
