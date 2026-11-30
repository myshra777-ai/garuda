// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

// Streamable HTTP transport (MCP 2025-06-18), so a client can add Garuda by
// URL instead of launching a local process: POST http://host:port/mcp.
//
// Scope: one self-hosted workspace per server, protected by a bearer token.
// Each MCP session gets its own MCPServer value (the per-session fields:
// client name, session row, orientation) sharing the store and engines.
// Requests within a session run one at a time, as they do over stdio.
// Responses are plain JSON; the server opens no SSE stream, so GET /mcp
// answers 405 as the specification allows.

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	mcpSessionHeader     = "Mcp-Session-Id"
	mcpHTTPMaxBody       = 4 << 20
	mcpHTTPMaxSessions   = 256
	mcpHTTPSessionIdle   = 30 * time.Minute
	defaultMCPHTTPListen = "127.0.0.1:8096"
)

// mcpSession is what the transport needs from one MCP session.
type mcpSession interface {
	handleRequest(MCPRequest) MCPResponse
	closeSession(ctx context.Context, reason string)
}

type httpSession struct {
	mu       sync.Mutex // one request at a time, as over stdio
	handler  mcpSession
	lastUsed time.Time
}

// mcpHTTPTransport serves MCP over HTTP.
type mcpHTTPTransport struct {
	token          string
	allowedOrigins map[string]bool
	newSession     func() mcpSession
	now            func() time.Time

	mu       sync.Mutex
	sessions map[string]*httpSession
}

func newMCPHTTPTransport(token string, allowedOrigins []string, newSession func() mcpSession) *mcpHTTPTransport {
	t := &mcpHTTPTransport{
		token:          token,
		allowedOrigins: map[string]bool{},
		newSession:     newSession,
		now:            time.Now,
		sessions:       map[string]*httpSession{},
	}
	for _, o := range allowedOrigins {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			t.allowedOrigins[strings.ToLower(o)] = true
		}
	}
	return t
}

func (t *mcpHTTPTransport) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", t.serveMCP)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":"ok"}`)
	})
	return mux
}

func (t *mcpHTTPTransport) serveMCP(w http.ResponseWriter, r *http.Request) {
	if !t.hostAllowed(r.Host) {
		http.Error(w, "this server has no token, so it only answers requests addressed to localhost; set GARUDA_MCP_HTTP_TOKEN to serve it through a tunnel or proxy", http.StatusForbidden)
		return
	}
	if !t.originAllowed(r.Header.Get("Origin")) {
		http.Error(w, "origin not allowed", http.StatusForbidden)
		return
	}
	if !t.authorized(r.Header.Get("Authorization")) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="garuda-mcp"`)
		http.Error(w, "missing or invalid bearer token", http.StatusUnauthorized)
		return
	}
	switch r.Method {
	case http.MethodPost:
		t.handlePost(w, r)
	case http.MethodDelete:
		t.handleDelete(w, r)
	default:
		w.Header().Set("Allow", "POST, DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (t *mcpHTTPTransport) handlePost(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, mcpHTTPMaxBody))
	if err != nil {
		writeRPCError(w, http.StatusRequestEntityTooLarge, nil, -32600, "request body too large")
		return
	}
	trimmed := strings.TrimSpace(string(body))
	if strings.HasPrefix(trimmed, "[") {
		writeRPCError(w, http.StatusBadRequest, nil, -32600, "JSON-RPC batches are not supported; send one message per request")
		return
	}
	var req MCPRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeRPCError(w, http.StatusBadRequest, nil, -32700, "Parse error: "+err.Error())
		return
	}

	if req.Method == "initialize" {
		id, sess, err := t.createSession()
		if err != nil {
			writeRPCError(w, http.StatusServiceUnavailable, req.ID, -32000, err.Error())
			return
		}
		resp := t.run(sess, req)
		w.Header().Set(mcpSessionHeader, id)
		writeJSON(w, http.StatusOK, resp)
		return
	}

	sid := r.Header.Get(mcpSessionHeader)
	if sid == "" {
		writeRPCError(w, http.StatusBadRequest, req.ID, -32600, "missing "+mcpSessionHeader+" header; send initialize first")
		return
	}
	sess := t.lookup(sid)
	if sess == nil {
		// 404 tells the client to start a new session.
		writeRPCError(w, http.StatusNotFound, req.ID, -32001, "session not found or expired")
		return
	}

	// Notifications and responses carry no id and get no JSON-RPC reply.
	if req.ID == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeJSON(w, http.StatusOK, t.run(sess, req))
}

func (t *mcpHTTPTransport) handleDelete(w http.ResponseWriter, r *http.Request) {
	sid := r.Header.Get(mcpSessionHeader)
	t.mu.Lock()
	sess := t.sessions[sid]
	delete(t.sessions, sid)
	t.mu.Unlock()
	if sess == nil {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}
	sess.handler.closeSession(context.Background(), "client_delete")
	w.WriteHeader(http.StatusNoContent)
}

func (t *mcpHTTPTransport) run(sess *httpSession, req MCPRequest) MCPResponse {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	sess.lastUsed = t.now()
	return sess.handler.handleRequest(req)
}

func (t *mcpHTTPTransport) createSession() (string, *httpSession, error) {
	t.expireIdle()
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.sessions) >= mcpHTTPMaxSessions {
		return "", nil, errors.New("too many open sessions; close one or retry later")
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, fmt.Errorf("session id: %w", err)
	}
	id := hex.EncodeToString(buf)
	sess := &httpSession{handler: t.newSession(), lastUsed: t.now()}
	t.sessions[id] = sess
	return id, sess, nil
}

func (t *mcpHTTPTransport) lookup(id string) *httpSession {
	t.expireIdle()
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.sessions[id]
}

// expireIdle closes sessions unused for mcpHTTPSessionIdle.
func (t *mcpHTTPTransport) expireIdle() {
	cutoff := t.now().Add(-mcpHTTPSessionIdle)
	var stale []*httpSession
	t.mu.Lock()
	for id, s := range t.sessions {
		if s.mu.TryLock() {
			idle := s.lastUsed.Before(cutoff)
			s.mu.Unlock()
			if idle {
				stale = append(stale, s)
				delete(t.sessions, id)
			}
		}
	}
	t.mu.Unlock()
	for _, s := range stale {
		s.handler.closeSession(context.Background(), "idle_timeout")
	}
}

// closeAll ends every session, for shutdown.
func (t *mcpHTTPTransport) closeAll(reason string) {
	t.mu.Lock()
	all := t.sessions
	t.sessions = map[string]*httpSession{}
	t.mu.Unlock()
	for _, s := range all {
		s.handler.closeSession(context.Background(), reason)
	}
}

func (t *mcpHTTPTransport) authorized(header string) bool {
	if t.token == "" {
		return true // only allowed on a loopback address; see checkHTTPListen
	}
	const prefix = "Bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return false
	}
	got := strings.TrimSpace(header[len(prefix):])
	return subtle.ConstantTimeCompare([]byte(got), []byte(t.token)) == 1
}

// hostAllowed: without a token the server only answers requests addressed
// to localhost. A tunnel or reverse proxy forwards public traffic to the
// loopback address, so the listen address alone does not show that the
// server is exposed; the Host header does. This also blocks DNS rebinding.
func (t *mcpHTTPTransport) hostAllowed(hostHeader string) bool {
	if t.token != "" {
		return true
	}
	host := hostHeader
	if h, _, err := net.SplitHostPort(hostHeader); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	return host == "" || isLoopbackHost(host)
}

// originAllowed blocks DNS-rebinding: a browser page may only call the
// server from localhost or from an origin listed in
// GARUDA_MCP_HTTP_ALLOWED_ORIGINS. Clients that send no Origin (desktop
// apps, CLIs, server-side connectors) are allowed.
func (t *mcpHTTPTransport) originAllowed(origin string) bool {
	if origin == "" {
		return true
	}
	o := strings.ToLower(strings.TrimRight(origin, "/"))
	if t.allowedOrigins[o] {
		return true
	}
	u, err := url.Parse(o)
	if err != nil {
		return false
	}
	return isLoopbackHost(u.Hostname())
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// checkHTTPListen refuses to serve without a token on anything but a
// loopback address.
func checkHTTPListen(addr, token string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("invalid listen address %q: %w", addr, err)
	}
	if token == "" && !isLoopbackHost(host) {
		return fmt.Errorf("refusing to listen on %s without GARUDA_MCP_HTTP_TOKEN; set a token or listen on 127.0.0.1", addr)
	}
	if token != "" && len(token) < 24 {
		return errors.New("GARUDA_MCP_HTTP_TOKEN must be at least 24 characters")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeRPCError(w http.ResponseWriter, status int, id interface{}, code int, msg string) {
	writeJSON(w, status, MCPResponse{JSONRPC: "2.0", ID: id, Error: &MCPError{Code: code, Message: msg}})
}

// httpListenFromArgs returns the listen address when garuda-mcp was started
// with --http[=addr] or GARUDA_MCP_HTTP_ADDR, and "" for stdio.
func httpListenFromArgs(args []string) string {
	for i, a := range args {
		switch {
		case a == "--http":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				return args[i+1]
			}
			if env := strings.TrimSpace(os.Getenv("GARUDA_MCP_HTTP_ADDR")); env != "" {
				return env
			}
			return defaultMCPHTTPListen
		case strings.HasPrefix(a, "--http="):
			return strings.TrimPrefix(a, "--http=")
		}
	}
	return strings.TrimSpace(os.Getenv("GARUDA_MCP_HTTP_ADDR"))
}

// serveMCPHTTP runs the HTTP transport until ctx is cancelled.
func serveMCPHTTP(ctx context.Context, addr string, newSession func() mcpSession) error {
	token := strings.TrimSpace(os.Getenv("GARUDA_MCP_HTTP_TOKEN"))
	if err := checkHTTPListen(addr, token); err != nil {
		return err
	}
	var origins []string
	if v := os.Getenv("GARUDA_MCP_HTTP_ALLOWED_ORIGINS"); v != "" {
		origins = strings.Split(v, ",")
	}
	t := newMCPHTTPTransport(token, origins, newSession)
	srv := &http.Server{
		Addr:              addr,
		Handler:           t.routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      5 * time.Minute, // long tool calls (repository analysis)
		IdleTimeout:       2 * time.Minute,
	}
	certFile := strings.TrimSpace(os.Getenv("GARUDA_MCP_HTTP_TLS_CERT"))
	keyFile := strings.TrimSpace(os.Getenv("GARUDA_MCP_HTTP_TLS_KEY"))
	if (certFile == "") != (keyFile == "") {
		return errors.New("set both GARUDA_MCP_HTTP_TLS_CERT and GARUDA_MCP_HTTP_TLS_KEY, or neither")
	}
	scheme := "http"
	if certFile != "" {
		scheme = "https"
	}
	errc := make(chan error, 1)
	go func() {
		if certFile != "" {
			errc <- srv.ListenAndServeTLS(certFile, keyFile)
			return
		}
		errc <- srv.ListenAndServe()
	}()
	fmt.Fprintf(os.Stderr, "garuda-mcp: serving MCP over %s at %s://%s/mcp\n", strings.ToUpper(scheme), scheme, addr)
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		t.closeAll("graceful")
		return nil
	case err := <-errc:
		t.closeAll("server_error")
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		slog.Error("MCP HTTP server stopped", "error", err)
		return err
	}
}
