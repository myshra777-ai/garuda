// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package markdown

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/myshra777-ai/garuda/internal/knowledge"
)

var (
	documentInactiveStatus = regexp.MustCompile(`(?i)^\*{0,2}status\*{0,2}:\*{0,2}\s*\*{0,2}(proposed|superseded|retired|rejected|draft)\b`)
	headerRegex            = regexp.MustCompile(`^(#{1,6})\s+(.+)$`)
	backtickRegex          = regexp.MustCompile("`([^`]+)`")

	// Modality Matchers (ordered by specificity — must-not checked before must)
	mustNotRegex   = regexp.MustCompile(`(?i)\b(must not|shall not|cannot|never|may not)\b`)
	mustRegex      = regexp.MustCompile(`(?i)\b(must|requires?|shall|enforces?|has to|have to)\b`)
	shouldNotRegex = regexp.MustCompile(`(?i)\b(should not|ought not to)\b`)
	shouldRegex    = regexp.MustCompile(`(?i)\b(should|recommended|ought to)\b`)
	idempotentWord = regexp.MustCompile(`(?i)\b(idempotent|idempotency)\b`)

	// Normative section names — claims are only extracted from these
	normativeSectionKeywords = []string{
		"decision", "consequence", "context", "specification",
		"invariant", "requirement", "rule", "policy", "constraint",
		"approach", "design", "contract", "behavior", "behaviour",
	}

	// Bullet list prefixes to strip before parsing
	bulletPrefixes = []string{"- ", "* ", "+ ", "• "}

	// naturalLanguageModals are the modal boundaries used to split a plain
	// English rule into subject and object, longest first so "must not" wins
	// over "must" at the same position. Each is matched on word boundaries,
	// so "requirement" does not match "require" and "reinforced" does not
	// match "enforce".
	naturalLanguageModals = compileModals(
		"must not", "shall not", "cannot", "may not", "never",
		"must", "shall", "requires", "require", "enforces", "enforce",
		"has to", "have to",
		"should not", "ought not to", "should", "recommended", "ought to",
	)
)

type modalBoundary struct {
	text string
	re   *regexp.Regexp
}

func compileModals(modals ...string) []modalBoundary {
	out := make([]modalBoundary, 0, len(modals))
	for _, m := range modals {
		out = append(out, modalBoundary{text: m, re: regexp.MustCompile(`\b` + regexp.QuoteMeta(m) + `\b`)})
	}
	return out
}

// ParseADR parses an Architecture Decision Record, design spec or AI agent
// instruction file (AGENTS.md, CLAUDE.md, .cursorrules, ...) into claims.
//
// A Markdown list item or paragraph often wraps over several lines, so lines
// are first joined into logical items, then split into sentences; a rule's
// modal verb and the code names it mentions are only paired within one
// sentence.
//
// Claims come from four shapes:
//   - "`A` must call `B`" / "`A` must not import `B`": a calling verb between
//     two code names. Two names without such a verb are not a call rule.
//   - "Do not call `X`" / "Never use `X`": a prohibition with no subject,
//     recorded with Subject "*" (any production code).
//   - "`A` must be idempotent".
//   - Plain-English rules ("The HTTP server MUST use the chi router") in
//     normative ADR sections. Agent instruction files skip this shape: their
//     prose is guidance for an assistant, and turning it into subject/verb/
//     object triples produced claims no code could ever match.
func ParseADR(filePath string, tenantID uuid.UUID, workspace string) ([]knowledge.ClaimIR, error) {
	return parseADR(filePath, filePath, tenantID, workspace)
}

// parseADR reads contentPath; sourcePath is the document it came from,
// which decides whether it is an agent instruction file.
func parseADR(contentPath, sourcePath string, tenantID uuid.UUID, workspace string) ([]knowledge.ClaimIR, error) {
	filePath := contentPath
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	// `garuda docs ingest` parses a normalized temporary copy: the agent
	// file test must look at the source's name, not the copy's.
	agentFile := IsAgentInstructionFile(sourcePath)
	var claims []knowledge.ClaimIR
	scanner := bufio.NewScanner(file)
	// Increase buffer for long lines
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)

	docTitle := sourcePath
	docTitleSet := false
	currentSection := "Preamble"
	lineNumber := 0
	inCodeBlock := false
	var fenceChar byte
	fenceLen := 0
	headerChecked := false
	inPreamble := true
	inGenerated := false

	// The logical item being assembled from one or more source lines.
	var item strings.Builder
	itemStart, itemEnd := 0, 0
	itemSection := currentSection
	flush := func() {
		if item.Len() > 0 {
			claims = append(claims, claimsFromItem(tenantID, workspace, filePath, docTitle, itemSection,
				itemStart, itemEnd, item.String(), agentFile)...)
		}
		item.Reset()
	}

	for scanner.Scan() {
		lineNumber++
		rawLine := scanner.Text()
		line := strings.TrimSpace(rawLine)
		if inPreamble && documentInactiveStatus.MatchString(line) {
			return nil, nil
		}

		// The contract Garuda writes into AGENTS.md, CLAUDE.md, .windsurfrules
		// ... (between its START and END markers) is Garuda's output, not the
		// team's rules: reading it back would count Garuda's own policies as
		// rules the team wrote. Rules outside the markers are still read.
		if strings.HasPrefix(line, GeneratedContractStart) {
			flush()
			inGenerated = true
			continue
		}
		if inGenerated {
			if strings.HasPrefix(line, GeneratedContractEnd) {
				inGenerated = false
			}
			continue
		}
		if !headerChecked && line != "" {
			headerChecked = true
			if IsGeneratedContract(line) {
				return nil, nil // an unmarked contract file from an older Garuda
			}
		}

		// A blank line ends the current item.
		if line == "" {
			flush()
			continue
		}

		// Code blocks, as CommonMark defines them: a fence opens with three or
		// more backticks or tildes and closes only with the same character,
		// at least as many, and no info string. A toggle on every fence line
		// inverted the rest of a document after one "```markdown" inside a
		// block, turning examples into rules and rules into code.
		if ch, n, info, ok := codeFence(line); ok {
			if !inCodeBlock {
				flush()
				inCodeBlock, fenceChar, fenceLen = true, ch, n
				continue
			}
			if ch == fenceChar && n >= fenceLen && info == "" {
				inCodeBlock = false
				continue
			}
		}
		if inCodeBlock {
			continue
		}

		// Track Markdown sections
		if matches := headerRegex.FindStringSubmatch(line); len(matches) == 3 {
			flush()
			level := len(matches[1])
			text := strings.TrimSpace(matches[2])
			if level == 1 && !docTitleSet {
				docTitle = text
				docTitleSet = true
			}
			currentSection = text
			if level > 1 {
				inPreamble = false
			}
			continue
		}

		// Skip blockquotes, tables and HTML lines; they end the current item.
		if strings.HasPrefix(line, ">") || strings.HasPrefix(line, "|") || strings.HasPrefix(line, "<") {
			flush()
			continue
		}

		// A new bullet or numbered item starts a new logical item; any other
		// line continues the current one.
		content, isItemStart := stripListMarker(line)
		if strings.HasPrefix(content, ">") || strings.HasPrefix(content, "|") {
			flush()
			continue
		}
		if isItemStart || item.Len() == 0 {
			flush()
			itemStart = lineNumber
			itemSection = currentSection
		} else {
			item.WriteByte(' ')
		}
		item.WriteString(content)
		itemEnd = lineNumber
	}
	flush()
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if inCodeBlock {
		return nil, fmt.Errorf("incomplete Markdown extraction: unclosed code fence")
	}
	return claims, nil
}

// claimsFromItem extracts claims from one logical item (a joined list item or
// paragraph).
func claimsFromItem(tenantID uuid.UUID, workspace, filePath, docTitle, section string,
	lineStart, lineEnd int, text string, agentFile bool) []knowledge.ClaimIR {

	if isNonNormativeSection(section) {
		return nil
	}
	normative := agentFile || isNormativeSection(section)

	var out []knowledge.ClaimIR
	add := func(subj string, mod knowledge.Modality, pred knowledge.Predicate, obj string,
		prov knowledge.ProvenanceClass, conf float64, raw string) {
		// The store keeps a predicate in 64 characters; a longer one is not a
		// predicate, and saving it would fail the whole document.
		if len(pred) > maxPredicateLen {
			return
		}
		c := newClaim(tenantID, workspace, filePath, docTitle, section, lineStart, raw, subj, mod, pred, obj, prov, conf)
		c.LineEnd = lineEnd
		out = append(out, c)
	}

	conditionalSection := conditionalSectionRegex.MatchString(strings.TrimSpace(section))
	for _, sentence := range splitSentences(stripEmphasis(text)) {
		// "Never edit `sdk/python/` directly": a path no change may touch.
		if paths := protectedPaths(sentence); len(paths) > 0 {
			for _, p := range paths {
				add(knowledge.SubjectAnyCode, knowledge.ModalityMustNot, knowledge.PredicateModifies, p,
					knowledge.ProvenanceExtracted, 0.90, sentence)
			}
			continue
		}

		// "`internal/store` must not import `internal/api`" or "Never import `X` from `Y`".
		if subj, mod, pred, obj, ok := extractLayeringRule(sentence); ok {
			if !conditionalSection {
				add(subj, mod, pred, obj, knowledge.ProvenanceExtracted, 0.95, sentence)
			}
			continue
		}

		// "Do not call `X`", "Never use `X` in non-test code": any code.
		if pred, objs := subjectlessProhibition(sentence); len(objs) > 0 {
			// Under "When you need to allow JWT", a ban holds only then.
			if !conditionalSection {
				rawCtx := sentence
				if cleanFull := strings.TrimSpace(stripEmphasis(text)); len(cleanFull) > len(sentence) && len(cleanFull) <= 800 {
					rawCtx = cleanFull
				}
				for _, obj := range objs {
					add(knowledge.SubjectAnyCode, knowledge.ModalityMustNot, pred, obj,
						knowledge.ProvenanceExtracted, 0.90, rawCtx)
				}
			}
			continue
		}

		modality := detectModality(sentence)
		if modality == "" {
			continue
		}
		symbols := codeIdentifiers(sentence)

		// "`A` must call `B`": only with the modal and a calling verb between
		// the names. A modal elsewhere in the sentence is not about A and B:
		// "the spec uses `unknown`, never `any`" is not "`any` must not call
		// `unknown`".
		if len(symbols) >= 2 {
			if pred, ok := callPredicateBetween(sentence, symbols[0], symbols[1]); ok {
				if between := detectModality(sentence[symbols[0].end:symbols[1].pos]); between != "" {
					add(symbols[0].name, between, pred, symbols[1].name,
						knowledge.ProvenanceExtracted, 0.95, sentence)
				}
			}
			continue
		}

		// "`A` must be idempotent".
		if len(symbols) == 1 && idempotentWord.MatchString(sentence) {
			add(symbols[0].name, modality, knowledge.PredicateIdempotent, "IdempotencyKey",
				knowledge.ProvenanceExtracted, 0.90, sentence)
			continue
		}

		// Plain-English rule, ADR normative sections only.
		if len(symbols) == 0 && normative && !agentFile && !strings.Contains(sentence, "`") {
			// A plain-English rule names its parts in a few words; a longer
			// subject or object is a whole clause the split cut through
			// ("Reserve 422 for request-payload validation" MUST NOT
			// re-raise ...), not something a rule can be checked against.
			if subj, pred, obj := extractNaturalLanguageClaim(sentence, modality); subj != "" && obj != "" &&
				len(strings.Fields(subj)) <= maxPlainSubjectWords && len(strings.Fields(obj)) <= maxPlainObjectWords {
				add(subj, modality, pred, obj, knowledge.ProvenanceInferred, 0.75, sentence)
			}
		}
	}
	return out
}

// Longest subject and object kept for a plain-English rule, and the
// longest predicate the claim store holds.
const (
	maxPredicateLen      = 64
	maxPlainSubjectWords = 4
	maxPlainObjectWords  = 6
)

// newClaim builds a ClaimIR with consistent defaults.
func newClaim(
	tenantID uuid.UUID,
	workspace, filePath, docTitle, section string,
	lineNumber int,
	rawLine, subject string,
	modality knowledge.Modality,
	predicate knowledge.Predicate,
	object string,
	provenance knowledge.ProvenanceClass,
	confidence float64,
) knowledge.ClaimIR {
	return knowledge.ClaimIR{
		ID:            uuid.New(),
		Workspace:     workspace,
		TenantID:      tenantID,
		DocumentPath:  filePath,
		DocumentTitle: docTitle,
		DocumentType:  "ADR",
		SectionTitle:  section,
		LineStart:     lineNumber,
		LineEnd:       lineNumber,
		RawStatement:  rawLine,
		Subject:       subject,
		Modality:      modality,
		Predicate:     predicate,
		Object:        object,
		Provenance:    provenance,
		Confidence:    confidence,
		Status:        knowledge.StatusUnverified,
	}
}

// isNormativeSection returns true if the section title suggests normative content.
func isNormativeSection(section string) bool {
	lower := strings.ToLower(section)
	for _, kw := range normativeSectionKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

// stripBulletPrefix removes leading bullet markers from a line.
func stripBulletPrefix(line string) string {
	for _, prefix := range bulletPrefixes {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(line, prefix))
		}
	}
	return line
}

// detectModality returns the strongest modality present in the line.
func detectModality(line string) knowledge.Modality {
	switch {
	case mustNotRegex.MatchString(line):
		return knowledge.ModalityMustNot
	case mustRegex.MatchString(line):
		return knowledge.ModalityMust
	case shouldNotRegex.MatchString(line):
		return knowledge.ModalityShouldNot
	case shouldRegex.MatchString(line):
		return knowledge.ModalityShould
	default:
		return ""
	}
}

// extractNaturalLanguageClaim parses a plain-English normative statement
// into (subject, predicate, object) using modal verb boundaries.
//
// Example: "The HTTP server MUST use the chi router."
//
//	→ subject = "HTTP server", predicate = "use", object = "chi router"
//
// Example: "The router MUST NOT use the default mux."
//
//	→ subject = "router", predicate = "use", object = "default mux"
func extractNaturalLanguageClaim(line string, modality knowledge.Modality) (string, knowledge.Predicate, string) {
	lowerLine := strings.ToLower(line)

	// Find the earliest whole-word modal (see naturalLanguageModals).
	modalIdx := -1
	matchedModal := ""
	for _, m := range naturalLanguageModals {
		if loc := m.re.FindStringIndex(lowerLine); loc != nil {
			if modalIdx == -1 || loc[0] < modalIdx {
				modalIdx = loc[0]
				matchedModal = m.text
			}
		}
	}

	if modalIdx <= 0 || matchedModal == "" {
		return "", "", ""
	}

	// Subject = everything before the modal
	subject := strings.TrimSpace(line[:modalIdx])
	// Strip common leading articles
	for _, prefix := range []string{"The ", "the ", "A ", "a ", "An ", "an ", "This ", "this ", "That ", "that "} {
		subject = strings.TrimPrefix(subject, prefix)
	}
	// Strip trailing colon (section-like prefixes)
	subject = strings.TrimSuffix(subject, ":")
	subject = strings.TrimSpace(subject)
	if subject == "" || !isValidSubject(subject) {
		return "", "", ""
	}

	// Rest = everything after the modal
	rest := strings.TrimSpace(line[modalIdx+len(matchedModal):])
	// Copula pattern: "X MUST be a Y", "X MUST be an Y", "X MUST be the Y".
	// These are type assertions, not subject-verb-object statements.
	// Detected before prefix stripping, because the generic "be " strip
	// eats the article and produces a one-letter predicate.
	lowerRest := strings.ToLower(rest)
	var afterArticle string
	switch {
	case strings.HasPrefix(lowerRest, "be an "):
		afterArticle = rest[6:]
	case strings.HasPrefix(lowerRest, "be a "):
		afterArticle = rest[5:]
	case strings.HasPrefix(lowerRest, "be the "):
		afterArticle = rest[7:]
	}
	if afterArticle != "" {
		// The object is the first word after the article. "X MUST be a
		// class in pkg" yields object "class"; the qualifier "in pkg" is
		// document context, not the claim's object.
		words := strings.Fields(afterArticle)
		if len(words) >= 1 {
			obj := strings.Trim(words[0], ".,;:")
			if obj != "" && len(obj) >= 2 && !isStopword(obj) {
				return subject, knowledge.Predicate("is_a"), obj
			}
		}
		// Copula matched but yielded no usable object. Fall through.
	}
	// Remove common leading verbs of obligation and sentence adverbs
	// ("the design should therefore batch work" -> verb "batch").
	for _, prefix := range []string{"be ", "have ", "not ", "always ", "never ", "therefore ", "also ", "still ", "only "} {
		if strings.HasPrefix(strings.ToLower(rest), prefix) {
			// Don't strip "not" if it's the only content
			if prefix == "not " && len(rest) <= 4 {
				break
			}
			rest = strings.TrimSpace(rest[len(prefix):])
		}
	}
	parts := strings.Fields(rest)
	if len(parts) < 2 {
		return "", "", ""
	}

	// First word after modal = verb → predicate. An article here means the
	// modal was used as a noun phrase ("requires a continuous path"), not a
	// subject-verb-object rule.
	verb := strings.ToLower(parts[0])
	if isStopword(verb) || !verbRegex.MatchString(verb) {
		return "", "", ""
	}
	predicate := knowledge.Predicate(verb)

	// Rest = object
	object := strings.Join(parts[1:], " ")
	object = strings.TrimSuffix(object, ".")
	object = strings.TrimSuffix(object, ",")
	object = strings.TrimSuffix(object, ";")
	object = strings.TrimSpace(object)

	if object == "" || len(object) < 2 || isStopword(object) {
		return "", "", ""
	}

	return subject, predicate, object
}

// isValidSubject rejects strings that are clauses, not noun phrases.
//
// A subject that contains a comma, semicolon, or colon is prose, not
// an entity name. "investor, or security reviewer able to independently
// verify that" is a sentence fragment, not an entity. The verifier can
// never match it, so the parser should not produce the claim.
//
// The list of rejected sentence starters covers "This", "That", "It",
// and similar deictic pronouns that never correspond to a code entity.
func isValidSubject(s string) bool {
	if s == "" {
		return false
	}
	if strings.ContainsAny(s, ",;:") {
		return false
	}
	words := strings.Fields(strings.ToLower(s))
	if len(words) == 0 || len(words) > 6 {
		return false
	}
	switch words[0] {
	case "this", "that", "these", "those", "it", "they", "we", "there", "someone", "somebody", "anyone", "anybody":
		return false
	}
	// A clause is not a noun phrase: "shipping EN-1779 itself is separate
	// and" has a verb and ends on a conjunction.
	switch words[len(words)-1] {
	case "and", "or", "but", "nor", "of", "to", "in", "on", "for", "with", "by", "is", "are", "was", "were", "be", "the", "a", "an":
		return false
	}
	for _, w := range words {
		switch w {
		case "is", "are", "was", "were", "itself", "themselves":
			return false
		}
	}
	return true
}

// isStopword reports whether a single-word object carries no semantic
// content. An object of "a" or "the" is always a parse failure.
func isStopword(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "a", "an", "the", "it", "this", "that", "and", "or", "but", "so", "if", "as":
		return true
	}
	return false
}

// ParseADRPublic wraps ParseADR for use with normalized content.
// It reads from contentPath but stores sourcePath as the claim's origin.
func ParseADRPublic(contentPath, sourcePath string, tenantID uuid.UUID, workspace string) ([]knowledge.ClaimIR, error) {
	claims, err := parseADR(contentPath, sourcePath, tenantID, workspace)
	if err != nil {
		return nil, err
	}
	// Rewrite DocumentPath to reflect the original source file
	for i := range claims {
		claims[i].DocumentPath = sourcePath
	}
	return claims, nil
}

var (
	listMarkerRegex = regexp.MustCompile(`^(?:[-*+•]|\d{1,3}[.)])\s+`)
	// identifierRegex accepts code names such as RefundHandler,
	// slog.Default, context.Background() or session.commit().
	identifierRegex = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)*(?:\(\))?$`)
	// callVerbRegex is a verb that makes "A ... B" a call/dependency rule.
	callVerbRegex = regexp.MustCompile(`(?i)\b(calls?|invokes?|uses?|imports?|depends? on|go(?:es)? through|routes? through|accesse?s?)\b`)
	// prohibitionRegex is a sentence that forbids something without naming
	// who: "Do not call", "Never use", "Avoid importing", "don't fall back to".
	prohibitionRegex = regexp.MustCompile(`(?i)^(?:[a-z]+:\s*)?(?:do not|don't|never|avoid|must not)\s+(call(?:ing)?|us(?:e|ing)|introduc(?:e|ing)|invok(?:e|ing)|import(?:ing)?|fall(?:ing)? back to|rely(?:ing)? on|depend(?:ing)? on)\b`)
	// clauseBreakRegex ends the part of a sentence a prohibition covers:
	// a dash, a semicolon, or a turn to what to do instead.
	clauseBreakRegex = regexp.MustCompile(`(?i)\s[-–—]\s|;|\b(?:instead|use|prefer)\b`)
	// conditionalTailRegex marks a prohibition that applies only in some
	// situation ("... before X", "... unless Y", "... when Z").
	// dataNounRegex follows a name that is data, not a function: "Don't use
	// the `id` DB field" (saleor AGENTS.md) forbids a model field, which a
	// call-graph rule would match against every `id.isdigit()`.
	dataNounRegex = regexp.MustCompile(`(?i)^\s*(?:(?:db|database|model|query|url|env(?:ironment)?|config(?:uration)?|form|request|response)\s+)?(?:field|fields|column|columns|attribute|attributes|property|properties|prop|props|parameter|parameters|param|params|argument|arguments|arg|args|variable|variables|key|keys|flag|flags|option|options|setting|settings|value|values|header|headers|table|tables)\b`)
	// parentheticalRegex strips a leading "(v8)" after a name, and
	// listJoinRegex is the text between two names of one list.
	parentheticalRegex   = regexp.MustCompile(`^\s*\([^)]*\)`)
	listJoinRegex        = regexp.MustCompile(`(?i)^\s*(?:\([^)]*\))?\s*(?:,|/|\bor\b|\band\b|,\s*(?:or|and)\b)\s*$`)
	conditionalTailRegex = regexp.MustCompile(`(?i)^[\s,)]*(?:before|after|unless|except|when|whenever|if|while|until|without|outside|inside|for|on|as|in (?:unit |integration |e2e )?tests?|in test code|in specs?)\b`)
	// conditionalSectionRegex is a heading that makes the rules under it
	// apply only in a situation: "When you genuinely need to allow
	// JWT/anonymous" (lightdash) followed by "Don't use
	// `assertRegisteredAccount`".
	conditionalSectionRegex = regexp.MustCompile(`(?i)^(?:when|whenever|if|unless|for (?:a|an|the)?\s*\w+ (?:that|which|who)|in case)\b`)
	// leadInRegex is what may stand between a prohibition's verb and the
	// first name it forbids: nothing, or a few determiners and adjectives.
	leadInRegex = regexp.MustCompile("(?i)^\\s*(?:(?:the|a|an|any|raw|direct|bare|global|deprecated|legacy|built-in|standard|library|helper|function|method|functions|methods|calls? to|either|both|or|and|,|`[^`]*`)\\s*)*(?:[a-z][\\w-]*(?:\\s+[a-z][\\w-]*){0,3}\\s*\\((?:e\\.g\\.|eg\\.?|i\\.e\\.|such as|for example|like)[,:]?\\s*)?$")
	// nextWordRegex is the plain word right after a name, and followWords
	// are the words that may follow a forbidden name without making it a
	// modifier ("`X` directly", "`X` or `Y`", "`X` in production code").
	nextWordRegex = regexp.MustCompile(`^\s+([a-z][a-z-]*)\b`)
	followWords   = map[string]bool{
		"or": true, "and": true, "nor": true, "directly": true, "anymore": true, "anywhere": true,
		"in": true, "inside": true, "within": true, "outside": true, "from": true, "to": true, "at": true,
		"on": true, "for": true, "with": true, "without": true, "when": true, "whenever": true, "while": true,
		"unless": true, "except": true, "before": true, "after": true, "if": true, "until": true, "as": true,
		"here": true, "there": true, "again": true, "manually": true, "yourself": true, "at-all": true,
		"is": true, "are": true, "was": true, "will": true, "which": true, "that": true, "because": true,
		"since": true, "unnecessarily": true, "explicitly": true, "instead": true, "use": true, "prefer": true,
		"etc": true, "e": true, "i": true, "via": true, "by": true, "into": true, "over": true, "under": true,
		// Nouns that name the function itself: "the `client.defineJob` pattern".
		"pattern": true, "patterns": true, "function": true, "functions": true, "method": true, "methods": true,
		"call": true, "calls": true, "api": true, "apis": true, "helper": true, "helpers": true, "builtin": true,
		"syntax": true, "style": true, "approach": true, "idiom": true, "constructor": true, "decorator": true,
	}
	fileExtensions = map[string]bool{"yaml": true, "yml": true, "json": true, "md": true, "lock": true, "toml": true, "go": true, "py": true, "ts": true, "tsx": true, "js": true, "mod": true, "sum": true, "txt": true, "sh": true, "proto": true, "sql": true, "env": true, "cfg": true, "ini": true}
	agentFileNames = map[string]bool{"agents.md": true, "claude.md": true, ".cursorrules": true, ".windsurfrules": true, "copilot-instructions.md": true, "skill.md": true, "gemini.md": true}
	// Sections whose rules are explicitly not current: rejected options,
	// history, examples.
	nonNormativeSectionKeywords = []string{"alternative", "rejected", "considered", "history", "changelog", "example", "superseded"}
)

var (
	// verbRegex is a plain verb: letters and hyphens, at most 32 characters.
	verbRegex = regexp.MustCompile(`^[a-z][a-z-]{0,31}$`)
	// envNameRegex is an ALL_CAPS environment variable or constant name.
	envNameRegex = regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+$`)
)

// The contract Garuda writes into agent files: its title, and the markers
// around it (internal/talon writes the same strings).
const (
	GeneratedContractMarker = "GARUDA TALON — ACTIVE ARCHITECTURAL CONTRACT"
	GeneratedContractStart  = "<!-- GARUDA-TALON:START -->"
	GeneratedContractEnd    = "<!-- GARUDA-TALON:END -->"
)

// IsGeneratedContract reports whether a document's first line is the header
// of a contract Garuda generated.
func IsGeneratedContract(firstLine string) bool {
	return strings.Contains(strings.ToUpper(firstLine), GeneratedContractMarker)
}

// codeFence reads a CommonMark fence line: its character, length and info
// string.
func codeFence(line string) (ch byte, n int, info string, ok bool) {
	if len(line) < 3 || (line[0] != '`' && line[0] != '~') {
		return 0, 0, "", false
	}
	ch = line[0]
	for n < len(line) && line[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, "", false
	}
	info = strings.TrimSpace(line[n:])
	if ch == '`' && strings.Contains(info, "`") {
		return 0, 0, "", false // inline code, not a fence
	}
	return ch, n, info, true
}

type codeSymbol struct {
	name string // without a trailing "()"
	pos  int    // byte offset of the opening backtick in the sentence
	end  int    // byte offset just after the closing backtick
}

// IsAgentInstructionFile reports whether path is an AI agent instruction file
// (AGENTS.md, CLAUDE.md, .cursorrules, *.mdc, ...), judged by its file name.
func IsAgentInstructionFile(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	return agentFileNames[base] || strings.HasSuffix(base, ".mdc")
}

func isNonNormativeSection(section string) bool {
	lower := strings.ToLower(section)
	for _, kw := range nonNormativeSectionKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

// stripListMarker removes a leading bullet or "1." marker and reports whether
// the line starts a new list item.
func stripListMarker(line string) (string, bool) {
	if loc := listMarkerRegex.FindStringIndex(line); loc != nil {
		return strings.TrimSpace(line[loc[1]:]), true
	}
	return line, false
}

// stripEmphasis removes Markdown bold/italic markers outside code spans.
func stripEmphasis(s string) string {
	var b strings.Builder
	inCode := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '`' {
			inCode = !inCode
		}
		if !inCode && (ch == '*' || (ch == '_' && i+1 < len(s) && s[i+1] == '_')) {
			if ch == '_' {
				i++
			}
			continue
		}
		b.WriteByte(ch)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// splitSentences splits on ". ", "; ", "! ", "? " outside code spans.
func splitSentences(s string) []string {
	var out []string
	inCode := false
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '`':
			inCode = !inCode
		case '.', ';', '!', '?':
			if !inCode && (i+1 == len(s) || s[i+1] == ' ') && !(s[i] == '.' && endsWithAbbreviation(s[start:i+1])) {
				if seg := strings.TrimSpace(s[start : i+1]); seg != "" {
					out = append(out, seg)
				}
				start = i + 1
			}
		}
	}
	if seg := strings.TrimSpace(s[start:]); seg != "" {
		out = append(out, seg)
	}
	return out
}

// endsWithAbbreviation reports whether text ends with an abbreviation such
// as "e.g." whose period does not end the sentence. Splitting there cut
// "Do not use Django signals (e.g. `post_save`, `pre_delete`)" in two, and
// neither half was a rule.
func endsWithAbbreviation(text string) bool {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return false
	}
	last := strings.ToLower(strings.TrimLeft(fields[len(fields)-1], "(["))
	switch last {
	case "e.g.", "i.e.", "etc.", "vs.", "cf.", "approx.", "incl.":
		return true
	}
	return false
}

// codeIdentifiers returns the backticked spans in a sentence that are code
// names. File names (`.golangci.yaml`, `flake.lock`), paths, commands and
// snippets (`return nil`) are left out.
func codeIdentifiers(sentence string) []codeSymbol {
	var out []codeSymbol
	for _, loc := range backtickRegex.FindAllStringSubmatchIndex(sentence, -1) {
		raw := strings.TrimSpace(sentence[loc[2]:loc[3]])
		if !identifierRegex.MatchString(raw) {
			continue
		}
		name := strings.TrimSuffix(raw, "()")
		if dot := strings.LastIndex(name, "."); dot >= 0 && fileExtensions[strings.ToLower(name[dot+1:])] {
			continue
		}
		out = append(out, codeSymbol{name: name, pos: loc[0], end: loc[1]})
	}
	return out
}

// callPredicateBetween returns CALLS (or IMPORTS) when a calling verb appears
// between the two names; otherwise the names are not a call rule.
func callPredicateBetween(sentence string, a, b codeSymbol) (knowledge.Predicate, bool) {
	if b.pos <= a.end {
		return "", false
	}
	between := sentence[a.end:b.pos]
	m := callVerbRegex.FindString(between)
	if m == "" {
		return "", false
	}
	if strings.HasPrefix(strings.ToLower(m), "import") {
		return knowledge.PredicateImports, true
	}
	return knowledge.PredicateCalls, true
}

// subjectlessProhibition handles "Do not call `X`" and similar: it returns the
// code names after the verb, each forbidden for all production code.
func subjectlessProhibition(sentence string) (knowledge.Predicate, []string) {
	loc := prohibitionRegex.FindStringSubmatchIndex(sentence)
	if loc == nil {
		return "", nil
	}
	pred := knowledge.PredicateCalls
	if strings.HasPrefix(strings.ToLower(sentence[loc[2]:loc[3]]), "import") {
		pred = knowledge.PredicateImports
	}
	// The prohibition ends at the first clause break: in "Never use
	// `node-fetch` - Use the built-in `fetch` function" the second name is
	// what to use instead (trigger.dev .claude/skills/trigger-dev-tasks).
	clauseEnd := len(sentence)
	if m := clauseBreakRegex.FindStringIndex(sentence[loc[1]:]); m != nil {
		clauseEnd = loc[1] + m[0]
	}
	var inClause []codeSymbol
	for _, sym := range codeIdentifiers(sentence) {
		if sym.pos >= loc[1] && sym.end <= clauseEnd {
			inClause = append(inClause, sym)
		}
	}
	// The names must be what the verb takes: "Do not use a bubble for real
	// network I/O: `net.Listen`, `net.Dial`" (formance testing guide)
	// forbids using a test bubble, not calling net.Listen anywhere.
	if len(inClause) > 0 && !leadInRegex.MatchString(sentence[loc[1]:inClause[0].pos]) {
		return "", nil
	}
	// Names joined by "or", "and", commas or slashes form one list; a data
	// noun after any of them ("`styles`(v8) or `sx`(v6) props", lightdash's
	// frontend guide) makes the whole list data.
	var objs []string
	lastEnd := 0
	for i := 0; i < len(inClause); {
		j := i
		for j+1 < len(inClause) && listJoinRegex.MatchString(sentence[inClause[j].end:inClause[j+1].pos]) {
			j++
		}
		data := false
		for k := i; k <= j; k++ {
			after := parentheticalRegex.ReplaceAllString(sentence[inClause[k].end:], "")
			// "Do not use `dlt` state when ..." (dlt docs): a name followed
			// by a noun names a feature of it, not a call to it.
			if m := nextWordRegex.FindStringSubmatch(after); m != nil && !followWords[strings.ToLower(m[1])] {
				data = true
				break
			}
			if dataNounRegex.MatchString(after) {
				data = true
				break
			}
		}
		if !data {
			for k := i; k <= j; k++ {
				objs = append(objs, inClause[k].name)
				lastEnd = inClause[k].end
			}
		}
		// "Never invoke `a`, `b` without explicit authorization (`APPROVER`)":
		// a condition after the list makes the whole prohibition conditional,
		// and the names after it are not forbidden calls.
		if conditionalTailRegex.MatchString(sentence[inClause[j].end:]) {
			return "", nil
		}
		i = j + 1
	}
	// An environment variable or constant (ALL_CAPS) is not something code
	// calls.
	kept := objs[:0]
	for _, o := range objs {
		if !envNameRegex.MatchString(o) {
			kept = append(kept, o)
		}
	}
	objs = kept
	// "Do not use `Div` before exact rounding decisions" forbids a use in a
	// situation, not every call; a call-graph check cannot see the situation.
	if len(objs) > 0 && conditionalTailRegex.MatchString(sentence[lastEnd:]) {
		return "", nil
	}
	return pred, objs
}
