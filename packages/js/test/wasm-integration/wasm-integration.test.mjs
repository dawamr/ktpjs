// Node integration contract tests for the PRODUCTION wasm entry (cmd/wasm),
// plan Task 4. Each scenario runs in its own Node process (or worker) so a
// hanging probe fails instead of wedging the suite. Run via `make test-wasm`
// (which builds dist/wasm/ktp-core.wasm + wasm_exec.js and exports
// KTP_WASM / KTP_WASM_EXEC).
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { Worker } from 'node:worker_threads';

const here = path.dirname(fileURLToPath(import.meta.url));
const runner = path.join(here, 'runner.mjs');
const wasm = process.env.KTP_WASM;
const wasmExec = process.env.KTP_WASM_EXEC;
const requiresWasm = !wasm || !wasmExec;
const fixture = path.resolve(here, '../../../../tests/fixtures/tiny.png');

function runScenario(scenario, { timeoutMs = 60_000 } = {}) {
  const r = spawnSync(process.execPath, [runner, '--scenario', scenario], {
    encoding: 'utf8',
    timeout: timeoutMs,
    env: process.env,
  });
  if (r.status !== 0) {
    assert.fail(`scenario ${scenario}: exit ${r.status}\nstdout: ${r.stdout}\nstderr: ${r.stderr}`);
  }
  return JSON.parse(r.stdout);
}

function contractResultChecks(report) {
  assert.equal(report.result.verification, 'unverified');
  assert.equal(report.result.fieldCount, 14, 'every contract field present');
  assert.deepEqual(report.result.fieldStatuses, ['missing']);
  assert.equal(report.result.modelVersion, 'task4-fake');
}

test('success: init + recognize over the synthetic PNG fixture', {
  skip: requiresWasm && 'requires built production artifact',
}, () => {
  const report = runScenario('success');
  assert.equal(report.ok, true, report.error);
  assert.equal(report.result.status, 'partial', 'stub decoder yields all-missing partial');
  contractResultChecks(report);
});

test('init-order: recognize before init rejects with not-initialized', {
  skip: requiresWasm && 'requires built production artifact',
}, () => {
  const report = runScenario('init-order');
  assert.equal(report.ok, true, report.error);
  assert.equal(report.preInitRejected, true);
  assert.equal(report.result.status, 'partial');
  contractResultChecks(report);
});

test('double-init: second init rejects (one instance, no resurrection)', {
  skip: requiresWasm && 'requires built production artifact',
}, () => {
  const report = runScenario('double-init');
  assert.equal(report.ok, true, report.error);
  assert.equal(report.doubleInitRejected, true);
  assert.equal(report.result.status, 'partial');
  contractResultChecks(report);
});

test('cancel: abandoned hanging detect call does not wedge the instance', {
  skip: requiresWasm && 'requires built production artifact',
  timeout: 30_000,
}, () => {
  const report = runScenario('cancel');
  assert.equal(report.ok, true, report.error);
  assert.match(report.result.firstWarning, /abandoned after timeout/);
  assert.equal(report.result.status, 'failed');
  assert.equal(report.result.warningCodes[0], 'PIPELINE_FAILED');
  assert.equal(report.secondStatus, 'partial', 'subsequent recognize still works');
});

test('runner-reject: JS runner rejection maps to PIPELINE_FAILED with cause', {
  skip: requiresWasm && 'requires built production artifact',
}, () => {
  const report = runScenario('runner-reject');
  assert.equal(report.ok, true, report.error);
  assert.match(report.result.firstWarning, /fake runner: rejected/);
  assert.match(report.result.firstWarning, /malformed|rejected/);
});

test('malformed-shape: resolve({shape:{}, ...}) rejects with malformed message', {
  skip: requiresWasm && 'requires built production artifact',
}, () => {
  const report = runScenario('malformed-shape');
  assert.equal(report.ok, true, report.error);
  assert.match(report.result.firstWarning, /malformed/);
  assert.match(report.result.firstWarning, /shape is not an array-like/);
});

test('malformed-rank: resolve with rank>8 shape rejects with malformed message', {
  skip: requiresWasm && 'requires built production artifact',
}, () => {
  const report = runScenario('malformed-rank');
  assert.equal(report.ok, true, report.error);
  assert.match(report.result.firstWarning, /malformed/);
  assert.match(report.result.firstWarning, /shape rank 9 exceeds maximum 8/);
});

test('timeout-abandon: never-settling runner promise is abandoned after timeout', {
  skip: requiresWasm && 'requires built production artifact',
  timeout: 30_000,
}, () => {
  const report = runScenario('timeout-abandon');
  assert.equal(report.ok, true, report.error);
  assert.match(report.result.firstWarning, /abandoned after timeout/);
  assert.equal(report.result.status, 'failed');
});

test('worker-terminate: parent survives terminating the worker mid-call; fresh worker serves', {
  skip: requiresWasm && 'requires built production artifact',
  timeout: 60_000,
}, () => {
  const workerOptions = {
    workerData: {
      scenario: 'worker-block',
      wasmPath: wasm,
      wasmExecPath: wasmExec,
      fixturePath: fixture,
    },
  };
  const blocked = new Worker(runner, workerOptions);
  const blockedReport = new Promise((resolve, reject) => {
    const watchdog = setTimeout(() => reject(new Error('worker never reported blocked')), 20_000);
    blocked.on('message', (msg) => {
      clearTimeout(watchdog);
      resolve(msg);
    });
    blocked.on('error', reject);
  }).finally(() => void blocked.terminate());

  // The worker posts {kind:'blocked'} once a recognize() is in flight inside
  // the Go runtime; the parent terminates it mid-call and must survive.
  return blockedReport.then(({ report }) => {
    assert.equal(report.ok, true, report.error);
    assert.equal(report.scenario, 'worker-block');

    const fresh = new Worker(runner, {
      workerData: {
        scenario: 'success',
        wasmPath: wasm,
        wasmExecPath: wasmExec,
        fixturePath: fixture,
      },
    });
    return new Promise((resolve, reject) => {
      const watchdog = setTimeout(() => reject(new Error('fresh worker never reported')), 30_000);
      fresh.on('message', (msg) => {
        clearTimeout(watchdog);
        resolve(msg);
      });
      fresh.on('error', reject);
    }).then(({ report: freshReport }) => {
      assert.equal(freshReport.ok, true, freshReport.error);
      assert.equal(freshReport.result.status, 'partial');
      return fresh.terminate();
    });
  });
});
