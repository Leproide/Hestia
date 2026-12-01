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
	d := &store.Data{}
	now := time.Now()
	code, dig, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if err := Add(d, "u1", dig, now, 48*time.Hour, true); err != nil {
		t.Fatal(err)
	}
	// Still valid after the QR lifetime, expired after 48 hours.
	if uid, ok := Take(&store.Data{PairingCodes: append([]*store.PairingCode(nil), d.PairingCodes...)}, dig, now.Add(47*time.Hour)); !ok || uid != "u1" {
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
