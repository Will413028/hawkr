.PHONY: build-all test-all vet-all lint-all lint-monolith lint-staged vet-tags-staged lint-fix-all deadcode proto-gen proto-lint proto-lint-numeric \
	db-init db-init-local atlas-validate-all \
	infra-up infra-down migrate atlas-diff serve worker dev-key dev-token dev-seed dev-seed-check dev-seed-stores reannounce-exposures sqlc jet connect uitext new-module new-characterization

GO_SERVICES := \
	gateway \
	services/invoice-service

ATLAS_SERVICES := $(filter-out gateway,$(GO_SERVICES))

build-all:
	@for svc in $(GO_SERVICES); do \
		echo "=== Building $$svc ==="; \
		(cd $$svc && go build ./...) || exit 1; \
	done
	@echo "=== All services built successfully ==="

test-all:
	@for svc in $(GO_SERVICES); do \
		echo "=== Testing $$svc ==="; \
		(cd $$svc && go test ./...) || exit 1; \
	done
	@echo "=== All tests passed ==="

vet-all:
	@for svc in $(GO_SERVICES); do \
		echo "=== Vetting $$svc ==="; \
		(cd $$svc && go vet ./...) || exit 1; \
	done
	@echo "=== All services vetted ==="

lint-all:
	@for svc in $(GO_SERVICES); do \
		echo "=== Linting $$svc ==="; \
		(cd $$svc && golangci-lint run --allow-parallel-runners ./...) || exit 1; \
	done
	@echo "=== All services linted ==="

GOLANGCI_LINT_VERSION := $(shell cat .golangci-version)
GOLANGCI_LINT_MONOLITH := GOWORK=off GOTOOLCHAIN=go$(shell cat .go-version) go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

lint-monolith:
	$(GOLANGCI_LINT_MONOLITH) run -c .golangci.monolith.yml ./cmd/... ./internal/...
	$(GOLANGCI_LINT_MONOLITH) run -c .golangci.monolith.yml --build-tags=integration ./cmd/... ./internal/...

vet-tags-staged:
	@STAGED_MODS=$$(git diff --name-only --cached --diff-filter=ACMR "*.go" | grep -v "^pkg/proto/" | while read -r file; do \
		dir="$$(dirname "$$file")"; \
		while [ "$$dir" != "." ] && [ "$$dir" != "/" ]; do \
			if [ -f "$$dir/go.mod" ]; then echo "$$dir"; break; fi; \
			dir="$$(dirname "$$dir")"; \
		done; \
	done | sort -u); \
	if [ -z "$$STAGED_MODS" ]; then \
		echo "=== No staged Go modules to vet ==="; \
	else \
		FAILED=0; \
		for mod in $$STAGED_MODS; do \
			echo "=== $$mod (vet -tags integration) ==="; \
			VET_OUT=$$(cd $$mod && GOWORK=off go vet -tags integration ./... 2>&1); \
			VET_CODE=$$?; \
			echo "$$VET_OUT"; \
			if [ $$VET_CODE -ne 0 ]; then \
				IS_GO_SERVICE=false; \
				for svc in $(GO_SERVICES); do \
					if [ "$$svc" = "$$mod" ]; then IS_GO_SERVICE=true; fi; \
				done; \
				if [ "$$IS_GO_SERVICE" = false ] && echo "$$VET_OUT" | grep -q "no packages to vet"; then \
					echo "(module $$mod is not a GO_SERVICES member — e.g. scripts/ one-off tools tagged //go:build ignore — skipping)"; \
				else \
					FAILED=1; \
				fi; \
			fi; \
		done; \
		if [ $$FAILED -ne 0 ]; then \
			echo ""; \
			echo "🔴 帶 build tag 的測試檔編譯不過。go build／go test 看不見它們，"; \
			echo "   所以本地其他檢查會全綠而 CI 紅。多半是改了介面簽章卻漏了 integration 測試的呼叫點。"; \
			exit 1; \
		fi; \
		echo "=== All staged Go modules pass vet -tags integration ==="; \
	fi

lint-staged:
	@STAGED_MODS=$$(git diff --name-only --cached --diff-filter=ACMR "*.go" | grep -v "^pkg/proto/" | while read -r file; do \
		dir="$$(dirname "$$file")"; \
		while [ "$$dir" != "." ] && [ "$$dir" != "/" ]; do \
			if [ -f "$$dir/go.mod" ]; then \
				echo "$$dir"; \
				break; \
			fi; \
			dir="$$(dirname "$$dir")"; \
		done; \
	done | sort -u); \
	if [ -z "$$STAGED_MODS" ]; then \
		echo "=== No staged Go modules to lint ==="; \
	else \
		for mod in $$STAGED_MODS; do \
			echo "=== Linting staged module $$mod ==="; \
			GOCRITIC_FLAG=""; \
			if [ "$$mod" != "gateway" ]; then GOCRITIC_FLAG="--disable gocritic"; fi; \
			LINT_OUT=$$(cd $$mod && GOWORK=off golangci-lint run --allow-parallel-runners $$GOCRITIC_FLAG ./... 2>&1); \
			LINT_CODE=$$?; \
			echo "$$LINT_OUT"; \
			if [ $$LINT_CODE -ne 0 ]; then \
				IS_GO_SERVICE=false; \
				for svc in $(GO_SERVICES); do \
					if [ "$$svc" = "$$mod" ]; then IS_GO_SERVICE=true; fi; \
				done; \
				if [ "$$IS_GO_SERVICE" = false ] && echo "$$LINT_OUT" | grep -q "no go files to analyze"; then \
					echo "(module $$mod is not a GO_SERVICES member — e.g. scripts/ one-off tools tagged //go:build ignore — skipping)"; \
				else \
					exit 1; \
				fi; \
			fi; \
		done; \
		echo "=== All staged Go modules linted successfully ==="; \
	fi

lint-fix-all:
	@for svc in $(GO_SERVICES); do \
		echo "=== Fixing $$svc ==="; \
		(cd $$svc && golangci-lint run --allow-parallel-runners --fix ./...) || true; \
	done
	@echo "=== All services fixed ==="

atlas-validate-all:
	@for hcl in internal/modules/*/db/atlas.hcl internal/platform/*/db/atlas.hcl $(addsuffix /db/atlas.hcl,$(ATLAS_SERVICES)); do \
		dir=$$(dirname $$hcl); \
		echo "=== Validating $$dir migrations ==="; \
		(cd $$dir && atlas migrate validate --dir "file://migrations") || exit 1; \
	done
	@echo "=== All Atlas migration directories valid ==="

deadcode:
	@go install golang.org/x/tools/cmd/deadcode@latest
	@DC="$$(go env GOPATH)/bin/deadcode"; \
	for svc in $(GO_SERVICES); do \
		echo "=== deadcode $$svc ==="; \
		(cd $$svc && $$DC -test ./... 2>/dev/null | grep -vE '\.pb\.go|docs/docs\.go') || true; \
	done; \
	echo "=== deadcode scan done (report-only) ==="

proto-gen:
	./scripts/gen-go-proto.sh

proto-lint:
	buf lint internal/legacy/proto
	buf lint api/proto

proto-lint-numeric:
	buf build api/proto -o - | go run github.com/Will413028/hawkr/go-pkg/cmd/protonumericlint -allowlist scripts/proto/numeric-allowlist.txt

db-init-local:
	@echo "=== 初始化本地資料庫 ==="
	./scripts/init-databases.sh local

db-init: db-init-local

INFRA_COMPOSE := docker compose -f docker-compose-infra.yml
DATABASE_URL = postgres://dbadmin:Hawkr2024Admin@localhost:5432/hawkr?sslmode=disable
MEDIA_STORAGE ?= s3compat
MEDIA_S3_ENDPOINT ?= http://localhost:3900
MEDIA_S3_REGION ?= garage
MEDIA_S3_BUCKET ?= media-local
MEDIA_GARAGE_ENV_FILE ?= $(CURDIR)/.dev/garage.env
MEDIA_KEKS_FILE ?= $(CURDIR)/.dev/media-keks
MEDIA_S3_ACCESS_KEY_ID ?= $(shell sed -n 's/^MEDIA_S3_ACCESS_KEY_ID=//p' '$(MEDIA_GARAGE_ENV_FILE)' 2>/dev/null)
MEDIA_S3_SECRET_ACCESS_KEY ?= $(shell sed -n 's/^MEDIA_S3_SECRET_ACCESS_KEY=//p' '$(MEDIA_GARAGE_ENV_FILE)' 2>/dev/null)
MEDIA_KEKS ?= $(shell cat '$(MEDIA_KEKS_FILE)' 2>/dev/null)
MEDIA_ORIGIN = http://localhost:8787
PUBLIC_WEB_ORIGIN = http://localhost:3000
GATEWAY_URL = http://localhost:9900
ORDER_SERVICE_ADDR = localhost:9915
INVOICE_SERVICE_ADDR = localhost:10041
LEGACY_GRPC_ADDR = :9941
RABBITMQ_URL = amqp://guest:guest@localhost:5672/
CORS_ALLOWED_ORIGINS = http://localhost:3000
KYC_HASH_KEYS ?= dev1:ZGV2LW9ubHkta3ljLWhhc2gtaG1hYy1rZXktMDAwMDE=
PAYMENT_PROVIDER ?= fake
DEV_AUTH_KEY_FILE ?= $(CURDIR)/.dev/dev-auth.pem
MONOLITH_ENV = GOWORK=off DATABASE_URL='$(DATABASE_URL)' MEDIA_STORAGE='$(MEDIA_STORAGE)' MEDIA_S3_ENDPOINT='$(MEDIA_S3_ENDPOINT)' MEDIA_S3_REGION='$(MEDIA_S3_REGION)' \
	MEDIA_S3_BUCKET='$(MEDIA_S3_BUCKET)' MEDIA_S3_ACCESS_KEY_ID='$(MEDIA_S3_ACCESS_KEY_ID)' MEDIA_S3_SECRET_ACCESS_KEY='$(MEDIA_S3_SECRET_ACCESS_KEY)' \
	MEDIA_KEKS='$(MEDIA_KEKS)' MEDIA_ORIGIN='$(MEDIA_ORIGIN)' PUBLIC_WEB_ORIGIN='$(PUBLIC_WEB_ORIGIN)' \
	GATEWAY_URL='$(GATEWAY_URL)' \
	CORS_ALLOWED_ORIGINS='$(CORS_ALLOWED_ORIGINS)' \
	DEV_AUTH_KEY_FILE='$(DEV_AUTH_KEY_FILE)' LEGACY_GRPC_ADDR='$(LEGACY_GRPC_ADDR)' \
	KYC_HASH_KEYS='$(KYC_HASH_KEYS)' \
	PAYMENT_PROVIDER='$(PAYMENT_PROVIDER)' \
	RABBITMQ_URL='$(RABBITMQ_URL)' \
	ORDER_SERVICE_ADDR='$(ORDER_SERVICE_ADDR)' \
	INVOICE_SERVICE_ADDR='$(INVOICE_SERVICE_ADDR)'

infra-up:
	$(INFRA_COMPOSE) up -d --wait
	MEDIA_S3_BUCKET='$(MEDIA_S3_BUCKET)' MEDIA_GARAGE_ENV_FILE='$(MEDIA_GARAGE_ENV_FILE)' MEDIA_KEKS_FILE='$(MEDIA_KEKS_FILE)' bash scripts/garage-init.sh

infra-down:
	$(INFRA_COMPOSE) down

migrate:
	$(MONOLITH_ENV) go run ./cmd/hawkr migrate

serve: dev-key
	$(MONOLITH_ENV) go run ./cmd/hawkr serve

worker: dev-key
	$(MONOLITH_ENV) go run ./cmd/hawkr worker

dev-key:
	@[ -z '$(DEV_AUTH_KEY_FILE)' ] || [ -f '$(DEV_AUTH_KEY_FILE)' ] || { mkdir -p '$(dir $(DEV_AUTH_KEY_FILE))' && \
		openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out '$(DEV_AUTH_KEY_FILE)' 2>/dev/null && \
		chmod 600 '$(DEV_AUTH_KEY_FILE)' && echo "產生 $(DEV_AUTH_KEY_FILE)"; }

dev-token: dev-key
	@DEV_AUTH_KEY_FILE='$(DEV_AUTH_KEY_FILE)' DATABASE_URL='$(DATABASE_URL)' GOWORK=off go run ./cmd/hawkr dev-token $(args)

dev-seed: dev-key
	MONOLITH_DATABASE_URL='$(DATABASE_URL)' bash infra/seed-test-data.sh

dev-seed-check: dev-key
	$(MONOLITH_ENV) go run ./cmd/hawkr dev-seed -check

dev-seed-stores: dev-key
	$(MONOLITH_ENV) go run ./cmd/hawkr dev-seed

reannounce-exposures:
	$(MONOLITH_ENV) go run ./cmd/hawkr reannounce-exposures

SQLC_IMAGE = $(shell sed -n 's/^IMAGE="\(.*\)"$$/\1/p' scripts/gen-sqlc.sh)
sqlc:
	@bash scripts/gen-monolith-sqlc.sh "$(SQLC_IMAGE)"

jet:
	GOWORK=off go run ./cmd/jetgen tables -module social -out internal/modules/social/internal/jet
	GOWORK=off go run ./cmd/jetgen pub -module social -out internal/modules/social/internal/pubsql -use seller:pub_exposable_stores -use seller:pub_open_match_reviews -use buyer:pub_blocked_buyers -use buyer:pub_blocked_stores

atlas-diff:
	@test -n "$(module)" && test -n "$(name)" || { echo "用法：make atlas-diff module=<模組> name=<migration 名稱>" >&2; exit 2; }
	bash scripts/atlas-diff.sh $(module) $(name)

new-module:
	@test -n "$(name)" || { echo "用法：make new-module name=<模組> [from=<舊服務>]" >&2; exit 2; }
	GOWORK=off go run ./cmd/new-module module $(name) $(if $(from),-from $(from))
	bash scripts/atlas-diff.sh $(name) $(name)_schema

new-characterization:
	@test -n "$(name)" || { echo "用法：make new-characterization name=<模組> [legacy=<舊服務>]" >&2; exit 2; }
	GOWORK=off go run ./cmd/new-module characterization $(name) $(if $(legacy),-legacy $(legacy))

connect:
	GOWORK=off ../api/generate.sh buf.gen.connect.yaml
	GOWORK=off ../api/generate.sh buf.gen.legacy.yaml

uitext:
	../api/check-buf-version.sh
	buf build ../api -o - | GOWORK=off go run ./cmd/uitext-gen -image - -root .. -write
