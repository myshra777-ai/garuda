//go:build !cgo

// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Headers that a formatter wraps over several lines are parsed, and an
// expression-bodied arrow does not swallow the declarations after it.
func TestParseMultilineHeaders(t *testing.T) {
	src := `import {
  promiseAll,
  type MedusaContainer,
} from "@medusajs/framework/utils"
import type { Order } from "./order"

export function createStep<
  TInvoke,
  TOutput
>(
  name: string,
  invoke: (input: TInvoke) => TOutput
): StepFunction<TInvoke, TOutput> {
  return wrap(name, invoke)
}

export const double = (n: number) => n * 2

export const useStore = (
  query?: Record<string, string>,
  options?: QueryOptions
) => {
  return useQuery(query, options)
}

const helper = async (order: Order): Promise<Order> => {
  await promiseAll([])
  return order
}

export class StepResponse<TOutput, TCompensate = TOutput> extends Base<TOutput> implements Disposable, Stringer<TOutput> {
  private readonly output: TOutput

  async retrieve(
    id: string,
    config: FindConfig<Order> = {}
  ): Promise<Order> {
    return this.repo.find(id, config)
  }

  handle = async (req: Request) => {
    return helper(req.order)
  }
}

export interface Props
  extends BaseProps<string>,
    Other {
  order: Order
}
`
	m, err := NewParser().Parse(context.Background(), []byte(src), "a.ts", "a")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Imports) != 2 || m.Imports[0].Source != "@medusajs/framework/utils" || m.Imports[0].NameAliases["MedusaContainer"] != "MedusaContainer" {
		t.Errorf("multi-line import not parsed: %+v", m.Imports)
	}
	if len(m.Imports) == 2 && m.Imports[1].NameAliases["Order"] != "Order" {
		t.Errorf("import type not parsed: %+v", m.Imports[1])
	}
	fns := map[string]Function{}
	for _, f := range m.Functions {
		fns[f.Name] = f
	}
	for _, name := range []string{"createStep", "double", "useStore", "helper"} {
		if _, ok := fns[name]; !ok {
			t.Errorf("function %s missing (got %v)", name, fns)
		}
	}
	if f := fns["createStep"]; f.ReturnType != "StepFunction" || len(f.Params) != 2 {
		t.Errorf("createStep header: return %q params %v", f.ReturnType, f.Params)
	}
	if f := fns["double"]; f.LineEnd != f.LineStart {
		t.Errorf("expression arrow spans lines %d-%d", f.LineStart, f.LineEnd)
	}
	if f := fns["useStore"]; len(f.Params) != 2 {
		t.Errorf("useStore params %v (Record<string, string> must stay one parameter)", f.Params)
	}
	if len(m.Classes) != 1 {
		t.Fatalf("classes: %+v", m.Classes)
	}
	c := m.Classes[0]
	if c.Name != "StepResponse" || c.Extends != "Base" || len(c.Implements) != 2 {
		t.Errorf("class header: %+v", c)
	}
	methods := map[string]bool{}
	for _, mth := range c.Methods {
		methods[mth.Name] = true
	}
	if !methods["retrieve"] || !methods["handle"] {
		t.Errorf("methods: %v", methods)
	}
	if len(m.Interfaces) != 1 || len(m.Interfaces[0].Extends) != 2 {
		t.Errorf("interface: %+v", m.Interfaces)
	}
}

// Imports of a workspace package by name (with an exports map pointing at
// build output) and nested barrels resolve to the defining file, and
// parameter types become REFERENCES.
func TestMonorepoPackageImportsResolve(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"packages/utils/package.json": `{"name": "@acme/utils", "main": "dist/index.js",
			"exports": {".": {"types": "./dist/index.d.ts", "default": "./dist/index.js"}, "./errors": "./dist/errors/index.js"}}`,
		"packages/utils/src/index.ts":              "export * from './common'\n",
		"packages/utils/src/common/index.ts":       "export * from './promise-all'\nexport { AcmeError as Error2 } from '../errors'\n",
		"packages/utils/src/common/promise-all.ts": "export async function promiseAll(xs: Promise<unknown>[]) {\n  return Promise.all(xs)\n}\n",
		"packages/utils/src/errors/index.ts":       "export class AcmeError {\n  constructor(msg: string) {}\n}\n",
		"packages/types/package.json":              `{"name": "@acme/types"}`,
		"packages/types/src/index.ts":              "export interface SelectParams {\n  fields?: string\n}\n",
		"apps/web/tsconfig.json":                   "{\n  // comments are allowed\n  \"compilerOptions\": { \"paths\": { \"@/*\": [\"./src/*\"] }, },\n}\n",
		"apps/web/src/lib/thing.ts":                "export function thing() {}\n",
		"apps/web/src/handler.ts": `import { promiseAll } from "@acme/utils"
import { AcmeError } from "@acme/utils/errors"
import type { SelectParams } from "@acme/types"
import { thing } from "@/lib/thing"

export async function handle(
  params: SelectParams
) {
  await promiseAll([])
  thing()
  throw new AcmeError("x")
}
`,
	})
	res, err := AnalyzeDirectory(root)
	if err != nil {
		t.Fatal(err)
	}
	id := map[string]string{}
	for _, e := range res.Entities {
		id[e.Package+"."+e.Name] = e.ID
	}
	handle := id["apps.web.src.handler.handle"]
	want := map[string]string{
		"packages.utils.src.common.promise-all.promiseAll": "CALLS",
		"packages.utils.src.errors.AcmeError":              "CALLS",
		"apps.web.src.lib.thing.thing":                     "CALLS",
		"packages.types.src.SelectParams":                  "REFERENCES",
	}
	got := map[string]bool{}
	for _, r := range res.Relationships {
		if r.FromID == handle {
			got[r.ToID+"|"+r.ClaimType] = true
		}
	}
	for target, kind := range want {
		if id[target] == "" {
			t.Errorf("entity %s missing", target)
			continue
		}
		if !got[id[target]+"|"+kind] {
			t.Errorf("no %s edge from handle to %s", kind, target)
		}
	}
}
