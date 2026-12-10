import { KtpOcrError } from './errors';
import type { KtpOcr, KtpOcrOptions } from './types';

/**
 * Constructs and initializes a KTP OCR instance.
 *
 * Phase 1 stub: rejects with a `KtpOcrError` of code `NOT_IMPLEMENTED`.
 * The WASM integration lands in Phase 3 (spec §10).
 */
export async function createKtpOCR(_options: KtpOcrOptions): Promise<KtpOcr> {
  throw new KtpOcrError(
    'createKtpOCR is not implemented yet: the WASM core lands in Phase 3 (spec §10).',
    'NOT_IMPLEMENTED',
  );
}
