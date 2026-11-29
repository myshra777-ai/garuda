// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

// Package memlimit gives Garuda processes a soft memory limit sized to the
// machine, so analysing a large repository on a small laptop makes the Go
// garbage collector work harder instead of growing until the operating
// system's out-of-memory handler stops the process.
//
// On an 8 GB laptop, analysing openmeterio/openmeter (2,803 Go files)
// peaked at 2.2 GB and was stopped by systemd-oomd; with a 1.4 GiB limit
// the same analysis completed.
package memlimit

import (
	"bufio"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
)

const (
	minLimit = 1 << 30 // 1 GiB
	fraction = 4       // a quarter of physical memory
)

// Apply sets the soft memory limit to a quarter of physical memory (at least
// 1 GiB) unless GOMEMLIMIT is set, in which case the Go runtime has already
// applied it. It returns the limit in bytes, or 0 when it left the runtime
// default in place.
func Apply() int64 {
	if strings.TrimSpace(os.Getenv("GOMEMLIMIT")) != "" {
		return 0
	}
	total := totalMemory()
	if total <= 0 {
		return 0
	}
	limit := Limit(total)
	debug.SetMemoryLimit(limit)
	return limit
}

// Limit returns the soft limit Apply would use for a machine with total
// bytes of physical memory.
func Limit(total int64) int64 {
	limit := total / fraction
	if limit < minLimit {
		limit = minLimit
	}
	return limit
}

// totalMemory reads MemTotal from /proc/meminfo (Linux). Elsewhere it
// returns 0 and the runtime default stays.
func totalMemory() int64 {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 2 && fields[0] == "MemTotal:" {
			kb, err := strconv.ParseInt(fields[1], 10, 64)
			if err != nil {
				return 0
			}
			return kb * 1024
		}
	}
	return 0
}
