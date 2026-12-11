PLANTUML = java -DPLANTUML_LIMIT_SIZE=16384 -jar plantuml.jar
SRC_DIR  := diagrams/src
OUT_DIR  := diagrams/out
ARTIFACT_DIR := artifacts/lab1
UNIT_PACKAGES := ./internal/service ./internal/service/v2 ./internal/repository ./internal/config ./internal/logging ./internal/middleware ./internal/web ./internal/adapter/mail
CORE_PACKAGES := ./internal/service ./internal/service/v2 ./internal/repository
MIGRATIONS_DIR ?= migrations
GOOSE ?= goose

PUML_FILES := $(wildcard $(SRC_DIR)/*.puml)
PNG_FILES  := $(patsubst $(SRC_DIR)/%.puml,$(OUT_DIR)/%.png,$(PUML_FILES))
SVG_FILES  := $(patsubst $(SRC_DIR)/%.puml,$(OUT_DIR)/%.svg,$(PUML_FILES))

.PHONY: fmt vet migrate test test-race lint security check run test-repository test-repository-integration test-service test-web \
	test-unit test-unit-shuffle test-unit-offline test-processes test-report test-report-html coverage coverage-branch test-artifacts lab1 tools clean-test-artifacts

fmt:
	gofmt -w $$(find . -name '*.go' -not -path './vendor/*')

vet:
	go vet ./...

migrate:
	@test -n "$$DATABASE_URL" || (echo "DATABASE_URL is required" >&2; exit 1)
	@command -v "$(GOOSE)" >/dev/null 2>&1 || (echo "Goose CLI is required; install goose and put it in PATH" >&2; exit 1)
	"$(GOOSE)" -dir "$(MIGRATIONS_DIR)" postgres "$$DATABASE_URL" up

.PHONY: configure-reader configure-replication
configure-reader:
	@test -n "$$DATABASE_URL" || (echo "DATABASE_URL is required" >&2; exit 1)
	@test -n "$$READER_DB_PASSWORD" || (echo "READER_DB_PASSWORD is required" >&2; exit 1)
	psql "$$DATABASE_URL" -v ON_ERROR_STOP=1 -f config/postgres/reader-password.sql

configure-replication:
	@test -n "$$DATABASE_URL" || (echo "DATABASE_URL is required" >&2; exit 1)
	@test -n "$$REPLICATION_PASSWORD" || (echo "REPLICATION_PASSWORD is required" >&2; exit 1)
	psql "$$DATABASE_URL" -v ON_ERROR_STOP=1 -f config/postgres/replication-role.sql

test:
	go test ./...

.PHONY: test-proxy-routes
test-proxy-routes:
	python3 tests/stand/check_proxy_routes.py

test-unit:
	go test $(UNIT_PACKAGES)

test-unit-shuffle:
	go test -count=1 -shuffle=on $(UNIT_PACKAGES)

test-unit-offline:
	GOPROXY=off go test -count=1 -shuffle=on $(UNIT_PACKAGES)

tools:
	go mod download

test-race:
	go test -race ./...

test-repository:
	go test ./internal/repository/...

test-repository-integration:
	@test -n "$$DATABASE_URL" || (echo "DATABASE_URL is required" >&2; exit 1)
	go test -tags=integration ./internal/repository/...

test-service:
	go test ./internal/service/...

test-web:
	go test ./internal/web ./internal/handler/...

$(ARTIFACT_DIR):
	mkdir -p $(ARTIFACT_DIR)

test-report: | $(ARTIFACT_DIR)
	@status=0; \
	go tool gotestsum --format pkgname-and-test-fails --junitfile $(ARTIFACT_DIR)/unit-tests.xml --jsonfile $(ARTIFACT_DIR)/unit-tests.jsonl -- -count=1 -shuffle=on $(UNIT_PACKAGES) || status=$$?; \
	go run ./cmd/testreport -input $(ARTIFACT_DIR)/unit-tests.jsonl -output $(ARTIFACT_DIR)/test-results.html || exit $$?; \
	exit $$status

test-report-html:
	go run ./cmd/testreport -input $(ARTIFACT_DIR)/unit-tests.jsonl -output $(ARTIFACT_DIR)/test-results.html

test-processes: | $(ARTIFACT_DIR)
	@go test -count=1 -x $(UNIT_PACKAGES) > $(ARTIFACT_DIR)/processes.log 2>&1 || { tail -n 60 $(ARTIFACT_DIR)/processes.log; exit 1; }
	@awk '/\.test -test\./ { name=$$1; sub(/^.*\//, "", name); print name; count++ } END { printf "Test processes: %d\n", count; if (count == 0) exit 1 }' $(ARTIFACT_DIR)/processes.log

coverage: | $(ARTIFACT_DIR)
	go test -shuffle=on -covermode=count -coverpkg=./internal/service,./internal/service/v2,./internal/repository -coverprofile=$(ARTIFACT_DIR)/coverage.out $(CORE_PACKAGES)
	go tool cover -func=$(ARTIFACT_DIR)/coverage.out > $(ARTIFACT_DIR)/coverage.txt
	go tool cover -html=$(ARTIFACT_DIR)/coverage.out -o $(ARTIFACT_DIR)/coverage.html
	@tail -n 1 $(ARTIFACT_DIR)/coverage.txt

coverage-branch: | $(ARTIFACT_DIR)
	go tool gobco -branch ./internal/service > $(ARTIFACT_DIR)/branch-coverage.txt
	go tool gobco -branch ./internal/service/v2 >> $(ARTIFACT_DIR)/branch-coverage.txt
	go tool gobco -branch ./internal/repository >> $(ARTIFACT_DIR)/branch-coverage.txt
	@cat $(ARTIFACT_DIR)/branch-coverage.txt

test-artifacts: test-report coverage coverage-branch

build-release:
# -s -w убирает таблицу символов и отладочную информацию
	mkdir -p dist
	GOFLAGS= go build -cover=false -trimpath -ldflags='-s -w' \
		-o dist/marketplace-api ./cmd/api

lab1: test-artifacts

.PHONY: test-stand-up test-unit-isolated test-integration test-integration-report test-integration-isolated test-integration-isolated-report \
	test-e2e test-e2e-report test-e2e-isolated test-e2e-isolated-report \
	test-bdd test-bdd-report test-bdd-isolated test-bdd-isolated-report \
	test-all test-all-isolated test-infra-check test-traffic test-traffic-report test-traffic-isolated test-traffic-isolated-report test-restore

test-stand-up:
	docker compose up -d

test-unit-isolated:
	python3 -m scripts.testing.controller unit-isolated

test-integration: test-integration-isolated

test-integration-report: test-integration-isolated-report

test-integration-isolated:
	python3 -m scripts.testing.controller integration-isolated

test-integration-isolated-report:
	python3 -m scripts.testing.controller integration-isolated --report

test-e2e:
	python3 -m scripts.testing.controller e2e

test-e2e-report:
	python3 -m scripts.testing.controller e2e --report

test-e2e-isolated:
	python3 -m scripts.testing.controller e2e-isolated

test-e2e-isolated-report:
	python3 -m scripts.testing.controller e2e-isolated --report

# BDD is a selection of E2E scenarios, not a separate test stand.
test-bdd:
	python3 -m scripts.testing.controller e2e --suite bdd

test-bdd-report:
	python3 -m scripts.testing.controller e2e --suite bdd --report

test-bdd-isolated:
	python3 -m scripts.testing.controller e2e-isolated --suite bdd

test-bdd-isolated-report:
	python3 -m scripts.testing.controller e2e-isolated --suite bdd --report

test-all:
	$(MAKE) test-unit-isolated RUN_ID=
	$(MAKE) test-integration RUN_ID=
	$(MAKE) test-e2e RUN_ID=

test-all-isolated:
	$(MAKE) test-unit-isolated RUN_ID=
	$(MAKE) test-integration-isolated RUN_ID=
	$(MAKE) test-e2e-isolated RUN_ID=

test-infra-check:
	python3 -m scripts.testing.acceptance

test-traffic:
	python3 -m scripts.testing.controller traffic

test-traffic-report:
	python3 -m scripts.testing.controller traffic --report

test-traffic-isolated:
	python3 -m scripts.testing.controller traffic-isolated

test-traffic-isolated-report:
	python3 -m scripts.testing.controller traffic-isolated --report

test-restore:
	python3 -m scripts.testing.controller restore

# WebLab#2 contract checks, independent of the TAD lab1 test-report workflow.
.PHONY: openapi-tools openapi-lint openapi-examples openapi-coverage openapi-mock openapi-smoke openapi-check

openapi-tools:
	npm --prefix tools/openapi ci --include=dev --ignore-scripts

openapi-lint:
	npm --prefix tools/openapi run lint

openapi-examples:
	npm --prefix tools/openapi run examples

openapi-coverage:
	npm --prefix tools/openapi run coverage

openapi-mock:
	npm --prefix tools/openapi run mock

openapi-smoke:
	npm --prefix tools/openapi run smoke

openapi-check:
	npm --prefix tools/openapi run check

clean-test-artifacts:
	rm -rf artifacts/lab1

lint:
	golangci-lint run ./...

security:
	govulncheck ./...

check: fmt vet test

all: png

png: $(OUT_DIR) $(PNG_FILES)

svg: $(OUT_DIR) $(SVG_FILES)

$(OUT_DIR):
	mkdir -p $(OUT_DIR)

$(OUT_DIR)/%.png: $(SRC_DIR)/%.puml | $(OUT_DIR)
	$(PLANTUML) -tpng -o $(abspath $(OUT_DIR)) $<

$(OUT_DIR)/%.svg: $(SRC_DIR)/%.puml | $(OUT_DIR)
	$(PLANTUML) -tsvg -o $(abspath $(OUT_DIR)) $<

clean:
	rm -f $(OUT_DIR)/*.png $(OUT_DIR)/*.svg

# WebLab#3 proof against the implemented API and dedicated migrated PG/Redis.
.PHONY: test-v2 test-v2-integration openapi-runtime openapi-runtime-test

test-v2:
	go test ./internal/apiclient/v2 ./internal/handler/v2 ./internal/service/v2 ./internal/web ./internal/techui

test-v2-integration:
	@test -n "$$V2_DATABASE_URL" || (echo 'V2_DATABASE_URL is required'; exit 1)
	@test -n "$$V2_REDIS_ADDR" || (echo 'V2_REDIS_ADDR is required'; exit 1)
	go test -tags=integration -count=1 ./internal/service/v2

openapi-runtime:
	@test -n "$$V2_RUNTIME_DATABASE_URL" || (echo 'V2_RUNTIME_DATABASE_URL is required'; exit 1)
	node tools/openapi/runtime.mjs

openapi-runtime-test:
	node --test tools/openapi/runtime.test.mjs

# Explicit stand recovery check: only the dedicated marketplace-lab3-qa Redis.
.PHONY: test-v2-redis-restart
test-v2-redis-restart:
	node tools/openapi/runtime-redis.mjs

.PHONY: test-seed-integration
test-seed-integration:
	@test -n "$$V2_SEED_DEMO_DATABASE_URL" || (echo 'V2_SEED_DEMO_DATABASE_URL is required'; exit 1)
	@test -n "$$V2_SEED_BULK_DATABASE_URL" || (echo 'V2_SEED_BULK_DATABASE_URL is required'; exit 1)
	go test -tags=integration -count=1 ./cmd/seed/generators
