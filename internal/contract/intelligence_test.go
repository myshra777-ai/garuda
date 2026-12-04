// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package contract_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/myshra777-ai/garuda/internal/contract"
)

func TestAnalyzeRepositoryDetectsRealMismatches(t *testing.T) {
	dir := t.TempDir()

	openapi := `openapi: 3.0.3
info:
  title: Payments API
  version: 1.0.0
paths:
  /api/v1/charges/{id}:
    get:
      operationId: getCharge
      responses:
        '200':
          description: ok
  /api/v1/refunds/ghost-spec:
    post:
      operationId: missingRefund
      responses:
        '200':
          description: ok
`
	if err := os.WriteFile(filepath.Join(dir, "openapi.yaml"), []byte(openapi), 0o600); err != nil {
		t.Fatal(err)
	}

	goServer := `package server
import "net/http"
func register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/charges/{id}", nil)
	mux.HandleFunc("POST /api/v1/internal/shadow", nil)
}
`
	if err := os.WriteFile(filepath.Join(dir, "server.go"), []byte(goServer), 0o600); err != nil {
		t.Fatal(err)
	}

	jsClient := `async function run(id) {
	await fetch("/api/v1/charges/" + id);
	await fetch("/api/v1/does-not-exist");
}
`
	if err := os.WriteFile(filepath.Join(dir, "client.js"), []byte(jsClient), 0o600); err != nil {
		t.Fatal(err)
	}

	protoSpec := `syntax = "proto3";
service LedgerService {
  rpc PostEntry (PostEntryRequest) returns (PostEntryResponse);
}
`
	if err := os.WriteFile(filepath.Join(dir, "ledger.proto"), []byte(protoSpec), 0o600); err != nil {
		t.Fatal(err)
	}

	gqlSpec := `type Query {
  chargeById(id: ID!): Charge
}
`
	if err := os.WriteFile(filepath.Join(dir, "schema.graphql"), []byte(gqlSpec), 0o600); err != nil {
		t.Fatal(err)
	}

	report, err := contract.AnalyzeRepository(dir)
	if err != nil {
		t.Fatalf("AnalyzeRepository: %v", err)
	}
	if report.Summary.SpecFiles != 3 {
		t.Fatalf("expected 3 spec files (openapi, proto, graphql), got %d: %v", report.Summary.SpecFiles, report.SpecsFound)
	}
	if report.Summary.ContractualHoles != 1 {
		t.Errorf("expected 1 contractual hole, got %d (%+v)", report.Summary.ContractualHoles, report.Mismatches)
	}
	if report.Summary.UndocumentedEndpoints != 1 {
		t.Errorf("expected 1 undocumented endpoint, got %d (%+v)", report.Summary.UndocumentedEndpoints, report.Mismatches)
	}
	if report.Summary.GhostDependencies != 1 {
		t.Errorf("expected 1 ghost dependency, got %d (%+v)", report.Summary.GhostDependencies, report.Mismatches)
	}
}

func TestDiffOpenAPIBytesDetectsBreakingChanges(t *testing.T) {
	base := []byte(`openapi: 3.0.3
paths:
  /api/v1/charges:
    post:
      parameters:
        - name: X-Request-Id
          in: header
          required: false
      responses:
        '200':
          content:
            application/json:
              schema:
                properties:
                  id: { type: string }
                  amount: { type: integer }
  /api/v1/legacy:
    get:
      responses:
        '200':
          description: ok
`)
	head := []byte(`openapi: 3.0.3
paths:
  /api/v1/charges:
    post:
      parameters:
        - name: X-Request-Id
          in: header
          required: true
      responses:
        '200':
          content:
            application/json:
              schema:
                properties:
                  id: { type: string }
  /api/v1/refunds:
    post:
      responses:
        '201':
          description: created
`)

	diff, err := contract.DiffOpenAPIBytes(base, head, "base.yaml", "head.yaml")
	if err != nil {
		t.Fatalf("DiffOpenAPIBytes: %v", err)
	}
	if diff.BreakingCount != 3 {
		t.Fatalf("expected 3 breaking changes (removed endpoint, required param, removed response field), got %d: %+v", diff.BreakingCount, diff.Changes)
	}
	if diff.AdditiveCount != 1 {
		t.Fatalf("expected 1 additive change, got %d", diff.AdditiveCount)
	}
}

func TestFrameworkRouteExtractors(t *testing.T) {
	dir := t.TempDir()
	fsDir := filepath.Join(dir, "src/api/admin/products/[id]")
	if err := os.MkdirAll(fsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fsDir, "route.ts"), []byte("export async function GET() { return null }\nexport const POST = () => null\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "controller.ts"), []byte("@Route(\"api/v1/projects\")\nclass C {\n  @Get(\"{id}\")\n  get() {}\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "endpoints.py"), []byte("router = APIRouter(prefix=\"/v1/checkouts\")\n@router.post(\"/\")\ndef create(): pass\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	rep, err := contract.AnalyzeRepository(dir)
	if err != nil {
		t.Fatalf("AnalyzeRepository: %v", err)
	}
	if len(rep.CodeRoutes) < 4 {
		t.Fatalf("expected >=4 framework routes (FS GET/POST, TSOA GET, FastAPI POST), got %d: %+v", len(rep.CodeRoutes), rep.CodeRoutes)
	}
}
