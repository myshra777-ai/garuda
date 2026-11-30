package knowledge

// NonTestCodeSQLForTest exposes the evaluator's test-code filter to tests in
// package knowledge_test.
func NonTestCodeSQLForTest() string { return nonTestCodeSQL }
