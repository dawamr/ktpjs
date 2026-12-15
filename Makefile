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
	@echo 'Targets: check lint test build build-js build-wasm build-native'
	@echo '         test-wasm test-wasm-browser-core (Phase 3 production)'
	@echo '         test-wasm-spike test-wasm-browser (spike, throwaway)'
	@echo '         example-react build-example-react (React example app)'
	@echo '         ci audit licenses fmt clean distclean tools'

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
	$(PNPM) --filter ktp-go-models run build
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
	$(PNPM) --filter ktp-go run build

# React example app (examples/react): dev server on 127.0.0.1:5180.
.PHONY: example-react
example-react:
	$(PNPM) --filter @internal/example-react dev
.PHONY: build-example-react
build-example-react:
	$(PNPM) --filter @internal/example-react build
.PHONY: test-example-react
test-example-react:
	$(PNPM) --filter @internal/example-react test

# Task 4: Node integration test for the PRODUCTION wasm entry. Builds
# dist/wasm/ktp-core.wasm + wasm_exec.js (same as build-wasm) and runs the
# node:test contract suite against the real __ktpInit/__ktpRecognize protocol.
.PHONY: test-wasm
test-wasm: build-wasm
	KTP_WASM=$(CURDIR)/dist/wasm/ktp-core.wasm KTP_WASM_EXEC=$(CURDIR)/dist/wasm/wasm_exec.js $(NODE) --test packages/js/test/wasm-integration/wasm-integration.test.mjs

# Phase 3 async-bridge SPIKE only (throwaway harness). Builds a fake-runner
# probe wasm into ignored dist/spike and runs the Node contract tests.
.PHONY: test-wasm-spike
test-wasm-spike:
	mkdir -p dist/spike
	GOOS=js GOARCH=wasm $(GO) build -o dist/spike/ktp-spike.wasm ./cmd/wasm/spike
	cp "$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" dist/spike/wasm_exec.js
	cd packages/js/test/wasm-spike && WASM_SPIKE_WASM=$(CURDIR)/dist/spike/ktp-spike.wasm WASM_SPIKE_WASM_EXEC=$(CURDIR)/dist/spike/wasm_exec.js $(NODE) --test

# Task 6: browser/Worker smoke test. Unattended: builds the spike wasm, serves
# dist/spike on 127.0.0.1 with Node built-ins, drives an already-installed
# Chrome/Chromium headless shell (no new dependency; SPIKE_BROWSER_BIN to
# override), waits for the page's JSON results, exits nonzero on failure.
.PHONY: test-wasm-browser-core
# Task 6: browser/Worker integration test for the PRODUCTION SDK. Builds both
# artifacts (dist/wasm/ktp-core.wasm + packages/js/dist via build-js), serves
# them on 127.0.0.1 with Node built-ins, and drives an already-installed
# Chrome/Chromium headless shell (KTP_BROWSER_BIN to override; otherwise found
# in the Playwright cache) through the SDK probes.
test-wasm-browser-core: build-wasm build-js
	mkdir -p dist/browser-core
	$(NODE) packages/js/test/browser/browser-run.mjs
.PHONY: test-wasm-browser
test-wasm-browser:
	mkdir -p dist/spike
	GOOS=js GOARCH=wasm $(GO) build -o dist/spike/ktp-spike.wasm ./cmd/wasm/spike
	cp "$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" dist/spike/wasm_exec.js
	$(NODE) packages/js/test/wasm-spike/browser-run.mjs
# Task 6: deterministic synthetic KTP-layout fixtures (fictitious SINTETIS
# values only; stdlib, built-in 5x7 font) into ignored dist/synthetic.
.PHONY: synthetic-fixtures
synthetic-fixtures:
	$(GO) run ./cmd/synthgen -out dist/synthetic
# Task 6: Node E2E over the REAL pipeline: built production wasm + ORT Web
# runner (single-threaded WASM EP) + verified manifest models + the rec
# charset from ONNX metadata, on the synthetic fixture. Exits nonzero unless
# the result contract is valid and at least one field is ok.
.PHONY: test-ort-node
test-ort-node: build-wasm synthetic-fixtures
	mkdir -p packages/js/test/wasm-integration/gen
	cd packages/js && ./node_modules/.bin/esbuild test/wasm-integration/ort-node-entry.ts --bundle --format=esm --platform=node --target=node26 --external:onnxruntime-web/wasm --outfile=test/wasm-integration/gen/ort-runner.mjs
	KTP_WASM=$(CURDIR)/dist/wasm/ktp-core.wasm KTP_WASM_EXEC=$(CURDIR)/dist/wasm/wasm_exec.js KTP_MODELS=$(CURDIR)/models KTP_SYNTH=$(CURDIR)/dist/synthetic $(NODE) --test packages/js/test/wasm-integration/ort.test.mjs
# Task 6: HeadlessChrome E2E: the built SDK worker runs the REAL ORT pipeline
# over the synthetic fixture in a real module worker. Evidence label:
# HeadlessChrome only (Safari/Firefox untested).
.PHONY: test-ort-browser
test-ort-browser: build-wasm build-js synthetic-fixtures
	mkdir -p dist/browser-ort
	$(NODE) packages/js/test/browser/ort/ort-run.mjs
# Task 7: measurements harness. Builds both artifacts, runs the Node
# measurement (load cold/warm, per-stage latency over 7 recognize runs,
# memory, transfer sizes) and the HeadlessChrome measurement (5 runs,
# performance.memory where available), then merges dist/measure/report.json.
# Synthetic-only; no accuracy claim.
.PHONY: measure-ort
measure-ort: build-wasm build-js synthetic-fixtures
	mkdir -p packages/js/test/wasm-integration/gen
	cd packages/js && ./node_modules/.bin/esbuild test/wasm-integration/ort-node-entry.ts --bundle --format=esm --platform=node --target=node26 --external:onnxruntime-web/wasm --outfile=test/wasm-integration/gen/ort-runner.mjs
	$(NODE) packages/js/test/ort/measure.mjs
	$(NODE) packages/js/test/ort/measure-browser-run.mjs
# Task 8: LOCAL-ONLY parity harness. Runs ONLY on the owner's machine: reads
# dummy-sample-ktp/ (must exist and be gitignored), runs our production wasm
# pipeline and ktp-kit 0.4.2 on each image, prints counts and per-field
# agreement categories only. Never in ci/test. Output: dist/parity/ (gitignored).
# `--gate` (opt-in, appended via PARITY_ARGS) exits nonzero when ours < ktp-kit.
.PHONY: parity-local
parity-local: build-wasm
	@if [ ! -f models/manifest.json ]; then echo "parity-local: models missing; run: node scripts/fetch-models.mjs"; exit 1; fi
	mkdir -p packages/js/test/wasm-integration/gen
	cd packages/js && ./node_modules/.bin/esbuild test/wasm-integration/ort-node-entry.ts --bundle --format=esm --platform=node --target=node26 --external:onnxruntime-web/wasm --outfile=test/wasm-integration/gen/ort-runner.mjs
	KTP_MODELS=$(CURDIR)/models $(NODE) packages/js/test/parity/parity-local.mjs --samples-dir $(CURDIR)/dummy-sample-ktp $(PARITY_ARGS)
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
