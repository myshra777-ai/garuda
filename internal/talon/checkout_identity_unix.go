//go:build unix

// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package talon

import (
	"fmt"
	"os"
	"syscall"
)

func directoryIdentity(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || stat.Ino == 0 {
		return "", fmt.Errorf("cannot establish filesystem directory identity for %q", path)
	}
	return fmt.Sprintf("%x:%x", stat.Dev, stat.Ino), nil
}
