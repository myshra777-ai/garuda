// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package impact

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/myshra777-ai/garuda/internal/store"
	"gopkg.in/yaml.v3"
)

// ServiceTier classifies the operational criticality of a service declared in services.yaml.
type ServiceTier string

const (
	ServiceTierCritical     ServiceTier = "critical"
	ServiceTierHigh         ServiceTier = "high"
	ServiceTierMedium       ServiceTier = "medium"
	ServiceTierLow          ServiceTier = "low"
	ServiceTierUnclassified ServiceTier = "unclassified"
)

// ServiceTierRank orders service tiers from unclassified (0) to critical (4).
func ServiceTierRank(t ServiceTier) int {
	switch normalizeServiceTier(string(t)) {
	case ServiceTierCritical:
		return 4
	case ServiceTierHigh:
		return 3
	case ServiceTierMedium:
		return 2
	case ServiceTierLow:
		return 1
	default:
		return 0
	}
}

func normalizeServiceTier(raw string) ServiceTier {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "critical", "tier0", "tier-0", "p0", "high_severe", "severe":
		return ServiceTierCritical
	case "high", "tier1", "tier-1", "p1":
		return ServiceTierHigh
	case "medium", "tier2", "tier-2", "p2":
		return ServiceTierMedium
	case "low", "tier3", "tier-3", "p3":
		return ServiceTierLow
	default:
		return ServiceTierUnclassified
	}
}

// ServiceSpec declares one logical service boundary in services.yaml.
type ServiceSpec struct {
	Name        string      `yaml:"name" json:"name"`
	DisplayName string      `yaml:"display_name,omitempty" json:"display_name,omitempty"`
	Tier        ServiceTier `yaml:"tier,omitempty" json:"tier,omitempty"`
	Owner       string      `yaml:"owner,omitempty" json:"owner,omitempty"`
	Owners      []string    `yaml:"owners,omitempty" json:"owners,omitempty"`
	Paths       []string    `yaml:"paths,omitempty" json:"paths,omitempty"`
	Packages    []string    `yaml:"packages,omitempty" json:"packages,omitempty"`
	Entrypoints []string    `yaml:"entrypoints,omitempty" json:"entrypoints,omitempty"`
	Repo        string      `yaml:"repo,omitempty" json:"repo,omitempty"`
	SLA         string      `yaml:"sla,omitempty" json:"sla,omitempty"`
}

// AllOwners returns the deduplicated, sorted list of owners for this service.
func (s ServiceSpec) AllOwners() []string {
	seen := make(map[string]struct{}, len(s.Owners)+1)
	var out []string
	add := func(raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return
		}
		if _, ok := seen[trimmed]; !ok {
			seen[trimmed] = struct{}{}
			out = append(out, trimmed)
		}
	}
	add(s.Owner)
	for _, o := range s.Owners {
		add(o)
	}
	sort.Strings(out)
	return out
}

// ServiceCatalog holds the parsed services.yaml manifest for a repository or workspace.
type ServiceCatalog struct {
	Version    string        `yaml:"version,omitempty" json:"version,omitempty"`
	SourcePath string        `yaml:"-" json:"source_path,omitempty"`
	Services   []ServiceSpec `yaml:"services" json:"services"`
}

// DefaultServiceCatalogPaths are searched in order when --services is not explicitly set.
var DefaultServiceCatalogPaths = []string{
	filepath.Join(".garuda", "services.yaml"),
	filepath.Join(".garuda", "services.yml"),
	"services.yaml",
	"services.yml",
}

// LoadServiceCatalog loads a services.yaml manifest. If explicitPath is non-empty,
// it must exist and parse cleanly. Otherwise, LoadServiceCatalog checks
// DefaultServiceCatalogPaths under repoRoot and returns an empty catalog (nil error)
// when no file is present.
func LoadServiceCatalog(repoRoot, explicitPath string) (*ServiceCatalog, error) {
	if p := strings.TrimSpace(explicitPath); p != "" {
		if !filepath.IsAbs(p) && strings.TrimSpace(repoRoot) != "" {
			p = filepath.Join(repoRoot, p)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("read services catalog %s: %w", p, err)
		}
		return ParseServiceCatalog(data, p)
	}

	if strings.TrimSpace(repoRoot) == "" {
		return &ServiceCatalog{}, nil
	}

	for _, rel := range DefaultServiceCatalogPaths {
		candidate := filepath.Join(repoRoot, rel)
		data, err := os.ReadFile(candidate)
		if err != nil {
			continue
		}
		return ParseServiceCatalog(data, candidate)
	}

	return &ServiceCatalog{}, nil
}

// ParseServiceCatalog parses and validates a services.yaml payload.
func ParseServiceCatalog(data []byte, sourcePath string) (*ServiceCatalog, error) {
	var cat ServiceCatalog
	if err := yaml.Unmarshal(data, &cat); err != nil {
		return nil, fmt.Errorf("parse services catalog %s: %w", sourcePath, err)
	}
	cat.SourcePath = sourcePath
	if strings.TrimSpace(cat.Version) == "" {
		cat.Version = "1"
	}

	seenNames := make(map[string]bool, len(cat.Services))
	for i := range cat.Services {
		svc := &cat.Services[i]
		svc.Name = strings.TrimSpace(svc.Name)
		if svc.Name == "" {
			return nil, fmt.Errorf("services catalog %s: services[%d] missing required field 'name'", sourcePath, i)
		}
		if seenNames[svc.Name] {
			return nil, fmt.Errorf("services catalog %s: duplicate service name %q", sourcePath, svc.Name)
		}
		seenNames[svc.Name] = true
		if strings.TrimSpace(svc.DisplayName) == "" {
			svc.DisplayName = svc.Name
		}
		svc.Tier = normalizeServiceTier(string(svc.Tier))
		for j := range svc.Paths {
			svc.Paths[j] = strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(svc.Paths[j])), "./")
		}
		for j := range svc.Packages {
			svc.Packages[j] = strings.TrimSpace(svc.Packages[j])
		}
		for j := range svc.Entrypoints {
			svc.Entrypoints[j] = strings.TrimSpace(svc.Entrypoints[j])
		}
	}

	return &cat, nil
}

// HasServices reports whether at least one service is declared in the catalog.
func (c *ServiceCatalog) HasServices() bool {
	return c != nil && len(c.Services) > 0
}

// MatchEntity finds the first matching ServiceSpec for an indexed entity.
// Precedence: explicit entrypoint name > file path glob/prefix > package match.
func (c *ServiceCatalog) MatchEntity(meta store.EntityMetadata, repoRoot string) *ServiceSpec {
	if !c.HasServices() {
		return nil
	}
	relFile := relativeToRepo(meta.FilePath, repoRoot)

	// 1. Explicit entrypoint symbol match
	for i := range c.Services {
		svc := &c.Services[i]
		if svc.matchesEntrypoint(meta.Name) {
			return svc
		}
	}

	// 2. Repository-relative file path match
	if relFile != "" {
		for i := range c.Services {
			svc := &c.Services[i]
			for _, pat := range svc.Paths {
				if matchServicePath(pat, relFile) {
					return svc
				}
			}
		}
	}

	// 3. Package suffix / exact match
	pkg := strings.TrimSpace(meta.Package)
	if pkg != "" {
		for i := range c.Services {
			svc := &c.Services[i]
			for _, p := range svc.Packages {
				if matchServicePackage(p, pkg) {
					return svc
				}
			}
		}
	}

	return nil
}

// IsDeclaredEntrypoint reports whether entityName is explicitly listed under
// any service's entrypoints in services.yaml.
func (c *ServiceCatalog) IsDeclaredEntrypoint(entityName string) bool {
	if !c.HasServices() || strings.TrimSpace(entityName) == "" {
		return false
	}
	for i := range c.Services {
		if c.Services[i].matchesEntrypoint(entityName) {
			return true
		}
	}
	return false
}

func (s *ServiceSpec) matchesEntrypoint(entityName string) bool {
	name := strings.TrimSpace(entityName)
	if name == "" {
		return false
	}
	short := name
	if dot := strings.LastIndex(short, "."); dot >= 0 && dot+1 < len(short) {
		short = short[dot+1:]
	}
	for _, ep := range s.Entrypoints {
		if ep == "" {
			continue
		}
		if ep == name || ep == short || strings.HasSuffix(name, "."+ep) {
			return true
		}
		if ok, _ := path.Match(ep, name); ok {
			return true
		}
		if ok, _ := path.Match(ep, short); ok {
			return true
		}
	}
	return false
}

// matchServicePath matches a forward-slash repository-relative path against a
// services.yaml path pattern supporting exact files, directory prefixes ("cmd/api/"),
// single-level wildcards ("internal/api/*"), and recursive globs ("internal/checkout/**").
func matchServicePath(pattern, relPath string) bool {
	p := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(pattern), "./"), "/")
	rel := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(relPath), "./"), "/")
	if p == "" || rel == "" {
		return false
	}
	if p == "*" || p == "**" {
		return true
	}
	if strings.HasSuffix(p, "/**") {
		prefix := strings.TrimSuffix(p, "/**")
		return rel == prefix || strings.HasPrefix(rel, prefix+"/")
	}
	if strings.HasSuffix(p, "/") {
		dir := strings.TrimSuffix(p, "/")
		return rel == dir || strings.HasPrefix(rel, dir+"/")
	}
	if strings.HasSuffix(p, "/*") {
		prefix := strings.TrimSuffix(p, "/*")
		if strings.HasPrefix(rel, prefix+"/") {
			rest := strings.TrimPrefix(rel, prefix+"/")
			return !strings.Contains(rest, "/")
		}
		return false
	}
	if strings.Contains(p, "**") {
		parts := strings.SplitN(p, "**", 2)
		pre := strings.TrimSuffix(parts[0], "/")
		suf := strings.TrimPrefix(parts[1], "/")
		if pre != "" && rel != pre && !strings.HasPrefix(rel, pre+"/") {
			return false
		}
		if suf == "" {
			return true
		}
		if ok, _ := path.Match(suf, path.Base(rel)); ok {
			return true
		}
		return strings.HasSuffix(rel, "/"+suf) || rel == suf
	}
	if ok, _ := path.Match(p, rel); ok {
		return true
	}
	return rel == p || strings.HasPrefix(rel, p+"/")
}

func matchServicePackage(pattern, pkg string) bool {
	p := strings.TrimSuffix(strings.TrimSpace(pattern), "/**")
	p = strings.TrimSuffix(p, "/")
	if p == "" || pkg == "" {
		return false
	}
	if pkg == p || strings.HasPrefix(pkg, p+"/") || strings.HasSuffix(pkg, "/"+p) || strings.Contains(pkg, "/"+p+"/") {
		return true
	}
	ok, _ := path.Match(p, pkg)
	return ok
}

// inferServiceName derives a deterministic fallback service/subsystem label from
// package or repository-relative file path when services.yaml does not match.
func inferServiceName(pkg, relFile string) string {
	raw := strings.TrimSpace(pkg)
	if raw != "" {
		parts := strings.Split(raw, "/")
		if len(parts) >= 4 && strings.Contains(parts[0], ".") {
			parts = parts[3:]
		}
		if len(parts) >= 2 {
			return parts[0] + "/" + parts[1]
		}
		return parts[0]
	}
	clean := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(relFile)), "./")
	clean = strings.TrimPrefix(clean, "/")
	if clean == "" {
		return "unknown"
	}
	parts := strings.Split(clean, "/")
	if len(parts) >= 3 {
		return parts[0] + "/" + parts[1]
	}
	if len(parts) == 2 {
		return parts[0]
	}
	return "root"
}
