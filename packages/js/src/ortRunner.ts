import { env, InferenceSession, Tensor } from 'onnxruntime-web/wasm';
import { KtpRecognitionError } from './errors';
import { loadModel, type ModelSpec } from './modelLoader';
import type { IntegrityMode } from './wasmLoader';

export interface RunnerPayload {
  shape: number[];
  data: Uint8Array;
}

export interface OrtRunnerOptions {
  det: ModelSpec;
  rec: ModelSpec;
  modelPath: string;
  /**
   * Self-hosted ORT wasm asset prefix. Empty/omitted leaves ORT's default
   * resolution (used by the Node E2E, where ORT resolves its bundled wasm
   * from the package's own file: URL; the browser worker always sets it).
   */
  ortWasmPath?: string;
  integrity: IntegrityMode;
  modelVersion: string;
}

export interface InferenceRunner {
  detect(payload: RunnerPayload): Promise<RunnerPayload>;
  recognize(payload: RunnerPayload): Promise<RunnerPayload>;
  /** Last dim of the rec model output ([N,T,C]): the class count C. */
  recOutputDim: number;
  dispose(): Promise<void>;
}

/** Options for the DocAligner lcnet100 corner runner (Task 7). */
export interface CornerRunnerOptions {
  /** The corner model entry, resolved from the manifest (kind detection). */
  model: ModelSpec;
  /** Base path of the assets; the file loads from `${modelPath}detection/`. */
  modelPath: string;
  ortWasmPath?: string;
  integrity: IntegrityMode;
}

/** Corner-model tensor contract: input [1,3,256,256] -> heatmap [1,4,128,128]. */
export const CORNER_INPUT_DIMS = [1, 3, 256, 256] as const;
export const CORNER_OUTPUT_DIMS = [1, 4, 128, 128] as const;

/**
 * Dedicated runner for the DocAligner lcnet100 fp32 corner model. Kept
 * separate from `createOrtRunner` so the existing det/rec contract is
 * untouched: one session, `executionProviders: ['wasm']`, `numThreads = 1`.
 * `corners` takes `[1,3,256,256]` RGB float32 in [0,1], feeds `img`, and
 * returns `heatmap` as `[1,4,128,128]`. Any other shape, dtype, or a
 * non-finite value is a controlled `KtpRecognitionError` (fail closed).
 */
export interface CornerRunner {
  corners(payload: RunnerPayload): Promise<RunnerPayload>;
  dispose(): Promise<void>;
}

export async function createCornerRunner(options: CornerRunnerOptions): Promise<CornerRunner> {
  env.wasm.numThreads = 1;
  if (options.ortWasmPath) {
    env.wasm.wasmPaths = options.ortWasmPath.endsWith('/')
      ? options.ortWasmPath
      : `${options.ortWasmPath}/`;
  }
  const bytes = await loadModel(options.modelPath, 'detection', options.model, options.integrity);
  const session = await InferenceSession.create(bytes, { executionProviders: ['wasm'] });
  return {
    async corners(payload: RunnerPayload): Promise<RunnerPayload> {
      const dims: number[] = [...CORNER_INPUT_DIMS];
      if (payload.shape.length !== dims.length || payload.shape.some((d, i) => d !== dims[i])) {
        throw new KtpRecognitionError(
          `ortRunner(corner): expected input [${dims.join(',')}], got [${payload.shape.join(',')}]`,
        );
      }
      const floatCount = dims.reduce((acc, d) => acc * d, 1);
      if (payload.data.byteLength !== floatCount * 4) {
        throw new KtpRecognitionError(
          `ortRunner(corner): payload byteLength ${payload.data.byteLength} does not match ${floatCount} float32 values for dims [${dims.join(',')}]`,
        );
      }
      if (payload.data.byteOffset % 4 !== 0) {
        throw new KtpRecognitionError(
          `ortRunner(corner): payload byteOffset ${payload.data.byteOffset} is not 4-byte aligned`,
        );
      }
      let input: Tensor;
      try {
        input = new Tensor(
          'float32',
          new Float32Array(payload.data.buffer, payload.data.byteOffset, floatCount),
          dims,
        );
      } catch (cause) {
        throw new KtpRecognitionError(`ortRunner(corner): invalid input tensor: ${String(cause)}`);
      }
      let outputs: Record<string, Tensor>;
      try {
        outputs = await session.run({ img: input });
      } catch (cause) {
        throw new KtpRecognitionError(`ortRunner(corner): inference failed: ${String(cause)}`);
      }
      const out = outputs.heatmap;
      if (out === undefined) {
        throw new KtpRecognitionError('ortRunner(corner): missing output heatmap');
      }
      if (out.data.constructor !== Float32Array) {
        throw new KtpRecognitionError(
          `ortRunner(corner): unexpected output dtype ${String(out.data.constructor)}`,
        );
      }
      const expected: number[] = [...CORNER_OUTPUT_DIMS];
      if (out.dims.length !== expected.length || out.dims.some((d, i) => d !== expected[i])) {
        throw new KtpRecognitionError(
          `ortRunner(corner): heatmap output shape [${out.dims.join(',')}] does not match [${expected.join(',')}]`,
        );
      }
      const data = out.data as Float32Array;
      for (let i = 0; i < data.length; i++) {
        if (!Number.isFinite(data[i])) {
          throw new KtpRecognitionError(
            `ortRunner(corner): heatmap output contains a non-finite value at index ${i}`,
          );
        }
      }
      return {
        shape: [...out.dims],
        data: new Uint8Array(data.buffer.slice(data.byteOffset, data.byteOffset + data.byteLength)),
      };
    },
    async dispose(): Promise<void> {
      await session.release();
    },
  };
}

/**
 * ONNX Runtime Web runner for the spike: single-threaded WASM EP only. Loads
 * both models (strict mode verifies SHA-256), creates one session each with
 * `executionProviders: ['wasm']`, points `ort.env.wasm.wasmPaths` at the
 * self-hosted ORT assets, and pins `numThreads = 1`. No WebGPU, no threads.
 *
 * `detect` accepts `[3,H,W]`, adds the batch dim, feeds `x`, and returns
 * `fetch_name_0` as `[1,1,H,W]`. `recognize` accepts `[N,3,48,W]`, feeds `x`,
 * and returns `[N,T,C]`. All output shapes are validated before conversion;
 * malformed output is a controlled `KtpRecognitionError`.
 */
export async function createOrtRunner(options: OrtRunnerOptions): Promise<InferenceRunner> {
  env.wasm.numThreads = 1;
  if (options.ortWasmPath) {
    // Normalize: ORT joins `${wasmPaths}<asset>` directly, so a prefix
    // without a trailing slash would corrupt the asset URL.
    env.wasm.wasmPaths = options.ortWasmPath.endsWith('/')
      ? options.ortWasmPath
      : `${options.ortWasmPath}/`;
  }

  const [detBytes, recBytes] = await Promise.all([
    loadModel(options.modelPath, 'detection', options.det, options.integrity),
    loadModel(options.modelPath, 'recognition', options.rec, options.integrity),
  ]);

  const sessionOptions: InferenceSession.SessionOptions = { executionProviders: ['wasm'] };
  const detSession = await InferenceSession.create(detBytes, sessionOptions);
  let recSession: InferenceSession;
  try {
    recSession = await InferenceSession.create(recBytes, sessionOptions);
  } catch (cause) {
    await detSession.release();
    throw cause;
  }

  async function run(
    session: InferenceSession,
    payload: RunnerPayload,
    dims: number[],
  ): Promise<RunnerPayload> {
    const floatCount = dims.reduce((acc, d) => acc * d, 1);
    if (payload.data.byteLength !== floatCount * 4) {
      throw new KtpRecognitionError(
        `ortRunner: payload byteLength ${payload.data.byteLength} does not match ${floatCount} float32 values for dims [${dims.join(',')}]`,
      );
    }
    if (payload.data.byteOffset % 4 !== 0) {
      throw new KtpRecognitionError(
        `ortRunner: payload byteOffset ${payload.data.byteOffset} is not 4-byte aligned`,
      );
    }
    let input: Tensor;
    try {
      input = new Tensor(
        'float32',
        new Float32Array(payload.data.buffer, payload.data.byteOffset, payload.data.byteLength / 4),
        dims,
      );
    } catch (cause) {
      throw new KtpRecognitionError(`ortRunner: invalid input tensor: ${String(cause)}`);
    }
    const feeds: Record<string, Tensor> = { x: input };
    let outputs: Record<string, Tensor>;
    try {
      outputs = await session.run(feeds);
    } catch (cause) {
      throw new KtpRecognitionError(`ortRunner: inference failed: ${String(cause)}`);
    }
    const out = outputs.fetch_name_0;
    if (out === undefined) {
      throw new KtpRecognitionError('ortRunner: missing output fetch_name_0');
    }
    if (out.data.constructor !== Float32Array) {
      throw new KtpRecognitionError(
        `ortRunner: unexpected output dtype ${String(out.data.constructor)}`,
      );
    }
    const data = out.data as Float32Array;
    return {
      shape: [...out.dims],
      data: new Uint8Array(data.buffer.slice(data.byteOffset, data.byteOffset + data.byteLength)),
    };
  }

  const meta = recSession.outputMetadata?.[0];
  const recOutputDimRaw = meta && 'shape' in meta ? meta.shape.at(-1) : undefined;
  const recOutputDim = Number(recOutputDimRaw);
  if (!Number.isInteger(recOutputDim) || recOutputDim <= 0) {
    await detSession.release();
    await recSession.release();
    throw new KtpRecognitionError(
      `ortRunner: cannot determine rec output class count from shape [${String(recOutputDimRaw)}]`,
    );
  }
  return {
    recOutputDim,
    async detect(payload: RunnerPayload): Promise<RunnerPayload> {
      if (payload.shape.length !== 3) {
        throw new KtpRecognitionError(
          `ortRunner: detect expects [3,H,W], got [${payload.shape.join(',')}]`,
        );
      }
      const [c, h, w] = payload.shape as [number, number, number];
      const out = await run(detSession, payload, [1, c, h, w]);
      if (
        out.shape.length !== 4 ||
        out.shape[0] !== 1 ||
        out.shape[1] !== 1 ||
        out.shape[2] !== h ||
        out.shape[3] !== w
      ) {
        throw new KtpRecognitionError(
          `ortRunner: detect output shape [${out.shape.join(',')}] does not match [1,1,${h},${w}]`,
        );
      }
      return out;
    },

    async recognize(payload: RunnerPayload): Promise<RunnerPayload> {
      if (payload.shape.length !== 4 || payload.shape[1] !== 3 || payload.shape[2] !== 48) {
        throw new KtpRecognitionError(
          `ortRunner: recognize expects [N,3,48,W], got [${payload.shape.join(',')}]`,
        );
      }
      const n = payload.shape[0] as number;
      const out = await run(recSession, payload, payload.shape);
      if (out.shape.length !== 3 || out.shape[0] !== n) {
        throw new KtpRecognitionError(
          `ortRunner: recognize output shape [${out.shape.join(',')}] does not start with [${n},...]`,
        );
      }
      return out;
    },

    async dispose(): Promise<void> {
      await Promise.all([detSession.release(), recSession.release()]);
    },
  };
}
