// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package talon

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/myshra777-ai/garuda/internal/analyzer"
)

// Test-file statuses reported by CollectTestEvidence.
const (
	TestFileHasTests      = "tests"          // defines at least one test, benchmark, fuzz target or example
	TestFileHelperOnly    = "helper_only"    // compiled into the test binary but defines none of those
	TestFileBuildExcluded = "build_excluded" // excluded by the active GOOS/GOARCH/cgo/build tags
	TestFileDeleted       = "deleted"        // removed by the change
	TestFileUnreadable    = "unreadable"     // outside the checkout, not a regular file, or unreadable
	TestFileParseError    = "parse_error"    // not valid Go
)

// TestEvidenceStatic marks evidence obtained by parsing only. No test was run,
// so it never establishes that a test passed (issue #208, phase 1).
const TestEvidenceStatic = "static"

// TestEvidence describes the changed Go test files of a diff. It is reporting
// only: the files stay in EvidenceCoverage.UnresolvedFiles and no coverage or
// gate decision reads this field.
type TestEvidence struct {
	Mode         string             `json:"mode"`
	BuildContext string             `json:"build_context"`
	TestCount    int                `json:"test_count"`
	Files        []TestFileEvidence `json:"files"`
}

// TestFileEvidence is the static evidence for one changed _test.go file.
type TestFileEvidence struct {
	File       string   `json:"file"`
	Status     string   `json:"status"`
	Package    string   `json:"package,omitempty"`
	SHA256     string   `json:"sha256,omitempty"`
	Tests      []string `json:"tests,omitempty"`
	Benchmarks []string `json:"benchmarks,omitempty"`
	Fuzz       []string `json:"fuzz,omitempty"`
	Examples   []string `json:"examples,omitempty"`
	Detail     string   `json:"detail,omitempty"`
}

// CollectTestEvidence parses every changed Go test file under root against the
// active build context. It returns nil when the change has no Go test files.
// Files are read through an os.Root, so a path or symlink that leaves the
// checkout is reported as unreadable rather than followed.
func CollectTestEvidence(root string, changedFiles []string, bc *analyzer.BuildContext) *TestEvidence {
	var files []string
	seen := map[string]bool{}
	for _, f := range changedFiles {
		f = normalizeChangedPath(f)
		if strings.HasSuffix(f, "_test.go") && !seen[f] {
			seen[f] = true
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		return nil
	}
	sort.Strings(files)

	bctx := testBuildContext(bc)
	ev := &TestEvidence{
		Mode:         TestEvidenceStatic,
		BuildContext: describeTestBuildContext(bctx),
		Files:        make([]TestFileEvidence, 0, len(files)),
	}
	rootFS, rootErr := os.OpenRoot(root)
	if rootErr == nil {
		defer rootFS.Close()
	}
	for _, f := range files {
		var fe TestFileEvidence
		if rootErr != nil {
			fe = TestFileEvidence{File: f, Status: TestFileUnreadable, Detail: rootErr.Error()}
		} else {
			fe = collectTestFile(rootFS, bctx, f)
		}
		ev.TestCount += len(fe.Tests)
		ev.Files = append(ev.Files, fe)
	}
	return ev
}

func collectTestFile(rootFS *os.Root, bctx build.Context, rel string) TestFileEvidence {
	fe := TestFileEvidence{File: rel}
	if !filepath.IsLocal(filepath.FromSlash(rel)) {
		fe.Status, fe.Detail = TestFileUnreadable, "path is outside the checkout"
		return fe
	}
	data, err := readRegularFile(rootFS, filepath.FromSlash(rel))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		fe.Status = TestFileDeleted
		return fe
	case err != nil:
		fe.Status, fe.Detail = TestFileUnreadable, err.Error()
		return fe
	}
	sum := sha256.Sum256(data)
	fe.SHA256 = fmt.Sprintf("%x", sum[:])

	dir, name := path.Split(rel)
	bctx.OpenFile = func(string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }
	match, err := bctx.MatchFile(dir, name)
	if err != nil {
		fe.Status, fe.Detail = TestFileParseError, err.Error()
		return fe
	}
	if !match {
		fe.Status = TestFileBuildExcluded
		return fe
	}

	file, err := parser.ParseFile(token.NewFileSet(), rel, data, parser.SkipObjectResolution)
	if err != nil {
		fe.Status, fe.Detail = TestFileParseError, err.Error()
		return fe
	}
	fe.Package = file.Name.Name
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil {
			continue
		}
		name := fn.Name.Name
		switch {
		case isTestFunc(fn, "Test", "T") && name != "TestMain":
			fe.Tests = append(fe.Tests, name)
		case isTestFunc(fn, "Benchmark", "B"):
			fe.Benchmarks = append(fe.Benchmarks, name)
		case isTestFunc(fn, "Fuzz", "F"):
			fe.Fuzz = append(fe.Fuzz, name)
		case isExampleFunc(fn):
			fe.Examples = append(fe.Examples, name)
		}
	}
	if len(fe.Tests)+len(fe.Benchmarks)+len(fe.Fuzz)+len(fe.Examples) == 0 {
		fe.Status = TestFileHelperOnly
	} else {
		fe.Status = TestFileHasTests
	}
	return fe
}

// readRegularFile reads one regular file through rootFS, refusing symlinks and
// other non-regular files so a test file cannot point outside the checkout.
func readRegularFile(rootFS *os.Root, rel string) ([]byte, error) {
	info, err := rootFS.Lstat(rel)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file (%s)", info.Mode().Type())
	}
	f, err := rootFS.Open(rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// isTestFunc applies go test's rules: prefix, then an upper-case letter, digit
// or underscore (TestX, Test1, Test_x but not Testx), and one *testing.<typ> parameter.
func isTestFunc(fn *ast.FuncDecl, prefix, typ string) bool {
	name := fn.Name.Name
	if !strings.HasPrefix(name, prefix) {
		return false
	}
	if rest := strings.TrimPrefix(name, prefix); rest != "" {
		if r, _ := utf8.DecodeRuneInString(rest); unicode.IsLower(r) {
			return false
		}
	}
	params := fn.Type.Params.List
	if len(params) != 1 || len(params[0].Names) > 1 || fn.Type.Results != nil {
		return false
	}
	star, ok := params[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == typ
}

// isExampleFunc reports an Example function: no parameters and no results.
func isExampleFunc(fn *ast.FuncDecl) bool {
	name := fn.Name.Name
	if !strings.HasPrefix(name, "Example") {
		return false
	}
	if rest := strings.TrimPrefix(name, "Example"); rest != "" {
		if r, _ := utf8.DecodeRuneInString(rest); unicode.IsLower(r) {
			return false
		}
	}
	return fn.Type.Params.NumFields() == 0 && fn.Type.Results == nil
}

func testBuildContext(bc *analyzer.BuildContext) build.Context {
	bctx := build.Default
	if bc != nil {
		if bc.TargetOS != "" {
			bctx.GOOS = bc.TargetOS
		}
		if bc.TargetArch != "" {
			bctx.GOARCH = bc.TargetArch
		}
		bctx.CgoEnabled = bc.CGOEnabled
		bctx.BuildTags = append([]string(nil), bc.BuildTags...)
	}
	return bctx
}

func describeTestBuildContext(bctx build.Context) string {
	cgo := "off"
	if bctx.CgoEnabled {
		cgo = "on"
	}
	tags := "none"
	if len(bctx.BuildTags) > 0 {
		tags = strings.Join(bctx.BuildTags, ",")
	}
	return fmt.Sprintf("%s/%s cgo=%s tags=%s", bctx.GOOS, bctx.GOARCH, cgo, tags)
}
