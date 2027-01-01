.PHONY: lint-monolith atlas-validate-all \
	infra-up infra-down db-create migrate atlas-diff serve worker dev-key dev-token dev-seed dev-seed-check dev-seed-stores sqlc jet connect uitext money new-module new-characterization

GOLANGCI_LINT_VERSION := $(shell cat .golangci-version)
GOLANGCI_LINT_MONOLITH := GOTOOLCHAIN=go$(shell cat .go-version) go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

lint-monolith:
	$(GOLANGCI_LINT_MONOLITH) run ./cmd/... ./internal/...
	$(GOLANGCI_LINT_MONOLITH) run --build-tags=integration ./cmd/... ./internal/...

atlas-validate-all:
	@for hcl in internal/modules/*/db/atlas.hcl internal/platform/*/db/atlas.hcl; do \
		dir=$$(dirname $$hcl); \
		echo "=== Validating $$dir migrations ==="; \
		(cd $$dir && atlas migrate validate --dir "file://migrations") || exit 1; \
	done
	@echo "=== All Atlas migration directories valid ==="

INFRA_COMPOSE := docker compose -f docker-compose-infra.yml
DATABASE_URL = postgres://localhost:5432/hawkr?sslmode=disable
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
CORS_ALLOWED_ORIGINS = http://localhost:3000
KYC_HASH_KEYS ?= dev1:ZGV2LW9ubHkta3ljLWhhc2gtaG1hYy1rZXktMDAwMDE=
PAYMENT_PROVIDER ?= fake
OTEL_EXPORTER_OTLP_ENDPOINT ?= http://localhost:4318
HAWKR_DEV ?= 1
DEV_AUTH_KEY_FILE ?= $(CURDIR)/.dev/dev-auth.pem
MONOLITH_ENV = HAWKR_DEV=$(HAWKR_DEV) DATABASE_URL='$(DATABASE_URL)' MEDIA_STORAGE='$(MEDIA_STORAGE)' MEDIA_S3_ENDPOINT='$(MEDIA_S3_ENDPOINT)' MEDIA_S3_REGION='$(MEDIA_S3_REGION)' \
	MEDIA_S3_BUCKET='$(MEDIA_S3_BUCKET)' MEDIA_S3_ACCESS_KEY_ID='$(MEDIA_S3_ACCESS_KEY_ID)' MEDIA_S3_SECRET_ACCESS_KEY='$(MEDIA_S3_SECRET_ACCESS_KEY)' \
	MEDIA_KEKS='$(MEDIA_KEKS)' MEDIA_ORIGIN='$(MEDIA_ORIGIN)' PUBLIC_WEB_ORIGIN='$(PUBLIC_WEB_ORIGIN)' \
	CORS_ALLOWED_ORIGINS='$(CORS_ALLOWED_ORIGINS)' \
	DEV_AUTH_KEY_FILE='$(DEV_AUTH_KEY_FILE)' \
	KYC_HASH_KEYS='$(KYC_HASH_KEYS)' \
	PAYMENT_PROVIDER='$(PAYMENT_PROVIDER)' \
	OTEL_EXPORTER_OTLP_ENDPOINT='$(OTEL_EXPORTER_OTLP_ENDPOINT)'

infra-up:
	$(INFRA_COMPOSE) up -d --wait --remove-orphans
	MEDIA_S3_BUCKET='$(MEDIA_S3_BUCKET)' MEDIA_GARAGE_ENV_FILE='$(MEDIA_GARAGE_ENV_FILE)' MEDIA_KEKS_FILE='$(MEDIA_KEKS_FILE)' bash scripts/garage-init.sh

infra-down:
	$(INFRA_COMPOSE) down --remove-orphans

db-create:
	@psql -X -h localhost -d postgres -tAc "SELECT 1 FROM pg_database WHERE datname = 'hawkr'" | grep -qx 1 || \
		createdb -h localhost -T template0 -E UTF8 --locale=C --locale-provider=builtin --builtin-locale=C.UTF-8 hawkr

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
	@HAWKR_DEV=$(HAWKR_DEV) DEV_AUTH_KEY_FILE='$(DEV_AUTH_KEY_FILE)' DATABASE_URL='$(DATABASE_URL)' go run ./cmd/hawkr dev-token $(args)

dev-seed: dev-key
	HAWKR_DEV=$(HAWKR_DEV) MONOLITH_DATABASE_URL='$(DATABASE_URL)' bash infra/seed-test-data.sh

dev-seed-check: dev-key
	$(MONOLITH_ENV) go run ./cmd/hawkr dev-seed -check

dev-seed-stores: dev-key
	$(MONOLITH_ENV) go run ./cmd/hawkr dev-seed

SQLC_IMAGE = $(shell sed -n 's/^IMAGE="\(.*\)"$$/\1/p' scripts/gen-sqlc.sh)
sqlc:
	@bash scripts/gen-monolith-sqlc.sh "$(SQLC_IMAGE)"

jet:
	go run ./cmd/jetgen tables -module social -out internal/modules/social/internal/jet
	go run ./cmd/jetgen pub -module social -out internal/modules/social/internal/pubsql -use seller:pub_exposable_stores -use buyer:pub_blocked_buyers -use buyer:pub_blocked_stores

atlas-diff:
	@test -n "$(module)" && test -n "$(name)" || { echo "用法：make atlas-diff module=<模組> name=<migration 名稱>" >&2; exit 2; }
	bash scripts/atlas-diff.sh $(module) $(name)

new-module:
	@test -n "$(name)" || { echo "用法：make new-module name=<模組>" >&2; exit 2; }
	go run ./cmd/new-module module $(name)
	bash scripts/rebaseline.sh $(name)

new-characterization:
	@test -n "$(name)" || { echo "用法：make new-characterization name=<模組>" >&2; exit 2; }
	go run ./cmd/new-module characterization $(name)

connect:
	../api/generate.sh buf.gen.connect.yaml

money:
	go run ./cmd/money-gen -root ..

uitext:
	../api/check-buf-version.sh
	buf build ../api -o - | go run ./cmd/uitext-gen -image - -root .. -write
