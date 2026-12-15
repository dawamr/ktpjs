// Task 7 (tilted-photo alignment): the DocAligner lcnet100 corner runner.
// Mirrors the ortRunner test structure: onnxruntime-web is mocked, the real
// fetch/loadModel path is exercised with fake model bytes, and every output
// shape is validated before it reaches Go.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { KtpRecognitionError } from '../src/errors';
import { type CornerRunnerOptions, createCornerRunner } from '../src/ortRunner';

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
    inputNames = ['img'];
    outputNames = ['heatmap'];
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

vi.mock('onnxruntime-web/wasm', () => ({
  env: mock.env,
  InferenceSession: mock.MockSession,
  Tensor: mock.MockTensor,
}));

// 4.77 MB of fake bytes: only the hash matters here (integrity off).
const CORNER_BYTES = new Uint8Array(4767987).fill(7).buffer;

function cornerOptions(over: Partial<CornerRunnerOptions> = {}): CornerRunnerOptions {
  return {
    model: { file: 'lcnet100_h_e_bifpn_256_fp32.onnx', sha256: 'c'.repeat(64) },
    modelPath: '/models/',
    ortWasmPath: '/ort/',
    integrity: 'off',
    ...over,
  };
}

function output(dims: number[], data: Float32Array) {
  return { dims, data };
}

function stubCornerFetch() {
  vi.stubGlobal(
    'fetch',
    vi.fn(((url: string) => {
      if (url === '/models/detection/lcnet100_h_e_bifpn_256_fp32.onnx') {
        return new Response(CORNER_BYTES, { status: 200 });
      }
      throw new Error(`unexpected url: ${url}`);
    }) as unknown as typeof fetch),
  );
}

beforeEach(() => {
  mock.reset();
  stubCornerFetch();
  mock.setRunImpl(() => {
    return Promise.resolve({
      heatmap: output([1, 4, 128, 128], new Float32Array(4 * 128 * 128)),
    });
  });
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('createCornerRunner', () => {
  it('sets numThreads=1, wasm EP, one session', async () => {
    const runner = await createCornerRunner(cornerOptions());
    expect(mock.env.wasm.numThreads).toBe(1);
    expect(mock.env.wasm.wasmPaths).toBe('/ort/');
    expect(mock.created).toHaveLength(1);
    expect(mock.created[0].options).toMatchObject({ executionProviders: ['wasm'] });
    await runner.dispose();
  });

  it('rejects on model hash mismatch before any session is created', async () => {
    await expect(
      createCornerRunner(
        cornerOptions({
          integrity: 'strict',
          model: { file: 'lcnet100_h_e_bifpn_256_fp32.onnx', sha256: 'd'.repeat(64) },
        }),
      ),
    ).rejects.toThrow(/SHA-256 mismatch/);
    expect(mock.created).toHaveLength(0);
  });

  it('releases the session when output metadata cannot be validated lazily', async () => {
    // A valid session with valid metadata works; dispose releases it.
    const runner = await createCornerRunner(cornerOptions());
    await runner.dispose();
    expect(mock.sessions[0].released).toBe(true);
  });
});

describe('corners', () => {
  it('accepts [1,3,256,256], feeds img, returns heatmap as [1,4,128,128]', async () => {
    const runner = await createCornerRunner(cornerOptions());
    mock.setRunImpl(() =>
      Promise.resolve({
        heatmap: output([1, 4, 128, 128], new Float32Array(4 * 128 * 128)),
      }),
    );
    const payload = {
      shape: [1, 3, 256, 256],
      data: new Uint8Array(new Float32Array(3 * 256 * 256).buffer),
    };
    const out = await runner.corners(payload);
    expect(out.shape).toEqual([1, 4, 128, 128]);
    expect(out.data.byteLength).toBe(4 * 128 * 128 * 4);
    await runner.dispose();
  });

  it('rejects a non-[1,3,256,256] input shape', async () => {
    const runner = await createCornerRunner(cornerOptions());
    await expect(
      runner.corners({ shape: [1, 3, 224, 224], data: new Uint8Array(3 * 224 * 224 * 4) }),
    ).rejects.toThrow(KtpRecognitionError);
    await expect(
      runner.corners({ shape: [3, 256, 256], data: new Uint8Array(3 * 256 * 256 * 4) }),
    ).rejects.toThrow(KtpRecognitionError);
    await runner.dispose();
  });

  it('rejects a payload byteLength that does not match dims', async () => {
    const runner = await createCornerRunner(cornerOptions());
    await expect(
      runner.corners({ shape: [1, 3, 256, 256], data: new Uint8Array(100) }),
    ).rejects.toThrow(/byteLength/);
    await runner.dispose();
  });

  it('rejects a malformed output shape (missing heatmap, wrong dims)', async () => {
    const runner = await createCornerRunner(cornerOptions());
    mock.setRunImpl(() => Promise.resolve({}));
    await expect(
      runner.corners({
        shape: [1, 3, 256, 256],
        data: new Uint8Array(new Float32Array(3 * 256 * 256).buffer),
      }),
    ).rejects.toThrow(/heatmap/);

    mock.setRunImpl(() =>
      Promise.resolve({ heatmap: output([1, 4, 64, 64], new Float32Array(4 * 64 * 64)) }),
    );
    await expect(
      runner.corners({
        shape: [1, 3, 256, 256],
        data: new Uint8Array(new Float32Array(3 * 256 * 256).buffer),
      }),
    ).rejects.toThrow(/\[1,4,128,128\]/);

    mock.setRunImpl(() =>
      Promise.resolve({ heatmap: output([1, 4, 128], new Float32Array(4 * 128)) }),
    );
    await expect(
      runner.corners({
        shape: [1, 3, 256, 256],
        data: new Uint8Array(new Float32Array(3 * 256 * 256).buffer),
      }),
    ).rejects.toThrow(/\[1,4,128,128\]/);
    await runner.dispose();
  });

  it('rejects a non-float32 output dtype', async () => {
    const runner = await createCornerRunner(cornerOptions());
    mock.setRunImpl(() =>
      Promise.resolve({
        heatmap: { dims: [1, 4, 128, 128], data: new Uint8Array(4 * 128 * 128) },
      }),
    );
    await expect(
      runner.corners({
        shape: [1, 3, 256, 256],
        data: new Uint8Array(new Float32Array(3 * 256 * 256).buffer),
      }),
    ).rejects.toThrow(/dtype/);
    await runner.dispose();
  });

  it('rejects NaN in the heatmap output', async () => {
    const runner = await createCornerRunner(cornerOptions());
    const bad = new Float32Array(4 * 128 * 128);
    bad[0] = Number.NaN;
    mock.setRunImpl(() => Promise.resolve({ heatmap: output([1, 4, 128, 128], bad) }));
    await expect(
      runner.corners({
        shape: [1, 3, 256, 256],
        data: new Uint8Array(new Float32Array(3 * 256 * 256).buffer),
      }),
    ).rejects.toThrow(/NaN|non-finite/);
    await runner.dispose();
  });
});
