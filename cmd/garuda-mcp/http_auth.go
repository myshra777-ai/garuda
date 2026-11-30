// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

// Credentials for MCP over HTTP.
//
// Three kinds of bearer credential are accepted:
//   - the server's admin token (GARUDA_MCP_HTTP_TOKEN): full access;
//   - workspace API keys (`garuda-mcp keys create`): one workspace;
//   - OAuth access tokens issued by the server's own authorization
//     endpoints (http_oauth.go): one workspace, for web apps.
//
// Keys, OAuth clients, codes and tokens are self-contained and signed with
// a server secret (HMAC-SHA256), so no database table is needed. Rotating
// the secret revokes all of them at once.

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	credPrefix = "gm1"

	credTypeKey     = "key"
	credTypeAccess  = "access"
	credTypeRefresh = "refresh"
	credTypeCode    = "code"
	credTypeClient  = "client"

	accessTokenTTL  = time.Hour
	refreshTokenTTL = 30 * 24 * time.Hour
	authCodeTTL     = 5 * time.Minute
)

// credClaims is the signed body of every credential.
type credClaims struct {
	Typ       string   `json:"typ"`
	ID        string   `json:"jti"`
	Name      string   `json:"name,omitempty"`
	ClientID  string   `json:"cid,omitempty"`
	Workspace string   `json:"ws,omitempty"`
	TenantID  string   `json:"tid,omitempty"`
	Redirect  string   `json:"rur,omitempty"` // code: the redirect URI it was issued for
	Challenge string   `json:"cc,omitempty"`  // code: PKCE S256 challenge
	Redirects []string `json:"rus,omitempty"` // client: registered redirect URIs
	Public    bool     `json:"pub,omitempty"` // client: no client secret
	IssuedAt  int64    `json:"iat"`
	Expires   int64    `json:"exp,omitempty"` // 0: does not expire
}

// mcpIdentity is who an HTTP request acts as.
type mcpIdentity struct {
	Kind      string // local, admin, key, oauth
	Subject   string // key or client id
	Workspace string
	TenantID  string
}

// sessionKey ties a session to the credential that opened it.
func (i *mcpIdentity) sessionKey() string {
	if i == nil {
		return ""
	}
	return i.Kind + "|" + i.Subject + "|" + i.TenantID + "|" + i.Workspace
}

// scope returns the tenant and workspace this identity is limited to, or
// nil for full access.
func (i *mcpIdentity) scope() *mcpScope {
	if i == nil || i.Workspace == "" {
		return nil
	}
	return &mcpScope{tenantID: i.TenantID, workspaces: []string{i.Workspace}}
}

type mcpAuth struct {
	secret []byte
	now    func() time.Time

	mu       sync.Mutex
	usedJTIs map[string]int64 // authorization codes already exchanged
}

func newMCPAuth(secret []byte) *mcpAuth {
	return &mcpAuth{secret: secret, now: time.Now, usedJTIs: map[string]int64{}}
}

// loadMCPSecret returns GARUDA_MCP_HTTP_SECRET, or the secret stored in
// ~/.garuda/mcp-http-secret, creating it (0600) on first use. `garuda-mcp
// keys create` and the server read the same file, so keys made on the
// command line work on the server.
func loadMCPSecret() ([]byte, error) {
	if v := strings.TrimSpace(os.Getenv("GARUDA_MCP_HTTP_SECRET")); v != "" {
		if len(v) < 32 {
			return nil, errors.New("GARUDA_MCP_HTTP_SECRET must be at least 32 characters")
		}
		return []byte(v), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("find home directory for the MCP secret: %w", err)
	}
	path := filepath.Join(home, ".garuda", "mcp-http-secret")
	if data, err := os.ReadFile(path); err == nil {
		if s := strings.TrimSpace(string(data)); len(s) >= 32 {
			return []byte(s), nil
		}
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	s := hex.EncodeToString(buf)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, []byte(s+"\n"), 0o600); err != nil {
		return nil, err
	}
	return []byte(s), nil
}

func randomID() string {
	buf := make([]byte, 12)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func (a *mcpAuth) mac(body string) []byte {
	m := hmac.New(sha256.New, a.secret)
	m.Write([]byte(credPrefix + "." + body))
	return m.Sum(nil)
}

// issue signs claims into a credential string.
func (a *mcpAuth) issue(c credClaims) string {
	if c.ID == "" {
		c.ID = randomID()
	}
	if c.IssuedAt == 0 {
		c.IssuedAt = a.now().Unix()
	}
	raw, _ := json.Marshal(c)
	body := base64.RawURLEncoding.EncodeToString(raw)
	return credPrefix + "." + body + "." + base64.RawURLEncoding.EncodeToString(a.mac(body))
}

// verify checks a credential's signature, type and expiry.
func (a *mcpAuth) verify(token, typ string) (*credClaims, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 || parts[0] != credPrefix {
		return nil, errors.New("not a Garuda credential")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, a.mac(parts[1])) {
		return nil, errors.New("bad signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("bad encoding")
	}
	var c credClaims
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, errors.New("bad claims")
	}
	if c.Typ != typ {
		return nil, fmt.Errorf("credential is a %s, not a %s", c.Typ, typ)
	}
	if c.Expires != 0 && a.now().Unix() >= c.Expires {
		return nil, errors.New("credential expired")
	}
	return &c, nil
}

// clientSecret is derived from the client id, so it needs no storage.
func (a *mcpAuth) clientSecret(clientID string) string {
	m := hmac.New(sha256.New, a.secret)
	m.Write([]byte("client-secret:" + clientID))
	return hex.EncodeToString(m.Sum(nil))
}

func (a *mcpAuth) checkClientSecret(clientID, secret string) bool {
	return subtle.ConstantTimeCompare([]byte(a.clientSecret(clientID)), []byte(secret)) == 1
}

// consumeCode marks an authorization code as used; a second use fails.
func (a *mcpAuth) consumeCode(c *credClaims) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now().Unix()
	for id, exp := range a.usedJTIs {
		if exp < now {
			delete(a.usedJTIs, id)
		}
	}
	if _, used := a.usedJTIs[c.ID]; used {
		return false
	}
	a.usedJTIs[c.ID] = c.Expires
	return true
}

// newWorkspaceKey issues a workspace API key. days <= 0: no expiry.
func (a *mcpAuth) newWorkspaceKey(workspace, tenantID, name string, days int) string {
	c := credClaims{Typ: credTypeKey, Workspace: workspace, TenantID: tenantID, Name: name}
	if days > 0 {
		c.Expires = a.now().Add(time.Duration(days) * 24 * time.Hour).Unix()
	}
	return a.issue(c)
}

// identityFor resolves a bearer credential that is not the admin token.
func (a *mcpAuth) identityFor(token string) (*mcpIdentity, bool) {
	if a == nil {
		return nil, false
	}
	if c, err := a.verify(token, credTypeKey); err == nil && c.Workspace != "" {
		return &mcpIdentity{Kind: "key", Subject: c.ID, Workspace: c.Workspace, TenantID: c.TenantID}, true
	}
	if c, err := a.verify(token, credTypeAccess); err == nil && c.Workspace != "" {
		return &mcpIdentity{Kind: "oauth", Subject: c.ClientID, Workspace: c.Workspace, TenantID: c.TenantID}, true
	}
	return nil, false
}
