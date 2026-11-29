// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package memlimit

import "testing"

func TestLimit(t *testing.T) {
	const gib = int64(1) << 30
	for total, want := range map[int64]int64{
		8 * gib:  2 * gib,
		16 * gib: 4 * gib,
		2 * gib:  gib, // never below 1 GiB
	} {
		if got := Limit(total); got != want {
			t.Errorf("Limit(%d GiB) = %d, want %d", total/gib, got, want)
		}
	}
}

func TestApplyRespectsGOMEMLIMIT(t *testing.T) {
	t.Setenv("GOMEMLIMIT", "1400MiB")
	if got := Apply(); got != 0 {
		t.Errorf("Apply() = %d with GOMEMLIMIT set, want 0", got)
	}
}
