//go:build !unix && !windows

// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package talon

import "fmt"

func directoryIdentity(path string) (string, error) {
	return "", fmt.Errorf("checkout filesystem identity is unsupported on this platform: %q", path)
}
