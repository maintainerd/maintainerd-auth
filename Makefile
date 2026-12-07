APP_NAME := auth
MAIN := cmd/server/main.go
PROTO_SRC := proto
PROTO_OUT := api/gen
# Codegen plugin versions; `make proto-check` fails if the committed stubs drift.
BUF_VERSION := v1.59.0
PROTOC_GEN_GO_VERSION := v1.36.12
PROTOC_GEN_GO_GRPC_VERSION := v1.6.2
PROTO_BREAKING_AGAINST ?= ../.git\#branch=origin/main,subdir=proto

.PHONY: run build clean proto proto-tools proto-check api-smoke proto-lint proto-breaking proto-clean tidy test test-cover test-race test-integration test-e2e fuzz-smoke mutation mutation-operators vet staticcheck lint setup-hooks licenses test-load-plans conformance

# Run the main application
run:
	go run $(MAIN)

# Build the binary
build:
	go build -o bin/$(APP_NAME) $(MAIN)

# Clean build artifacts
clean:
	rm -rf bin

# Generate Go code from .proto definitions
proto:
	@echo "Generating Go gRPC code from proto files..."
	@mkdir -p $(PROTO_OUT)
	cd $(PROTO_SRC) && buf generate --template buf.gen.yaml .

proto-tools:
	go install github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION)
	go install google.golang.org/protobuf/cmd/protoc-gen-go@$(PROTOC_GEN_GO_VERSION)
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@$(PROTOC_GEN_GO_GRPC_VERSION)

# Regenerate and fail if the committed stubs in api/ differ (ECO-040).
proto-check: proto
	git diff --exit-code --stat -- $(PROTO_OUT)
	@test -z "$$(git ls-files --others --exclude-standard -- $(PROTO_OUT))" || { echo "untracked generated files:"; git ls-files --others --exclude-standard -- $(PROTO_OUT); exit 1; }
	cd api && go vet ./...

# Build a SetupServiceClient from a scratch module outside this one, the way
# core consumes the stubs (ECO-040). API_SMOKE_VERSION=api/vX.Y.Z checks a tag.
api-smoke:
	./scripts/api-smoke.sh $(API_SMOKE_VERSION)

proto-lint:
	cd $(PROTO_SRC) && buf lint .

proto-breaking:
	cd $(PROTO_SRC) && buf breaking . --against '$(PROTO_BREAKING_AGAINST)'

# Clean generated proto files
proto-clean:
	@echo "Cleaning generated proto files..."
	@rm -rf $(PROTO_OUT)

# Tidy up dependencies
tidy:
	go mod tidy

# Run all unit tests
test:
	go test ./... -count=1

# Run all unit tests with race detector
test-race:
	go test ./... -count=1 -race

# Integration tier: real Postgres 17 + Redis 7 via testcontainers (needs Docker).
test-integration:
	go test -tags integration -p 1 -count=1 -race -timeout=15m ./tests/integration/...

# E2E tier (tests/e2e): RP, hosted-login and machine flows against the real
# routers on the same Postgres + Redis harness (needs Docker).
test-e2e:
	go test -tags e2e -p 1 -count=1 -race -timeout=35m ./tests/e2e/...

# Load tier: ~1M users on the real migrations; EXPLAIN (ANALYZE) of the hot
# repository queries must use their indexes and never seq-scan a big table
# (DAT-011). Needs Docker; LOAD_USERS overrides the size.
test-load-plans:
	go test -tags load -count=1 -timeout=60m -run TestHotPathPlans -v ./tests/load/

# OpenID Foundation conformance suite against the release image (TST-016).
# Needs Docker; see docs/operations/conformance.md.
conformance:
	./tests/conformance/run.sh

# Fuzz every security parser briefly, one target at a time (TST-019). The
# nightly workflow runs each for 10 minutes; FUZZTIME overrides the budget.
FUZZTIME ?= 20s
FUZZ_TARGETS := \
	FuzzMRNParse:./internal/platform/mrn \
	FuzzRedirectMatch:./internal/client \
	FuzzValidateRegisteredRedirectURI:./internal/client \
	FuzzNormalizeOrigin:./internal/client \
	FuzzValidateJWT:./internal/platform/jwt \
	FuzzSAMLResponse:./internal/idp \
	FuzzScopeParse:./internal/oauth \
	FuzzDPoPProof:./internal/platform/dpop \
	FuzzSignedURL:./internal/platform/signedurl \
	FuzzPKCEVerifier:./internal/platform/crypto \
	FuzzWildcardMatch:./internal/iam \
	FuzzSafeDial:./internal/platform/security
fuzz-smoke:
	@set -e; for tp in $(FUZZ_TARGETS); do \
		t=$${tp%%:*}; p=$${tp#*:}; echo "== $$t ($$p)"; \
		go test -run='^$$' -fuzz="^$$t$$" -fuzztime=$(FUZZTIME) $$p; \
	done

# Curated security-guard mutants (TST-020): each must fail its package's tests.
mutation:
	python3 scripts/mutation_guards.py

# Operator mutation testing of one or more packages against the baseline
# (TST-020): make mutation-operators PKGS=./internal/platform/dpop
mutation-operators:
	go run ./scripts/mutate -gate docs/testing/mutation-baseline.md $(PKGS)

vet:
	go vet ./...
	go vet -tags integration,e2e ./tests/...

staticcheck:
	go install honnef.co/go/tools/cmd/staticcheck@v0.7.0
	staticcheck ./...

lint: vet staticcheck

# Run unit tests and output an HTML coverage report (opens in browser).
# Folder exclusions are handled by codecov.yml on the Codecov side.
test-cover:
	go test ./... -count=1 -coverprofile=coverage.out
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report written to coverage.html"

# Install git hooks for pre-commit secret scanning
setup-hooks:
	git config core.hooksPath .githooks
	@echo "Git hooks installed — gitleaks will scan staged changes on commit"

# Check dependency licenses (fail on forbidden/restricted) and regenerate THIRD_PARTY_NOTICES.md.
# Apache-2.0 project: GPL/AGPL/LGPL and other copyleft licenses must not be linked.
licenses:
	go install github.com/google/go-licenses@latest
	go-licenses check ./... --disallowed_types=forbidden,restricted,reciprocal
	@printf '# Third-Party Notices\n\nGenerated by `make licenses` (github.com/google/go-licenses). See NOTICE for project copyright.\n\n' > THIRD_PARTY_NOTICES.md
	go-licenses report ./... 2>/dev/null | sort >> THIRD_PARTY_NOTICES.md
	@echo "Third-party notices written to THIRD_PARTY_NOTICES.md"
