/**
 * Result contract, spec §6. Mirrors the Go types in pkg/ktp: the two sides are
 * kept in sync by the JSON fixtures in tests/contract/ (contract.test.ts).
 */

/** The 14 KTP fields in scope for the initial implementation. */
export type KtpFieldName =
  | 'nik'
  | 'nama'
  | 'tempatLahir'
  | 'tanggalLahir'
  | 'jenisKelamin'
  | 'alamat'
  | 'rtRw'
  | 'kelurahan'
  | 'kecamatan'
  | 'agama'
  | 'statusPerkawinan'
  | 'pekerjaan'
  | 'kewarganegaraan'
  | 'berlakuHingga';

/**
 * Per-field outcome. This is a processing status, not an identity status:
 * `invalid` means structural validation failed and the raw text is kept,
 * never silently altered.
 */
export type FieldStatus = 'ok' | 'missing' | 'unreadable' | 'invalid';

/** One structural or quality finding. Warnings never change a field value. */
export interface Warning {
  /** Stable identifier, one of WARNING_CODES. */
  code: string;
  /** Human-readable description of the finding. */
  message: string;
  /** Field the warning applies to; omitted for document-scoped warnings. */
  field?: KtpFieldName;
  /** Optional proposed correction. Never a replacement for `value`. */
  suggestion?: string;
}

export interface FieldResult {
  /** Normalized value; null unless status is `ok` or `invalid`. */
  value: string | null;
  /** Text as recognized, untouched. */
  raw: string | null;
  /** 0..1 score, null when no meaningful score exists. 0 is a real score. */
  confidence: number | null;
  status: FieldStatus;
  /** Field-scoped warnings. */
  warnings: Warning[];
}

/** Processing status of the pipeline run, not an identity status. */
export type ProcessingStatus = 'complete' | 'partial' | 'failed';

export interface KtpResultMeta {
  status: ProcessingStatus;
  durationMs: number;
  modelVersion: string;
  /** Constant. The engine never verifies documents. */
  verification: 'unverified';
}

export interface KtpResult {
  fields: Record<KtpFieldName, FieldResult>;
  /** Document-scoped warnings. */
  warnings: Warning[];
  meta: KtpResultMeta;
}

/** Options for createKtpOCR, spec §7. */
export interface KtpOcrOptions {
  /**
   * Run inference in a Web Worker. Phase 3 implements only worker mode:
   * `worker: false` rejects with `KtpInitError` (main-thread execution is
   * planned for a later phase).
   */
  worker?: boolean;
  /** Self-hosted base path of the model assets. */
  modelPath?: string;
  /**
   * `strict` refuses the WASM on SHA-256 mismatch (fail closed). Default:
   * `strict` when `wasmIntegrity.sha256` is provided, `off` otherwise.
   */
  integrity?: 'strict' | 'off';
  /** Cancels initialization. */
  signal?: AbortSignal;
  /** Self-hosted base path of `ktp-core.wasm` and `wasm_exec.js`. Default `/wasm/`. */
  wasmPath?: string;
  /** Optional SHA-256 (hex) of `ktp-core.wasm` for the WebCrypto integrity check. */
  wasmIntegrity?: { sha256?: string };
  /**
   * Real inference (ONNX Runtime Web, Phase 4 spike). When present, the
   * worker loads these models, extracts the rec charset from the ONNX
   * metadata, and runs the real pipeline. When absent, the legacy fake
   * runner is used (synthetic echo, no models, no accuracy).
   */
  models?: KtpModels;
  /**
   * Zero-config asset base. Only honored when neither `models` nor
   * `modelPath` is given; combined with either it is contradictory and
   * rejected with KtpInitError. Default: `/ktp-go/` (from ktp-go-models).
   */
  base?: string;
}

/** A single model file: same-domain file name plus its expected SHA-256. */
export interface KtpModelSpec {
  /** File name under `${modelPath}detection/` or `${modelPath}recognition/`. */
  file: string;
  /** SHA-256 (hex) of the ONNX file; strict mode fails closed on mismatch. */
  sha256: string;
}

/** Model configuration for the ORT worker path. */
export interface KtpModels {
  det: KtpModelSpec;
  rec: KtpModelSpec;
  /** Base path of the self-hosted ORT wasm assets. Default: `${wasmPath}ort/`. */
  ortWasmPath?: string;
  /** Echoed into `result.meta.modelVersion`. Default: `pp-ocrv6-small-spike`. */
  modelVersion?: string;
}

export interface ModelsManifest {
  schemaVersion: number;
  base: string;
  wasm: { file: string; sha256: string };
  ort: { dir: string; files: string[] };
  models: Array<{
    id: string;
    kind: 'detection' | 'recognition';
    file: string;
    sha256: string;
    sizeBytes: number;
  }>;
}

/** Image inputs accepted by recognize(). */
export type KtpImageInput = File | Blob | ImageBitmap | HTMLCanvasElement;

export interface KtpOcr {
  /** Loads WASM and models; also called implicitly by createKtpOCR. */
  initialize(): Promise<void>;
  /** Reads a KTP image in-browser. Unverified output; never a verdict. */
  recognize(input: KtpImageInput, opts?: { signal?: AbortSignal }): Promise<KtpResult>;
  /** Releases WASM memory references and terminates the worker. */
  dispose(): void;
}
