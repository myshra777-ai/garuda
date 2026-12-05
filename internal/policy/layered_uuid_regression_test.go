// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestLayeredPolicyDoesNotFalsePositiveOnUUID(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "policies", "layered.yaml"))
	if err != nil {
		t.Fatalf("read layered.yaml: %v", err)
	}
	var pattern string
	for _, ln := range strings.Split(string(raw), "\n") {
		tr := strings.TrimSpace(ln)
		if strings.HasPrefix(tr, "to_name_pattern:") {
			pattern = strings.Trim(strings.TrimSpace(strings.TrimPrefix(tr, "to_name_pattern:")), `"`)
			break
		}
	}
	if pattern == "" {
		t.Fatal("to_name_pattern not found in policies/layered.yaml")
	}
	re := regexp.MustCompile(pattern)
	for _, safe := range []string{"uuid", "github.com/google/uuid", "internal/guid", "internal/builder"} {
		if re.MatchString(safe) {
			t.Errorf("layered policy false-positived on safe import %q with pattern %q", safe, pattern)
		}
	}
	for _, bad := range []string{"internal/api", "internal/handler", "internal/ui", "internal/payment", "pkg/transport/http"} {
		if !re.MatchString(bad) {
			t.Errorf("layered policy missed upward import %q with pattern %q", bad, pattern)
		}
	}
}
