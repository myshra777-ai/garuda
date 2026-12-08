// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMultiModuleImporter_CrossModuleResolution(t *testing.T) {
	tempDir := t.TempDir()

	// 1. Create go.work
	goWorkContent := `go 1.22

use (
	./contracts
	./services/billing
)
`
	if err := os.WriteFile(filepath.Join(tempDir, "go.work"), []byte(goWorkContent), 0644); err != nil {
		t.Fatalf("failed to create go.work: %v", err)
	}

	// 2. Create Module A (contracts)
	contractsDir := filepath.Join(tempDir, "contracts")
	if err := os.MkdirAll(contractsDir, 0755); err != nil {
		t.Fatalf("failed to create contracts dir: %v", err)
	}
	contractsMod := `module github.com/example/contracts

go 1.22
`
	if err := os.WriteFile(filepath.Join(contractsDir, "go.mod"), []byte(contractsMod), 0644); err != nil {
		t.Fatalf("failed to write contracts go.mod: %v", err)
	}

	contractSrc := `package contracts

type CustomerID string

type PaymentGateway interface {
	Process(id CustomerID, amount int64) (string, error)
}

type Account struct {
	ID      CustomerID
	Balance int64
}
`
	if err := os.WriteFile(filepath.Join(contractsDir, "contracts.go"), []byte(contractSrc), 0644); err != nil {
		t.Fatalf("failed to write contracts.go: %v", err)
	}

	// 3. Create Module B (services/billing) importing Module A
	billingDir := filepath.Join(tempDir, "services", "billing")
	if err := os.MkdirAll(billingDir, 0755); err != nil {
		t.Fatalf("failed to create billing dir: %v", err)
	}
	billingMod := `module github.com/example/billing

go 1.22

require github.com/example/contracts v0.0.0
`
	if err := os.WriteFile(filepath.Join(billingDir, "go.mod"), []byte(billingMod), 0644); err != nil {
		t.Fatalf("failed to write billing go.mod: %v", err)
	}

	billingSrc := `package billing

import "github.com/example/contracts"

type BillingEngine struct {
	Gateway contracts.PaymentGateway
	Account contracts.Account
}

func (b *BillingEngine) Charge(amount int64) (string, error) {
	return b.Gateway.Process(b.Account.ID, amount)
}
`
	billingFile := filepath.Join(billingDir, "billing.go")
	if err := os.WriteFile(billingFile, []byte(billingSrc), 0644); err != nil {
		t.Fatalf("failed to write billing.go: %v", err)
	}

	// 4. Discover Workspace
	ws, err := DiscoverWorkspace(tempDir)
	if err != nil {
		t.Fatalf("DiscoverWorkspace failed: %v", err)
	}

	// 5. Instantiate MultiModuleImporter
	fset := token.NewFileSet()
	imp := NewMultiModuleImporter(fset, ws)

	// 6. Parse and type-check Module B using MultiModuleImporter
	parsedBillingFile, err := parser.ParseFile(fset, billingFile, billingSrc, parser.ParseComments)
	if err != nil {
		t.Fatalf("failed to parse billing.go: %v", err)
	}

	billingPkg := types.NewPackage("github.com/example/billing", "billing")
	conf := types.Config{
		Importer: imp,
	}
	info := &types.Info{
		Types: make(map[ast.Expr]types.TypeAndValue),
		Defs:  make(map[*ast.Ident]types.Object),
		Uses:  make(map[*ast.Ident]types.Object),
	}

	checker := types.NewChecker(&conf, fset, billingPkg, info)
	if err := checker.Files([]*ast.File{parsedBillingFile}); err != nil {
		t.Fatalf("cross-module type check failed: %v", err)
	}

	// 7. Verify Resolved Types
	engineObj := billingPkg.Scope().Lookup("BillingEngine")
	if engineObj == nil {
		t.Fatalf("failed to resolve BillingEngine struct in billing package")
	}

	namedType, ok := engineObj.Type().(*types.Named)
	if !ok {
		t.Fatalf("BillingEngine is not a named type")
	}

	structType, ok := namedType.Underlying().(*types.Struct)
	if !ok {
		t.Fatalf("BillingEngine underlying is not a struct")
	}

	if structType.NumFields() != 2 {
		t.Fatalf("expected 2 fields on BillingEngine, got %d", structType.NumFields())
	}

	gatewayField := structType.Field(0)
	if gatewayField.Name() != "Gateway" {
		t.Errorf("expected first field to be Gateway, got %s", gatewayField.Name())
	}

	// Check that Gateway's underlying type resolved to contracts.PaymentGateway Interface
	gatewayType := gatewayField.Type()
	if !strings.Contains(gatewayType.String(), "github.com/example/contracts.PaymentGateway") {
		t.Errorf("Gateway field type mismatch: %s", gatewayType.String())
	}
}

func TestMultiModuleImporter_CycleDetection(t *testing.T) {
	tempDir := t.TempDir()

	ws := &WorkspaceContext{
		RootPath: tempDir,
		PackageRoots: map[string]string{
			"pkg/a": filepath.Join(tempDir, "a"),
		},
	}

	fset := token.NewFileSet()
	imp := NewMultiModuleImporter(fset, ws)

	// Simulate cycle condition
	imp.inProgress["pkg/a"] = true

	_, err := imp.Import("pkg/a")
	if err == nil {
		t.Fatalf("expected cycle detection error, got nil")
	}
	if !strings.Contains(err.Error(), "import cycle detected") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestMultiModuleImporter_OfflineGoModCacheAndReplace(t *testing.T) {
	base := t.TempDir()
	modCache := filepath.Join(base, "modcache")
	t.Setenv("GOMODCACHE", modCache)

	// Cached external module with uppercase path escaping per golang.org/x/mod/module (`github.com/!azure/helper@v0.2.0`).
	cachedDir := filepath.Join(modCache, "github.com", "!azure", "helper@v0.2.0", "sdk")
	if err := os.MkdirAll(cachedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cachedDir, "sdk.go"), []byte(`package sdk
type Client struct{ Name string }
func Connect() *Client { return &Client{Name: "cached"} }
`), 0o644); err != nil {
		t.Fatal(err)
	}

	// Local replace target outside the workspace module root.
	localRepDir := filepath.Join(base, "local-replace", "core")
	if err := os.MkdirAll(localRepDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "local-replace", "go.mod"), []byte("module github.com/example/localcore\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localRepDir, "core.go"), []byte("package core\nfunc Tag() string { return \"replaced\" }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	repoDir := filepath.Join(base, "app")
	if err := os.MkdirAll(filepath.Join(repoDir, "svc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "go.mod"), []byte(`module github.com/example/app

go 1.22

require (
	github.com/Azure/helper v0.2.0
	github.com/example/localcore v0.0.0
)

replace github.com/example/localcore => ../local-replace
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "svc", "main.go"), []byte(`package svc

import (
	"github.com/Azure/helper/sdk"
	"github.com/example/localcore/core"
)

func Run() (string, string) {
	c := sdk.Connect()
	return c.Name, core.Tag()
}
`), 0o644); err != nil {
		t.Fatal(err)
	}

	ws, err := DiscoverWorkspace(repoDir)
	if err != nil {
		t.Fatalf("DiscoverWorkspace: %v", err)
	}
	res, err := AnalyzeWorkspaceWithOptions(context.Background(), ws, WorkspaceAnalysisOptions{WorkspaceName: "offline-ok"})
	if err != nil {
		t.Fatalf("AnalyzeWorkspaceWithOptions: %v", err)
	}
	if !res.Stats.AnalysisComplete {
		t.Fatalf("expected AnalysisComplete=true with GOMODCACHE + replace, got false (errors=%d unresolved=%v diags=%v)",
			res.Stats.TypeErrors, res.UnresolvedImports, res.TypeDiagnostics)
	}
	if res.Stats.TypeErrors != 0 || len(res.UnresolvedImports) != 0 {
		t.Fatalf("expected 0 type errors and 0 unresolved imports, got errors=%d unresolved=%v",
			res.Stats.TypeErrors, res.UnresolvedImports)
	}
}

func TestMultiModuleImporter_MissingOfflineDepStaysIncomplete(t *testing.T) {
	base := t.TempDir()
	t.Setenv("GOMODCACHE", filepath.Join(base, "empty-modcache"))

	repoDir := filepath.Join(base, "repo")
	if err := os.MkdirAll(filepath.Join(repoDir, "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "go.mod"), []byte(`module github.com/example/incomplete

go 1.22

require github.com/absent/offlinepkg v1.4.2
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "api", "handler.go"), []byte(`package api

import "github.com/absent/offlinepkg"

func Handle() int {
	return offlinepkg.Compute()
}
`), 0o644); err != nil {
		t.Fatal(err)
	}

	ws, err := DiscoverWorkspace(repoDir)
	if err != nil {
		t.Fatalf("DiscoverWorkspace: %v", err)
	}
	res, err := AnalyzeWorkspaceWithOptions(context.Background(), ws, WorkspaceAnalysisOptions{WorkspaceName: "offline-missing"})
	if err != nil {
		t.Fatalf("AnalyzeWorkspaceWithOptions: %v", err)
	}
	if res.Stats.AnalysisComplete {
		t.Fatalf("must NEVER fabricate AnalysisComplete=true when offline dependency is missing")
	}
	if res.Stats.TypeErrors == 0 {
		t.Fatalf("expected TypeErrors > 0 for missing offline dependency")
	}
	foundUnresolved := false
	for _, u := range res.UnresolvedImports {
		if u == "github.com/absent/offlinepkg" {
			foundUnresolved = true
		}
	}
	if !foundUnresolved {
		t.Fatalf("expected github.com/absent/offlinepkg in UnresolvedImports, got %v", res.UnresolvedImports)
	}
}
