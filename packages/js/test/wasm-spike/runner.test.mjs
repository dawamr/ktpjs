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

// ---- Task 2 probes: Promise bridge and callback lifecycle ----

test('bridge-resolve: promise resolves exactly once with doubled echo', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'bridge-resolve']);
  assert.equal(r.status, 0, `expected exit 0\nstdout: ${r.stdout}\nstderr: ${r.stderr}`);
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, true, report.error);
  assert.deepEqual(report.output, [2, 4, 6, 8]);
  assert.equal(report.counts.settleAttempts, 1, 'promise must settle exactly once');
  assert.equal(report.counts.microtaskChecks, 1);
});

test('bridge-reject: non-Error rejection reason is mapped to a Go error', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'bridge-reject']);
  assert.equal(r.status, 1, `expected exit 1\nstdout: ${r.stdout}\nstderr: ${r.stderr}`);
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, false);
  assert.match(report.error, /fake runner: string rejection/);
  assert.equal(report.counts.settleAttempts, 1);
});

test('bridge-sync-throw: synchronous JS exception is recovered and mapped', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'bridge-sync-throw']);
  assert.equal(r.status, 1, `expected exit 1\nstdout: ${r.stdout}\nstderr: ${r.stderr}`);
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, false);
  assert.match(report.error, /sync throw/);
});

test('bridge-concurrent: 8 concurrent calls all settle with correct values', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'bridge-concurrent']);
  assert.equal(r.status, 0, `expected exit 0\nstdout: ${r.stdout}\nstderr: ${r.stderr}`);
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, true, report.error);
  assert.equal(report.counts.calls, 8);
  assert.equal(report.counts.settled, 8);
});

test('bridge-nested: re-entrant Go->JS call inside a Go callback still settles', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'bridge-nested']);
  assert.equal(r.status, 0, `expected exit 0\nstdout: ${r.stdout}\nstderr: ${r.stderr}`);
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, true, report.error);
  assert.equal(report.counts.nestedCalls, 1);
  assert.deepEqual(report.output, [14, 14, 14, 14]);
  assert.deepEqual(report.detail.nestedOutput, [6, 6, 6, 6]);
});

test('bridge-timeout: unsettled promise is abandoned by a bounded timeout', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'bridge-timeout']);
  assert.equal(r.status, 0, `expected exit 0\nstdout: ${r.stdout}\nstderr: ${r.stderr}`);
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, true, report.error);
  assert.match(report.error, /abandoned after timeout/);
});

test('bridge-callback-release: released callback use is a controlled failure', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'bridge-callback-release']);
  assert.equal(r.status, 0, `expected exit 0\nstdout: ${r.stdout}\nstderr: ${r.stderr}`);
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, true, report.error);
  assert.match(report.error, /released/);
  assert.equal(report.counts.reuseCalls, 5);
  assert.equal(
    report.counts.reuseCallsAfterReinvocation,
    5,
    'a released js.Func must not execute its Go body again',
  );
});

test('bridge-panic: Go panic inside settlement callback is captured as failure evidence', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'bridge-panic']);
  assert.notEqual(r.status, 0, `expected nonzero exit\nstdout: ${r.stdout}\nstderr: ${r.stderr}`);
});
