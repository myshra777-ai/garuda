// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package contract_test

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/myshra777-ai/garuda/internal/contract"
)

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func routeSet(rep *contract.ContractReport) []string {
	var out []string
	for _, r := range rep.CodeRoutes {
		out = append(out, r.Method+" "+r.Path)
	}
	sort.Strings(out)
	return out
}

// Each case is a false finding from the December 2026 benchmark.
func TestRouteExtractionMatchesHowFrameworksServe(t *testing.T) {
	dir := writeTree(t, map[string]string{
		// Next.js serves app/api/x/route.ts at /api/x (polar web app).
		"clients/web/src/app/api/design-partner/route.ts": "export async function POST() {}\n",
		"clients/web/src/app/(site)/api/og/route.ts":      "export async function GET() {}\n",
		// Medusa serves src/api/admin/x/route.ts at /admin/x.
		"packages/medusa/src/api/admin/products/[id]/route.ts": "export const GET = () => null\n",
		// Express routers mounted under prefixes (lightdash).
		"backend/App.ts":           "expressApp.use('/api/v1', apiV1Router);\n",
		"backend/routers/apiV1.ts": "apiV1Router.get('/logout', (req, res) => {});\napiV1Router.use('/oauth', oauthRouter);\n",
		"backend/routers/oauth.ts": "oauthRouter.post('/token', async (req, res) => {});\n",
		// tsoa with arguments on the next line.
		"backend/controllers/live.ts": "@Route(\n    '/api/v1/threads/{threadUuid}/live-activities',\n)\nexport class C {\n    @Put('/{id}')\n    put() {}\n    @Post(\n        '{id}/refresh',\n    )\n    refresh() {}\n}\n",
	})
	rep, err := contract.AnalyzeRepository(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(routeSet(rep), "\n")
	for _, want := range []string{
		"POST /api/design-partner", "GET /api/og", "GET /admin/products/{id}",
		"GET /api/v1/logout", "POST /api/v1/oauth/token",
		"PUT /api/v1/threads/{threadUuid}/live-activities/{id}",
		"POST /api/v1/threads/{threadUuid}/live-activities/{id}/refresh",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing route %q in:\n%s", want, got)
		}
	}
}

func TestNotGhostDependencies(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"server/main.go": "package main\nfunc r() { mux.HandleFunc(\"GET /api/v1/items\", h) }\n",
		// Another service's URL, a docstring example, a comment, a method
		// of some API client, and test code.
		"lib/fabric.py":     "resp = requests.get(\"https://api.fabric.microsoft.com/v1/workspaces\", headers=h)\n",
		"lib/__init__.py":   "\"\"\"\n>>> requests.get(\"https://pokeapi.co/api/v2/pokemon/\")\n\"\"\"\n",
		"web/sdk.ts":        "/**\n * a relative `fetch('/api/v2/...')` would hit their server\n */\nclient.fetch(`/api/v1/ip-location`, schema)\n",
		"tests/load/app.js": "fetch('/api/runs')\n",
	})
	rep, err := contract.AnalyzeRepository(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range rep.Mismatches {
		t.Errorf("unexpected %s: %s %s (%s:%d)", m.Kind, m.Method, m.Path, m.File, m.Line)
	}
}

func TestHiddenAndUnservedSpecs(t *testing.T) {
	spec := "openapi: 3.0.0\npaths:\n  /api/v1/items:\n    get:\n      responses: {}\n"
	other := "openapi: 3.0.0\npaths:\n  /api/v1/management/tenants:\n    delete:\n      responses: {}\n"
	dir := writeTree(t, map[string]string{
		"api/openapi.yaml":                 spec,
		"docs/lib/management.openapi.yaml": other,
		"src/items.ts":                     "@Route('/api/v1/items')\nexport class Items {\n  @Get('')\n  list() {}\n  @Get('/internal')\n  @Hidden()\n  internal() {}\n}\n",
		// A docs site's own route is not missing from the server's spec.
		"docs/app/api/search/route.ts": "export async function GET() {}\n",
		"docs/package.json":            "{}\n",
	})
	rep, err := contract.AnalyzeRepository(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range rep.Mismatches {
		t.Errorf("unexpected %s: %s %s (%s)", m.Kind, m.Method, m.Path, m.File)
	}
	if !strings.Contains(rep.CoverageNote, "management.openapi.yaml") {
		t.Errorf("the unserved spec should be named in the coverage note: %q", rep.CoverageNote)
	}
}
