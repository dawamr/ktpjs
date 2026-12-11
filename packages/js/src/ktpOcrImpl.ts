import {
  KtpDisposedError,
  KtpInitError,
  KtpIntegrityError,
  KtpModelLoadError,
  KtpOcrError,
  KtpRecognitionError,
  KtpUnsupportedInputError,
} from './errors';
import { normalizeInput } from './normalizeInput';
import { parseWorkerOutbound, type WorkerOutboundMessage } from './protocol';
import type { KtpImageInput, KtpOcr, KtpOcrOptions, KtpResult } from './types';
import { resolveIntegrityMode } from './wasmLoader';

const DEFAULT_WASM_PATH = '/wasm/';

type ErrorClass = new (message: string) => KtpOcrError;

/** Worker error codes -> SDK error classes (plan Task 5 mapping). */
const ERROR_CLASSES: Record<string, ErrorClass> = {
  INIT: KtpInitError,
  MODEL_LOAD: KtpModelLoadError,
  INTEGRITY: KtpIntegrityError,
  UNSUPPORTED_INPUT: KtpUnsupportedInputError,
  RECOGNITION: KtpRecognitionError,
  DISPOSED: KtpDisposedError,
};

export function mapWorkerError(info: { code: string; message: string }): KtpOcrError {
  const cls = ERROR_CLASSES[info.code] ?? KtpOcrError;
  return new cls(info.message);
}

function abortError(message: string): DOMException {
  return new DOMException(message, 'AbortError');
}

interface Pending {
  resolve: (result: KtpResult) => void;
  reject: (cause: unknown) => void;
  settled: boolean;
  cleanup: () => void;
}

/**
 * The one Phase 3 KtpOcr implementation: a classic Web Worker runs the
 * Go/WASM core; the main thread normalizes input images, transfers the
 * pixel buffer, and maps protocol messages back to promises with
 * exactly-once settlement. AbortSignal cancels map to `cancel` messages
 * (abandon semantics per ADR-0001 rule 6); dispose terminates the worker
 * and rejects everything pending.
 */
export class KtpOcrImpl implements KtpOcr {
  private readonly options: KtpOcrOptions;
  private readonly wasmPath: string;
  private readonly integrityMode: 'strict' | 'off';
  private readonly sha256: string | undefined;
  private worker: Worker | null = null;
  private disposed = false;
  /** Set when the worker crashed: the instance is unusable from then on. */
  private crashed = false;
  private ready = false;
  private nextId = 1;
  private readonly pending = new Map<number, Pending>();
  private initWait: {
    resolve: () => void;
    reject: (cause: unknown) => void;
    settled: boolean;
  } | null = null;
  /** `options.signal` abort handler; removed once initialization settles. */
  private initAbort: (() => void) | null = null;

  constructor(options: KtpOcrOptions) {
    this.options = options;
    this.wasmPath = options.wasmPath ?? DEFAULT_WASM_PATH;
    this.sha256 = options.wasmIntegrity?.sha256;
    this.integrityMode = resolveIntegrityMode(options.integrity, this.sha256);
  }

  async initialize(): Promise<void> {
    if (this.disposed) {
      throw new KtpDisposedError('initialize() called after dispose()');
    }
    if (this.options.worker === false) {
      throw new KtpInitError(
        'worker: false is not supported in Phase 3; only Web Worker execution is implemented',
      );
    }
    if (this.initWait) {
      // Re-initialize after a completed initialize() is a no-op (idempotent).
      if (this.ready) return;
      throw new KtpInitError('initialize() already in progress');
    }
    if (this.crashed) {
      throw new KtpInitError('worker crashed; create a new instance with createKtpOCR()');
    }
    const signal = this.options.signal;
    if (signal?.aborted) {
      throw abortError('initialization aborted before start');
    }
    return new Promise<void>((resolve, reject) => {
      this.initWait = { resolve, reject, settled: false };
      const name = JSON.stringify({
        wasmPath: this.wasmPath,
        integrity: this.integrityMode,
        sha256: this.sha256,
        modelPath: this.options.modelPath,
        models: this.options.models,
      });
      // Module worker: the ORT glue loads via dynamic import(), which
      // classic workers do not support (see worker.ts header comment).
      const worker = new Worker(new URL('./worker.js', import.meta.url), {
        name,
        type: 'module',
      });
      this.worker = worker;
      worker.onmessage = (event: MessageEvent) => this.onMessage(event.data);
      worker.onerror = () => this.onWorkerError();
      // Abort only cancels initialization: once init settles, the listener is
      // removed so a post-ready abort cannot kill a healthy worker.
      this.initAbort = () => {
        if (this.initWait && !this.initWait.settled) {
          this.settleInit('reject', abortError('initialization aborted'));
          this.initWait = null;
          this.terminateWorker();
        }
      };
      signal?.addEventListener('abort', this.initAbort, { once: true });
      worker.postMessage({ type: 'init' });
    });
  }

  async recognize(input: KtpImageInput, opts?: { signal?: AbortSignal }): Promise<KtpResult> {
    if (this.disposed) {
      throw new KtpDisposedError('recognize() called after dispose()');
    }
    if (this.crashed) {
      throw new KtpRecognitionError('recognize() called after the worker crashed');
    }
    if (this.worker === null) {
      throw new KtpDisposedError('recognize() called after dispose()');
    }
    if (!this.ready) {
      throw new KtpInitError('not initialized; call initialize() first');
    }
    const imageData = await normalizeInput(input);
    if (this.disposed) {
      throw new KtpDisposedError('recognize() called after dispose()');
    }
    if (this.crashed) {
      throw new KtpRecognitionError('recognize() called after the worker crashed');
    }
    if (this.worker === null) {
      throw new KtpDisposedError('recognize() called after dispose()');
    }
    const signal = opts?.signal;
    if (signal?.aborted) {
      throw abortError('recognize aborted before start');
    }
    const id = this.nextId++;
    return new Promise<KtpResult>((resolve, reject) => {
      const onAbort = () => {
        this.worker?.postMessage({ type: 'cancel', id });
        this.settlePending(id, (pending) => pending.reject(abortError('recognize aborted')));
      };
      const cleanup = () => signal?.removeEventListener('abort', onAbort);
      signal?.addEventListener('abort', onAbort, { once: true });
      this.pending.set(id, { resolve, reject, settled: false, cleanup });
      const buffer = imageData.data.buffer;
      this.worker?.postMessage(
        { type: 'recognize', id, buffer, width: imageData.width, height: imageData.height },
        [buffer],
      );
    });
  }

  dispose(): void {
    if (this.disposed) return;
    this.disposed = true;
    const cause = new KtpDisposedError('instance disposed');
    for (const pending of this.pending.values()) {
      pending.cleanup();
      if (!pending.settled) {
        pending.settled = true;
        pending.reject(cause);
      }
    }
    this.pending.clear();
    if (this.initWait && !this.initWait.settled) {
      this.settleInit('reject', cause);
      this.initWait = null;
    }
    this.terminateWorker();
  }

  private terminateWorker(): void {
    if (this.worker) {
      // Best-effort graceful shutdown: lets the worker abort in-flight
      // controllers before the hard terminate.
      try {
        this.worker.postMessage({ type: 'dispose' });
      } catch {
        /* worker already gone */
      }
      this.worker.terminate();
      this.worker = null;
    }
    this.ready = false;
  }

  /** Settles the init promise exactly once and removes the abort listener. */
  private settleInit(action: 'resolve' | 'reject', cause?: unknown): void {
    const wait = this.initWait;
    if (!wait || wait.settled) return;
    wait.settled = true;
    if (this.initAbort && this.options.signal) {
      this.options.signal.removeEventListener('abort', this.initAbort);
    }
    this.initAbort = null;
    if (action === 'resolve') wait.resolve();
    else wait.reject(cause);
  }

  private onMessage(data: unknown): void {
    let message: WorkerOutboundMessage;
    try {
      message = parseWorkerOutbound(data);
    } catch {
      return; // malformed protocol message: ignore, pending calls keep their abort/timeout paths
    }
    switch (message.type) {
      case 'ready':
        this.ready = true;
        this.settleInit('resolve');
        break;
      case 'initError':
        this.settleInit('reject', mapWorkerError(message.error));
        this.initWait = null; // terminal: allow a later initialize() retry
        this.terminateWorker();
        break;
      case 'result':
        this.settlePending(message.id, (pending) => pending.resolve(message.result));
        break;
      case 'error':
        this.settlePending(message.id, (pending) => pending.reject(mapWorkerError(message.error)));
        break;
    }
  }

  private onWorkerError(): void {
    this.crashed = true;
    const cause = new KtpRecognitionError('worker crashed');
    if (this.initWait && !this.initWait.settled) {
      this.settleInit('reject', new KtpInitError('worker crashed during initialization'));
      this.initWait = null;
    }
    for (const pending of this.pending.values()) {
      pending.cleanup();
      if (!pending.settled) {
        pending.settled = true;
        pending.reject(cause);
      }
    }
    this.pending.clear();
    this.terminateWorker();
  }

  private settlePending(id: number, settle: (pending: Pending) => void): void {
    const pending = this.pending.get(id);
    if (!pending) return;
    this.pending.delete(id);
    pending.cleanup();
    if (pending.settled) return;
    pending.settled = true;
    settle(pending);
  }
}
