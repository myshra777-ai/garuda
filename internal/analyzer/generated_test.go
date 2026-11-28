// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package analyzer

import "testing"

func TestIsGeneratedPath(t *testing.T) {
	for path, want := range map[string]bool{
		"internal/proto/commonpb/common.pb.go":         true,
		"internal/proto/commonpb/common_vtproto.pb.go": true,
		"api/v1/service.pb.gw.go":                      true,
		"pkg/apis/zz_generated.deepcopy.go":            true,
		"server/polar/proto/events_pb2.py":             true,
		"web/src/__generated__/graphql.ts":             true,
		"internal/storage/dal/batch.go":                false,
		"server/polar/order/service.py":                false,
		"cmd/generate.go":                              false,
		"":                                             false,
	} {
		if got := IsGeneratedPath(path); got != want {
			t.Errorf("IsGeneratedPath(%q) = %v, want %v", path, got, want)
		}
	}
}
