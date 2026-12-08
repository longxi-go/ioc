.DEFAULT_GOAL := help
GO ?= go
GOLANGCI_LINT ?= golangci-lint
export GO GOLANGCI_LINT
ARGS ?=
WORKSPACE ?=
ifeq ($(strip $(WORKSPACE)),)
override export GOWORK := off
else
override export GOWORK := $(abspath $(WORKSPACE))
endif
override export GOTOOLCHAIN := local
IOC := github.com/longxi-go/ioc
NEMO := github.com/longxi-go/nemo
GIN := $(IOC)/adaptors/gin
ifeq ($(strip $(WORKSPACE)),)
NEMO_VERSION = $(shell GOWORK=off GOTOOLCHAIN=local $(GO) list -m -f '{{.Version}}' $(NEMO))
NEMO_COMPILER = $(NEMO)/cmd/nemoctl@$(NEMO_VERSION)
else
NEMO_COMPILER := $(NEMO)/cmd/nemoctl
endif

.PHONY: help setup generate check-generated format check-format verify-mod vet test race lint check build run
.PHONY: verify-environment
verify-environment:
	@python3 ../../scripts/go_environment.py

setup generate check-generated format check-format test race vet lint verify-mod build run: verify-environment

help:
	@printf '%s\n' 'Usage: make <target>' '' \
	  '  setup             Verify the parent shared formatter' \
	  '  generate          Generate annotations, configuration bindings and HTTP composition' \
	  '  check-generated   Verify all generated outputs without writing' \
	  '  format            Format owned Go sources using shared golayout' \
	  '  check-format      Check layout and source notices' \
	  '  verify-mod        Check module tidiness and checksums' \
	  '  vet               Run go vet' \
	  '  test              Run unit and SQLite/HTTP integration tests with coverage' \
	  '  race              Run shuffled race tests' \
	  '  lint              Run the repository linter policy' \
	  '  check WORKSPACE=../../../go.work  Use explicit local source dependencies' \
	  '  check             Run all example quality gates' \
	  '  build             Build bin/coffee' \
	  '  run               Start HTTP with ARGS="-config cafe.local.yml"'
setup:
	$(MAKE) -C ../.. setup WORKSPACE="$(if $(strip $(WORKSPACE)),$(abspath $(WORKSPACE)),)"
generate:
	$(GO) run github.com/longxi-go/gosr/tools/cmd/atctl generate --roots ./internal/policy
	$(GO) run $(NEMO_COMPILER) generate --roots ./internal/configuration
	$(GO) tool $(GIN)/cmd/ginctl generate --entry ./cmd/coffee --roots ./internal/...
check-generated:
	$(GO) run github.com/longxi-go/gosr/tools/cmd/atctl check --roots ./internal/policy
	$(GO) run $(NEMO_COMPILER) check --roots ./internal/configuration
	$(GO) tool $(GIN)/cmd/ginctl check --entry ./cmd/coffee --roots ./internal/...
format:
	$(MAKE) -C ../.. format WORKSPACE="$(if $(strip $(WORKSPACE)),$(abspath $(WORKSPACE)),)"
check-format:
	$(MAKE) -C ../.. check-format check-license-headers WORKSPACE="$(if $(strip $(WORKSPACE)),$(abspath $(WORKSPACE)),)"
verify-mod:
	python3 ../../scripts/workspace_modules.py $(if $(strip $(WORKSPACE)),--workspace "$(abspath $(WORKSPACE))",)
vet:
	$(GO) vet ./...
test:
	$(GO) test -coverpkg=./... -coverprofile=coverage.out ./...
race:
	$(GO) test -race -count=1 -shuffle=on ./...
lint:
	$(GOLANGCI_LINT) run --config ../../.golangci.yml --timeout=10m
check: check-format verify-mod vet test race lint check-generated
build:
	$(GO) build -o bin/coffee ./cmd/coffee
run:
	$(GO) run ./cmd/coffee $(ARGS)
.DEFAULT:
	@printf 'Unknown target: %s. Run make help for available targets.\n' "$@" >&2
	@exit 2
