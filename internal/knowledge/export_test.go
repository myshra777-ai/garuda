// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package knowledge

// NonTestCodeSQLForTest exposes the evaluator's test-code filter to tests in
// package knowledge_test.
func NonTestCodeSQLForTest() string { return nonTestCodeSQL }
