import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const runner = path.join(here, 'runner.mjs');
const wasmExec = process.env.WASM_SPIKE_WASM_EXEC;
const wasmArtifact = process.env.WASM_SPIKE_WASM;

function runRunner(args, env = {}) {
  return spawnSync(process.execPath, [runner, ...args], {
    encoding: 'utf8',
    timeout: 60_000,
    env: { ...process.env, ...env },
  });
}

test('runner reports missing wasm artifact with nonzero exit', () => {
  const r = runRunner([path.join(here, 'does-not-exist.wasm'), wasmExec ?? 'x']);
  assert.notEqual(r.status, 0, `expected nonzero exit, got ${r.status}`);
  assert.match(r.stderr, /missing artifact/);
});

test('runner reports missing wasm_exec.js with nonzero exit', () => {
  const r = runRunner([wasmArtifact ?? 'x', path.join(here, 'does-not-exist.js')]);
  assert.notEqual(r.status, 0, `expected nonzero exit, got ${r.status}`);
  assert.match(r.stderr, /missing artifact/);
});

test('runner enforces timeout and exits nonzero', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'hang', '--timeout', '500']);
  assert.notEqual(r.status, 0, `expected nonzero exit, got ${r.status}`);
  assert.match(r.stderr, /timeout/);
});

test('clean success: fake runner echo is verified', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'success']);
  assert.equal(
    r.status,
    0,
    `expected exit 0, got ${r.status}\nstdout: ${r.stdout}\nstderr: ${r.stderr}`,
  );
  const report = JSON.parse(r.stdout);
  assert.equal(report.scenario, 'success');
  assert.equal(report.ok, true);
  assert.deepEqual(report.output, [1, 2, 3, 4]);
});

test('rejected fake runner promise is reported as Go-side failure', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'js-reject']);
  assert.equal(
    r.status,
    1,
    `expected exit 1, got ${r.status}\nstdout: ${r.stdout}\nstderr: ${r.stderr}`,
  );
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, false);
  assert.match(report.error, /fake runner: rejected/);
});

test('forced Go-side failure is reported with nonzero exit', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'go-fail']);
  assert.equal(
    r.status,
    1,
    `expected exit 1, got ${r.status}\nstdout: ${r.stdout}\nstderr: ${r.stderr}`,
  );
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, false);
  assert.match(report.error, /forced go-side failure/);
});
