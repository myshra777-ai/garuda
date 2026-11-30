// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeSession struct {
	mu      sync.Mutex
	methods []string
	closed  string
}

func (f *fakeSession) handleRequest(req MCPRequest) MCPResponse {
	f.mu.Lock()
	f.methods = append(f.methods, req.Method)
	f.mu.Unlock()
	return MCPResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]interface{}{"method": req.Method}}
}

func (f *fakeSession) closeSession(_ context.Context, reason string) {
	f.mu.Lock()
	f.closed = reason
	f.mu.Unlock()
}

const testToken = "test-token-0123456789abcdef"

func newTestTransport() (*mcpHTTPTransport, *[]*fakeSession) {
	var made []*fakeSession
	t := newMCPHTTPTransport(testToken, []string{"https://claude.ai"}, func(*mcpIdentity) mcpSession {
		f := &fakeSession{}
		made = append(made, f)
		return f
	})
	return t, &made
}

func post(t *testing.T, h http.Handler, body, session string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+testToken)
	if session != "" {
		req.Header.Set(mcpSessionHeader, session)
	}
	for k, v := range hdr {
		if k == "Host" {
			req.Host = v
			continue
		}
		if v == "" {
			req.Header.Del(k)
		} else {
			req.Header.Set(k, v)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHTTPTransportSessionLifecycle(t *testing.T) {
	tr, made := newTestTransport()
	h := tr.routes()

	rec := post(t, h, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("initialize: status %d %s", rec.Code, rec.Body)
	}
	sid := rec.Header().Get(mcpSessionHeader)
	if len(sid) != 32 {
		t.Fatalf("initialize returned session id %q", sid)
	}

	if rec := post(t, h, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, sid, nil); rec.Code != http.StatusAccepted {
		t.Fatalf("notification: status %d", rec.Code)
	}

	rec = post(t, h, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, sid, nil)
	var resp MCPResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("tools/list: status %d body %s", rec.Code, rec.Body)
	}
	if resp.ID.(float64) != 2 || resp.Result.(map[string]interface{})["method"] != "tools/list" {
		t.Fatalf("tools/list answered %+v", resp)
	}
	if got := (*made)[0].methods; len(got) != 2 || got[0] != "initialize" || got[1] != "tools/list" {
		t.Fatalf("session saw %v", got)
	}

	del := httptest.NewRequest(http.MethodDelete, "/mcp", nil)
	del.Header.Set("Authorization", "Bearer "+testToken)
	del.Header.Set(mcpSessionHeader, sid)
	drec := httptest.NewRecorder()
	h.ServeHTTP(drec, del)
	if drec.Code != http.StatusNoContent || (*made)[0].closed != "client_delete" {
		t.Fatalf("delete: status %d closed %q", drec.Code, (*made)[0].closed)
	}
	if rec := post(t, h, `{"jsonrpc":"2.0","id":3,"method":"tools/list"}`, sid, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("request after delete: status %d, want 404", rec.Code)
	}
}

// Each initialize gets its own session state.
func TestHTTPTransportSessionsAreSeparate(t *testing.T) {
	tr, made := newTestTransport()
	h := tr.routes()
	a := post(t, h, `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, "", nil).Header().Get(mcpSessionHeader)
	b := post(t, h, `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, "", nil).Header().Get(mcpSessionHeader)
	if a == b || len(*made) != 2 {
		t.Fatalf("sessions %q and %q, %d handlers", a, b, len(*made))
	}
	post(t, h, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, b, nil)
	if len((*made)[0].methods) != 1 || len((*made)[1].methods) != 2 {
		t.Fatalf("requests crossed sessions: %v / %v", (*made)[0].methods, (*made)[1].methods)
	}
}

func TestHTTPTransportRejects(t *testing.T) {
	tr, _ := newTestTransport()
	h := tr.routes()
	init := `{"jsonrpc":"2.0","id":1,"method":"initialize"}`
	cases := []struct {
		name string
		body string
		sid  string
		hdr  map[string]string
		want int
	}{
		{"no token", init, "", map[string]string{"Authorization": ""}, http.StatusUnauthorized},
		{"wrong token", init, "", map[string]string{"Authorization": "Bearer nope"}, http.StatusUnauthorized},
		{"foreign origin", init, "", map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden},
		{"allowed origin", init, "", map[string]string{"Origin": "https://claude.ai"}, http.StatusOK},
		{"localhost origin", init, "", map[string]string{"Origin": "http://localhost:5173"}, http.StatusOK},
		{"no session", `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, "", nil, http.StatusBadRequest},
		{"unknown session", `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, "deadbeef", nil, http.StatusNotFound},
		{"batch", `[` + init + `]`, "", nil, http.StatusBadRequest},
		{"bad json", `{`, "", nil, http.StatusBadRequest},
	}
	for _, c := range cases {
		if rec := post(t, h, c.body, c.sid, c.hdr); rec.Code != c.want {
			t.Errorf("%s: status %d, want %d (%s)", c.name, rec.Code, c.want, rec.Body)
		}
	}
	get := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	get.Header.Set("Authorization", "Bearer "+testToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, get)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET: status %d, want 405", rec.Code)
	}
}

func TestHTTPTransportExpiresIdleSessions(t *testing.T) {
	tr, made := newTestTransport()
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	tr.now = func() time.Time { return now }
	h := tr.routes()
	sid := post(t, h, `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, "", nil).Header().Get(mcpSessionHeader)
	now = now.Add(mcpHTTPSessionIdle + time.Minute)
	if rec := post(t, h, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, sid, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("idle session: status %d, want 404", rec.Code)
	}
	if (*made)[0].closed != "idle_timeout" {
		t.Fatalf("idle session closed with %q", (*made)[0].closed)
	}
}

// Without a token, a request that reached the loopback listener through a
// tunnel (public Host header) is refused; with a token it is served.
func TestHTTPTransportHostCheck(t *testing.T) {
	open := newMCPHTTPTransport("", nil, func(*mcpIdentity) mcpSession { return &fakeSession{} })
	for host, want := range map[string]int{
		"127.0.0.1:8096":         http.StatusOK,
		"localhost:8096":         http.StatusOK,
		"[::1]:8096":             http.StatusOK,
		"abc.trycloudflare.com":  http.StatusForbidden,
		"garuda.example.com:443": http.StatusForbidden,
		"attacker.example:8096":  http.StatusForbidden,
	} {
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`))
		req.Host = host
		rec := httptest.NewRecorder()
		open.routes().ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("no token, Host %s: status %d, want %d", host, rec.Code, want)
		}
	}
	tr, _ := newTestTransport()
	rec := post(t, tr.routes(), `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, "", map[string]string{"Host": "abc.trycloudflare.com"})
	if rec.Code != http.StatusOK {
		t.Errorf("with token, public Host: status %d, want 200", rec.Code)
	}
}

func TestCheckHTTPListen(t *testing.T) {
	if err := checkHTTPListen("127.0.0.1:8096", ""); err != nil {
		t.Errorf("loopback without token: %v", err)
	}
	if err := checkHTTPListen("0.0.0.0:8096", ""); err == nil {
		t.Error("public address without token was allowed")
	}
	if err := checkHTTPListen("0.0.0.0:8096", "short"); err == nil {
		t.Error("short token was allowed")
	}
	if err := checkHTTPListen("0.0.0.0:8096", testToken); err != nil {
		t.Errorf("public address with token: %v", err)
	}
}

func TestHTTPListenFromArgs(t *testing.T) {
	t.Setenv("GARUDA_MCP_HTTP_ADDR", "")
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, ""},
		{[]string{"--http"}, defaultMCPHTTPListen},
		{[]string{"--http", "0.0.0.0:9000"}, "0.0.0.0:9000"},
		{[]string{"--http=127.0.0.1:9001"}, "127.0.0.1:9001"},
	} {
		if got := httpListenFromArgs(c.args); got != c.want {
			t.Errorf("%v: %q, want %q", c.args, got, c.want)
		}
	}
}
