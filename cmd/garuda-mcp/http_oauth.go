// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

// OAuth 2.1 for MCP over HTTP, so web apps (claude.ai, ChatGPT, the Gemini
// app) and other clients that sign in with OAuth can connect.
//
// Implements what the MCP authorization specification (2025-06-18) asks a
// server for: protected-resource metadata (RFC 9728), authorization-server
// metadata (RFC 8414), dynamic client registration (RFC 7591), and the
// authorization-code grant with PKCE S256 plus refresh tokens. The person
// approving a connection proves they run the server by entering its admin
// token on the consent page, and picks the one workspace the client may use.
//
// OAuth is only offered when GARUDA_MCP_HTTP_TOKEN is set.

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// publicBaseURL is the server's external URL: GARUDA_MCP_PUBLIC_URL, or
// what the request says (tunnels and proxies set X-Forwarded-*).
func publicBaseURL(r *http.Request) string {
	if v := strings.TrimRight(strings.TrimSpace(os.Getenv("GARUDA_MCP_PUBLIC_URL")), "/"); v != "" {
		return v
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if p := r.Header.Get("X-Forwarded-Proto"); p == "https" || p == "http" {
		scheme = p
	}
	host := r.Host
	if h := r.Header.Get("X-Forwarded-Host"); h != "" {
		host = strings.TrimSpace(strings.Split(h, ",")[0])
	}
	return scheme + "://" + host
}

func (t *mcpHTTPTransport) oauthEnabled() bool { return t.token != "" && t.auth != nil }

func (t *mcpHTTPTransport) oauthRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/.well-known/oauth-protected-resource", t.handleResourceMetadata)
	mux.HandleFunc("/.well-known/oauth-protected-resource/mcp", t.handleResourceMetadata)
	mux.HandleFunc("/.well-known/oauth-authorization-server", t.handleASMetadata)
	mux.HandleFunc("/oauth/register", t.handleRegister)
	mux.HandleFunc("/oauth/authorize", t.handleAuthorize)
	mux.HandleFunc("/oauth/token", t.handleToken)
}

func (t *mcpHTTPTransport) handleResourceMetadata(w http.ResponseWriter, r *http.Request) {
	if !t.oauthEnabled() {
		http.NotFound(w, r)
		return
	}
	base := publicBaseURL(r)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"resource":                 base + "/mcp",
		"authorization_servers":    []string{base},
		"bearer_methods_supported": []string{"header"},
		"resource_name":            "Garuda",
	})
}

func (t *mcpHTTPTransport) handleASMetadata(w http.ResponseWriter, r *http.Request) {
	if !t.oauthEnabled() {
		http.NotFound(w, r)
		return
	}
	base := publicBaseURL(r)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"issuer":                                base,
		"authorization_endpoint":                base + "/oauth/authorize",
		"token_endpoint":                        base + "/oauth/token",
		"registration_endpoint":                 base + "/oauth/register",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"none", "client_secret_post", "client_secret_basic"},
		"scopes_supported":                      []string{"mcp"},
	})
}

func oauthError(w http.ResponseWriter, status int, code, desc string) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, status, map[string]string{"error": code, "error_description": desc})
}

// validRedirectURI accepts https URLs, and http only on a loopback host (for
// desktop and CLI clients, RFC 8252).
func validRedirectURI(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Fragment != "" || u.Host == "" {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
		return isLoopbackHost(u.Hostname())
	default:
		return false
	}
}

// redirectMatches compares a requested redirect URI with a registered one;
// for loopback http URIs the port may differ (RFC 8252 section 7.3).
func redirectMatches(registered, requested string) bool {
	if registered == requested {
		return true
	}
	a, err1 := url.Parse(registered)
	b, err2 := url.Parse(requested)
	if err1 != nil || err2 != nil || a.Scheme != "http" || b.Scheme != "http" {
		return false
	}
	return isLoopbackHost(a.Hostname()) && a.Hostname() == b.Hostname() && a.Path == b.Path && a.RawQuery == b.RawQuery
}

// registerClient issues a client id (and a secret for confidential clients).
func (t *mcpHTTPTransport) registerClient(name string, redirects []string, public bool) (string, string) {
	id := t.auth.issue(credClaims{Typ: credTypeClient, Name: name, Redirects: redirects, Public: public})
	if public {
		return id, ""
	}
	return id, t.auth.clientSecret(id)
}

func (t *mcpHTTPTransport) handleRegister(w http.ResponseWriter, r *http.Request) {
	if !t.oauthEnabled() {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		oauthError(w, http.StatusMethodNotAllowed, "invalid_request", "use POST")
		return
	}
	var req struct {
		RedirectURIs            []string `json:"redirect_uris"`
		ClientName              string   `json:"client_name"`
		TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_client_metadata", "body must be JSON client metadata")
		return
	}
	if len(req.RedirectURIs) == 0 || len(req.RedirectURIs) > 10 {
		oauthError(w, http.StatusBadRequest, "invalid_redirect_uri", "give 1 to 10 redirect_uris")
		return
	}
	for _, u := range req.RedirectURIs {
		if !validRedirectURI(u) {
			oauthError(w, http.StatusBadRequest, "invalid_redirect_uri", "redirect URIs must be https, or http on localhost: "+u)
			return
		}
	}
	method := req.TokenEndpointAuthMethod
	if method == "" {
		method = "client_secret_basic"
	}
	if method != "none" && method != "client_secret_post" && method != "client_secret_basic" {
		oauthError(w, http.StatusBadRequest, "invalid_client_metadata", "unsupported token_endpoint_auth_method")
		return
	}
	name := req.ClientName
	if len(name) > 100 {
		name = name[:100]
	}
	id, secret := t.registerClient(name, req.RedirectURIs, method == "none")
	resp := map[string]interface{}{
		"client_id":                  id,
		"client_id_issued_at":        t.auth.now().Unix(),
		"client_name":                name,
		"redirect_uris":              req.RedirectURIs,
		"token_endpoint_auth_method": method,
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
	}
	if secret != "" {
		resp["client_secret"] = secret
		resp["client_secret_expires_at"] = 0
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, resp)
}

var consentTemplate = template.Must(template.New("consent").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Connect to Garuda</title>
<style>
body{font-family:system-ui,sans-serif;background:#f6f6f3;color:#1b1d1a;margin:0;padding:24px}
main{max-width:440px;margin:40px auto;background:#fff;border:1px solid #ddd;border-radius:10px;padding:28px}
h1{font-size:20px;margin:0 0 8px} p{line-height:1.5;font-size:14px;color:#444}
label{display:block;font-size:13px;font-weight:600;margin:16px 0 6px}
input{width:100%;box-sizing:border-box;padding:9px 10px;border:1px solid #bbb;border-radius:6px;font-size:14px}
.row{display:flex;gap:10px;margin-top:22px} button{flex:1;padding:10px;border-radius:6px;font-size:14px;cursor:pointer}
.go{background:#1b1d1a;color:#fff;border:0} .no{background:#fff;border:1px solid #bbb}
.err{color:#9b1c1c;font-size:13px;margin-top:10px}
</style></head><body><main>
<h1>Connect {{.ClientName}} to Garuda</h1>
<p>{{.ClientName}} is asking to use Garuda's tools on one workspace. It will be able to read that workspace's code map, rules and checks, and run Garuda's tools on it.</p>
<form method="post" action="/oauth/authorize">
<input type="hidden" name="client_id" value="{{.ClientID}}">
<input type="hidden" name="redirect_uri" value="{{.RedirectURI}}">
<input type="hidden" name="state" value="{{.State}}">
<input type="hidden" name="code_challenge" value="{{.Challenge}}">
<input type="hidden" name="code_challenge_method" value="S256">
<label for="workspace">Workspace</label>
<input id="workspace" name="workspace" value="{{.Workspace}}" required>
<label for="admin_token">Server admin token</label>
<input id="admin_token" name="admin_token" type="password" autocomplete="off" required>
<p>The admin token is the server's GARUDA_MCP_HTTP_TOKEN. Entering it shows you run this server.</p>
{{if .Error}}<div class="err">{{.Error}}</div>{{end}}
<div class="row"><button class="no" name="decision" value="deny">Deny</button><button class="go" name="decision" value="allow">Allow</button></div>
</form></main></body></html>`))

type consentPage struct {
	ClientName, ClientID, RedirectURI, State, Challenge, Workspace, Error string
}

func redirectWith(w http.ResponseWriter, r *http.Request, redirect string, params url.Values) {
	u, _ := url.Parse(redirect)
	q := u.Query()
	for k, vs := range params {
		for _, v := range vs {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

func (t *mcpHTTPTransport) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	if !t.oauthEnabled() {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	clientID := r.Form.Get("client_id")
	redirect := r.Form.Get("redirect_uri")
	client, err := t.auth.verify(clientID, credTypeClient)
	if err != nil {
		http.Error(w, "unknown client; register it first", http.StatusBadRequest)
		return
	}
	ok := false
	for _, reg := range client.Redirects {
		if redirectMatches(reg, redirect) {
			ok = true
			break
		}
	}
	if !ok {
		// Never redirect to an unregistered URI.
		http.Error(w, "redirect_uri is not registered for this client", http.StatusBadRequest)
		return
	}
	state := r.Form.Get("state")
	fail := func(code, desc string) {
		redirectWith(w, r, redirect, url.Values{"error": {code}, "error_description": {desc}, "state": {state}})
	}
	if r.Method == http.MethodGet && r.Form.Get("response_type") != "code" {
		fail("unsupported_response_type", "only response_type=code is supported")
		return
	}
	challenge := r.Form.Get("code_challenge")
	if challenge == "" || r.Form.Get("code_challenge_method") != "S256" {
		fail("invalid_request", "PKCE with code_challenge_method=S256 is required")
		return
	}
	name := client.Name
	if name == "" {
		name = "An application"
	}
	page := consentPage{ClientName: name, ClientID: clientID, RedirectURI: redirect, State: state, Challenge: challenge, Workspace: t.defaultWorkspace()}

	switch r.Method {
	case http.MethodGet:
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Cache-Control", "no-store")
		_ = consentTemplate.Execute(w, page)
	case http.MethodPost:
		if r.Form.Get("decision") != "allow" {
			fail("access_denied", "the request was denied")
			return
		}
		if !t.checkAdminToken(r.Form.Get("admin_token")) {
			page.Error = "That admin token is not right."
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_ = consentTemplate.Execute(w, page)
			return
		}
		ws := strings.TrimSpace(r.Form.Get("workspace"))
		if ws == "" || (t.envScope != nil && t.envScope.apply(map[string]interface{}{"workspace": ws}) != nil) {
			page.Error = "That workspace is not available on this server."
			page.Workspace = ws
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_ = consentTemplate.Execute(w, page)
			return
		}
		tid := ""
		if t.envScope != nil {
			tid = t.envScope.tenantID
		}
		code := t.auth.issue(credClaims{
			Typ: credTypeCode, ClientID: clientID, Redirect: redirect, Challenge: challenge,
			Workspace: ws, TenantID: tid, Expires: t.auth.now().Add(authCodeTTL).Unix(),
		})
		redirectWith(w, r, redirect, url.Values{"code": {code}, "state": {state}})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (t *mcpHTTPTransport) defaultWorkspace() string {
	if t.envScope != nil && len(t.envScope.workspaces) > 0 {
		return t.envScope.workspaces[0]
	}
	if v := strings.TrimSpace(os.Getenv("GARUDA_WORKSPACE")); v != "" {
		return v
	}
	return "default"
}

// clientCredentials reads client_id/client_secret from Basic auth or the form.
func clientCredentials(r *http.Request) (string, string) {
	if id, secret, ok := r.BasicAuth(); ok {
		id, _ = url.QueryUnescape(id)
		secret, _ = url.QueryUnescape(secret)
		return id, secret
	}
	return r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
}

func pkceS256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (t *mcpHTTPTransport) handleToken(w http.ResponseWriter, r *http.Request) {
	if !t.oauthEnabled() {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		oauthError(w, http.StatusMethodNotAllowed, "invalid_request", "use POST")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_request", "bad form body")
		return
	}
	clientID, clientSecret := clientCredentials(r)
	client, err := t.auth.verify(clientID, credTypeClient)
	if err != nil {
		oauthError(w, http.StatusUnauthorized, "invalid_client", "unknown client")
		return
	}
	if !client.Public && !t.auth.checkClientSecret(clientID, clientSecret) {
		oauthError(w, http.StatusUnauthorized, "invalid_client", "client authentication failed")
		return
	}

	var ws, tid string
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		code, err := t.auth.verify(r.PostForm.Get("code"), credTypeCode)
		if err != nil || code.ClientID != clientID {
			oauthError(w, http.StatusBadRequest, "invalid_grant", "authorization code is invalid or expired")
			return
		}
		if code.Redirect != r.PostForm.Get("redirect_uri") {
			oauthError(w, http.StatusBadRequest, "invalid_grant", "redirect_uri does not match the authorization request")
			return
		}
		verifier := r.PostForm.Get("code_verifier")
		if len(verifier) < 43 || len(verifier) > 128 || pkceS256(verifier) != code.Challenge {
			oauthError(w, http.StatusBadRequest, "invalid_grant", "PKCE verification failed")
			return
		}
		if !t.auth.consumeCode(code) {
			oauthError(w, http.StatusBadRequest, "invalid_grant", "authorization code was already used")
			return
		}
		ws, tid = code.Workspace, code.TenantID
	case "refresh_token":
		rt, err := t.auth.verify(r.PostForm.Get("refresh_token"), credTypeRefresh)
		if err != nil || rt.ClientID != clientID {
			oauthError(w, http.StatusBadRequest, "invalid_grant", "refresh token is invalid or expired")
			return
		}
		ws, tid = rt.Workspace, rt.TenantID
	default:
		oauthError(w, http.StatusBadRequest, "unsupported_grant_type", "use authorization_code or refresh_token")
		return
	}

	now := t.auth.now()
	access := t.auth.issue(credClaims{Typ: credTypeAccess, ClientID: clientID, Workspace: ws, TenantID: tid, Expires: now.Add(accessTokenTTL).Unix()})
	refresh := t.auth.issue(credClaims{Typ: credTypeRefresh, ClientID: clientID, Workspace: ws, TenantID: tid, Expires: now.Add(refreshTokenTTL).Unix()})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"access_token":  access,
		"token_type":    "Bearer",
		"expires_in":    int(accessTokenTTL / time.Second),
		"refresh_token": refresh,
		"scope":         "mcp",
	})
}

// wwwAuthenticate is the challenge on 401: it points OAuth clients at the
// resource metadata when OAuth is available.
func (t *mcpHTTPTransport) wwwAuthenticate(r *http.Request) string {
	if t.oauthEnabled() {
		return `Bearer realm="garuda-mcp", resource_metadata="` + publicBaseURL(r) + `/.well-known/oauth-protected-resource"`
	}
	return `Bearer realm="garuda-mcp"`
}
