# -----------------------------------------------------------------------------
# Build, Release Matrix & Benchmark Targets
# -----------------------------------------------------------------------------
.PHONY: build release-matrix test benchmark benchmark-strict benchmark-record talon-init talon-guard

# Go's automatic VCS build stamping does not work from a linked git worktree (confirmed
# 2026-12-11; see docs/benchmarks/V2_VALIDATION_LEDGER.md) and these targets are exactly
# where a worktree build is most likely, so provenance is always injected explicitly
# rather than left to chance. GIT_DIRTY fails closed: any error determining the actual
# working-tree state reports "true" (modified/unverified), never a false "false" (clean).
GIT_COMMIT := $(shell git rev-parse HEAD 2>/dev/null)
GIT_COMMIT_TIME := $(shell git show -s --format=%cI HEAD 2>/dev/null)
GIT_DIRTY := $(shell out=$$(git status --porcelain 2>&1); st=$$?; if [ "$$st" -ne 0 ]; then echo true; elif [ -n "$$out" ]; then echo true; else echo false; fi)
BUILDINFO_PKG := github.com/myshra777-ai/garuda/internal/buildinfo
BUILDINFO_LDFLAGS := -X '$(BUILDINFO_PKG).sourceCommit=$(GIT_COMMIT)' -X '$(BUILDINFO_PKG).sourceCommitTime=$(GIT_COMMIT_TIME)' -X '$(BUILDINFO_PKG).sourceModified=$(GIT_DIRTY)'

build:
	mkdir -p bin
	CGO_ENABLED=0 go build -ldflags "$(BUILDINFO_LDFLAGS)" -o bin/ ./cmd/garuda ./cmd/garuda-api ./cmd/garuda-mcp ./cmd/garuda-talon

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
