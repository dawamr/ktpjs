GO ?= go
NODE ?= node
PNPM ?= pnpm
BIN := .bin
GOLANGCI_LINT := $(BIN)/golangci-lint
GOVULNCHECK := $(BIN)/govulncheck

export PATH := $(abspath $(BIN)):$(PATH)

.DEFAULT_GOAL := help

.PHONY: help
help:
	@echo 'Targets: test lint fmt build build-wasm build-native build-js clean distclean tools'

$(GOLANGCI_LINT) $(GOVULNCHECK):
	./scripts/install-tools.sh

.PHONY: tools
tools: $(GOLANGCI_LINT) $(GOVULNCHECK)

.PHONY: ci
ci: check lint test build

.PHONY: check
check:
	$(NODE) scripts/check-pins.mjs
	@if [ -f scripts/check-manifest.mjs ]; then $(NODE) scripts/check-manifest.mjs; else echo "skip check-manifest (not present yet)"; fi
	$(NODE) scripts/check-docs.mjs
.PHONY: licenses
licenses:
	$(NODE) scripts/license-inventory.mjs
# Network required: dev/CI only.
.PHONY: audit
audit: $(GOVULNCHECK)
	$(GOVULNCHECK) ./...
	$(PNPM) audit --prod
.PHONY: test
test:
	$(GO) test ./...
	$(PNPM) -r test

.PHONY: lint
lint: $(GOLANGCI_LINT)
	$(GOLANGCI_LINT) run
	$(PNPM) exec biome check .

.PHONY: fmt
fmt: $(GOLANGCI_LINT)
	$(GOLANGCI_LINT) fmt
	$(PNPM) exec biome check --write .

.PHONY: build
build: build-wasm build-native build-js

.PHONY: build-wasm
build-wasm:
	mkdir -p dist/wasm
	GOOS=js GOARCH=wasm $(GO) build -o dist/wasm/ktp-core.wasm ./cmd/wasm
	cp "$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" dist/wasm/wasm_exec.js

.PHONY: build-native
build-native:
	mkdir -p dist/native
	$(GO) build -o dist/native/ktp-native ./cmd/native

.PHONY: build-js
build-js:
	$(PNPM) --filter @internal/ktp-ocr exec tsc -p tsconfig.build.json

.PHONY: clean
clean:
	rm -rf dist
	rm -rf packages/js/dist
	rm -rf coverage
	rm -rf packages/js/coverage
	$(GO) clean -testcache 2>/dev/null || true

.PHONY: distclean
distclean: clean
	rm -rf $(BIN)
