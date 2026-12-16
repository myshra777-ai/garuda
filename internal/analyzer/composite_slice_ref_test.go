// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// A slice or array literal of a library type constructs values of that type,
// as a struct literal does. Reduced from a cloudflare/cloudflared replay where
// []tls.CurveID{...} in a function body left no edge to crypto/tls.CurveID.
func TestCompositeSliceLiteralReferencesElementType(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/curves\n\ngo 1.21\n",
		"p.go": `package curves

import "crypto/tls"

func Slice(cfg *tls.Config) {
	cfg.CurvePreferences = []tls.CurveID{tls.X25519, tls.CurveP256}
}

func Array() [1]tls.CurveID {
	return [1]tls.CurveID{tls.X25519}
}

func Struct() tls.Config {
	return tls.Config{}
}
`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	wsCtx, err := DiscoverWorkspace(dir)
	if err != nil {
		t.Fatalf("DiscoverWorkspace failed: %v", err)
	}
	res, err := AnalyzeWorkspace(context.Background(), wsCtx)
	if err != nil {
		t.Fatalf("AnalyzeWorkspace failed: %v", err)
	}
	want := map[string]bool{
		"example.com/curves.Slice -> crypto/tls.CurveID": false,
		"example.com/curves.Array -> crypto/tls.CurveID": false,
		"example.com/curves.Struct -> crypto/tls.Config": false,
	}
	for _, r := range res.Relationships {
		if r.Type != string(RelReferences) {
			continue
		}
		if _, ok := want[r.From+" -> "+r.To]; ok {
			want[r.From+" -> "+r.To] = true
		}
	}
	for edge, found := range want {
		if !found {
			t.Errorf("missing REFERENCES %s", edge)
		}
	}
}
