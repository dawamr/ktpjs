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
  /** Run inference in a Web Worker (planned Phase 5; stub rejects now). */
  worker?: boolean;
  /** Self-hosted base path of the model assets. */
  modelPath: string;
  /** `strict` refuses a model on SHA-256 mismatch. */
  integrity?: 'strict' | 'off';
  /** Cancels initialization. */
  signal?: AbortSignal;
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

