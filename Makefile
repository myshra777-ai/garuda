# -----------------------------------------------------------------------------
# Build, Release Matrix & Benchmark Targets
# -----------------------------------------------------------------------------
.PHONY: build release-matrix test benchmark benchmark-strict benchmark-record talon-init talon-guard

build:
	mkdir -p bin
	CGO_ENABLED=0 go build -o bin/ ./cmd/garuda ./cmd/garuda-api ./cmd/garuda-mcp ./cmd/garuda-talon

release-matrix:
	chmod +x scripts/build_release_matrix.sh
	./scripts/build_release_matrix.sh dist

# Runs against an isolated, disposable database instead of whatever DATABASE_URL the
# caller's shell happens to have exported (see scripts/run_tests_isolated.sh — several
# integration tests write directly to DATABASE_URL with no isolation of their own).
test:
	chmod +x scripts/run_tests_isolated.sh
	./scripts/run_tests_isolated.sh -v -race ./internal/... ./cmd/...

talon-init: build
	./bin/garuda talon init .

talon-guard: build
	./bin/garuda talon guard . --fail-on-block

benchmark:
	go run scripts/run_benchmarks.go

benchmark-strict:
	go run scripts/run_benchmarks.go --strict

benchmark-record:
	go run scripts/run_benchmarks.go --record-baseline
