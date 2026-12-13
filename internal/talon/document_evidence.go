// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package talon

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/myshra777-ai/garuda/internal/analyzer"
	"github.com/myshra777-ai/garuda/internal/knowledge"
	"github.com/myshra777-ai/garuda/internal/knowledge/markdown"
	"github.com/myshra777-ai/garuda/internal/policy"
	"github.com/myshra777-ai/garuda/internal/store"
	"gopkg.in/yaml.v3"
)

const documentExtractorVersion = "garuda-document-v2"

// IngestRepositoryDocument attributes the exact extracted bytes to the
// independently enrolled checkout and publishes both layers atomically.
func IngestRepositoryDocument(ctx context.Context, st *store.PostgresStore, tenantID, workspaceID uuid.UUID, workspace, file string) (int, int, error) {
	realPath, err := filepath.EvalSymlinks(file)
	if err != nil {
		return 0, 0, err
	}
	checkout, err := documentCheckout(ctx, realPath)
	if err != nil {
		return 0, 0, fmt.Errorf("resolve document checkout: %w", err)
	}
	absFile, err := filepath.Abs(realPath)
	if err != nil {
		return 0, 0, err
	}
	rel, err := filepath.Rel(checkout.Root, absFile)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return 0, 0, fmt.Errorf("document is outside the enrolled checkout")
	}
	release, err := st.LockTalonGraph(ctx, tenantID, workspaceID, true)
	if err != nil {
		return 0, 0, err
	}
	defer release()
	pub, err := st.ReadTalonGraph(ctx, tenantID, workspaceID)
	if err != nil {
		return 0, 0, err
	}
	if pub.RepositoryID == uuid.Nil || checkout != pub.Checkout {
		return 0, 0, fmt.Errorf("document checkout does not own the workspace repository")
	}
	head, err := gitOutput(ctx, checkout.Root, "rev-parse", "HEAD")
	if err != nil {
		return 0, 0, err
	}
	root, err := os.OpenRoot(checkout.Root)
	if err != nil {
		return 0, 0, err
	}
	defer root.Close()
	data, err := root.ReadFile(rel)
	if err != nil {
		return 0, 0, err
	}
	path := filepath.ToSlash(rel)
	doc := store.RepositoryDocument{
		RepositoryID: pub.RepositoryID, Path: path, Revision: strings.TrimSpace(string(head)),
		SHA256: fmt.Sprintf("%x", sha256.Sum256(data)), Extractor: documentExtractorVersion,
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".json":
		if !json.Valid(data) {
			return 0, 0, fmt.Errorf("invalid JSON document")
		}
	case ".yaml", ".yml":
		var document yaml.Node
		if err := yaml.Unmarshal(data, &document); err != nil {
			return 0, 0, fmt.Errorf("invalid YAML document: %w", err)
		}
	}
	dir, err := os.MkdirTemp("", "garuda-document-")
	if err != nil {
		return 0, 0, err
	}
	defer os.RemoveAll(dir)
	input := filepath.Join(dir, filepath.Base(path))
	if err := os.WriteFile(input, data, 0600); err != nil {
		return 0, 0, err
	}
	facts, err := knowledge.ExtractStructuredKnowledge(input, path, doc.Revision)
	if err != nil {
		return 0, 0, fmt.Errorf("extract structured documentation: %w", err)
	}
	var claims []knowledge.ClaimIR
	switch ext {
	case ".yaml", ".yml", ".json":
	case ".md", ".markdown", ".txt", ".rst", ".docx", ".pdf":
		if ext != ".md" && ext != ".markdown" {
			normalized, err := knowledge.NormalizeDocument(input)
			if err != nil {
				return 0, 0, fmt.Errorf("normalize normative document: %w", err)
			}
			input = filepath.Join(dir, "normalized.md")
			if err := os.WriteFile(input, []byte(normalized), 0600); err != nil {
				return 0, 0, err
			}
		}
		claims, err = markdown.ParseADRPublic(input, path, tenantID, workspace)
		if err != nil {
			return 0, 0, fmt.Errorf("extract normative documentation: %w", err)
		}
	default:
		return 0, 0, fmt.Errorf("unsupported document format %q", ext)
	}
	// Check the lookup again before publishing. All evidence is from the
	// captured bytes, even if the working tree changed during extraction.
	checkoutNow, err := documentCheckout(ctx, absFile)
	if err != nil || checkoutNow != checkout {
		return 0, 0, fmt.Errorf("document checkout changed during ingestion")
	}
	headNow, err := gitOutput(ctx, checkout.Root, "rev-parse", "HEAD")
	if err != nil || strings.TrimSpace(string(headNow)) != doc.Revision {
		return 0, 0, fmt.Errorf("document revision changed during ingestion")
	}
	if err := verifyDocumentContent(root, doc); err != nil {
		return 0, 0, err
	}
	if err := st.SaveRepositoryDocument(ctx, tenantID, workspaceID, workspace, doc, claims, facts); err != nil {
		return 0, 0, err
	}
	return len(claims), len(facts), nil
}

func documentCheckout(ctx context.Context, path string) (store.TalonCheckout, error) {
	top, err := gitOutput(ctx, filepath.Dir(path), "rev-parse", "--show-toplevel")
	if err != nil {
		return store.TalonCheckout{}, err
	}
	return ResolveCheckout(ctx, strings.TrimSpace(string(top)))
}

func verifyDocumentContent(root *os.Root, doc store.RepositoryDocument) error {
	path := filepath.FromSlash(doc.Path)
	if !filepath.IsLocal(path) {
		return fmt.Errorf("document path %q has unresolved ownership", doc.Path)
	}
	abs := filepath.Join(root.Name(), path)
	real, err := filepath.EvalSymlinks(abs)
	if err != nil || real != abs {
		return fmt.Errorf("document source %q is missing or its path changed", doc.Path)
	}
	info, err := root.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("document source %q is missing or unreadable", doc.Path)
	}
	data, err := root.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read document source %q: %w", doc.Path, err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != doc.SHA256 || doc.Extractor != documentExtractorVersion {
		return fmt.Errorf("document source %q is stale; re-ingest it from the enrolled checkout", doc.Path)
	}
	return nil
}

// VerifyDocumentEvidence validates the documentation scope of an independent check.
func VerifyDocumentEvidence(ctx context.Context, st *store.PostgresStore, tenantID, workspaceID uuid.UUID, repoDir string) error {
	docs, unresolved, err := st.RepositoryDocuments(ctx, tenantID, workspaceID)
	if err != nil {
		return err
	}
	if unresolved {
		return fmt.Errorf("legacy mandatory architectural claims have unresolved repository provenance; maintainer review is required")
	}
	if len(docs) == 0 {
		return nil
	}
	pub, err := st.ReadTalonGraph(ctx, tenantID, workspaceID)
	if err != nil {
		return err
	}
	checkout, err := ResolveCheckout(ctx, repoDir)
	if err != nil || checkout != pub.Checkout {
		return fmt.Errorf("evaluated checkout does not own the architectural document evidence")
	}
	return verifyDocumentContentSet(checkout, pub.RepositoryID, docs)
}

func verifyWorkspaceDocuments(ctx context.Context, st *store.PostgresStore, tenantID, workspaceID uuid.UUID, pub store.TalonGraphPublication) error {
	docs, unresolved, err := st.RepositoryDocuments(ctx, tenantID, workspaceID)
	if err != nil {
		return fmt.Errorf("read architectural document provenance: %w", err)
	}
	if unresolved {
		return fmt.Errorf("legacy mandatory architectural claims have unresolved repository provenance; maintainer review is required")
	}
	if len(docs) == 0 {
		return nil
	}
	if pub.RepositoryID == uuid.Nil {
		pub, err = st.ReadTalonGraph(ctx, tenantID, workspaceID)
		if err != nil {
			return err
		}
	}
	checkout, err := ResolveCheckout(ctx, pub.Checkout.Root)
	if err != nil || checkout != pub.Checkout {
		return fmt.Errorf("architectural document checkout is unavailable")
	}
	return verifyDocumentContentSet(checkout, pub.RepositoryID, docs)
}

func verifyDocumentContentSet(checkout store.TalonCheckout, repoID uuid.UUID, docs []store.RepositoryDocument) error {
	root, err := os.OpenRoot(checkout.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, doc := range docs {
		if doc.RepositoryID != repoID {
			return fmt.Errorf("architectural document belongs to a different repository")
		}
		if err := verifyDocumentContent(root, doc); err != nil {
			return err
		}
	}
	return nil
}

// CompileCheckoutContract returns a draft and states whether the evidence
// applies to this checkout. Publishing the draft is a separate operation.
func CompileCheckoutContract(ctx context.Context, st *store.PostgresStore, tenantID, workspaceID uuid.UUID,
	workspace, repoDir, policyDir string,
) (*WorkspaceContract, error) {
	if st == nil || st.Pool() == nil {
		return nil, fmt.Errorf("workspace database unavailable")
	}
	release, err := st.LockTalonGraph(ctx, tenantID, workspaceID, false)
	if err != nil {
		return nil, err
	}
	defer release()
	policyDir = resolveTalonPolicyDir(policyDir)
	before, witnessErr := computeWorkspaceGovernanceStamps(ctx, st.Pool(), tenantID, workspaceID, policyDir)
	contract, err := compileContractUncached(ctx, st.Pool(), tenantID, workspaceID, workspace, policyDir)
	if err != nil {
		return nil, err
	}
	contract.Freshness = "UNVERIFIED"
	if witnessErr != nil {
		contract.FreshnessReason = witnessErr.Error()
	} else if repoDir == "" {
		contract.FreshnessReason = "no evaluated checkout was supplied"
	} else {
		digest, pub, err := checkoutEvidence(ctx, st, tenantID, workspaceID, workspace, repoDir)
		if err != nil {
			contract.Freshness = "INAPPLICABLE"
			contract.FreshnessReason = err.Error()
		} else if after, err := computeWorkspaceGovernanceStamps(ctx, st.Pool(), tenantID, workspaceID, policyDir); err != nil || after != before {
			contract.FreshnessReason = "governance evidence changed or became unavailable during compilation"
		} else if contract.BuildContext == nil || contract.BuildContext.ReceiptHash != pub.BuildContext.ReceiptHash {
			contract.FreshnessReason = "contract receipt does not match the applicable graph"
		} else {
			for i := range contract.ADRGuardrails {
				rule := &contract.ADRGuardrails[i]
				if rule.Provenance == "REPOSITORY_BOUND" && rule.VerificationRevision == pub.RevisionID.String() {
					rule.Status = rule.RecordedStatus
				}
			}
			contract.Freshness = "CURRENT"
			contract.SourceDigest = digest
			contract.RepositoryID = pub.RepositoryID.String()
			contract.GraphRevisionID = pub.RevisionID.String()
			contract.EvidenceIdentity = after.ContractStamp
		}
	}
	contract.Markdown = RenderContractMarkdown(contract)
	return contract, nil
}

// VerifyDocumentationCheckout confirms the graph before interpreting recorded
// documentation as current code relationships.
func VerifyDocumentationCheckout(ctx context.Context, st *store.PostgresStore,
	tenantID, workspaceID uuid.UUID, workspace, repoDir string,
) (uuid.UUID, error) {
	_, publication, err := checkoutEvidence(ctx, st, tenantID, workspaceID, workspace, repoDir)
	return publication.RevisionID, err
}

func checkoutEvidence(ctx context.Context, st *store.PostgresStore, tenantID, workspaceID uuid.UUID,
	workspace, repoDir string,
) (string, store.TalonGraphPublication, error) {
	pub, err := st.ReadTalonGraph(ctx, tenantID, workspaceID)
	if err != nil {
		return "", pub, err
	}
	checkout, err := ResolveCheckout(ctx, repoDir)
	if err != nil {
		return "", pub, err
	}
	active := analyzer.ResolveBuildContext(checkout.Root, "", workspace, nil)
	digest, err := validateGraphApplicability(ctx, st, tenantID, workspaceID, GuardOptions{}, checkout, active, pub)
	if err != nil {
		return "", pub, err
	}
	if err := verifyWorkspaceDocuments(ctx, st, tenantID, workspaceID, pub); err != nil {
		return "", pub, err
	}
	return digest, pub, nil
}

// ReadKnowledgeGraph is a read-only projection of persisted knowledge and
// selected policy rules. Stored entity names are not proved lineage edges.
func ReadKnowledgeGraph(ctx context.Context, st *store.PostgresStore, tenantID, workspaceID uuid.UUID,
	workspace, policyDir, docType, query string, includeFacts bool,
) (map[string]interface{}, error) {
	if st == nil || st.Pool() == nil || tenantID == uuid.Nil || workspaceID == uuid.Nil {
		return nil, fmt.Errorf("scoped workspace database unavailable")
	}
	docType = strings.ToUpper(strings.TrimSpace(docType))
	if docType != "" && docType != "ALL" && docType != "ADR" && docType != "SPEC" && docType != "POLICY" {
		return nil, fmt.Errorf("invalid document type %q", docType)
	}
	release, err := st.LockTalonGraph(ctx, tenantID, workspaceID, false)
	if err != nil {
		return nil, err
	}
	defer release()
	pool := st.Pool()
	var applicableRevision uuid.UUID
	if publication, err := st.ReadTalonGraph(ctx, tenantID, workspaceID); err == nil && publication.Checkout.Root != "" {
		if _, p, err := checkoutEvidence(ctx, st, tenantID, workspaceID, workspace, publication.Checkout.Root); err == nil {
			applicableRevision = p.RevisionID
		}
	}
	policies, _, _, err := policy.LoadRequiredPolicies(ctx, pool, tenantID, workspaceID, policyDir)
	if err != nil {
		return nil, err
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	components := []map[string]interface{}{}
	knownPaths := map[string]string{}
	countByType := map[string]int{"ADR": 0, "SPEC": 0, "POLICY": 0}
	emit := func(kind string, component map[string]interface{}) {
		countByType[kind]++
		if docType == "" || docType == "ALL" || docType == kind {
			components = append(components, component)
		}
	}
	for _, pp := range policies {
		p := pp.Policy
		path := pp.SourcePath
		if path == "" {
			path = p.ID
		} else if rel, err := filepath.Rel(policyDir, path); err == nil && filepath.IsLocal(rel) {
			path = filepath.ToSlash(rel)
		}
		knownPaths["policy:"+path] = "POLICY"
		emit("POLICY", map[string]interface{}{
			"doc_id": "doc:policy:" + p.ID, "doc_type": "POLICY", "doc_title": p.Title,
			"path": path, "modality": p.Then.Decision, "statement": p.Then.Reason,
			"subject": p.Scope.Domain, "predicate": "ENFORCES", "object": p.ID,
			"status": "CONFIGURED", "linked_symbols": []string{},
		})
	}
	rows, err := tx.Query(ctx, `
		SELECT c.id,c.document_title,c.document_path,c.document_type,c.section_title,c.line_start,c.line_end,
		       c.modality,c.subject,c.predicate,c.object,c.raw_statement,c.status,c.verification_graph_revision,
		       v.id,v.repository_id,v.source_revision,v.content_sha256,v.extractor_version
		FROM document_claims c LEFT JOIN governance_document_versions v ON v.id=c.document_version_id
		WHERE c.tenant_id=$1 AND c.workspace_id=$2 ORDER BY c.document_path,c.line_start,c.id`, tenantID, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("read normative knowledge: %w", err)
	}
	for rows.Next() {
		var id uuid.UUID
		var title, path, kind, modality, subject, predicate, object, raw, recorded string
		var section, revision, digest, extractor *string
		var version, repo, verified *uuid.UUID
		var from, to int
		if err := rows.Scan(&id, &title, &path, &kind, &section, &from, &to, &modality, &subject, &predicate, &object, &raw, &recorded, &verified,
			&version, &repo, &revision, &digest, &extractor); err != nil {
			rows.Close()
			return nil, fmt.Errorf("decode normative knowledge: %w", err)
		}
		kind = strings.ToUpper(kind)
		if kind != "ADR" {
			kind = "SPEC"
		}
		knownPaths[path] = kind
		provenance := "UNRESOLVED"
		if version != nil {
			provenance = "REPOSITORY_BOUND"
		}
		status := "UNVERIFIED"
		if version != nil && verified != nil && applicableRevision != uuid.Nil && *verified == applicableRevision {
			status = recorded
		}
		emit(kind, map[string]interface{}{"doc_id": id.String(), "document_id": version, "doc_type": kind, "doc_title": title,
			"path": path, "section": section, "line_start": from, "line_end": to, "modality": modality,
			"subject": subject, "predicate": predicate, "object": object, "statement": raw,
			"status": status, "recorded_status": recorded, "provenance": provenance, "verification_graph_revision": verified,
			"repository_id": repo, "source_revision": revision, "content_sha256": digest, "extractor_version": extractor,
			"linked_symbols": []string{}})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate normative knowledge: %w", err)
	}
	factRows, err := tx.Query(ctx, `
		SELECT document_path FROM document_knowledge WHERE tenant_id=$1 AND workspace_id=$2
		UNION SELECT document_path FROM governance_document_versions
		WHERE tenant_id=$1 AND workspace_id=$2 AND superseded_at IS NULL`, tenantID, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("read knowledge document inventory: %w", err)
	}
	paths, err := pgx.CollectRows(factRows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("decode knowledge document inventory: %w", err)
	}
	for _, path := range paths {
		if _, exists := knownPaths[path]; !exists {
			knownPaths[path] = "FACT"
		}
	}
	var facts []knowledge.DocKnowledgeItem
	if includeFacts {
		facts, err = store.SearchDocumentKnowledge(ctx, tx, tenantID, workspaceID, query, "", 50)
		if err != nil {
			return nil, err
		}
	}
	byType := map[string]int{"ADR": 0, "SPEC": 0, "POLICY": 0, "FACT": 0}
	for _, kind := range knownPaths {
		byType[kind]++
	}
	state := "OBSERVED"
	if len(knownPaths) == 0 {
		state = "EMPTY"
	}
	return map[string]interface{}{
		"workspace": workspace, "tenant_id": tenantID, "workspace_id": workspaceID, "status": state,
		"graph_source_mode": "persisted_knowledge", "total_documents": len(knownPaths),
		"components_count": len(components), "by_doc_type": byType, "components_by_doc_type": countByType,
		"knowledge_count": len(facts), "knowledge_sample_limit": 50, "knowledge_items": facts,
		"tier_counts": map[string]interface{}{"tier_1_documents": len(knownPaths), "tier_2_normative_rules": countByType["ADR"] + countByType["SPEC"],
			"tier_3_active_policies": countByType["POLICY"], "tier_4_governed_ast_symbols": nil},
		"four_tier_edge_counts": nil, "four_tier_edge_count": nil, "edge_count": nil,
		"lineage_status": "UNAVAILABLE", "documents": components, "components": components,
	}, nil
}
