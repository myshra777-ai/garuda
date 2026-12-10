// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/ast/python"
)

// IsPythonProject returns true if absPath looks like a Python project.
func IsPythonProject(absPath string) bool {
	markers := []string{"pyproject.toml", "setup.py", "requirements.txt", "Pipfile"}
	for _, m := range markers {
		if _, err := os.Stat(filepath.Join(absPath, m)); err == nil {
			return true
		}
	}

	if _, err := os.Stat(filepath.Join(absPath, "go.mod")); err == nil {
		return false
	}

	pyCount := 0
	_ = filepath.Walk(absPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			base := info.Name()
			if strings.HasPrefix(base, ".") ||
				base == "venv" || base == ".venv" || base == "env" ||
				base == "__pycache__" || base == "node_modules" ||
				base == "site-packages" || base == "dist" || base == "build" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".py") {
			pyCount++
		}
		return nil
	})

	return pyCount > 0
}

// AnalyzePythonWorkspace runs the Python AST & type-annotation resolver and converts
// the result into the standard analyzer.Result shape with explicit ResolutionStatus,
// ResolutionMethod, and source file/line Evidence.
func AnalyzePythonWorkspace(ctx context.Context, absPath string) (*Result, error) {
	pyResult, err := python.AnalyzeDirectory(absPath, "", "")
	if err != nil {
		return nil, err
	}

	buildCtx := ResolveBuildContext(absPath, "python", "", nil)
	buildCtx.ActiveFilesCount = pyResult.Stats.Files
	buildCtx.GraphFingerprint = pyResult.Fingerprint
	buildCtx.ReceiptHash = buildCtx.ComputeReceiptHash()

	result := &Result{
		Fingerprint:  pyResult.Fingerprint,
		AnalyzedAt:   time.Now().UTC(),
		Source:       absPath,
		BuildContext: buildCtx,
		Stats: Stats{
			Files:            pyResult.Stats.Files,
			Packages:         countUniquePackages(pyResult.Entities),
			Structs:          pyResult.Stats.Classes,
			Interfaces:       0,
			Functions:        pyResult.Stats.Functions + pyResult.Stats.Methods,
			Imports:          pyResult.Stats.Imports,
			AnalysisComplete: len(pyResult.UnresolvedImports) == 0,
		},
		TypeDiagnostics:   append([]string(nil), pyResult.Diagnostics...),
		UnresolvedImports: append([]string(nil), pyResult.UnresolvedImports...),
		IncrementalStats: &IncrementalStats{
			CachedFiles:      pyResult.Stats.CachedFiles,
			ParsedFiles:      pyResult.Stats.ParsedFiles,
			InvalidatedFiles: append([]string(nil), pyResult.Stats.InvalidatedFiles...),
		},
	}

	for _, e := range pyResult.Entities {
		result.Entities = append(result.Entities, Entity{
			ID:          e.ID,
			Kind:        mapPythonKindToEntityKind(e.Kind),
			Name:        e.Name,
			Package:     e.Package,
			ModulePath:  e.Package,
			PackagePath: e.Package,
			File:        e.FilePath,
			Line:        e.LineStart,
			LineStart:   e.LineStart,
			LineEnd:     e.LineEnd,
			Exported:    e.IsExported,
			Language:    "python",
			Signature:   e.Signature,
		})
	}

	seenEdges := make(map[string]bool)
	for _, r := range pyResult.Relationships {
		resStatus := r.ResolutionStatus
		if resStatus == "" {
			resStatus = "RESOLVED"
		}
		resMethod := r.ResolutionMethod
		if resMethod == "" {
			if r.ClaimType == "IMPORTS" {
				resMethod = "PYTHON_IMPORT"
			} else if r.Confidence >= 0.90 {
				resMethod = "AST_EXACT"
			} else {
				resMethod = "HEURISTIC"
			}
		}
		evFile := r.FilePath
		if rel, relErr := filepath.Rel(absPath, r.FilePath); relErr == nil && !strings.HasPrefix(rel, "..") {
			evFile = rel
		}
		evLine := r.Line
		if evLine <= 0 {
			evLine = 1
		}
		edgeKey := r.FromID + "|" + r.ToID + "|" + r.ClaimType
		seenEdges[edgeKey] = true

		result.Relationships = append(result.Relationships, Relationship{
			From:             r.FromID,
			To:               r.ToID,
			Type:             r.ClaimType,
			IsTypeOnly:       r.IsTypeOnly,
			Confidence:       r.Confidence,
			ResolutionStatus: resStatus,
			ResolutionMethod: resMethod,
			EpistemicClass:   "OBSERVATION",
			Evidence: Evidence{
				File:      evFile,
				Line:      evLine,
				LineStart: evLine,
				LineEnd:   evLine,
				Commit:    buildCtx.CommitSHA,
				Analyzer:  "python/ast-type-resolver",
			},
		})
	}

	// Path A supplemental module-name import resolution
	pkgIndex := make(map[string]uuid.UUID)
	for _, e := range result.Entities {
		if e.Kind == KindPackage {
			if parsedID, pErr := uuid.Parse(e.ID); pErr == nil {
				pkgIndex[e.Name] = parsedID
			}
		}
	}
	if len(pkgIndex) > 0 {
		if importRels, ierr := ResolvePythonImports(absPath, pkgIndex); ierr == nil {
			for _, ir := range importRels {
				fromID := ir.From
				if id, ok := pkgIndex[ir.From]; ok {
					fromID = id.String()
				}
				toID := ir.To
				if id, ok := pkgIndex[ir.To]; ok {
					toID = id.String()
				}
				key := fromID + "|" + toID + "|" + ir.Type
				if !seenEdges[key] {
					seenEdges[key] = true
					ir.From = fromID
					ir.To = toID
					result.Relationships = append(result.Relationships, ir)
				}
			}
		}
	}
	return result, nil
}

func mapPythonKindToEntityKind(kind string) EntityKind {
	switch kind {
	case "class":
		return KindClass
	case "function":
		return KindFunction
	case "method":
		return KindMethod
	case "module":
		return KindPackage
	case "import":
		return KindExternal
	case "variable":
		return KindVariable
	case "constant":
		return KindConstant
	default:
		return EntityKind(kind)
	}
}

func countUniquePackages(entities []python.EntityRecord) int {
	seen := make(map[string]bool)
	for _, e := range entities {
		if e.Package != "" {
			seen[e.Package] = true
		}
	}
	return len(seen)
}
