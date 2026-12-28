.PHONY: help init tidy wire gen proto-tools proto proto-fmt proto-lint proto-check proto-breaking proto-gen fmt vet test lint md-check md-fmt vuln migrate image run build clean
.DEFAULT_GOAL := help

APP_NAME=caelum
APP_PATH=./cmd/caelum
VERSION?=v1.0.0
GOLANGCI_LINT_VERSION?=v2.16.0
GOVULNCHECK_VERSION?=v1.11.0
BUF_VERSION?=v1.76.0
PROTOC_GEN_GO_HTTP_VERSION?=v3.0.0-20261226101433-1184bb6a4f0d

GOBIN_DIR := $(shell go env GOPATH)/bin
export PATH := $(GOBIN_DIR):$(PATH)

# download module dependencies
init:
	@go mod download

# tidy module dependencies
tidy:
	@go mod tidy

# regenerate wire injectors
wire:
	@go tool wire ./cmd/caelum

# generate protobuf and wire code
gen: proto-gen wire

# install protobuf tooling
proto-tools:
	@go install github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION)
	@go install github.com/go-kratos/kratos/cmd/protoc-gen-go-http/v3@$(PROTOC_GEN_GO_HTTP_VERSION)

# update deps, format, lint, and generate protobuf code
proto:
	@buf dep update
	@buf format -w
	@buf lint
	@buf generate

# format protobuf files
proto-fmt:
	@buf format -w

# lint protobuf files
proto-lint:
	@buf lint

# verify protobuf formatting and lint
proto-check:
	@buf format --diff --exit-code
	@buf lint

# check protobuf compatibility against main
proto-breaking:
	@buf breaking --against '.git#branch=main'

# generate protobuf code
proto-gen:
	@buf generate

# format Go code
fmt:
	@go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) fmt

# run go vet
vet:
	@go vet ./...

# run tests with race detector and shuffled order
test:
	@go test -race -shuffle=on -count=1 ./...

# run linter
lint:
	@go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run

# lint Markdown files
md-check:
	@rumdl check .

# format Markdown files
md-fmt:
	@rumdl fmt .

# scan dependencies for known vulnerabilities
vuln:
	@go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

# apply database migrations with the configured database
migrate:
	@go run $(APP_PATH) migrate

# build image
image:
	@docker image build --build-arg VERSION=$(VERSION) -t $(APP_NAME) .

# run the server
run:
	@go run $(APP_PATH)

# build the binary
build:
	@mkdir -p bin && go build -trimpath -ldflags="-s -w -X github.com/pplmx/caelum/internal/app.Version=$(VERSION)" -o bin/$(APP_NAME) $(APP_PATH)

# remove build artifacts
clean:
	@rm -rf bin coverage.out

# Show help
help:
	@echo ""
	@echo "Usage:"
	@echo "    make [target]"
	@echo ""
	@echo "Targets:"
	@awk '/^[a-zA-Z\-_0-9]+:/ \
	{ \
		helpMessage = match(lastLine, /^# (.*)/); \
		if (helpMessage) { \
			helpCommand = substr($$1, 0, index($$1, ":")-1); \
			helpMessage = substr(lastLine, RSTART + 2, RLENGTH); \
			printf "\033[36m%-22s\033[0m %s\n", helpCommand,helpMessage; \
		} \
	} { lastLine = $$0 }' $(MAKEFILE_LIST)
