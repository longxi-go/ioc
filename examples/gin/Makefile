.DEFAULT_GOAL := help

GO ?= go
GOLANGCI_LINT ?= golangci-lint
export GO GOLANGCI_LINT
WORKSPACE ?=
ifeq ($(strip $(WORKSPACE)),)
override export GOWORK := off
else
override export GOWORK := $(abspath $(WORKSPACE))
endif
override export GOTOOLCHAIN := local
MODULE := github.com/longxi-go/ioc
GIN := $(MODULE)/adaptors/gin
COMPILER := $(GIN)/cmd/ginctl

.PHONY: help generate check-generated format check-format test race vet lint verify-mod check run

.PHONY: verify-environment
verify-environment:
	@python3 ../../scripts/go_environment.py

generate check-generated format check-format test race vet lint verify-mod run: verify-environment

help:
	@printf '%s\n' 'Usage: make <target>' '' \
	  '  generate          Regenerate adapters with the selected compiler' \
	  '  check-generated   Check adapters without rewriting source' \
	  '  format            Apply the parent repository shared formatter' \
	  '  check-format      Check shared formatting and source notices' \
	  '  test              Run example tests with statement coverage' \
	  '  race              Run shuffled race tests' \
	  '  vet               Run go vet' \
	  '  lint              Run the repository linter configuration' \
	  '  verify-mod        Check module tidiness and checksums' \
	  '  check WORKSPACE=../../../go.work  Use explicit local source dependencies' \
	  '  check             Run all nested-module quality gates' \
	  '  run               Dispatch a real Gin request without opening a listener'

generate:
	$(GO) tool $(COMPILER) generate --entry . --roots .
check-generated:
	$(GO) tool $(COMPILER) check --entry . --roots .
format:
	$(MAKE) -C ../.. format WORKSPACE="$(if $(strip $(WORKSPACE)),$(abspath $(WORKSPACE)),)"
check-format:
	$(MAKE) -C ../.. check-format check-license-headers WORKSPACE="$(if $(strip $(WORKSPACE)),$(abspath $(WORKSPACE)),)"
test:
	$(GO) test -cover ./...
race:
	$(GO) test -race -shuffle=on ./...
vet:
	$(GO) vet ./...
lint:
	$(GOLANGCI_LINT) run --config ../../.golangci.yml --timeout=10m
verify-mod:
	python3 ../../scripts/workspace_modules.py $(if $(strip $(WORKSPACE)),--workspace "$(abspath $(WORKSPACE))",)
check: check-format verify-mod vet test race lint check-generated
run:
	$(GO) run .

.DEFAULT:
	@printf 'Unknown target: %s. Run make help for available targets.\n' "$@" >&2
	@exit 2
