// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/runtime"
	"github.com/myshra777-ai/garuda/internal/store"
	"github.com/spf13/cobra"
)

var (
	runtimeOTelFileFlag       string
	runtimeWorkspaceFlag      string
	runtimeRepoFlag           string
	runtimeJSONFlag           bool
	runtimeIngestFlag         bool
	runtimeFailContradictFlag bool
)

var runtimeCmd = &cobra.Command{
	Use:   "runtime",
	Short: "P7 Live Runtime OTel Reconciliation: ingest OpenTelemetry traces and reconcile against static AST symbols",
}

var runtimeReconcileCmd = &cobra.Command{
	Use:   "reconcile",
	Short: "Reconcile OpenTelemetry OTLP/JSON traces against static workspace symbols (SUPPORTED, UNVERIFIED, CONTRADICTED, UNMAPPED)",
	RunE: func(cmd *cobra.Command, args []string) error {
		if strings.TrimSpace(runtimeOTelFileFlag) == "" {
			return fmt.Errorf("--otel <trace.json> is required")
		}
		obs, err := runtime.ParseOTLPTraceFile(runtimeOTelFileFlag)
		if err != nil {
			return err
		}

		var staticSyms []runtime.StaticSymbol
		wsName := strings.TrimSpace(runtimeWorkspaceFlag)
		if wsName == "" {
			wsName = "default"
		}

		if dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL")); dbURL != "" {
			if st, sErr := store.NewPostgresStore(dbURL); sErr == nil {
				defer st.Close()
				ctx := context.Background()
				tenantID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
				if rawT := strings.TrimSpace(os.Getenv("GARUDA_TENANT_ID")); rawT != "" {
					if parsed, pErr := uuid.Parse(rawT); pErr == nil {
						tenantID = parsed
					}
				}
				var wsID uuid.UUID
				if qErr := st.Pool().QueryRow(ctx, `SELECT id FROM workspaces WHERE tenant_id = $1 AND name = $2 LIMIT 1`, tenantID, wsName).Scan(&wsID); qErr == nil && wsID != uuid.Nil {
					if runtimeIngestFlag && len(obs) > 0 {
						eng := runtime.NewVerificationEngine(st.Pool())
						if iErr := eng.IngestAndVerify(ctx, tenantID, wsID, obs); iErr != nil {
							return fmt.Errorf("ingest runtime observations: %w", iErr)
						}
					}
					rows, rErr := st.Pool().Query(ctx, `
						SELECT name, COALESCE(package, ''), COALESCE(kind, ''), COALESCE(file_path, ''), is_exported
						FROM entities
						WHERE workspace_id = $1 AND is_exported = true AND kind IN ('function', 'method')
						ORDER BY name
						LIMIT 2000
					`, wsID)
					if rErr == nil {
						defer rows.Close()
						for rows.Next() {
							var s runtime.StaticSymbol
							if rows.Scan(&s.Name, &s.Package, &s.Kind, &s.File, &s.IsExported) == nil {
								staticSyms = append(staticSyms, s)
							}
						}
					}
				}
			}
		}

		if len(staticSyms) == 0 {
			repoDir := strings.TrimSpace(runtimeRepoFlag)
			if repoDir == "" {
				repoDir = "."
			}
			staticSyms = scanLocalExportedGoSymbols(repoDir)
		}

		report := runtime.ReconcileStaticAndRuntime(wsName, runtimeOTelFileFlag, staticSyms, obs)
		if runtimeJSONFlag {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(report); err != nil {
				return err
			}
		} else {
			fmt.Print(runtime.FormatReconciliationMarkdown(report))
		}
		if runtimeFailContradictFlag && report.Summary.ContradictedCount > 0 {
			return fmt.Errorf("detected %d runtime contradiction(s)", report.Summary.ContradictedCount)
		}
		return nil
	},
}

func scanLocalExportedGoSymbols(root string) []runtime.StaticSymbol {
	var out []runtime.StaticSymbol
	fset := token.NewFileSet()
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			n := d.Name()
			if n == ".git" || n == "vendor" || n == "node_modules" || n == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, pErr := parser.ParseFile(fset, path, nil, 0)
		if pErr != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		pkg := f.Name.Name
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !fn.Name.IsExported() {
				continue
			}
			out = append(out, runtime.StaticSymbol{
				Name:       fn.Name.Name,
				Package:    pkg,
				Kind:       "function",
				File:       filepath.ToSlash(rel),
				IsExported: true,
			})
		}
		return nil
	})
	return out
}

func init() {
	runtimeReconcileCmd.Flags().StringVar(&runtimeOTelFileFlag, "otel", "", "Path to OpenTelemetry OTLP/JSON trace file")
	runtimeReconcileCmd.Flags().StringVarP(&runtimeWorkspaceFlag, "workspace", "w", "default", "Workspace name")
	runtimeReconcileCmd.Flags().StringVar(&runtimeRepoFlag, "repo", ".", "Fallback local repository path when DATABASE_URL is unset")
	runtimeReconcileCmd.Flags().BoolVar(&runtimeJSONFlag, "json", false, "Emit structured JSON reconciliation report")
	runtimeReconcileCmd.Flags().BoolVar(&runtimeIngestFlag, "ingest", false, "Persist OTel observations into Postgres runtime_observations")
	runtimeReconcileCmd.Flags().BoolVar(&runtimeFailContradictFlag, "fail-on-contradiction", false, "Exit non-zero if any runtime contradiction is detected")

	runtimeCmd.AddCommand(runtimeReconcileCmd)
	rootCmd.AddCommand(runtimeCmd)
}
