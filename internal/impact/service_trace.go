// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package impact

import (
	"math"
	"sort"
	"strings"

	"github.com/myshra777-ai/garuda/internal/store"
)

// ServiceTraceConfig bounds reverse AST traversal from modified symbols up to
// service boundaries and entrypoints.
type ServiceTraceConfig struct {
	MaxDepth                 int     `json:"max_depth"`
	MinConfidence            float64 `json:"min_confidence"`
	IncludeInferred          bool    `json:"include_inferred"`
	MaxEntrypointsPerService int     `json:"max_entrypoints_per_service"`
	MaxSampleEntities        int     `json:"max_sample_entities"`
}

// DefaultServiceTraceConfig uses a deeper hop window (6) than shallow blast radius
// so shared utilities can trace all the way up to HTTP/gRPC/CLI entrypoints.
func DefaultServiceTraceConfig() ServiceTraceConfig {
	return ServiceTraceConfig{
		MaxDepth:                 6,
		MinConfidence:            0.50,
		IncludeInferred:          true,
		MaxEntrypointsPerService: 10,
		MaxSampleEntities:        5,
	}
}

// ImpactedEntrypoint represents an externally reachable entrypoint (HTTP handler,
// gRPC method, CLI command, worker, or services.yaml-declared entrypoint) reached
// by walking incoming AST edges backwards from a modified symbol.
type ImpactedEntrypoint struct {
	EntityID       string        `json:"entity_id"`
	Name           string        `json:"name"`
	Package        string        `json:"package,omitempty"`
	Kind           string        `json:"kind,omitempty"`
	File           string        `json:"file,omitempty"`
	ServiceName    string        `json:"service_name"`
	Reason         string        `json:"reason"` // e.g., "http_route", "service_manifest_entrypoint", "handler_root"
	Depth          int           `json:"depth"`
	Confidence     float64       `json:"confidence"`
	EpistemicClass string        `json:"epistemic_class"` // "OBSERVATION" or "INFERENCE"
	Severity       SeverityLevel `json:"severity"`
	// CallPath is ordered top-down from the Entrypoint down to the touched symbol
	// so human reviewers can read the execution chain naturally:
	// ["CheckoutHandler", "ChargeCard", "RoundAmount"].
	CallPath []string `json:"call_path"`
}

// ServiceImpact aggregates all impacted entities, reached entrypoints, and owners
// for one logical service.
type ServiceImpact struct {
	ServiceName    string               `json:"service_name"`
	DisplayName    string               `json:"display_name,omitempty"`
	Tier           ServiceTier          `json:"tier"`
	Source         string               `json:"source"` // "services.yaml" or "inferred_path"
	Owners         []string             `json:"owners,omitempty"`
	Severity       SeverityLevel        `json:"severity"`
	MinDepth       int                  `json:"min_depth"`
	AffectedCount  int                  `json:"affected_count"`
	Entrypoints    []ImpactedEntrypoint `json:"entrypoints,omitempty"`
	SampleEntities []ImpactedSummary    `json:"sample_entities,omitempty"`
}

// ServiceTraceResult is the full output of reverse AST entrypoint and service-impact tracing.
type ServiceTraceResult struct {
	CatalogLoaded           bool                 `json:"catalog_loaded"`
	CatalogSource           string               `json:"catalog_source,omitempty"`
	TotalAffectedEntities   int                  `json:"total_affected_entities"`
	TotalAffectedServices   int                  `json:"total_affected_services"`
	TotalReachedEntrypoints int                  `json:"total_reached_entrypoints"`
	ImpactedOwners          []string             `json:"impacted_owners,omitempty"`
	Services                []ServiceImpact      `json:"services,omitempty"`
	Entrypoints             []ImpactedEntrypoint `json:"entrypoints,omitempty"`
}

// IsEntrypoint classifies whether an AST entity is a service entrypoint and
// returns a machine-readable reason when true.
func IsEntrypoint(
	meta store.EntityMetadata,
	idx *store.ImpactIndex,
	catalog *ServiceCatalog,
) (bool, string) {
	if catalog != nil && catalog.IsDeclaredEntrypoint(meta.Name) {
		return true, "service_manifest_entrypoint"
	}

	kind := strings.ToUpper(strings.TrimSpace(meta.Kind))
	switch kind {
	case "HTTP_ROUTE", "API_ENDPOINT":
		return true, "http_route"
	case "GRPC_METHOD", "RPC_METHOD":
		return true, "grpc_handler"
	case "CLI_COMMAND":
		return true, "cli_command"
	case "CRON_JOB", "EVENT_HANDLER", "QUEUE_CONSUMER", "WORKER":
		return true, "async_worker"
	}

	shortName := meta.Name
	if dot := strings.LastIndex(shortName, "."); dot >= 0 && dot+1 < len(shortName) {
		shortName = shortName[dot+1:]
	}
	if shortName == "main" {
		return true, "main_entrypoint"
	}

	// Only treat handler-like functions as root entrypoints when nothing in the
	// indexed graph calls them (0 inbound consumers) and they aren't tests.
	if kind == "TEST" || strings.HasPrefix(shortName, "Test") || strings.HasSuffix(meta.FilePath, "_test.go") {
		return false, ""
	}
	hasNoCallers := idx == nil || len(idx.GetConsumers(meta.ID)) == 0
	if !hasNoCallers {
		return false, ""
	}

	lower := strings.ToLower(shortName)
	if strings.HasPrefix(shortName, "Handle") ||
		strings.HasSuffix(shortName, "Handler") ||
		strings.HasSuffix(shortName, "Controller") ||
		strings.HasSuffix(shortName, "Endpoint") ||
		shortName == "ServeHTTP" ||
		shortName == "RunE" {
		return true, "handler_root"
	}
	if strings.HasSuffix(lower, "worker") || strings.HasPrefix(lower, "consume") || strings.HasPrefix(lower, "processjob") {
		return true, "worker_root"
	}
	return false, ""
}

// TraceServiceImpact walks incoming consumer edges backwards from one or more
// modified targetEntityIDs, maps every reached entity to its service (via
// services.yaml with path/package fallback), identifies reached entrypoints and
// their top-down call paths, and aggregates CODEOWNERS + service owners.
func TraceServiceImpact(
	idx *store.ImpactIndex,
	targetEntityIDs []string,
	catalog *ServiceCatalog,
	ownersFn func(relPath string) []string,
	repoRoot string,
	cfg ServiceTraceConfig,
) *ServiceTraceResult {
	if cfg.MaxDepth <= 0 {
		cfg.MaxDepth = 6
	}
	if cfg.MinConfidence <= 0 {
		cfg.MinConfidence = 0.50
	}
	if cfg.MaxEntrypointsPerService <= 0 {
		cfg.MaxEntrypointsPerService = 10
	}
	if cfg.MaxSampleEntities <= 0 {
		cfg.MaxSampleEntities = 5
	}

	res := &ServiceTraceResult{
		CatalogLoaded: catalog.HasServices(),
	}
	if catalog != nil {
		res.CatalogSource = relativeToRepo(catalog.SourcePath, repoRoot)
	}
	if idx == nil || len(targetEntityIDs) == 0 {
		return res
	}

	type reachedNode struct {
		meta           store.EntityMetadata
		depth          int
		cumulativeConf float64
		epistemicClass string
		severity       SeverityLevel
		// reverseChain starts at touched symbol and ends at this node.
		reverseChain []string
	}

	bestReached := make(map[string]reachedNode)

	type queueItem struct {
		entityID       string
		depth          int
		cumulativeConf float64
		hasInference   bool
		reverseChain   []string
	}

	// Run bounded reverse BFS from each touched target entity.
	for _, targetID := range targetEntityIDs {
		targetMeta, ok := idx.GetEntityMeta(targetID)
		if !ok {
			continue
		}

		// Record the touched entity itself at depth 0 if it is an entrypoint or belongs to a service
		// (only consumers count toward TotalAffectedEntities, while touched entrypoints are still tracked if depth==0).
		visited := map[string]int{targetID: 0}
		queue := []queueItem{{
			entityID:       targetID,
			depth:          0,
			cumulativeConf: 1.0,
			hasInference:   false,
			reverseChain:   []string{targetMeta.Name},
		}}

		for len(queue) > 0 {
			curr := queue[0]
			queue = queue[1:]

			if curr.depth >= cfg.MaxDepth {
				continue
			}

			for _, edge := range idx.GetConsumers(curr.entityID) {
				if edge.Confidence < cfg.MinConfidence {
					continue
				}
				if !cfg.IncludeInferred && edge.EpistemicClass == "INFERENCE" {
					continue
				}

				nextDepth := curr.depth + 1
				if prevDepth, seen := visited[edge.ConsumerEntityID]; seen && prevDepth <= nextDepth {
					continue
				}
				visited[edge.ConsumerEntityID] = nextDepth

				consumerMeta, exists := idx.GetEntityMeta(edge.ConsumerEntityID)
				if !exists {
					continue
				}

				cumConf := math.Round((curr.cumulativeConf*edge.Confidence)*100) / 100
				hasInf := curr.hasInference || edge.EpistemicClass == "INFERENCE"
				epClass := "OBSERVATION"
				if hasInf {
					epClass = "INFERENCE"
				}

				chain := make([]string, len(curr.reverseChain), len(curr.reverseChain)+1)
				copy(chain, curr.reverseChain)
				chain = append(chain, consumerMeta.Name)

				sev := classifySeverity(edge, consumerMeta, nextDepth, epClass, cumConf)
				candidate := reachedNode{
					meta:           consumerMeta,
					depth:          nextDepth,
					cumulativeConf: cumConf,
					epistemicClass: epClass,
					severity:       sev,
					reverseChain:   chain,
				}

				if prev, dup := bestReached[consumerMeta.ID]; !dup ||
					SeverityRank(candidate.severity) > SeverityRank(prev.severity) ||
					(SeverityRank(candidate.severity) == SeverityRank(prev.severity) && candidate.depth < prev.depth) ||
					(SeverityRank(candidate.severity) == SeverityRank(prev.severity) && candidate.depth == prev.depth && candidate.cumulativeConf > prev.cumulativeConf) {
					bestReached[consumerMeta.ID] = candidate
				}

				queue = append(queue, queueItem{
					entityID:       edge.ConsumerEntityID,
					depth:          nextDepth,
					cumulativeConf: cumConf,
					hasInference:   hasInf,
					reverseChain:   chain,
				})
			}
		}
	}

	if len(bestReached) == 0 {
		return res
	}

	type serviceAcc struct {
		impact      ServiceImpact
		ownerSet    map[string]struct{}
		allEntities []ImpactedSummary
		entrypoints []ImpactedEntrypoint
	}
	byService := make(map[string]*serviceAcc)
	globalOwners := make(map[string]struct{})
	var allEntrypoints []ImpactedEntrypoint

	for _, node := range bestReached {
		relFile := relativeToRepo(node.meta.FilePath, repoRoot)

		svcName := ""
		displayName := ""
		tier := ServiceTierUnclassified
		source := "inferred_path"
		var svcOwners []string

		if spec := catalog.MatchEntity(node.meta, repoRoot); spec != nil {
			svcName = spec.Name
			displayName = spec.DisplayName
			tier = spec.Tier
			source = "services.yaml"
			svcOwners = spec.AllOwners()
		} else {
			svcName = inferServiceName(node.meta.Package, relFile)
			displayName = svcName
		}

		acc, ok := byService[svcName]
		if !ok {
			acc = &serviceAcc{
				impact: ServiceImpact{
					ServiceName: svcName,
					DisplayName: displayName,
					Tier:        tier,
					Source:      source,
					Severity:    node.severity,
					MinDepth:    node.depth,
				},
				ownerSet: make(map[string]struct{}),
			}
			byService[svcName] = acc
		}

		acc.impact.AffectedCount++
		if SeverityRank(node.severity) > SeverityRank(acc.impact.Severity) {
			acc.impact.Severity = node.severity
		}
		if node.depth < acc.impact.MinDepth {
			acc.impact.MinDepth = node.depth
		}

		for _, o := range svcOwners {
			acc.ownerSet[o] = struct{}{}
			globalOwners[o] = struct{}{}
		}
		if ownersFn != nil && relFile != "" {
			for _, o := range ownersFn(relFile) {
				trimmed := strings.TrimSpace(o)
				if trimmed != "" {
					acc.ownerSet[trimmed] = struct{}{}
					globalOwners[trimmed] = struct{}{}
				}
			}
		}

		acc.allEntities = append(acc.allEntities, ImpactedSummary{
			Name:       node.meta.Name,
			Package:    node.meta.Package,
			Kind:       node.meta.Kind,
			File:       relFile,
			Severity:   node.severity,
			Depth:      node.depth,
			Confidence: node.cumulativeConf,
		})

		if isEP, reason := IsEntrypoint(node.meta, idx, catalog); isEP {
			// Reverse chain so it reads top-down: Entrypoint -> ... -> Touched Symbol.
			topDown := make([]string, len(node.reverseChain))
			for i := range node.reverseChain {
				topDown[i] = node.reverseChain[len(node.reverseChain)-1-i]
			}
			ep := ImpactedEntrypoint{
				EntityID:       node.meta.ID,
				Name:           node.meta.Name,
				Package:        node.meta.Package,
				Kind:           node.meta.Kind,
				File:           relFile,
				ServiceName:    svcName,
				Reason:         reason,
				Depth:          node.depth,
				Confidence:     node.cumulativeConf,
				EpistemicClass: node.epistemicClass,
				Severity:       node.severity,
				CallPath:       topDown,
			}
			acc.entrypoints = append(acc.entrypoints, ep)
			allEntrypoints = append(allEntrypoints, ep)
		}
	}

	sortEntrypoints := func(eps []ImpactedEntrypoint) {
		sort.Slice(eps, func(i, j int) bool {
			if SeverityRank(eps[i].Severity) != SeverityRank(eps[j].Severity) {
				return SeverityRank(eps[i].Severity) > SeverityRank(eps[j].Severity)
			}
			if eps[i].Depth != eps[j].Depth {
				return eps[i].Depth < eps[j].Depth
			}
			if eps[i].ServiceName != eps[j].ServiceName {
				return eps[i].ServiceName < eps[j].ServiceName
			}
			return eps[i].Name < eps[j].Name
		})
	}

	services := make([]ServiceImpact, 0, len(byService))
	for _, acc := range byService {
		for o := range acc.ownerSet {
			acc.impact.Owners = append(acc.impact.Owners, o)
		}
		sort.Strings(acc.impact.Owners)

		sort.Slice(acc.allEntities, func(i, j int) bool {
			if SeverityRank(acc.allEntities[i].Severity) != SeverityRank(acc.allEntities[j].Severity) {
				return SeverityRank(acc.allEntities[i].Severity) > SeverityRank(acc.allEntities[j].Severity)
			}
			if acc.allEntities[i].Depth != acc.allEntities[j].Depth {
				return acc.allEntities[i].Depth < acc.allEntities[j].Depth
			}
			return acc.allEntities[i].Name < acc.allEntities[j].Name
		})
		if len(acc.allEntities) > cfg.MaxSampleEntities {
			acc.impact.SampleEntities = acc.allEntities[:cfg.MaxSampleEntities]
		} else {
			acc.impact.SampleEntities = acc.allEntities
		}

		sortEntrypoints(acc.entrypoints)
		if len(acc.entrypoints) > cfg.MaxEntrypointsPerService {
			acc.impact.Entrypoints = acc.entrypoints[:cfg.MaxEntrypointsPerService]
		} else {
			acc.impact.Entrypoints = acc.entrypoints
		}

		services = append(services, acc.impact)
	}

	sort.Slice(services, func(i, j int) bool {
		if ServiceTierRank(services[i].Tier) != ServiceTierRank(services[j].Tier) {
			return ServiceTierRank(services[i].Tier) > ServiceTierRank(services[j].Tier)
		}
		if SeverityRank(services[i].Severity) != SeverityRank(services[j].Severity) {
			return SeverityRank(services[i].Severity) > SeverityRank(services[j].Severity)
		}
		if services[i].MinDepth != services[j].MinDepth {
			return services[i].MinDepth < services[j].MinDepth
		}
		return services[i].ServiceName < services[j].ServiceName
	})

	sortEntrypoints(allEntrypoints)

	ownersList := make([]string, 0, len(globalOwners))
	for o := range globalOwners {
		ownersList = append(ownersList, o)
	}
	sort.Strings(ownersList)

	res.TotalAffectedEntities = len(bestReached)
	res.TotalAffectedServices = len(services)
	res.TotalReachedEntrypoints = len(allEntrypoints)
	res.ImpactedOwners = ownersList
	res.Services = services
	res.Entrypoints = allEntrypoints
	return res
}
