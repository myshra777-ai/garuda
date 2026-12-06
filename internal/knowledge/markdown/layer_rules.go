// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package markdown

import (
	"regexp"
	"strings"

	"github.com/myshra777-ai/garuda/internal/knowledge"
)

var (
	layerTokenRe = regexp.MustCompile("`([A-Za-z_][A-Za-z0-9_./-]*)`")
	layerVerbRe  = regexp.MustCompile(`(?i)\b(imports?|depends?\s+on|calls?|invokes?|accesses?|references?)\b`)
	neverFromRe  = regexp.MustCompile(`(?i)^(?:[a-z]+:\s*)?(?:do not|don't|never|avoid|must not)\s+(import(?:ing)?|call(?:ing)?|depend(?:ing)?\s+on)\s+` + "`([A-Za-z_][A-Za-z0-9_./-]*)`" + `\s+(?:from|in|inside|within)\s+` + "`([A-Za-z_][A-Za-z0-9_./-]*)`")
)

func isLayerPathToken(raw string) bool {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "./")
	s = strings.TrimSuffix(s, "/")
	if s == "" || len(s) < 2 || strings.Contains(s, "://") || strings.Contains(s, "..") {
		return false
	}
	if dot := strings.LastIndex(s, "."); dot >= 0 {
		ext := strings.ToLower(s[dot+1:])
		if fileExtensions[ext] {
			return false
		}
	}
	return true
}

func normalizeExtractedLayer(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "./")
	s = strings.TrimSuffix(s, "/")
	return s
}

func verbToLayerPredicate(v string) knowledge.Predicate {
	low := strings.ToLower(strings.TrimSpace(v))
	switch {
	case strings.HasPrefix(low, "import"):
		return knowledge.PredicateImports
	case strings.HasPrefix(low, "depend"):
		return knowledge.PredicateDependsOn
	default:
		return knowledge.PredicateCalls
	}
}

// extractLayeringRule extracts scoped package/directory layering rules that
// use slash-separated paths or "Never import X from Y" phrasing:
//   - "`internal/store` must not import `internal/api`."
//   - "`controllers/` should not depend on `repository/`."
//   - "Never import `internal/api` from `internal/store`."
func extractLayeringRule(sentence string) (string, knowledge.Modality, knowledge.Predicate, string, bool) {
	// Pattern B: "Never import `target` from `source`"
	if m := neverFromRe.FindStringSubmatch(strings.TrimSpace(sentence)); len(m) == 4 {
		target, source := m[2], m[3]
		if isLayerPathToken(source) && isLayerPathToken(target) && source != target {
			return normalizeExtractedLayer(source), knowledge.ModalityMustNot, verbToLayerPredicate(m[1]), normalizeExtractedLayer(target), true
		}
	}

	// Pattern A: "`layerA` <modal> <import|depend on|call> `layerB`" where at
	// least one token is a path (contains '/') so we don't duplicate plain
	// symbol rules already handled by codeIdentifiers().
	locs := layerTokenRe.FindAllStringSubmatchIndex(sentence, -1)
	if len(locs) < 2 {
		return "", "", "", "", false
	}
	aRaw := sentence[locs[0][2]:locs[0][3]]
	bRaw := sentence[locs[1][2]:locs[1][3]]
	if !strings.Contains(aRaw, "/") && !strings.Contains(bRaw, "/") {
		return "", "", "", "", false
	}
	if !isLayerPathToken(aRaw) || !isLayerPathToken(bRaw) || aRaw == bRaw {
		return "", "", "", "", false
	}
	between := sentence[locs[0][1]:locs[1][0]]
	lowBetween := strings.ToLower(between)
	var mod knowledge.Modality
	switch {
	case strings.Contains(lowBetween, "must not") || strings.Contains(lowBetween, "mustn't") || strings.Contains(lowBetween, "never") || strings.Contains(lowBetween, "cannot") || strings.Contains(lowBetween, "can't"):
		mod = knowledge.ModalityMustNot
	case strings.Contains(lowBetween, "should not") || strings.Contains(lowBetween, "shouldn't"):
		mod = knowledge.ModalityShouldNot
	default:
		mod = detectModality(between)
	}
	if mod == "" {
		return "", "", "", "", false
	}
	v := layerVerbRe.FindString(between)
	if v == "" {
		return "", "", "", "", false
	}
	return normalizeExtractedLayer(aRaw), mod, verbToLayerPredicate(v), normalizeExtractedLayer(bRaw), true
}
