// Node integration driver for the PRODUCTION wasm entry (cmd/wasm, plan
// Task 4). Loads the built dist/wasm/ktp-core.wasm with the Go toolchain's
// wasm_exec.js, installs the deterministic Phase 3 fake inference runner,
// and exercises the documented __ktpInit/__ktpRecognize protocol. One JSON
// report on stdout; exit 0 iff the scenario's own checks pass.
//
// Usage:
//   node runner.mjs --scenario S          (main thread; env KTP_WASM, KTP_WASM_EXEC)
//   worker mode: new Worker(runner.mjs, { workerData: { scenario, wasmPath, wasmExecPath } })
//
// Scenarios: success | init-order | double-init | cancel | runner-reject
//            | malformed-shape | malformed-rank | timeout-abandon
//            | worker-block (worker mode only)
import fs from 'node:fs';
import { createRequire } from 'node:module';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { isMainThread, parentPort, workerData } from 'node:worker_threads';

const here = path.dirname(fileURLToPath(import.meta.url));

// ---- deterministic fake runner (no real inference, no model) ----

// tensorPayload mirrors the adapter contract: {shape: number[], data:
// Uint8Array} with little-endian float32 bytes.
function payload(shape, values) {
  const f32 = new Float32Array(values);
  return { shape, data: new Uint8Array(f32.buffer, f32.byteOffset, f32.byteLength) };
}

// The fake satisfies the REAL pipeline contract so the Go stages run end to
// end: detect returns a [1,1,H,W] probability map with one high-probability
// rectangle; recognize returns an all-blank [N,T,C] CTC output
// (C = len(labels)+1 = 5) so every field stays missing and the result stays
// partial.
const FAKE_CLASSES = 5; // fake charset 'A\nB\nC\n ' + blank class 0
function okDetectPayload(shape) {
  const [, h, w] = shape;
  const f32 = new Float32Array(h * w);
  for (let y = Math.max(1, h >> 3); y < h - (h >> 3); y++) {
    for (let x = Math.max(1, w >> 3); x < w - (w >> 3); x++) {
      f32[y * w + x] = 0.9;
    }
  }
  return payload([1, 1, h, w], f32);
}
function okRecognizePayload(shape) {
  const [n, , , w] = shape;
  return payload([n, w, FAKE_CLASSES], new Float32Array(n * w * FAKE_CLASSES)); // all blank
}

// makeRunner(scenario) returns the {detect, recognize} fakes. Call counters
// let one scenario mix a broken first call with a working second call.
function makeRunner(scenario, hooks = {}) {
  const counts = { detect: 0, recognize: 0 };
  const hang = () => new Promise(() => {}); // never settles (abandonment probe)

  const detect = (input, _signal) => {
    counts.detect++;
    hooks.onDetect?.(counts.detect);
    if (scenario === 'runner-reject') {
      return Promise.reject(new Error('fake runner: rejected'));
    }
    if (scenario === 'malformed-shape') {
      // Resolves with a non-array-like shape: {} (review finding 1 shape).
      return Promise.resolve({ shape: {}, data: new Uint8Array(0) });
    }
    if (scenario === 'malformed-rank') {
      // Resolves with a rank-9 shape: above the adapter's maximum rank of 8.
      return Promise.resolve({ shape: [1, 1, 1, 1, 1, 1, 1, 1, 1], data: new Uint8Array(0) });
    }
    if ((scenario === 'cancel' && counts.detect === 1) || scenario === 'worker-block')
      return hang();
    if (scenario === 'timeout-abandon') return hang();
    return Promise.resolve(okDetectPayload(input.shape));
  };
  const recognize = (input, _signal) => {
    counts.recognize++;
    return Promise.resolve(okRecognizePayload(input.shape));
  };
  return { detect, recognize, counts };
}

// loadGo loads the Go toolchain's wasm_exec.js and instantiates the
// production entry; resolves once __ktpGoReady is observable.
async function loadGo(wasmPath, wasmExecPath) {
  if (!wasmPath || !fs.existsSync(wasmPath))
    throw new Error(`missing artifact: ${wasmPath ?? '<none>'}`);
  if (!wasmExecPath || !fs.existsSync(wasmExecPath)) {
    throw new Error(`missing artifact: ${wasmExecPath ?? '<none>'}`);
  }
  const require = createRequire(import.meta.url);
  require(path.resolve(wasmExecPath)); // defines globalThis.Go
  const go = new Go();
  const bytes = fs.readFileSync(path.resolve(wasmPath));
  const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
  go.run(instance); // main blocks forever on select{}; JS drives the adapter
  for (let i = 0; !globalThis.__ktpGoReady && i < 200; i++) {
    await new Promise((r) => setTimeout(r, 10));
  }
  if (!globalThis.__ktpGoReady) throw new Error('wasm entry never became ready');
  return instance;
}

// runScenario drives one protocol scenario; returns the JSON report object.
async function runScenario(scenario, wasmPath, wasmExecPath, fixturePath) {
  const report = { scenario, ok: false, error: null };
  // Set when the fake detect is first invoked; worker-block uses it so the
  // posted report lands deterministically mid-call, not merely "in flight".
  let detectStarted = null;
  const runner = makeRunner(scenario, {
    onDetect: (n) => {
      if (n === 1) detectStarted?.();
    },
  });
  try {
    const fixture = fs.readFileSync(fixturePath);
    const png = new Uint8Array(fixture);

    if (scenario === 'worker-block') {
      // Worker-mode helper: start a recognize whose detect call hangs; the
      // fake detect resolves `detectStarted` the moment the Go pipeline
      // invokes it, then the worker reports ready and stays alive until
      // the parent terminates it mid-call.
      await loadGo(wasmPath, wasmExecPath);
      await globalThis.__ktpInit({ ...runner, charset: 'A\nB\nC\n ', modelVersion: 'task4-fake' });
      const firstDetect = new Promise((resolve) => {
        detectStarted = resolve;
      });
      void globalThis.__ktpRecognize(png).catch(() => {});
      await firstDetect;
      report.ok = true;
      parentPort.postMessage({ kind: 'report', report });
      return report; // stay alive until terminated
    }

    if (scenario === 'init-order') {
      // __ktpRecognize before __ktpInit must reject, never resolve.
      let beforeInitError = null;
      try {
        if (typeof globalThis.__ktpRecognize !== 'function') {
          throw new TypeError('ktp: not initialized; __ktpRecognize is not loaded yet');
        }
        await globalThis.__ktpRecognize(png);
      } catch (e) {
        beforeInitError = e;
      }
      if (!beforeInitError) throw new Error('recognize before init did not reject');
      if (!/not initialized/.test(String(beforeInitError))) {
        throw new Error(`unexpected pre-init rejection: ${beforeInitError}`);
      }
      report.preInitRejected = true;
    }

    await loadGo(wasmPath, wasmExecPath);
    const t0 = performance.now();
    await globalThis.__ktpInit({ ...runner, charset: 'A\nB\nC\n ', modelVersion: 'task4-fake' });
    report.initMs = Math.round(performance.now() - t0);

    if (scenario === 'double-init') {
      let secondError = null;
      try {
        await globalThis.__ktpInit({ ...runner, charset: 'A\nB\nC\n ', modelVersion: 'again' });
      } catch (e) {
        secondError = e;
      }
      if (!secondError) throw new Error('second __ktpInit did not reject');
      if (!/already initialized/.test(String(secondError))) {
        throw new Error(`unexpected double-init rejection: ${secondError}`);
      }
      report.doubleInitRejected = true;
    }

    // One recognize over the synthetic PNG fixture.
    const text = await globalThis.__ktpRecognize(png);
    const result = JSON.parse(text);
    report.result = {
      status: result.meta?.status,
      verification: result.meta?.verification,
      modelVersion: result.meta?.modelVersion,
      fieldCount: Object.keys(result.fields ?? {}).length,
      fieldStatuses: [...new Set(Object.values(result.fields ?? {}).map((f) => f.status))],
      warningCodes: (result.warnings ?? []).map((w) => w.code),
      firstWarning: result.warnings?.[0]?.message ?? null,
    };

    const expectFailed = [
      'runner-reject',
      'malformed-shape',
      'malformed-rank',
      'timeout-abandon',
    ].includes(scenario);
    if (expectFailed) {
      if (report.result.status !== 'failed') {
        throw new Error(`expected status failed, got ${report.result.status}`);
      }
      if (report.result.warningCodes[0] !== 'PIPELINE_FAILED') {
        throw new Error(`expected PIPELINE_FAILED, got ${report.result.warningCodes[0]}`);
      }
      const msg = report.result.firstWarning ?? '';
      if (scenario === 'runner-reject' && !/fake runner: rejected/.test(msg)) {
        throw new Error(`runner rejection not mapped: ${msg}`);
      }
      if (
        scenario === 'malformed-shape' &&
        !/malformed result: shape is not an array-like/.test(msg)
      ) {
        throw new Error(`malformed {} shape not mapped: ${msg}`);
      }
      if (
        scenario === 'malformed-rank' &&
        !/malformed result: shape rank 9 exceeds maximum 8/.test(msg)
      ) {
        throw new Error(`malformed rank>8 not mapped: ${msg}`);
      }
      if (scenario === 'timeout-abandon' && !/abandoned after timeout/.test(msg)) {
        throw new Error(`timeout abandonment not mapped: ${msg}`);
      }
      report.ok = true;
      return report;
    }

    if (scenario === 'cancel') {
      // Call 1 hangs in detect: the bridge abandons it after the bounded
      // runner timeout and the call resolves a PIPELINE_FAILED result whose
      // message says the promise was abandoned. The instance must stay
      // usable: call 2 (and its runner) works.
      if (!/abandoned after timeout/.test(report.result.firstWarning ?? '')) {
        throw new Error(`first call not abandoned: ${report.result.firstWarning}`);
      }
      const second = JSON.parse(await globalThis.__ktpRecognize(png));
      if (second.meta?.status !== 'partial') {
        throw new Error(`second call after abandon: ${second.meta?.status}`);
      }
      if (runner.counts.detect !== 2) {
        throw new Error(`expected 2 detect calls, got ${runner.counts.detect}`);
      }
      report.secondStatus = second.meta.status;
      report.ok = true;
      return report;
    }

    // success / init-order / double-init: partial result, all fields present
    // and missing (stub decoder), verification forced to unverified.
    if (report.result.status !== 'partial') {
      throw new Error(`expected status partial, got ${report.result.status}`);
    }
    if (report.result.verification !== 'unverified') {
      throw new Error(`expected verification unverified, got ${report.result.verification}`);
    }
    if (report.result.fieldCount !== 14) {
      throw new Error(`expected 14 contract fields, got ${report.result.fieldCount}`);
    }
    if (report.result.fieldStatuses.join(',') !== 'missing') {
      throw new Error(`expected every field missing, got ${report.result.fieldStatuses}`);
    }
    if (report.result.modelVersion !== 'task4-fake') {
      throw new Error(`modelVersion not echoed: ${report.result.modelVersion}`);
    }
    report.ok = true;
    return report;
  } catch (e) {
    report.error = e?.stack ?? String(e);
    return report;
  }
}

// ---- worker_threads mode ----
if (!isMainThread) {
  const { scenario, wasmPath, wasmExecPath, fixturePath } = workerData;
  const report = await runScenario(scenario, wasmPath, wasmExecPath, fixturePath);
  parentPort.postMessage({ kind: 'report', report });
  // stay alive until the parent terminates this worker
}

// ---- main-thread mode ----
if (isMainThread) {
  const args = process.argv.slice(2);
  const flag = (name, fallback) => {
    const i = args.indexOf(name);
    return i >= 0 && i + 1 < args.length ? args[i + 1] : fallback;
  };
  const scenario = flag('--scenario', 'success');
  const wasmPath = process.env.KTP_WASM;
  const wasmExecPath = process.env.KTP_WASM_EXEC;
  const fixturePath = path.resolve(here, '../../../../tests/fixtures/tiny.png');

  const timeoutMs = Number(flag('--timeout', 60_000));
  const timer = setTimeout(() => {
    process.stderr.write(`runner: timeout after ${timeoutMs}ms (scenario: ${scenario})\n`);
    process.exit(124);
  }, timeoutMs);

  try {
    const report = await runScenario(scenario, wasmPath, wasmExecPath, fixturePath);
    clearTimeout(timer);
    process.stdout.write(`${JSON.stringify(report)}\n`);
    process.exit(report.ok === true ? 0 : 1);
  } catch (e) {
    clearTimeout(timer);
    process.stderr.write(`runner: ${e?.stack ?? e}\n`);
    process.exit(1);
  }
}
