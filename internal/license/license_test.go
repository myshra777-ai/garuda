// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package license

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testKeys(t *testing.T) (ed25519.PrivateKey, map[string]ed25519.PublicKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return priv, map[string]ed25519.PublicKey{"k1": pub}
}

func useKeys(t *testing.T, keys map[string]ed25519.PublicKey) {
	t.Helper()
	old := trusted
	trusted = keys
	t.Cleanup(func() { trusted = old })
}

var now = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func sign(t *testing.T, priv ed25519.PrivateKey, c Claims) string {
	t.Helper()
	if c.KeyID == "" {
		c.KeyID = "k1"
	}
	if c.Expires == 0 {
		c.Expires = now.Add(30 * 24 * time.Hour).Unix()
	}
	tok, err := Sign(c, priv)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestParseValid(t *testing.T) {
	priv, keys := testKeys(t)
	tok := sign(t, priv, Claims{Licensee: "Acme", Products: []string{"harness", "teams", "other"}, Seats: 5})
	c, err := parseWith(tok, now, keys)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Has(ProductTeams) || !c.Has(ProductHarness) || c.Has("other") {
		t.Fatalf("products = %v", c.Products)
	}
	if c.Licensee != "Acme" || c.Seats != 5 {
		t.Fatalf("claims = %+v", c)
	}
}

func TestParseRejects(t *testing.T) {
	priv, keys := testKeys(t)
	_, otherPriv, _ := ed25519.GenerateKey(rand.Reader)
	good := sign(t, priv, Claims{Products: []string{"teams"}})
	parts := strings.Split(good, ".")
	tampered := parts[0] + "." + base64.RawURLEncoding.EncodeToString([]byte(`{"kid":"k1","products":["teams","harness"],"exp":9999999999}`)) + "." + parts[2]

	cases := []struct {
		name string
		tok  string
		keys map[string]ed25519.PublicKey
		want error
	}{
		{"empty", "", keys, ErrMalformed},
		{"garbage", "hello", keys, ErrMalformed},
		{"wrong prefix", "glk2." + parts[1] + "." + parts[2], keys, ErrMalformed},
		{"tampered claims", tampered, keys, ErrSignature},
		{"other signer same kid", sign(t, otherPriv, Claims{Products: []string{"teams"}}), keys, ErrSignature},
		{"unknown kid", sign(t, priv, Claims{KeyID: "k9", Products: []string{"teams"}}), keys, ErrUnknownSigner},
		{"expired", sign(t, priv, Claims{Products: []string{"teams"}, Expires: now.Add(-time.Second).Unix()}), keys, ErrExpired},
		{"expires exactly now", sign(t, priv, Claims{Products: []string{"teams"}, Expires: now.Unix()}), keys, ErrExpired},
		{"not yet", sign(t, priv, Claims{Products: []string{"teams"}, NotBefore: now.Add(time.Hour).Unix()}), keys, ErrNotYetValid},
		{"no known product", sign(t, priv, Claims{Products: []string{"enterprise"}}), keys, ErrNoProducts},
		{"no trusted keys", good, map[string]ed25519.PublicKey{}, ErrNoTrustedKeys},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseWith(tc.tok, now, tc.keys)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestSignNeedsExpiry(t *testing.T) {
	priv, _ := testKeys(t)
	if _, err := Sign(Claims{KeyID: "k1"}, priv); err == nil {
		t.Fatal("a key without expiry was signed")
	}
}

func TestStatus(t *testing.T) {
	priv, keys := testKeys(t)
	st := statusWith("", now, keys)
	if st.State != "none" || st.Products == nil {
		t.Fatalf("empty: %+v", st)
	}
	tok := sign(t, priv, Claims{Licensee: "Acme", Products: []string{"teams"}, Expires: now.Add(36 * time.Hour).Unix(), TeamsURL: "javascript:alert(1)", HarnessURL: "https://h.example"})
	st = statusWith(tok, now, keys)
	if st.State != "active" || st.DaysLeft != 2 || st.TeamsURL != "" || st.HarnessURL != "https://h.example" {
		t.Fatalf("active: %+v", st)
	}
	exp := sign(t, priv, Claims{Licensee: "Acme", Products: []string{"teams"}, Expires: now.Add(-time.Hour).Unix()})
	st = statusWith(exp, now, keys)
	if st.State != "expired" || len(st.Products) != 0 || st.Licensee != "Acme" || st.ExpiresAt == "" {
		t.Fatalf("expired: %+v", st)
	}
	if st := statusWith("glk1.x.y", now, keys); st.State != "invalid" {
		t.Fatalf("invalid: %+v", st)
	}
}

func TestActivateStoreRemove(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(EnvVar, "")
	priv, keys := testKeys(t)
	useKeys(t, keys)

	real := time.Now()
	good := sign(t, priv, Claims{Licensee: "Acme", Products: []string{"teams"}, Expires: real.Add(48 * time.Hour).Unix()})
	expired := sign(t, priv, Claims{Products: []string{"teams"}, Expires: real.Add(-time.Hour).Unix()})

	if _, err := Activate(expired, real); !errors.Is(err, ErrExpired) {
		t.Fatalf("expired key activated: %v", err)
	}
	if st := Current(real); st.State != "none" {
		t.Fatalf("expired key was stored: %+v", st)
	}
	st, err := Activate(good, real)
	if err != nil || st.State != "active" || st.Source != "file" || !st.CanChange {
		t.Fatalf("activate: %+v %v", st, err)
	}
	info, err := os.Stat(filepath.Join(home, ".garuda", "license.key"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("stored file: %v %v", info, err)
	}

	t.Setenv(EnvVar, expired)
	if st := Current(real); st.State != "expired" || st.Source != "env" || st.CanChange {
		t.Fatalf("env override: %+v", st)
	}
	t.Setenv(EnvVar, "")

	if err := Remove(); err != nil {
		t.Fatal(err)
	}
	if err := Remove(); err != nil {
		t.Fatalf("second remove: %v", err)
	}
	if st := Current(real); st.State != "none" {
		t.Fatalf("after remove: %+v", st)
	}
}

func TestParsePublicKeyLine(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	kid, got, err := ParsePublicKeyLine("2026-12:" + base64.StdEncoding.EncodeToString(pub))
	if err != nil || kid != "2026-12" || !got.Equal(pub) {
		t.Fatalf("%q %v", kid, err)
	}
	for _, bad := range []string{"", "nokid", ":abc", "k:not-base64!", "k:" + base64.StdEncoding.EncodeToString([]byte("short"))} {
		if _, _, err := ParsePublicKeyLine(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestShippedKeysParse(t *testing.T) {
	for _, line := range trustedKeyLines {
		if _, _, err := ParsePublicKeyLine(line); err != nil {
			t.Fatalf("trusted_keys.go line %q: %v", line, err)
		}
	}
}
