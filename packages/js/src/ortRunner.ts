import { env, InferenceSession, Tensor } from 'onnxruntime-web';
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
  ortWasmPath: string;
  integrity: IntegrityMode;
  modelVersion: string;
}

export interface InferenceRunner {
  detect(payload: RunnerPayload): Promise<RunnerPayload>;
  recognize(payload: RunnerPayload): Promise<RunnerPayload>;
  dispose(): Promise<void>;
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
  env.wasm.wasmPaths = options.ortWasmPath;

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
    const input = new Tensor(
      'float32',
      new Float32Array(payload.data.buffer, payload.data.byteOffset, payload.data.byteLength / 4),
      dims,
    );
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

  return {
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
