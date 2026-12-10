// THROWAWAY Phase 3 spike (plan Task 6): Web Worker entry for the browser
// smoke test. Classic worker (importScripts), no dependencies. Parent page:
// browser-worker.html. Not part of the SDK.
//
// Contract: parent posts { scenario, wasmURL, wasmExecURL }; worker installs
// the same fake runner behaviors as runner.mjs, loads the spike wasm and runs
// one scenario, posting { kind: 'report', report } back. Fatal scenarios
// (deadlock, panic) never report; the worker dies and the page observes it.
// Worker-load errors post { kind: 'worker-error', error }.

self.onmessage = async (e) => {
  const { scenario, wasmURL, wasmExecURL } = e.data;
  try {
    importScripts(wasmExecURL); // defines Go on the worker global
    installFakeRunner(scenario);
    installBridgeHelpers();
    self.__ktpSpikeScenario = scenario;
    self.__ktpSpikeReport = (obj) => self.postMessage({ kind: 'report', report: obj });
    const resp = await fetch(wasmURL);
    if (!resp.ok) throw new Error(`wasm fetch failed: HTTP ${resp.status}`);
    const bytes = await resp.arrayBuffer();
    const go = new Go();
    const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
    self.__ktpWasmMemBytes = () => instance.exports.mem.buffer.byteLength;
    // In a browser worker, a Go fatal error (panic/deadlock) calls go.exit
    // (console.warn only) and run() resolves: the worker thread itself stays
    // alive until the parent terminates it. Report the exit so the parent can
    // distinguish "Go instance exited" from "no report at all".
    await go.run(instance);
    self.postMessage({ kind: 'go-exit', exited: true });
  } catch (err) {
    self.postMessage({ kind: 'worker-error', error: String((err && err.stack) || err) });
  }
};

// Deterministic fake JS inference runner: port of runner.mjs installFakeRunner
// (Task 2-5 behaviors). No real inference, no model.
const doubled = (xs) => xs.map((x) => x * 2);

function installFakeRunner(scenario) {
  self.__ktpLifecycle = {
    runnerCalls: 0,
    signalSeen: 0,
    abortedObserved: 0,
    lateSettles: 0,
    eventLoopTurns: 0,
  };
  self.__ktpMemComputeMs = -1;
  self.__ktpRetained = [];
  const lc = self.__ktpLifecycle;

  self.__ktpFakeRunner = (input, signal) => {
    lc.runnerCalls++;
    const xs = Array.from(input);

    // ---- Task 5 memory scenarios (typed-array path) ----
    if (scenario.startsWith('memory-')) {
      if (ArrayBuffer.isView(input)) {
        const f32 = new Float32Array(input.buffer, input.byteOffset, input.byteLength >> 2);
        const t0 = performance.now();
        const out = new Float32Array(f32.length);
        for (let i = 0; i < f32.length; i++) out[i] = f32[i] * 2;
        self.__ktpMemComputeMs = performance.now() - t0;
        if (scenario === 'memory-repeat-retain') self.__ktpRetained.push(out);
        return Promise.resolve(new Uint8Array(out.buffer, out.byteOffset, out.byteLength));
      }
      return Promise.resolve(doubled(xs));
    }

    // ---- Task 3 lifecycle scenarios ----
    if (scenario === 'lifecycle-cancel-before') {
      return Promise.resolve(doubled(xs)); // must never be invoked
    }
    if (scenario === 'lifecycle-cancel-pending') {
      return new Promise((resolve) => {
        self.__ktpLateSettle = () => {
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
      return new Promise((resolve) => setTimeout(() => resolve(doubled(xs)), 200));
    }
    if (scenario === 'safety-reject-error') {
      return Promise.reject(new Error('fake runner: error rejection'));
    }
    if (scenario === 'safety-malformed') {
      if (xs[0] === 0) return Promise.resolve(null);
      if (xs[0] === 1) return Promise.resolve({ not: 'an array' });
      return Promise.resolve('not an array');
    }
    if (scenario === 'safety-promise-callback') {
      return self.__ktpPromiseProbe(xs).then((v) => doubled(Array.from(v)));
    }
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
      return new Promise(() => {}); // never settles; bounded abandonment
    }
    if (scenario === 'bridge-nested') {
      if (xs[0] === 7) self.__ktpGoProbe(input); // re-entrant Go callback
      return Promise.resolve(doubled(xs));
    }
    if (scenario === 'bridge-callback-release') {
      for (let i = 0; i < 5; i++) self.__ktpReuseProbe();
      return Promise.resolve(doubled(xs));
    }
    if (scenario === 'bridge-panic') {
      return Promise.resolve(Array.from(input));
    }
    return Promise.resolve(new Float32Array([1, 2, 3, 4]));
  };
}

// Task 2 helper used by the bridge-callback-release probe.
function installBridgeHelpers() {
  self.__ktpInvokeReleased = () => {
    try {
      self.__ktpReuseProbe();
      return 'returned normally';
    } catch (e) {
      return `threw: ${e?.message ?? String(e)}`;
    }
  };
}
