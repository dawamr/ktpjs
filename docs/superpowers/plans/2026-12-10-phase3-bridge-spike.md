# KTP OCR Engine — Phase 3 Async-Bridge SPIKE Plan

> **For agentic workers:** Execute tasks in order unless marked parallel. Use TDD where applicable. This plan covers the async-bridge spike only; do not implement Phase 3 WASM/SDK integration and do not commit. The coordinator commits.

**Goal:** Produce measured evidence whether standard Go 1.25 js/wasm can safely call a fake JS Promise-returning inference runner from Go pipeline interfaces. Recommend approach B or documented fallback A, then stop for owner review.

**Architecture:** Approach B remains selected: Go owns orchestration and `Detector`/`Recognizer` calls a thin `syscall/js` adapter only in `cmd/wasm` (`js && wasm`). Approach A (JS orchestration with Go stateless functions) is fallback if bridge correctness, lifecycle, overhead, or complexity fails owner review. A fake runner only; no ONNX, model assets, network downloads, or real KTP inputs.

**Tech Stack:** Go 1.25 standard compiler, Node 26 LTS (pinned baseline), standard `wasm_exec.js` copied by `make build-wasm`. Add no dependencies unless indispensable, justified, and exact-pinned. Browser/Worker check is optional only if feasible without a new heavy dependency.

**Spec:** `docs/superpowers/specs/2026-12-10-ktp-ocr-engine-design.md` §§4, 5, 10; `docs/adr/0001-go-onnx-integration-and-pipeline-ownership.md`.

## Global Constraints

- Spike only. Do not implement full WASM pipeline, SDK API, ONNX integration, models, worker SDK, or public/frozen `Detector`/`Recognizer`/Tensor contracts. Existing contracts are unstable placeholders.
- Keep every `syscall/js` reference inside `cmd/wasm` and behind `js && wasm`; native `go test ./...` must remain unaffected.
- Use fake JS inference functions and deterministic synthetic float tensors only. No identity data, model files, external requests, or downloads.
- Do not optimize memory copies (shared buffers/zero-copy/layout changes). Measure baseline copies and call overhead first; report actual measurements, commands, runtime version, sample count, tensor size, warm-up, summary statistic, and limitations. Never invent values or thresholds.
- Test both Go→JS returned Promise resolve and reject, JS→Go callback lifetime/release (including repeated calls), goroutine lifecycle, cancellation and AbortSignal semantics, worker termination mid-call, wrong-goroutine calls, re-entrancy, panic/JS exception propagation, and memory behavior for large tensors/repeated calls.
- A blocked goroutine is not evidence of non-deadlock: use bounded timeouts, watchdogs, and explicit completion/leak accounting. Document irrecoverable WASM instance/worker termination separately from recoverable cancellation.
- Prefer Node 26 using the checked-in Go toolchain's `wasm_exec.js`. Do not assume `GOOS=js GOARCH=wasm go test` executes in Node; use a dedicated fake-runner harness and explicit `go_js_wasm_exec` only if verified. Browser/Worker coverage is supplementary and must be labeled separately from Node evidence.
- ADR-0001 remains **Proposed** until owner review. Record pass/fail/inconclusive evidence per item and a recommendation, not an owner-approved decision.
- Stop after the spike, decision-record addendum, and evidence review. Do not proceed to integration; no commit.

## Review Focus

1. Event-loop progress while Go waits on JS Promise: resolve, reject, nested await, concurrent calls; watchdog tests must expose deadlock rather than hang CI.
2. `js.Func` ownership/release on success, rejection, cancellation, panic, and worker teardown; repeated-call callback count must return to baseline.
3. Cancellation races: AbortSignal before start, during pending call, and at settlement; distinguish signalling from actual interruption of an unabortable JS function.
4. Worker termination mid-call: parent-side rejection/termination behavior, bounded resource cleanup evidence, and later-call behavior (new worker versus terminated instance) must not imply resurrection of a dead Go runtime.
5. Wrong-goroutine and re-entrant `syscall/js` access: characterize runtime behavior safely in isolated subprocess/worker so a failure cannot wedge the main test process.
6. Panic and JS exception/error conversion: errors retain useful cause/category without leaking identity-like payloads or silently resolving.
7. Tensor memory lifecycle: input/output copy correctness, repeated large transfers, retained references, heap/WASM memory observations. Report GC/runtime limitations; do not claim deterministic zeroing or bounded memory from a short run.
8. Benchmark interpretation: separate bridge fixed call overhead from per-MB boundary-copy cost, fake runner work, warm-up, and Node-only results; no unsupported browser extrapolation.

---

### Task 1: Establish minimal Node wasm execution and harness contract [sequential]

**Files:**
- Create: `cmd/wasm/spike/main_js_wasm.go`, `cmd/wasm/spike/main_test.go`
- Create: `cmd/wasm/spike/README.md`
- Create: `packages/js/test/wasm-spike/runner.mjs`, `packages/js/test/wasm-spike/README.md`
- Modify: `Makefile`

**Interfaces — Produces:**
- Spike-only Go entry point, build-tagged `js && wasm`, exposes a test harness entry and stays independent of production SDK API.
- Node runner starts Go WASM with copied `wasm_exec.js`, installs a deterministic fake JS inference runner, records structured test results and exits nonzero on failure/timeout.
- Make target `test-wasm-spike` builds artifact under ignored temporary output, copies current Go toolchain's `wasm_exec.js`, and runs Node harness. Keep the target distinct from `build-wasm` / `make test` unless existing conventions make integration safe.

- [ ] **Step 1: Add failing harness contract tests** covering runner reports missing artifact, timeout, Go-side failure, and clean success; use temporary fixtures and no network.
- [ ] **Step 2:** Run Node harness tests → FAIL for absent contract/entry point.
- [ ] **Step 3:** Inspect Go 1.25 `wasm_exec.js` and `go_js_wasm_exec` compatibility; implement the smallest isolated fake-runner harness. No production imports or API changes.
- [ ] **Step 4:** Run `make test-wasm-spike` on Node 26 and record exact Go/Node versions and invocation. Also verify `GOOS=js GOARCH=wasm go test` behavior rather than assuming it uses Node; select an explicit runner if supported, otherwise document custom harness as test path.

### Task 2: Promise bridge and callback lifecycle probes [sequential; after Task 1]

**Files:**
- Create: `cmd/wasm/spike/bridge_js_wasm.go`, `cmd/wasm/spike/bridge_js_wasm_test.go`
- Modify: `packages/js/test/wasm-spike/runner.mjs`
- Modify: `cmd/wasm/spike/README.md`

**Interfaces — Produces:**
- Spike-local adapter implementing existing `pipeline.Detector` and `pipeline.Recognizer` only if their current signatures support the experiment; do not change signature/Tensor contracts. Otherwise record the minimal isolated test interface and explain why.
- Go→JS Promise-returning call pattern that waits without starving the JS event loop; success/error channel and callback lifecycle are explicit.
- Fake JS runner can resolve, reject, throw synchronously, delay, re-enter, and count callback invocations.

- [ ] **Step 1: Write failing probes** for Promise resolve/reject exactly once, concurrent calls, repeated callback use/release, synchronous JS exception, Promise rejection, Go panic conversion, nested/re-entrant call, and bounded timeout.
- [ ] **Step 2:** Run probes → FAIL/unsupported behavior captured; isolate process for potentially deadlocking cases.
- [ ] **Step 3:** Implement minimal spike-only adapter and safe cleanup (`js.Func.Release` on every terminal path). Never block the JS event-loop goroutine while awaiting Promise settlement; document execution assumptions.
- [ ] **Step 4:** Run probes repeatedly under Node 26, including stress count fixed in the test; verify no double settlement, stuck call, or callback count growth. Record raw outcomes and any runtime panic/exception.

### Task 3: Context cancellation, AbortSignal, termination, and goroutine lifecycle [sequential; after Task 2]

**Files:**
- Create: `cmd/wasm/spike/lifecycle_js_wasm_test.go`
- Modify: `packages/js/test/wasm-spike/runner.mjs`
- Modify: `cmd/wasm/spike/README.md`

**Interfaces — Produces:**
- Spike-local cancellation probe mapping Go `context.Context` cancellation to JS `AbortSignal` where possible; define whether runner receives signal and what cancellation can guarantee.
- Per-call tracking for goroutines/callbacks and completion; no production lifecycle API.

- [ ] **Step 1: Write failing tests** for cancel-before-call, cancel while Promise pending, race cancel/resolve and cancel/reject, AbortSignal observed by fake runner, worker termination mid-call, later call on terminated runtime, and goroutine/callback accounting after completion.
- [ ] **Step 2:** Run probes with bounded watchdogs → capture behavior; worker termination test uses child worker/process if available, so parent can assert exit/rejection without wedging the suite.
- [ ] **Step 3:** Implement minimal cancellation/cleanup logic only in spike code. Do not claim cancellation interrupts JS unless fake runner observes signal and settles; explain unabortable pending Promises.
- [ ] **Step 4:** Repeat lifecycle scenarios. Record resource accounting method and limitation: WASM runtime/worker reclamation may only be observable from the parent after termination, not from the terminated instance.

### Task 4: Deadlock/re-entrancy and error containment probes [parallel with Task 3 after Task 2]

**Files:**
- Create: `cmd/wasm/spike/safety_js_wasm_test.go`
- Modify: `packages/js/test/wasm-spike/runner.mjs`
- Modify: `cmd/wasm/spike/README.md`

**Interfaces — Produces:**
- Isolated probes for syscall/js call from wrong goroutine and re-entrant callbacks; classify success, controlled error, panic, hang, or unsupported with exact reproduction.
- Error mapping probes for JS exceptions, Promise rejection values, Go panic, cancellation, and unexpected result shapes; no sensitive payload output.

- [ ] **Step 1: Write failing tests** for wrong-goroutine access, re-entrancy, nested awaits, two concurrent calls, JS thrown exception, rejected Promise (Error and non-Error), Go panic, malformed result, and timeout watchdog.
- [ ] **Step 2:** Run hazardous probes in child Node processes with hard parent timeout; verify parent exits cleanly even if child hangs/crashes.
- [ ] **Step 3:** Add only minimal containment required for reproducible test; do not paper over runtime limitations with silent fallback or swallowed panic.
- [ ] **Step 4:** Verify each scenario returns controlled result or is clearly marked FAIL/unsupported; collect Go stack/runtime stderr for failure evidence.

### Task 5: Tensor copy and repeated-call measurements [parallel with Tasks 3–4 after Task 2]

**Files:**
- Create: `cmd/wasm/spike/memory_js_wasm_test.go`
- Modify: `packages/js/test/wasm-spike/runner.mjs`
- Modify: `cmd/wasm/spike/README.md`

**Interfaces — Produces:**
- Baseline copy-in/copy-out probes using synthetic `pipeline.Tensor{Shape, Data}` and JS typed arrays; fixed fake inference computation only.
- Reproducible benchmark output: call overhead and boundary-copy cost per MB, with toolchain/runtime, sizes, iterations, warm-up, median and spread. Include raw measurements; no invented figures or pass threshold.
- Repeated large-transfer lifecycle probe checks value integrity, retained references and observed Go/JS/WASM memory trend using available Node/runtime instrumentation.

- [ ] **Step 1: Write failing integrity/lifecycle tests** for representative small and large tensors, shape/data mismatch, round-trip correctness, repeated calls, and retained callback/buffer references.
- [ ] **Step 2:** Run tests → FAIL before copy implementation; validate benchmark harness records actual samples and metadata.
- [ ] **Step 3:** Implement straightforward copies only; avoid zero-copy/shared memory optimizations. Capture no-op bridge baseline separately from fake compute and copy cost.
- [ ] **Step 4:** Run warmed and repeated measurements on Node 26. Record all real numbers, GC policy, memory instrumentation and limits. Do not infer browser performance or assert bounded growth without evidence.

### Task 6: Optional real browser/Worker smoke test [parallel with Tasks 3–5; skip if no lightweight installed browser path]

**Files:**
- Create: `packages/js/test/wasm-spike/browser-worker.html` (only if runnable without adding a dependency)
- Create: `packages/js/test/wasm-spike/browser-worker.mjs` (only if suitable existing browser tooling is already installed)
- Modify: `cmd/wasm/spike/README.md`

**Interfaces — Produces:**
- Optional manual/browser-run smoke test for Go WASM start, fake Promise settle, AbortSignal, and worker termination. No CDN, network fetch, model, or real OCR.
- Results explicitly separated from Node evidence by browser/version/OS and manual versus automated status.

- [ ] **Step 1:** Inspect existing dependencies/tooling; do not install browser automation or heavy dependency solely for this check.
- [ ] **Step 2:** If feasible, write smoke test and run on an available browser/Worker; otherwise record “not run” and reason.
- [ ] **Step 3:** Record actual browser/version and exact scenarios verified; never generalize a single browser result to the browser matrix.

### Task 7: ADR-0001 evidence addendum, cleanup classification, and stop gate [sequential; after Tasks 3–6]

**Files:**
- Modify: `docs/adr/0001-go-onnx-integration-and-pipeline-ownership.md`
- Modify: `cmd/wasm/spike/README.md`
- Modify: `docs/OPEN-DECISIONS.md` only if the spike yields evidence that resolves/changes its exact-signatures item; preserve unresolved budget/browser decisions.
- Modify: `Makefile` only if verification target needs final correction.

**Interfaces — Produces:**
- ADR addendum with table of every required spike item, explicit PASS/FAIL/INCONCLUSIVE, command/environment, evidence link/path, measured figures or “not measured”, limitations, and recommendation B or fallback A. ADR status remains `Proposed` pending owner review.
- Explicit inventory labels every new code/artifact **KEEPABLE** (isolated tested harness utilities) or **THROWAWAY** (experiment scaffolding, benchmark outputs, generated WASM/temp artifacts); generated WASM and model-like binaries are not committed.
- A clear stop statement: no WASM/SDK integration beyond spike; owner must review evidence and accept recommendation before next phase work.

- [ ] **Step 1:** Draft evidence table from actual outputs. Ensure each ADR checklist item is independently assessed: goroutine lifecycle; Promise resolve/reject; callback lifecycle/leaks; blocking Promise wait/event-loop progress; context/AbortSignal; worker termination; wrong-goroutine/re-entrancy; panic/JS exceptions; large Tensor copies and repeated-call memory growth.
- [ ] **Step 2:** Self-review every claim against saved command output/measurement. Mark browser verification “not run” if only Node was tested. Do not turn inconclusive results into PASS.
- [ ] **Step 3:** Recommend B only if evidence supports reliable settlement, lifecycle cleanup, no unresolved deadlock/leak, and complexity/overhead acceptable to owner; otherwise recommend A per ADR fallback rule. No arbitrary numerical threshold: present measured overhead for owner judgment and first-benchmark revisit criterion.
- [ ] **Step 4:** Run `make test-wasm-spike`, `go test ./...`, `go vet ./...`, `make build-wasm`, `make check`, and relevant JS tests. Confirm native packages do not import syscall/js; inspect `git diff --check` and status for accidental models, generated binaries, dependency/lockfile churn, or out-of-scope integration. Stop for owner review; do not commit.

---

## Self-review

- **Spec coverage:** §4 B and A fallback, §5 cmd/wasm-only adapter and no premature copy optimization, §10 spike-first and stop-and-review gate covered by Tasks 1–7.
- **ADR checklist coverage:** goroutine lifecycle, Promise resolve/reject, callbacks, worker termination and deadlocks are directly exercised; owner-required expansions (AbortSignal, wrong goroutine, re-entrancy, errors/panics, large tensor copy/memory) are explicit in Tasks 2–5 and ADR evidence table.
- **Context coverage:** Read ADR-0001/0002, OPEN-DECISIONS, ARCHITECTURE, SECURITY, cmd/wasm, pipeline Tensor/interfaces, Makefile and JS package/tests. Existing Go contract currently provides `Detector.Detect(ctx context.Context, in Tensor) (Tensor, error)` and `Recognizer.Recognize(ctx context.Context, in Tensor) (Tensor, error)`; signatures remain unstable. `make build-wasm` copies `wasm_exec.js`; Node 26.13, Go 1.25.1 and pnpm 10.17.1 available. `GOOS=js GOARCH=wasm go test` smoke attempt invoked host exec and failed with `exec format error`; plan explicitly verifies supported Node runner rather than assuming direct test execution.
- **Review-focus audit:** event-loop blocked await (Task 2/4); callback release all outcomes (Task 2/3); cancellation races and unabortable Promise (Task 3); Worker teardown (Task 3/6); hazardous goroutine/reentrancy (Task 4); error containment (Task 4); tensor copies/memory (Task 5); benchmark validity (Task 5). No remaining high-risk checklist item lacks a task.
- **Scope:** Fake inference only; no ONNX, models, downloads, full integration, SDK behavior or signature freeze. Task 6 is explicitly optional; only actual Node evidence is claimed absent a real browser run.
- **Parallelism/order:** Task 1 precedes Task 2. Tasks 3, 4, 5 and optional 6 may run in parallel after Task 2 (distinct Go test files; runner/README shared edits require coordination or serialize those edits). Task 7 is serial after evidence collection.
- **Dependencies:** no new dependency planned. Browser tooling is used only if already installed; otherwise skipped and documented.
- **Deliverable gate:** ADR remains Proposed; plan ends at owner review. No implementation follow-through and no commit.
