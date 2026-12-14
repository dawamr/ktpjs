import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createKtpOCR } from '../src/createKtpOCR';
import { WASM_SHA256 } from '../src/generated/wasmSha256';
import type { KtpOcr, KtpOcrOptions } from '../src/types';
import { installImageMocks, makeKtpResult } from './helpers';

type AnyMessage = Record<string, unknown>;

class FakeWorker {
  static instances: FakeWorker[] = [];
  static reset() {
    FakeWorker.instances = [];
  }
  url: URL | string;
  name: string;
  options: WorkerOptions | undefined;
  onmessage: ((event: MessageEvent) => void) | null = null;
  onerror: ((event: unknown) => void) | null = null;
  terminated = false;
  posted: Array<{ msg: AnyMessage; transfer?: Transferable[] }> = [];
  /** Main-thread-side handler the test can override per scenario. */
  serve: (msg: AnyMessage, worker: FakeWorker) => void = (msg, worker) => {
    if (msg.type === 'init') worker.emit({ type: 'ready' });
    if (msg.type === 'recognize')
      worker.emit({ type: 'result', id: msg.id, result: makeKtpResult() });
  };
  constructor(url: URL | string, options?: WorkerOptions) {
    this.url = url;
    this.name = options?.name ?? '';
    this.options = options;
    FakeWorker.instances.push(this);
  }
  postMessage(msg: unknown, transfer?: Transferable[]) {
    const record: { msg: AnyMessage; transfer?: Transferable[] } = { msg: msg as AnyMessage };
    if (transfer !== undefined) record.transfer = transfer;
    this.posted.push(record);
    queueMicrotask(() => this.serve(record.msg, this));
  }
  terminate() {
    this.terminated = true;
  }
  emit(msg: AnyMessage) {
    this.onmessage?.({ data: msg } as MessageEvent);
  }
}

beforeEach(() => {
  FakeWorker.reset();
  vi.stubGlobal('Worker', FakeWorker as unknown as typeof Worker);
});

afterEach(() => {
  vi.unstubAllGlobals();
});

async function readyOcr(options: Partial<KtpOcrOptions> = {}): Promise<KtpOcr> {
  return createKtpOCR({ modelPath: '/models/', ...options });
}

function lastWorker(): FakeWorker {
  const w = FakeWorker.instances[FakeWorker.instances.length - 1];
  if (!w) throw new Error('no worker constructed');
  return w;
}

function initConfig(worker: FakeWorker): Record<string, unknown> {
  return JSON.parse(worker.name) as Record<string, unknown>;
}

function fakeBitmapInput(): ImageBitmap {
  return { width: 4, height: 3, close() {} } as unknown as ImageBitmap;
}

describe('createKtpOCR', () => {
  it('initializes over the worker protocol and resolves on ready', async () => {
    const ocr = await readyOcr({ wasmPath: '/assets/wasm/' });
    const worker = lastWorker();
    expect(worker.terminated).toBe(false);
    expect(worker.posted[0]?.msg).toEqual({ type: 'init' });
    expect(initConfig(worker).wasmPath).toBe('/assets/wasm/');
    expect(typeof ocr.recognize).toBe('function');
    expect(typeof ocr.dispose).toBe('function');
  });

  it('spawns an ESM module worker carrying modelPath and models in the name', async () => {
    const models = {
      det: { file: 'det.onnx', sha256: 'a'.repeat(64) },
      rec: { file: 'rec.onnx', sha256: 'b'.repeat(64) },
    };
    await readyOcr({ models });
    const worker = lastWorker();
    expect(worker.options?.type).toBe('module');
    const config = initConfig(worker);
    expect(config.modelPath).toBe('/models/');
    expect(config.models).toEqual(models);
  });

  it('omits models from the worker name on the legacy fake path', async () => {
    await readyOcr();
    const config = initConfig(lastWorker());
    expect(config.models).toBeUndefined();
    expect(config.modelPath).toBe('/models/');
  });

  it('rejects worker: false with KtpInitError and never spawns a worker', async () => {
    await expect(readyOcr({ worker: false })).rejects.toMatchObject({
      name: 'KtpInitError',
      code: 'INIT',
    });
    expect(FakeWorker.instances).toHaveLength(0);
  });

  it('maps initError codes to the matching error class', async () => {
    const promise = createKtpOCR({ modelPath: '/models/' });
    const worker = lastWorker();
    worker.serve = (_msg, w) =>
      w.emit({ type: 'initError', error: { code: 'INTEGRITY', message: 'sha mismatch' } });
    await expect(promise).rejects.toMatchObject({
      name: 'KtpIntegrityError',
      code: 'INTEGRITY',
      message: 'sha mismatch',
    });
  });

  it('aborts initialization before start without spawning a worker', async () => {
    const controller = new AbortController();
    controller.abort();
    const promise = createKtpOCR({ modelPath: '/models/', signal: controller.signal });
    await expect(promise).rejects.toMatchObject({ name: 'AbortError' });
    expect(FakeWorker.instances).toHaveLength(0);
  });

  it('aborts initialization during start and terminates the worker', async () => {
    const controller = new AbortController();
    const promise = createKtpOCR({ modelPath: '/models/', signal: controller.signal });
    const worker = lastWorker();
    worker.serve = () => {}; // stay pending
    controller.abort();
    await expect(promise).rejects.toMatchObject({ name: 'AbortError' });
    expect(worker.terminated).toBe(true);
  });

  it('recognize transfers the normalized image buffer and resolves the result', async () => {
    installImageMocks();
    const ocr = await readyOcr();
    const worker = lastWorker();
    const result = await ocr.recognize(fakeBitmapInput());
    expect(result.meta.verification).toBe('unverified');
    const recognizeMsg = worker.posted.find((p) => p.msg.type === 'recognize');
    expect(recognizeMsg?.msg.buffer).toBeInstanceOf(ArrayBuffer);
    expect(recognizeMsg?.transfer).toContain(recognizeMsg?.msg.buffer);
    expect(worker.posted.some((p) => p.msg.type === 'cancel')).toBe(false);
  });

  it('maps worker error codes to the matching error class', async () => {
    installImageMocks();
    const cases: Array<{ code: string; name: string }> = [
      { code: 'MODEL_LOAD', name: 'KtpModelLoadError' },
      { code: 'UNSUPPORTED_INPUT', name: 'KtpUnsupportedInputError' },
      { code: 'RECOGNITION', name: 'KtpRecognitionError' },
      { code: 'DISPOSED', name: 'KtpDisposedError' },
      { code: 'INIT', name: 'KtpInitError' },
    ];
    for (const { code, name } of cases) {
      const ocr = await readyOcr();
      const worker = lastWorker();
      worker.serve = (msg, w) => {
        if (msg.type === 'recognize')
          w.emit({ type: 'error', id: msg.id, error: { code, message: 'boom' } });
      };
      await expect(ocr.recognize(fakeBitmapInput())).rejects.toMatchObject({
        name,
        message: 'boom',
      });
      ocr.dispose();
    }
  });

  it('aborts recognize before start without posting a message', async () => {
    installImageMocks();
    const ocr = await readyOcr();
    const worker = lastWorker();
    const controller = new AbortController();
    controller.abort();
    await expect(
      ocr.recognize(fakeBitmapInput(), { signal: controller.signal }),
    ).rejects.toMatchObject({ name: 'AbortError' });
    expect(worker.posted.every((p) => p.msg.type !== 'recognize')).toBe(true);
  });

  it('aborts recognize during the call and posts cancel', async () => {
    installImageMocks();
    const ocr = await readyOcr();
    const worker = lastWorker();
    worker.serve = () => {}; // pending recognize
    const controller = new AbortController();
    const promise = ocr.recognize(fakeBitmapInput(), { signal: controller.signal });
    await Promise.resolve(); // let postMessage land
    controller.abort();
    await expect(promise).rejects.toMatchObject({ name: 'AbortError' });
    expect(worker.posted.some((p) => p.msg.type === 'cancel')).toBe(true);
  });

  it('settles a pending recognize with KtpDisposedError when disposed mid-call', async () => {
    installImageMocks();
    const ocr = await readyOcr();
    const worker = lastWorker();
    worker.serve = () => {}; // pending recognize
    const promise = ocr.recognize(fakeBitmapInput());
    await Promise.resolve();
    ocr.dispose();
    await expect(promise).rejects.toMatchObject({ name: 'KtpDisposedError', code: 'DISPOSED' });
    expect(worker.terminated).toBe(true);
  });

  it('rejects recognize after dispose and dispose is idempotent', async () => {
    const ocr = await readyOcr();
    ocr.dispose();
    ocr.dispose();
    await expect(ocr.recognize(fakeBitmapInput())).rejects.toMatchObject({
      name: 'KtpDisposedError',
      code: 'DISPOSED',
    });
    expect(lastWorker().terminated).toBe(true);
  });

  it('does not kill the worker when options.signal aborts after ready', async () => {
    installImageMocks();
    const controller = new AbortController();
    const ocr = await readyOcr({ signal: controller.signal });
    const worker = lastWorker();
    controller.abort();
    expect(worker.terminated).toBe(false);
    await expect(ocr.recognize(fakeBitmapInput())).resolves.toMatchObject({
      meta: { status: 'failed' },
    });
  });

  it('terminates and disables the instance when the worker crashes after ready', async () => {
    installImageMocks();
    const ocr = await readyOcr();
    const worker = lastWorker();
    worker.serve = () => {}; // pending recognize
    const promise = ocr.recognize(fakeBitmapInput());
    await Promise.resolve();
    worker.onerror?.({} as ErrorEvent);
    await expect(promise).rejects.toMatchObject({
      name: 'KtpRecognitionError',
      message: 'worker crashed',
    });
    expect(worker.terminated).toBe(true);
    await expect(ocr.recognize(fakeBitmapInput())).rejects.toMatchObject({
      name: 'KtpRecognitionError',
    });
  });

  it('rejects initialization with KtpInitError when the worker crashes during init', async () => {
    const promise = createKtpOCR({ modelPath: '/models/' });
    const worker = lastWorker();
    worker.serve = () => {};
    worker.onerror?.({} as ErrorEvent);
    await expect(promise).rejects.toMatchObject({ name: 'KtpInitError' });
    expect(worker.terminated).toBe(true);
  });

  it('terminates the worker on failed init and allows a fresh instance to initialize', async () => {
    const first = createKtpOCR({ modelPath: '/models/' });
    const firstWorker = lastWorker();
    firstWorker.serve = () => {};
    firstWorker.emit({ type: 'initError', error: { code: 'MODEL_LOAD', message: 'boom' } });
    await expect(first).rejects.toMatchObject({ name: 'KtpModelLoadError', message: 'boom' });
    expect(firstWorker.terminated).toBe(true);

    installImageMocks();
    const ocr = await readyOcr();
    expect(FakeWorker.instances).toHaveLength(2);
    await expect(ocr.recognize(fakeBitmapInput())).resolves.toMatchObject({
      meta: { status: 'failed' },
    });
  });

  it('settles exactly once across duplicate, unknown-id and late result messages', async () => {
    installImageMocks();
    const ocr = await readyOcr();
    const worker = lastWorker();
    let settlements = 0;
    worker.serve = (msg, w) => {
      if (msg.type !== 'recognize') return;
      w.emit({ type: 'result', id: msg.id, result: makeKtpResult() });
      w.emit({ type: 'result', id: msg.id, result: makeKtpResult() }); // duplicate
      w.emit({ type: 'result', id: 9999, result: makeKtpResult() }); // unknown id
    };
    const promise = ocr.recognize(fakeBitmapInput()).then((result) => {
      settlements++;
      return result;
    });
    const result = await promise;
    worker.emit({ type: 'result', id: 1, result: makeKtpResult() }); // late, after settle
    await Promise.resolve();
    expect(settlements).toBe(1);
    expect(result.meta.status).toBe('failed');
  });

  it('ignores malformed outbound messages and still settles the real result', async () => {
    installImageMocks();
    const ocr = await readyOcr();
    const worker = lastWorker();
    worker.serve = (msg, w) => {
      if (msg.type !== 'recognize') return;
      w.emit({ type: 'result' }); // missing id/result
      w.emit('garbage' as unknown as AnyMessage);
      w.emit({ type: 'result', id: msg.id, result: makeKtpResult() });
    };
    await expect(ocr.recognize(fakeBitmapInput())).resolves.toMatchObject({
      meta: { status: 'failed' },
    });
  });

  it('recognize propagates normalization errors without touching the worker', async () => {
    const ocr = await readyOcr();
    const worker = lastWorker();
    const bad = { width: 0, height: 0 } as unknown as HTMLCanvasElement;
    await expect(ocr.recognize(bad)).rejects.toMatchObject({ name: 'KtpUnsupportedInputError' });
    expect(worker.posted.every((p) => p.msg.type !== 'recognize')).toBe(true);
  });

  describe('zero-config (no options)', () => {
    it('resolves defaults from the ktp-go-models manifest', async () => {
      await createKtpOCR();
      const config = initConfig(lastWorker());
      expect(config.modelPath).toBe('/ktp-go/');
      expect(config.wasmPath).toBe('/ktp-go/');
      expect(config.models).toEqual({
        det: {
          file: 'PP-OCRv6_det_small.onnx',
          sha256: '090f04abcd9d9a7498bc4ebf677e4cb9bdce1fe4197ddb7e529f1ef44e1ff94f',
        },
        rec: {
          file: 'PP-OCRv6_rec_small.onnx',
          sha256: '6f327246b50388f3c176ae304bd95767ea6dc0c9ae92153ef8cbe210b3c14884',
        },
      });
      expect(config.sha256).toBe(WASM_SHA256);
      expect(config.integrity).toBe('strict');
      expect(config.sha256).toMatch(/^[0-9a-f]{64}$/);
    });

    it('base override changes the fetched asset base', async () => {
      await createKtpOCR({ base: '/assets/ktp/' });
      const config = initConfig(lastWorker());
      expect(config.modelPath).toBe('/assets/ktp/');
      expect(config.wasmPath).toBe('/assets/ktp/');
    });

    it('integrity: off disables the strict default', async () => {
      await createKtpOCR({ integrity: 'off' });
      expect(initConfig(lastWorker()).integrity).toBe('off');
    });

    it('keeps options like signal working alongside zero-config', async () => {
      const controller = new AbortController();
      controller.abort();
      await expect(createKtpOCR({ signal: controller.signal })).rejects.toMatchObject({
        name: 'AbortError',
      });
      expect(FakeWorker.instances).toHaveLength(0);
    });

    it('rejects base together with explicit models (contradictory)', async () => {
      await expect(
        createKtpOCR({
          base: '/other/',
          models: {
            det: { file: 'det.onnx', sha256: 'a'.repeat(64) },
            rec: { file: 'rec.onnx', sha256: 'b'.repeat(64) },
          },
        }),
      ).rejects.toMatchObject({ name: 'KtpInitError' });
      expect(FakeWorker.instances).toHaveLength(0);
    });

    it('base with modelPath is also rejected', async () => {
      await expect(createKtpOCR({ base: '/other/', modelPath: '/models/' })).rejects.toMatchObject({
        name: 'KtpInitError',
      });
      expect(FakeWorker.instances).toHaveLength(0);
    });

    it('rejects with the actionable error when ktp-go-models is absent', async () => {
      vi.doMock('ktp-go-models', () => {
        throw new Error("Cannot find module 'ktp-go-models'");
      });
      await expect(createKtpOCR()).rejects.toMatchObject({
        name: 'KtpModelLoadError',
        message: expect.stringContaining('ktp-go: no models available'),
      });
      expect(FakeWorker.instances).toHaveLength(0);
    });
  });
});
