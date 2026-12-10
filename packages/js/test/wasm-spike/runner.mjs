// THROWAWAY Phase 3 spike harness (plan Task 1). Node-only test driver for
// the Go wasm spike; not part of the SDK. Contract tests: runner.test.mjs.
// Usage: node runner.mjs <ktp-spike.wasm> <wasm_exec.js> [--scenario S] [--timeout MS]
// Scenarios: success | js-reject | go-fail | hang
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
globalThis.__ktpFakeRunner = (_input) => {
  if (scenario === 'js-reject') {
    return Promise.reject(new Error('fake runner: rejected'));
  }
  return Promise.resolve(new Float32Array([1, 2, 3, 4]));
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
