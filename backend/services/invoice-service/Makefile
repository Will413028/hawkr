.PHONY: build run dev test test-cover test-integration migrate-diff migrate-apply sqlc-generate docker-compose-build docker-compose-up docker-compose-down docker-compose-logs docker-compose-restart

build:
	go build -o bin/invoice-service ./cmd/invoice-service/

run:
	go run ./cmd/invoice-service/

dev:
	air -c .air.toml

test:
	go test ./... -v

test-cover:
	go test ./... -cover -coverprofile=coverage.out
	go tool cover -html=coverage.out -o coverage.html

test-integration:
	go test -tags=integration ./... -v

migrate-diff:
	@read -p "Migration name: " name; \
	cd db && atlas migrate diff $$name --env dev

migrate-apply:
	cd db && atlas migrate apply --env dev

migrate-status:
	cd db && atlas migrate status --env dev

sqlc-generate:
	../../scripts/gen-sqlc.sh $$(basename $$(pwd))

proto:
	@echo "Run 'make proto' from backend-payuni root"

docker-build:
	cd ../.. && docker build -f services/invoice-service/Dockerfile --target prod -t hawkr/invoice-service .

docker-build-dev:
	cd ../.. && docker build -f services/invoice-service/Dockerfile --target dev -t hawkr/invoice-service:dev .

docker-run:
	docker run -p 10040:10040 -p 10041:10041 -p 10042:10042 hawkr/invoice-service

docker-compose-build:
	cd ../.. && docker compose build invoice-service

docker-compose-up:
	cd ../.. && docker compose up -d invoice-service

docker-compose-down:
	cd ../.. && docker compose stop invoice-service

docker-compose-logs:
	cd ../.. && docker compose logs -f invoice-service

docker-compose-restart:
	cd ../.. && docker compose restart invoice-service

docker-compose-rebuild:
	cd ../.. && docker compose up -d --build invoice-service
