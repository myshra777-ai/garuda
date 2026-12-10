// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package impact

import "math"

// nextChainCap returns the capacity for a traversal chain grown by one
// element, rejecting lengths at the edge of the platform int range so the
// make(..., n, cap) call in growChain can never overflow. BFS depth is
// already bounded by *Config.MaxDepth in practice, but static analysis
// (CodeQL go/allocation-size-overflow) cannot see that runtime invariant,
// so the bound is made explicit and independently verifiable here.
func nextChainCap(n int) (int, bool) {
	if n < 0 || n > math.MaxInt-1 {
		return 0, false
	}
	return n + 1, true
}

// growChain returns a copy of chain with name appended, growing capacity by
// exactly one element. ok is false if chain is already at the maximum safe
// length, in which case the caller should drop the traversal edge rather
// than extend it.
func growChain(chain []string, name string) (grown []string, ok bool) {
	cap, ok := nextChainCap(len(chain))
	if !ok {
		return nil, false
	}
	next := make([]string, len(chain), cap)
	copy(next, chain)
	return append(next, name), true
}
