// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package contract

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// SpecFormat identifies the API contract specification format.
type SpecFormat string

const (
	FormatOpenAPI  SpecFormat = "openapi"
	FormatProtobuf SpecFormat = "protobuf"
	FormatGraphQL  SpecFormat = "graphql"
)

// MismatchKind categorizes P5 Contract Intelligence findings.
type MismatchKind string

const (
	MismatchContractualHole      MismatchKind = "CONTRACTUAL_HOLE"
	MismatchUndocumentedEndpoint MismatchKind = "UNDOCUMENTED_ENDPOINT"
	MismatchGhostDependency      MismatchKind = "GHOST_DEPENDENCY"
)

// BreakingChangeKind categorizes contract diff changes between spec revisions.
type BreakingChangeKind string

const (
	ChangeEndpointRemoved      BreakingChangeKind = "ENDPOINT_REMOVED"
	ChangeRequiredParamAdded   BreakingChangeKind = "REQUIRED_PARAM_ADDED"
	ChangeResponseFieldRemoved BreakingChangeKind = "RESPONSE_FIELD_REMOVED"
	ChangeEndpointAdded        BreakingChangeKind = "ENDPOINT_ADDED"
)

// SpecEndpoint is an endpoint or RPC declared in an OpenAPI, Protobuf, or GraphQL spec.
type SpecEndpoint struct {
	Format         SpecFormat `json:"format"`
	Method         string     `json:"method"`
	Path           string     `json:"path"`
	NormalizedPath string     `json:"normalized_path"`
	OperationID    string     `json:"operation_id,omitempty"`
	RequiredParams []string   `json:"required_params,omitempty"`
	ResponseFields []string   `json:"response_fields,omitempty"`
	File           string     `json:"file"`
	Line           int        `json:"line,omitempty"`
}

// CodeRoute is an HTTP route handler implemented in Go, TypeScript/JS, or Python source code.
type CodeRoute struct {
	Method         string `json:"method"`
	Path           string `json:"path"`
	NormalizedPath string `json:"normalized_path"`
	Language       string `json:"language"`
	File           string `json:"file"`
	Line           int    `json:"line"`
}

// ClientCall is an outbound internal API call observed in source code.
type ClientCall struct {
	Method         string `json:"method"`
	Path           string `json:"path"`
	NormalizedPath string `json:"normalized_path"`
	Language       string `json:"language"`
	File           string `json:"file"`
	Line           int    `json:"line"`
}

// ContractMismatch is a concrete P5 finding backed by file:line evidence.
type ContractMismatch struct {
	Kind        MismatchKind `json:"kind"`
	Severity    string       `json:"severity"`
	Method      string       `json:"method,omitempty"`
	Path        string       `json:"path"`
	File        string       `json:"file"`
	Line        int          `json:"line,omitempty"`
	Summary     string       `json:"summary"`
	Remediation string       `json:"remediation"`
}

// ContractReport is the full output of P5 repository contract analysis.
type ContractReport struct {
	RepoPath   string   `json:"repo_path"`
	SpecsFound []string `json:"specs_found"`
	// SpecErrors lists files that look like specs but could not be parsed.
	// They are reported, never silently dropped, so "0 specs" is not claimed
	// for a repository whose spec is merely broken.
	SpecErrors    []SpecParseError   `json:"spec_errors,omitempty"`
	SpecEndpoints []SpecEndpoint     `json:"spec_endpoints"`
	CodeRoutes    []CodeRoute        `json:"code_routes"`
	ClientCalls   []ClientCall       `json:"client_calls"`
	Mismatches    []ContractMismatch `json:"mismatches"`
	CoverageNote  string             `json:"coverage_note,omitempty"`
	Summary       ContractSummary    `json:"summary"`
}

// SpecParseError is a spec-like file that failed to parse.
type SpecParseError struct {
	File  string `json:"file"`
	Error string `json:"error"`
}

// ContractSummary aggregates counts for quick CLI/MCP/CI consumption.
type ContractSummary struct {
	SpecFiles             int `json:"spec_files"`
	SpecParseErrors       int `json:"spec_parse_errors"`
	SpecEndpoints         int `json:"spec_endpoints"`
	CodeRoutes            int `json:"code_routes"`
	ClientCalls           int `json:"client_calls"`
	ContractualHoles      int `json:"contractual_holes"`
	UndocumentedEndpoints int `json:"undocumented_endpoints"`
	GhostDependencies     int `json:"ghost_dependencies"`
	TotalMismatches       int `json:"total_mismatches"`
}

// ContractDiffChange describes one breaking or additive change between two OpenAPI specs.
type ContractDiffChange struct {
	Kind     BreakingChangeKind `json:"kind"`
	Breaking bool               `json:"breaking"`
	Severity string             `json:"severity"`
	Method   string             `json:"method"`
	Path     string             `json:"path"`
	Detail   string             `json:"detail"`
}

// ContractDiffReport compares a base and head API specification.
type ContractDiffReport struct {
	BaseSpec      string               `json:"base_spec"`
	HeadSpec      string               `json:"head_spec"`
	BreakingCount int                  `json:"breaking_count"`
	AdditiveCount int                  `json:"additive_count"`
	Changes       []ContractDiffChange `json:"changes"`
}

var (
	skipContractDirs = map[string]bool{
		".git": true, "node_modules": true, "vendor": true, "dist": true,
		"build": true, "testdata": true, "examples": true, ".garuda": true,
		".next": true, "__pycache__": true, ".venv": true,
	}

	httpMethods = map[string]bool{
		"GET": true, "POST": true, "PUT": true, "DELETE": true,
		"PATCH": true, "HEAD": true, "OPTIONS": true,
	}

	paramBraceRe = regexp.MustCompile(`\{[^/}]+\}`)
	paramTplRe   = regexp.MustCompile(`\$\{[^/}]+\}`)
	paramColonRe = regexp.MustCompile(`:[A-Za-z_][A-Za-z0-9_]*`)
	paramAngleRe = regexp.MustCompile(`<[^/>]+>`)

	// Go route registration patterns: HandleFunc("GET /api/...", ...), HandleFunc("/api/...", ...), r.Get("/api/...", ...)
	goMuxRouteRe    = regexp.MustCompile(`(?i)(?:HandleFunc|Handle)\(\s*"(?:(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS)\s+)?(/[^"\s]+)"`)
	goRouterRouteRe = regexp.MustCompile(`\.\s*(GET|POST|PUT|DELETE|PATCH|Get|Post|Put|Delete|Patch)\(\s*"(/[^"\s]+)"`)

	// JS/TS route patterns: app.get('/api/...'), router.post("/api/...")
	jsRouteRe = regexp.MustCompile(`(?i)\b(?:app|router|fastify|server)\.(get|post|put|delete|patch)\(\s*["'\x60](/[^"'\x60\s]+)["'\x60]`)
	// Go oapi-codegen / chi MethodFunc pattern
	goMethodFuncRe = regexp.MustCompile(`\.(?:MethodFunc|Method)\(\s*"(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS)"\s*,\s*"(/[^"\s]+)"`)

	// Next.js / Medusa file-system route handler exports: export async function GET(...) / export const POST =
	fsRouteExportRe = regexp.MustCompile(`(?m)^\s*export\s+(?:async\s+function|const|function)\s+(GET|POST|PUT|DELETE|PATCH)\b`)

	// TSOA / NestJS class + method decorators: @Route("api/v1/...") + @Get("...")
	tsoaClassRouteRe  = regexp.MustCompile(`(?i)@(?:Route|Controller)\(\s*["']([^"']+)["']`)
	tsoaMethodRouteRe = regexp.MustCompile(`(?i)@(Get|Post|Put|Delete|Patch)\(\s*(?:["']([^"']*)["'])?`)

	// Python FastAPI/Flask patterns: APIRouter(prefix="/v1/..."), @router.get("/...")
	pyPrefixRe = regexp.MustCompile(`(?i)APIRouter\([^)]*prefix\s*=\s*["']([^"']+)["']`)
	pyRouteRe  = regexp.MustCompile(`(?i)@(?:app|router|bp)\.(get|post|put|delete|patch)\(\s*["'](/[^"'\s]*)["']`)

	// Internal API client call patterns across JS/TS, Go, and Python
	jsFetchCallRe = regexp.MustCompile(`\b(?:fetch|axios\.(?:get|post|put|delete|patch))\(\s*["'\x60]((?:/api/|/v[0-9]+/)[^"'\x60\s?]+)["'\x60?]`)
	goHTTPReqRe   = regexp.MustCompile(`http\.NewRequest(?:WithContext)?\([^,]+,\s*(?:http\.Method(Get|Post|Put|Delete|Patch)|"(GET|POST|PUT|DELETE|PATCH)")\s*,\s*[^"]*?((?:/api/|/v[0-9]+/)[^"\s?]+)`)
	pyReqCallRe   = regexp.MustCompile(`(?i)\brequests\.(get|post|put|delete|patch)\(\s*[^"']*["'][^"']*?((?:/api/|/v[0-9]+/)[^"'\s?]+)`)

	// Protobuf patterns
	protoServiceRe = regexp.MustCompile(`^\s*service\s+([A-Za-z_][A-Za-z0-9_]*)`)
	protoRPCRe     = regexp.MustCompile(`^\s*rpc\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(([^)]+)\)\s*returns\s*\(([^)]+)\)`)

	// GraphQL patterns
	gqlTypeRe  = regexp.MustCompile(`^\s*type\s+(Query|Mutation|Subscription)\b`)
	gqlFieldRe = regexp.MustCompile(`^\s*([a-zA-Z_][a-zA-Z0-9_]*)\s*(?:\([^)]*\))?\s*:`)
)

// NormalizeRoutePath canonicalizes path parameters and trailing slashes so
// OpenAPI `/api/v1/users/{id}`, Gin `/api/v1/users/:id`, and JS `/api/v1/users/${id}` match.
func NormalizeRoutePath(raw string) string {
	p := strings.TrimSpace(raw)
	if idx := strings.IndexByte(p, '?'); idx >= 0 {
		p = p[:idx]
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	p = paramTplRe.ReplaceAllString(p, "{param}")
	p = paramBraceRe.ReplaceAllString(p, "{param}")
	p = paramColonRe.ReplaceAllString(p, "{param}")
	p = paramAngleRe.ReplaceAllString(p, "{param}")
	for strings.Contains(p, "//") {
		p = strings.ReplaceAll(p, "//", "/")
	}
	if len(p) > 1 {
		p = strings.TrimRight(p, "/")
	}
	return p
}

// AnalyzeRepository scans specs (OpenAPI, Protobuf, GraphQL) and source code
// (Go, TypeScript/JS, Python) to identify Contractual Holes, Undocumented Endpoints,
// and Ghost Dependencies backed by exact file:line evidence.
func AnalyzeRepository(repoPath string) (*ContractReport, error) {
	absRoot, err := filepath.Abs(repoPath)
	if err != nil {
		return nil, err
	}
	report := &ContractReport{
		RepoPath:      absRoot,
		SpecsFound:    []string{},
		SpecEndpoints: []SpecEndpoint{},
		CodeRoutes:    []CodeRoute{},
		ClientCalls:   []ClientCall{},
		Mismatches:    []ContractMismatch{},
	}

	err = filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if skipContractDirs[name] && path != absRoot {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(absRoot, path)
		if err != nil {
			rel = path
		}
		rel = filepath.ToSlash(rel)
		lower := strings.ToLower(name)

		switch {
		case isOpenAPIFile(lower) && !isMirrorDocSpec(rel):
			data, rErr := os.ReadFile(path)
			if rErr != nil {
				return nil
			}
			eps, pErr := ParseOpenAPISpec(data, rel)
			if pErr != nil && looksLikeOpenAPI(data) {
				report.SpecErrors = append(report.SpecErrors, SpecParseError{File: rel, Error: pErr.Error()})
			}
			if pErr == nil && len(eps) > 0 {
				report.SpecsFound = append(report.SpecsFound, rel)
				report.SpecEndpoints = append(report.SpecEndpoints, eps...)
			}
		case strings.HasSuffix(lower, ".proto"):
			data, rErr := os.ReadFile(path)
			if rErr != nil {
				return nil
			}
			eps := parseProtoSpec(string(data), rel)
			if len(eps) > 0 {
				report.SpecsFound = append(report.SpecsFound, rel)
				report.SpecEndpoints = append(report.SpecEndpoints, eps...)
			}
		case strings.HasSuffix(lower, ".graphql") || strings.HasSuffix(lower, ".gql"):
			data, rErr := os.ReadFile(path)
			if rErr != nil {
				return nil
			}
			eps := parseGraphQLSpec(string(data), rel)
			if len(eps) > 0 {
				report.SpecsFound = append(report.SpecsFound, rel)
				report.SpecEndpoints = append(report.SpecEndpoints, eps...)
			}
		case strings.HasSuffix(lower, ".go") && !strings.HasSuffix(lower, "_test.go"):
			scanCodeFile(path, rel, "go", report)
		case (strings.HasSuffix(lower, ".ts") || strings.HasSuffix(lower, ".tsx") || strings.HasSuffix(lower, ".js") || strings.HasSuffix(lower, ".jsx")) && !strings.Contains(lower, ".test.") && !strings.Contains(lower, ".spec."):
			scanCodeFile(path, rel, "javascript", report)
		case strings.HasSuffix(lower, ".py") && !strings.HasPrefix(lower, "test_") && !strings.HasSuffix(lower, "_test.py"):
			scanCodeFile(path, rel, "python", report)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	reconcileContracts(report)
	return report, nil
}

func isMirrorDocSpec(rel string) bool {
	l := strings.ToLower(rel)
	return strings.HasPrefix(l, "www/") || strings.HasPrefix(l, "website/") ||
		strings.Contains(l, "/www/") || strings.Contains(l, "/apps/resources/") ||
		strings.Contains(l, "/apps/api-reference/")
}

func isOpenAPIFile(lowerName string) bool {
	if !(strings.HasSuffix(lowerName, ".yaml") || strings.HasSuffix(lowerName, ".yml") || strings.HasSuffix(lowerName, ".json")) {
		return false
	}
	return strings.Contains(lowerName, "openapi") || strings.Contains(lowerName, "swagger")
}

// ParseOpenAPISpec extracts HTTP endpoints, required parameters, and top-level response fields.
func ParseOpenAPISpec(data []byte, fileLabel string) ([]SpecEndpoint, error) {
	var raw map[string]interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		if yErr := yaml.Unmarshal(data, &raw); yErr != nil {
			return nil, yErr
		}
	}
	if raw == nil {
		return nil, fmt.Errorf("empty spec")
	}
	// Must look like OpenAPI 3.x or Swagger 2.x
	if _, ok := raw["openapi"]; !ok {
		if _, ok2 := raw["swagger"]; !ok2 {
			return nil, fmt.Errorf("not an openapi/swagger document")
		}
	}
	pathsObj, ok := raw["paths"].(map[string]interface{})
	if !ok {
		return nil, nil
	}

	lineMap := indexPathLines(string(data))
	var endpoints []SpecEndpoint
	for rawPath, pathItemAny := range pathsObj {
		pathItem, ok := pathItemAny.(map[string]interface{})
		if !ok {
			continue
		}
		norm := NormalizeRoutePath(rawPath)
		for methodKey, opAny := range pathItem {
			method := strings.ToUpper(strings.TrimSpace(methodKey))
			if !httpMethods[method] {
				continue
			}
			op, _ := opAny.(map[string]interface{})
			ep := SpecEndpoint{
				Format:         FormatOpenAPI,
				Method:         method,
				Path:           rawPath,
				NormalizedPath: norm,
				File:           fileLabel,
				Line:           lineMap[rawPath],
			}
			if op != nil {
				if oid, ok := op["operationId"].(string); ok {
					ep.OperationID = oid
				}
				ep.RequiredParams = extractRequiredParams(op)
				ep.ResponseFields = extractResponseFields(op)
			}
			endpoints = append(endpoints, ep)
		}
	}
	sort.Slice(endpoints, func(i, j int) bool {
		if endpoints[i].NormalizedPath != endpoints[j].NormalizedPath {
			return endpoints[i].NormalizedPath < endpoints[j].NormalizedPath
		}
		return endpoints[i].Method < endpoints[j].Method
	})
	return endpoints, nil
}

func indexPathLines(content string) map[string]int {
	out := map[string]int{}
	for idx, line := range strings.Split(content, "\n") {
		trim := strings.TrimSpace(line)
		trim = strings.Trim(trim, `"'`)
		if strings.HasPrefix(trim, "/") {
			if colon := strings.IndexByte(trim, ':'); colon > 0 {
				key := strings.Trim(trim[:colon], `"' `)
				if _, exists := out[key]; !exists {
					out[key] = idx + 1
				}
			}
		}
	}
	return out
}

func extractRequiredParams(op map[string]interface{}) []string {
	var req []string
	params, ok := op["parameters"].([]interface{})
	if !ok {
		return nil
	}
	for _, pAny := range params {
		p, ok := pAny.(map[string]interface{})
		if !ok {
			continue
		}
		isReq, _ := p["required"].(bool)
		if !isReq {
			continue
		}
		name, _ := p["name"].(string)
		in, _ := p["in"].(string)
		if name != "" {
			if in != "" {
				req = append(req, in+":"+name)
			} else {
				req = append(req, name)
			}
		}
	}
	sort.Strings(req)
	return req
}

func extractResponseFields(op map[string]interface{}) []string {
	responses, ok := op["responses"].(map[string]interface{})
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	for _, code := range []string{"200", "201"} {
		resp, ok := responses[code].(map[string]interface{})
		if !ok {
			continue
		}
		content, ok := resp["content"].(map[string]interface{})
		if !ok {
			continue
		}
		appJSON, ok := content["application/json"].(map[string]interface{})
		if !ok {
			continue
		}
		schema, ok := appJSON["schema"].(map[string]interface{})
		if !ok {
			continue
		}
		props, ok := schema["properties"].(map[string]interface{})
		if !ok {
			continue
		}
		for k := range props {
			seen[k] = true
		}
	}
	if len(seen) == 0 {
		return nil
	}
	fields := make([]string, 0, len(seen))
	for k := range seen {
		fields = append(fields, k)
	}
	sort.Strings(fields)
	return fields
}

func parseProtoSpec(content, fileLabel string) []SpecEndpoint {
	var eps []SpecEndpoint
	currentService := ""
	for idx, line := range strings.Split(content, "\n") {
		if m := protoServiceRe.FindStringSubmatch(line); m != nil {
			currentService = m[1]
			continue
		}
		if m := protoRPCRe.FindStringSubmatch(line); m != nil && currentService != "" {
			rpcPath := "/" + currentService + "/" + m[1]
			eps = append(eps, SpecEndpoint{
				Format:         FormatProtobuf,
				Method:         "RPC",
				Path:           rpcPath,
				NormalizedPath: rpcPath,
				OperationID:    currentService + "." + m[1],
				File:           fileLabel,
				Line:           idx + 1,
			})
		}
	}
	return eps
}

func parseGraphQLSpec(content, fileLabel string) []SpecEndpoint {
	var eps []SpecEndpoint
	currentRoot := ""
	for idx, line := range strings.Split(content, "\n") {
		trim := strings.TrimSpace(line)
		if m := gqlTypeRe.FindStringSubmatch(trim); m != nil {
			currentRoot = m[1]
			continue
		}
		if currentRoot != "" && strings.HasPrefix(trim, "}") {
			currentRoot = ""
			continue
		}
		if currentRoot != "" && !strings.HasPrefix(trim, "#") {
			if m := gqlFieldRe.FindStringSubmatch(trim); m != nil {
				opPath := "/" + strings.ToLower(currentRoot) + "/" + m[1]
				eps = append(eps, SpecEndpoint{
					Format:         FormatGraphQL,
					Method:         strings.ToUpper(currentRoot),
					Path:           opPath,
					NormalizedPath: opPath,
					OperationID:    currentRoot + "." + m[1],
					File:           fileLabel,
					Line:           idx + 1,
				})
			}
		}
	}
	return eps
}

func deriveFileSystemRoute(relPath string) string {
	base := strings.ToLower(filepath.Base(relPath))
	if base != "route.ts" && base != "route.js" {
		return ""
	}
	dir := filepath.ToSlash(filepath.Dir(relPath))
	idx := strings.Index(dir, "/api/")
	if idx < 0 {
		if strings.HasSuffix(dir, "/api") {
			return "/api"
		}
		return ""
	}
	sub := dir[idx+len("/api"):]
	parts := strings.Split(sub, "/")
	for i, p := range parts {
		if strings.HasPrefix(p, "[") && strings.HasSuffix(p, "]") {
			parts[i] = "{" + strings.Trim(p, "[]") + "}"
		}
	}
	route := strings.Join(parts, "/")
	if !strings.HasPrefix(route, "/") {
		route = "/" + route
	}
	return route
}

func scanCodeFile(absPath, relPath, lang string, report *ContractReport) {
	data, err := os.ReadFile(absPath)
	if err != nil {
		return
	}
	content := string(data)
	lines := strings.Split(content, "\n")

	if lang == "javascript" {
		if fsRoute := deriveFileSystemRoute(relPath); fsRoute != "" {
			for _, m := range fsRouteExportRe.FindAllStringSubmatchIndex(content, -1) {
				method := strings.ToUpper(content[m[2]:m[3]])
				lineNum := 1 + strings.Count(content[:m[0]], "\n")
				report.CodeRoutes = append(report.CodeRoutes, CodeRoute{
					Method: method, Path: fsRoute, NormalizedPath: NormalizeRoutePath(fsRoute),
					Language: lang, File: relPath, Line: lineNum,
				})
			}
		}
	}

	pyPrefix := ""
	if lang == "python" {
		if pm := pyPrefixRe.FindStringSubmatch(content); pm != nil {
			pyPrefix = strings.TrimRight(strings.TrimSpace(pm[1]), "/")
		}
	}

	tsoaBase := ""
	for idx, line := range lines {
		lineNum := idx + 1
		switch lang {
		case "go":
			if strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue // route examples in comments are not routes
			}
			if m := goMuxRouteRe.FindStringSubmatch(line); m != nil {
				methods := []string{strings.ToUpper(strings.TrimSpace(m[1]))}
				if methods[0] == "" {
					// gorilla/mux: r.HandleFunc("/x", h).Methods(http.MethodGet, "POST")
					methods = goMuxMethods(line)
				}
				for _, method := range methods {
					report.CodeRoutes = append(report.CodeRoutes, CodeRoute{
						Method: method, Path: m[2], NormalizedPath: NormalizeRoutePath(m[2]),
						Language: lang, File: relPath, Line: lineNum,
					})
				}
			}
			if m := goRouterRouteRe.FindStringSubmatch(line); m != nil {
				report.CodeRoutes = append(report.CodeRoutes, CodeRoute{
					Method: strings.ToUpper(m[1]), Path: m[2], NormalizedPath: NormalizeRoutePath(m[2]),
					Language: lang, File: relPath, Line: lineNum,
				})
			}
			if m := goMethodFuncRe.FindStringSubmatch(line); m != nil {
				report.CodeRoutes = append(report.CodeRoutes, CodeRoute{
					Method: strings.ToUpper(m[1]), Path: m[2], NormalizedPath: NormalizeRoutePath(m[2]),
					Language: lang, File: relPath, Line: lineNum,
				})
			}
			if m := goHTTPReqRe.FindStringSubmatch(line); m != nil {
				method := strings.ToUpper(strings.TrimSpace(m[1]))
				if method == "" {
					method = strings.ToUpper(strings.TrimSpace(m[2]))
				}
				report.ClientCalls = append(report.ClientCalls, ClientCall{
					Method: method, Path: m[3], NormalizedPath: NormalizeRoutePath(m[3]),
					Language: lang, File: relPath, Line: lineNum,
				})
			}
		case "javascript":
			if m := tsoaClassRouteRe.FindStringSubmatch(line); m != nil {
				tsoaBase = "/" + strings.Trim(strings.TrimSpace(m[1]), "/")
			}
			if tsoaBase != "" {
				if m := tsoaMethodRouteRe.FindStringSubmatch(line); m != nil {
					sub := strings.Trim(strings.TrimSpace(m[2]), "/")
					full := tsoaBase
					if sub != "" {
						full = tsoaBase + "/" + sub
					}
					report.CodeRoutes = append(report.CodeRoutes, CodeRoute{
						Method: strings.ToUpper(m[1]), Path: full, NormalizedPath: NormalizeRoutePath(full),
						Language: lang, File: relPath, Line: lineNum,
					})
				}
			}
			if m := jsRouteRe.FindStringSubmatch(line); m != nil {
				report.CodeRoutes = append(report.CodeRoutes, CodeRoute{
					Method: strings.ToUpper(m[1]), Path: m[2], NormalizedPath: NormalizeRoutePath(m[2]),
					Language: lang, File: relPath, Line: lineNum,
				})
			}
			if m := jsFetchCallRe.FindStringSubmatch(line); m != nil {
				report.ClientCalls = append(report.ClientCalls, ClientCall{
					Method: "ANY", Path: m[1], NormalizedPath: NormalizeRoutePath(m[1]),
					Language: lang, File: relPath, Line: lineNum,
				})
			}
		case "python":
			if m := pyRouteRe.FindStringSubmatch(line); m != nil {
				full := m[2]
				if pyPrefix != "" && !strings.HasPrefix(full, pyPrefix) {
					full = pyPrefix + full
				}
				report.CodeRoutes = append(report.CodeRoutes, CodeRoute{
					Method: strings.ToUpper(m[1]), Path: full, NormalizedPath: NormalizeRoutePath(full),
					Language: lang, File: relPath, Line: lineNum,
				})
			}
			if m := pyReqCallRe.FindStringSubmatch(line); m != nil {
				report.ClientCalls = append(report.ClientCalls, ClientCall{
					Method: strings.ToUpper(m[1]), Path: m[2], NormalizedPath: NormalizeRoutePath(m[2]),
					Language: lang, File: relPath, Line: lineNum,
				})
			}
		}
	}
}

func reconcileContracts(report *ContractReport) {
	openAPIEndpoints := make([]SpecEndpoint, 0)
	specPathSet := map[string]bool{}
	specMethodPathSet := map[string]bool{}
	for _, ep := range report.SpecEndpoints {
		if ep.Format == FormatOpenAPI {
			openAPIEndpoints = append(openAPIEndpoints, ep)
			specPathSet[ep.NormalizedPath] = true
			specMethodPathSet[ep.Method+" "+ep.NormalizedPath] = true
		}
	}

	codePathSet := map[string]bool{}
	codeMethodPathSet := map[string]bool{}
	for _, cr := range report.CodeRoutes {
		codePathSet[cr.NormalizedPath] = true
		codeMethodPathSet[cr.Method+" "+cr.NormalizedPath] = true
		if cr.Method == "ANY" {
			for m := range httpMethods {
				codeMethodPathSet[m+" "+cr.NormalizedPath] = true
			}
		}
	}

	// 1. Contractual Holes: Deduplicate OpenAPI endpoints and apply epistemic coverage guard
	// when a repo uses a code-generated or framework router with low static route match ratio.
	if len(report.CodeRoutes) > 0 && len(openAPIEndpoints) > 0 {
		deduped := make([]SpecEndpoint, 0, len(openAPIEndpoints))
		seenSpec := map[string]bool{}
		matchedCount := 0
		for _, ep := range openAPIEndpoints {
			k := ep.Method + " " + ep.NormalizedPath
			if seenSpec[k] {
				continue
			}
			seenSpec[k] = true
			deduped = append(deduped, ep)
			if codeMethodPathSet[k] || codePathSet[ep.NormalizedPath] {
				matchedCount++
			}
		}
		if len(deduped) > 20 && float64(matchedCount)/float64(len(deduped)) < 0.15 {
			report.CoverageNote = fmt.Sprintf(
				"Static route extraction matched %d/%d unique OpenAPI endpoints; remaining routes appear framework- or codegen-routed and were not flagged as contractual holes.",
				matchedCount, len(deduped),
			)
		} else {
			for _, ep := range deduped {
				if !codeMethodPathSet[ep.Method+" "+ep.NormalizedPath] && !codePathSet[ep.NormalizedPath] {
					report.Mismatches = append(report.Mismatches, ContractMismatch{
						Kind:        MismatchContractualHole,
						Severity:    "HIGH",
						Method:      ep.Method,
						Path:        ep.Path,
						File:        ep.File,
						Line:        ep.Line,
						Summary:     fmt.Sprintf("Spec declares %s %s, but no matching handler route was found in code", ep.Method, ep.Path),
						Remediation: "Implement the handler route or remove the stale endpoint from the OpenAPI specification.",
					})
				}
			}
		}
	}

	// 2. Undocumented Endpoints: Code route under /api/ missing from OpenAPI spec
	if len(openAPIEndpoints) > 0 {
		seenUndoc := map[string]bool{}
		for _, cr := range report.CodeRoutes {
			if !strings.HasPrefix(cr.NormalizedPath, "/api/") {
				continue
			}
			key := cr.Method + " " + cr.NormalizedPath
			if seenUndoc[key] {
				continue
			}
			if !specMethodPathSet[key] && !specPathSet[cr.NormalizedPath] {
				seenUndoc[key] = true
				report.Mismatches = append(report.Mismatches, ContractMismatch{
					Kind:        MismatchUndocumentedEndpoint,
					Severity:    "MEDIUM",
					Method:      cr.Method,
					Path:        cr.Path,
					File:        cr.File,
					Line:        cr.Line,
					Summary:     fmt.Sprintf("Implemented route %s %s is not documented in any OpenAPI specification", cr.Method, cr.Path),
					Remediation: "Document this endpoint in openapi.yaml so consumers and contract diffs track it.",
				})
			}
		}
	}

	// 3. Ghost Dependencies: Client call to internal /api/ path missing in BOTH code routes and specs
	if len(report.CodeRoutes) > 0 || len(openAPIEndpoints) > 0 {
		seenGhost := map[string]bool{}
		for _, cc := range report.ClientCalls {
			key := cc.File + ":" + cc.NormalizedPath
			if seenGhost[key] {
				continue
			}
			matched := codePathSet[cc.NormalizedPath] || specPathSet[cc.NormalizedPath]
			if !matched && strings.HasSuffix(cc.Path, "/") {
				withParam := cc.NormalizedPath + "/{param}"
				matched = codePathSet[withParam] || specPathSet[withParam]
			}
			if !matched {
				seenGhost[key] = true
				report.Mismatches = append(report.Mismatches, ContractMismatch{
					Kind:        MismatchGhostDependency,
					Severity:    "HIGH",
					Method:      cc.Method,
					Path:        cc.Path,
					File:        cc.File,
					Line:        cc.Line,
					Summary:     fmt.Sprintf("Client calls %s, which matches neither a registered server route nor an OpenAPI endpoint", cc.Path),
					Remediation: "Verify the endpoint URL, add the missing server handler, or remove the dead client call.",
				})
			}
		}
	}

	// Populate summary counts
	s := ContractSummary{
		SpecFiles:       len(report.SpecsFound),
		SpecParseErrors: len(report.SpecErrors),
		SpecEndpoints:   len(report.SpecEndpoints),
		CodeRoutes:      len(report.CodeRoutes),
		ClientCalls:     len(report.ClientCalls),
	}
	for _, m := range report.Mismatches {
		switch m.Kind {
		case MismatchContractualHole:
			s.ContractualHoles++
		case MismatchUndocumentedEndpoint:
			s.UndocumentedEndpoints++
		case MismatchGhostDependency:
			s.GhostDependencies++
		}
	}
	s.TotalMismatches = len(report.Mismatches)
	report.Summary = s
}

// DiffOpenAPIFiles compares two OpenAPI spec files on disk for breaking changes.
func DiffOpenAPIFiles(basePath, headPath string) (*ContractDiffReport, error) {
	baseBytes, err := os.ReadFile(basePath)
	if err != nil {
		return nil, fmt.Errorf("read base spec %s: %w", basePath, err)
	}
	headBytes, err := os.ReadFile(headPath)
	if err != nil {
		return nil, fmt.Errorf("read head spec %s: %w", headPath, err)
	}
	return DiffOpenAPIBytes(baseBytes, headBytes, basePath, headPath)
}

// DiffOpenAPIBytes compares two OpenAPI specifications and classifies breaking vs. additive changes.
func DiffOpenAPIBytes(baseBytes, headBytes []byte, baseLabel, headLabel string) (*ContractDiffReport, error) {
	baseEps, err := ParseOpenAPISpec(baseBytes, baseLabel)
	if err != nil {
		return nil, fmt.Errorf("parse base spec: %w", err)
	}
	headEps, err := ParseOpenAPISpec(headBytes, headLabel)
	if err != nil {
		return nil, fmt.Errorf("parse head spec: %w", err)
	}

	baseMap := map[string]SpecEndpoint{}
	for _, ep := range baseEps {
		baseMap[ep.Method+" "+ep.NormalizedPath] = ep
	}
	headMap := map[string]SpecEndpoint{}
	for _, ep := range headEps {
		headMap[ep.Method+" "+ep.NormalizedPath] = ep
	}

	diff := &ContractDiffReport{
		BaseSpec: baseLabel,
		HeadSpec: headLabel,
		Changes:  []ContractDiffChange{},
	}

	for key, bEp := range baseMap {
		hEp, ok := headMap[key]
		if !ok {
			diff.Changes = append(diff.Changes, ContractDiffChange{
				Kind:     ChangeEndpointRemoved,
				Breaking: true,
				Severity: "CRITICAL",
				Method:   bEp.Method,
				Path:     bEp.Path,
				Detail:   fmt.Sprintf("Endpoint %s %s was removed from the contract", bEp.Method, bEp.Path),
			})
			continue
		}
		// Check newly added required parameters
		baseReq := map[string]bool{}
		for _, p := range bEp.RequiredParams {
			baseReq[p] = true
		}
		for _, p := range hEp.RequiredParams {
			if !baseReq[p] {
				diff.Changes = append(diff.Changes, ContractDiffChange{
					Kind:     ChangeRequiredParamAdded,
					Breaking: true,
					Severity: "CRITICAL",
					Method:   hEp.Method,
					Path:     hEp.Path,
					Detail:   fmt.Sprintf("New required parameter %q added to %s %s", p, hEp.Method, hEp.Path),
				})
			}
		}
		// Check removed response fields
		headFields := map[string]bool{}
		for _, f := range hEp.ResponseFields {
			headFields[f] = true
		}
		for _, f := range bEp.ResponseFields {
			if !headFields[f] {
				diff.Changes = append(diff.Changes, ContractDiffChange{
					Kind:     ChangeResponseFieldRemoved,
					Breaking: true,
					Severity: "HIGH",
					Method:   bEp.Method,
					Path:     bEp.Path,
					Detail:   fmt.Sprintf("Response field %q removed from %s %s", f, bEp.Method, bEp.Path),
				})
			}
		}
	}

	for key, hEp := range headMap {
		if _, ok := baseMap[key]; !ok {
			diff.Changes = append(diff.Changes, ContractDiffChange{
				Kind:     ChangeEndpointAdded,
				Breaking: false,
				Severity: "INFO",
				Method:   hEp.Method,
				Path:     hEp.Path,
				Detail:   fmt.Sprintf("New endpoint %s %s added", hEp.Method, hEp.Path),
			})
		}
	}

	sort.Slice(diff.Changes, func(i, j int) bool {
		if diff.Changes[i].Breaking != diff.Changes[j].Breaking {
			return diff.Changes[i].Breaking
		}
		if diff.Changes[i].Path != diff.Changes[j].Path {
			return diff.Changes[i].Path < diff.Changes[j].Path
		}
		return diff.Changes[i].Kind < diff.Changes[j].Kind
	})

	for _, c := range diff.Changes {
		if c.Breaking {
			diff.BreakingCount++
		} else {
			diff.AdditiveCount++
		}
	}
	return diff, nil
}

// FormatReportMarkdown renders a concise Markdown summary of a P5 ContractReport.
func FormatReportMarkdown(r *ContractReport) string {
	var b strings.Builder
	b.WriteString("## Garuda P5 Contract Intelligence Report\n\n")
	fmt.Fprintf(&b, "- **Specs found:** %d (%d endpoints)\n", r.Summary.SpecFiles, r.Summary.SpecEndpoints)
	for _, e := range r.SpecErrors {
		fmt.Fprintf(&b, "- **Spec not readable:** `%s`: %s (its endpoints are not checked)\n", e.File, e.Error)
	}
	fmt.Fprintf(&b, "- **Code routes:** %d | **Internal client calls:** %d\n", r.Summary.CodeRoutes, r.Summary.ClientCalls)
	fmt.Fprintf(&b, "- **Mismatches:** %d total (%d contractual holes, %d undocumented endpoints, %d ghost dependencies)\n\n",
		r.Summary.TotalMismatches, r.Summary.ContractualHoles, r.Summary.UndocumentedEndpoints, r.Summary.GhostDependencies)
	if len(r.Mismatches) == 0 {
		b.WriteString("No contract mismatches detected.\n")
		return b.String()
	}
	b.WriteString("| Severity | Kind | Endpoint | Evidence | Summary |\n|---|---|---|---|---|\n")
	for i, m := range r.Mismatches {
		if i == 30 {
			fmt.Fprintf(&b, "\n_Showing 30 of %d mismatches._\n", len(r.Mismatches))
			break
		}
		loc := m.File
		if m.Line > 0 {
			loc = fmt.Sprintf("%s:%d", m.File, m.Line)
		}
		fmt.Fprintf(&b, "| %s | `%s` | `%s %s` | `%s` | %s |\n", m.Severity, m.Kind, m.Method, m.Path, loc, m.Summary)
	}
	return b.String()
}

// FormatDiffMarkdown renders a concise Markdown summary of a P5 ContractDiffReport.
func FormatDiffMarkdown(r *ContractDiffReport) string {
	var b strings.Builder
	b.WriteString("## Garuda P5 Contract Diff Report\n\n")
	fmt.Fprintf(&b, "- **Base:** `%s` → **Head:** `%s`\n", r.BaseSpec, r.HeadSpec)
	fmt.Fprintf(&b, "- **Breaking changes:** %d | **Additive changes:** %d\n\n", r.BreakingCount, r.AdditiveCount)
	if len(r.Changes) == 0 {
		b.WriteString("No contract changes detected.\n")
		return b.String()
	}
	for _, c := range r.Changes {
		tag := "INFO"
		if c.Breaking {
			tag = "BREAKING/" + c.Severity
		}
		fmt.Fprintf(&b, "- **[%s]** `%s` (`%s %s`): %s\n", tag, c.Kind, c.Method, c.Path, c.Detail)
	}
	return b.String()
}

// looksLikeOpenAPI reports whether a file declares itself an OpenAPI or
// Swagger document near its top, so only real specs that fail to parse are
// reported (not every YAML file whose name mentions openapi).
func looksLikeOpenAPI(data []byte) bool {
	head := data
	if len(head) > 2048 {
		head = head[:2048]
	}
	h := strings.ToLower(string(head))
	return strings.Contains(h, "openapi:") || strings.Contains(h, "swagger:") ||
		strings.Contains(h, "\"openapi\"") || strings.Contains(h, "\"swagger\"")
}

var goMethodsCallRe = regexp.MustCompile(`\.Methods\(([^)]*)\)`)

// goMuxMethods reads gorilla/mux .Methods(...) on a route line; ANY when absent.
func goMuxMethods(line string) []string {
	mm := goMethodsCallRe.FindStringSubmatch(line)
	if mm == nil {
		return []string{"ANY"}
	}
	var out []string
	for _, part := range strings.Split(mm[1], ",") {
		p := strings.Trim(strings.TrimSpace(part), `"`)
		p = strings.ToUpper(strings.TrimPrefix(p, "http.Method"))
		if httpMethods[p] {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return []string{"ANY"}
	}
	return out
}
