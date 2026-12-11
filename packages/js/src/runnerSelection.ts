import { KtpModelLoadError } from './errors';
import { loadModel } from './modelLoader';
import { extractCharset } from './onnxMetadata';
import { createOrtRunner, type InferenceRunner, type RunnerPayload } from './ortRunner';
import type { KtpModels } from './types';
import { resolveIntegrityMode } from './wasmLoader';
/**
 * Worker runner selection (Phase 4): `models` present -> ONNX Runtime Web
 * runner with charset extraction and validation; absent -> the legacy fake
 * runner (synthetic echo, no models, no accuracy). The charset is read from
 * the rec ONNX `character` metadata (the same bytes the loader verifies),
 * the final space label is appended when the metadata lacks it, and
 * `len(labels) + 1 === recOutputDim` is enforced fail-closed: any mismatch
 * or malformed metadata is a `KtpModelLoadError` (worker init error code
 * MODEL_LOAD). No hardcoded charset.
 */

/** Legacy fake charset: labels A, B, C, space (blank class 0 excluded). */
export const FAKE_CHARSET = 'A\nB\nC\n ';
export const FAKE_CLASSES = 5; // len(labels) + 1 blank

export interface SelectedRunner {
  detect: (payload: RunnerPayload) => Promise<RunnerPayload>;
  recognize: (payload: RunnerPayload) => Promise<RunnerPayload>;
  charset: string;
  modelVersion: string;
  /** Present only for the ORT path (dispose on init failure paths). */
  runner?: InferenceRunner;
}

export interface WorkerRunnerConfig {
  wasmPath: string;
  integrity: 'strict' | 'off';
  sha256?: string;
  modelPath?: string;
  models?: KtpModels;
}

/**
 * Builds the legacy fake's detect output: a [1,1,H,W] probability map with
 * one high-probability rectangle, so the real Go DB postprocess has a box
 * to crop.
 */
export function fakeDetect(payload: RunnerPayload): Promise<RunnerPayload> {
  const [, h, w] = payload.shape as [number, number, number];
  const f32 = new Float32Array(h * w);
  for (let y = Math.max(1, h >> 3); y < h - (h >> 3); y++) {
    for (let x = Math.max(1, w >> 3); x < w - (w >> 3); x++) {
      f32[y * w + x] = 0.9;
    }
  }
  return Promise.resolve({ shape: [1, 1, h, w], data: new Uint8Array(f32.buffer) });
}

/**
 * Builds the legacy fake's recognize output: an all-blank [N,T,C] CTC
 * output (C = FAKE_CLASSES), so the decode yields empty lines and every
 * field stays missing.
 */
export function fakeRecognize(payload: RunnerPayload): Promise<RunnerPayload> {
  const [n, , , w] = payload.shape as [number, number, number, number];
  const f32 = new Float32Array(n * w * FAKE_CLASSES); // all blank
  return Promise.resolve({ shape: [n, w, FAKE_CLASSES], data: new Uint8Array(f32.buffer) });
}

export async function selectRunner(config: WorkerRunnerConfig): Promise<SelectedRunner> {
  const models = config.models;
  if (!models) {
    // Legacy fake runner: synthetic echo, no models, NO accuracy. Loudly
    // announce it so a misconfigured deployment is not mistaken for a
    // working OCR pipeline.
    console.warn(
      'runnerSelection: no models configured; using the legacy fake runner (synthetic echo, NO OCR accuracy)',
    );
    return {
      detect: fakeDetect,
      recognize: fakeRecognize,
      charset: FAKE_CHARSET,
      modelVersion: 'phase3-fake',
    };
  }
  const modelPath = config.modelPath ?? '';
  const wasmPath = config.wasmPath ?? '/wasm/';
  const integrity = resolveIntegrityMode(config.integrity, config.sha256);
  // The rec bytes are loaded once here for the charset; createOrtRunner
  // re-fetches through the verified loader (browser cache absorbs it).
  const recBytes = await loadModel(modelPath, 'recognition', models.rec, integrity);
  const charsetValue = extractCharset(recBytes);
  const labels = charsetValue.split('\n').filter((s) => s !== '');
  if (!labels.includes(' ')) {
    labels.push(' ');
  }
  const modelVersion = models.modelVersion ?? 'pp-ocrv6-small-spike';
  const runner = await createOrtRunner({
    det: models.det,
    rec: models.rec,
    modelPath,
    ortWasmPath: models.ortWasmPath ?? `${wasmPath}ort/`,
    integrity,
    modelVersion,
  });
  if (labels.length + 1 !== runner.recOutputDim) {
    await runner.dispose();
    throw new KtpModelLoadError(
      `worker: charset validation failed: ${labels.length} labels (+1 blank) does not match rec output dim ${runner.recOutputDim}`,
    );
  }
  return {
    detect: (payload) => runner.detect(payload),
    recognize: (payload) => runner.recognize(payload),
    charset: labels.join('\n'),
    modelVersion,
    runner,
  };
}
