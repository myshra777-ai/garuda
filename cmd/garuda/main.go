// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"

	"github.com/myshra777-ai/garuda/internal/memlimit"
)

func main() {
	// Large repositories on small machines: collect harder instead of being
	// stopped by the OS out-of-memory handler. GOMEMLIMIT overrides.
	memlimit.Apply()
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
