// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package contract

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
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
	RepoPath      string             `json:"repo_path"`
	SpecsFound    []string           `json:"specs_found"`
	SpecEndpoints []SpecEndpoint     `json:"spec_endpoints"`
	CodeRoutes    []CodeRoute        `json:"code_routes"`
	ClientCalls   []ClientCall       `json:"client_calls"`
	Mismatches    []ContractMismatch `json:"mismatches"`
	Summary       ContractSummary    `json:"summary"`
}

// ContractSummary aggregates counts for quick CLI/MCP/CI consumption.
type ContractSummary struct {
	SpecFiles             int `json:"spec_files"`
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
	// Python FastAPI/Flask patterns: @app.get("/api/..."), @router.post("/api/...")
	pyRouteRe = regexp.MustCompile(`(?i)@(?:app|router|bp)\.(get|post|put|delete|patch)\(\s*["'](/[^"'\s]+)["']`)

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
		case isOpenAPIFile(lower):
			data, rErr := os.ReadFile(path)
			if rErr != nil {
				return nil
			}
			eps, pErr := ParseOpenAPISpec(data, rel)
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

func isOpenAPIFile(lowerName string) bool {
	if !(strings.HasSuffix(lowerName, ".yaml") || strings.HasSuffix(lowerName, ".yml") || strings.HasSuffix(lowerName, ".json")) {
		return false
	}
	return strings.Contains(lowerName, "openapi") || strings.Contains(lowerName, "swagger")
}

type openAPIDoc struct {
	OpenAPI  string `yaml:"openapi" json:"openapi"`
	Swagger  string `yaml:"swagger" json:"swagger"`
	BasePath string `yaml:"basePath" json:"basePath"`
	Servers  []struct {
		URL string `yaml:"url" json:"url"`
	} `yaml:"servers" json:"servers"`
	Paths map[string]map[string]any `yaml:"paths" json:"paths"`
}

func extractServerBasePath(doc openAPIDoc) string {
	if bp := strings.TrimSpace(doc.BasePath); bp != "" && bp != "/" {
		return strings.TrimRight(bp, "/")
	}
	for _, srv := range doc.Servers {
		u, err := url.Parse(strings.TrimSpace(srv.URL))
		if err != nil {
			continue
		}
		p := strings.TrimRight(strings.TrimSpace(u.Path), "/")
		if p != "" && p != "/" && !strings.Contains(p, "{") {
			return p
		}
	}
	return ""
}

// ParseOpenAPISpec extracts HTTP endpoints, required parameters, and top-level response fields.
func ParseOpenAPISpec(data []byte, fileLabel string) ([]SpecEndpoint, error) {
	var doc openAPIDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		if yErr := yaml.Unmarshal(data, &doc); yErr != nil {
			return nil, yErr
		}
	}
	if strings.TrimSpace(doc.OpenAPI) == "" && strings.TrimSpace(doc.Swagger) == "" {
		return nil, fmt.Errorf("not an openapi/swagger document")
	}
	if len(doc.Paths) == 0 {
		return nil, nil
	}

	basePrefix := extractServerBasePath(doc)
	lineMap := indexPathLines(string(data))
	var endpoints []SpecEndpoint
	for rawPath, pathItem := range doc.Paths {
		fullPath := rawPath
		if basePrefix != "" && !strings.HasPrefix(rawPath, basePrefix+"/") && rawPath != basePrefix {
			fullPath = basePrefix + rawPath
		}
		norm := NormalizeRoutePath(fullPath)
		for methodKey, opAny := range pathItem {
			method := strings.ToUpper(strings.TrimSpace(methodKey))
			if !httpMethods[method] {
				continue
			}
			op, _ := opAny.(map[string]interface{})
			ep := SpecEndpoint{
				Format:         FormatOpenAPI,
				Method:         method,
				Path:           fullPath,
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

func scanCodeFile(absPath, relPath, lang string, report *ContractReport) {
	data, err := os.ReadFile(absPath)
	if err != nil {
		return
	}
	lines := strings.Split(string(data), "\n")
	for idx, line := range lines {
		lineNum := idx + 1
		switch lang {
		case "go":
			if m := goMuxRouteRe.FindStringSubmatch(line); m != nil {
				method := strings.ToUpper(strings.TrimSpace(m[1]))
				if method == "" {
					method = "ANY"
				}
				report.CodeRoutes = append(report.CodeRoutes, CodeRoute{
					Method: method, Path: m[2], NormalizedPath: NormalizeRoutePath(m[2]),
					Language: lang, File: relPath, Line: lineNum,
				})
			}
			if m := goRouterRouteRe.FindStringSubmatch(line); m != nil {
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
				report.CodeRoutes = append(report.CodeRoutes, CodeRoute{
					Method: strings.ToUpper(m[1]), Path: m[2], NormalizedPath: NormalizeRoutePath(m[2]),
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

	// 1. Contractual Holes: OpenAPI endpoint missing in code routes (when code routes exist)
	if len(report.CodeRoutes) > 0 {
		for _, ep := range openAPIEndpoints {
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
		SpecFiles:     len(report.SpecsFound),
		SpecEndpoints: len(report.SpecEndpoints),
		CodeRoutes:    len(report.CodeRoutes),
		ClientCalls:   len(report.ClientCalls),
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
