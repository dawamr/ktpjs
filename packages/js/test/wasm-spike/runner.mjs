// THROWAWAY Phase 3 spike harness (plan Task 1). Node-only test driver for
// the Go wasm spike; not part of the SDK. Contract tests: runner.test.mjs.
// Usage: node runner.mjs <ktp-spike.wasm> <wasm_exec.js> [--scenario S] [--timeout MS]
// Scenarios: success | js-reject | go-fail | hang
//            | bridge-resolve | bridge-reject | bridge-sync-throw
//            | bridge-concurrent | bridge-nested | bridge-timeout
//            | bridge-callback-release | bridge-panic
// Exit codes: 0 report.ok; 1 failure/missing artifact; 124 timeout.
import fs from 'node:fs';
import { createRequire } from 'node:module';
import path from 'node:path';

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

// Deterministic fake JS inference runner: echoes a fixed output for any
// input tensor, or rejects, per scenario. No real inference, no model.
// Task 2 bridge scenarios use the same doubling rule as cmd/wasm/spike/bridge.go.
const doubled = (xs) => xs.map((x) => x * 2);
globalThis.__ktpFakeRunner = (_input) => {
  if (scenario === 'js-reject') {
    return Promise.reject(new Error('fake runner: rejected'));
  }
  if (scenario === 'bridge-resolve' || scenario === 'bridge-concurrent') {
    return Promise.resolve(doubled(Array.from(_input)));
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
    const input = Array.from(_input);
    if (input[0] === 7) globalThis.__ktpGoProbe(_input); // re-entrant Go callback
    return Promise.resolve(doubled(input));
  }
  if (scenario === 'bridge-callback-release') {
    for (let i = 0; i < 5; i++) globalThis.__ktpReuseProbe();
    return Promise.resolve(doubled(Array.from(_input)));
  }
  if (scenario === 'bridge-panic') {
    return Promise.resolve(Array.from(_input));
  }
  return Promise.resolve(new Float32Array([1, 2, 3, 4]));
};

// Task 2 helpers used by the bridge probes.
globalThis.__ktpInvokeReleased = () => {
  try {
    globalThis.__ktpReuseProbe();
    return 'returned normally';
  } catch (e) {
    return `threw: ${e && e.message ? e.message : String(e)}`;
  }
};

const go = new Go();
const bytes = fs.readFileSync(absoluteWasmPath);
const { instance } = await WebAssembly.instantiate(bytes, go.importObject);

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
process.stdout.write(`${JSON.stringify(report)}\n`);
process.exit(report.ok === true ? 0 : 1);
