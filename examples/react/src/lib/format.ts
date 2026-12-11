import type { FieldStatus, KtpFieldName, KtpResult, Warning } from '@internal/ktp-ocr';

/** The 14 KTP fields in display order (mirrors the SDK's KtpFieldName). */
export const FIELD_NAMES: KtpFieldName[] = [
  'nik',
  'nama',
  'tempatLahir',
  'tanggalLahir',
  'jenisKelamin',
  'alamat',
  'rtRw',
  'kelurahan',
  'kecamatan',
  'agama',
  'statusPerkawinan',
  'pekerjaan',
  'kewarganegaraan',
  'berlakuHingga',
];

/** Round a millisecond duration to a whole number; null/undefined -> null. */
export function roundMs(ms: number | null | undefined): number | null {
  if (ms === null || ms === undefined) return null;
  return Math.round(ms);
}

/** 0..1 score to a percent string; null/undefined -> 'n/a'. */
export function confidencePercent(confidence: number | null | undefined): string {
  if (confidence === null || confidence === undefined) return 'n/a';
  return `${(confidence * 100).toFixed(1)}%`;
}

export const FIELD_STATUS_LABEL: Record<FieldStatus, string> = {
  ok: 'ok',
  missing: 'missing',
  unreadable: 'unreadable',
  invalid: 'invalid',
};

function warningToJson(w: Warning): Record<string, string> {
  const out: Record<string, string> = { code: w.code, message: w.message };
  if (w.field !== undefined) out.field = w.field;
  if (w.suggestion !== undefined) out.suggestion = w.suggestion;
  return out;
}

/** The reviewed JSON the user can copy: edited values over the OCR result,
 * with the honesty boundary spelled out in the payload itself. */
export function buildReviewedJson(result: KtpResult, edits: Record<string, string>): string {
  const payload = {
    document: {
      status: result.meta.status,
      verification: result.meta.verification,
      modelVersion: result.meta.modelVersion,
      durationMs: result.meta.durationMs,
      warnings: result.warnings.map(warningToJson),
    },
    fields: FIELD_NAMES.map((name) => {
      const f = result.fields[name];
      const value = Object.hasOwn(edits, name) ? edits[name] : f.value;
      return {
        field: name,
        value,
        raw: f.raw,
        confidence: f.confidence,
        status: f.status,
        warnings: f.warnings.map(warningToJson),
      };
    }),
    review: {
      output: 'unverified-ocr',
      note: 'OCR output is unverified and must be reviewed by a person. Never an approval or rejection.',
    },
  };
  return JSON.stringify(payload, null, 2);
}

/** Error name/instance -> short human-facing label (class names stay intact). */
export function describeError(error: unknown): string {
  if (!(error instanceof Error)) return String(error);
  return `${error.name}: ${error.message}`;
}
