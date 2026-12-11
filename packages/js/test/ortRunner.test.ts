import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { KtpRecognitionError } from '../src/errors';
import { createOrtRunner, type OrtRunnerOptions } from '../src/ortRunner';

const mock = vi.hoisted(() => {
  class MockTensor {
    constructor(
      public type: string,
      public data: Float32Array,
      public dims: number[],
    ) {}
  }
  const created: Array<{ buffer: ArrayBuffer; options: unknown }> = [];
  const sessions: MockSession[] = [];
  const env = { wasm: {} as Record<string, unknown> };
  type RunImpl = (
    session: MockSession,
    feeds: Record<string, MockTensor>,
  ) => Promise<Record<string, MockOutput>>;
  let runImpl: RunImpl = () => Promise.resolve({});

  interface MockOutput {
    dims: number[];
    data: Float32Array;
  }

  class MockSession {
    inputNames = ['x'];
    outputNames = ['fetch_name_0'];
    released = false;
    constructor() {
      sessions.push(this);
    }
    static async create(buffer: ArrayBuffer, options: unknown): Promise<MockSession> {
      created.push({ buffer, options });
      return new MockSession();
    }
    async run(feeds: Record<string, MockTensor>): Promise<Record<string, MockOutput>> {
      return runImpl(this, feeds);
    }
    async release(): Promise<void> {
      this.released = true;
    }
  }

  return {
    MockTensor,
    MockSession,
    created,
    sessions,
    env,
    setRunImpl(impl: RunImpl) {
      runImpl = impl;
    },
    reset() {
      created.length = 0;
      sessions.length = 0;
      for (const k of Object.keys(env.wasm)) delete env.wasm[k];
    },
  };
});

vi.mock('onnxruntime-web', () => ({
  env: mock.env,
  InferenceSession: mock.MockSession,
  Tensor: mock.MockTensor,
}));

// ---- fixtures -------------------------------------------------------------

const DET_BYTES = new Uint8Array([1, 1, 1, 1]).buffer;
const REC_BYTES = new Uint8Array([2, 2, 2, 2]).buffer;

function mockModelFetch() {
  vi.stubGlobal(
    'fetch',
    vi.fn(((url: string) => {
      if (url === '/models/detection/det.onnx') return new Response(DET_BYTES, { status: 200 });
      if (url === '/models/recognition/rec.onnx') return new Response(REC_BYTES, { status: 200 });
      throw new Error(`unexpected url: ${url}`);
    }) as unknown as typeof fetch),
  );
}

function options(over: Partial<OrtRunnerOptions> = {}): OrtRunnerOptions {
  return {
    det: { file: 'det.onnx', sha256: 'a'.repeat(64) },
    rec: { file: 'rec.onnx', sha256: 'b'.repeat(64) },
    modelPath: '/models/',
    ortWasmPath: '/ort/',
    integrity: 'off',
    modelVersion: 'rapidocr-v3.10.0-ppocrv6-small',
    ...over,
  };
}

function float32(...values: number[]): Uint8Array {
  return new Uint8Array(new Float32Array(values).buffer);
}

function output(dims: number[], data: Float32Array) {
  return { dims, data };
}

async function createRunner(over: Partial<OrtRunnerOptions> = {}) {
  return createOrtRunner(options(over));
}

beforeEach(() => {
  mock.reset();
  mock.setRunImpl((_session, feeds) => {
    const t = Object.values(feeds)[0] as InstanceType<typeof mock.MockTensor>;
    return Promise.resolve({ fetch_name_0: output([1, 1, 1], new Float32Array(t.dims.length)) });
  });
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('createOrtRunner', () => {
  it('sets numThreads=1 and wasmPaths, no WebGPU, wasm EP, both sessions', async () => {
    mockModelFetch();
    await createRunner();
    expect(mock.env.wasm.numThreads).toBe(1);
    expect(mock.env.wasm.wasmPaths).toBe('/ort/');
    expect(mock.created).toHaveLength(2);
    for (const { options: opts } of mock.created) {
      const o = opts as { executionProviders: string[] };
      expect(o.executionProviders).toEqual(['wasm']);
      expect(o.executionProviders).not.toContain('webgpu');
    }
  });

  it('rejects on model hash mismatch before any session is created', async () => {
    mockModelFetch();
    await expect(
      createRunner({ integrity: 'strict', det: { file: 'det.onnx', sha256: 'f'.repeat(64) } }),
    ).rejects.toMatchObject({ code: 'INTEGRITY' });
    expect(mock.created).toHaveLength(0);
  });
});

describe('detect', () => {
  it('adds the batch dim, feeds x, returns fetch_name_0 as [1,1,H,W]', async () => {
    mockModelFetch();
    let fedDims: number[] | undefined;
    mock.setRunImpl((_s, feeds) => {
      const t = feeds.x as InstanceType<typeof mock.MockTensor>;
      fedDims = t.dims;
      return Promise.resolve({ fetch_name_0: output([1, 1, 64, 64], new Float32Array(64 * 64)) });
    });
    const runner = await createRunner();
    const out = await runner.detect({ shape: [3, 64, 64], data: float32(0.5) });
    expect(fedDims).toEqual([1, 3, 64, 64]);
    expect(out.shape).toEqual([1, 1, 64, 64]);
    expect(out.data.byteLength).toBe(64 * 64 * 4);
  });

  it('rejects a malformed output shape', async () => {
    mockModelFetch();
    mock.setRunImpl(() =>
      Promise.resolve({ fetch_name_0: output([3, 64, 64], new Float32Array(3 * 64 * 64)) }),
    );
    const runner = await createRunner();
    await expect(runner.detect({ shape: [3, 64, 64], data: float32(0.5) })).rejects.toBeInstanceOf(
      KtpRecognitionError,
    );
  });
});

describe('recognize', () => {
  it('preserves N in the output', async () => {
    mockModelFetch();
    let fedDims: number[] | undefined;
    mock.setRunImpl((_s, feeds) => {
      const t = feeds.x as InstanceType<typeof mock.MockTensor>;
      fedDims = t.dims;
      return Promise.resolve({
        fetch_name_0: output([2, 5, 18710], new Float32Array(2 * 5 * 18710)),
      });
    });
    const runner = await createRunner();
    const out = await runner.recognize({ shape: [2, 3, 48, 40], data: float32(0.1) });
    expect(fedDims).toEqual([2, 3, 48, 40]);
    expect(out.shape).toEqual([2, 5, 18710]);
    expect(out.data.byteLength).toBe(2 * 5 * 18710 * 4);
  });

  it('rejects a malformed output shape', async () => {
    mockModelFetch();
    mock.setRunImpl(() =>
      Promise.resolve({ fetch_name_0: output([1, 5, 18710], new Float32Array(1 * 5 * 18710)) }),
    );
    const runner = await createRunner();
    await expect(
      runner.recognize({ shape: [2, 3, 48, 40], data: float32(0.1) }),
    ).rejects.toBeInstanceOf(KtpRecognitionError);
  });
});

describe('dispose', () => {
  it('releases both sessions', async () => {
    mockModelFetch();
    const runner = await createRunner();
    await runner.dispose();
    expect(mock.sessions).toHaveLength(2);
    expect(mock.sessions.every((s) => s.released)).toBe(true);
  });
});
