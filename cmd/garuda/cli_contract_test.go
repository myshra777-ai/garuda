// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/myshra777-ai/garuda/internal/talon"
)

// Every command in the CLI contract written for AI agents must exist, with
// the flags it shows, so an agent following it never hits an unknown flag.
func TestCLIContractCommandsExist(t *testing.T) {
	contract := talon.RenderCLIContract("acme")
	checked := 0
	for _, line := range strings.Split(contract, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "garuda ") {
			continue
		}
		if i := strings.Index(line, "#"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		fields := strings.Fields(line)[1:]
		cmd, rest, err := rootCmd.Find(fields)
		if err != nil || cmd == rootCmd {
			t.Errorf("%q: command not found (%v)", line, err)
			continue
		}
		for _, a := range rest {
			if !strings.HasPrefix(a, "--") {
				continue
			}
			name := strings.SplitN(strings.TrimPrefix(a, "--"), "=", 2)[0]
			if cmd.Flags().Lookup(name) == nil && cmd.InheritedFlags().Lookup(name) == nil {
				t.Errorf("%q: %s has no --%s flag", line, cmd.CommandPath(), name)
			}
		}
		checked++
	}
	if checked < 7 {
		t.Fatalf("only %d commands found in the contract", checked)
	}
	if strings.Contains(contract, "{{WORKSPACE}}") || !strings.Contains(contract, "--workspace acme") {
		t.Error("workspace not filled in")
	}
}
