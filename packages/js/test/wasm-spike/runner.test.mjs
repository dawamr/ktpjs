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

// ---- Task 4 probes: deadlock/re-entrancy and error containment ----

test('safety-wrong-goroutine: js access from non-main goroutines is recorded', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'safety-wrong-goroutine']);
  assert.equal(r.status, 0, `expected exit 0\nstdout: ${r.stdout}\nstderr: ${r.stderr}`);
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, true, report.error);
  assert.equal(report.counts.failures, 0, 'no goroutine may fail a js call');
  assert.deepEqual(report.output, [18, 18, 18, 18]);
});

test('safety-deadlock: blocking a js.FuncOf callback awaiting the event loop is fatal or bounded', {
  skip: !wasmArtifact && 'requires built spike artifact',
  timeout: 30_000,
}, () => {
  const r = runRunner([
    wasmArtifact,
    wasmExec,
    '--scenario',
    'safety-deadlock',
    '--timeout',
    '8000',
  ]);
  assert.ok(
    r.status === 1 || r.status === 124,
    `expected crash or parent timeout, got exit ${r.status}\nstdout: ${r.stdout}\nstderr: ${r.stderr}`,
  );
  // Either the Go runtime detects the all-goroutines deadlock and crashes, or
  // the parent timeout bounds the hang. Record which one occurred.
  const crashed = /deadlock|panic|fatal/.test(`${r.stdout}\n${r.stderr}`);
  const timedOut = r.status === 124 && /timeout/.test(r.stderr);
  assert.ok(
    crashed || timedOut,
    `no deadlock evidence captured\nstdout: ${r.stdout}\nstderr: ${r.stderr}`,
  );
});

test('safety-reject-error: Error rejection keeps cause and kind in the mapped error', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'safety-reject-error']);
  assert.equal(r.status, 0, `expected exit 0\nstdout: ${r.stdout}\nstderr: ${r.stderr}`);
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, true, 'mapping must succeed, the probe is not the caller');
  assert.match(report.error, /promise rejected with error reason/);
  assert.match(report.error, /fake runner: error rejection/);
  assert.equal(report.counts.settleAttempts, 1);
});

test('safety-malformed: non-tensor resolutions are classified; silent empty output and panic fail', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'safety-malformed']);
  const report = JSON.parse(r.stdout);
  const classifications = report.detail.classifications;
  assert.equal(
    classifications.null,
    'undetected-empty',
    'resolve(null) must be recorded as undetected',
  );
  assert.equal(
    classifications.object,
    'panic',
    'resolve({no length}) must be recorded as a callback panic',
  );
  assert.equal(
    classifications.string,
    'undetected-empty',
    'resolve(text) must be recorded as undetected',
  );
  assert.equal(report.ok, false, 'undetected or panicking adapter must fail the probe');
  assert.match(report.error, /not detected/);
  assert.equal(r.status, 1, `expected exit 1\nstdout: ${r.stdout}\nstderr: ${r.stderr}`);
});

test('safety-panic-recovered: recover inside the callback body keeps the instance alive', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'safety-panic-recovered']);
  assert.equal(r.status, 0, `expected exit 0\nstdout: ${r.stdout}\nstderr: ${r.stderr}`);
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, true, report.error);
  assert.match(report.error, /contained by recover/);
  assert.deepEqual(
    report.output,
    [6, 6, 6, 6],
    'bridge call must still settle after the recovered panic',
  );
});

test('safety-promise-callback: Go callback returning a Promise is awaited by JS', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'safety-promise-callback']);
  assert.equal(r.status, 0, `expected exit 0\nstdout: ${r.stdout}\nstderr: ${r.stderr}`);
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, true, report.error);
  assert.equal(report.counts.probeRuns, 1, 'Go promise-returning callback must run exactly once');
  assert.deepEqual(report.output, [10, 10, 10, 10], 'JS must await the Go-returned Promise value');
});

// ---- Task 3 probes: cancellation, AbortSignal, termination, goroutine lifecycle ----

function lifecycleCounts(report) {
  return report.counts ?? {};
}

test('lifecycle-cancel-before: cancelled context never invokes the runner', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'lifecycle-cancel-before']);
  assert.equal(r.status, 0, `expected exit 0\nstdout: ${r.stdout}\nstderr: ${r.stderr}`);
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, true, report.error);
  assert.match(report.error, /context canceled/);
  assert.equal(lifecycleCounts(report).runnerCalls, 0, 'runner must not be invoked');
  assert.equal(lifecycleCounts(report).guardAttempts, 0);
});

test('lifecycle-cancel-pending: cancel returns promptly, JS promise left pending', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'lifecycle-cancel-pending']);
  assert.equal(r.status, 0, `expected exit 0\nstdout: ${r.stdout}\nstderr: ${r.stderr}`);
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, true, report.error);
  assert.match(report.error, /context canceled/);
  const counts = lifecycleCounts(report);
  assert.equal(counts.guardAttempts, 0, 'no settlement after cancellation');
  assert.equal(counts.lateSettles, 1, 'JS late settle must still fire (uninterrupted)');
  assert.equal(counts.eventLoopTurns, 1, 'event loop progresses after cancel');
  assert.ok(
    counts.cancelElapsedMs < 5000,
    `cancel returned in ${counts.cancelElapsedMs}ms, want bounded`,
  );
});

test('lifecycle-race-cancel-resolve: cancel wins the race against a later resolve', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'lifecycle-race-cancel-resolve']);
  assert.equal(r.status, 0, `expected exit 0\nstdout: ${r.stdout}\nstderr: ${r.stderr}`);
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, true, report.error);
  assert.match(report.error, /context canceled/);
  const counts = lifecycleCounts(report);
  assert.equal(counts.lateSettles, 1, 'unabortable JS timer still settles the promise');
  assert.equal(counts.guardAttempts, 0, 'Go no longer observes the late settle');
});

test('lifecycle-race-cancel-reject: cancel wins the race against a later rejection', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'lifecycle-race-cancel-reject']);
  assert.equal(r.status, 0, `expected exit 0\nstdout: ${r.stdout}\nstderr: ${r.stderr}`);
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, true, report.error);
  assert.match(report.error, /context canceled/);
  const counts = lifecycleCounts(report);
  assert.equal(counts.lateSettles, 1);
  assert.equal(counts.guardAttempts, 0);
});

test('lifecycle-abort-signal: AbortSignal is observed by the fake runner and settles it', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'lifecycle-abort-signal']);
  assert.equal(r.status, 0, `expected exit 0\nstdout: ${r.stdout}\nstderr: ${r.stderr}`);
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, true, report.error);
  const counts = lifecycleCounts(report);
  assert.equal(counts.signalSeen, 1, 'runner must receive the AbortSignal');
  assert.equal(counts.abortedObserved, 1, 'runner must observe abort before settling');
  assert.match(report.error, /context canceled|aborted/);
});

test('lifecycle-goroutine-accounting: tracked goroutines all exit, no growth', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'lifecycle-goroutine-accounting']);
  assert.equal(r.status, 0, `expected exit 0\nstdout: ${r.stdout}\nstderr: ${r.stderr}`);
  const report = JSON.parse(r.stdout);
  assert.equal(report.ok, true, report.error);
  const counts = lifecycleCounts(report);
  assert.equal(counts.spawned, 16);
  assert.equal(counts.exited, 16, 'every tracked goroutine must exit');
  assert.equal(counts.leaked, 0);
  assert.ok(
    counts.numGoroutineAfter <= counts.numGoroutineBefore + 2,
    `goroutines before=${counts.numGoroutineBefore} after=${counts.numGoroutineAfter}`,
  );
});

test('lifecycle-worker-terminate: parent survives terminate mid-call; dead runtime is not resurrectable', {
  skip: (!wasmArtifact || !wasmExec) && 'requires built spike artifact',
}, async () => {
  const { Worker } = await import('node:worker_threads');
  const workerOptions = {
    workerData: {
      wasmPath: wasmArtifact,
      wasmExecPath: wasmExec,
      scenario: 'lifecycle-block',
    },
  };
  const blocked = await new Promise((resolve, reject) => {
    const w = new Worker(runner, workerOptions);
    const watchdog = setTimeout(
      () => reject(new Error('worker never reported blocked (deadlock?)')),
      20_000,
    );
    w.on('message', (msg) => {
      clearTimeout(watchdog);
      void w.terminate();
      resolve(msg);
    });
    w.on('error', (e) => {
      clearTimeout(watchdog);
      reject(e);
    });
  });
  assert.equal(
    blocked.report?.detail?.blocked,
    true,
    'Go must report blocked state before terminate',
  );

  const dead = new Worker(runner, workerOptions);
  await new Promise((resolve) => {
    dead.on('message', resolve);
  });
  const term = await dead.terminate();
  assert.equal(typeof term, 'number', 'terminate must resolve with an exit code');
  // Node 26: postMessage to a terminated worker neither throws nor emits an
  // 'error' event; it is silently dropped. Record that and verify no error
  // surfaces (dead runtime is unreachable, not resurrectable).
  let deadError = null;
  dead.on('error', (e) => {
    deadError = e;
  });
  try {
    dead.postMessage({ resurrect: true });
  } catch (e) {
    deadError = e;
  }
  await new Promise((r) => setTimeout(r, 250));
  assert.equal(deadError, null, 'postMessage to a terminated worker must be silently dropped');

  const fresh = new Worker(runner, {
    workerData: {
      wasmPath: wasmArtifact,
      wasmExecPath: wasmExec,
      scenario: 'success',
    },
  });
  const freshReport = await new Promise((resolve, reject) => {
    const watchdog = setTimeout(() => reject(new Error('fresh worker never reported')), 20_000);
    fresh.on('message', (msg) => {
      clearTimeout(watchdog);
      resolve(msg);
    });
    fresh.on('error', (e) => {
      clearTimeout(watchdog);
      reject(e);
    });
  });
  assert.equal(
    freshReport.report?.ok,
    true,
    'fresh worker must run a clean call after termination',
  );
  await fresh.terminate();
});

test('bridge-panic: Go panic inside settlement callback is captured as failure evidence', {
  skip: !wasmArtifact && 'requires built spike artifact',
}, () => {
  const r = runRunner([wasmArtifact, wasmExec, '--scenario', 'bridge-panic']);
  assert.equal(
    r.status,
    1,
    `expected exit 1 (panic must escape, not hang)\nstdout: ${r.stdout}\nstderr: ${r.stderr}`,
  );
  assert.notEqual(r.status, 124, 'runner must not be killed by timeout (panic must escape)');
  // wasm_exec.js routes the Go runtime's stdout writes (panic dump) to
  // process.stdout; the "exit code: 2" line lands on stderr.
  assert.match(r.stdout, /panic: bridge: deliberate probe panic/);
  assert.match(
    r.stdout,
    /syscall\/js\.handleEvent/,
    'panic escapes through the js event dispatcher (syscall/js.handleEvent stack)',
  );
  assert.match(r.stderr, /exit code: 2/, 'Go program exits nonzero after the panic');
});
