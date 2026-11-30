// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

const testVerifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk-and-some-more-chars"

type oauthHarness struct {
	t      *testing.T
	tr     *mcpHTTPTransport
	h      http.Handler
	idents []*mcpIdentity
}

func newOAuthHarness(t *testing.T) *oauthHarness {
	o := &oauthHarness{t: t}
	o.tr = newMCPHTTPTransport(testToken, nil, func(id *mcpIdentity) mcpSession {
		o.idents = append(o.idents, id)
		return &fakeSession{}
	})
	o.tr.auth = newMCPAuth([]byte("0123456789abcdef0123456789abcdef-test-secret"))
	o.h = o.tr.routes()
	return o
}

func (o *oauthHarness) do(method, path string, body string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Host = "garuda.example.com"
	req.Header.Set("X-Forwarded-Proto", "https")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	o.h.ServeHTTP(rec, req)
	return rec
}

func (o *oauthHarness) form(path string, v url.Values, hdr map[string]string) *httptest.ResponseRecorder {
	if hdr == nil {
		hdr = map[string]string{}
	}
	hdr["Content-Type"] = "application/x-www-form-urlencoded"
	return o.do(http.MethodPost, path, v.Encode(), hdr)
}

func (o *oauthHarness) register(method string) (string, string) {
	rec := o.do(http.MethodPost, "/oauth/register", `{"client_name":"Test App","redirect_uris":["https://app.example/cb"],"token_endpoint_auth_method":"`+method+`"}`, map[string]string{"Content-Type": "application/json"})
	if rec.Code != http.StatusCreated {
		o.t.Fatalf("register: %d %s", rec.Code, rec.Body)
	}
	var out map[string]interface{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	secret, _ := out["client_secret"].(string)
	return out["client_id"].(string), secret
}

func (o *oauthHarness) authorize(clientID, workspace, adminToken string) *httptest.ResponseRecorder {
	return o.form("/oauth/authorize", url.Values{
		"client_id": {clientID}, "redirect_uri": {"https://app.example/cb"}, "state": {"xyz"},
		"code_challenge": {pkceS256(testVerifier)}, "code_challenge_method": {"S256"},
		"workspace": {workspace}, "admin_token": {adminToken}, "decision": {"allow"},
	}, nil)
}

func codeFrom(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	if rec.Code != http.StatusFound {
		t.Fatalf("authorize: %d %s", rec.Code, rec.Body)
	}
	u, _ := url.Parse(rec.Header().Get("Location"))
	if u.Query().Get("state") != "xyz" || u.Query().Get("code") == "" {
		t.Fatalf("redirect %s", u)
	}
	return u.Query().Get("code")
}

func (o *oauthHarness) exchange(clientID, secret, code, verifier string) (int, map[string]interface{}) {
	v := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {"https://app.example/cb"}, "client_id": {clientID}, "code_verifier": {verifier}}
	if secret != "" {
		v.Set("client_secret", secret)
	}
	rec := o.form("/oauth/token", v, nil)
	var out map[string]interface{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestOAuthDiscovery(t *testing.T) {
	o := newOAuthHarness(t)
	rec := o.do(http.MethodPost, "/mcp", `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, nil)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Header().Get("WWW-Authenticate"), `resource_metadata="https://garuda.example.com/.well-known/oauth-protected-resource"`) {
		t.Fatalf("401 challenge: %d %q", rec.Code, rec.Header().Get("WWW-Authenticate"))
	}
	var prm, asm map[string]interface{}
	_ = json.Unmarshal(o.do(http.MethodGet, "/.well-known/oauth-protected-resource", "", nil).Body.Bytes(), &prm)
	_ = json.Unmarshal(o.do(http.MethodGet, "/.well-known/oauth-authorization-server", "", nil).Body.Bytes(), &asm)
	if prm["resource"] != "https://garuda.example.com/mcp" || asm["token_endpoint"] != "https://garuda.example.com/oauth/token" {
		t.Fatalf("metadata: %v %v", prm, asm)
	}
	// OAuth is off without an admin token.
	local := newMCPHTTPTransport("", nil, func(*mcpIdentity) mcpSession { return &fakeSession{} })
	local.auth = o.tr.auth
	r := httptest.NewRequest(http.MethodGet, "/.well-known/oauth-authorization-server", nil)
	r.Host = "127.0.0.1:8096"
	w := httptest.NewRecorder()
	local.routes().ServeHTTP(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatalf("OAuth served without an admin token: %d", w.Code)
	}
}

func TestOAuthFullFlowScopesTheSession(t *testing.T) {
	for _, method := range []string{"none", "client_secret_post"} {
		o := newOAuthHarness(t)
		clientID, secret := o.register(method)
		if (method == "none") != (secret == "") {
			t.Fatalf("%s: secret %q", method, secret)
		}
		page := o.do(http.MethodGet, "/oauth/authorize?response_type=code&client_id="+url.QueryEscape(clientID)+"&redirect_uri="+url.QueryEscape("https://app.example/cb")+"&state=xyz&code_challenge="+pkceS256(testVerifier)+"&code_challenge_method=S256", "", nil)
		if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Connect Test App to Garuda") {
			t.Fatalf("%s: consent page %d", method, page.Code)
		}
		code := codeFrom(t, o.authorize(clientID, "acme", testToken))
		status, tok := o.exchange(clientID, secret, code, testVerifier)
		if status != http.StatusOK || tok["access_token"] == nil || tok["refresh_token"] == nil {
			t.Fatalf("%s: token %d %v", method, status, tok)
		}
		access := tok["access_token"].(string)
		rec := o.do(http.MethodPost, "/mcp", `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, map[string]string{"Authorization": "Bearer " + access})
		if rec.Code != http.StatusOK || len(o.idents) != 1 || o.idents[0].Workspace != "acme" || o.idents[0].Kind != "oauth" {
			t.Fatalf("%s: initialize with token: %d %+v", method, rec.Code, o.idents)
		}
		sid := rec.Header().Get(mcpSessionHeader)
		// The same session cannot be used with another credential.
		if rec := o.do(http.MethodPost, "/mcp", `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, map[string]string{"Authorization": "Bearer " + testToken, mcpSessionHeader: sid}); rec.Code != http.StatusForbidden {
			t.Fatalf("%s: session reused by another credential: %d", method, rec.Code)
		}
		// Code reuse fails.
		if status, _ := o.exchange(clientID, secret, code, testVerifier); status != http.StatusBadRequest {
			t.Fatalf("%s: code reused: %d", method, status)
		}
		// Refresh works and keeps the workspace.
		v := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tok["refresh_token"].(string)}, "client_id": {clientID}}
		if secret != "" {
			v.Set("client_secret", secret)
		}
		ref := o.form("/oauth/token", v, nil)
		var rt map[string]interface{}
		_ = json.Unmarshal(ref.Body.Bytes(), &rt)
		if ref.Code != http.StatusOK {
			t.Fatalf("%s: refresh %d %s", method, ref.Code, ref.Body)
		}
		if id, ok := o.tr.auth.identityFor(rt["access_token"].(string)); !ok || id.Workspace != "acme" {
			t.Fatalf("%s: refreshed token %+v", method, id)
		}
	}
}

func TestOAuthRejects(t *testing.T) {
	o := newOAuthHarness(t)
	clientID, secret := o.register("client_secret_basic")

	if rec := o.authorize(clientID, "acme", "wrong-admin-token"); rec.Code != http.StatusForbidden {
		t.Errorf("wrong admin token: %d", rec.Code)
	}
	code := codeFrom(t, o.authorize(clientID, "acme", testToken))
	if status, _ := o.exchange(clientID, secret, code, testVerifier+"x"); status != http.StatusBadRequest {
		t.Errorf("wrong PKCE verifier: %d", status)
	}
	if status, _ := o.exchange(clientID, "bad-secret", code, testVerifier); status != http.StatusUnauthorized {
		t.Errorf("wrong client secret: %d", status)
	}
	other, otherSecret := o.register("client_secret_post")
	if status, _ := o.exchange(other, otherSecret, code, testVerifier); status != http.StatusBadRequest {
		t.Errorf("code used by another client: %d", status)
	}
	// Unregistered redirect URI: an error page, never a redirect.
	rec := o.do(http.MethodGet, "/oauth/authorize?response_type=code&client_id="+url.QueryEscape(clientID)+"&redirect_uri="+url.QueryEscape("https://evil.example/cb")+"&code_challenge=x&code_challenge_method=S256", "", nil)
	if rec.Code != http.StatusBadRequest || rec.Header().Get("Location") != "" {
		t.Errorf("unregistered redirect: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	// No PKCE.
	rec = o.do(http.MethodGet, "/oauth/authorize?response_type=code&client_id="+url.QueryEscape(clientID)+"&redirect_uri="+url.QueryEscape("https://app.example/cb"), "", nil)
	if loc, _ := url.Parse(rec.Header().Get("Location")); rec.Code != http.StatusFound || loc.Query().Get("error") != "invalid_request" {
		t.Errorf("missing PKCE: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	// Bad registrations.
	for _, body := range []string{`{"redirect_uris":["http://evil.example/cb"]}`, `{"redirect_uris":[]}`, `not json`} {
		if rec := o.do(http.MethodPost, "/oauth/register", body, map[string]string{"Content-Type": "application/json"}); rec.Code != http.StatusBadRequest {
			t.Errorf("register %s: %d", body, rec.Code)
		}
	}
	// Expired code.
	code2 := codeFrom(t, o.authorize(clientID, "acme", testToken))
	o.tr.auth.now = func() time.Time { return time.Now().Add(authCodeTTL + time.Minute) }
	if status, _ := o.exchange(clientID, secret, code2, testVerifier); status != http.StatusBadRequest {
		t.Errorf("expired code: %d", status)
	}
}

func TestOAuthWorkspaceLimitedByServerScope(t *testing.T) {
	o := newOAuthHarness(t)
	o.tr.envScope = &mcpScope{workspaces: []string{"acme"}}
	clientID, _ := o.register("none")
	if rec := o.authorize(clientID, "other", testToken); rec.Code != http.StatusForbidden {
		t.Errorf("workspace outside the server scope: %d", rec.Code)
	}
}

func TestWorkspaceKeys(t *testing.T) {
	o := newOAuthHarness(t)
	key := o.tr.auth.newWorkspaceKey("acme", "", "ci", 30)
	rec := o.do(http.MethodPost, "/mcp", `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, map[string]string{"Authorization": "Bearer " + key})
	if rec.Code != http.StatusOK || o.idents[0].Kind != "key" || o.idents[0].Workspace != "acme" {
		t.Fatalf("key: %d %+v", rec.Code, o.idents)
	}
	if s := o.idents[0].scope(); s == nil || s.apply(map[string]interface{}{"workspace": "other"}) == nil {
		t.Fatal("key scope does not refuse another workspace")
	}
	// Tampered or expired keys fail.
	if rec := o.do(http.MethodPost, "/mcp", `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, map[string]string{"Authorization": "Bearer " + key + "x"}); rec.Code != http.StatusUnauthorized {
		t.Errorf("tampered key: %d", rec.Code)
	}
	o.tr.auth.now = func() time.Time { return time.Now().Add(31 * 24 * time.Hour) }
	if _, ok := o.tr.auth.identityFor(key); ok {
		t.Error("expired key accepted")
	}
	// A refresh token or code is not an access credential.
	o.tr.auth.now = time.Now
	rt := o.tr.auth.issue(credClaims{Typ: credTypeRefresh, Workspace: "acme"})
	if _, ok := o.tr.auth.identityFor(rt); ok {
		t.Error("refresh token accepted as access")
	}
	// Signed by another server's secret.
	other := newMCPAuth([]byte("another-secret-another-secret-another-secret"))
	if _, ok := o.tr.auth.identityFor(other.newWorkspaceKey("acme", "", "", 0)); ok {
		t.Error("foreign key accepted")
	}
}

func TestRedirectMatches(t *testing.T) {
	if !redirectMatches("http://127.0.0.1:33418/callback", "http://127.0.0.1:51000/callback") {
		t.Error("loopback port should be flexible")
	}
	if redirectMatches("https://app.example/cb", "https://app.example/cb2") || redirectMatches("http://127.0.0.1/cb", "http://localhost/cb") {
		t.Error("mismatch accepted")
	}
}
