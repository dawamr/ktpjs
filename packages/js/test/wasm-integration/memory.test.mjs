// Memory lifecycle checks for the PRODUCTION wasm entry (plan Task 7).
//
// These checks are the regression gate for ADR-0001 addendum rule 5 ("every
// js.Func is released on every terminal path"). They drive the real
// __ktpInit/__ktpRecognize protocol with the deterministic fake runner and
// watch the Go instance's linear memory (`instance.exports.mem`), which is
// the only leak signal observable from Node without adding production code:
// a leaked js.Func leaves its wrapper and its Go-side table entry alive for
// the lifetime of the instance, and at 20,000 calls that shows up as
// unbounded growth of the wasm heap (measured: a scratch build with the
// bridge's `Release` calls removed grows 197 -> 512 pages; the production
// entry stays flat at 197).
//
// Scope: success path only. The abandonment/timeout path is covered
// functionally by wasm-integration.test.mjs (`timeout-abandon`); exercising
// it here would cost one 5 s runner timeout per call.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { createRequire } from 'node:module';
import path from 'node:path';
import { after, test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { Worker } from 'node:worker_threads';

const here = path.dirname(fileURLToPath(import.meta.url));
const wasmPath = process.env.KTP_WASM;
const wasmExecPath = process.env.KTP_WASM_EXEC;
const fixturePath = path.resolve(here, '../../../../tests/fixtures/tiny.png');

// CALLS is the post-warmup call count. 20,000 is where the scratch leak
// mutation becomes unambiguous (see the file header); below ~10,000 calls a
// leak of this size hides inside the instance's initial heap reserve.
const WARMUP_CALLS = 500;
const CALLS = 20_000;
const BATCH = 4_000;

function payload(shape, values) {
  const f32 = new Float32Array(values);
  return { shape, data: new Uint8Array(f32.buffer, f32.byteOffset, f32.byteLength) };
}

// fakeRunner is the same deterministic fake used by runner.mjs: no real
// inference, no models, no network.
function fakeRunner() {
  const ok = () => Promise.resolve(payload([4], [1, 2, 3, 4]));
  const counts = { detect: 0, recognize: 0 };
  return {
    counts,
    detect: () => {
      counts.detect++;
      return ok();
    },
    recognize: () => {
      counts.recognize++;
      return ok();
    },
  };
}

async function loadGo() {
  assert.ok(wasmPath && fs.existsSync(wasmPath), `missing artifact: ${wasmPath ?? '<none>'}`);
  assert.ok(
    wasmExecPath && fs.existsSync(wasmExecPath),
    `missing artifact: ${wasmExecPath ?? '<none>'}`,
  );
  const require = createRequire(import.meta.url);
  require(path.resolve(wasmExecPath)); // defines globalThis.Go
  const go = new Go();
  const bytes = fs.readFileSync(path.resolve(wasmPath));
  const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
  go.run(instance);
  for (let i = 0; !globalThis.__ktpGoReady && i < 500; i++) {
    await new Promise((r) => setTimeout(r, 10));
  }
  assert.ok(globalThis.__ktpGoReady, 'wasm entry never became ready');
  return instance;
}

// removeUnusedFuncs is a best-effort prompt for the Go GC. gojs's wasm_exec
// exposes the scheduler only to Go itself, so there is no way to force a Go
// collection from JS; the plateau assertions below are sized to be robust
// with or without one.
const pages = (instance) => instance.exports.mem.buffer.byteLength / 65536;

test('repeated recognizes do not grow the instance heap', async (t) => {
  const instance = await loadGo();
  const runner = fakeRunner();
  await globalThis.__ktpInit({ ...runner, modelVersion: 'task7-lifecycle' });

  const png = new Uint8Array(fs.readFileSync(fixturePath));
  for (let i = 0; i < WARMUP_CALLS; i++) await globalThis.__ktpRecognize(png);

  const baseline = pages(instance);
  const samples = [];
  for (let done = BATCH; done <= CALLS; done += BATCH) {
    for (let i = 0; i < BATCH; i++) await globalThis.__ktpRecognize(png);
    samples.push({ calls: WARMUP_CALLS + done, pages: pages(instance) });
  }
  const final = pages(instance);

  t.diagnostic(
    `wasm pages: baseline ${baseline}, samples ${samples.map((s) => s.pages).join(',')}`,
  );
  t.diagnostic(`runner calls: detect=${runner.counts.detect} recognize=${runner.counts.recognize}`);
  t.diagnostic(`node ${process.version} rss=${(process.memoryUsage().rss / 1048576).toFixed(1)}MB`);

  // Growth across the post-warmup run. The production entry plateaus at 197
  // pages; 8 pages (512 KiB) leaves headroom for allocator noise while the
  // scratch leak (197 -> 512 pages over the same run) fails by >30x.
  assert.ok(
    final - baseline <= 8,
    `wasm heap grew ${final - baseline} pages over ${CALLS} calls (baseline ${baseline}, final ${final})`,
  );
  // Second-half slope: a linear leak keeps growing after the plateau; a
  // one-off allocator warm-up does not.
  const half = samples[Math.floor(samples.length / 2) - 1].pages;
  assert.ok(
    final - half <= 4,
    `wasm heap still growing in the second half: ${half} -> ${final} pages`,
  );

  // The instance stays correct after the long run: exactly the runner call
  // counts the pipeline implies (detect + recognize once per recognize),
  // and the documented result contract still holds.
  assert.equal(runner.counts.detect, WARMUP_CALLS + CALLS);
  assert.equal(runner.counts.recognize, WARMUP_CALLS + CALLS);
  const result = JSON.parse(await globalThis.__ktpRecognize(png));
  assert.equal(result.meta.status, 'partial');
  assert.equal(result.meta.verification, 'unverified');
  assert.equal(Object.keys(result.fields).length, 14);
});

// workerSource is the teardown probe: a worker_threads worker that loads the
// production entry, runs N recognizes, reports, then stays alive until the
// parent terminates it (the Phase 3 dispose path: one instance per worker,
// terminated by the host, no resurrection).
const workerSource = `
const fs = require('node:fs');
const { parentPort, workerData } = require('node:worker_threads');
(async () => {
  require(workerData.wasmExecPath);
  const go = new Go();
  const { instance } = await WebAssembly.instantiate(fs.readFileSync(workerData.wasmPath), go.importObject);
  go.run(instance);
  while (!globalThis.__ktpGoReady) await new Promise((r) => setTimeout(r, 5));
  const f32 = new Float32Array([1, 2, 3, 4]);
  const data = new Uint8Array(f32.buffer, f32.byteOffset, f32.byteLength);
  const ok = () => Promise.resolve({ shape: [4], data });
  await globalThis.__ktpInit({ detect: ok, recognize: ok, modelVersion: 'task7-worker' });
  const png = new Uint8Array(fs.readFileSync(workerData.fixturePath));
  for (let i = 0; i < workerData.calls; i++) await globalThis.__ktpRecognize(png);
  parentPort.postMessage({ ok: true, calls: workerData.calls, pages: instance.exports.mem.buffer.byteLength / 65536 });
})().catch((e) => parentPort.postMessage({ ok: false, error: e.stack || String(e) }));
`;

function runWorker(calls) {
  return new Promise((resolve, reject) => {
    const worker = new Worker(workerSource, {
      eval: true,
      workerData: { wasmPath, wasmExecPath, fixturePath, calls },
    });
    const timer = setTimeout(() => {
      worker.terminate();
      reject(new Error(`worker did not report within 120s (calls=${calls})`));
    }, 120_000);
    worker.once('message', (msg) => {
      clearTimeout(timer);
      resolve({ worker, msg });
    });
    worker.once('error', (e) => {
      clearTimeout(timer);
      reject(e);
    });
  });
}

test('worker teardown releases the instance; a fresh worker still serves', async (t) => {
  const { worker, msg } = await runWorker(300);
  assert.deepEqual(msg.ok, true, msg.error);
  assert.equal(msg.calls, 300);

  // Terminating the worker is the only dispose path in Phase 3 (no
  // __ktpDispose in the JS protocol). The host must survive it and keep
  // serving; nothing leaks into this thread because the instance dies with
  // its worker's linear memory.
  await worker.terminate();
  t.diagnostic(`worker pages after 300 calls: ${msg.pages}`);

  const second = await runWorker(1);
  assert.deepEqual(second.msg.ok, true, second.msg.error);
  assert.equal(second.msg.calls, 1);
  await second.worker.terminate();

  // Parent thread health after two wasm instances came and went.
  t.diagnostic(`parent rss after teardown: ${(process.memoryUsage().rss / 1048576).toFixed(1)}MB`);
});

after(() => {
  // Nothing to release: each worker is terminated by its test, and the
  // main-thread instance lives in this process, which node:test exits with.
});
