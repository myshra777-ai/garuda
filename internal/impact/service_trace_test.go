// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package impact

import (
	"reflect"
	"testing"

	"github.com/myshra777-ai/garuda/internal/store"
)

func TestTraceServiceImpact_MultiHopToEntrypointsAndOwners(t *testing.T) {
	cat, err := ParseServiceCatalog([]byte(`
version: "1"
services:
  - name: checkout-api
    display_name: "Checkout API"
    tier: critical
    owners: ["@payments-team"]
    paths: ["internal/checkout/**"]
    entrypoints: ["HandleCheckout"]
  - name: billing-worker
    display_name: "Billing Worker"
    tier: high
    owners: ["@billing-team"]
    paths: ["internal/billing/**"]
`), ".garuda/services.yaml")
	if err != nil {
		t.Fatalf("parse catalog: %v", err)
	}

	idx := newIndex()
	// Shared utility -> 3 hops up to checkout-api entrypoint, 2 hops up to billing-worker
	round := store.EntityMetadata{ID: "money.RoundAmount", Name: "RoundAmount", Package: "internal/money", Kind: "FUNCTION", FilePath: "/repo/internal/money/round.go"}
	calcTax := store.EntityMetadata{ID: "checkout.CalcTax", Name: "CalcTax", Package: "internal/checkout", Kind: "FUNCTION", FilePath: "/repo/internal/checkout/tax.go"}
	charge := store.EntityMetadata{ID: "checkout.ChargeCard", Name: "ChargeCard", Package: "internal/checkout", Kind: "FUNCTION", FilePath: "/repo/internal/checkout/charge.go"}
	handleCheckout := store.EntityMetadata{ID: "checkout.HandleCheckout", Name: "HandleCheckout", Package: "internal/checkout", Kind: "HTTP_ROUTE", FilePath: "/repo/internal/checkout/handler.go"}

	invoiceCalc := store.EntityMetadata{ID: "billing.CalcInvoice", Name: "CalcInvoice", Package: "internal/billing", Kind: "FUNCTION", FilePath: "/repo/internal/billing/invoice.go"}
	invoiceWorker := store.EntityMetadata{ID: "billing.InvoiceWorker", Name: "InvoiceWorker", Package: "internal/billing", Kind: "WORKER", FilePath: "/repo/internal/billing/worker.go"}

	// checkout chain: HandleCheckout -> ChargeCard -> CalcTax -> RoundAmount
	consumes(idx, calcTax, round, "CALLS", 1.0)
	consumes(idx, charge, calcTax, "CALLS", 1.0)
	consumes(idx, handleCheckout, charge, "CALLS", 1.0)

	// billing chain (with an INFERENCE edge): InvoiceWorker -> CalcInvoice -> RoundAmount
	consumes(idx, invoiceCalc, round, "CALLS", 0.9)
	idx.AddEdge(invoiceWorker, invoiceCalc, "CALLS", "INFERENCE", 0.8, store.Evidence{FilePath: invoiceWorker.FilePath})

	codeownersFn := func(relPath string) []string {
		if relPath == "internal/checkout/handler.go" {
			return []string{"@checkout-oncall"}
		}
		return nil
	}

	res := TraceServiceImpact(idx, []string{"money.RoundAmount"}, cat, codeownersFn, "/repo", DefaultServiceTraceConfig())

	if !res.CatalogLoaded || res.CatalogSource != ".garuda/services.yaml" {
		t.Fatalf("unexpected catalog metadata: loaded=%v source=%q", res.CatalogLoaded, res.CatalogSource)
	}
	if res.TotalAffectedEntities != 5 {
		t.Fatalf("TotalAffectedEntities = %d, want 5", res.TotalAffectedEntities)
	}
	if res.TotalAffectedServices != 2 {
		t.Fatalf("TotalAffectedServices = %d, want 2", res.TotalAffectedServices)
	}
	if res.TotalReachedEntrypoints != 2 {
		t.Fatalf("TotalReachedEntrypoints = %d, want 2", res.TotalReachedEntrypoints)
	}

	// Services must be ordered by tier: checkout-api (critical) before billing-worker (high)
	if res.Services[0].ServiceName != "checkout-api" || res.Services[1].ServiceName != "billing-worker" {
		t.Fatalf("service order = [%s, %s], want [checkout-api, billing-worker]", res.Services[0].ServiceName, res.Services[1].ServiceName)
	}

	// Owners merged from services.yaml + CODEOWNERS
	wantCheckoutOwners := []string{"@checkout-oncall", "@payments-team"}
	if !reflect.DeepEqual(res.Services[0].Owners, wantCheckoutOwners) {
		t.Errorf("checkout-api owners = %v, want %v", res.Services[0].Owners, wantCheckoutOwners)
	}
	wantAllOwners := []string{"@billing-team", "@checkout-oncall", "@payments-team"}
	if !reflect.DeepEqual(res.ImpactedOwners, wantAllOwners) {
		t.Errorf("ImpactedOwners = %v, want %v", res.ImpactedOwners, wantAllOwners)
	}

	// Verify top-down call paths for reached entrypoints
	if len(res.Services[0].Entrypoints) != 1 {
		t.Fatalf("expected 1 entrypoint in checkout-api, got %d", len(res.Services[0].Entrypoints))
	}
	epCheckout := res.Services[0].Entrypoints[0]
	wantCheckoutPath := []string{"HandleCheckout", "ChargeCard", "CalcTax", "RoundAmount"}
	if !reflect.DeepEqual(epCheckout.CallPath, wantCheckoutPath) {
		t.Errorf("checkout call path = %v, want %v", epCheckout.CallPath, wantCheckoutPath)
	}
	if epCheckout.EpistemicClass != "OBSERVATION" {
		t.Errorf("checkout epistemic class = %q, want OBSERVATION", epCheckout.EpistemicClass)
	}

	epBilling := res.Services[1].Entrypoints[0]
	wantBillingPath := []string{"InvoiceWorker", "CalcInvoice", "RoundAmount"}
	if !reflect.DeepEqual(epBilling.CallPath, wantBillingPath) {
		t.Errorf("billing call path = %v, want %v", epBilling.CallPath, wantBillingPath)
	}
	if epBilling.EpistemicClass != "INFERENCE" {
		t.Errorf("billing epistemic class = %q, want INFERENCE", epBilling.EpistemicClass)
	}
	if epBilling.Confidence != 0.72 {
		t.Errorf("billing confidence = %v, want 0.72", epBilling.Confidence)
	}
}

func TestTraceServiceImpact_FallbackWithoutCatalogAndExcludeInferred(t *testing.T) {
	idx := newIndex()
	target := store.EntityMetadata{ID: "util.Hash", Name: "Hash", Package: "github.com/acme/app/internal/util", Kind: "FUNCTION", FilePath: "internal/util/hash.go"}
	handler := store.EntityMetadata{ID: "auth.LoginHandler", Name: "LoginHandler", Package: "github.com/acme/app/internal/auth", Kind: "FUNCTION", FilePath: "internal/auth/login.go"}
	inferredCaller := store.EntityMetadata{ID: "admin.AdminHandler", Name: "AdminHandler", Package: "github.com/acme/app/internal/admin", Kind: "FUNCTION", FilePath: "internal/admin/admin.go"}

	consumes(idx, handler, target, "CALLS", 1.0)
	idx.AddEdge(inferredCaller, target, "CALLS", "INFERENCE", 0.75, store.Evidence{FilePath: inferredCaller.FilePath})

	cfg := DefaultServiceTraceConfig()
	cfg.IncludeInferred = false
	res := TraceServiceImpact(idx, []string{"util.Hash"}, nil, nil, "", cfg)

	if res.CatalogLoaded {
		t.Fatal("expected CatalogLoaded=false when no catalog provided")
	}
	if res.TotalAffectedServices != 1 || res.Services[0].ServiceName != "internal/auth" {
		t.Fatalf("expected inferred service internal/auth only, got %+v", res.Services)
	}
	if res.Services[0].Source != "inferred_path" {
		t.Errorf("source = %q, want inferred_path", res.Services[0].Source)
	}
	if res.TotalReachedEntrypoints != 1 || res.Entrypoints[0].Reason != "handler_root" {
		t.Fatalf("expected LoginHandler detected as handler_root, got %+v", res.Entrypoints)
	}
}

func TestTraceServiceImpact_CycleSafe(t *testing.T) {
	idx := newIndex()
	a := ent("A", "FUNCTION")
	b := ent("B", "FUNCTION")
	consumes(idx, b, a, "CALLS", 1.0)
	consumes(idx, a, b, "CALLS", 1.0)

	res := TraceServiceImpact(idx, []string{"A"}, nil, nil, "", DefaultServiceTraceConfig())
	if res.TotalAffectedEntities != 1 {
		t.Fatalf("expected 1 affected entity in 2-node cycle, got %d", res.TotalAffectedEntities)
	}
}
