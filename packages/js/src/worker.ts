import { KtpInitError, KtpIntegrityError } from './errors';
import { parseWorkerInbound, type WorkerInboundMessage } from './protocol';
import type { KtpResult } from './types';
import { loadWasm, resolveIntegrityMode } from './wasmLoader';

/**
 * Classic Web Worker entry (Phase 3). Constructed with `name` carrying the
 * worker config as JSON: `{ wasmPath, integrity, sha256 }`. The worker:
 *   1. importScripts the Go `wasm_exec.js` glue from `${wasmPath}` (note:
 *      executed BEFORE the wasm integrity check and therefore outside the
 *      integrity scope, which covers `ktp-core.wasm` only),
 *   2. fetches and integrity-checks `ktp-core.wasm` (wasmLoader,
 *      `redirect: 'error'` so the fetch cannot bounce off-origin),
 *   3. instantiates the Go instance and calls `__ktpInit` with the
 *      PHASE 3 FAKE runner (same semantics as the Node integration fake:
 *      synthetic detect/recognize Promises that echo the tensor payload),
 *   4. serves the worker protocol (protocol.ts).
 * One WASM instance per worker, no resurrection (ADR-0001 rule 7).
 */

interface WorkerSelf {
  name: string;
  postMessage(message: unknown, transfer?: Transferable[]): void;
  onmessage: ((event: MessageEvent) => void) | null;
  importScripts(...urls: string[]): void;
  close(): void;
}
const workerSelf = self as unknown as WorkerSelf;

interface GoWasm {
  importObject: WebAssembly.Imports;
  run(instance: WebAssembly.Instance): void;
}

interface RunnerPayload {
  shape: number[];
  data: Uint8Array;
}

/**
 * PHASE 4 REPLACEMENT POINT: the real inference runner (ONNX Runtime Web)
 * replaces this echo. The fake doubles the float32 payload bytes so the
 * pipeline has real work, then returns a fresh Uint8Array.
 */
function fakeRunner(payload: RunnerPayload): Promise<RunnerPayload> {
  const f32 = new Float32Array(
    payload.data.buffer,
    payload.data.byteOffset,
    payload.data.byteLength >> 2,
  );
  const out = new Float32Array(f32.length);
  for (let i = 0; i < f32.length; i++) out[i] = (f32[i] ?? 0) * 2;
  return Promise.resolve({ shape: payload.shape, data: new Uint8Array(out.buffer) });
}

interface WorkerConfig {
  wasmPath: string;
  integrity: 'strict' | 'off';
  sha256?: string;
}

let initialized = false;
let initStarted = false;
let go: GoWasm | null = null;
const controllers = new Map<number, AbortController>();

function postError(id: number, code: string, message: string): void {
  workerSelf.postMessage({ type: 'error', id, error: { code, message } });
}
/**
 * The main thread sends raw RGBA pixels (ImageData) with their dimensions;
 * the Go core's `__ktpRecognize` accepts an encoded PNG/JPEG stream
 * (image.Decode), so re-encode the pixels to PNG here. A buffer without
 * dimensions is assumed to already be an encoded image and is passed
 * through unchanged.
 */
async function toEncodedImage(
  buffer: ArrayBuffer,
  width?: number,
  height?: number,
): Promise<Uint8Array> {
  const raw = new Uint8Array(buffer);
  if (typeof width !== 'number' || typeof height !== 'number' || width <= 0 || height <= 0) {
    return raw;
  }
  if (raw.byteLength !== width * height * 4) {
    throw new Error(
      `worker: RGBA buffer size ${raw.byteLength} does not match ${width}x${height}x4`,
    );
  }
  const canvas = new OffscreenCanvas(width, height);
  const ctx = canvas.getContext('2d');
  if (!ctx) {
    throw new Error('worker: OffscreenCanvas has no 2d context');
  }
  ctx.putImageData(new ImageData(new Uint8ClampedArray(buffer), width, height), 0, 0);
  const blob = await canvas.convertToBlob({ type: 'image/png' });
  return new Uint8Array(await blob.arrayBuffer());
}

async function init(): Promise<void> {
  let config: WorkerConfig;
  try {
    config = JSON.parse(workerSelf.name) as WorkerConfig;
  } catch {
    workerSelf.postMessage({
      type: 'initError',
      error: { code: 'INIT', message: 'worker: invalid construction name' },
    });
    return;
  }
  const wasmPath = config.wasmPath ?? '/wasm/';
  try {
    workerSelf.importScripts(`${wasmPath}wasm_exec.js`);
    const GoCtor = (globalThis as Record<string, unknown>).Go as new () => GoWasm;
    if (typeof GoCtor !== 'function') {
      workerSelf.postMessage({
        type: 'initError',
        error: { code: 'MODEL_LOAD', message: 'worker: wasm_exec.js did not define Go' },
      });
      return;
    }
    const goInstance = new GoCtor();
    const mode = resolveIntegrityMode(config.integrity, config.sha256);
    const { bytes } = await loadWasm(wasmPath, mode, config.sha256);
    const result = await WebAssembly.instantiate(bytes, goInstance.importObject);
    goInstance.run(result.instance);
    const global = globalThis as Record<string, unknown>;
    const ktpInit = global.__ktpInit as ((config: unknown) => Promise<void>) | undefined;
    if (typeof ktpInit !== 'function') {
      workerSelf.postMessage({
        type: 'initError',
        error: { code: 'INIT', message: 'worker: wasm core did not expose __ktpInit' },
      });
      return;
    }
    await ktpInit({ detect: fakeRunner, recognize: fakeRunner, modelVersion: 'phase3-fake' });
    go = goInstance;
    initialized = true;
    workerSelf.postMessage({ type: 'ready' });
  } catch (cause) {
    initStarted = false; // allow a later init retry
    const message = cause instanceof Error ? cause.message : String(cause);
    // Map by error class: integrity mismatch, init-time configuration
    // errors (including strict-without-hash), everything else is a model
    // load failure.
    const code =
      cause instanceof KtpIntegrityError
        ? 'INTEGRITY'
        : cause instanceof KtpInitError
          ? 'INIT'
          : 'MODEL_LOAD';
    workerSelf.postMessage({
      type: 'initError',
      error: { code, message: `worker init failed: ${message}` },
    });
  }
}

async function recognize(
  id: number,
  buffer: ArrayBuffer,
  width?: number,
  height?: number,
): Promise<void> {
  if (!initialized || !go) {
    postError(id, 'INIT', 'worker: not initialized');
    return;
  }
  const controller = new AbortController();
  controllers.set(id, controller);
  try {
    const global = globalThis as Record<string, unknown>;
    const ktpRecognize = global.__ktpRecognize as
      | ((bytes: Uint8Array) => Promise<string>)
      | undefined;
    if (typeof ktpRecognize !== 'function') {
      postError(id, 'INIT', 'worker: wasm core did not expose __ktpRecognize');
      return;
    }
    const bytes = await toEncodedImage(buffer, width, height);
    const text = await ktpRecognize(bytes);
    const result = JSON.parse(text) as KtpResult;
    if (controller.signal.aborted) return; // abandoned by cancel (rule 6)
    workerSelf.postMessage({ type: 'result', id, result });
  } catch (cause) {
    if (controller.signal.aborted) return;
    const message = cause instanceof Error ? cause.message : String(cause);
    postError(id, 'RECOGNITION', message);
  } finally {
    controllers.delete(id);
  }
}

workerSelf.onmessage = (event: MessageEvent) => {
  let message: WorkerInboundMessage;
  try {
    message = parseWorkerInbound(event.data);
  } catch {
    return; // malformed message: ignore
  }
  switch (message.type) {
    case 'init':
      // Ignore a concurrent second init while one is in flight.
      if (!initialized && !initStarted) {
        initStarted = true;
        void init();
      }
      break;
    case 'recognize':
      void recognize(message.id, message.buffer, message.width, message.height);
      break;
    case 'cancel':
      controllers.get(message.id)?.abort(); // abandon semantics: the Go call is not interrupted
      break;
    case 'dispose':
      for (const controller of controllers.values()) controller.abort();
      controllers.clear();
      go = null;
      initialized = false;
      workerSelf.close();
      break;
  }
};
