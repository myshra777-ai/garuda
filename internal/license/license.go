// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

// Package license checks the access keys that unlock Garuda Teams and
// Garuda Harness in the dashboard.
//
// A key is issued by Garuda, names the products it unlocks and expires on a
// fixed date. It is signed with Ed25519: this package only holds the public
// half (trusted_keys.go), so keys can be checked offline, with no network
// call, but cannot be made here.
//
// Key format: "glk1.<base64url claims JSON>.<base64url signature>", where the
// signature covers "glk1." followed by the claims part.
package license

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Prefix starts every Garuda access key.
const Prefix = "glk1"

// Products a key can unlock.
const (
	ProductTeams   = "teams"
	ProductHarness = "harness"
)

// Claims is the signed body of an access key.
type Claims struct {
	ID         string   `json:"jti"`
	KeyID      string   `json:"kid"`
	Licensee   string   `json:"sub"`
	Email      string   `json:"email,omitempty"`
	Products   []string `json:"products"`
	Seats      int      `json:"seats,omitempty"`
	TeamsURL   string   `json:"teams_url,omitempty"`
	HarnessURL string   `json:"harness_url,omitempty"`
	IssuedAt   int64    `json:"iat"`
	NotBefore  int64    `json:"nbf,omitempty"`
	Expires    int64    `json:"exp"`
}

// Has reports whether the key unlocks product.
func (c *Claims) Has(product string) bool {
	if c == nil {
		return false
	}
	for _, p := range c.Products {
		if p == product {
			return true
		}
	}
	return false
}

var (
	ErrMalformed     = errors.New("this is not a Garuda access key")
	ErrUnknownSigner = errors.New("this key was not issued for this build of Garuda")
	ErrSignature     = errors.New("this key has been altered or is damaged")
	ErrExpired       = errors.New("this key has expired")
	ErrNotYetValid   = errors.New("this key is not valid yet")
	ErrNoProducts    = errors.New("this key does not unlock any product")
	ErrNoTrustedKeys = errors.New("this build of Garuda cannot check access keys; install an official release")
)

// trusted maps a key id to the public key that verifies keys carrying it.
// It is filled from trustedKeyLines (trusted_keys.go).
var trusted = map[string]ed25519.PublicKey{}

func init() {
	for _, line := range trustedKeyLines {
		kid, pub, err := ParsePublicKeyLine(line)
		if err == nil {
			trusted[kid] = pub
		}
	}
}

// ParsePublicKeyLine reads "<kid>:<base64 public key>", the form the
// issuing tool prints.
func ParsePublicKeyLine(line string) (string, ed25519.PublicKey, error) {
	kid, b64, ok := strings.Cut(strings.TrimSpace(line), ":")
	if !ok || kid == "" {
		return "", nil, errors.New("want <key id>:<base64 public key>")
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return "", nil, errors.New("public key must be 32 bytes, base64")
	}
	return kid, ed25519.PublicKey(raw), nil
}

// Parse checks a key's form, signer, signature and dates, and returns its
// claims.
func Parse(token string, now time.Time) (*Claims, error) {
	return parseWith(token, now, trusted)
}

func parseWith(token string, now time.Time, keys map[string]ed25519.PublicKey) (*Claims, error) {
	token = strings.TrimSpace(token)
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != Prefix || len(token) > 8192 {
		return nil, ErrMalformed
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, ErrMalformed
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, ErrMalformed
	}
	var c Claims
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, ErrMalformed
	}
	if len(keys) == 0 {
		return nil, ErrNoTrustedKeys
	}
	pub, ok := keys[c.KeyID]
	if !ok {
		return nil, ErrUnknownSigner
	}
	if !ed25519.Verify(pub, []byte(Prefix+"."+parts[1]), sig) {
		return nil, ErrSignature
	}
	if c.Expires == 0 {
		return nil, ErrMalformed
	}
	n := now.Unix()
	if c.NotBefore != 0 && n < c.NotBefore {
		return &c, ErrNotYetValid
	}
	if n >= c.Expires {
		return &c, ErrExpired
	}
	known := c.Products[:0:0]
	for _, p := range c.Products {
		if p == ProductTeams || p == ProductHarness {
			known = append(known, p)
		}
	}
	if len(known) == 0 {
		return &c, ErrNoProducts
	}
	sort.Strings(known)
	c.Products = known
	return &c, nil
}

// Sign makes a key. It is used by Garuda's private issuing tool and by tests;
// the engine never holds a private key.
func Sign(c Claims, priv ed25519.PrivateKey) (string, error) {
	if c.KeyID == "" || c.Expires == 0 {
		return "", errors.New("a key needs a key id and an expiry")
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(raw)
	sig := ed25519.Sign(priv, []byte(Prefix+"."+body))
	return Prefix + "." + body + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// Status is what the dashboard and CLI show. It never contains the key.
type Status struct {
	State      string   `json:"state"` // none, active, expired, invalid
	Message    string   `json:"message,omitempty"`
	Licensee   string   `json:"licensee,omitempty"`
	Email      string   `json:"email,omitempty"`
	Products   []string `json:"products"`
	Seats      int      `json:"seats,omitempty"`
	TeamsURL   string   `json:"teams_url,omitempty"`
	HarnessURL string   `json:"harness_url,omitempty"`
	IssuedAt   string   `json:"issued_at,omitempty"`
	ExpiresAt  string   `json:"expires_at,omitempty"`
	DaysLeft   int      `json:"days_left"`
	KeyID      string   `json:"key_id,omitempty"`
	Source     string   `json:"source,omitempty"` // env or file
	CanChange  bool     `json:"can_change"`       // false when GARUDA_LICENSE sets the key
}

// StatusOf describes a key (empty: no key) at time now.
func StatusOf(token string, now time.Time) Status {
	return statusWith(token, now, trusted)
}

func statusWith(token string, now time.Time, keys map[string]ed25519.PublicKey) Status {
	st := Status{State: "none", Products: []string{}}
	if strings.TrimSpace(token) == "" {
		return st
	}
	c, err := parseWith(token, now, keys)
	if c != nil {
		st.Licensee, st.Email, st.Seats, st.KeyID = c.Licensee, c.Email, c.Seats, c.KeyID
		st.TeamsURL, st.HarnessURL = safeURL(c.TeamsURL), safeURL(c.HarnessURL)
		if c.IssuedAt > 0 {
			st.IssuedAt = time.Unix(c.IssuedAt, 0).UTC().Format(time.RFC3339)
		}
		st.ExpiresAt = time.Unix(c.Expires, 0).UTC().Format(time.RFC3339)
	}
	switch {
	case err == nil:
		st.State = "active"
		st.Products = c.Products
		st.DaysLeft = int((c.Expires - now.Unix() + 86399) / 86400)
	case errors.Is(err, ErrExpired):
		st.State = "expired"
		st.Message = err.Error()
	default:
		st.State = "invalid"
		st.Message = err.Error()
	}
	return st
}

// safeURL keeps only http(s) links, so a key cannot carry a javascript: URL
// into the dashboard.
func safeURL(u string) string {
	l := strings.ToLower(strings.TrimSpace(u))
	if strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "http://") {
		return strings.TrimSpace(u)
	}
	return ""
}

// EnvVar, when set, supplies the key and overrides the stored file.
const EnvVar = "GARUDA_LICENSE"

// Path is where an activated key is stored: ~/.garuda/license.key.
func Path() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}
	return filepath.Join(home, ".garuda", "license.key"), nil
}

// Load returns the current key and where it came from ("env", "file", or
// "" when there is none).
func Load() (token, source string) {
	if v := strings.TrimSpace(os.Getenv(EnvVar)); v != "" {
		return v, "env"
	}
	p, err := Path()
	if err != nil {
		return "", ""
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return "", ""
	}
	if v := strings.TrimSpace(string(data)); v != "" {
		return v, "file"
	}
	return "", ""
}

// Current is the status of the key in use now.
func Current(now time.Time) Status {
	token, source := Load()
	st := StatusOf(token, now)
	st.Source = source
	st.CanChange = source != "env"
	return st
}

// Activate checks a key and, if it is valid now, stores it (0600).
func Activate(token string, now time.Time) (Status, error) {
	token = strings.TrimSpace(token)
	if _, err := Parse(token, now); err != nil {
		return StatusOf(token, now), err
	}
	p, err := Path()
	if err != nil {
		return Status{}, err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return Status{}, err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, []byte(token+"\n"), 0o600); err != nil {
		return Status{}, err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return Status{}, err
	}
	return Current(now), nil
}

// Remove deletes the stored key. It does not affect GARUDA_LICENSE.
func Remove() error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
