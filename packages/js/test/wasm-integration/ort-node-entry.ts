// esbuild entry for the Node ORT E2E (plan Task 6): exposes the REAL runner
// and charset modules so ort.test.mjs can drive the production wasm pipeline
// with ONNX Runtime Web inference. Bundled by `make test-ort-node` into
// .gen/ort-runner.mjs (gitignored); onnxruntime-web stays external so the
// same node_modules copy used by the vitest smoke is loaded at runtime.

export { InferenceSession } from 'onnxruntime-web/wasm';
export type { ModelSpec } from '../../src/modelLoader';
export { loadModel } from '../../src/modelLoader';
export { extractCharset } from '../../src/onnxMetadata';
export type {
  CornerRunner,
  CornerRunnerOptions,
  InferenceRunner,
  OrtRunnerOptions,
  RunnerPayload,
} from '../../src/ortRunner';
export {
  CORNER_INPUT_DIMS,
  CORNER_OUTPUT_DIMS,
  createCornerRunner,
  createOrtRunner,
} from '../../src/ortRunner';
