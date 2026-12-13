// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

func TestTalonPreEditWithoutStoreFailsClosed(t *testing.T) {
	server := &MCPServer{}
	brief, err := server.handleTalonPreEdit(map[string]interface{}{
		"workspace": "trust-boundary-test",
		"target":    "internal/talon/talon.go",
	})
	if err == nil || brief != nil {
		t.Errorf("pre-edit without a store returned briefing=%+v, err=%v; want no briefing and an explicit error", brief, err)
	}
	if server.oriented {
		t.Error("pre-edit without a store marked the session oriented")
	}
}
