// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package impact

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/myshra777-ai/garuda/internal/store"
)

func TestParseServiceCatalog_ValidAndNormalization(t *testing.T) {
	raw := []byte(`
version: "1"
services:
  - name: checkout-api
    display_name: "Checkout API"
    tier: tier0
    owner: "@payments-team"
    owners:
      - "@sre-oncall"
      - "@payments-team"
    paths:
      - "./internal/checkout/**"
      - "cmd/checkout-api/"
    packages:
      - "internal/checkout"
    entrypoints:
      - "CheckoutHandler"
      - "POST /v1/checkout"
  - name: billing-worker
    tier: high
    owners: ["@billing-team"]
    paths:
      - "services/billing/*"
`)
	cat, err := ParseServiceCatalog(raw, ".garuda/services.yaml")
	if err != nil {
		t.Fatalf("ParseServiceCatalog failed: %v", err)
	}
	if !cat.HasServices() || len(cat.Services) != 2 {
		t.Fatalf("expected 2 services, got %d", len(cat.Services))
	}

	checkout := cat.Services[0]
	if checkout.Tier != ServiceTierCritical {
		t.Errorf("tier = %q, want %q", checkout.Tier, ServiceTierCritical)
	}
	wantOwners := []string{"@payments-team", "@sre-oncall"}
	if !reflect.DeepEqual(checkout.AllOwners(), wantOwners) {
		t.Errorf("owners = %v, want %v", checkout.AllOwners(), wantOwners)
	}

	// Match by explicit entrypoint name
	epMatch := cat.MatchEntity(store.EntityMetadata{Name: "api.CheckoutHandler", FilePath: "other/file.go"}, "")
	if epMatch == nil || epMatch.Name != "checkout-api" {
		t.Fatalf("expected entrypoint match checkout-api, got %+v", epMatch)
	}

	// Match by recursive glob path
	pathMatch := cat.MatchEntity(store.EntityMetadata{Name: "ChargeCard", FilePath: "/repo/internal/checkout/stripe/charge.go"}, "/repo")
	if pathMatch == nil || pathMatch.Name != "checkout-api" {
		t.Fatalf("expected path match checkout-api, got %+v", pathMatch)
	}

	// Match by single-level wildcard
	billingDirect := cat.MatchEntity(store.EntityMetadata{Name: "RunInvoice", FilePath: "services/billing/worker.go"}, "")
	if billingDirect == nil || billingDirect.Name != "billing-worker" {
		t.Fatalf("expected billing-worker match for direct child, got %+v", billingDirect)
	}
	billingNested := cat.MatchEntity(store.EntityMetadata{Name: "Helper", FilePath: "services/billing/nested/helper.go"}, "")
	if billingNested != nil {
		t.Fatalf("expected single-level wildcard services/billing/* NOT to match nested file, got %+v", billingNested)
	}

	// Match by package suffix
	pkgMatch := cat.MatchEntity(store.EntityMetadata{Name: "Helper", Package: "github.com/acme/pay/internal/checkout/math"}, "")
	if pkgMatch == nil || pkgMatch.Name != "checkout-api" {
		t.Fatalf("expected package match checkout-api, got %+v", pkgMatch)
	}
}

func TestParseServiceCatalog_ValidationErrors(t *testing.T) {
	if _, err := ParseServiceCatalog([]byte(`services: [{tier: critical}]`), "services.yaml"); err == nil {
		t.Fatal("expected error when service name is missing")
	}
	if _, err := ParseServiceCatalog([]byte("services:\n  - name: api\n  - name: api\n"), "services.yaml"); err == nil {
		t.Fatal("expected error on duplicate service names")
	}
}

func TestLoadServiceCatalog_AutoDiscoveryAndMissingGraceful(t *testing.T) {
	dir := t.TempDir()

	// Empty directory returns empty catalog without error
	empty, err := LoadServiceCatalog(dir, "")
	if err != nil {
		t.Fatalf("unexpected error on empty dir: %v", err)
	}
	if empty.HasServices() {
		t.Fatalf("expected empty catalog, got %+v", empty)
	}

	// Create .garuda/services.yaml and verify auto-discovery
	garudaDir := filepath.Join(dir, ".garuda")
	if err := os.MkdirAll(garudaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	yamlBody := "version: \"1\"\nservices:\n  - name: core-api\n    tier: critical\n    paths: [\"cmd/api/**\"]\n"
	if err := os.WriteFile(filepath.Join(garudaDir, "services.yaml"), []byte(yamlBody), 0o644); err != nil {
		t.Fatal(err)
	}

	cat, err := LoadServiceCatalog(dir, "")
	if err != nil {
		t.Fatalf("LoadServiceCatalog failed: %v", err)
	}
	if !cat.HasServices() || cat.Services[0].Name != "core-api" {
		t.Fatalf("expected auto-discovered core-api, got %+v", cat)
	}

	// Missing explicit path must return an error
	if _, err := LoadServiceCatalog(dir, "does-not-exist.yaml"); err == nil {
		t.Fatal("expected error when explicit --services path does not exist")
	}
}
