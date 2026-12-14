.PHONY: test test-root test-ebiten lint fmt

# Cap package concurrency (-p) and within-package test concurrency (-parallel),
# as in the sibling Makefiles. Same assertions, less memory pressure on a
# many-core host. Override when you have RAM to spare:
#   make test TEST_P=4 TEST_PARALLEL=4
#   make test GO_TEST_FLAGS='-count=1'
TEST_P ?= 2
TEST_PARALLEL ?= 2
GO_TEST_FLAGS ?=

# Full local gate, mirroring .github/workflows/ci.yml: root module plus the
# ebiten submodule. The ebiten half needs Linux system headers (libgl1-mesa-dev,
# xorg-dev, libasound2-dev) that CI installs with apt; without them it fails at
# compile time, not in test code. Run `make test-root` alone on such a host.
test: test-root test-ebiten

# Root module, CI job test-root: prove the root module has zero ebiten
# dependency, then vet and race-test it. GOWORK=off keeps the ebiten submodule
# out of the root module graph, exactly as CI runs it.
test-root:
	@if GOWORK=off go list -m all | grep -i ebiten; then \
		echo "root skialess module must not depend on ebiten" >&2; \
		exit 1; \
	fi
	GOWORK=off go vet ./...
	GOWORK=off go test -race -p $(TEST_P) -parallel $(TEST_PARALLEL) $(GO_TEST_FLAGS) ./...

# Ebiten submodule, CI job test-ebiten: vet and test inside ./ebiten. No
# GOWORK=off here, so go.work resolves skialess to the local root module,
# matching CI. No -race, matching CI.
test-ebiten:
	cd ebiten && go vet ./...
	cd ebiten && go test -p $(TEST_P) -parallel $(TEST_PARALLEL) $(GO_TEST_FLAGS) ./...

# Small honest lint gate. This repo has no .golangci.yml, so this runs only
# what already has a configured form: go vet for both modules plus a gofmt
# check over the whole tree. Adding a golangci config is a follow-up decision.
lint:
	GOWORK=off go vet ./...
	cd ebiten && go vet ./...
	@unformatted=$$(gofmt -l .); \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt: unformatted files:" >&2; \
		echo "$$unformatted" >&2; \
		exit 1; \
	fi
	@echo "lint: clean"

# Format the whole tree (gofmt -l . in `lint` walks subdirectories).
fmt:
	gofmt -w .
