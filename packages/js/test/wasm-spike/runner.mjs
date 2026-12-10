// THROWAWAY Phase 3 spike harness (plan Tasks 1-5). Node-only test driver for
// the Go wasm spike; not part of the SDK. Contract tests: runner.test.mjs.
// Usage: node runner.mjs <ktp-spike.wasm> <wasm_exec.js> [--scenario S] [--timeout MS]
// Scenarios: success | js-reject | go-fail | hang
//            | bridge-resolve | bridge-reject | bridge-sync-throw
//            | bridge-concurrent | bridge-nested | bridge-timeout
//            | bridge-callback-release | bridge-panic
//            | lifecycle-cancel-before | lifecycle-cancel-pending
//            | lifecycle-race-cancel-resolve | lifecycle-race-cancel-reject
//            | lifecycle-abort-signal | lifecycle-goroutine-accounting
//            | lifecycle-block
//            | safety-wrong-goroutine | safety-deadlock
//            | safety-reject-error | safety-malformed
//            | safety-panic-recovered | safety-promise-callback
//            | memory-integrity | memory-benchmark
//            | memory-repeat-growth | memory-repeat-retain
// Exit codes: 0 report.ok; 1 failure/missing artifact; 124 timeout.
import fs from 'node:fs';
import { createRequire } from 'node:module';
import path from 'node:path';
import { isMainThread, parentPort, workerData } from 'node:worker_threads';

// Deterministic fake JS inference runner: echoes a fixed output for any
// input tensor, or rejects, per scenario. No real inference, no model.
// Task 2 bridge scenarios use the same doubling rule as cmd/wasm/spike/bridge.go.
// Task 3 lifecycle scenarios expose observable counters on __ktpLifecycle.
const doubled = (xs) => xs.map((x) => x * 2);

// installFakeRunner installs globalThis.__ktpFakeRunner and the Task 3
// lifecycle counters for the given scenario.
function installFakeRunner(scenario) {
  globalThis.__ktpLifecycle = {
    runnerCalls: 0,
    signalSeen: 0,
    abortedObserved: 0,
    lateSettles: 0,
    eventLoopTurns: 0,
  };
  globalThis.__ktpMemComputeMs = -1;
  globalThis.__ktpRetained = [];
  const lc = globalThis.__ktpLifecycle;

  globalThis.__ktpFakeRunner = (input, signal) => {
    lc.runnerCalls++;
    const xs = Array.from(input);

    // ---- Task 5 memory scenarios ----
    // input is a Uint8Array view over a copy Go made with js.CopyBytesToJS.
    // The fake compute is a deterministic doubling into a fresh Float32Array;
    // the compute time is recorded for the Go probe. The resolved value is a
    // Uint8Array view so Go can time js.CopyBytesToGo separately.
    if (scenario.startsWith('memory-')) {
      // Typed-array path: input is a Uint8Array Go filled with js.CopyBytesToJS.
      if (ArrayBuffer.isView(input)) {
        const f32 = new Float32Array(input.buffer, input.byteOffset, input.byteLength >> 2);
        const t0 = performance.now();
        const out = new Float32Array(f32.length);
        for (let i = 0; i < f32.length; i++) out[i] = f32[i] * 2;
        globalThis.__ktpMemComputeMs = performance.now() - t0;
        if (scenario === 'memory-repeat-retain') globalThis.__ktpRetained.push(out);
        return Promise.resolve(new Uint8Array(out.buffer, out.byteOffset, out.byteLength));
      }
      // Element-wise comparison path (plain JS array, Task 2 conversion).
      return Promise.resolve(doubled(xs));
    }

    // ---- Task 3 lifecycle scenarios ----
    if (scenario === 'lifecycle-cancel-before') {
      return Promise.resolve(doubled(xs)); // must never be invoked
    }
    if (scenario === 'lifecycle-cancel-pending') {
      return new Promise((resolve) => {
        globalThis.__ktpLateSettle = () => {
          lc.lateSettles++;
          resolve(doubled(xs));
        };
      });
    }
    if (scenario === 'lifecycle-race-cancel-resolve') {
      return new Promise((resolve) => {
        setTimeout(() => {
          lc.lateSettles++;
          resolve(doubled(xs));
        }, 200);
      });
    }
    if (scenario === 'lifecycle-race-cancel-reject') {
      return new Promise((_resolve, reject) => {
        setTimeout(() => {
          lc.lateSettles++;
          reject(new Error('fake runner: late rejection'));
        }, 200);
      });
    }
    if (scenario === 'lifecycle-abort-signal') {
      // Abortable fake runner: settles early when the signal aborts.
      return new Promise((resolve, reject) => {
        const timer = setTimeout(() => resolve(doubled(xs)), 1000);
        if (signal) {
          lc.signalSeen++;
          if (signal.aborted) {
            lc.abortedObserved++;
            clearTimeout(timer);
            reject(new Error('fake runner: aborted before start'));
            return;
          }
          signal.addEventListener('abort', () => {
            lc.abortedObserved++;
            clearTimeout(timer);
            reject(new Error('fake runner: aborted'));
          });
        }
      });
    }
    if (scenario === 'lifecycle-goroutine-accounting') {
      return Promise.resolve(doubled(xs));
    }
    if (scenario === 'lifecycle-block') {
      return new Promise(() => {}); // never settles; worker terminated mid-call
    }

    // ---- Task 4 safety scenarios ----
    if (scenario === 'safety-deadlock') {
      // Settles via timer: the callback that blocks the JS thread is invoked
      // from the event loop, so nothing can ever unblock it.
      return new Promise((resolve) => setTimeout(() => resolve(doubled(xs)), 200));
    }
    if (scenario === 'safety-reject-error') {
      return Promise.reject(new Error('fake runner: error rejection'));
    }
    if (scenario === 'safety-malformed') {
      // Resolve with non-tensor payloads; the Go probe classifies the outcome.
      if (xs[0] === 0) return Promise.resolve(null);
      if (xs[0] === 1) return Promise.resolve({ not: 'an array' });
      return Promise.resolve('not an array');
    }
    if (scenario === 'safety-promise-callback') {
      // Awaits a Promise returned by a Go callback (JS->Go nested await).
      return globalThis.__ktpPromiseProbe(xs).then((v) => doubled(Array.from(v)));
    }
    // safety-wrong-goroutine / safety-panic-recovered: resolve normally.
    if (scenario.startsWith('safety-')) {
      return Promise.resolve(doubled(xs));
    }

    // ---- Task 1/2 scenarios ----
    if (scenario === 'js-reject') {
      return Promise.reject(new Error('fake runner: rejected'));
    }
    if (scenario === 'bridge-resolve' || scenario === 'bridge-concurrent') {
      return Promise.resolve(doubled(xs));
    }
    if (scenario === 'bridge-reject') {
      return Promise.reject('fake runner: string rejection');
    }
    if (scenario === 'bridge-sync-throw') {
      throw new Error('fake runner: sync throw');
    }
    if (scenario === 'bridge-timeout') {
      return new Promise(() => {}); // never settles; exercises bounded abandonment
    }
    if (scenario === 'bridge-nested') {
      if (xs[0] === 7) globalThis.__ktpGoProbe(input); // re-entrant Go callback
      return Promise.resolve(doubled(xs));
    }
    if (scenario === 'bridge-callback-release') {
      for (let i = 0; i < 5; i++) globalThis.__ktpReuseProbe();
      return Promise.resolve(doubled(xs));
    }
    if (scenario === 'bridge-panic') {
      return Promise.resolve(Array.from(input));
    }
    return Promise.resolve(new Float32Array([1, 2, 3, 4]));
  };
}

// Task 2 helpers used by the bridge probes.
function installBridgeHelpers() {
  globalThis.__ktpInvokeReleased = () => {
    try {
      globalThis.__ktpReuseProbe();
      return 'returned normally';
    } catch (e) {
      return `threw: ${e?.message ?? String(e)}`;
    }
  };
}

// ---- Task 3: worker-termination mode (plan Task 3) ----
// When launched as a worker_threads Worker, load the spike wasm, run one
// scenario, post the report to the parent and stay alive until terminated.
// Node-only: worker_threads does not exist in browsers; the browser analog is
// a real Web Worker (Task 6, optional).
if (!isMainThread) {
  const { wasmPath, wasmExecPath, scenario } = workerData;
  const require = createRequire(import.meta.url);
  require(path.resolve(process.cwd(), wasmExecPath)); // defines globalThis.Go
  installFakeRunner(scenario);
  globalThis.__ktpSpikeScenario = scenario;
  globalThis.__ktpSpikeReport = (obj) => {
    parentPort.postMessage({ kind: 'report', report: obj });
  };
  const go = new Go();
  const bytes = fs.readFileSync(path.resolve(process.cwd(), wasmPath));
  const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
  go.run(instance); // blocking scenarios park forever until terminate
}

// ---- main-thread runner ----
if (isMainThread) {
  const args = process.argv.slice(2);
  function flag(name, fallback) {
    const i = args.indexOf(name);
    return i >= 0 && i + 1 < args.length ? args[i + 1] : fallback;
  }

  const wasmPath = args[0];
  const wasmExecPath = args[1];
  const scenario = flag('--scenario', 'success');
  const timeoutMs = Number(flag('--timeout', 30000));

  function fail(msg) {
    process.stderr.write(`spike: ${msg}\n`);
    process.exit(1);
  }

  if (!wasmPath || !fs.existsSync(wasmPath)) fail(`missing artifact: ${wasmPath ?? '<none>'}`);
  if (!wasmExecPath || !fs.existsSync(wasmExecPath))
    fail(`missing artifact: ${wasmExecPath ?? '<none>'}`);

  const absoluteWasmPath = path.resolve(process.cwd(), wasmPath);
  const absoluteWasmExecPath = path.resolve(process.cwd(), wasmExecPath);
  const require = createRequire(import.meta.url);
  require(absoluteWasmExecPath); // defines globalThis.Go from the Go toolchain copy

  let report = null;
  globalThis.__ktpSpikeReport = (obj) => {
    report = obj;
  };
  globalThis.__ktpSpikeScenario = scenario;

  installFakeRunner(scenario);
  installBridgeHelpers();

  const go = new Go();
  const bytes = fs.readFileSync(absoluteWasmPath);
  const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
  // Task 5 instrumentation: current WebAssembly.Memory buffer size.
  globalThis.__ktpWasmMemBytes = () => instance.exports.mem.buffer.byteLength;

  const timer = setTimeout(() => {
    process.stderr.write(`spike: timeout after ${timeoutMs}ms (scenario: ${scenario})\n`);
    process.exit(124);
  }, timeoutMs);

  try {
    await go.run(instance);
  } catch (err) {
    clearTimeout(timer);
    fail(`go runtime failed: ${err?.stack ?? err}`);
  }
  clearTimeout(timer);

  if (report === null) {
    fail(`go program finished without reporting (scenario: ${scenario})`);
  }
  if (scenario.startsWith('memory-')) {
    report.nodeRSSMB = Number((process.memoryUsage().rss / 1048576).toFixed(1));
  }
  process.stdout.write(`${JSON.stringify(report)}\n`);
  process.exit(report.ok === true ? 0 : 1);
}
