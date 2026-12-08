.PHONY: swagger swagger-install build run fix-fieldalignment lint-fieldalignment

swagger-install:
	@echo "Installing swag..."
	go install github.com/swaggo/swag/cmd/swag@latest

swagger:
	@echo "Generating Swagger docs..."
	cd cmd && swag init -g main.go --output ../docs --outputTypes json,yaml --parseDependency --parseInternal --dir ./,../internal/handler
	@echo "Swagger docs generated at docs/ (swagger.json + swagger.yaml)"

build:
	@echo "Building gateway..."
	go build -o bin/gateway cmd/main.go

run:
	@echo "Running gateway..."
	go run cmd/main.go

clean:
	rm -rf bin/ docs/

fmt:
	go fmt ./...

test:
	go test -v ./...

fix-fieldalignment:
	@echo "Fixing field alignment in $(or $(DIRS),./...)..."
	go run golang.org/x/tools/go/analysis/passes/fieldalignment/cmd/fieldalignment@latest -fix $(or $(DIRS),./...)

lint-fieldalignment:
	go run golang.org/x/tools/go/analysis/passes/fieldalignment/cmd/fieldalignment@latest $(or $(DIRS),./...)
