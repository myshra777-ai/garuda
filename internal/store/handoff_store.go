// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/myshra777-ai/garuda/internal/types"
)

// ============================================================
// Handoff Request & Response Types
// ============================================================

type HandoffRequest struct {
	TenantID       uuid.UUID   `json:"tenant_id"`
	TaskID         uuid.UUID   `json:"task_id"`
	SourceAgentID  uuid.UUID   `json:"source_agent_id"`
	TargetAgentID  uuid.UUID   `json:"target_agent_id"`
	Reason         string      `json:"reason,omitempty"`
	CheckpointData interface{} `json:"checkpoint_data"` // serializable context
}

type HandoffResponse struct {
	HandoffID    uuid.UUID `json:"handoff_id"`
	CheckpointID uuid.UUID `json:"checkpoint_id"`
	TaskID       uuid.UUID `json:"task_id"`
	Status       string    `json:"status"`
}

// Precondition errors returned by ExecuteHandoffTransaction. These
// are the failures a caller can act on — "target agent is offline,
// try a different target" versus "source does not own this task,
// fix the arguments." They are typed so the HTTP and MCP handlers
// can surface them to clients without also surfacing internal
// wrapped errors that carry schema details.
var (
	ErrSourceTransitioning = errors.New("source agent is already in transition")
	ErrTargetOffline       = errors.New("target agent is offline")
	ErrSourceDoesNotOwn    = errors.New("source agent does not own this task")
	ErrUnauthorizedResume  = errors.New("agent is not authorized to resume this checkpoint")
)

// ============================================================
// Handoff Store Methods
// ============================================================

// ExecuteHandoffTransaction performs an atomic, crash‑safe handoff.
func (s *PostgresStore) ExecuteHandoffTransaction(ctx context.Context, req *HandoffRequest) (*HandoffResponse, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel: pgx.Serializable,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	// 1. Lock and validate source agent
	sourceAgent, err := s.lockAgent(ctx, tx, req.SourceAgentID, req.TenantID)
	if err != nil {
		return nil, err
	}
	if sourceAgent.Status == "transitioning" {
		return nil, ErrSourceTransitioning
	}

	// 2. Lock and validate target agent
	targetAgent, err := s.lockAgent(ctx, tx, req.TargetAgentID, req.TenantID)
	if err != nil {
		return nil, err
	}
	if targetAgent.Status == "offline" {
		return nil, ErrTargetOffline
	}

	// 3. Lock and validate task
	task, err := s.lockTask(ctx, tx, req.TaskID, req.TenantID)
	if err != nil {
		return nil, err
	}
	if task.OwnerAgentID == nil || *task.OwnerAgentID != req.SourceAgentID {
		return nil, ErrSourceDoesNotOwn
	}

	// 4. Mark source agent as transitioning (prevents concurrent handoffs)
	if err := s.updateAgentStatus(ctx, tx, req.SourceAgentID, req.TenantID, "transitioning"); err != nil {
		return nil, err
	}

	// 5. Serialize checkpoint data
	checkpointDataJSON, err := json.Marshal(req.CheckpointData)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal checkpoint data: %w", err)
	}

	// 6. Generate IDs up front. handoffID is generated here, not at
	//    step 7, so the checkpoint can carry a name unique to this
	//    handoff. Without it, the INSERT takes the schema default
	//    'manual_checkpoint', and the unique constraint on
	//    (tenant_id, checkpoint_name) fires on the second handoff in
	//    the same tenant, regardless of which task is being handed off.
	checkpointID := uuid.New()
	handoffID := uuid.New()
	checkpointName := "handoff_" + handoffID.String()

	checkpointQuery := `
		INSERT INTO agent_checkpoints (id, tenant_id, task_id, agent_id, checkpoint_name, checkpoint_data, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, 'active', NOW(), NOW())
	`
	if _, err := tx.Exec(ctx, checkpointQuery,
		checkpointID, req.TenantID, req.TaskID, req.SourceAgentID.String(),
		checkpointName, checkpointDataJSON,
	); err != nil {
		return nil, fmt.Errorf("failed to create checkpoint: %w", err)
	}

	// 7. Create handoff record (status = 'in_progress')
	handoffQuery := `
		INSERT INTO handoffs (id, tenant_id, task_id, source_agent_id, target_agent_id, checkpoint_id, reason, status, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'in_progress', NOW())
	`
	if _, err := tx.Exec(ctx, handoffQuery,
		handoffID, req.TenantID, req.TaskID, req.SourceAgentID,
		req.TargetAgentID, checkpointID, req.Reason,
	); err != nil {
		return nil, fmt.Errorf("failed to create handoff record: %w", err)
	}

	// 8. Update task ownership to target agent
	taskUpdateQuery := `
		UPDATE tasks
		SET owner_agent_id = $1, updated_at = NOW(), version = version + 1
		WHERE id = $2 AND tenant_id = $3
	`
	if _, err := tx.Exec(ctx, taskUpdateQuery, req.TargetAgentID, req.TaskID, req.TenantID); err != nil {
		return nil, fmt.Errorf("failed to update task ownership: %w", err)
	}
	// A handoff transfers ownership of one task from one agent to
	// another. It does not create a second task. The lineage_edges
	// table records task-to-task relationships (source_task_id and
	// target_task_id must differ — the no_self_loop constraint
	// enforces this). A handoff has no second task to point at, so no
	// lineage edge is written. The handoff is recorded in the handoffs
	// table, which is the authoritative record of the transfer.
	// 9. Update source agent status to 'paused'
	if err := s.updateAgentStatus(ctx, tx, req.SourceAgentID, req.TenantID, "paused"); err != nil {
		return nil, err
	}

	// 10. Update target agent status to 'working'
	if err := s.updateAgentStatus(ctx, tx, req.TargetAgentID, req.TenantID, "working"); err != nil {
		return nil, err
	}

	// 11. Mark handoff as completed
	completeQuery := `
		UPDATE handoffs SET status = 'completed', completed_at = NOW()
		WHERE id = $1 AND tenant_id = $2
	`
	if _, err := tx.Exec(ctx, completeQuery, handoffID, req.TenantID); err != nil {
		return nil, fmt.Errorf("failed to complete handoff: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit handoff transaction: %w", err)
	}

	return &HandoffResponse{
		HandoffID:    handoffID,
		CheckpointID: checkpointID,
		TaskID:       req.TaskID,
		Status:       "completed",
	}, nil
}

// authorizeCheckpointQuerier checks within an existing tx or pool whether agentID
// is permitted to resume an active checkpoint row (handoff target, current task
// owner, or standalone checkpoint creator when no handoff/task owner exists).
func authorizeCheckpoint(
	ctx context.Context,
	q interface {
		QueryRow(context.Context, string, ...interface{}) pgx.Row
	},
	tenantID, agentID, checkpointID uuid.UUID,
	taskID *uuid.UUID,
	cpAgentStr string,
) (bool, error) {
	if taskID != nil && *taskID != uuid.Nil {
		var handoffTargetID uuid.UUID
		if err := q.QueryRow(ctx, `
			SELECT target_agent_id
			FROM handoffs
			WHERE checkpoint_id = $1 AND tenant_id = $2
			ORDER BY created_at DESC LIMIT 1
		`, checkpointID, tenantID).Scan(&handoffTargetID); err == nil {
			return handoffTargetID == agentID, nil
		}

		var ownerAgentID *uuid.UUID
		if err := q.QueryRow(ctx, `
			SELECT owner_agent_id
			FROM tasks
			WHERE id = $1 AND tenant_id = $2
		`, *taskID, tenantID).Scan(&ownerAgentID); err == nil && ownerAgentID != nil {
			return *ownerAgentID == agentID, nil
		}
	}

	if trimmed := strings.TrimSpace(cpAgentStr); trimmed != "" {
		return strings.EqualFold(trimmed, agentID.String()), nil
	}
	return false, nil
}

// InspectActiveCheckpoint verifies that an active checkpoint exists and that agentID
// is authorized to resume it, returning its unmarshaled payload without consuming
// the checkpoint row (used for pre-resume staleness/completeness checks).
func (s *PostgresStore) InspectActiveCheckpoint(ctx context.Context, tenantID, agentID, checkpointID uuid.UUID) (interface{}, error) {
	var jsonStr string
	var taskID *uuid.UUID
	var cpAgentStr string
	err := s.pool.QueryRow(ctx, `
		SELECT checkpoint_data::text, task_id, COALESCE(agent_id, '')
		FROM agent_checkpoints
		WHERE id = $1 AND tenant_id = $2 AND status = 'active'
	`, checkpointID, tenantID).Scan(&jsonStr, &taskID, &cpAgentStr)
	if err != nil {
		return nil, fmt.Errorf("checkpoint not found: %w", err)
	}
	ok, authErr := authorizeCheckpoint(ctx, s.pool, tenantID, agentID, checkpointID, taskID, cpAgentStr)
	if authErr != nil {
		return nil, authErr
	}
	if !ok {
		return nil, fmt.Errorf("%w: agent %s cannot resume checkpoint %s", ErrUnauthorizedResume, agentID, checkpointID)
	}
	var state interface{}
	if len(jsonStr) > 0 {
		if err := json.Unmarshal([]byte(jsonStr), &state); err != nil {
			return nil, fmt.Errorf("failed to unmarshal checkpoint data: %w", err)
		}
	}
	return state, nil
}

// ============================================================
// Resume Agent from Checkpoint
// ============================================================

func (s *PostgresStore) ResumeAgent(ctx context.Context, tenantID, agentID, checkpointID uuid.UUID) (interface{}, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel: pgx.Serializable,
	})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// 1. Lock agent
	_, err = s.lockAgent(ctx, tx, agentID, tenantID)
	if err != nil {
		return nil, err
	}

	// 2. Fetch active checkpoint safely as text from jsonb with FOR UPDATE lock
	var jsonStr string
	var taskID *uuid.UUID
	var cpAgentStr string
	checkpointQuery := `
		SELECT checkpoint_data::text, task_id, COALESCE(agent_id, '')
		FROM agent_checkpoints
		WHERE id = $1 AND tenant_id = $2 AND status = 'active'
		FOR UPDATE
	`
	err = tx.QueryRow(ctx, checkpointQuery, checkpointID, tenantID).Scan(&jsonStr, &taskID, &cpAgentStr)
	if err != nil {
		return nil, fmt.Errorf("checkpoint not found: %w", err)
	}

	// 3. Enforce authenticated ownership / authorized handoff transferee before consuming
	ok, authErr := authorizeCheckpoint(ctx, tx, tenantID, agentID, checkpointID, taskID, cpAgentStr)
	if authErr != nil {
		return nil, authErr
	}
	if !ok {
		return nil, fmt.Errorf("%w: agent %s cannot resume checkpoint %s", ErrUnauthorizedResume, agentID, checkpointID)
	}

	// 4. Unmarshal checkpoint data
	var restoredState interface{}
	if len(jsonStr) > 0 {
		if err := json.Unmarshal([]byte(jsonStr), &restoredState); err != nil {
			return nil, fmt.Errorf("failed to unmarshal checkpoint data: %w", err)
		}
	}

	// 5. Mark checkpoint as restored
	restoreQuery := `
		UPDATE agent_checkpoints SET status = 'restored', updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2
	`
	if _, err := tx.Exec(ctx, restoreQuery, checkpointID, tenantID); err != nil {
		return nil, err
	}

	// 6. Update agent status to 'working'
	if err := s.updateAgentStatus(ctx, tx, agentID, tenantID, "working"); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return restoredState, nil
}

// ============================================================
// Lineage DAG Query with Cycle & Depth Protection
// ============================================================

func (s *PostgresStore) GetLineageDAG(ctx context.Context, tenantID, taskID uuid.UUID) ([]types.LineageEdge, error) {
	query := `
		WITH RECURSIVE lineage_dag AS (
			-- Anchor: start from the given task
			SELECT 
				e.source_task_id,
				e.target_task_id,
				e.edge_type,
				e.handoff_id,
				1 AS depth,
				ARRAY[e.source_task_id] AS path
			FROM lineage_edges e
			WHERE e.source_task_id = $1 AND e.tenant_id = $2

			UNION ALL

			-- Recursive: traverse downstream
			SELECT 
				e.source_task_id,
				e.target_task_id,
				e.edge_type,
				e.handoff_id,
				d.depth + 1,
				d.path || e.source_task_id
			FROM lineage_edges e
			JOIN lineage_dag d ON e.source_task_id = d.target_task_id
			WHERE e.tenant_id = $2
			  AND NOT (e.source_task_id = ANY(d.path)) -- Cycle Guard
			  AND d.depth < 25                          -- Depth Guard
		)
		SELECT source_task_id, target_task_id, edge_type, handoff_id, depth
		FROM lineage_dag
		ORDER BY depth
	`

	rows, err := s.pool.Query(ctx, query, taskID, tenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to query lineage DAG: %w", err)
	}
	defer rows.Close()

	var edges []types.LineageEdge
	for rows.Next() {
		var e types.LineageEdge
		var handoffID *uuid.UUID

		if err := rows.Scan(&e.SourceTaskID, &e.TargetTaskID, &e.EdgeType, &handoffID, &e.Depth); err != nil {
			return nil, err
		}
		if handoffID != nil {
			e.HandoffID = handoffID
		}
		edges = append(edges, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return edges, nil
}

// ============================================================
// Private Helpers
// ============================================================

func (s *PostgresStore) lockAgent(ctx context.Context, tx pgx.Tx, agentID, tenantID uuid.UUID) (*types.Agent, error) {
	query := `
		SELECT id, tenant_id, name, model_type, session_id, status, current_task_id, last_heartbeat, metadata
		FROM agents
		WHERE id = $1 AND tenant_id = $2
		FOR UPDATE
	`
	var a types.Agent
	err := tx.QueryRow(ctx, query, agentID, tenantID).Scan(
		&a.ID, &a.TenantID, &a.Name, &a.ModelType, &a.SessionID,
		&a.Status, &a.CurrentTaskID, &a.LastHeartbeat, &a.Metadata,
	)
	if err != nil {
		return nil, fmt.Errorf("agent %s not found: %w", agentID, err)
	}
	return &a, nil
}

func (s *PostgresStore) lockTask(ctx context.Context, tx pgx.Tx, taskID, tenantID uuid.UUID) (*types.Task, error) {
	query := `
		SELECT id, tenant_id, title, description, status, priority,
		       owner_agent_id, parent_task_id, scope_domain, scope_system,
		       version, created_at, updated_at, completed_at
		FROM tasks
		WHERE id = $1 AND tenant_id = $2
		FOR UPDATE
	`
	var t types.Task
	err := tx.QueryRow(ctx, query, taskID, tenantID).Scan(
		&t.ID, &t.TenantID, &t.Title, &t.Description, &t.Status,
		&t.Priority, &t.OwnerAgentID, &t.ParentTaskID, &t.ScopeDomain,
		&t.ScopeSystem, &t.Version, &t.CreatedAt, &t.UpdatedAt, &t.CompletedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("task %s not found: %w", taskID, err)
	}
	return &t, nil
}

func (s *PostgresStore) updateAgentStatus(ctx context.Context, tx pgx.Tx, agentID, tenantID uuid.UUID, status string) error {
	query := `
		UPDATE agents SET status = $1, updated_at = NOW()
		WHERE id = $2 AND tenant_id = $3
	`
	_, err := tx.Exec(ctx, query, status, agentID, tenantID)
	return err
}

// ListHandoffsByScope returns handoffs linked to tasks in a given scope.
func (s *PostgresStore) ListHandoffsByScope(ctx context.Context, tenantID uuid.UUID, domain, system string) ([]*types.HandoffRecord, error) {
	query := `
		SELECT h.id, h.tenant_id, h.task_id, h.source_agent_id, h.target_agent_id,
		       h.reason, h.status, h.created_at, h.completed_at
		FROM handoffs h
		JOIN tasks t ON h.task_id = t.id
		WHERE h.tenant_id = $1 AND t.scope_domain = $2 AND t.scope_system = $3
		ORDER BY h.created_at DESC
	`
	rows, err := s.pool.Query(ctx, query, tenantID, domain, system)
	if err != nil {
		return nil, fmt.Errorf("failed to list handoffs: %w", err)
	}
	defer rows.Close()

	var handoffs []*types.HandoffRecord
	for rows.Next() {
		var h types.HandoffRecord
		err := rows.Scan(&h.ID, &h.TenantID, &h.TaskID, &h.SourceAgentID, &h.TargetAgentID,
			&h.Reason, &h.Status, &h.CreatedAt, &h.CompletedAt)
		if err != nil {
			return nil, fmt.Errorf("failed to scan handoff: %w", err)
		}
		handoffs = append(handoffs, &h)
	}
	return handoffs, nil
}
