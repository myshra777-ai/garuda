// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"

	"github.com/jackc/pgx/v5"
	"github.com/myshra777-ai/garuda/internal/auth"
)

func (s *PostgresStore) CreateUser(ctx context.Context, user *auth.User) error {
	_, err := s.pool.Exec(ctx,
		"INSERT INTO users (id, email, password_hash, full_name, role, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7)",
		user.ID, user.Email, user.PasswordHash, user.FullName, user.Role, user.CreatedAt, user.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create user: %w", err)
	}
	return nil
}

func (s *PostgresStore) GetUserByEmail(ctx context.Context, email string) (*auth.User, error) {
	var user auth.User
	err := s.pool.QueryRow(ctx,
		"SELECT id, email, password_hash, full_name, role, created_at, updated_at FROM users WHERE lower(email) = lower($1) ORDER BY (email = $1) DESC, created_at ASC LIMIT 1",
		email,
	).Scan(&user.ID, &user.Email, &user.PasswordHash, &user.FullName, &user.Role, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, auth.ErrUserNotFound
		}
		return nil, fmt.Errorf("failed to query user: %w", err)
	}
	return &user, nil
}

// ProvisionLocalOwner binds the installer account to the tenant it initialized.
// Existing accounts require pre-existing owner membership in that tenant.
func (s *PostgresStore) ProvisionLocalOwner(ctx context.Context, tenantID uuid.UUID, email, passwordHash, fullName string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	var tenantRow uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM tenants WHERE id=$1 FOR NO KEY UPDATE`, tenantID).Scan(&tenantRow); err != nil {
		return fmt.Errorf("lock installation tenant: %w", err)
	}
	var userID uuid.UUID
	err = tx.QueryRow(ctx, `SELECT id FROM users WHERE lower(email)=lower($1) FOR UPDATE`, email).Scan(&userID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		var hasOwner bool
		if err := tx.QueryRow(ctx, `
			SELECT owner_user_id IS NOT NULL OR EXISTS (
			    SELECT 1 FROM tenant_members WHERE tenant_id=$1 AND role='owner'
			) FROM tenants WHERE id=$1
		`, tenantID).Scan(&hasOwner); err != nil {
			return err
		}
		if hasOwner {
			return fmt.Errorf("installation tenant already has an owner")
		}
		userID = uuid.New()
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, email, password_hash, full_name, role, account_type, primary_tenant_id, created_at, updated_at)
			VALUES ($1,$2,$3,$4,'owner','tenant_owner',$5,NOW(),NOW())
		`, userID, email, passwordHash, fullName, tenantID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO tenant_members (user_id, tenant_id, role, created_at)
			VALUES ($1,$2,'owner',NOW())
		`, userID, tenantID); err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		// Earlier setup linked the account to this tenant but left its primary tenant elsewhere.
		tag, err := tx.Exec(ctx, `
			UPDATE users SET primary_tenant_id=$2, updated_at=NOW()
			WHERE id=$1 AND EXISTS (
			  SELECT 1 FROM tenant_members WHERE user_id=$1 AND tenant_id=$2 AND role='owner'
			)
		`, userID, tenantID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return fmt.Errorf("existing account is not an owner of the installation tenant")
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE tenants SET owner_user_id=COALESCE(owner_user_id,$2) WHERE id=$1
	`, tenantID, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO workspace_members (user_id, workspace_id, role, created_at)
		SELECT $1, id, 'owner', NOW() FROM workspaces WHERE tenant_id=$2
		ON CONFLICT (user_id, workspace_id) DO NOTHING
	`, userID, tenantID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
