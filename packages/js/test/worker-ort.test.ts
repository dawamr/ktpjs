import { env, InferenceSession } from 'onnxruntime-web/wasm';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { KtpModelLoadError } from '../src/errors';
import { loadModel } from '../src/modelLoader';
import { FAKE_CHARSET, selectRunner } from '../src/runnerSelection';
import type { KtpModels } from '../src/types';

vi.mock('onnxruntime-web/wasm', () => ({
  env: { wasm: { numThreads: 8, wasmPaths: 'unset' } },
  InferenceSession: { create: vi.fn() },
  Tensor: class {},
}));
vi.mock('../src/modelLoader', () => ({ loadModel: vi.fn() }));

const loadModelMock = vi.mocked(loadModel);
const createSessionMock = vi.mocked(InferenceSession.create);

/** Encodes one protobuf StringStringEntryProto for key `character`. */
function metadataBytes(charset: string | null): ArrayBuffer {
  if (charset === null) return new Uint8Array([0x08, 1]).buffer;
  const enc = new TextEncoder();
  const k = Array.from(enc.encode('character'));
  const v = Array.from(enc.encode(charset));
  const entry = [0x0a, k.length, ...k, 0x12, v.length, ...v];
  return new Uint8Array([0x72, entry.length, ...entry]).buffer;
}

interface FakeSession {
  run: ReturnType<typeof vi.fn>;
  release: ReturnType<typeof vi.fn>;
  outputMetadata: Array<{ shape: Array<number | string> }>;
}

function makeFakeSession(outputShape: Array<number | string>): FakeSession {
  return {
    run: vi.fn(async () => ({
      fetch_name_0: {
        dims: [1, outputShape.at(-1) as number],
        data: new Float32Array(outputShape.at(-1) as number),
      },
    })),
    release: vi.fn(async () => {}),
    outputMetadata: [{ shape: outputShape }],
  };
}

const models: KtpModels = {
  det: { file: 'det.onnx', sha256: 'a'.repeat(64) },
  rec: { file: 'rec.onnx', sha256: 'b'.repeat(64) },
};

beforeEach(() => {
  loadModelMock.mockReset();
  createSessionMock.mockReset();
  (env.wasm as { numThreads: number; wasmPaths: string }).numThreads = 8;
  (env.wasm as { numThreads: number; wasmPaths: string }).wasmPaths = 'unset';
});

describe('selectRunner legacy path', () => {
  it('selects the fake shim when models is absent', async () => {
    const selected = await selectRunner({ wasmPath: '/wasm/', integrity: 'off' });
    expect(selected.charset).toBe(FAKE_CHARSET);
    expect(selected.modelVersion).toBe('phase3-fake');
    expect(loadModelMock).not.toHaveBeenCalled();
    expect(createSessionMock).not.toHaveBeenCalled();
  });

  it('fake detect emits a [1,1,H,W] probability map with a box', async () => {
    const { selectRunner: fresh } = await import('../src/runnerSelection');
    const selected = await fresh({ wasmPath: '/wasm/', integrity: 'off' });
    const f32 = new Float32Array(3 * 32 * 64);
    const out = await selected.detect({ shape: [3, 32, 64], data: new Uint8Array(f32.buffer) });
    expect(out.shape).toEqual([1, 1, 32, 64]);
    const prob = new Float32Array(out.data.buffer);
    expect(prob[16 * 64 + 32]).toBeCloseTo(0.9, 5);
    expect(prob[0]).toBe(0);
  });

  it('fake recognize emits an all-blank [N,T,C] CTC output', async () => {
    const { selectRunner: fresh } = await import('../src/runnerSelection');
    const selected = await fresh({ wasmPath: '/wasm/', integrity: 'off' });
    const f32 = new Float32Array(2 * 3 * 48 * 40);
    const out = await selected.recognize({
      shape: [2, 3, 48, 40],
      data: new Uint8Array(f32.buffer),
    });
    expect(out.shape).toEqual([2, 40, 5]);
    expect(new Float32Array(out.data.buffer).every((v) => v === 0)).toBe(true);
  });
});

describe('selectRunner ORT path', () => {
  it('creates the ORT runner with the configured specs and validated charset', async () => {
    loadModelMock.mockResolvedValue(metadataBytes('A\nB\nC'));
    const detSession = makeFakeSession([1, 1, 32, 32]);
    const recSession = makeFakeSession([1, 2, 5]);
    createSessionMock
      .mockResolvedValueOnce(detSession as never)
      .mockResolvedValueOnce(recSession as never);

    const selected = await selectRunner({
      wasmPath: '/wasm/',
      integrity: 'off',
      modelPath: '/models/',
      models,
    });
    expect(env.wasm.numThreads).toBe(1);
    expect(env.wasm.wasmPaths).toBe('/wasm/ort/');
    expect(loadModelMock).toHaveBeenCalledWith('/models/', 'recognition', models.rec, 'off');
    expect(selected.charset).toBe('A\nB\nC\n ');
    expect(selected.modelVersion).toBe('pp-ocrv6-small-spike');
    expect(selected.runner?.recOutputDim).toBe(5);
  });

  it('honors custom ortWasmPath and modelVersion', async () => {
    loadModelMock.mockResolvedValue(metadataBytes('A\nB\nC'));
    createSessionMock
      .mockResolvedValueOnce(makeFakeSession([1, 1, 32, 32]) as never)
      .mockResolvedValueOnce(makeFakeSession([1, 2, 5]) as never);
    const selected = await selectRunner({
      wasmPath: '/wasm/',
      integrity: 'off',
      modelPath: '/models/',
      models: { ...models, ortWasmPath: '/ort-assets/', modelVersion: 'custom-v1' },
    });
    expect(env.wasm.wasmPaths).toBe('/ort-assets/');
    expect(selected.modelVersion).toBe('custom-v1');
  });

  it('does not append a second space when metadata already ends with one', async () => {
    loadModelMock.mockResolvedValue(metadataBytes('A\nB\nC\n '));
    createSessionMock
      .mockResolvedValueOnce(makeFakeSession([1, 1, 32, 32]) as never)
      .mockResolvedValueOnce(makeFakeSession([1, 2, 5]) as never);
    const selected = await selectRunner({ wasmPath: '/wasm/', integrity: 'off', models });
    expect(selected.charset).toBe('A\nB\nC\n ');
  });

  it('fails closed with MODEL_LOAD on a charset/output-dim mismatch and releases sessions', async () => {
    loadModelMock.mockResolvedValue(metadataBytes('A\nB\nC'));
    const detSession = makeFakeSession([1, 1, 32, 32]);
    const recSession = makeFakeSession([1, 2, 7]); // 7 classes, 4 labels expected
    createSessionMock
      .mockResolvedValueOnce(detSession as never)
      .mockResolvedValueOnce(recSession as never);
    await expect(
      selectRunner({ wasmPath: '/wasm/', integrity: 'off', models }),
    ).rejects.toMatchObject({ name: 'KtpModelLoadError', code: 'MODEL_LOAD' });
    expect(detSession.release).toHaveBeenCalled();
    expect(recSession.release).toHaveBeenCalled();
  });

  it('fails closed with MODEL_LOAD on malformed metadata before creating sessions', async () => {
    loadModelMock.mockResolvedValue(metadataBytes(null));
    await expect(
      selectRunner({ wasmPath: '/wasm/', integrity: 'off', models }),
    ).rejects.toBeInstanceOf(KtpModelLoadError);
    expect(createSessionMock).not.toHaveBeenCalled();
  });

  it('propagates runner creation failures', async () => {
    loadModelMock.mockResolvedValue(metadataBytes('A\nB\nC'));
    createSessionMock.mockRejectedValue(new Error('ort boom'));
    await expect(selectRunner({ wasmPath: '/wasm/', integrity: 'off', models })).rejects.toThrow(
      'ort boom',
    );
  });
});
