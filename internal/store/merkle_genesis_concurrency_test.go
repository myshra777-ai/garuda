// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/myshra777-ai/garuda/internal/merkle"
)

// The first root lookup in each transaction must observe ErrNoRows before
// either can insert. All subsequent operations use the real PostgreSQL tx.
type genesisRaceBarrier struct {
	arrived atomic.Int32
	ready   chan struct{}
}

type genesisRaceTx struct {
	pgx.Tx
	barrier *genesisRaceBarrier
	first   bool
}

func (tx *genesisRaceTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	row := tx.Tx.QueryRow(ctx, sql, args...)
	if !tx.first {
		return row
	}
	tx.first = false
	return &genesisRaceRow{Row: row, ctx: ctx, barrier: tx.barrier}
}

type genesisRaceRow struct {
	pgx.Row
	ctx     context.Context
	barrier *genesisRaceBarrier
}

func (r *genesisRaceRow) Scan(dest ...any) error {
	err := r.Row.Scan(dest...)
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("expected fresh tenant root to be absent; got %v", err)
	}
	if r.barrier.arrived.Add(1) == 2 {
		close(r.barrier.ready)
	}
	select {
	case <-r.barrier.ready:
		return err
	case <-r.ctx.Done():
		return r.ctx.Err()
	}
}

func TestAppendLeafAndSeal_ConcurrentGenesis(t *testing.T) {
	s, cleanup := testDB(t)
	defer cleanup()
	tenantID := uuid.New()
	defer cleanupTenant(t, s, tenantID)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	barrier := &genesisRaceBarrier{ready: make(chan struct{})}
	type outcome struct {
		res *V1WriteResult
		err error
	}
	out := make(chan outcome, 2)
	for _, tier := range []int{TierStatic, TierRuntime} {
		go func(tier int) {
			leaf := leafFromSeed(fmt.Sprintf("concurrent-genesis-tier-%d", tier))
			tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
			if err != nil {
				out <- outcome{err: err}
				return
			}
			defer func() { _ = tx.Rollback(ctx) }()
			wrapped := &genesisRaceTx{Tx: tx, barrier: barrier, first: true}
			res, err := AppendLeafAndSealTx(ctx, wrapped, tenantID, tier, leaf)
			if err == nil {
				err = tx.Commit(ctx)
			}
			if err != nil {
				_ = tx.Rollback(ctx)
			}
			out <- outcome{res: res, err: err}
		}(tier)
	}

	a, b := <-out, <-out
	if a.err != nil || b.err != nil {
		t.Fatalf("concurrent first appends failed: %v; %v", a.err, b.err)
	}
	first, second := a.res, b.res
	if first == nil || second == nil {
		t.Fatal("successful append returned nil result")
	}
	if first.EpochHeight > second.EpochHeight {
		first, second = second, first
	}
	if first.EpochHeight != 1 || second.EpochHeight != 2 {
		t.Fatalf("expected consecutive heights 1, 2; got %d, %d", first.EpochHeight, second.EpochHeight)
	}
	genesis, err := hex.DecodeString(merkle.GenesisRootHex(tenantID))
	if err != nil || !bytes.Equal(first.ParentRoot, genesis) {
		t.Fatal("first append does not extend tenant genesis")
	}
	if !bytes.Equal(second.ParentRoot, first.EpochRoot) {
		t.Fatal("second append does not extend the first committed epoch")
	}
	if first.Tier == second.Tier {
		t.Fatal("expected one append per tier")
	}
	for _, res := range []*V1WriteResult{first, second} {
		ok, err := VerifyV1Proof(res.LeafHash, EncodeV1Proof(res))
		if err != nil || !ok {
			t.Fatalf("proof at height %d: ok=%t err=%v", res.EpochHeight, ok, err)
		}
		var storedHash string
		if err := s.pool.QueryRow(ctx, `SELECT leaf_hash FROM merkle_epoch_leaves
			WHERE tenant_id=$1 AND epoch_height=$2 AND tier=$3 AND leaf_index=0`,
			tenantID, res.EpochHeight, res.Tier).Scan(&storedHash); err != nil || storedHash != hex.EncodeToString(res.LeafHash) {
			t.Fatalf("persisted leaf at height %d: hash=%q err=%v", res.EpochHeight, storedHash, err)
		}
	}
	var height int64
	var root string
	if err := s.pool.QueryRow(ctx, `SELECT block_height, root_hash FROM merkle_roots WHERE tenant_id=$1`, tenantID).Scan(&height, &root); err != nil {
		t.Fatal(err)
	}
	if height != 2 || root != hex.EncodeToString(second.EpochRoot) {
		t.Fatalf("unexpected persisted head: height=%d root=%s", height, root)
	}
	var count int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM merkle_epoch_leaves WHERE tenant_id=$1`, tenantID).Scan(&count); err != nil || count != 2 {
		t.Fatalf("expected exactly two persisted leaves: count=%d err=%v", count, err)
	}
}
